package neodb

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	neodbsdk "github.com/vincentchyu/neodb-go"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/vincentchyu/sonic-lens/config"
	"github.com/vincentchyu/sonic-lens/core/log"
	coreneodb "github.com/vincentchyu/sonic-lens/core/neodb"
	coreredis "github.com/vincentchyu/sonic-lens/core/redis"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

const (
	defaultCommentLimit  = 12
	maxCommentLimit      = 30
	defaultReviewLimit   = 5
	maxReviewLimit       = 15
	postsCacheTTL        = 6 * time.Hour
	noMatchCacheTTL      = 24 * time.Hour
	autoMatchMinScore    = 85.0
	autoMatchMinScoreGap = 12.0
	neodbWebBaseURL      = "https://neodb.social"
)

var (
	// ErrInvalidAlbumID 表示专辑 ID 非法。
	ErrInvalidAlbumID = errors.New("无效的专辑 ID")
	// ErrAlbumNotFound 表示本地曲库中不存在对应专辑。
	ErrAlbumNotFound = errors.New("专辑不存在")
	// ErrAlbumNotBound 表示该专辑尚未绑定 NeoDB 条目。
	ErrAlbumNotBound = errors.New("专辑尚未绑定 NeoDB 条目")
	// ErrInvalidNeoDBTarget 表示传入的 NeoDB UUID 或链接无法解析。
	ErrInvalidNeoDBTarget = errors.New("无效的 NeoDB 专辑 UUID 或链接")
)

// RemoteClient 抽象 NeoDB 远程只读调用边界，方便测试注入 Mock 实现。
type RemoteClient interface {
	Search(ctx context.Context, params neodbsdk.SearchParams) (*neodbsdk.PagedResponse[neodbsdk.Item], error)
	GetAlbum(ctx context.Context, uuid string) (*neodbsdk.Album, error)
	ListItemPosts(ctx context.Context, uuid string, params neodbsdk.ListPostsParams) (*neodbsdk.PagedResponse[neodbsdk.Post], error)
}

// AlbumNeoDBView 为对外展示与上下文消费提供的结构化专辑 NeoDB 视图。
type AlbumNeoDBView struct {
	ID                 int64     `json:"id"`
	AlbumID            int64     `json:"album_id"`
	NeoDBUUID          string    `json:"neodb_uuid"`
	NeoDBURL           string    `json:"neodb_url"`
	Confirmed          bool      `json:"confirmed"`
	Title              string    `json:"title"`
	Description        string    `json:"description"`
	Company            string    `json:"company"`
	ReleaseDate        string    `json:"release_date"`
	Rating             float64   `json:"rating"`
	RatingCount        int       `json:"rating_count"`
	RatingDistribution []int     `json:"rating_distribution"`
	Tags               []string  `json:"tags"`
	ExternalResources  []string  `json:"external_resources"`
	TrackList          string    `json:"track_list"`
	FetchedAt          time.Time `json:"fetched_at"`
}

// CandidateView 表示 NeoDB 检索并经消歧评分后的候选专辑条目。
type CandidateView struct {
	UUID          string   `json:"uuid"`
	Title         string   `json:"title"`
	DisplayTitle  string   `json:"display_title"`
	NeoDBURL      string   `json:"neodb_url"`
	CoverImageURL string   `json:"cover_image_url"`
	Rating        *float64 `json:"rating"`
	RatingCount   int      `json:"rating_count"`
	Brief         string   `json:"brief"`
	Score         float64  `json:"score"`
	MatchReasons  []string `json:"match_reasons"`
}

// PostContextItem 表示清洗后的社区短评或长评条目，可直接供人工预审或 AI 注入。
type PostContextItem struct {
	PostID          string    `json:"post_id"`
	Kind            string    `json:"kind"`
	Author          string    `json:"author"`
	AuthorAcct      string    `json:"author_acct"`
	Content         string    `json:"content"`
	Rating          int       `json:"rating,omitzero"`
	HasRating       bool      `json:"has_rating"`
	FavouritesCount int       `json:"favourites_count"`
	ReblogsCount    int       `json:"reblogs_count"`
	RepliesCount    int       `json:"replies_count"`
	CreatedAt       time.Time `json:"created_at"`
}

// ContextPreview 表示专辑对应的 NeoDB 详情与社区评价预审视图。
type ContextPreview struct {
	AlbumID           int64             `json:"album_id"`
	Bound             bool              `json:"bound"`
	Album             *AlbumNeoDBView   `json:"album,omitempty"`
	Comments          []PostContextItem `json:"comments"`
	Reviews           []PostContextItem `json:"reviews"`
	FilteredSelfCount int               `json:"filtered_self_count"`
}

// Service 定义专辑 NeoDB 绑定、候选检索与社区上下文预览能力。
type Service interface {
	GetAlbumNeoDB(ctx context.Context, albumID int64) (*AlbumNeoDBView, error)
	SearchCandidates(ctx context.Context, albumID int64, customQuery string) ([]CandidateView, error)
	BindAlbum(ctx context.Context, albumID int64, uuidOrURL string, confirmed bool) (*AlbumNeoDBView, error)
	RefreshAlbum(ctx context.Context, albumID int64) (*AlbumNeoDBView, error)
	UnbindAlbum(ctx context.Context, albumID int64) error
	BuildContextPreview(ctx context.Context, albumID int64, commentLimit, reviewLimit int) (*ContextPreview, error)
	BuildContextPreviewWithAutoMatch(ctx context.Context, albumID int64, commentLimit, reviewLimit int, autoMatch bool) (*ContextPreview, error)
}

// postsCacheStore 抽象 NeoDB 评论缓存读写，便于生产接 Redis、单测注入内存缓存。
type postsCacheStore interface {
	Get(ctx context.Context, key string) (string, bool)
	Set(ctx context.Context, key string, val string, ttl time.Duration)
	Delete(ctx context.Context, keys ...string)
}

type redisPostsCacheStore struct{}

func (redisPostsCacheStore) Get(ctx context.Context, key string) (string, bool) {
	client := coreredis.GetRedisClient()
	if client == nil {
		return "", false
	}
	val, err := client.Get(ctx, key).Result()
	if err != nil {
		return "", false
	}
	return val, true
}

func (redisPostsCacheStore) Set(ctx context.Context, key string, val string, ttl time.Duration) {
	client := coreredis.GetRedisClient()
	if client == nil {
		return
	}
	_ = client.Set(ctx, key, val, ttl).Err()
}

func (redisPostsCacheStore) Delete(ctx context.Context, keys ...string) {
	client := coreredis.GetRedisClient()
	if client == nil || len(keys) == 0 {
		return
	}
	_ = client.Del(ctx, keys...).Err()
}

type cachedPostsPayload struct {
	Items             []PostContextItem `json:"items"`
	FilteredSelfCount int               `json:"filtered_self_count"`
}

type serviceImpl struct {
	remote         RemoteClient
	postsCache     postsCacheStore
	excludeHandles []string
}

// NewService 使用全局配置构造 NeoDB 业务服务。
func NewService() Service {
	return &serviceImpl{
		remote:         coreneodb.NewClient(config.ConfigObj.NeoDB),
		postsCache:     redisPostsCacheStore{},
		excludeHandles: normalizeHandles(config.ConfigObj.NeoDB.ExcludeHandles),
	}
}

// NewServiceWithClient 允许显式注入远程客户端与过滤账号列表，主要用于离线单元测试。
func NewServiceWithClient(remote RemoteClient, excludeHandles []string) Service {
	return newServiceWithDeps(remote, redisPostsCacheStore{}, excludeHandles)
}

func newServiceWithDeps(remote RemoteClient, postsCache postsCacheStore, excludeHandles []string) *serviceImpl {
	return &serviceImpl{
		remote:         remote,
		postsCache:     postsCache,
		excludeHandles: normalizeHandles(excludeHandles),
	}
}

// GetAlbumNeoDB 读取本地已持久化的专辑 NeoDB 绑定快照；未绑定时返回 nil, nil。
func (s *serviceImpl) GetAlbumNeoDB(ctx context.Context, albumID int64) (*AlbumNeoDBView, error) {
	if albumID <= 0 {
		return nil, ErrInvalidAlbumID
	}

	record, err := model.GetAlbumNeoDBByAlbumID(ctx, albumID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return toAlbumNeoDBView(record), nil
}

// SearchCandidates 根据专辑名称与艺术家在 NeoDB 检索候选，并按消歧评分降序返回。
func (s *serviceImpl) SearchCandidates(
	ctx context.Context,
	albumID int64,
	customQuery string,
) ([]CandidateView, error) {
	if albumID <= 0 {
		return nil, ErrInvalidAlbumID
	}

	album, err := model.GetAlbum(ctx, albumID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAlbumNotFound
		}
		return nil, err
	}

	return s.searchCandidatesForAlbum(ctx, album, customQuery)
}

func (s *serviceImpl) searchCandidatesForAlbum(
	ctx context.Context,
	album *model.Album,
	customQuery string,
) ([]CandidateView, error) {
	queries := buildSearchQueries(album, customQuery)
	seen := make(map[string]neodbsdk.Item)
	var lastErr error
	succeeded := false
	for _, q := range queries {
		resp, searchErr := s.remote.Search(ctx, neodbsdk.SearchParams{
			Query:    q,
			Category: neodbsdk.CategoryMusic,
		})
		if searchErr != nil {
			lastErr = searchErr
			log.Warn(ctx, "NeoDB 搜索候选失败", zap.Int64("album_id", album.ID), zap.String("query", q), zap.Error(searchErr))
			continue
		}
		succeeded = true
		for _, item := range resp.Data {
			if item.UUID == "" {
				continue
			}
			if _, exists := seen[item.UUID]; !exists {
				seen[item.UUID] = item
			}
		}
	}
	if !succeeded && lastErr != nil {
		return nil, lastErr
	}

	candidates := make([]CandidateView, 0, len(seen))
	for _, item := range seen {
		candidates = append(candidates, scoreCandidate(album, item))
	}
	slices.SortFunc(candidates, func(a, b CandidateView) int {
		if c := cmp.Compare(b.Score, a.Score); c != 0 {
			return c
		}
		if c := cmp.Compare(b.RatingCount, a.RatingCount); c != 0 {
			return c
		}
		return cmp.Compare(a.UUID, b.UUID)
	})
	return candidates, nil
}

// BindAlbum 解析 NeoDB UUID/URL，拉取最新详情并持久化绑定到指定专辑。
func (s *serviceImpl) BindAlbum(
	ctx context.Context,
	albumID int64,
	uuidOrURL string,
	confirmed bool,
) (*AlbumNeoDBView, error) {
	if albumID <= 0 {
		return nil, ErrInvalidAlbumID
	}
	if _, err := model.GetAlbum(ctx, albumID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAlbumNotFound
		}
		return nil, err
	}

	uuid := coreneodb.ExtractAlbumUUID(uuidOrURL)
	if uuid == "" {
		return nil, ErrInvalidNeoDBTarget
	}

	if existing, err := model.GetAlbumNeoDBByAlbumID(ctx, albumID); err == nil && existing != nil && existing.NeoDBUUID != "" {
		s.invalidatePostsCache(ctx, existing.NeoDBUUID)
	}
	s.invalidatePostsCache(ctx, uuid)
	s.invalidateNoMatchCache(ctx, albumID)
	_, view, err := s.fetchAndUpsertAlbum(ctx, albumID, uuid, confirmed)
	return view, err
}

// RefreshAlbum 刷新已绑定专辑的 NeoDB 元数据快照，保持既有确认标记。
func (s *serviceImpl) RefreshAlbum(ctx context.Context, albumID int64) (*AlbumNeoDBView, error) {
	if albumID <= 0 {
		return nil, ErrInvalidAlbumID
	}

	existing, err := model.GetAlbumNeoDBByAlbumID(ctx, albumID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAlbumNotBound
		}
		return nil, err
	}
	s.invalidatePostsCache(ctx, existing.NeoDBUUID)
	s.invalidateNoMatchCache(ctx, albumID)
	_, view, err := s.fetchAndUpsertAlbum(ctx, albumID, existing.NeoDBUUID, existing.Confirmed)
	return view, err
}

// UnbindAlbum 解除指定专辑与 NeoDB 条目的绑定关系。
func (s *serviceImpl) UnbindAlbum(ctx context.Context, albumID int64) error {
	if albumID <= 0 {
		return ErrInvalidAlbumID
	}
	if existing, err := model.GetAlbumNeoDBByAlbumID(ctx, albumID); err == nil && existing != nil && existing.NeoDBUUID != "" {
		s.invalidatePostsCache(ctx, existing.NeoDBUUID)
	}
	s.invalidateNoMatchCache(ctx, albumID)
	return model.DeleteAlbumNeoDBByAlbumID(ctx, albumID)
}

// BuildContextPreview 组装绑定专辑详情及过滤自引用后的精选短评与长评，用于前端预审或后续音眸注入。
// commentLimit / reviewLimit 传负数时采用默认数量，传 0 时跳过对应类型拉取。
func (s *serviceImpl) BuildContextPreview(
	ctx context.Context,
	albumID int64,
	commentLimit int,
	reviewLimit int,
) (*ContextPreview, error) {
	return s.BuildContextPreviewWithAutoMatch(ctx, albumID, commentLimit, reviewLimit, false)
}

// BuildContextPreviewWithAutoMatch 在未绑定且 autoMatch=true 时尝试高置信度自动匹配并落库，低置信或歧义写入 24h 负缓存。
func (s *serviceImpl) BuildContextPreviewWithAutoMatch(
	ctx context.Context,
	albumID int64,
	commentLimit int,
	reviewLimit int,
	autoMatch bool,
) (*ContextPreview, error) {
	if albumID <= 0 {
		return nil, ErrInvalidAlbumID
	}

	commentLimit = clampLimit(commentLimit, defaultCommentLimit, maxCommentLimit)
	reviewLimit = clampLimit(reviewLimit, defaultReviewLimit, maxReviewLimit)

	record, err := model.GetAlbumNeoDBByAlbumID(ctx, albumID)
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		if autoMatch {
			if matched, ok := s.tryAutoBindAlbum(ctx, albumID); ok && matched != nil {
				record = matched
			}
		}
		if record == nil {
			return &ContextPreview{
				AlbumID:  albumID,
				Bound:    false,
				Comments: []PostContextItem{},
				Reviews:  []PostContextItem{},
			}, nil
		}
	}

	view := toAlbumNeoDBView(record)
	comments := []PostContextItem{}
	filteredComments := 0
	if commentLimit > 0 {
		var cErr error
		comments, filteredComments, cErr = s.fetchFilteredPosts(ctx, record.NeoDBUUID, neodbsdk.PostTypeComment, commentLimit)
		if cErr != nil {
			log.Warn(ctx, "拉取 NeoDB 专辑短评失败", zap.Int64("album_id", albumID), zap.String("uuid", record.NeoDBUUID), zap.Error(cErr))
		}
	}

	reviews := []PostContextItem{}
	filteredReviews := 0
	if reviewLimit > 0 {
		var rErr error
		reviews, filteredReviews, rErr = s.fetchFilteredPosts(ctx, record.NeoDBUUID, neodbsdk.PostTypeReview, reviewLimit)
		if rErr != nil {
			log.Warn(ctx, "拉取 NeoDB 专辑长评失败", zap.Int64("album_id", albumID), zap.String("uuid", record.NeoDBUUID), zap.Error(rErr))
		}
	}

	return &ContextPreview{
		AlbumID:           albumID,
		Bound:             true,
		Album:             view,
		Comments:          comments,
		Reviews:           reviews,
		FilteredSelfCount: filteredComments + filteredReviews,
	}, nil
}

func (s *serviceImpl) tryAutoBindAlbum(ctx context.Context, albumID int64) (*model.AlbumNeoDB, bool) {
	noMatchKey := noMatchCacheKey(albumID)
	if s.postsCache != nil {
		if _, hit := s.postsCache.Get(ctx, noMatchKey); hit {
			return nil, false
		}
	}

	album, err := model.GetAlbum(ctx, albumID)
	if err != nil || album == nil {
		return nil, false
	}

	candidates, err := s.searchCandidatesForAlbum(ctx, album, "")
	if err != nil {
		// 网络异常或限流时不写入负缓存，等待下次重试
		return nil, false
	}

	if !isHighConfidenceCandidate(album, candidates) {
		if s.postsCache != nil {
			s.postsCache.Set(ctx, noMatchKey, "1", noMatchCacheTTL)
		}
		return nil, false
	}

	top := candidates[0]
	record, _, bindErr := s.fetchAndUpsertAlbum(ctx, albumID, top.UUID, false)
	if bindErr != nil {
		log.Warn(ctx, "高置信自动绑定 NeoDB 专辑失败", zap.Int64("album_id", albumID), zap.String("uuid", top.UUID), zap.Error(bindErr))
		return nil, false
	}
	return record, true
}

func isHighConfidenceCandidate(album *model.Album, candidates []CandidateView) bool {
	if len(candidates) == 0 || album == nil {
		return false
	}
	top := candidates[0]
	if top.Score < autoMatchMinScore {
		return false
	}
	if !slices.Contains(top.MatchReasons, "标题精确匹配") {
		return false
	}
	if strings.TrimSpace(album.Artist) != "" && !slices.Contains(top.MatchReasons, "艺人命中") {
		return false
	}
	if slices.Contains(top.MatchReasons, "疑似致敬/翻唱衍生条目") {
		return false
	}
	hasQualitySignal := top.RatingCount >= 3 || (top.RatingCount >= 1 && slices.Contains(top.MatchReasons, "含详细中文介绍"))
	if !hasQualitySignal {
		return false
	}
	if len(candidates) > 1 && top.Score-candidates[1].Score < autoMatchMinScoreGap {
		return false
	}
	return true
}

func (s *serviceImpl) fetchAndUpsertAlbum(
	ctx context.Context,
	albumID int64,
	uuid string,
	confirmed bool,
) (*model.AlbumNeoDB, *AlbumNeoDBView, error) {
	remoteAlbum, err := s.remote.GetAlbum(ctx, uuid)
	if err != nil {
		return nil, nil, fmt.Errorf("拉取 NeoDB 专辑详情失败: %w", err)
	}

	record := buildAlbumNeoDBModel(albumID, remoteAlbum, confirmed, time.Now())
	if err := model.UpsertAlbumNeoDB(ctx, record); err != nil {
		return nil, nil, fmt.Errorf("保存 NeoDB 专辑绑定失败: %w", err)
	}
	return record, toAlbumNeoDBView(record), nil
}

func (s *serviceImpl) fetchFilteredPosts(
	ctx context.Context,
	uuid string,
	postType neodbsdk.PostType,
	limit int,
) ([]PostContextItem, int, error) {
	if limit <= 0 {
		return []PostContextItem{}, 0, nil
	}

	cacheKey := postsCacheKey(uuid, postType)
	if s.postsCache != nil {
		if raw, ok := s.postsCache.Get(ctx, cacheKey); ok {
			var cached cachedPostsPayload
			if err := json.Unmarshal([]byte(raw), &cached); err == nil {
				return slicePostsByLimit(cached.Items, limit), cached.FilteredSelfCount, nil
			}
		}
	}

	resp, err := s.remote.ListItemPosts(ctx, uuid, neodbsdk.ListPostsParams{
		Type: postType,
		Page: 1,
	})
	if err != nil {
		return []PostContextItem{}, 0, err
	}

	items := make([]PostContextItem, 0, len(resp.Data))
	filteredCount := 0
	for _, post := range resp.Data {
		var content string
		kind := string(postType)
		if postType == neodbsdk.PostTypeReview {
			content = strings.TrimSpace(post.ExtractReview())
		} else {
			content = strings.TrimSpace(post.ExtractComment())
			kind = string(neodbsdk.PostTypeComment)
		}
		if content == "" {
			continue
		}
		if s.isSelfReferencePost(post, content) {
			filteredCount++
			continue
		}

		rating, hasRating := post.ExtractRating()
		author := cmp.Or(strings.TrimSpace(post.Account.DisplayName), strings.TrimSpace(post.Account.Username))
		items = append(items, PostContextItem{
			PostID:          post.ID,
			Kind:            kind,
			Author:          author,
			AuthorAcct:      post.Account.Acct,
			Content:         content,
			Rating:          rating,
			HasRating:       hasRating,
			FavouritesCount: post.FavouritesCount,
			ReblogsCount:    post.ReblogsCount,
			RepliesCount:    post.RepliesCount,
			CreatedAt:       post.CreatedAt,
		})
	}

	slices.SortFunc(items, func(a, b PostContextItem) int {
		aScore := a.FavouritesCount + a.ReblogsCount*2
		bScore := b.FavouritesCount + b.ReblogsCount*2
		if c := cmp.Compare(bScore, aScore); c != 0 {
			return c
		}
		if c := cmp.Compare(len([]rune(b.Content)), len([]rune(a.Content))); c != 0 {
			return c
		}
		return b.CreatedAt.Compare(a.CreatedAt)
	})

	if s.postsCache != nil {
		if serialized, serErr := json.Marshal(cachedPostsPayload{
			Items:             items,
			FilteredSelfCount: filteredCount,
		}); serErr == nil {
			s.postsCache.Set(ctx, cacheKey, string(serialized), postsCacheTTL)
		}
	}

	return slicePostsByLimit(items, limit), filteredCount, nil
}

func (s *serviceImpl) invalidateNoMatchCache(ctx context.Context, albumID int64) {
	if s.postsCache == nil || albumID <= 0 {
		return
	}
	s.postsCache.Delete(ctx, noMatchCacheKey(albumID))
}

func noMatchCacheKey(albumID int64) string {
	return fmt.Sprintf("neodb:nomatch:%d", albumID)
}

func (s *serviceImpl) invalidatePostsCache(ctx context.Context, uuid string) {
	if s.postsCache == nil || strings.TrimSpace(uuid) == "" {
		return
	}
	s.postsCache.Delete(
		ctx,
		postsCacheKey(uuid, neodbsdk.PostTypeComment),
		postsCacheKey(uuid, neodbsdk.PostTypeReview),
	)
}

func postsCacheKey(uuid string, postType neodbsdk.PostType) string {
	kind := string(neodbsdk.PostTypeComment)
	if postType == neodbsdk.PostTypeReview {
		kind = string(neodbsdk.PostTypeReview)
	}
	return fmt.Sprintf("neodb:posts:%s:%s", kind, strings.TrimSpace(uuid))
}

func slicePostsByLimit(items []PostContextItem, limit int) []PostContextItem {
	if len(items) == 0 || limit <= 0 {
		return []PostContextItem{}
	}
	if len(items) <= limit {
		return slices.Clone(items)
	}
	return slices.Clone(items[:limit])
}

func (s *serviceImpl) isSelfReferencePost(post neodbsdk.Post, content string) bool {
	if isSelfSignatureText(content) || isSelfSignatureText(post.Text) || isSelfSignatureText(post.Content) {
		return true
	}
	if len(s.excludeHandles) == 0 {
		return false
	}

	acct := normalizeHandle(post.Account.Acct)
	username := normalizeHandle(post.Account.Username)
	for _, excluded := range s.excludeHandles {
		if excluded == "" {
			continue
		}
		if acct == excluded || username == excluded {
			return true
		}
	}
	return false
}

func isSelfSignatureText(raw string) bool {
	lower := strings.ToLower(raw)
	return strings.Contains(lower, "by：soniclens") ||
		strings.Contains(lower, "by: soniclens") ||
		strings.Contains(lower, "by:soniclens")
}

func buildSearchQueries(album *model.Album, customQuery string) []string {
	if trimmed := strings.TrimSpace(customQuery); trimmed != "" {
		return []string{trimmed}
	}
	queries := make([]string, 0, 2)
	albumName := strings.TrimSpace(album.Name)
	artistName := strings.TrimSpace(album.Artist)
	if albumName != "" {
		queries = append(queries, albumName)
	}
	if artistName != "" && albumName != "" && !strings.EqualFold(artistName, albumName) {
		queries = append(queries, artistName+" "+albumName)
	}
	return queries
}

func scoreCandidate(album *model.Album, item neodbsdk.Item) CandidateView {
	score := 0.0
	reasons := make([]string, 0, 4)

	albumNameNorm := normalizeCompareText(album.Name)
	artistNorm := normalizeCompareText(album.Artist)
	titleZH := item.LocalizedTitleZH()

	titleCandidates := []string{item.Title, item.DisplayTitle, titleZH}
	for _, lt := range item.LocalizedTitle {
		titleCandidates = append(titleCandidates, lt.Text)
	}

	bestTitleScore := 0.0
	for _, candidateTitle := range titleCandidates {
		norm := normalizeCompareText(candidateTitle)
		if norm == "" || albumNameNorm == "" {
			continue
		}
		if norm == albumNameNorm {
			bestTitleScore = 45
			break
		}
		if strings.Contains(norm, albumNameNorm) || strings.Contains(albumNameNorm, norm) {
			bestTitleScore = max(bestTitleScore, 25)
		}
	}
	if bestTitleScore > 0 {
		score += bestTitleScore
		if bestTitleScore >= 45 {
			reasons = append(reasons, "标题精确匹配")
		} else {
			reasons = append(reasons, "标题部分匹配")
		}
	}

	// 对非原专辑本身带有的 Tribute/Karaoke 衍生条目做降权处理。
	combinedLower := strings.ToLower(item.DisplayTitle + " " + item.Title + " " + item.Brief)
	albumLower := strings.ToLower(album.Name)
	for _, penaltyWord := range []string{"tribute", "karaoke", "致敬"} {
		if strings.Contains(combinedLower, penaltyWord) && !strings.Contains(albumLower, penaltyWord) {
			score -= 35
			reasons = append(reasons, "疑似致敬/翻唱衍生条目")
			break
		}
	}

	if artistNorm != "" && matchesArtist(artistNorm, item) {
		score += 30
		reasons = append(reasons, "艺人命中")
	}

	if year := extractYear(cmp.Or(album.OriginalReleaseDate, album.ReleaseDate)); year != "" {
		if slices.Contains(item.Tags, year) || strings.Contains(item.Brief, year) {
			score += 10
			reasons = append(reasons, "发行年份命中")
		}
	}

	if item.RatingCount > 0 {
		score += math.Log10(float64(item.RatingCount)+1) * 18
		reasons = append(reasons, fmt.Sprintf("%d人评分", item.RatingCount))
	}
	if item.Rating != nil && *item.Rating > 0 {
		score += 5
	}

	descZH := strings.TrimSpace(item.LocalizedDescriptionZH())
	if len([]rune(descZH)) >= 40 {
		score += 12
		reasons = append(reasons, "含详细中文介绍")
	} else if strings.TrimSpace(item.Brief) != "" {
		score += 5
	}

	return CandidateView{
		UUID:          item.UUID,
		Title:         cmp.Or(titleZH, item.Title),
		DisplayTitle:  cmp.Or(item.DisplayTitle, titleZH, item.Title),
		NeoDBURL:      resolveNeoDBWebURL(item.URL, item.UUID),
		CoverImageURL: item.CoverImageURL,
		Rating:        item.Rating,
		RatingCount:   item.RatingCount,
		Brief:         item.Brief,
		Score:         math.Round(score*100) / 100,
		MatchReasons:  reasons,
	}
}

func matchesArtist(artistNorm string, item neodbsdk.Item) bool {
	for _, credit := range item.Credits {
		if strings.Contains(normalizeCompareText(credit.Name), artistNorm) {
			return true
		}
	}
	for _, tag := range item.Tags {
		if normalizeCompareText(tag) == artistNorm {
			return true
		}
	}
	return strings.Contains(normalizeCompareText(item.DisplayTitle), artistNorm) ||
		strings.Contains(normalizeCompareText(item.Brief), artistNorm)
}

func buildAlbumNeoDBModel(
	albumID int64,
	remoteAlbum *neodbsdk.Album,
	confirmed bool,
	fetchedAt time.Time,
) *model.AlbumNeoDB {
	var rating float64
	if remoteAlbum.Rating != nil {
		rating = *remoteAlbum.Rating
	}

	extURLs := make([]string, 0, len(remoteAlbum.ExternalResources))
	for _, ext := range remoteAlbum.ExternalResources {
		if trimmed := strings.TrimSpace(ext.URL); trimmed != "" {
			extURLs = append(extURLs, trimmed)
		}
	}

	distJSON, _ := json.Marshal(remoteAlbum.RatingDistribution)
	tagsJSON, _ := json.Marshal(remoteAlbum.Tags)
	extJSON, _ := json.Marshal(extURLs)
	rawJSON, _ := json.Marshal(remoteAlbum)

	return &model.AlbumNeoDB{
		AlbumID:                albumID,
		NeoDBUUID:              remoteAlbum.UUID,
		NeoDBURL:               resolveNeoDBWebURL(remoteAlbum.URL, remoteAlbum.UUID),
		Confirmed:              confirmed,
		Title:                  cmp.Or(remoteAlbum.LocalizedTitleZH(), remoteAlbum.DisplayTitle, remoteAlbum.Title),
		Description:            remoteAlbum.LocalizedDescriptionZH(),
		Company:                strings.Join(remoteAlbum.Company, " / "),
		ReleaseDate:            remoteAlbum.ReleaseDate,
		Rating:                 rating,
		RatingCount:            remoteAlbum.RatingCount,
		RatingDistributionJSON: string(distJSON),
		TagsJSON:               string(tagsJSON),
		ExternalResourcesJSON:  string(extJSON),
		TrackList:              remoteAlbum.TrackList,
		RawJSON:                string(rawJSON),
		FetchedAt:              fetchedAt,
	}
}

func toAlbumNeoDBView(record *model.AlbumNeoDB) *AlbumNeoDBView {
	if record == nil {
		return nil
	}
	var dist []int
	if record.RatingDistributionJSON != "" {
		_ = json.Unmarshal([]byte(record.RatingDistributionJSON), &dist)
	}
	var tags []string
	if record.TagsJSON != "" {
		_ = json.Unmarshal([]byte(record.TagsJSON), &tags)
	}
	var extURLs []string
	if record.ExternalResourcesJSON != "" {
		_ = json.Unmarshal([]byte(record.ExternalResourcesJSON), &extURLs)
	}

	return &AlbumNeoDBView{
		ID:                 record.ID,
		AlbumID:            record.AlbumID,
		NeoDBUUID:          record.NeoDBUUID,
		NeoDBURL:           record.NeoDBURL,
		Confirmed:          record.Confirmed,
		Title:              record.Title,
		Description:        record.Description,
		Company:            record.Company,
		ReleaseDate:        record.ReleaseDate,
		Rating:             record.Rating,
		RatingCount:        record.RatingCount,
		RatingDistribution: nonNilSlice(dist),
		Tags:               nonNilSlice(tags),
		ExternalResources:  nonNilSlice(extURLs),
		TrackList:          record.TrackList,
		FetchedAt:          record.FetchedAt,
	}
}

func resolveNeoDBWebURL(itemURL, uuid string) string {
	trimmed := strings.TrimSpace(itemURL)
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		return trimmed
	}
	if trimmed != "" {
		return neodbWebBaseURL + "/" + strings.TrimLeft(trimmed, "/")
	}
	if uuid != "" {
		return neodbWebBaseURL + "/album/" + uuid
	}
	return ""
}

func normalizeCompareText(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func normalizeHandles(handles []string) []string {
	out := make([]string, 0, len(handles))
	for _, h := range handles {
		if normalized := normalizeHandle(h); normalized != "" {
			out = append(out, normalized)
		}
	}
	return out
}

func normalizeHandle(handle string) string {
	trimmed := strings.TrimSpace(strings.ToLower(handle))
	trimmed = strings.TrimPrefix(trimmed, "@")
	return trimmed
}

func extractYear(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) < 4 {
		return ""
	}
	prefix := trimmed[:4]
	for _, ch := range prefix {
		if ch < '0' || ch > '9' {
			return ""
		}
	}
	return prefix
}

func clampLimit(val, def, maxVal int) int {
	if val < 0 {
		return def
	}
	if val == 0 {
		return 0
	}
	return min(val, maxVal)
}

func nonNilSlice[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

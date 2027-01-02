package artistprofile

import (
	"cmp"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/lastfm"
	"github.com/vincentchyu/sonic-lens/core/objectstorage"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

var objectStorageGet = objectstorage.Get

// 外部依赖注入点：单测通过替换包级变量 stub Last.fm 与图片下载行为。
var (
	lastfmFetchArtistImages = lastfm.FetchArtistImages
	lastfmSearchArtistMBID  = lastfm.SearchArtistMBID
	downloadArtistImage     = downloadImageBytes
)

// artistImageDownloadTimeout 限制单张外部头像下载耗时，避免后台批量补齐被慢源拖死。
const artistImageDownloadTimeout = 10 * time.Second

// Service 定义艺术家资料服务接口。
type Service interface {
	ListProfiles(ctx context.Context, limit, offset int, keyword string) (ListResult, error)
	ListProfilesWithFilter(ctx context.Context, limit, offset int, keyword string, missingAvatarOnly bool) (
		ListResult, error,
	)
	ListProfilesWithOptions(
		ctx context.Context, limit, offset int, keyword string, missingAvatarOnly bool, sort string,
	) (ListResult, error)
	ListTopArtistSources(ctx context.Context, limit int) ([]string, error)
	ListTopArtistCandidates(ctx context.Context, limit int) ([]TopArtistCandidate, error)
	SearchArtistCandidates(ctx context.Context, keyword string, limit int) ([]TopArtistCandidate, error)
	UploadAvatar(ctx context.Context, artistName, imageData string) (*model.ArtistProfile, error)
	MergeProfilesIntoTopArtists(ctx context.Context, items []map[string]any) ([]map[string]any, error)
	// PreviewAvatars 优先从已保存的 avatar_source_meta 还原候选列表，未命中时再调用外部头像源。
	PreviewAvatars(ctx context.Context, artistName string) (*AvatarPreview, error)
	// PreviewAvatarsWithOptions 支持强制跳过本地存档，按配置顺序重新检索全部已启用头像源。
	PreviewAvatarsWithOptions(ctx context.Context, artistName string, forceRefresh bool) (*AvatarPreview, error)
	// FetchAvatar 保存用户选中的外部头像候选，或按配置优先级自动拉取高置信头像并转存对象存储。
	FetchAvatar(ctx context.Context, req AvatarFetchRequest) (*AvatarFetchResult, error)
	// BatchFetchAvatars 串行批量补齐头像，单条失败不中断。
	BatchFetchAvatars(ctx context.Context, artistNames []string, allowDeezerExactAuto bool) ([]AvatarFetchResult, error)
	// FetchBio 级联查询 Wikipedia / TheAudioDB 艺术家简介，支持仅预览或直接写入档案。
	FetchBio(ctx context.Context, profileID int64, req BioFetchRequest) (*BioFetchResult, error)
	// GetPublicDetail 按艺术家名或已确认别名返回面向客户端的关键详情（未建档时自动从曲库聚合）。
	GetPublicDetail(ctx context.Context, artistName string) (*PublicDetail, error)
	// GetPublicCatalogDigest 返回客户端艺术家目录快照的版本指纹，用于 ETag/304 校验。
	GetPublicCatalogDigest(ctx context.Context) (string, error)
	// GetPublicCatalog 返回供客户端本地快照缓存的精简艺术家目录（排除后台重字段）。
	GetPublicCatalog(ctx context.Context) (*PublicCatalog, error)
}

// TopArtistCandidate 描述带建档/头像/MBID 状态与热度统计的艺术家候选。
type TopArtistCandidate struct {
	ArtistName    string `json:"artist_name"`
	NormalizedKey string `json:"normalized_artist_key"`
	PlayCount     int64  `json:"play_count"`
	TrackCount    int64  `json:"track_count"`
	HasProfile    bool   `json:"has_profile"`
	ProfileID     int64  `json:"profile_id,omitempty"`
	ArtistMBID    string `json:"artist_mbid,omitempty"`
	HasAvatar     bool   `json:"has_avatar"`
	AvatarURL     string `json:"avatar_url,omitempty"`
}

type service struct{}

// ListItem 描述艺术家资料列表项。
type ListItem struct {
	ID                  int64  `json:"id"`
	ArtistName          string `json:"artist_name"`
	NormalizedArtistKey string `json:"normalized_artist_key"`
	ArtistMBID          string `json:"artist_mbid"`
	AvatarURL           string `json:"avatar_url"`
	AvatarMime          string `json:"avatar_mime"`
	AvatarObjectKey     string `json:"avatar_object_key"`
	// AvatarSourceMeta 携带最近一次外部头像拉取的原始响应 JSON，供后台溯源查看。
	AvatarSourceMeta string `json:"avatar_source_meta,omitempty"`
	Bio              string `json:"bio,omitempty"`
	BioSource        string `json:"bio_source,omitempty"`
	BioSourceURL     string `json:"bio_source_url,omitempty"`
	BioUpdatedAt     string `json:"bio_updated_at,omitempty"`
	BioMeta          string `json:"bio_meta,omitempty"`
	CreatedAt        string `json:"created_at"`
	UpdatedAt        string `json:"updated_at"`
}

// ListResult 描述艺术家资料分页结果。
type ListResult struct {
	Items []ListItem `json:"items"`
	Total int64      `json:"total"`
}

// NewService 创建艺术家资料服务。
func NewService() Service {
	return &service{}
}

func (s *service) ListProfiles(ctx context.Context, limit, offset int, keyword string) (ListResult, error) {
	return s.ListProfilesWithFilter(ctx, limit, offset, keyword, false)
}

func (s *service) ListProfilesWithFilter(
	ctx context.Context, limit, offset int, keyword string, missingAvatarOnly bool,
) (ListResult, error) {
	return s.ListProfilesWithOptions(ctx, limit, offset, keyword, missingAvatarOnly, "")
}

func (s *service) ListProfilesWithOptions(
	ctx context.Context, limit, offset int, keyword string, missingAvatarOnly bool, sort string,
) (ListResult, error) {
	rows, total, err := model.ListArtistProfilesWithOptions(ctx, limit, offset, keyword, missingAvatarOnly, sort)
	if err != nil {
		return ListResult{}, err
	}
	items := make([]ListItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, buildListItem(row))
	}
	return ListResult{Items: items, Total: total}, nil
}

func (s *service) ListTopArtistSources(ctx context.Context, limit int) ([]string, error) {
	candidates, err := s.ListTopArtistCandidates(ctx, limit)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(candidates))
	for _, c := range candidates {
		names = append(names, c.ArtistName)
	}
	slices.Sort(names)
	return names, nil
}

// ListTopArtistCandidates 汇总播放榜与收歌榜的热门艺术家候选，并标注是否已上传头像。
func (s *service) ListTopArtistCandidates(ctx context.Context, limit int) ([]TopArtistCandidate, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}

	rows, err := model.ListArtistCandidatesFromTracks(ctx, limit)
	if err != nil {
		return nil, err
	}

	// 兼容空 track 表或历史数据仅在快照表中的场景
	if len(rows) == 0 {
		plays, playErr := model.GetTopArtistsByPlayCount(ctx, limit)
		if playErr != nil && !isLegacyDashboardSchemaError(playErr) {
			return nil, playErr
		}
		tracks, trackErr := model.GetTopArtistsByTrackCount(ctx, limit)
		if trackErr != nil && !isLegacyDashboardSchemaError(trackErr) {
			return nil, trackErr
		}
		seen := make(map[string]struct{}, len(plays)+len(tracks))
		appendFallback := func(items []map[string]any) {
			for _, item := range items {
				name := strings.TrimSpace(topArtistResponseArtistName(item["artist"]))
				key := model.NormalizeArtistProfileKey(name)
				if key == "" {
					continue
				}
				if _, ok := seen[key]; ok {
					continue
				}
				seen[key] = struct{}{}
				rows = append(rows, model.ArtistCandidateRow{ArtistName: name})
				if len(rows) >= limit {
					return
				}
			}
		}
		appendFallback(plays)
		if len(rows) < limit {
			appendFallback(tracks)
		}
	}

	return s.enrichArtistCandidates(ctx, rows, true)
}

// SearchArtistCandidates 按关键字检索全曲库艺术家候选并补齐建档/头像/MBID 状态。
func (s *service) SearchArtistCandidates(ctx context.Context, keyword string, limit int) ([]TopArtistCandidate, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	rows, err := model.SearchArtistCandidatesFromTracks(ctx, keyword, limit)
	if err != nil {
		return nil, err
	}
	return s.enrichArtistCandidates(ctx, rows, true)
}

func (s *service) enrichArtistCandidates(
	ctx context.Context, rows []model.ArtistCandidateRow, sortByStatus bool,
) ([]TopArtistCandidate, error) {
	aliases, err := model.ListConfirmedArtistAliases(ctx)
	if err != nil {
		return nil, err
	}
	aliasNames := make(map[string]string, len(aliases))
	for _, alias := range aliases {
		if alias.Scope == model.ArtistAliasScopeAlbumArtist {
			continue
		}
		aliasNames[model.NormalizeArtistProfileKey(alias.AliasName)] = strings.TrimSpace(alias.CanonicalName)
	}

	// 将已生效且作用于曲目艺术家的别名候选折叠到规范名，避免误报为未建档。
	merged := make(map[string]model.ArtistCandidateRow, len(rows))
	order := make([]string, 0, len(rows))
	for _, row := range rows {
		name := strings.TrimSpace(row.ArtistName)
		key := model.NormalizeArtistProfileKey(name)
		if canonical := aliasNames[key]; canonical != "" {
			name = canonical
			key = model.NormalizeArtistProfileKey(canonical)
		}
		if key == "" {
			continue
		}
		if current, ok := merged[key]; ok {
			current.PlayCount += row.PlayCount
			current.TrackCount += row.TrackCount
			merged[key] = current
			continue
		}
		row.ArtistName = name
		merged[key] = row
		order = append(order, key)
	}
	rows = make([]model.ArtistCandidateRow, 0, len(order))
	names := make([]string, 0, len(order))
	for _, key := range order {
		row := merged[key]
		rows = append(rows, row)
		names = append(names, row.ArtistName)
	}
	profiles, err := model.GetArtistProfilesByNames(ctx, names)
	if err != nil && !isLegacyDashboardSchemaError(err) {
		return nil, err
	}

	result := make([]TopArtistCandidate, 0, len(rows))
	for _, r := range rows {
		key := model.NormalizeArtistProfileKey(r.ArtistName)
		cand := TopArtistCandidate{
			ArtistName:    r.ArtistName,
			NormalizedKey: key,
			PlayCount:     r.PlayCount,
			TrackCount:    r.TrackCount,
		}
		if p, ok := profiles[key]; ok {
			cand.HasProfile = true
			cand.ProfileID = p.ID
			cand.ArtistMBID = strings.TrimSpace(p.ArtistMBID)
			avatarURL := strings.TrimSpace(p.AvatarURL)
			objectKey := strings.TrimSpace(p.AvatarObjectKey)
			if avatarURL == "" && objectKey != "" {
				if provider := objectStorageGet(); provider != nil {
					avatarURL = strings.TrimSpace(provider.GetObjectCDNURL(objectKey))
				}
			}
			if avatarURL != "" || objectKey != "" {
				cand.HasAvatar = true
				cand.AvatarURL = objectstorage.BuildPublicURL(avatarURL)
			}
		}
		result = append(result, cand)
	}

	if sortByStatus {
		sortArtistCandidates(result)
	}
	return result, nil
}

// artistCandidateSortRank 返回艺术家候选排序分组：未建档无头像 -> 已建档无头像 -> 已建档有头像。
func artistCandidateSortRank(c TopArtistCandidate) int {
	if !c.HasAvatar {
		if !c.HasProfile {
			return 0
		}
		return 1
	}
	return 2
}

// sortArtistCandidates 按「未建档无头像 - 已建档无头像 - 已建档有头像」排序，同组内按播放数、曲目数降序及名称升序排列。
func sortArtistCandidates(candidates []TopArtistCandidate) {
	slices.SortFunc(
		candidates, func(a, b TopArtistCandidate) int {
			return cmp.Or(
				cmp.Compare(artistCandidateSortRank(a), artistCandidateSortRank(b)),
				cmp.Compare(b.PlayCount, a.PlayCount),
				cmp.Compare(b.TrackCount, a.TrackCount),
				strings.Compare(a.ArtistName, b.ArtistName),
			)
		},
	)
}

func (s *service) UploadAvatar(ctx context.Context, artistName, imageData string) (*model.ArtistProfile, error) {
	artistName = strings.TrimSpace(artistName)
	if artistName == "" {
		return nil, fmt.Errorf("artist name is required")
	}
	provider := objectStorageGet()
	if provider == nil {
		return nil, fmt.Errorf("object storage is not enabled")
	}
	payload, mimeType, err := decodeImageData(imageData)
	if err != nil {
		return nil, err
	}
	objectKey := buildAvatarObjectKey(artistName, payload)
	if objectKey == "" {
		return nil, fmt.Errorf("build artist avatar object key failed")
	}
	if err := provider.UploadBytesToObject(ctx, objectKey, payload, mimeType); err != nil {
		return nil, err
	}
	profile := &model.ArtistProfile{
		ArtistName:          artistName,
		NormalizedArtistKey: model.NormalizeArtistProfileKey(artistName),
		AvatarMime:          mimeType,
		AvatarObjectKey:     objectKey,
		AvatarURL:           strings.TrimSpace(provider.GetObjectCDNURL(objectKey)),
	}
	if err := model.UpsertArtistProfile(ctx, profile); err != nil {
		return nil, err
	}
	return profile, nil
}

func (s *service) MergeProfilesIntoTopArtists(
	ctx context.Context, items []map[string]any,
) ([]map[string]any, error) {
	if len(items) == 0 {
		return items, nil
	}
	profiles, err := model.GetArtistProfilesByNames(ctx, collectTopArtistNames(items))
	if err != nil {
		if isLegacyDashboardSchemaError(err) {
			return items, nil
		}
		return nil, err
	}
	for _, item := range items {
		item["avatar_url"] = ""
		item["avatar_mime"] = ""
		item["avatar_object_key"] = ""
		artistName := topArtistResponseArtistName(item["artist"])
		profile, ok := profiles[model.NormalizeArtistProfileKey(artistName)]
		if !ok {
			continue
		}
		avatarURL := strings.TrimSpace(profile.AvatarURL)
		if avatarURL == "" && strings.TrimSpace(profile.AvatarObjectKey) != "" {
			if provider := objectStorageGet(); provider != nil {
				avatarURL = provider.GetObjectCDNURL(profile.AvatarObjectKey)
			}
		}
		item["avatar_url"] = objectstorage.BuildPublicURL(avatarURL)
		item["avatar_mime"] = profile.AvatarMime
		item["avatar_object_key"] = profile.AvatarObjectKey
	}
	return items, nil
}

func buildListItem(profile model.ArtistProfile) ListItem {
	avatarURL := strings.TrimSpace(profile.AvatarURL)
	if avatarURL == "" && strings.TrimSpace(profile.AvatarObjectKey) != "" {
		if provider := objectStorageGet(); provider != nil {
			avatarURL = strings.TrimSpace(provider.GetObjectCDNURL(profile.AvatarObjectKey))
		}
	}
	bioUpdatedAt := ""
	if profile.BioUpdatedAt != nil && !profile.BioUpdatedAt.IsZero() {
		bioUpdatedAt = profile.BioUpdatedAt.Format(timeLayout)
	}
	return ListItem{
		ID:                  profile.ID,
		ArtistName:          profile.ArtistName,
		NormalizedArtistKey: profile.NormalizedArtistKey,
		ArtistMBID:          profile.ArtistMBID,
		AvatarURL:           objectstorage.BuildPublicURL(avatarURL),
		AvatarMime:          profile.AvatarMime,
		AvatarObjectKey:     profile.AvatarObjectKey,
		AvatarSourceMeta:    profile.AvatarSourceMeta,
		Bio:                 profile.Bio,
		BioSource:           profile.BioSource,
		BioSourceURL:        profile.BioSourceURL,
		BioUpdatedAt:        bioUpdatedAt,
		BioMeta:             profile.BioMeta,
		CreatedAt:           profile.CreatedAt.Format(timeLayout),
		UpdatedAt:           profile.UpdatedAt.Format(timeLayout),
	}
}

const timeLayout = "2006-01-02 15:04:05"

func collectTopArtistNames(items []map[string]any) []string {
	seen := make(map[string]struct{}, len(items))
	result := make([]string, 0, len(items))
	for _, item := range items {
		artistName := topArtistResponseArtistName(item["artist"])
		key := model.NormalizeArtistProfileKey(artistName)
		if key == "" {
			continue
		}
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, artistName)
	}
	return result
}

func topArtistResponseArtistName(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case []byte:
		return string(typed)
	default:
		return ""
	}
}

func decodeImageData(raw string) ([]byte, string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, "", fmt.Errorf("image data is required")
	}
	payload := raw
	mimeType := ""
	if strings.HasPrefix(raw, "data:") {
		commaIdx := strings.Index(raw, ",")
		if commaIdx <= 5 || commaIdx >= len(raw)-1 {
			return nil, "", fmt.Errorf("invalid image data url")
		}
		header := raw[5:commaIdx]
		payload = raw[commaIdx+1:]
		parts := strings.Split(header, ";")
		mimeType = strings.TrimSpace(parts[0])
		if mimeType == "" {
			mimeType = "application/octet-stream"
		}
	}
	decoded, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		decoded, err = base64.RawStdEncoding.DecodeString(payload)
		if err != nil {
			return nil, "", fmt.Errorf("decode image data failed: %w", err)
		}
	}
	if len(decoded) == 0 {
		return nil, "", fmt.Errorf("image data is empty")
	}
	if mimeType == "" || mimeType == "application/octet-stream" {
		mimeType = strings.TrimSpace(http.DetectContentType(decoded))
	}
	if !strings.HasPrefix(mimeType, "image/") {
		return nil, "", fmt.Errorf("unsupported image mime type: %s", mimeType)
	}
	return decoded, mimeType, nil
}

func buildAvatarObjectKey(artistName string, payload []byte) string {
	normalizedKey := model.NormalizeArtistProfileKey(artistName)
	if normalizedKey == "" || len(payload) == 0 {
		return ""
	}
	sum := sha1.Sum(append([]byte(normalizedKey+":"), payload...))
	return objectstorage.JoinObjectKey(common.ObjectBucketArtist, "v1", "originals", hex.EncodeToString(sum[:]))
}

func isLegacyDashboardSchemaError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "artist_profile") && (strings.Contains(msg, "no such table") || strings.Contains(
		msg, "doesn't exist",
	) || strings.Contains(msg, "unknown column"))
}

// PreviewAvatars 优先读取本地已保存的 avatar_source_meta 还原候选，未命中时再实时检索外部头像源。
func (s *service) PreviewAvatars(ctx context.Context, artistName string) (*AvatarPreview, error) {
	return s.PreviewAvatarsWithOptions(ctx, artistName, false)
}

// PreviewAvatarsWithOptions 在 forceRefresh=false 时优先读取数据库存档；
// 为 true 或存档缺失/不可解析时按配置顺序遍历全部已启用的 AvatarSourceProvider 汇总候选列表。
func (s *service) PreviewAvatarsWithOptions(ctx context.Context, artistName string, forceRefresh bool) (
	*AvatarPreview, error,
) {
	artistName = strings.TrimSpace(artistName)
	if artistName == "" {
		return nil, fmt.Errorf("艺术家名称不能为空")
	}

	normalizedKey := model.NormalizeArtistProfileKey(artistName)
	existing, _ := model.GetArtistProfileByNormalizedKey(ctx, normalizedKey)
	if !forceRefresh {
		if cached, ok := buildPreviewFromSavedMeta(artistName, existing); ok {
			return cached, nil
		}
	}
	mbid := ""
	if existing != nil {
		mbid = strings.TrimSpace(existing.ArtistMBID)
	}

	providers := avatarProvidersFactory()
	preview := &AvatarPreview{
		ArtistName: artistName,
		MBID:       mbid,
		Providers:  make([]common.ArtistAvatarSource, 0, len(providers)),
		Candidates: make([]AvatarCandidate, 0),
	}
	rawParts := make(map[string]any, len(providers))

	for _, provider := range providers {
		if provider == nil {
			continue
		}
		preview.Providers = append(preview.Providers, provider.Name())
		if !provider.Enabled() {
			preview.SourceErrors = append(
				preview.SourceErrors, AvatarSourceError{
					Source: provider.Name(),
					Reason: "未配置或已禁用，已自动跳过",
				},
			)
			continue
		}
		res, err := provider.Search(
			ctx, AvatarQuery{
				ArtistName: artistName,
				MBID:       mbid,
				Limit:      8,
			},
		)
		if err != nil {
			preview.SourceErrors = append(
				preview.SourceErrors, AvatarSourceError{
					Source: provider.Name(),
					Reason: err.Error(),
				},
			)
			continue
		}
		if res == nil {
			continue
		}
		if preview.MBID == "" && strings.TrimSpace(res.MBID) != "" {
			preview.MBID = strings.TrimSpace(res.MBID)
		}
		preview.Candidates = append(preview.Candidates, res.Candidates...)
		if strings.TrimSpace(res.RawJSON) != "" {
			rawParts[string(provider.Name())] = res.RawJSON
		}
	}

	if len(rawParts) > 0 {
		preview.RawJSON = joinRawPayloads(rawParts)
	}
	return preview, nil
}

func joinRawPayloads(parts map[string]any) string {
	var builder strings.Builder
	keys := make([]string, 0, len(parts))
	for k := range parts {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	builder.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			builder.WriteByte(',')
		}
		builder.WriteString(fmt.Sprintf("%q:", k))
		raw, _ := parts[k].(string)
		if strings.TrimSpace(raw) != "" && strings.HasPrefix(strings.TrimSpace(raw), "{") {
			builder.WriteString(raw)
		} else {
			builder.WriteString(fmt.Sprintf("%q", raw))
		}
	}
	builder.WriteByte('}')
	return builder.String()
}

// FetchAvatar 转存外部头像到对象存储并写入档案。
// 显式传入 CandidateURL 时强制执行域名白名单校验；否则按配置优先级自动检索高置信候选。
func (s *service) FetchAvatar(ctx context.Context, req AvatarFetchRequest) (*AvatarFetchResult, error) {
	artistName := strings.TrimSpace(req.ArtistName)
	if artistName == "" {
		return nil, fmt.Errorf("艺术家名称不能为空")
	}

	normalizedKey := model.NormalizeArtistProfileKey(artistName)
	existing, err := model.GetArtistProfileByNormalizedKey(ctx, normalizedKey)
	if !req.Overwrite && err == nil && strings.TrimSpace(existing.AvatarObjectKey) != "" {
		return &AvatarFetchResult{
			ArtistName: artistName,
			Status:     "skipped_existing",
			Reason:     "档案已有头像，如需换图请在弹窗中主动选择覆盖或手动上传",
			AvatarURL:  objectstorage.BuildPublicURL(existing.AvatarURL),
		}, nil
	}

	mbid := ""
	if existing != nil {
		mbid = strings.TrimSpace(existing.ArtistMBID)
	}

	targetURL := strings.TrimSpace(req.CandidateURL)
	chosenSource := common.ParseArtistAvatarSource(string(req.Source))
	rawJSON := strings.TrimSpace(req.RawJSON)

	if targetURL == "" {
		candidate, providerRaw, providerMBID, status, reason := s.pickAutoAvatarCandidate(
			ctx, artistName, mbid, req.AllowDeezerExactAuto,
		)
		if status != "" {
			return &AvatarFetchResult{
				ArtistName: artistName,
				Status:     status,
				Source:     chosenSource,
				Reason:     reason,
			}, nil
		}
		targetURL = candidate.URL
		chosenSource = candidate.Source
		rawJSON = providerRaw
		if mbid == "" && strings.TrimSpace(providerMBID) != "" {
			mbid = strings.TrimSpace(providerMBID)
		}
	}

	if !isAllowedAvatarImageURL(targetURL) {
		return &AvatarFetchResult{
			ArtistName: artistName,
			Status:     "failed",
			Source:     chosenSource,
			Reason:     fmt.Sprintf("不支持的外部头像 URL 域名：%s", targetURL),
		}, nil
	}

	dlCtx, cancel := context.WithTimeout(ctx, artistImageDownloadTimeout)
	defer cancel()
	payload, mimeType, err := downloadArtistImage(dlCtx, targetURL)
	if err != nil {
		return &AvatarFetchResult{
			ArtistName: artistName,
			Status:     "failed",
			Source:     chosenSource,
			Reason:     fmt.Sprintf("下载外部头像失败：%v", err),
		}, nil
	}

	provider := objectStorageGet()
	if provider == nil {
		return nil, fmt.Errorf("对象存储未启用，无法转存外部头像")
	}
	objectKey := buildAvatarObjectKey(artistName, payload)
	if objectKey == "" {
		return nil, fmt.Errorf("构建艺术家头像对象存储 Key 失败")
	}
	if err := provider.UploadBytesToObject(ctx, objectKey, payload, mimeType); err != nil {
		return nil, err
	}

	sourceMeta := buildAvatarSourceMeta(chosenSource, mbid, targetURL, rawJSON)
	profile := &model.ArtistProfile{
		ArtistName:          artistName,
		NormalizedArtistKey: normalizedKey,
		ArtistMBID:          mbid,
		AvatarMime:          mimeType,
		AvatarObjectKey:     objectKey,
		AvatarURL:           strings.TrimSpace(provider.GetObjectCDNURL(objectKey)),
		AvatarSourceMeta:    sourceMeta,
	}
	if err := model.UpsertArtistProfile(ctx, profile); err != nil {
		return nil, err
	}

	return &AvatarFetchResult{
		ArtistName: artistName,
		Status:     "fetched",
		Source:     chosenSource,
		AvatarURL:  objectstorage.BuildPublicURL(profile.AvatarURL),
	}, nil
}

// pickAutoAvatarCandidate 在批量/自动模式下按配置顺序挑选高置信头像候选。
// 按 MBID 精确匹配的源直接自动采用；按名检索的 Deezer 源默认返回 needs_review 防同名错配。
func (s *service) pickAutoAvatarCandidate(
	ctx context.Context, artistName, mbid string, allowDeezerExactAuto bool,
) (*AvatarCandidate, string, string, string, string) {
	providers := avatarProvidersFactory()
	var sawReviewable bool
	var lastErr string

	for _, provider := range providers {
		if provider == nil || !provider.Enabled() {
			continue
		}
		res, err := provider.Search(
			ctx, AvatarQuery{
				ArtistName: artistName,
				MBID:       mbid,
				Limit:      5,
			},
		)
		if err != nil {
			lastErr = fmt.Sprintf("%s: %s", provider.Name(), err.Error())
			continue
		}
		if res == nil || len(res.Candidates) == 0 {
			continue
		}
		if provider.SupportsExactMBID() {
			best := res.Candidates[0]
			return &best, res.RawJSON, res.MBID, "", ""
		}
		// 非 MBID 精确源（如 Deezer）默认要求人工确认；开启 allowDeezerExactAuto 且首位精确同名时自动入库。
		if allowDeezerExactAuto && res.Candidates[0].ExactMatch {
			best := res.Candidates[0]
			return &best, res.RawJSON, res.MBID, "", ""
		}
		sawReviewable = true
	}

	if sawReviewable {
		return nil, "", "", "needs_review", "仅命中按名检索候选（如 Deezer），请打开预览弹窗确认是否为本人"
	}
	if lastErr == "" {
		lastErr = "无可用的外部头像数据源"
	}
	return nil, "", "", "failed", lastErr
}

// BatchFetchAvatars 串行批量补齐头像以遵守外部源速率限制，单条失败不中断整批。
func (s *service) BatchFetchAvatars(
	ctx context.Context, artistNames []string, allowDeezerExactAuto bool,
) ([]AvatarFetchResult, error) {
	if objectStorageGet() == nil {
		return nil, fmt.Errorf("对象存储未启用，无法转存外部头像")
	}
	results := make([]AvatarFetchResult, 0, len(artistNames))
	for _, name := range artistNames {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		result, err := s.FetchAvatar(
			ctx, AvatarFetchRequest{
				ArtistName:           name,
				AllowDeezerExactAuto: allowDeezerExactAuto,
			},
		)
		if err != nil {
			results = append(results, AvatarFetchResult{ArtistName: name, Status: "failed", Reason: err.Error()})
			continue
		}
		results = append(results, *result)
	}
	return results, nil
}

// downloadImageBytes 下载图片并校验 Content-Type 必须为 image/*，返回字节与 MIME。
func downloadImageBytes(ctx context.Context, rawURL string) ([]byte, string, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil, "", fmt.Errorf("图片 URL 为空")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	contentType, _, _ := strings.Cut(strings.TrimSpace(resp.Header.Get("Content-Type")), ";")
	contentType = strings.TrimSpace(contentType)
	if !strings.HasPrefix(strings.ToLower(contentType), "image/") {
		return nil, "", fmt.Errorf("非图片响应 Content-Type: %s", contentType)
	}
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	if err != nil {
		return nil, "", err
	}
	if len(payload) == 0 {
		return nil, "", fmt.Errorf("图片内容为空")
	}
	detectedMime := http.DetectContentType(payload)
	if !strings.HasPrefix(detectedMime, "image/") {
		return nil, "", fmt.Errorf("非图片内容: %s", detectedMime)
	}
	// 以实际嗅探到的 MIME 为准，避免远端响应头伪造或与内容不符。
	return payload, detectedMime, nil
}

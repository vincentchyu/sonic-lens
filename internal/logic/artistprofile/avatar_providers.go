package artistprofile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/config"
	"github.com/vincentchyu/sonic-lens/core/deezer"
	"github.com/vincentchyu/sonic-lens/core/fanarttv"
	"github.com/vincentchyu/sonic-lens/core/lastfm"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

// AvatarQuery 封装单次外部头像源检索的输入上下文。
type AvatarQuery struct {
	ArtistName string
	MBID       string
	Limit      int
}

// AvatarCandidate 描述任意头像源返回的标准化候选图片，供预览弹窗与批量调度统一消费。
type AvatarCandidate struct {
	Source           common.ArtistAvatarSource `json:"source"`
	SourceArtistName string                    `json:"source_artist_name,omitempty"`
	SourceArtistID   string                    `json:"source_artist_id,omitempty"`
	Size             string                    `json:"size"`
	Likes            int                       `json:"likes,omitempty"`
	Fans             int                       `json:"fans,omitempty"`
	URL              string                    `json:"url"`
	ExactMatch       bool                      `json:"exact_match"`
	MBIDSource       string                    `json:"mbid_source,omitempty"`
}

// AvatarProviderResult 表示单个头像源实现的检索结果与原始溯源 JSON。
type AvatarProviderResult struct {
	Source     common.ArtistAvatarSource
	MBID       string
	MBIDSource string
	Candidates []AvatarCandidate
	RawJSON    string
}

// AvatarSourceError 记录某个数据源在多源级联中的失败原因（不阻断其他源返回）。
type AvatarSourceError struct {
	Source common.ArtistAvatarSource `json:"source"`
	Reason string                    `json:"reason"`
}

// AvatarPreview 表示多源预览结果：按配置顺序汇总各源候选与错误、原始溯源快照。
type AvatarPreview struct {
	ArtistName   string                      `json:"artist_name"`
	MBID         string                      `json:"mbid"`
	Providers    []common.ArtistAvatarSource `json:"providers"`
	Candidates   []AvatarCandidate           `json:"candidates"`
	SourceErrors []AvatarSourceError         `json:"source_errors,omitempty"`
	RawJSON      string                      `json:"raw_json,omitempty"`
}

// AvatarFetchRequest 描述单次头像保存/补齐请求。
// 若 CandidateURL 非空，则直接校验白名单后下载该候选；否则按配置优先级自动检索选取。
type AvatarFetchRequest struct {
	ArtistName           string                    `json:"artist_name"`
	Source               common.ArtistAvatarSource `json:"source,omitempty"`
	CandidateURL         string                    `json:"candidate_url,omitempty"`
	Size                 string                    `json:"size,omitempty"`
	RawJSON              string                    `json:"raw_json,omitempty"`
	Overwrite            bool                      `json:"overwrite,omitempty"`
	AllowDeezerExactAuto bool                      `json:"allow_deezer_exact_auto,omitempty"`
}

// AvatarFetchResult 表示单个艺术家的头像补齐结果。
type AvatarFetchResult struct {
	ArtistName string                    `json:"artist_name"`
	Status     string                    `json:"status"` // fetched / skipped_existing / needs_review / failed
	Source     common.ArtistAvatarSource `json:"source,omitempty"`
	Reason     string                    `json:"reason,omitempty"`
	AvatarURL  string                    `json:"avatar_url,omitempty"`
}

// AvatarSourceProvider 定义可插拔的外部艺术家头像源接口。
// 新增头像源只需实现该接口并在 buildConfiguredAvatarProviders 中注册。
type AvatarSourceProvider interface {
	Name() common.ArtistAvatarSource
	Enabled() bool
	// SupportsExactMBID 标识该源是否基于权威 MBID 精确匹配（用于批量模式决定是否可自动入库）。
	SupportsExactMBID() bool
	Search(ctx context.Context, query AvatarQuery) (*AvatarProviderResult, error)
}

// allowedAvatarHostSuffixes 定义允许服务端代为下载转存的外部图片 CDN 域名白名单（防范 SSRF）。
var allowedAvatarHostSuffixes = []string{
	"fanart.tv",
	"dzcdn.net",
	"deezer.com",
	"fastly.net",
	"last.fm",
}

func isAllowedAvatarImageURL(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "https" && scheme != "http" {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "" {
		return false
	}
	for _, suffix := range allowedAvatarHostSuffixes {
		if host == suffix || strings.HasSuffix(host, "."+suffix) {
			return true
		}
	}
	return false
}

// avatarProvidersFactory 允许单测注入自定义 Provider 列表而不依赖外部网络与全局配置。
var avatarProvidersFactory = buildConfiguredAvatarProviders

func buildConfiguredAvatarProviders() []AvatarSourceProvider {
	cfg := config.ConfigObj.ArtistAvatar
	order := cfg.ResolvedProviders()
	providers := make([]AvatarSourceProvider, 0, len(order))
	for _, name := range order {
		switch name {
		case common.ArtistAvatarSourceFanartTV:
			providers = append(providers, &fanarttvAvatarProvider{client: fanarttv.NewClient(cfg.FanartTV)})
		case common.ArtistAvatarSourceDeezer:
			providers = append(providers, &deezerAvatarProvider{client: deezer.NewClient(cfg.Deezer)})
		case common.ArtistAvatarSourceLastfm:
			providers = append(providers, &lastfmAvatarProvider{})
		}
	}
	return providers
}

type fanarttvAvatarProvider struct {
	client *fanarttv.Client
}

func (p *fanarttvAvatarProvider) Name() common.ArtistAvatarSource {
	return common.ArtistAvatarSourceFanartTV
}

func (p *fanarttvAvatarProvider) Enabled() bool {
	return p != nil && p.client != nil && p.client.Enabled()
}

func (p *fanarttvAvatarProvider) SupportsExactMBID() bool { return true }

func (p *fanarttvAvatarProvider) Search(ctx context.Context, query AvatarQuery) (*AvatarProviderResult, error) {
	if !p.Enabled() {
		return nil, fanarttv.ErrNotConfigured
	}
	mbid := strings.TrimSpace(query.MBID)
	if mbid == "" {
		return nil, errors.New("档案缺少 artist_mbid，跳过 Fanart.tv 精确查询")
	}
	res, err := p.client.GetArtistImages(ctx, mbid)
	if err != nil {
		return nil, err
	}
	if len(res.ArtistThumb) == 0 {
		return nil, fanarttv.ErrNotFound
	}
	candidates := make([]AvatarCandidate, 0, len(res.ArtistThumb))
	for _, item := range res.ArtistThumb {
		candidates = append(candidates, AvatarCandidate{
			Source:           common.ArtistAvatarSourceFanartTV,
			SourceArtistName: res.Name,
			SourceArtistID:   item.ID,
			Size:             "artistthumb",
			Likes:            item.LikesCount(),
			URL:              item.URL,
			ExactMatch:       true,
			MBIDSource:       "profile",
		})
	}
	rawJSON := ""
	if encoded, err := json.Marshal(res); err == nil {
		rawJSON = string(encoded)
	}
	return &AvatarProviderResult{
		Source:     common.ArtistAvatarSourceFanartTV,
		MBID:       mbid,
		MBIDSource: "profile",
		Candidates: candidates,
		RawJSON:    rawJSON,
	}, nil
}

type deezerAvatarProvider struct {
	client *deezer.Client
}

func (p *deezerAvatarProvider) Name() common.ArtistAvatarSource {
	return common.ArtistAvatarSourceDeezer
}

func (p *deezerAvatarProvider) Enabled() bool {
	return p != nil && p.client != nil && p.client.Enabled()
}

func (p *deezerAvatarProvider) SupportsExactMBID() bool { return false }

func (p *deezerAvatarProvider) Search(ctx context.Context, query AvatarQuery) (*AvatarProviderResult, error) {
	if !p.Enabled() {
		return nil, deezer.ErrDisabled
	}
	limit := query.Limit
	if limit <= 0 {
		limit = 8
	}
	res, err := p.client.SearchArtists(ctx, query.ArtistName, limit)
	if err != nil {
		return nil, err
	}
	targetKey := model.NormalizeArtistProfileKey(query.ArtistName)
	candidates := make([]AvatarCandidate, 0, len(res.Data))
	for _, item := range res.Data {
		bestURL, size := item.BestPictureURL()
		if bestURL == "" {
			continue
		}
		candidates = append(candidates, AvatarCandidate{
			Source:           common.ArtistAvatarSourceDeezer,
			SourceArtistName: item.Name,
			SourceArtistID:   strconv.FormatInt(item.ID, 10),
			Size:             size,
			Fans:             item.NbFan,
			URL:              bestURL,
			ExactMatch:       targetKey != "" && model.NormalizeArtistProfileKey(item.Name) == targetKey,
		})
	}
	if len(candidates) == 0 {
		return nil, fmt.Errorf("deezer 未找到「%s」的可用头像", query.ArtistName)
	}
	rawJSON := ""
	if encoded, err := json.Marshal(res); err == nil {
		rawJSON = string(encoded)
	}
	return &AvatarProviderResult{
		Source:     common.ArtistAvatarSourceDeezer,
		Candidates: candidates,
		RawJSON:    rawJSON,
	}, nil
}

// lastfmAvatarProvider 保留 Last.fm 头像实现（供后续开通 Pro 账号时通过配置直接启用）。
type lastfmAvatarProvider struct{}

func (p *lastfmAvatarProvider) Name() common.ArtistAvatarSource {
	return common.ArtistAvatarSourceLastfm
}

func (p *lastfmAvatarProvider) Enabled() bool { return true }

func (p *lastfmAvatarProvider) SupportsExactMBID() bool { return true }

func (p *lastfmAvatarProvider) Search(ctx context.Context, query AvatarQuery) (*AvatarProviderResult, error) {
	mbid := strings.TrimSpace(query.MBID)
	mbidSource := "profile"
	if mbid == "" {
		foundMBID, _, err := lastfmSearchArtistMBID(ctx, query.ArtistName)
		if err != nil {
			return nil, fmt.Errorf("档案无 MBID 且 Last.fm 检索失败：%w", err)
		}
		mbid = foundMBID
		mbidSource = "lastfm_search"
	}
	images, rawResult, err := lastfmFetchArtistImages(ctx, mbid, query.ArtistName)
	if err != nil {
		return nil, fmt.Errorf("拉取 Last.fm 艺术家信息失败：%w", err)
	}
	if len(images) == 0 {
		return nil, fmt.Errorf("Last.fm 未收录「%s」的艺术家头像", query.ArtistName)
	}
	candidates := make([]AvatarCandidate, 0, len(images))
	for _, img := range images {
		candidates = append(candidates, AvatarCandidate{
			Source:           common.ArtistAvatarSourceLastfm,
			SourceArtistName: query.ArtistName,
			Size:             img.Size,
			URL:              strings.TrimSpace(img.URL),
			ExactMatch:       mbidSource == "profile",
			MBIDSource:       mbidSource,
		})
	}
	rawJSON := ""
	if rawResult != nil {
		if encoded, err := json.Marshal(rawResult); err == nil {
			rawJSON = string(encoded)
		}
	}
	return &AvatarProviderResult{
		Source:     common.ArtistAvatarSourceLastfm,
		MBID:       mbid,
		MBIDSource: mbidSource,
		Candidates: candidates,
		RawJSON:    rawJSON,
	}, nil
}

// buildAvatarSourceMeta 生成统一的溯源 JSON，写入 artist_profile.avatar_source_meta。
func buildAvatarSourceMeta(source common.ArtistAvatarSource, mbid, chosenURL, rawPayload string) string {
	meta := map[string]any{
		"source":     source,
		"chosen_url": chosenURL,
	}
	if strings.TrimSpace(mbid) != "" {
		meta["mbid"] = strings.TrimSpace(mbid)
	}
	if trimmed := strings.TrimSpace(rawPayload); trimmed != "" {
		if json.Valid([]byte(trimmed)) {
			meta["raw"] = json.RawMessage(trimmed)
		} else {
			meta["raw_text"] = trimmed
		}
	}
	encoded, err := json.Marshal(meta)
	if err != nil {
		return rawPayload
	}
	return string(encoded)
}

// Ensure compile-time check for unused imports when refactoring service.go.
var _ = lastfm.FetchArtistImages

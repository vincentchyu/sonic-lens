package fanarttv

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/vincentchyu/sonic-lens/config"
	"github.com/vincentchyu/sonic-lens/core/telemetry"
)

const (
	// DefaultBaseURL 是 Fanart.tv v3 公开 API 默认入口。
	DefaultBaseURL       = "https://webservice.fanart.tv/v3"
	defaultClientTimeout = 8 * time.Second
	maxResponseBytes     = 4 << 20
)

var (
	// ErrNotFound 表示 Fanart.tv 未收录指定 MusicBrainz Artist MBID。
	ErrNotFound = errors.New("fanart.tv 未收录该艺人")
	// ErrNotConfigured 表示未配置 Fanart.tv API Key。
	ErrNotConfigured = errors.New("fanart.tv API Key 未配置")
)

// ImageItem 表示 Fanart.tv 返回的单张图片条目。
type ImageItem struct {
	ID    string `json:"id"`
	URL   string `json:"url"`
	Likes string `json:"likes"`
}

// LikesCount 将字符串赞数安全解析为整数，用于候选排序。
func (i ImageItem) LikesCount() int {
	n, err := strconv.Atoi(strings.TrimSpace(i.Likes))
	if err != nil {
		return 0
	}
	return n
}

// ArtistImagesResult 表示 Fanart.tv /music/{mbid} 的结构化响应。
type ArtistImagesResult struct {
	Name             string      `json:"name"`
	MBIDID           string      `json:"mbid_id"`
	ArtistThumb      []ImageItem `json:"artistthumb"`
	ArtistBackground []ImageItem `json:"artistbackground"`
	HDMusicLogo      []ImageItem `json:"hdmusiclogo"`
}

// Client 封装 Fanart.tv 只读图片检索调用（无业务策略与 DB 耦合）。
type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

// NewClient 基于项目配置构造注入了 OpenTelemetry 链路追踪的 Fanart.tv 客户端。
func NewClient(cfg config.FanartTVConfig) *Client {
	timeout := defaultClientTimeout
	if cfg.TimeoutSeconds > 0 {
		timeout = time.Duration(cfg.TimeoutSeconds) * time.Second
	}
	baseURL := strings.TrimRight(cmp.Or(strings.TrimSpace(cfg.BaseURL), DefaultBaseURL), "/")
	return &Client{
		baseURL:    baseURL,
		apiKey:     strings.TrimSpace(cfg.APIKey),
		httpClient: telemetry.WrapHTTPClient(&http.Client{Timeout: timeout}),
	}
}

// Enabled 判断客户端是否已配置可用的 API Key。
func (c *Client) Enabled() bool {
	return c != nil && c.apiKey != ""
}

// GetArtistImages 按 MusicBrainz Artist MBID 查询 Fanart.tv 艺术家图片，并按赞数降序整理 artistthumb。
func (c *Client) GetArtistImages(ctx context.Context, mbid string) (*ArtistImagesResult, error) {
	if !c.Enabled() {
		return nil, ErrNotConfigured
	}
	mbid = strings.TrimSpace(mbid)
	if mbid == "" {
		return nil, fmt.Errorf("fanart.tv 查询要求非空 MBID")
	}

	endpoint := fmt.Sprintf("%s/music/%s?api_key=%s", c.baseURL, url.PathEscape(mbid), url.QueryEscape(c.apiKey))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("构造 fanart.tv 请求失败: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 fanart.tv 失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fanart.tv 返回 HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("读取 fanart.tv 响应失败: %w", err)
	}
	var result ArtistImagesResult
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("解析 fanart.tv 响应失败: %w", err)
	}

	// 过滤空 URL 并按 likes 降序排列，确保最高赞高清头像优先。
	thumbs := make([]ImageItem, 0, len(result.ArtistThumb))
	for _, item := range result.ArtistThumb {
		if strings.TrimSpace(item.URL) == "" {
			continue
		}
		item.URL = strings.TrimSpace(item.URL)
		thumbs = append(thumbs, item)
	}
	slices.SortFunc(thumbs, func(a, b ImageItem) int {
		if diff := cmp.Compare(b.LikesCount(), a.LikesCount()); diff != 0 {
			return diff
		}
		return strings.Compare(a.ID, b.ID)
	})
	result.ArtistThumb = thumbs
	return &result, nil
}

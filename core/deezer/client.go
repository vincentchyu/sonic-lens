package deezer

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/vincentchyu/sonic-lens/config"
	"github.com/vincentchyu/sonic-lens/core/telemetry"
)

const (
	// DefaultBaseURL 是 Deezer 公开 API 默认入口（免 API Key）。
	DefaultBaseURL       = "https://api.deezer.com"
	defaultClientTimeout = 8 * time.Second
	defaultSearchLimit   = 8
	maxResponseBytes     = 4 << 20
)

// ErrDisabled 表示 Deezer 头像源已在配置中显式关闭。
var ErrDisabled = errors.New("deezer 数据源已禁用")

// ArtistItem 表示 Deezer /search/artist 返回的单个艺术家候选。
type ArtistItem struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Link          string `json:"link"`
	NbFan         int    `json:"nb_fan"`
	Picture       string `json:"picture"`
	PictureSmall  string `json:"picture_small"`
	PictureMedium string `json:"picture_medium"`
	PictureBig    string `json:"picture_big"`
	PictureXL     string `json:"picture_xl"`
}

// BestPictureURL 返回该艺人最高分辨率且非占位图的头像 URL 与尺寸标签。
func (a ArtistItem) BestPictureURL() (string, string) {
	candidates := []struct {
		size string
		url  string
	}{
		{size: "xl", url: a.PictureXL},
		{size: "big", url: a.PictureBig},
		{size: "medium", url: a.PictureMedium},
		{size: "small", url: a.PictureSmall},
		{size: "default", url: a.Picture},
	}
	for _, c := range candidates {
		cleaned := strings.TrimSpace(c.url)
		if isUsableImageURL(cleaned) {
			return cleaned, c.size
		}
	}
	return "", ""
}

// isUsableImageURL 过滤空链接及 Deezer 未上传头像时的空 hash 占位图（/images/artist//...）。
func isUsableImageURL(raw string) bool {
	if raw == "" {
		return false
	}
	return !strings.Contains(raw, "/images/artist//")
}

// APIError 表示 Deezer JSON 响应体中的业务错误。
type APIError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
	Code    int    `json:"code"`
}

func (e *APIError) Error() string {
	return fmt.Sprintf("deezer error[%d] %s: %s", e.Code, e.Type, e.Message)
}

// SearchArtistsResult 表示 Deezer /search/artist 的结构化响应。
type SearchArtistsResult struct {
	Data  []ArtistItem `json:"data"`
	Total int          `json:"total"`
	Error *APIError    `json:"error,omitempty"`
}

// Client 封装 Deezer 公开艺术家检索调用（无业务策略与 DB 耦合）。
type Client struct {
	baseURL    string
	enabled    bool
	httpClient *http.Client
}

// NewClient 基于项目配置构造注入了 OpenTelemetry 链路追踪的 Deezer 客户端。
func NewClient(cfg config.DeezerConfig) *Client {
	timeout := defaultClientTimeout
	if cfg.TimeoutSeconds > 0 {
		timeout = time.Duration(cfg.TimeoutSeconds) * time.Second
	}
	baseURL := strings.TrimRight(cmp.Or(strings.TrimSpace(cfg.BaseURL), DefaultBaseURL), "/")
	return &Client{
		baseURL:    baseURL,
		enabled:    cfg.IsEnabled(),
		httpClient: telemetry.WrapHTTPClient(&http.Client{Timeout: timeout}),
	}
}

// Enabled 判断 Deezer 数据源是否启用。
func (c *Client) Enabled() bool {
	return c != nil && c.enabled
}

// SearchArtists 按艺人名称搜索 Deezer 艺术家列表。
func (c *Client) SearchArtists(ctx context.Context, keyword string, limit int) (*SearchArtistsResult, error) {
	if !c.Enabled() {
		return nil, ErrDisabled
	}
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, fmt.Errorf("deezer 检索要求非空关键词")
	}
	if limit <= 0 {
		limit = defaultSearchLimit
	}
	if limit > 25 {
		limit = 25
	}

	query := url.Values{}
	query.Set("q", keyword)
	query.Set("limit", strconv.Itoa(limit))
	endpoint := fmt.Sprintf("%s/search/artist?%s", c.baseURL, query.Encode())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("构造 deezer 请求失败: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 deezer 失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("deezer 返回 HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("读取 deezer 响应失败: %w", err)
	}
	var result SearchArtistsResult
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("解析 deezer 响应失败: %w", err)
	}
	if result.Error != nil && result.Error.Message != "" {
		return nil, result.Error
	}
	return &result, nil
}

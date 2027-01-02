package theaudiodb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/vincentchyu/sonic-lens/core/telemetry"
)

const (
	// DefaultBaseURL 使用 TheAudioDB 免费公开测试 Key "2"（无需用户配置）。
	DefaultBaseURL       = "https://www.theaudiodb.com/api/v1/json/2"
	defaultClientTimeout = 8 * time.Second
	maxResponseBytes     = 4 << 20
)

// ErrNotFound 表示 TheAudioDB 未收录该艺术家或无简介内容。
var ErrNotFound = errors.New("theaudiodb 未收录该艺术家简介")

// Artist 表示 TheAudioDB 返回的艺术家核心信息。
type Artist struct {
	IDArtist       string `json:"idArtist"`
	StrArtist      string `json:"strArtist"`
	StrMBID        string `json:"strMusicBrainzID"`
	StrBiographyCN string `json:"strBiographyCN"`
	StrBiographyEN string `json:"strBiographyEN"`
}

// BestBio 返回优先中文、回落英文的艺术家简介与对应语言标签。
func (a Artist) BestBio() (bio string, lang string) {
	if cn := strings.TrimSpace(a.StrBiographyCN); cn != "" {
		return cn, "zh"
	}
	if en := strings.TrimSpace(a.StrBiographyEN); en != "" {
		return en, "en"
	}
	return "", ""
}

// PageURL 返回该艺人在 TheAudioDB 网站上的详情页链接。
func (a Artist) PageURL() string {
	id := strings.TrimSpace(a.IDArtist)
	if id == "" {
		return ""
	}
	return fmt.Sprintf("https://www.theaudiodb.com/artist/%s", url.PathEscape(id))
}

// Client 封装 TheAudioDB 公开艺术家简介查询（纯净原语，无业务策略耦合）。
type Client struct {
	baseURL    string
	httpClient *http.Client
}

// NewClient 创建注入了 OpenTelemetry 追踪的 TheAudioDB 客户端。
func NewClient() *Client {
	return &Client{
		baseURL:    DefaultBaseURL,
		httpClient: telemetry.WrapHTTPClient(&http.Client{Timeout: defaultClientTimeout}),
	}
}

// NewClientWithBaseURL 允许单测注入本地测试服务地址。
func NewClientWithBaseURL(baseURL string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultClientTimeout}
	}
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: httpClient,
	}
}

// LookupArtistByMBID 按 MusicBrainz Artist MBID 查询艺术家资料。
func (c *Client) LookupArtistByMBID(ctx context.Context, mbid string) (*Artist, error) {
	mbid = strings.TrimSpace(mbid)
	if mbid == "" {
		return nil, ErrNotFound
	}
	endpoint := fmt.Sprintf("%s/artist-mb.php?i=%s", c.baseURL, url.QueryEscape(mbid))
	return c.fetchFirstArtist(ctx, endpoint)
}

// SearchArtistByName 按艺术家名称查询艺术家资料。
func (c *Client) SearchArtistByName(ctx context.Context, name string) (*Artist, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrNotFound
	}
	endpoint := fmt.Sprintf("%s/search.php?s=%s", c.baseURL, url.QueryEscape(name))
	return c.fetchFirstArtist(ctx, endpoint)
}

func (c *Client) fetchFirstArtist(ctx context.Context, endpoint string) (*Artist, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("构造 TheAudioDB 请求失败: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 TheAudioDB 失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("TheAudioDB 返回 HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("读取 TheAudioDB 响应失败: %w", err)
	}
	var payload struct {
		Artists []Artist `json:"artists"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("解析 TheAudioDB 响应失败: %w", err)
	}
	if len(payload.Artists) == 0 {
		return nil, ErrNotFound
	}
	return &payload.Artists[0], nil
}

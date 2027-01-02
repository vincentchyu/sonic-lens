package wikipedia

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
	defaultWikidataBaseURL = "https://www.wikidata.org"
	defaultClientTimeout   = 8 * time.Second
	defaultUserAgent       = "SonicLens/1.0 (https://github.com/vincentchyu/sonic-lens)"
	maxResponseBytes       = 4 << 20
)

// ErrNotFound 表示 Wikidata 或 Wikipedia 未找到对应词条。
var ErrNotFound = errors.New("wikipedia/wikidata 未找到对应词条")

// SummaryResult 表示 Wikipedia REST v1 Summary 接口返回的标准化摘要结果。
type SummaryResult struct {
	Lang    string
	Title   string
	Extract string
	PageURL string
}

// Client 封装 Wikidata sitelinks 解析与 Wikipedia REST summary 读取（纯净原语，无业务策略耦合）。
type Client struct {
	wikidataBaseURL string
	wikiHostPattern string // 例如 "https://%s.wikipedia.org"
	httpClient      *http.Client
}

// NewClient 创建注入了 OpenTelemetry 追踪的 Wikipedia/Wikidata 客户端。
func NewClient() *Client {
	return &Client{
		wikidataBaseURL: defaultWikidataBaseURL,
		wikiHostPattern: "https://%s.wikipedia.org",
		httpClient:      telemetry.WrapHTTPClient(&http.Client{Timeout: defaultClientTimeout}),
	}
}

// NewClientWithEndpoints 允许单测注入本地测试服务地址。
func NewClientWithEndpoints(wikidataBaseURL, wikiHostPattern string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultClientTimeout}
	}
	return &Client{
		wikidataBaseURL: strings.TrimRight(wikidataBaseURL, "/"),
		wikiHostPattern: wikiHostPattern,
		httpClient:      httpClient,
	}
}

// ResolveWikidataSitelinks 根据 Wikidata QID（如 Q1299）获取对应语言的 Wikipedia 词条标题映射（如 {"zh": "平克·弗洛伊德", "en": "Pink Floyd"}）。
func (c *Client) ResolveWikidataSitelinks(ctx context.Context, qid string) (map[string]string, error) {
	qid = strings.TrimSpace(strings.ToUpper(qid))
	if qid == "" || !strings.HasPrefix(qid, "Q") {
		return nil, fmt.Errorf("无效的 Wikidata QID: %s", qid)
	}
	endpoint := fmt.Sprintf("%s/wiki/Special:EntityData/%s.json", c.wikidataBaseURL, url.PathEscape(qid))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("构造 Wikidata 请求失败: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", defaultUserAgent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 Wikidata 失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Wikidata 返回 HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("读取 Wikidata 响应失败: %w", err)
	}

	var payload struct {
		Entities map[string]struct {
			Sitelinks map[string]struct {
				Site  string `json:"site"`
				Title string `json:"title"`
			} `json:"sitelinks"`
		} `json:"entities"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("解析 Wikidata 响应失败: %w", err)
	}

	entity, ok := payload.Entities[qid]
	if !ok {
		return nil, ErrNotFound
	}
	result := make(map[string]string, 2)
	if zh, ok := entity.Sitelinks["zhwiki"]; ok && strings.TrimSpace(zh.Title) != "" {
		result["zh"] = strings.TrimSpace(zh.Title)
	}
	if en, ok := entity.Sitelinks["enwiki"]; ok && strings.TrimSpace(en.Title) != "" {
		result["en"] = strings.TrimSpace(en.Title)
	}
	if len(result) == 0 {
		return nil, ErrNotFound
	}
	return result, nil
}

// FetchSummary 调用 Wikipedia REST v1 summary 接口拉取指定语言词条的纯文本摘要与页面链接。
func (c *Client) FetchSummary(ctx context.Context, lang, title string) (*SummaryResult, error) {
	lang = strings.ToLower(strings.TrimSpace(lang))
	title = strings.TrimSpace(title)
	if lang == "" || title == "" {
		return nil, fmt.Errorf("wikipedia summary 需要非空语言与词条标题")
	}
	baseHost := c.wikiHostPattern
	if strings.Contains(baseHost, "%s") {
		baseHost = fmt.Sprintf(baseHost, lang)
	}
	endpoint := fmt.Sprintf(
		"%s/api/rest_v1/page/summary/%s", strings.TrimRight(baseHost, "/"),
		url.PathEscape(strings.ReplaceAll(title, " ", "_")),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("构造 Wikipedia 请求失败: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", defaultUserAgent)
	if lang == "zh" {
		req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 Wikipedia(%s) 失败: %w", lang, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Wikipedia(%s) 返回 HTTP %d", lang, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("读取 Wikipedia(%s) 响应失败: %w", lang, err)
	}

	var payload struct {
		Type        string `json:"type"`
		Title       string `json:"title"`
		Extract     string `json:"extract"`
		ContentURLs struct {
			Desktop struct {
				Page string `json:"page"`
			} `json:"desktop"`
		} `json:"content_urls"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("解析 Wikipedia(%s) 响应失败: %w", lang, err)
	}

	// 跳过消歧义页，避免保存无意义的“xxx可以指……”提示文本。
	if strings.EqualFold(payload.Type, "disambiguation") {
		return nil, ErrNotFound
	}
	extract := strings.TrimSpace(payload.Extract)
	if extract == "" {
		return nil, ErrNotFound
	}
	pageURL := strings.TrimSpace(payload.ContentURLs.Desktop.Page)
	if pageURL == "" {
		pageURL = fmt.Sprintf(
			"%s/wiki/%s", strings.TrimRight(baseHost, "/"), url.PathEscape(strings.ReplaceAll(payload.Title, " ", "_")),
		)
	}
	return &SummaryResult{
		Lang:    lang,
		Title:   strings.TrimSpace(payload.Title),
		Extract: extract,
		PageURL: pageURL,
	}, nil
}

// ExtractWikidataQID 从 Wikidata URL（如 https://www.wikidata.org/wiki/Q1299）提取 QID。
func ExtractWikidataQID(rawURL string) (string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return "", false
	}
	host := strings.ToLower(parsed.Hostname())
	if host != "www.wikidata.org" && host != "wikidata.org" {
		return "", false
	}
	_, qid, ok := strings.CutLast(strings.TrimRight(parsed.Path, "/"), "/")
	if !ok {
		return "", false
	}
	qid = strings.ToUpper(strings.TrimSpace(qid))
	if strings.HasPrefix(qid, "Q") && len(qid) > 1 {
		return qid, true
	}
	return "", false
}

// ExtractWikipediaArticle 从 Wikipedia URL（如 https://zh.wikipedia.org/wiki/...）提取语言与词条标题。
func ExtractWikipediaArticle(rawURL string) (lang, title string, ok bool) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return "", "", false
	}
	host := strings.ToLower(parsed.Hostname())
	langPart, matched := strings.CutSuffix(host, ".wikipedia.org")
	if !matched || langPart == "" {
		return "", "", false
	}
	article, found := strings.CutPrefix(parsed.Path, "/wiki/")
	if !found || strings.TrimSpace(article) == "" {
		return "", "", false
	}
	decoded, err := url.PathUnescape(article)
	if err != nil {
		decoded = article
	}
	return langPart, strings.TrimSpace(decoded), true
}

package neodb

import (
	"cmp"
	"net/http"
	"net/url"
	"strings"
	"time"

	neodbsdk "github.com/vincentchyu/neodb-go"

	"github.com/vincentchyu/sonic-lens/config"
	"github.com/vincentchyu/sonic-lens/core/telemetry"
)

const (
	defaultClientTimeout = 8 * time.Second
	defaultUserAgent     = "sonic-lens/1.0"
)

// NewClient 基于项目配置构造注入了 OpenTelemetry 链路追踪的 NeoDB 客户端。
func NewClient(cfg config.NeoDBConfig) *neodbsdk.Client {
	timeout := defaultClientTimeout
	if cfg.TimeoutSeconds > 0 {
		timeout = time.Duration(cfg.TimeoutSeconds) * time.Second
	}

	httpClient := telemetry.WrapHTTPClient(&http.Client{Timeout: timeout})
	opts := []neodbsdk.Option{
		neodbsdk.WithHTTPClient(httpClient),
		neodbsdk.WithUserAgent(defaultUserAgent),
		neodbsdk.WithBaseURL(cmp.Or(strings.TrimSpace(cfg.BaseURL), neodbsdk.DefaultBaseURL)),
	}
	if token := strings.TrimSpace(cfg.APIToken); token != "" {
		opts = append(opts, neodbsdk.WithToken(token))
	}
	return neodbsdk.NewClient(opts...)
}

// ExtractAlbumUUID 从纯 UUID、完整 NeoDB 专辑链接或相对路径中提取干净的专辑 UUID。
func ExtractAlbumUUID(input string) string {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return ""
	}

	if !strings.Contains(trimmed, "/") && !strings.Contains(trimmed, ":") {
		if strings.ContainsAny(trimmed, " \t\r\n?#") {
			return ""
		}
		return trimmed
	}

	rawPath := trimmed
	if strings.Contains(trimmed, "://") {
		parsed, err := url.Parse(trimmed)
		if err != nil {
			return ""
		}
		rawPath = parsed.Path
	} else {
		rawPath, _, _ = strings.Cut(rawPath, "?")
		rawPath, _, _ = strings.Cut(rawPath, "#")
	}

	rawPath = strings.Trim(rawPath, "/")
	if after, ok := strings.CutPrefix(rawPath, "api/album/"); ok {
		rawPath = after
	} else if after, ok := strings.CutPrefix(rawPath, "album/"); ok {
		rawPath = after
	} else {
		return ""
	}

	uuid, _, _ := strings.Cut(rawPath, "/")
	uuid = strings.TrimSpace(uuid)
	if uuid == "" || strings.ContainsAny(uuid, " \t\r\n") {
		return ""
	}
	return uuid
}

package api

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/vincentchyu/sonic-lens/config"
)

// registerMediaProxyRoutes 为本地/内网对象存储注册同源只读反向代理路由。
// 这样无论 Web 还是原生客户端通过 .local、局域网 IP 或公网反代访问后端，
// 只要能连上主服务端口即可直接加载 config.yaml 中声明的全部 /{bucket}/* 媒体资源，
// 无需再向浏览器暴露 MinIO 端口（如 127.0.0.1:9000）。
func registerMediaProxyRoutes(r gin.IRoutes, cfg config.ObjectStorageConfig) {
	if !cfg.Enabled {
		return
	}
	target := parseMediaProxyTarget(cfg)
	if target == nil {
		return
	}
	buckets := cfg.NormalizedBuckets()
	if len(buckets) == 0 {
		return
	}

	proxy := newMediaReverseProxy(target)
	handler := func(c *gin.Context) {
		if strings.Contains(c.Request.URL.Path, "..") {
			c.AbortWithStatus(http.StatusBadRequest)
			return
		}
		proxy.ServeHTTP(c.Writer, c.Request)
	}

	for _, bucket := range buckets {
		r.GET("/"+bucket+"/*filepath", handler)
		r.HEAD("/"+bucket+"/*filepath", handler)
	}
}

func parseMediaProxyTarget(cfg config.ObjectStorageConfig) *url.URL {
	endpoint := strings.TrimSpace(cfg.Endpoint)
	if endpoint == "" {
		return nil
	}
	if !strings.HasPrefix(endpoint, "http://") && !strings.HasPrefix(endpoint, "https://") {
		scheme := "http"
		if cfg.UseSSL {
			scheme = "https"
		}
		endpoint = scheme + "://" + endpoint
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil
	}
	return parsed
}

func newMediaReverseProxy(target *url.URL) *httputil.ReverseProxy {
	proxy := httputil.NewSingleHostReverseProxy(target)
	origDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		origDirector(req)
		req.Host = target.Host
		// 仅保留 GET/HEAD 只读安全转发语义，去除可能干扰签名或缓存的 Origin/Referer。
		req.Header.Del("Origin")
		req.Header.Del("Referer")
	}
	proxy.ModifyResponse = func(resp *http.Response) error {
		if resp.StatusCode == http.StatusOK && resp.Header.Get("Cache-Control") == "" {
			resp.Header.Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		return nil
	}
	return proxy
}

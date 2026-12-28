package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/config"
)

func TestMediaProxyRoutesForwardBucketAndLegacyArtistPath(t *testing.T) {
	gin.SetMode(gin.TestMode)

	var gotPaths []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPaths = append(gotPaths, r.URL.Path)
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte("img-bytes"))
	}))
	defer upstream.Close()

	router := gin.New()
	registerMediaProxyRoutes(router, config.ObjectStorageConfig{
		Enabled:  true,
		Endpoint: upstream.URL,
		Buckets:  []string{"album", "artist", "podcast"},
	})
	srv := httptest.NewServer(router)
	defer srv.Close()

	client := srv.Client()

	// 1. album / artist / 扩展 podcast bucket 路径全部自动透传。
	resp1, err := client.Get(srv.URL + "/album/v1/originals/abc")
	require.NoError(t, err)
	defer resp1.Body.Close()
	body1, err := io.ReadAll(resp1.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp1.StatusCode)
	require.Equal(t, "img-bytes", string(body1))
	require.Contains(t, resp1.Header.Get("Cache-Control"), "immutable")

	resp2, err := client.Get(srv.URL + "/artist/v1/originals/def")
	require.NoError(t, err)
	defer resp2.Body.Close()
	body2, err := io.ReadAll(resp2.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp2.StatusCode)
	require.Equal(t, "img-bytes", string(body2))

	resp3, err := client.Get(srv.URL + "/podcast/ep/001.jpg")
	require.NoError(t, err)
	defer resp3.Body.Close()
	require.Equal(t, http.StatusOK, resp3.StatusCode)

	require.Equal(t, []string{
		"/album/v1/originals/abc",
		"/artist/v1/originals/def",
		"/podcast/ep/001.jpg",
	}, gotPaths)

	// 2. 路径穿越应被拒绝。
	resp4, err := client.Get(srv.URL + "/album/%2e%2e/secret")
	require.NoError(t, err)
	defer resp4.Body.Close()
	require.Contains(t, []int{http.StatusBadRequest, http.StatusNotFound}, resp4.StatusCode)
}

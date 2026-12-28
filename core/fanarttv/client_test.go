package fanarttv

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/config"
)

func TestGetArtistImagesSortsByLikesAndSkipsEmpty(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/music/mb-123", r.URL.Path)
		require.Equal(t, "test-key", r.URL.Query().Get("api_key"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"name": "Radiohead",
			"mbid_id": "mb-123",
			"artistthumb": [
				{"id": "1", "url": "https://assets.fanart.tv/low.jpg", "likes": "2"},
				{"id": "2", "url": "   ", "likes": "99"},
				{"id": "3", "url": "https://assets.fanart.tv/top.jpg", "likes": "15"}
			]
		}`))
	}))
	defer srv.Close()

	client := NewClient(config.FanartTVConfig{APIKey: "test-key", BaseURL: srv.URL})
	require.True(t, client.Enabled())

	res, err := client.GetArtistImages(t.Context(), "mb-123")
	require.NoError(t, err)
	require.Equal(t, "Radiohead", res.Name)
	require.Len(t, res.ArtistThumb, 2)
	require.Equal(t, "https://assets.fanart.tv/top.jpg", res.ArtistThumb[0].URL)
	require.Equal(t, 15, res.ArtistThumb[0].LikesCount())
}

func TestGetArtistImagesNotFoundAndUnconfigured(t *testing.T) {
	unconfigured := NewClient(config.FanartTVConfig{})
	require.False(t, unconfigured.Enabled())
	_, err := unconfigured.GetArtistImages(t.Context(), "mb-123")
	require.ErrorIs(t, err, ErrNotConfigured)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	client := NewClient(config.FanartTVConfig{APIKey: "test-key", BaseURL: srv.URL})
	_, err = client.GetArtistImages(t.Context(), "missing-mbid")
	require.ErrorIs(t, err, ErrNotFound)
}

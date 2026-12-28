package deezer

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/config"
)

func TestSearchArtistsParsesAndFiltersPlaceholder(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/search/artist", r.URL.Path)
		require.Equal(t, "周杰伦", r.URL.Query().Get("q"))
		require.Equal(t, "5", r.URL.Query().Get("limit"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"total": 2,
			"data": [
				{
					"id": 1001,
					"name": "周杰伦",
					"nb_fan": 500000,
					"picture_xl": "https://cdn-images.dzcdn.net/images/artist/abc/1000x1000-000000-80-0-0.jpg"
				},
				{
					"id": 1002,
					"name": "周杰伦 Tribute",
					"nb_fan": 12,
					"picture_xl": "https://e-cdns-images.dzcdn.net/images/artist//1000x1000-000000-80-0-0.jpg",
					"picture_big": "https://e-cdns-images.dzcdn.net/images/artist//500x500-000000-80-0-0.jpg"
				}
			]
		}`))
	}))
	defer srv.Close()

	client := NewClient(config.DeezerConfig{BaseURL: srv.URL})
	require.True(t, client.Enabled())

	res, err := client.SearchArtists(t.Context(), "周杰伦", 5)
	require.NoError(t, err)
	require.Len(t, res.Data, 2)

	bestURL, size := res.Data[0].BestPictureURL()
	require.Equal(t, "xl", size)
	require.Equal(t, "https://cdn-images.dzcdn.net/images/artist/abc/1000x1000-000000-80-0-0.jpg", bestURL)

	emptyURL, _ := res.Data[1].BestPictureURL()
	require.Empty(t, emptyURL)
}

func TestSearchArtistsDisabledAndAPIError(t *testing.T) {
	disabled := NewClient(config.DeezerConfig{Enabled: new(false)})
	require.False(t, disabled.Enabled())
	_, err := disabled.SearchArtists(t.Context(), "Radiohead", 5)
	require.ErrorIs(t, err, ErrDisabled)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"error": {"type": "QuotaException", "message": "Quota limit exceeded", "code": 4}}`))
	}))
	defer srv.Close()

	client := NewClient(config.DeezerConfig{BaseURL: srv.URL})
	_, err = client.SearchArtists(t.Context(), "Radiohead", 5)
	require.Error(t, err)
	require.Contains(t, err.Error(), "Quota limit exceeded")
}

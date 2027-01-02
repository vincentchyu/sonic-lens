package theaudiodb

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLookupAndBestBio(t *testing.T) {
	srv := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/artist-mb.php":
					require.Equal(t, "mb-123", r.URL.Query().Get("i"))
					_, _ = w.Write([]byte(`{"artists":[{"idArtist":"111","strArtist":"Pink Floyd","strMusicBrainzID":"mb-123","strBiographyCN":"英国迷幻摇滚乐队。","strBiographyEN":"English rock band."}]}`))
				default:
					_, _ = w.Write([]byte(`{"artists":null}`))
				}
			},
		),
	)
	defer srv.Close()

	client := NewClientWithBaseURL(srv.URL, srv.Client())
	artist, err := client.LookupArtistByMBID(t.Context(), "mb-123")
	require.NoError(t, err)
	bio, lang := artist.BestBio()
	require.Equal(t, "zh", lang)
	require.Equal(t, "英国迷幻摇滚乐队。", bio)
	require.Equal(t, "https://www.theaudiodb.com/artist/111", artist.PageURL())

	_, err = client.SearchArtistByName(t.Context(), "Unknown")
	require.ErrorIs(t, err, ErrNotFound)
}

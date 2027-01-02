package wikipedia

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestExtractWikidataQIDAndWikipediaArticle(t *testing.T) {
	qid, ok := ExtractWikidataQID("https://www.wikidata.org/wiki/Q1299")
	require.True(t, ok)
	require.Equal(t, "Q1299", qid)

	_, ok = ExtractWikidataQID("https://example.com/Q1299")
	require.False(t, ok)

	lang, title, ok := ExtractWikipediaArticle("https://zh.wikipedia.org/wiki/%E5%B9%B3%E5%85%8B%C2%B7%E5%BC%97%E6%B4%9B%E4%BC%8A%E5%BE%B7")
	require.True(t, ok)
	require.Equal(t, "zh", lang)
	require.Equal(t, "平克·弗洛伊德", title)
}

func TestResolveWikidataSitelinksAndFetchSummary(t *testing.T) {
	srv := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/wiki/Special:EntityData/Q1299.json":
					_, _ = w.Write([]byte(`{"entities":{"Q1299":{"sitelinks":{"zhwiki":{"site":"zhwiki","title":"平克·弗洛伊德"},"enwiki":{"site":"enwiki","title":"Pink Floyd"}}}}}`))
				case "/api/rest_v1/page/summary/平克·弗洛伊德":
					_, _ = w.Write([]byte(`{"type":"standard","title":"平克·弗洛伊德","extract":"平克·弗洛伊德是英国摇滚乐队。","content_urls":{"desktop":{"page":"https://zh.wikipedia.org/wiki/%E5%B9%B3%E5%85%8B%C2%B7%E5%BC%97%E6%B4%9B%E4%BC%8A%E5%BE%B7"}}}`))
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			},
		),
	)
	defer srv.Close()

	client := NewClientWithEndpoints(srv.URL, srv.URL, srv.Client())
	links, err := client.ResolveWikidataSitelinks(t.Context(), "Q1299")
	require.NoError(t, err)
	require.Equal(t, "平克·弗洛伊德", links["zh"])
	require.Equal(t, "Pink Floyd", links["en"])

	summary, err := client.FetchSummary(t.Context(), "zh", links["zh"])
	require.NoError(t, err)
	require.Equal(t, "zh", summary.Lang)
	require.Equal(t, "平克·弗洛伊德是英国摇滚乐队。", summary.Extract)
	require.Contains(t, summary.PageURL, "zh.wikipedia.org")
}

func TestFetchSummarySkipsDisambiguation(t *testing.T) {
	srv := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`{"type":"disambiguation","title":"Test","extract":"Test may refer to:"}`))
			},
		),
	)
	defer srv.Close()

	client := NewClientWithEndpoints(srv.URL, srv.URL, srv.Client())
	_, err := client.FetchSummary(t.Context(), "en", "Test")
	require.ErrorIs(t, err, ErrNotFound)
}

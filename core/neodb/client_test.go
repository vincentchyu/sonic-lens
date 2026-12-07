package neodb

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/config"
)

func TestExtractAlbumUUID(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		input string
		want  string
	}{
		{name: "bare_uuid", input: "7VVMknuzuiYJnk9bunjO4A", want: "7VVMknuzuiYJnk9bunjO4A"},
		{name: "full_url", input: "https://neodb.social/album/7VVMknuzuiYJnk9bunjO4A", want: "7VVMknuzuiYJnk9bunjO4A"},
		{name: "url_with_query_hash", input: "https://neodb.social/album/7VVMknuzuiYJnk9bunjO4A/?ref=share#posts", want: "7VVMknuzuiYJnk9bunjO4A"},
		{name: "relative_album_path", input: "/album/7VVMknuzuiYJnk9bunjO4A/", want: "7VVMknuzuiYJnk9bunjO4A"},
		{name: "relative_api_path", input: "/api/album/7VVMknuzuiYJnk9bunjO4A", want: "7VVMknuzuiYJnk9bunjO4A"},
		{name: "wrong_category", input: "https://neodb.social/movie/7VVMknuzuiYJnk9bunjO4A", want: ""},
		{name: "empty", input: "   ", want: ""},
		{name: "contains_space", input: "https://neodb.social/album/bad uuid", want: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, ExtractAlbumUUID(tc.input))
		})
	}
}

func TestNewClient(t *testing.T) {
	t.Parallel()

	client := NewClient(config.NeoDBConfig{
		BaseURL:        "https://example.neodb/api",
		APIToken:       "test-token",
		TimeoutSeconds: 5,
	})
	require.NotNil(t, client)
}

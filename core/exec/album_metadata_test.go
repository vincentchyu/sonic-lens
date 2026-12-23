package exec

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestExiftoolInfoAlbumMetadata(t *testing.T) {
	info := ExiftoolInfo{
		"Releasecountry": "TW",
		"Releasestatus":  "official",
		"Barcode":        float64(4717480920150),
		"Releasetype":    "Album",
		"Totaldiscs":     float64(1),
		"Totaltracks":    float64(8),
	}

	require.Equal(t, "TW", info.GetReleaseCountry())
	require.Equal(t, "official", info.GetReleaseStatus())
	require.Equal(t, "4717480920150", info.GetBarcode())
	require.Equal(t, "album", info.GetReleaseType())
	require.Equal(t, 1, info.GetTotalDiscs())
	require.Equal(t, 8, info.GetTotalTracks())
}

func TestParseExiftoolJSONStripsWarningPrefix(t *testing.T) {
	raw := []byte("Warning: Minor file format issue [foo]\n" +
		`[{"Title":"情書","Barcode":4717480920150,"Releasecountry":"TW"}]` +
		"\n1 image files read\n")

	info, err := parseExiftoolJSON(raw)
	require.NoError(t, err)
	require.Equal(t, "情書", info.GetTitle())
	require.Equal(t, "4717480920150", info.GetBarcode())
	require.Equal(t, "TW", info.GetReleaseCountry())

	_, err = parseExiftoolJSON([]byte("   "))
	require.Error(t, err)

	_, err = parseExiftoolJSON([]byte("[]"))
	require.Error(t, err)

	_, err = parseExiftoolJSON([]byte("not json at all"))
	require.Error(t, err)
}

func TestBuildExiftoolHandleUsesQuietFlagsAndWarningFallback(t *testing.T) {
	prev := runExiftoolCommandFn
	defer func() {
		runExiftoolCommandFn = prev
	}()

	var capturedArgs []string
	runExiftoolCommandFn = func(ctx context.Context, command string, args ...string) (string, error) {
		capturedArgs = args
		return "Warning: tag warning\n" + `[{"Title":"不只是南方","Releasetype":"album"}]`, nil
	}

	handle, err := BuildExiftoolHandle(t.Context(), "/tmp/test.flac")
	require.NoError(t, err)
	require.Equal(t, []string{"-m", "-q", "-json", "/tmp/test.flac"}, capturedArgs)
	require.Equal(t, "不只是南方", handle.GetTitle())

	albumMeta, ok := handle.(AlbumMetaDataHandle)
	require.True(t, ok)
	require.Equal(t, "album", albumMeta.GetReleaseType())
}

func TestCommandContextWithTimeout(t *testing.T) {
	t.Run("nil ctx 补充默认超时", func(t *testing.T) {
		ctx, cancel := commandContextWithTimeout(nil, 2*time.Second)
		defer cancel()
		deadline, ok := ctx.Deadline()
		require.True(t, ok)
		require.WithinDuration(t, time.Now().Add(2*time.Second), deadline, 500*time.Millisecond)
	})

	t.Run("已有 deadline 时保留原值", func(t *testing.T) {
		parent, parentCancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
		defer parentCancel()
		parentDeadline, _ := parent.Deadline()

		ctx, cancel := commandContextWithTimeout(parent, 10*time.Second)
		defer cancel()
		gotDeadline, ok := ctx.Deadline()
		require.True(t, ok)
		require.Equal(t, parentDeadline, gotDeadline)
	})
}

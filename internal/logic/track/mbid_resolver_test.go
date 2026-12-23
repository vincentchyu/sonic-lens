package track

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/internal/model"
	"github.com/vincentchyu/sonic-lens/internal/testutil"
)

func TestResolveScrobbleMBIDsFallbackAndPriority(t *testing.T) {
	origDB := model.GlobalDBForMysql
	origGetTrack := modelGetTrackByIdentityWithSubtitle
	origByPos := modelGetTrackAlbumByPositionOnly
	origByTrack := modelGetTrackAlbumByTrackID
	origAlbumRel := modelGetAlbumReleaseMBByAlbumID
	t.Cleanup(func() {
		model.GlobalDBForMysql = origDB
		modelGetTrackByIdentityWithSubtitle = origGetTrack
		modelGetTrackAlbumByPositionOnly = origByPos
		modelGetTrackAlbumByTrackID = origByTrack
		modelGetAlbumReleaseMBByAlbumID = origAlbumRel
	})

	// DB 未初始化时仅返回入参清洗后的 RecordingMBID。
	model.GlobalDBForMysql = nil
	res := resolveScrobbleMBIDs(t.Context(), "Roger Waters", "Album", "", "Track", 1, 1, "  input-rec-1  ", 10)
	require.Equal(t, ResolvedMBIDs{RecordingMBID: "input-rec-1"}, res)

	// 初始化内存 DB，验证按优先级从 Track -> TrackAlbum(position) -> TrackAlbum(trackID) -> AlbumReleaseMB 补齐。
	db, _ := testutil.NewMockDB(t)
	model.GlobalDBForMysql = db

	modelGetTrackByIdentityWithSubtitle = func(
		ctx context.Context, artist, album, albumSubtitle, track string, trackNumber, discNumber int8,
	) (*model.Track, error) {
		return &model.Track{ID: 42, MusicBrainzID: ""}, nil
	}
	modelGetTrackAlbumByPositionOnly = func(ctx context.Context, albumID int64, trackNumber, discNumber int8) (*model.TrackAlbum, error) {
		return nil, nil
	}
	modelGetTrackAlbumByTrackID = func(ctx context.Context, trackID int64) (*model.TrackAlbum, error) {
		require.Equal(t, int64(42), trackID)
		return &model.TrackAlbum{AlbumID: 99, MusicBrainzRecordingID: "ta-rec-99"}, nil
	}
	modelGetAlbumReleaseMBByAlbumID = func(ctx context.Context, albumID int64) (*model.AlbumReleaseMB, error) {
		require.Equal(t, int64(99), albumID)
		return &model.AlbumReleaseMB{MBID: "  rel-99  "}, nil
	}

	res = resolveScrobbleMBIDs(t.Context(), "Roger Waters", "Album", "", "Track", 2, 1, "", 0)
	require.Equal(t, ResolvedMBIDs{RecordingMBID: "ta-rec-99", ReleaseMBID: "rel-99"}, res)

	// knownAlbumID + position 命中时应优先使用 position 记录并保留传入 RecordingMBID。
	modelGetTrackAlbumByPositionOnly = func(ctx context.Context, albumID int64, trackNumber, discNumber int8) (*model.TrackAlbum, error) {
		require.Equal(t, int64(77), albumID)
		return &model.TrackAlbum{AlbumID: 77, MusicBrainzRecordingID: "pos-rec-77"}, nil
	}
	modelGetAlbumReleaseMBByAlbumID = func(ctx context.Context, albumID int64) (*model.AlbumReleaseMB, error) {
		return &model.AlbumReleaseMB{MBID: "rel-77"}, nil
	}
	res = resolveScrobbleMBIDs(t.Context(), "Roger Waters", "Album", "", "Track", 2, 1, "override-rec", 77)
	require.Equal(t, ResolvedMBIDs{RecordingMBID: "override-rec", ReleaseMBID: "rel-77"}, res)
}

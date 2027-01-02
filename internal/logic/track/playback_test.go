package track

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/scrobbleprovider"
	artworklogic "github.com/vincentchyu/sonic-lens/internal/logic/artwork"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

func TestHandleNowPlayingStarted(t *testing.T) {
	originalTrackUpdate := scrobbleDispatchNowPlaying
	t.Cleanup(
		func() {
			scrobbleDispatchNowPlaying = originalTrackUpdate
		},
	)

	var captured scrobbleprovider.TrackPayload
	scrobbleDispatchNowPlaying = func(ctx context.Context, req scrobbleprovider.TrackPayload) error {
		captured = req
		return nil
	}

	service := &TrackServiceImpl{}
	service.HandleNowPlayingStarted(
		context.Background(), PlaybackEventInput{
			Artist:      "Artist",
			AlbumArtist: "Album Artist",
			Album:       "Album",
			Track:       "Track",
			Duration:    321,
		},
	)

	require.Equal(t, "Artist", captured.Artist)
	require.Equal(t, "Album Artist", captured.AlbumArtist)
	require.Equal(t, "Album", captured.Album)
	require.Equal(t, "Track", captured.Track)
	require.Equal(t, int64(321), captured.DurationSec)
}

func TestHandleNowPlayingStartedSkipsLastfmForFoobar2000(t *testing.T) {
	originalTrackUpdate := scrobbleDispatchNowPlaying
	t.Cleanup(
		func() {
			scrobbleDispatchNowPlaying = originalTrackUpdate
		},
	)

	called := false
	scrobbleDispatchNowPlaying = func(ctx context.Context, req scrobbleprovider.TrackPayload) error {
		called = true
		return nil
	}

	service := &TrackServiceImpl{}
	service.HandleNowPlayingStarted(
		context.Background(), PlaybackEventInput{
			Artist:       "Artist",
			Album:        "Album",
			Track:        "Track",
			Duration:     321,
			PlayerSource: common.PlayerFoobar2000,
		},
	)

	require.False(t, called)
}

func TestHandleTrackPlaybackThresholdProcessesRecord(t *testing.T) {
	originalPush := scrobbleDispatchScrobble
	originalIsDup := modelIsDuplicateTrackPlayRecord
	originalInsert := modelInsertTrackPlayRecord
	originalBatchUpdate := modelBatchUpdateScrobbledStatus
	originalProcess := modelProcessTrackPlayRecord
	originalAppleSet := appleMusicSetFavorite
	originalModelAppleSet := modelSetAppleMusicFavorite
	originalLastfmSet := scrobbleDispatchSetFavorites
	originalModelLastSet := modelSetLastFmFavorite
	originalGetApple := modelGetAppleMusicFavoriteByIdentity
	originalGetLast := modelGetLastFmFavoriteByIdentity
	originalGetPending := modelGetPendingTrackFavoriteSnapshot
	originalGoSafe := telemetryGoOnlySafe
	originalBroadcastRecentPlaysUpdated := websocketBroadcastRecentPlaysUpdated
	originalGetTrackPlayRecordByID := modelGetTrackPlayRecordByID
	originalUpdateAlbumTitleMetadataByID := modelUpdateAlbumTitleMetadataByID
	t.Cleanup(
		func() {
			scrobbleDispatchScrobble = originalPush
			modelIsDuplicateTrackPlayRecord = originalIsDup
			modelInsertTrackPlayRecord = originalInsert
			modelBatchUpdateScrobbledStatus = originalBatchUpdate
			modelProcessTrackPlayRecord = originalProcess
			appleMusicSetFavorite = originalAppleSet
			modelSetAppleMusicFavorite = originalModelAppleSet
			scrobbleDispatchSetFavorites = originalLastfmSet
			modelSetLastFmFavorite = originalModelLastSet
			modelGetAppleMusicFavoriteByIdentity = originalGetApple
			modelGetLastFmFavoriteByIdentity = originalGetLast
			modelGetPendingTrackFavoriteSnapshot = originalGetPending
			telemetryGoOnlySafe = originalGoSafe
			websocketBroadcastRecentPlaysUpdated = originalBroadcastRecentPlaysUpdated
			modelGetTrackPlayRecordByID = originalGetTrackPlayRecordByID
			modelUpdateAlbumTitleMetadataByID = originalUpdateAlbumTitleMetadataByID
		},
	)

	var steps []string
	var capturedReq scrobbleprovider.TrackPayload
	scrobbleDispatchScrobble = func(ctx context.Context, req scrobbleprovider.TrackPayload) error {
		steps = append(steps, "lastfm_push")
		capturedReq = req
		return nil
	}
	modelIsDuplicateTrackPlayRecord = func(
		ctx context.Context, record *model.TrackPlayRecord, window time.Duration,
	) (bool, error) {
		return false, nil
	}

	insertCalled := false
	processCalled := false
	var insertedRecord model.TrackPlayRecord
	modelInsertTrackPlayRecord = func(ctx context.Context, record *model.TrackPlayRecord) error {
		steps = append(steps, "insert_record")
		insertCalled = true
		insertedRecord = *record
		record.ID = 42
		return nil
	}
	var updatedScrobbledIDs []int64
	var updatedScrobbledState bool
	modelBatchUpdateScrobbledStatus = func(ctx context.Context, ids []int64, scrobbled bool) error {
		steps = append(steps, "update_scrobbled")
		updatedScrobbledIDs = append([]int64(nil), ids...)
		updatedScrobbledState = scrobbled
		return nil
	}
	modelProcessTrackPlayRecord = func(ctx context.Context, recordID int64, metadata model.TrackMetadata) error {
		steps = append(steps, "process_record")
		processCalled = true
		require.Equal(t, int64(42), recordID)
		require.Equal(t, int8(8), metadata.TrackNumber)
		return nil
	}
	recentPlaysUpdated := false
	telemetryGoOnlySafe = func(ctx context.Context, fn func(context.Context)) {
		fn(ctx)
	}
	websocketBroadcastRecentPlaysUpdated = func(ctx context.Context) {
		steps = append(steps, "broadcast_recent_plays")
		recentPlaysUpdated = true
	}
	modelGetTrackPlayRecordByID = func(ctx context.Context, id int64) (*model.TrackPlayRecord, error) {
		require.Equal(t, int64(42), id)
		return &model.TrackPlayRecord{ID: id}, nil
	}
	modelUpdateAlbumTitleMetadataByID = func(
		ctx context.Context, albumID int64, metadata *common.AlbumTitleMetadata,
	) error {
		require.Fail(t, "should not update album title metadata when album_id is missing")
		return nil
	}

	service := &TrackServiceImpl{}
	result := service.HandleTrackPlaybackThreshold(
		context.Background(), PlaybackEventInput{
			Artist:            "Artist",
			AlbumArtist:       "Album Artist",
			Album:             "Album",
			Track:             "Track",
			TrackNumber:       8,
			DiscNumber:        2,
			Duration:          245,
			MusicBrainzID:     "mbid",
			PlayerSource:      common.PlayerAppleMusic,
			PlaybackStartedAt: time.Unix(1700000000, 0),
			TraceID:           "0123456789abcdef0123456789abcdef",
			RootSpanID:        "89abcdef01234567",
			TraceSampled:      true,
			Metadata: model.TrackMetadata{
				TrackNumber: 8,
				DiscNumber:  2,
			},
		},
	)

	require.True(t, result.Scrobbled)
	require.True(t, insertCalled)
	require.True(t, processCalled)
	require.False(t, insertedRecord.Scrobbled)
	require.Equal(t, []int64{42}, updatedScrobbledIDs)
	require.True(t, updatedScrobbledState)
	require.Equal(
		t, []string{"insert_record", "process_record", "broadcast_recent_plays", "lastfm_push", "update_scrobbled"},
		steps,
	)
	require.Equal(t, "Artist", capturedReq.Artist)
	require.Equal(t, "Album Artist", capturedReq.AlbumArtist)
	require.Equal(t, "Album Artist", insertedRecord.AlbumArtist)
	require.Equal(t, "Track", capturedReq.Track)
	require.Equal(t, int64(1700000000), capturedReq.PlayedAt.Unix())
	require.Equal(t, "0123456789abcdef0123456789abcdef", insertedRecord.TraceID)
	require.Equal(t, "89abcdef01234567", insertedRecord.RootSpanID)
	require.True(t, insertedRecord.TraceSampled)
	require.True(t, recentPlaysUpdated)
}

func TestHandleTrackPlaybackThresholdSkipsLastfmForFoobar2000ButStillPersistsRecord(t *testing.T) {
	originalPush := scrobbleDispatchScrobble
	originalIsDup := modelIsDuplicateTrackPlayRecord
	originalInsert := modelInsertTrackPlayRecord
	originalBatchUpdate := modelBatchUpdateScrobbledStatus
	originalProcess := modelProcessTrackPlayRecord
	originalGoSafe := telemetryGoOnlySafe
	originalBroadcastRecentPlaysUpdated := websocketBroadcastRecentPlaysUpdated
	originalGetTrackPlayRecordByID := modelGetTrackPlayRecordByID
	t.Cleanup(
		func() {
			scrobbleDispatchScrobble = originalPush
			modelIsDuplicateTrackPlayRecord = originalIsDup
			modelInsertTrackPlayRecord = originalInsert
			modelBatchUpdateScrobbledStatus = originalBatchUpdate
			modelProcessTrackPlayRecord = originalProcess
			telemetryGoOnlySafe = originalGoSafe
			websocketBroadcastRecentPlaysUpdated = originalBroadcastRecentPlaysUpdated
			modelGetTrackPlayRecordByID = originalGetTrackPlayRecordByID
		},
	)

	lastfmCalled := false
	scrobbleDispatchScrobble = func(ctx context.Context, req scrobbleprovider.TrackPayload) error {
		lastfmCalled = true
		return nil
	}
	modelIsDuplicateTrackPlayRecord = func(
		ctx context.Context, record *model.TrackPlayRecord, window time.Duration,
	) (bool, error) {
		return false, nil
	}
	modelBatchUpdateScrobbledStatus = func(ctx context.Context, ids []int64, scrobbled bool) error {
		require.Fail(t, "should not update scrobbled status for Foobar2000")
		return nil
	}

	insertCalled := false
	processCalled := false
	var insertedRecord model.TrackPlayRecord
	modelInsertTrackPlayRecord = func(ctx context.Context, record *model.TrackPlayRecord) error {
		insertCalled = true
		insertedRecord = *record
		record.ID = 77
		return nil
	}
	modelProcessTrackPlayRecord = func(ctx context.Context, recordID int64, metadata model.TrackMetadata) error {
		processCalled = true
		require.Equal(t, int64(77), recordID)
		return nil
	}
	telemetryGoOnlySafe = func(ctx context.Context, fn func(context.Context)) {
		fn(ctx)
	}
	websocketBroadcastRecentPlaysUpdated = func(ctx context.Context) {}
	modelGetTrackPlayRecordByID = func(ctx context.Context, id int64) (*model.TrackPlayRecord, error) {
		return &model.TrackPlayRecord{ID: id}, nil
	}

	service := &TrackServiceImpl{}
	result := service.HandleTrackPlaybackThreshold(
		context.Background(), PlaybackEventInput{
			Artist:            "Artist",
			AlbumArtist:       "Album Artist",
			Album:             "Album",
			Track:             "Track",
			TrackNumber:       2,
			DiscNumber:        1,
			Duration:          245,
			MusicBrainzID:     "mbid",
			PlayerSource:      common.PlayerFoobar2000,
			PlaybackStartedAt: time.Unix(1700000000, 0),
			Metadata: model.TrackMetadata{
				TrackNumber: 2,
				DiscNumber:  1,
			},
		},
	)

	require.False(t, lastfmCalled)
	require.True(t, insertCalled)
	require.True(t, processCalled)
	require.False(t, result.Scrobbled)
	require.False(t, insertedRecord.Scrobbled)
	require.Equal(t, "Foobar2000", insertedRecord.Source)
}

func TestHandleTrackPlaybackThresholdUpdatesAlbumTitleMetadata(t *testing.T) {
	originalPush := scrobbleDispatchScrobble
	originalIsDup := modelIsDuplicateTrackPlayRecord
	originalInsert := modelInsertTrackPlayRecord
	originalBatchUpdate := modelBatchUpdateScrobbledStatus
	originalProcess := modelProcessTrackPlayRecord
	originalGetTrackPlayRecordByID := modelGetTrackPlayRecordByID
	originalUpdateAlbumTitleMetadataByID := modelUpdateAlbumTitleMetadataByID
	originalEnsureAlbumCover := artworkEnsureAlbumCover
	originalGoSafe := telemetryGoOnlySafe
	originalBroadcastRecentPlaysUpdated := websocketBroadcastRecentPlaysUpdated
	t.Cleanup(
		func() {
			scrobbleDispatchScrobble = originalPush
			modelIsDuplicateTrackPlayRecord = originalIsDup
			modelInsertTrackPlayRecord = originalInsert
			modelBatchUpdateScrobbledStatus = originalBatchUpdate
			modelProcessTrackPlayRecord = originalProcess
			modelGetTrackPlayRecordByID = originalGetTrackPlayRecordByID
			modelUpdateAlbumTitleMetadataByID = originalUpdateAlbumTitleMetadataByID
			artworkEnsureAlbumCover = originalEnsureAlbumCover
			telemetryGoOnlySafe = originalGoSafe
			websocketBroadcastRecentPlaysUpdated = originalBroadcastRecentPlaysUpdated
		},
	)

	scrobbleDispatchScrobble = func(ctx context.Context, req scrobbleprovider.TrackPayload) error {
		return nil
	}
	modelIsDuplicateTrackPlayRecord = func(
		ctx context.Context, record *model.TrackPlayRecord, window time.Duration,
	) (bool, error) {
		return false, nil
	}
	modelInsertTrackPlayRecord = func(ctx context.Context, record *model.TrackPlayRecord) error {
		record.ID = 99
		return nil
	}
	modelBatchUpdateScrobbledStatus = func(ctx context.Context, ids []int64, scrobbled bool) error {
		return nil
	}
	modelProcessTrackPlayRecord = func(ctx context.Context, recordID int64, metadata model.TrackMetadata) error {
		require.Equal(t, int64(99), recordID)
		return nil
	}
	modelGetTrackPlayRecordByID = func(ctx context.Context, id int64) (*model.TrackPlayRecord, error) {
		require.Equal(t, int64(99), id)
		return &model.TrackPlayRecord{ID: id, AlbumID: 123}, nil
	}
	artworkEnsureAlbumCover = func(ctx context.Context, input artworklogic.EnsureAlbumCoverInput) error {
		require.Fail(t, "should not update album cover when cover art is missing")
		return nil
	}
	telemetryGoOnlySafe = func(ctx context.Context, fn func(context.Context)) {
		fn(ctx)
	}
	websocketBroadcastRecentPlaysUpdated = func(ctx context.Context) {}

	metadataCalled := false
	modelUpdateAlbumTitleMetadataByID = func(
		ctx context.Context, albumID int64, metadata *common.AlbumTitleMetadata,
	) error {
		metadataCalled = true
		require.Equal(t, int64(123), albumID)
		require.NotNil(t, metadata)
		require.Equal(t, "Album", metadata.SourceDisplayTitle)
		require.Equal(t, "Album", metadata.OfficialTitle)
		require.Len(t, metadata.TitleVersions, 1)
		require.Equal(t, "Deluxe Edition", metadata.TitleVersions[0].Text)
		return nil
	}

	service := &TrackServiceImpl{}
	service.HandleTrackPlaybackThreshold(
		context.Background(), PlaybackEventInput{
			Artist:            "Artist",
			AlbumArtist:       "Album Artist",
			Album:             "Album",
			Track:             "Track",
			Duration:          245,
			PlayerSource:      common.PlayerAppleMusic,
			PlaybackStartedAt: time.Unix(1700000000, 0),
			AlbumTitleMetadata: &common.AlbumTitleMetadata{
				SourceDisplayTitle: "Album",
				OfficialTitle:      "Album",
				TitleVersions: []common.AlbumTitleVersion{
					{
						Text: "Deluxe Edition",
						Type: common.AlbumTitleVersionTypeEdition,
					},
				},
				NormalizedDisplayTitle: "Album (Deluxe Edition)",
			},
			Metadata: model.TrackMetadata{},
		},
	)

	require.True(t, metadataCalled)
}

func TestProbeAndSyncTrackFavoriteAppliesAppleMusicFavorite(t *testing.T) {
	originalGetTrack := modelGetTrackByIdentity
	originalGetTrackWithSubtitle := modelGetTrackByIdentityWithSubtitle
	originalIsFavorite := scrobbleDispatchProbeFavs
	originalAppleSet := appleMusicSetFavorite
	originalModelAppleSet := modelSetAppleMusicFavorite
	originalLastfmSet := scrobbleDispatchSetFavorites
	originalModelLastSet := modelSetLastFmFavorite
	originalGetApple := modelGetAppleMusicFavoriteByIdentity
	originalGetLast := modelGetLastFmFavoriteByIdentity
	originalGetPending := modelGetPendingTrackFavoriteSnapshot
	t.Cleanup(
		func() {
			modelGetTrackByIdentity = originalGetTrack
			modelGetTrackByIdentityWithSubtitle = originalGetTrackWithSubtitle
			scrobbleDispatchProbeFavs = originalIsFavorite
			appleMusicSetFavorite = originalAppleSet
			modelSetAppleMusicFavorite = originalModelAppleSet
			scrobbleDispatchSetFavorites = originalLastfmSet
			modelSetLastFmFavorite = originalModelLastSet
			modelGetAppleMusicFavoriteByIdentity = originalGetApple
			modelGetLastFmFavoriteByIdentity = originalGetLast
			modelGetPendingTrackFavoriteSnapshot = originalGetPending
		},
	)

	appleApplied := false
	lastApplied := false
	modelGetTrackByIdentity = func(
		ctx context.Context, artist, album, track string, trackNumber, discNumber int8,
	) (*model.Track, error) {
		return &model.Track{
			Artist:          artist,
			Album:           album,
			Track:           track,
			TrackNumber:     trackNumber,
			DiscNumber:      discNumber,
			IsAppleMusicFav: appleApplied,
			IsLastFmFav:     lastApplied,
		}, nil
	}
	modelGetTrackByIdentityWithSubtitle = func(
		ctx context.Context, artist, album, albumSubtitle, track string, trackNumber, discNumber int8,
	) (*model.Track, error) {
		return &model.Track{
			Artist:          artist,
			Album:           album,
			AlbumSubtitle:   albumSubtitle,
			Track:           track,
			TrackNumber:     trackNumber,
			DiscNumber:      discNumber,
			IsAppleMusicFav: appleApplied,
			IsLastFmFav:     lastApplied,
		}, nil
	}
	scrobbleDispatchProbeFavs = func(
		ctx context.Context, req scrobbleprovider.TrackPayload,
	) map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteProbeResult {
		return map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteProbeResult{
			scrobbleprovider.ProviderLastFM: {
				Provider: scrobbleprovider.ProviderLastFM, Known: true,
				Favorited: false,
			},
		}
	}
	appleCalls := 0
	lastfmCalls := 0
	appleMusicSetFavorite = func(ctx context.Context, favorited bool) error {
		appleCalls++
		require.True(t, favorited)
		return nil
	}
	modelSetAppleMusicFavorite = func(params model.SetFavoriteParams) error {
		appleApplied = params.IsFavorite
		return nil
	}
	scrobbleDispatchSetFavorites = func(
		ctx context.Context, req scrobbleprovider.TrackPayload, favorited bool,
	) map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteOpResult {
		lastfmCalls++
		require.True(t, favorited)
		return map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteOpResult{
			scrobbleprovider.ProviderLastFM: {
				Provider: scrobbleprovider.ProviderLastFM, Attempted: true,
				Succeeded: true,
			},
		}
	}
	modelSetLastFmFavorite = func(params model.SetFavoriteParams) error {
		lastApplied = params.IsFavorite
		return nil
	}
	modelGetAppleMusicFavoriteByIdentity = func(
		ctx context.Context, artist, album, track string, trackNumber, discNumber int8,
	) (bool, error) {
		return true, nil
	}
	modelGetLastFmFavoriteByIdentity = func(
		ctx context.Context, artist, album, track string, trackNumber, discNumber int8,
	) (bool, error) {
		return true, nil
	}
	modelGetPendingTrackFavoriteSnapshot = func(
		ctx context.Context, identity model.TrackIdentity,
	) (*model.TrackFavoritePendingSnapshot, error) {
		return &model.TrackFavoritePendingSnapshot{}, nil
	}

	service := &TrackServiceImpl{}
	result := service.ProbeAndSyncTrackFavorite(
		context.Background(), PlaybackEventInput{
			Artist:                  "Artist",
			Album:                   "Album",
			Track:                   "Track",
			TrackNumber:             1,
			DiscNumber:              1,
			PlayerSource:            common.PlayerAppleMusic,
			TrackChanged:            true,
			ControllerFavoriteKnown: true,
			ControllerFavorite:      true,
			Metadata: model.TrackMetadata{
				Confidence:  common.TrackMetadataConfidenceHigh,
				TrackNumber: 1,
				DiscNumber:  1,
			},
		},
	)

	require.True(t, result.AppleMusic)
	require.True(t, result.LastFM)
	require.Equal(t, common.TrackFavoriteStateFavorited, result.AppleMusicState)
	require.Equal(t, common.TrackFavoriteStateFavorited, result.LastFMState)
	require.Equal(t, 1, appleCalls)
	require.Equal(t, 1, lastfmCalls)
}

func TestProbeAndSyncTrackFavoriteSkipsUnsafeLookup(t *testing.T) {
	originalGetTrack := modelGetTrackByIdentity
	originalGetTrackWithSubtitle := modelGetTrackByIdentityWithSubtitle
	originalIsFavorite := scrobbleDispatchProbeFavs
	originalGetPending := modelGetPendingTrackFavoriteSnapshot
	t.Cleanup(
		func() {
			modelGetTrackByIdentity = originalGetTrack
			modelGetTrackByIdentityWithSubtitle = originalGetTrackWithSubtitle
			scrobbleDispatchProbeFavs = originalIsFavorite
			modelGetPendingTrackFavoriteSnapshot = originalGetPending
		},
	)

	modelGetTrackByIdentity = func(
		ctx context.Context, artist, album, track string, trackNumber, discNumber int8,
	) (*model.Track, error) {
		return nil, errors.New("should not be called")
	}
	modelGetTrackByIdentityWithSubtitle = func(
		ctx context.Context, artist, album, albumSubtitle, track string, trackNumber, discNumber int8,
	) (*model.Track, error) {
		return nil, errors.New("should not be called")
	}
	scrobbleDispatchProbeFavs = func(
		ctx context.Context, req scrobbleprovider.TrackPayload,
	) map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteProbeResult {
		return map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteProbeResult{
			scrobbleprovider.ProviderLastFM: {
				Provider: scrobbleprovider.ProviderLastFM,
				Err:      errors.New("should not be called"),
			},
		}
	}
	modelGetPendingTrackFavoriteSnapshot = func(
		ctx context.Context, identity model.TrackIdentity,
	) (*model.TrackFavoritePendingSnapshot, error) {
		return &model.TrackFavoritePendingSnapshot{}, nil
	}

	service := &TrackServiceImpl{}
	result := service.ProbeAndSyncTrackFavorite(
		context.Background(), PlaybackEventInput{
			Artist:   "Artist",
			Album:    "Album",
			Track:    "Track",
			Metadata: model.TrackMetadata{Confidence: common.TrackMetadataConfidenceLow},
		},
	)

	require.False(t, result.AppleMusic)
	require.False(t, result.LastFM)
	require.Equal(t, common.TrackFavoriteStateNotFavorited, result.FavoriteState)
	require.Equal(t, common.TrackMetadataConfidenceLow, result.Confidence)
}

func TestProbeAndSyncTrackFavoriteReusesProjectionCacheWhenProbeUnchanged(t *testing.T) {
	originalGetTrack := modelGetTrackByIdentity
	originalGetTrackWithSubtitle := modelGetTrackByIdentityWithSubtitle
	originalIsFavorite := scrobbleDispatchProbeFavs
	originalGetPending := modelGetPendingTrackFavoriteSnapshot
	originalVersion := favoriteProjectionVersion.Load()
	favoriteProjectionVersion.Store(0)
	t.Cleanup(
		func() {
			modelGetTrackByIdentity = originalGetTrack
			modelGetTrackByIdentityWithSubtitle = originalGetTrackWithSubtitle
			scrobbleDispatchProbeFavs = originalIsFavorite
			modelGetPendingTrackFavoriteSnapshot = originalGetPending
			favoriteProjectionVersion.Store(originalVersion)
		},
	)

	trackLookups := 0
	pendingLookups := 0
	modelGetTrackByIdentity = func(
		ctx context.Context, artist, album, track string, trackNumber, discNumber int8,
	) (*model.Track, error) {
		trackLookups++
		return &model.Track{
			Artist:      artist,
			Album:       album,
			Track:       track,
			TrackNumber: trackNumber,
			DiscNumber:  discNumber,
		}, nil
	}
	modelGetTrackByIdentityWithSubtitle = func(
		ctx context.Context, artist, album, albumSubtitle, track string, trackNumber, discNumber int8,
	) (*model.Track, error) {
		trackLookups++
		return &model.Track{
			Artist:        artist,
			Album:         album,
			AlbumSubtitle: albumSubtitle,
			Track:         track,
			TrackNumber:   trackNumber,
			DiscNumber:    discNumber,
		}, nil
	}
	scrobbleDispatchProbeFavs = func(
		ctx context.Context, req scrobbleprovider.TrackPayload,
	) map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteProbeResult {
		return map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteProbeResult{
			scrobbleprovider.ProviderLastFM: {
				Provider: scrobbleprovider.ProviderLastFM, Known: true,
				Favorited: false,
			},
		}
	}
	modelGetPendingTrackFavoriteSnapshot = func(
		ctx context.Context, identity model.TrackIdentity,
	) (*model.TrackFavoritePendingSnapshot, error) {
		pendingLookups++
		return &model.TrackFavoritePendingSnapshot{}, nil
	}

	service := &TrackServiceImpl{}
	input := PlaybackEventInput{
		Artist:                  "Artist",
		Album:                   "Album",
		Track:                   "Track",
		TrackNumber:             1,
		DiscNumber:              1,
		PlayerSource:            common.PlayerAppleMusic,
		TrackChanged:            true,
		ControllerFavoriteKnown: true,
		ControllerFavorite:      false,
		Metadata: model.TrackMetadata{
			Confidence:  common.TrackMetadataConfidenceHigh,
			TrackNumber: 1,
			DiscNumber:  1,
		},
	}

	first := service.ProbeAndSyncTrackFavorite(context.Background(), input)
	input.TrackChanged = false
	second := service.ProbeAndSyncTrackFavorite(context.Background(), input)

	require.Equal(t, first.TrackFavoriteProjection, second.TrackFavoriteProjection)
	require.Equal(t, 2, trackLookups)
	require.Equal(t, 1, pendingLookups)
}

func TestProbeAndSyncTrackFavoriteInvalidatesProjectionCacheOnVersionChange(t *testing.T) {
	originalGetTrack := modelGetTrackByIdentity
	originalGetTrackWithSubtitle := modelGetTrackByIdentityWithSubtitle
	originalIsFavorite := scrobbleDispatchProbeFavs
	originalGetPending := modelGetPendingTrackFavoriteSnapshot
	originalVersion := favoriteProjectionVersion.Load()
	favoriteProjectionVersion.Store(0)
	t.Cleanup(
		func() {
			modelGetTrackByIdentity = originalGetTrack
			modelGetTrackByIdentityWithSubtitle = originalGetTrackWithSubtitle
			scrobbleDispatchProbeFavs = originalIsFavorite
			modelGetPendingTrackFavoriteSnapshot = originalGetPending
			favoriteProjectionVersion.Store(originalVersion)
		},
	)

	trackLookups := 0
	pendingLookups := 0
	modelGetTrackByIdentity = func(
		ctx context.Context, artist, album, track string, trackNumber, discNumber int8,
	) (*model.Track, error) {
		trackLookups++
		return &model.Track{
			Artist:      artist,
			Album:       album,
			Track:       track,
			TrackNumber: trackNumber,
			DiscNumber:  discNumber,
		}, nil
	}
	modelGetTrackByIdentityWithSubtitle = func(
		ctx context.Context, artist, album, albumSubtitle, track string, trackNumber, discNumber int8,
	) (*model.Track, error) {
		trackLookups++
		return &model.Track{
			Artist:        artist,
			Album:         album,
			AlbumSubtitle: albumSubtitle,
			Track:         track,
			TrackNumber:   trackNumber,
			DiscNumber:    discNumber,
		}, nil
	}
	scrobbleDispatchProbeFavs = func(
		ctx context.Context, req scrobbleprovider.TrackPayload,
	) map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteProbeResult {
		return map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteProbeResult{
			scrobbleprovider.ProviderLastFM: {
				Provider: scrobbleprovider.ProviderLastFM, Known: true,
				Favorited: false,
			},
		}
	}
	modelGetPendingTrackFavoriteSnapshot = func(
		ctx context.Context, identity model.TrackIdentity,
	) (*model.TrackFavoritePendingSnapshot, error) {
		pendingLookups++
		return &model.TrackFavoritePendingSnapshot{}, nil
	}

	service := &TrackServiceImpl{}
	input := PlaybackEventInput{
		Artist:                  "Artist",
		Album:                   "Album",
		Track:                   "Track",
		TrackNumber:             1,
		DiscNumber:              1,
		PlayerSource:            common.PlayerAppleMusic,
		TrackChanged:            true,
		ControllerFavoriteKnown: true,
		ControllerFavorite:      false,
		Metadata: model.TrackMetadata{
			Confidence:  common.TrackMetadataConfidenceHigh,
			TrackNumber: 1,
			DiscNumber:  1,
		},
	}

	service.ProbeAndSyncTrackFavorite(context.Background(), input)
	input.TrackChanged = false
	favoriteProjectionVersion.Add(1)
	service.ProbeAndSyncTrackFavorite(context.Background(), input)

	require.Equal(t, 3, trackLookups)
	require.Equal(t, 2, pendingLookups)
}

func TestProbeAndSyncTrackFavoriteUsesLastfmHotCacheAndBackoff(t *testing.T) {
	originalGetTrack := modelGetTrackByIdentity
	originalGetTrackWithSubtitle := modelGetTrackByIdentityWithSubtitle
	originalIsFavorite := scrobbleDispatchProbeFavs
	originalGetPending := modelGetPendingTrackFavoriteSnapshot
	originalNow := timeNow
	originalVersion := favoriteProjectionVersion.Load()
	favoriteProjectionVersion.Store(0)
	now := time.Date(2026, 3, 29, 16, 0, 0, 0, time.UTC)
	timeNow = func() time.Time { return now }
	t.Cleanup(
		func() {
			modelGetTrackByIdentity = originalGetTrack
			modelGetTrackByIdentityWithSubtitle = originalGetTrackWithSubtitle
			scrobbleDispatchProbeFavs = originalIsFavorite
			modelGetPendingTrackFavoriteSnapshot = originalGetPending
			timeNow = originalNow
			favoriteProjectionVersion.Store(originalVersion)
		},
	)

	modelGetTrackByIdentity = func(
		ctx context.Context, artist, album, track string, trackNumber, discNumber int8,
	) (*model.Track, error) {
		return &model.Track{
			Artist:      artist,
			Album:       album,
			Track:       track,
			TrackNumber: trackNumber,
			DiscNumber:  discNumber,
		}, nil
	}
	modelGetTrackByIdentityWithSubtitle = func(
		ctx context.Context, artist, album, albumSubtitle, track string, trackNumber, discNumber int8,
	) (*model.Track, error) {
		return &model.Track{
			Artist:        artist,
			Album:         album,
			AlbumSubtitle: albumSubtitle,
			Track:         track,
			TrackNumber:   trackNumber,
			DiscNumber:    discNumber,
		}, nil
	}
	modelGetPendingTrackFavoriteSnapshot = func(
		ctx context.Context, identity model.TrackIdentity,
	) (*model.TrackFavoritePendingSnapshot, error) {
		return &model.TrackFavoritePendingSnapshot{}, nil
	}

	lastfmCalls := 0
	scrobbleDispatchProbeFavs = func(
		ctx context.Context, req scrobbleprovider.TrackPayload,
	) map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteProbeResult {
		lastfmCalls++
		return map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteProbeResult{
			scrobbleprovider.ProviderLastFM: {
				Provider: scrobbleprovider.ProviderLastFM, Known: true,
				Favorited: false,
			},
		}
	}

	service := NewTrackService().(*TrackServiceImpl)
	input := PlaybackEventInput{
		Artist:                  "Artist",
		Album:                   "Album",
		Track:                   "Track",
		TrackNumber:             1,
		DiscNumber:              1,
		PlayerSource:            common.PlayerAppleMusic,
		TrackChanged:            true,
		ControllerFavoriteKnown: true,
		ControllerFavorite:      false,
		Metadata: model.TrackMetadata{
			Confidence:  common.TrackMetadataConfidenceHigh,
			TrackNumber: 1,
			DiscNumber:  1,
		},
	}

	service.ProbeAndSyncTrackFavorite(context.Background(), input)
	input.TrackChanged = false
	service.ProbeAndSyncTrackFavorite(context.Background(), input)
	require.Equal(t, 1, lastfmCalls)

	now = now.Add(16 * time.Second)
	service.ProbeAndSyncTrackFavorite(context.Background(), input)
	require.Equal(t, 2, lastfmCalls)

	now = now.Add(20 * time.Second)
	service.ProbeAndSyncTrackFavorite(context.Background(), input)
	require.Equal(t, 2, lastfmCalls)

	now = now.Add(11 * time.Second)
	service.ProbeAndSyncTrackFavorite(context.Background(), input)
	require.Equal(t, 3, lastfmCalls)
}

func TestProbeAndSyncTrackFavoriteInvalidatesLastfmHotCacheOnVersionChange(t *testing.T) {
	originalGetTrack := modelGetTrackByIdentity
	originalGetTrackWithSubtitle := modelGetTrackByIdentityWithSubtitle
	originalIsFavorite := scrobbleDispatchProbeFavs
	originalGetPending := modelGetPendingTrackFavoriteSnapshot
	originalNow := timeNow
	originalVersion := favoriteProjectionVersion.Load()
	favoriteProjectionVersion.Store(0)
	now := time.Date(2026, 3, 29, 16, 0, 0, 0, time.UTC)
	timeNow = func() time.Time { return now }
	t.Cleanup(
		func() {
			modelGetTrackByIdentity = originalGetTrack
			modelGetTrackByIdentityWithSubtitle = originalGetTrackWithSubtitle
			scrobbleDispatchProbeFavs = originalIsFavorite
			modelGetPendingTrackFavoriteSnapshot = originalGetPending
			timeNow = originalNow
			favoriteProjectionVersion.Store(originalVersion)
		},
	)

	modelGetTrackByIdentity = func(
		ctx context.Context, artist, album, track string, trackNumber, discNumber int8,
	) (*model.Track, error) {
		return &model.Track{
			Artist:      artist,
			Album:       album,
			Track:       track,
			TrackNumber: trackNumber,
			DiscNumber:  discNumber,
		}, nil
	}
	modelGetTrackByIdentityWithSubtitle = func(
		ctx context.Context, artist, album, albumSubtitle, track string, trackNumber, discNumber int8,
	) (*model.Track, error) {
		return &model.Track{
			Artist:        artist,
			Album:         album,
			AlbumSubtitle: albumSubtitle,
			Track:         track,
			TrackNumber:   trackNumber,
			DiscNumber:    discNumber,
		}, nil
	}
	modelGetPendingTrackFavoriteSnapshot = func(
		ctx context.Context, identity model.TrackIdentity,
	) (*model.TrackFavoritePendingSnapshot, error) {
		return &model.TrackFavoritePendingSnapshot{}, nil
	}

	lastfmCalls := 0
	scrobbleDispatchProbeFavs = func(
		ctx context.Context, req scrobbleprovider.TrackPayload,
	) map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteProbeResult {
		lastfmCalls++
		return map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteProbeResult{
			scrobbleprovider.ProviderLastFM: {
				Provider: scrobbleprovider.ProviderLastFM, Known: true,
				Favorited: false,
			},
		}
	}

	service := NewTrackService().(*TrackServiceImpl)
	input := PlaybackEventInput{
		Artist:                  "Artist",
		Album:                   "Album",
		Track:                   "Track",
		TrackNumber:             1,
		DiscNumber:              1,
		PlayerSource:            common.PlayerAppleMusic,
		TrackChanged:            true,
		ControllerFavoriteKnown: true,
		ControllerFavorite:      false,
		Metadata: model.TrackMetadata{
			Confidence:  common.TrackMetadataConfidenceHigh,
			TrackNumber: 1,
			DiscNumber:  1,
		},
	}

	service.ProbeAndSyncTrackFavorite(context.Background(), input)
	input.TrackChanged = false
	service.ProbeAndSyncTrackFavorite(context.Background(), input)
	require.Equal(t, 1, lastfmCalls)

	favoriteProjectionVersion.Add(1)
	service.ProbeAndSyncTrackFavorite(context.Background(), input)
	require.Equal(t, 2, lastfmCalls)
}

func TestBuildAppleMusicPlaybackEventInput(t *testing.T) {
	originalGenreFn := cacheGetEnglishGenre
	cacheGetEnglishGenre = func(genre string) string {
		if genre == "搖滾" || genre == "摇滚" {
			return "Rock"
		}
		return genre
	}
	t.Cleanup(
		func() {
			cacheGetEnglishGenre = originalGenreFn
		},
	)

	playedAt := time.Date(2026, 11, 15, 10, 30, 0, 0, time.UTC)
	fav := true
	eventInput := BuildAppleMusicPlaybackEventInput(
		ExternalPlaybackRecordInput{
			IdempotencyKey:  "key-1",
			Title:           "Another Brick In the Wall, Pt. 2",
			Artist:          "萬能青年旅店",
			AlbumArtist:     "",
			Album:           "Omnipotent Youth - EP (Deluxe Edition)",
			Genre:           "搖滾",
			Composer:        "董亞千",
			TrackNumber:     2,
			DiscNumber:      0,
			Duration:        238,
			ReleaseDate:     "2020-12-22",
			ReleaseYear:     2020,
			PlayedAt:        playedAt,
			UniqueID:        "987654321",
			BundleID:        "com.apple.Music",
			IsAppleMusicFav: &fav,
		},
	)

	require.Equal(t, "Another Brick In the Wall, Pt. 2", eventInput.Track)
	require.Equal(t, "万能青年旅店", eventInput.Artist)
	require.Equal(t, "万能青年旅店", eventInput.AlbumArtist)
	require.Equal(t, "Omnipotent Youth", eventInput.Album)
	require.Equal(t, "Deluxe Edition", eventInput.AlbumSubtitle)
	require.NotNil(t, eventInput.AlbumTitleMetadata)
	require.Equal(t, "ep", eventInput.AlbumTitleMetadata.ReleaseType)
	require.Equal(t, int8(2), eventInput.TrackNumber)
	require.Equal(t, int8(1), eventInput.DiscNumber)
	require.Equal(t, int64(238), eventInput.Duration)
	require.Equal(t, common.PlayerAppleMusic, eventInput.PlayerSource)
	require.Equal(t, playedAt, eventInput.PlaybackStartedAt)
	require.Equal(t, "Rock", eventInput.Metadata.Genre)
	require.Equal(t, "董亚千", eventInput.Metadata.Composer)
	require.Equal(t, common.TrackMetadataConfidenceMedium, eventInput.Metadata.Confidence)
	require.False(t, eventInput.ControllerFavoriteKnown)
	require.False(t, eventInput.ControllerFavorite)
}

func TestIngestAppleMusicPlaybackBatch(t *testing.T) {
	originalPush := scrobbleDispatchScrobble
	originalIsDup := modelIsDuplicateTrackPlayRecord
	originalInsert := modelInsertTrackPlayRecord
	originalBatchUpdate := modelBatchUpdateScrobbledStatus
	originalProcess := modelProcessTrackPlayRecord
	originalGetRecord := modelGetTrackPlayRecordByID
	originalGoSafe := telemetryGoOnlySafe
	originalBroadcast := websocketBroadcastRecentPlaysUpdated
	t.Cleanup(
		func() {
			scrobbleDispatchScrobble = originalPush
			modelIsDuplicateTrackPlayRecord = originalIsDup
			modelInsertTrackPlayRecord = originalInsert
			modelBatchUpdateScrobbledStatus = originalBatchUpdate
			modelProcessTrackPlayRecord = originalProcess
			modelGetTrackPlayRecordByID = originalGetRecord
			telemetryGoOnlySafe = originalGoSafe
			websocketBroadcastRecentPlaysUpdated = originalBroadcast
		},
	)

	var pushedTimestamps []int64
	var pushedTracks []string
	scrobbleDispatchScrobble = func(ctx context.Context, req scrobbleprovider.TrackPayload) error {
		pushedTimestamps = append(pushedTimestamps, req.PlayedAt.Unix())
		pushedTracks = append(pushedTracks, req.Track)
		return nil
	}

	insertedCount := 0
	modelIsDuplicateTrackPlayRecord = func(
		ctx context.Context, record *model.TrackPlayRecord, window time.Duration,
	) (bool, error) {
		require.Equal(t, 60*time.Second, window)
		return record.Track == "Dup Track", nil
	}
	modelInsertTrackPlayRecord = func(ctx context.Context, record *model.TrackPlayRecord) error {
		insertedCount++
		record.ID = int64(insertedCount)
		return nil
	}
	modelBatchUpdateScrobbledStatus = func(ctx context.Context, ids []int64, scrobbled bool) error {
		return nil
	}
	modelProcessTrackPlayRecord = func(ctx context.Context, recordID int64, metadata model.TrackMetadata) error {
		return nil
	}
	modelGetTrackPlayRecordByID = func(ctx context.Context, id int64) (*model.TrackPlayRecord, error) {
		return &model.TrackPlayRecord{ID: id}, nil
	}
	telemetryGoOnlySafe = func(ctx context.Context, fn func(context.Context)) {
		fn(ctx)
	}
	websocketBroadcastRecentPlaysUpdated = func(ctx context.Context) {}

	tEarly := time.Date(2026, 11, 15, 8, 0, 0, 0, time.UTC)
	tLate := time.Date(2026, 11, 15, 9, 0, 0, 0, time.UTC)

	service := &TrackServiceImpl{}
	res, err := service.IngestAppleMusicPlaybackBatch(
		t.Context(), []ExternalPlaybackRecordInput{
			{
				IdempotencyKey: "k-late",
				Title:          "Late Track",
				Artist:         "Artist A",
				Album:          "Album A",
				TrackNumber:    2,
				Duration:       210,
				PlayedAt:       tLate,
			},
			{
				IdempotencyKey: "k-dup",
				Title:          "Dup Track",
				Artist:         "Artist A",
				Album:          "Album A",
				TrackNumber:    3,
				Duration:       180,
				PlayedAt:       tEarly.Add(10 * time.Minute),
			},
			{
				IdempotencyKey: "k-invalid",
				Title:          "No Album Track",
				Artist:         "Artist A",
				Album:          "",
				PlayedAt:       tEarly.Add(5 * time.Minute),
			},
			{
				IdempotencyKey: "k-early",
				Title:          "Early Track",
				Artist:         "Artist A",
				Album:          "Album A",
				TrackNumber:    1,
				Duration:       200,
				PlayedAt:       tEarly,
			},
		},
	)

	require.NoError(t, err)
	require.Equal(t, 2, res.AcceptedCount)
	require.Equal(t, 1, res.DuplicateCount)
	require.Equal(t, 2, res.ScrobbledCount)
	require.Equal(t, 1, res.FailedCount)
	require.ElementsMatch(t, []string{"k-early", "k-dup", "k-late"}, res.AcceptedKeys)
	require.Equal(t, []string{"k-invalid"}, res.FailedKeys)
	// 确认按时间升序补推 Last.fm，且重复曲目不会重复推 Last.fm
	require.Equal(t, []string{"Early Track", "Late Track"}, pushedTracks)
	require.Equal(t, []int64{tEarly.Unix(), tLate.Unix()}, pushedTimestamps)
	require.Equal(t, 2, insertedCount)
}

func TestParseAppleMusicAlbumMetadataNormalizesFullwidthAndSimplified(t *testing.T) {
	cleanAlbum, subtitle, meta := ParseAppleMusicAlbumMetadata("萬能青年旅店 - EP （Deluxe Edition）")

	require.Equal(t, "万能青年旅店", cleanAlbum)
	require.Equal(t, "Deluxe Edition", subtitle)
	require.Equal(t, "ep", meta.ReleaseType)

	// 无空格括号与全角逗号也应统一转换为半角并完成繁转简
	plainAlbum, plainSubtitle, _ := ParseAppleMusicAlbumMetadata("萬能青年旅店，現場版（2026）")
	require.Equal(t, "万能青年旅店,现场版(2026)", plainAlbum)
	require.Empty(t, plainSubtitle)
}

func TestHandleTrackPlaybackThresholdPrefersStoredNormalizedGenre(t *testing.T) {
	originalPush := scrobbleDispatchScrobble
	originalIsDup := modelIsDuplicateTrackPlayRecord
	originalInsert := modelInsertTrackPlayRecord
	originalBatchUpdate := modelBatchUpdateScrobbledStatus
	originalProcess := modelProcessTrackPlayRecord
	originalGetRecord := modelGetTrackPlayRecordByID
	originalIncrementGenre := modelIncrementGenrePlayCount
	originalNormalizeGenre := modelNormalizeGenre
	originalGoSafe := telemetryGoOnlySafe
	originalBroadcast := websocketBroadcastRecentPlaysUpdated
	t.Cleanup(
		func() {
			scrobbleDispatchScrobble = originalPush
			modelIsDuplicateTrackPlayRecord = originalIsDup
			modelInsertTrackPlayRecord = originalInsert
			modelBatchUpdateScrobbledStatus = originalBatchUpdate
			modelProcessTrackPlayRecord = originalProcess
			modelGetTrackPlayRecordByID = originalGetRecord
			modelIncrementGenrePlayCount = originalIncrementGenre
			modelNormalizeGenre = originalNormalizeGenre
			telemetryGoOnlySafe = originalGoSafe
			websocketBroadcastRecentPlaysUpdated = originalBroadcast
		},
	)

	scrobbleDispatchScrobble = func(ctx context.Context, req scrobbleprovider.TrackPayload) error {
		return nil
	}
	modelIsDuplicateTrackPlayRecord = func(
		ctx context.Context, record *model.TrackPlayRecord, window time.Duration,
	) (bool, error) {
		return false, nil
	}
	modelInsertTrackPlayRecord = func(ctx context.Context, record *model.TrackPlayRecord) error {
		record.ID = 100
		return nil
	}
	modelBatchUpdateScrobbledStatus = func(ctx context.Context, ids []int64, scrobbled bool) error {
		return nil
	}
	modelProcessTrackPlayRecord = func(ctx context.Context, recordID int64, metadata model.TrackMetadata) error {
		return nil
	}
	telemetryGoOnlySafe = func(ctx context.Context, fn func(context.Context)) {}
	websocketBroadcastRecentPlaysUpdated = func(ctx context.Context) {}
	modelNormalizeGenre = model.NormalizeGenre

	var incrementedGenres []string
	modelIncrementGenrePlayCount = func(ctx context.Context, name string) error {
		incrementedGenres = append(incrementedGenres, name)
		return nil
	}

	service := &TrackServiceImpl{}

	// 场景 1：playRecord 已回填归因后的标准流派，优先使用 playRecord.Genre
	modelGetTrackPlayRecordByID = func(ctx context.Context, id int64) (*model.TrackPlayRecord, error) {
		return &model.TrackPlayRecord{ID: id, Genre: "Alternative Rock"}, nil
	}
	service.HandleTrackPlaybackThreshold(
		t.Context(), PlaybackEventInput{
			Artist:            "大象体操",
			Album:             "世界",
			Track:             "银河",
			Duration:          240,
			PlayerSource:      common.PlayerAppleMusic,
			PlaybackStartedAt: time.Unix(1700000000, 0),
			Metadata: model.TrackMetadata{
				Genre: "獨立搖滾, Pop",
			},
		},
	)

	// 场景 2：playRecord 流派为空时，退回 input.Metadata.Genre 并经 NormalizeGenre 提取首段且繁转简
	modelGetTrackPlayRecordByID = func(ctx context.Context, id int64) (*model.TrackPlayRecord, error) {
		return &model.TrackPlayRecord{ID: id, Genre: ""}, nil
	}
	service.HandleTrackPlaybackThreshold(
		t.Context(), PlaybackEventInput{
			Artist:            "顺子",
			Album:             "I Am Not a Star",
			Track:             "摇篮曲",
			Duration:          220,
			PlayerSource:      common.PlayerAppleMusic,
			PlaybackStartedAt: time.Unix(1700000300, 0),
			Metadata: model.TrackMetadata{
				Genre: "獨立搖滾, Pop",
			},
		},
	)

	require.Equal(t, []string{"Alternative Rock", "独立摇滚"}, incrementedGenres)
}

func TestHandleTrackPlaybackThresholdPersistsRecordWhenLastfmFails(t *testing.T) {
	originalPush := scrobbleDispatchScrobble
	originalIsDup := modelIsDuplicateTrackPlayRecord
	originalInsert := modelInsertTrackPlayRecord
	originalBatchUpdate := modelBatchUpdateScrobbledStatus
	originalProcess := modelProcessTrackPlayRecord
	originalGetRecord := modelGetTrackPlayRecordByID
	originalGoSafe := telemetryGoOnlySafe
	originalBroadcast := websocketBroadcastRecentPlaysUpdated
	t.Cleanup(
		func() {
			scrobbleDispatchScrobble = originalPush
			modelIsDuplicateTrackPlayRecord = originalIsDup
			modelInsertTrackPlayRecord = originalInsert
			modelBatchUpdateScrobbledStatus = originalBatchUpdate
			modelProcessTrackPlayRecord = originalProcess
			modelGetTrackPlayRecordByID = originalGetRecord
			telemetryGoOnlySafe = originalGoSafe
			websocketBroadcastRecentPlaysUpdated = originalBroadcast
		},
	)

	scrobbleDispatchScrobble = func(ctx context.Context, req scrobbleprovider.TrackPayload) error {
		return errors.New("lastfm timeout")
	}
	modelIsDuplicateTrackPlayRecord = func(
		ctx context.Context, record *model.TrackPlayRecord, window time.Duration,
	) (bool, error) {
		return false, nil
	}
	inserted := false
	processed := false
	recentPlaysBroadcasted := false
	var storedScrobbled bool
	modelInsertTrackPlayRecord = func(ctx context.Context, record *model.TrackPlayRecord) error {
		inserted = true
		storedScrobbled = record.Scrobbled
		record.ID = 301
		return nil
	}
	modelProcessTrackPlayRecord = func(ctx context.Context, recordID int64, metadata model.TrackMetadata) error {
		processed = true
		return nil
	}
	modelGetTrackPlayRecordByID = func(ctx context.Context, id int64) (*model.TrackPlayRecord, error) {
		return &model.TrackPlayRecord{ID: id}, nil
	}
	telemetryGoOnlySafe = func(ctx context.Context, fn func(context.Context)) {
		fn(ctx)
	}
	websocketBroadcastRecentPlaysUpdated = func(ctx context.Context) {
		recentPlaysBroadcasted = true
	}
	modelBatchUpdateScrobbledStatus = func(ctx context.Context, ids []int64, scrobbled bool) error {
		require.Fail(t, "should not mark record as scrobbled when Last.fm fails")
		return nil
	}

	service := &TrackServiceImpl{}
	result := service.HandleTrackPlaybackThreshold(
		t.Context(), PlaybackEventInput{
			Artist:            "Artist",
			Album:             "Album",
			Track:             "Track",
			Duration:          200,
			PlayerSource:      common.PlayerAppleMusic,
			PlaybackStartedAt: time.Unix(1700000000, 0),
		},
	)

	require.True(t, inserted)
	require.True(t, processed)
	require.True(t, recentPlaysBroadcasted)
	require.False(t, storedScrobbled)
	require.False(t, result.Scrobbled)
}

func TestHandleTrackPlaybackThresholdRetriesInsertOnTransientError(t *testing.T) {
	originalPush := scrobbleDispatchScrobble
	originalIsDup := modelIsDuplicateTrackPlayRecord
	originalInsert := modelInsertTrackPlayRecord
	originalBatchUpdate := modelBatchUpdateScrobbledStatus
	originalProcess := modelProcessTrackPlayRecord
	originalGetRecord := modelGetTrackPlayRecordByID
	originalGoSafe := telemetryGoOnlySafe
	originalBroadcast := websocketBroadcastRecentPlaysUpdated
	originalDelays := playbackInsertRetryDelays
	t.Cleanup(
		func() {
			scrobbleDispatchScrobble = originalPush
			modelIsDuplicateTrackPlayRecord = originalIsDup
			modelInsertTrackPlayRecord = originalInsert
			modelBatchUpdateScrobbledStatus = originalBatchUpdate
			modelProcessTrackPlayRecord = originalProcess
			modelGetTrackPlayRecordByID = originalGetRecord
			telemetryGoOnlySafe = originalGoSafe
			websocketBroadcastRecentPlaysUpdated = originalBroadcast
			playbackInsertRetryDelays = originalDelays
		},
	)

	playbackInsertRetryDelays = []time.Duration{time.Millisecond, time.Millisecond}
	modelIsDuplicateTrackPlayRecord = func(
		ctx context.Context, record *model.TrackPlayRecord, window time.Duration,
	) (bool, error) {
		return false, nil
	}

	insertAttempts := 0
	modelInsertTrackPlayRecord = func(ctx context.Context, record *model.TrackPlayRecord) error {
		insertAttempts++
		if insertAttempts == 1 {
			return errors.New("mysql connection reset")
		}
		record.ID = 405
		return nil
	}
	modelProcessTrackPlayRecord = func(ctx context.Context, recordID int64, metadata model.TrackMetadata) error {
		require.Equal(t, int64(405), recordID)
		return nil
	}
	modelGetTrackPlayRecordByID = func(ctx context.Context, id int64) (*model.TrackPlayRecord, error) {
		return &model.TrackPlayRecord{ID: id}, nil
	}
	telemetryGoOnlySafe = func(ctx context.Context, fn func(context.Context)) {
		fn(ctx)
	}
	websocketBroadcastRecentPlaysUpdated = func(ctx context.Context) {}
	scrobbleDispatchScrobble = func(ctx context.Context, req scrobbleprovider.TrackPayload) error {
		return nil
	}
	batchUpdated := false
	modelBatchUpdateScrobbledStatus = func(ctx context.Context, ids []int64, scrobbled bool) error {
		batchUpdated = true
		require.Equal(t, []int64{405}, ids)
		require.True(t, scrobbled)
		return nil
	}

	service := &TrackServiceImpl{}
	result := service.HandleTrackPlaybackThreshold(
		t.Context(), PlaybackEventInput{
			Artist:            "Artist",
			Album:             "Album",
			Track:             "Track",
			Duration:          200,
			PlayerSource:      common.PlayerAppleMusic,
			PlaybackStartedAt: time.Unix(1700000000, 0),
		},
	)

	require.Equal(t, 2, insertAttempts)
	require.True(t, batchUpdated)
	require.True(t, result.Scrobbled)
}

func TestNormalizeAppleMusicAlbumArtistNormalizesCompilationAliases(t *testing.T) {
	require.Equal(t, common.CompilationAlbumArtist, NormalizeAppleMusicAlbumArtist("群星", "Low Roar"))
	require.Equal(t, common.CompilationAlbumArtist, NormalizeAppleMusicAlbumArtist("various artists", "SILENT POETS"))
	require.Equal(t, "Low Roar", NormalizeAppleMusicAlbumArtist("", "Low Roar"))
}

func TestNormalizeAppleMusicAlbumArtistCustomFit(t *testing.T) {
	common.RegisterArtistAliasResolver(
		func(normalizedKey string, isAlbumArtist bool) (string, bool) {
			if isAlbumArtist && (normalizedKey == "david gilmour & romany gilmour" || normalizedKey == "david gilmour with romany gilmour") {
				return "David Gilmour", true
			}
			if !isAlbumArtist && normalizedKey == "david gilmour with romany gilmour" {
				return "David Gilmour & Romany Gilmour", true
			}
			return "", false
		},
	)
	t.Cleanup(func() { common.RegisterArtistAliasResolver(nil) })

	require.Equal(t, "David Gilmour", NormalizeAppleMusicAlbumArtist("David Gilmour & Romany Gilmour", "Other Artist"))
	require.Equal(t, "David Gilmour", NormalizeAppleMusicAlbumArtist("", "David Gilmour & Romany Gilmour"))
	require.Equal(t, "David Gilmour", NormalizeAppleMusicAlbumArtist("", "David Gilmour with Romany Gilmour"))
}

func TestHandleTrackPlaybackThresholdUsesCanonicalTrackForScrobble(t *testing.T) {
	originalPush := scrobbleDispatchScrobble
	originalIsDup := modelIsDuplicateTrackPlayRecord
	originalInsert := modelInsertTrackPlayRecord
	originalBatchUpdate := modelBatchUpdateScrobbledStatus
	originalProcess := modelProcessTrackPlayRecord
	originalGetRecord := modelGetTrackPlayRecordByID
	originalGetTrack := modelGetTrackByID
	originalUpdateAlbumMeta := modelUpdateAlbumTitleMetadataByID
	originalGoSafe := telemetryGoOnlySafe
	originalBroadcast := websocketBroadcastRecentPlaysUpdated
	t.Cleanup(
		func() {
			scrobbleDispatchScrobble = originalPush
			modelIsDuplicateTrackPlayRecord = originalIsDup
			modelInsertTrackPlayRecord = originalInsert
			modelBatchUpdateScrobbledStatus = originalBatchUpdate
			modelProcessTrackPlayRecord = originalProcess
			modelGetTrackPlayRecordByID = originalGetRecord
			modelGetTrackByID = originalGetTrack
			modelUpdateAlbumTitleMetadataByID = originalUpdateAlbumMeta
			telemetryGoOnlySafe = originalGoSafe
			websocketBroadcastRecentPlaysUpdated = originalBroadcast
		},
	)
	modelUpdateAlbumTitleMetadataByID = func(
		ctx context.Context, albumID int64, meta *common.AlbumTitleMetadata,
	) error {
		return nil
	}

	modelIsDuplicateTrackPlayRecord = func(
		ctx context.Context, record *model.TrackPlayRecord, window time.Duration,
	) (bool, error) {
		return false, nil
	}
	var insertedTrack string
	modelInsertTrackPlayRecord = func(ctx context.Context, record *model.TrackPlayRecord) error {
		insertedTrack = record.Track
		record.ID = 11432
		return nil
	}
	modelProcessTrackPlayRecord = func(ctx context.Context, recordID int64, metadata model.TrackMetadata) error {
		return nil
	}
	modelGetTrackPlayRecordByID = func(ctx context.Context, id int64) (*model.TrackPlayRecord, error) {
		return &model.TrackPlayRecord{ID: id, AlbumID: 4829, ResolvedTrackID: 6613}, nil
	}
	modelGetTrackByID = func(ctx context.Context, id int64) (*model.Track, error) {
		require.Equal(t, int64(6613), id)
		return &model.Track{ID: 6613, Artist: "平井堅", Album: "Ken's Bar III", Track: "いとしのエリー"}, nil
	}
	modelBatchUpdateScrobbledStatus = func(ctx context.Context, ids []int64, scrobbled bool) error {
		return nil
	}
	telemetryGoOnlySafe = func(ctx context.Context, fn func(context.Context)) {}
	websocketBroadcastRecentPlaysUpdated = func(ctx context.Context) {}

	var captured scrobbleprovider.TrackPayload
	scrobbleDispatchScrobble = func(ctx context.Context, req scrobbleprovider.TrackPayload) error {
		captured = req
		return nil
	}

	svc := &TrackServiceImpl{}
	svc.HandleTrackPlaybackThreshold(
		t.Context(), PlaybackEventInput{
			Artist:            "平井坚",
			Album:             "Ken's Bar III",
			Track:             "Ellie My Love",
			TrackNumber:       6,
			DiscNumber:        1,
			Duration:          260,
			PlayerSource:      common.PlayerAppleMusic,
			PlaybackStartedAt: time.Now(),
		},
	)

	// 事实表保留原始上报值；外发 Scrobble 使用已归因规范名
	require.Equal(t, "Ellie My Love", insertedTrack)
	require.Equal(t, "いとしのエリー", captured.Track)
	require.Equal(t, "平井堅", captured.Artist)
	require.Equal(t, "Ken's Bar III", captured.Album)
}

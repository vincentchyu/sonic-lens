package track

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/scrobbleprovider"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

func TestSetTrackFavoriteAppleMusicDegradesGracefullyOnProRequired(t *testing.T) {
	originalAppleSet := appleMusicSetFavorite
	originalModelAppleSet := modelSetAppleMusicFavorite
	originalDispatchSet := scrobbleDispatchSetFavorites
	originalModelLastSet := modelSetLastFmFavorite
	originalGetTrackWithSubtitle := modelGetTrackByIdentityWithSubtitle
	originalGetPending := modelGetPendingTrackFavoriteSnapshot
	t.Cleanup(func() {
		appleMusicSetFavorite = originalAppleSet
		modelSetAppleMusicFavorite = originalModelAppleSet
		scrobbleDispatchSetFavorites = originalDispatchSet
		modelSetLastFmFavorite = originalModelLastSet
		modelGetTrackByIdentityWithSubtitle = originalGetTrackWithSubtitle
		modelGetPendingTrackFavoriteSnapshot = originalGetPending
	})

	appleFav := false
	lastFmLocalWriteCount := 0

	appleMusicSetFavorite = func(ctx context.Context, favorited bool) error {
		require.True(t, favorited)
		return nil
	}
	modelSetAppleMusicFavorite = func(params model.SetFavoriteParams) error {
		appleFav = params.IsFavorite
		return nil
	}
	scrobbleDispatchSetFavorites = func(
		ctx context.Context, req scrobbleprovider.TrackPayload, favorited bool,
	) map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteOpResult {
		return map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteOpResult{
			scrobbleprovider.ProviderLastFM: {
				Provider:  scrobbleprovider.ProviderLastFM,
				Attempted: true,
				Degraded:  true,
				Err:       scrobbleprovider.ErrFavoriteUnsupported,
			},
		}
	}
	modelSetLastFmFavorite = func(params model.SetFavoriteParams) error {
		lastFmLocalWriteCount++
		return nil
	}
	modelGetTrackByIdentityWithSubtitle = func(
		ctx context.Context, artist, album, albumSubtitle, track string, trackNumber, discNumber int8,
	) (*model.Track, error) {
		return &model.Track{
			Artist:          artist,
			Album:           album,
			Track:           track,
			TrackNumber:     trackNumber,
			DiscNumber:      discNumber,
			IsAppleMusicFav: appleFav,
			IsLastFmFav:     false,
		}, nil
	}
	modelGetPendingTrackFavoriteSnapshot = func(ctx context.Context, identity model.TrackIdentity) (*model.TrackFavoritePendingSnapshot, error) {
		return &model.TrackFavoritePendingSnapshot{}, nil
	}

	service := &TrackServiceImpl{}
	projection, err := service.SetTrackFavorite(
		t.Context(),
		"OneRepublic",
		"Native",
		"Counting Stars",
		model.TrackFavoriteEventSourceAppleMusic,
		true,
		model.TrackMetadata{
			Confidence:  common.TrackMetadataConfidenceHigh,
			TrackNumber: 1,
			DiscNumber:  1,
		},
	)

	require.NoError(t, err)
	require.Equal(t, 0, lastFmLocalWriteCount)
	require.True(t, projection.AppleMusic)
	require.False(t, projection.LastFM)
	require.Equal(t, common.TrackFavoriteStateFavorited, projection.AppleMusicState)
	require.Equal(t, common.TrackFavoriteStateNotFavorited, projection.LastFMState)
	require.Equal(t, common.TrackFavoriteStateFavorited, projection.FavoriteState)
}

func TestSetTrackFavoriteAppleMusicUnfavoriteClearsLocalLastFmOnProRequired(t *testing.T) {
	originalAppleSet := appleMusicSetFavorite
	originalModelAppleSet := modelSetAppleMusicFavorite
	originalDispatchSet := scrobbleDispatchSetFavorites
	originalModelLastSet := modelSetLastFmFavorite
	originalGetTrackWithSubtitle := modelGetTrackByIdentityWithSubtitle
	originalGetPending := modelGetPendingTrackFavoriteSnapshot
	t.Cleanup(func() {
		appleMusicSetFavorite = originalAppleSet
		modelSetAppleMusicFavorite = originalModelAppleSet
		scrobbleDispatchSetFavorites = originalDispatchSet
		modelSetLastFmFavorite = originalModelLastSet
		modelGetTrackByIdentityWithSubtitle = originalGetTrackWithSubtitle
		modelGetPendingTrackFavoriteSnapshot = originalGetPending
	})

	appleFav := true
	lastFmFav := true

	appleMusicSetFavorite = func(ctx context.Context, favorited bool) error {
		require.False(t, favorited)
		return nil
	}
	modelSetAppleMusicFavorite = func(params model.SetFavoriteParams) error {
		appleFav = params.IsFavorite
		return nil
	}
	scrobbleDispatchSetFavorites = func(
		ctx context.Context, req scrobbleprovider.TrackPayload, favorited bool,
	) map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteOpResult {
		return map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteOpResult{
			scrobbleprovider.ProviderLastFM: {
				Provider:  scrobbleprovider.ProviderLastFM,
				Attempted: true,
				Degraded:  true,
				Err:       scrobbleprovider.ErrFavoriteUnsupported,
			},
		}
	}
	modelSetLastFmFavorite = func(params model.SetFavoriteParams) error {
		lastFmFav = params.IsFavorite
		return nil
	}
	modelGetTrackByIdentityWithSubtitle = func(
		ctx context.Context, artist, album, albumSubtitle, track string, trackNumber, discNumber int8,
	) (*model.Track, error) {
		return &model.Track{
			Artist:          artist,
			Album:           album,
			Track:           track,
			TrackNumber:     trackNumber,
			DiscNumber:      discNumber,
			IsAppleMusicFav: appleFav,
			IsLastFmFav:     lastFmFav,
		}, nil
	}
	modelGetPendingTrackFavoriteSnapshot = func(ctx context.Context, identity model.TrackIdentity) (*model.TrackFavoritePendingSnapshot, error) {
		return &model.TrackFavoritePendingSnapshot{}, nil
	}

	service := &TrackServiceImpl{}
	projection, err := service.SetTrackFavorite(
		t.Context(),
		"OneRepublic",
		"Native",
		"Counting Stars",
		model.TrackFavoriteEventSourceAppleMusic,
		false,
		model.TrackMetadata{
			Confidence:  common.TrackMetadataConfidenceHigh,
			TrackNumber: 1,
			DiscNumber:  1,
		},
	)

	require.NoError(t, err)
	require.False(t, appleFav)
	require.False(t, lastFmFav)
	require.False(t, projection.AppleMusic)
	require.False(t, projection.LastFM)
	require.Equal(t, common.TrackFavoriteStateNotFavorited, projection.FavoriteState)
}

func TestSetTrackFavoriteDualParallelLastfmDegradedListenBrainzSucceeds(t *testing.T) {
	originalDispatchSet := scrobbleDispatchSetFavorites
	originalModelLastSet := modelSetLastFmFavorite
	originalModelLBZSet := modelSetListenBrainzFavorite
	originalGetTrackWithSubtitle := modelGetTrackByIdentityWithSubtitle
	originalGetPending := modelGetPendingTrackFavoriteSnapshot
	t.Cleanup(func() {
		scrobbleDispatchSetFavorites = originalDispatchSet
		modelSetLastFmFavorite = originalModelLastSet
		modelSetListenBrainzFavorite = originalModelLBZSet
		modelGetTrackByIdentityWithSubtitle = originalGetTrackWithSubtitle
		modelGetPendingTrackFavoriteSnapshot = originalGetPending
	})

	lastFmFav := false
	lbzFav := false

	scrobbleDispatchSetFavorites = func(
		ctx context.Context, req scrobbleprovider.TrackPayload, favorited bool,
	) map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteOpResult {
		require.Equal(t, "mbid-rec-1", req.RecordingMBID)
		return map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteOpResult{
			scrobbleprovider.ProviderLastFM: {
				Provider:  scrobbleprovider.ProviderLastFM,
				Attempted: true,
				Degraded:  true,
				Err:       scrobbleprovider.ErrFavoriteUnsupported,
			},
			scrobbleprovider.ProviderListenBrainz: {
				Provider:  scrobbleprovider.ProviderListenBrainz,
				Attempted: true,
				Succeeded: true,
			},
		}
	}
	modelSetLastFmFavorite = func(params model.SetFavoriteParams) error {
		lastFmFav = params.IsFavorite
		return nil
	}
	modelSetListenBrainzFavorite = func(params model.SetFavoriteParams) error {
		lbzFav = params.IsFavorite
		return nil
	}
	modelGetTrackByIdentityWithSubtitle = func(
		ctx context.Context, artist, album, albumSubtitle, track string, trackNumber, discNumber int8,
	) (*model.Track, error) {
		return &model.Track{
			Artist:            artist,
			Album:             album,
			Track:             track,
			TrackNumber:       trackNumber,
			DiscNumber:        discNumber,
			IsLastFmFav:       lastFmFav,
			IsListenBrainzFav: lbzFav,
		}, nil
	}
	modelGetPendingTrackFavoriteSnapshot = func(ctx context.Context, identity model.TrackIdentity) (*model.TrackFavoritePendingSnapshot, error) {
		return &model.TrackFavoritePendingSnapshot{}, nil
	}

	service := &TrackServiceImpl{}
	projection, err := service.SetTrackFavorite(
		t.Context(),
		"Pink Floyd",
		"The Dark Side of the Moon",
		"Time",
		string(common.PlayerRoon),
		true,
		model.TrackMetadata{
			Confidence:    common.TrackMetadataConfidenceHigh,
			TrackNumber:   4,
			DiscNumber:    1,
			MusicBrainzID: "mbid-rec-1",
		},
	)

	require.NoError(t, err)
	require.False(t, lastFmFav, "Last.fm 降级不应误写 is_last_fm_fav")
	require.True(t, lbzFav, "ListenBrainz 成功应写入 is_listenbrainz_fav")
	require.True(t, projection.ListenBrainz)
	require.Equal(t, common.TrackFavoriteStateFavorited, projection.ListenBrainzState)
	require.Equal(t, common.TrackFavoriteStateNotFavorited, projection.LastFMState)
	require.Equal(t, common.TrackFavoriteStateFavorited, projection.ProviderFavorites["listenbrainz"])
	require.Equal(t, common.TrackFavoriteStateFavorited, projection.FavoriteState)
}

func TestSetTrackFavoriteReturnsErrorOnNonProFailure(t *testing.T) {
	originalAppleSet := appleMusicSetFavorite
	originalModelAppleSet := modelSetAppleMusicFavorite
	originalDispatchSet := scrobbleDispatchSetFavorites
	originalGetTrackWithSubtitle := modelGetTrackByIdentityWithSubtitle
	originalGetPending := modelGetPendingTrackFavoriteSnapshot
	t.Cleanup(func() {
		appleMusicSetFavorite = originalAppleSet
		modelSetAppleMusicFavorite = originalModelAppleSet
		scrobbleDispatchSetFavorites = originalDispatchSet
		modelGetTrackByIdentityWithSubtitle = originalGetTrackWithSubtitle
		modelGetPendingTrackFavoriteSnapshot = originalGetPending
	})

	appleMusicSetFavorite = func(ctx context.Context, favorited bool) error {
		return nil
	}
	modelSetAppleMusicFavorite = func(params model.SetFavoriteParams) error {
		return nil
	}
	scrobbleDispatchSetFavorites = func(
		ctx context.Context, req scrobbleprovider.TrackPayload, favorited bool,
	) map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteOpResult {
		return map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteOpResult{
			scrobbleprovider.ProviderLastFM: {
				Provider:  scrobbleprovider.ProviderLastFM,
				Attempted: true,
				Err:       errors.New("network timeout"),
			},
		}
	}
	modelGetTrackByIdentityWithSubtitle = func(
		ctx context.Context, artist, album, albumSubtitle, track string, trackNumber, discNumber int8,
	) (*model.Track, error) {
		return &model.Track{
			Artist:          artist,
			Album:           album,
			Track:           track,
			TrackNumber:     trackNumber,
			DiscNumber:      discNumber,
			IsAppleMusicFav: true,
		}, nil
	}
	modelGetPendingTrackFavoriteSnapshot = func(ctx context.Context, identity model.TrackIdentity) (*model.TrackFavoritePendingSnapshot, error) {
		return &model.TrackFavoritePendingSnapshot{}, nil
	}

	service := &TrackServiceImpl{}
	_, err := service.SetTrackFavorite(
		t.Context(),
		"OneRepublic",
		"Native",
		"Counting Stars",
		model.TrackFavoriteEventSourceAppleMusic,
		true,
		model.TrackMetadata{
			Confidence:  common.TrackMetadataConfidenceHigh,
			TrackNumber: 1,
			DiscNumber:  1,
		},
	)

	require.Error(t, err)
	require.Contains(t, err.Error(), "network timeout")
}

func TestProbeAndSyncTrackFavoriteSkipsRedundantSyncWhenLastfmExtendedAPIUnavailable(t *testing.T) {
	originalGetTrackWithSubtitle := modelGetTrackByIdentityWithSubtitle
	originalDispatchProbe := scrobbleDispatchProbeFavs
	originalExtendedAvailable := lastfmExtendedAPIAvailable
	originalAppleSet := appleMusicSetFavorite
	originalDispatchSet := scrobbleDispatchSetFavorites
	originalGetPending := modelGetPendingTrackFavoriteSnapshot
	t.Cleanup(func() {
		modelGetTrackByIdentityWithSubtitle = originalGetTrackWithSubtitle
		scrobbleDispatchProbeFavs = originalDispatchProbe
		lastfmExtendedAPIAvailable = originalExtendedAvailable
		appleMusicSetFavorite = originalAppleSet
		scrobbleDispatchSetFavorites = originalDispatchSet
		modelGetPendingTrackFavoriteSnapshot = originalGetPending
	})

	modelGetTrackByIdentityWithSubtitle = func(
		ctx context.Context, artist, album, albumSubtitle, track string, trackNumber, discNumber int8,
	) (*model.Track, error) {
		return &model.Track{
			Artist:          artist,
			Album:           album,
			Track:           track,
			TrackNumber:     trackNumber,
			DiscNumber:      discNumber,
			IsAppleMusicFav: true,
			IsLastFmFav:     false,
		}, nil
	}
	scrobbleDispatchProbeFavs = func(
		ctx context.Context, req scrobbleprovider.TrackPayload,
	) map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteProbeResult {
		return map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteProbeResult{
			scrobbleprovider.ProviderLastFM: {
				Provider: scrobbleprovider.ProviderLastFM,
				Degraded: true,
				Err:      scrobbleprovider.ErrFavoriteUnsupported,
			},
		}
	}
	lastfmExtendedAPIAvailable = func() bool {
		return false
	}
	setCalls := 0
	appleMusicSetFavorite = func(ctx context.Context, favorited bool) error {
		setCalls++
		return nil
	}
	scrobbleDispatchSetFavorites = func(
		ctx context.Context, req scrobbleprovider.TrackPayload, favorited bool,
	) map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteOpResult {
		setCalls++
		return nil
	}
	modelGetPendingTrackFavoriteSnapshot = func(ctx context.Context, identity model.TrackIdentity) (*model.TrackFavoritePendingSnapshot, error) {
		return &model.TrackFavoritePendingSnapshot{}, nil
	}

	service := &TrackServiceImpl{}
	result := service.ProbeAndSyncTrackFavorite(t.Context(), PlaybackEventInput{
		Artist:                  "OneRepublic",
		Album:                   "Native",
		Track:                   "Counting Stars",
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
	})

	require.Equal(t, 0, setCalls)
	require.True(t, result.AppleMusic)
	require.False(t, result.LastFM)
	require.Equal(t, common.TrackFavoriteStateFavorited, result.FavoriteState)
}

func setupListenBrainzBackfillTestHooks(t *testing.T) {
	t.Helper()
	originalGetTrackWithSubtitle := modelGetTrackByIdentityWithSubtitle
	originalDispatchProbe := scrobbleDispatchProbeFavs
	originalExtendedAvailable := lastfmExtendedAPIAvailable
	originalHasTarget := scrobbleDispatchHasFavoriteTarget
	originalSetProvider := scrobbleDispatchSetFavoriteToProvider
	originalAppleSet := appleMusicSetFavorite
	originalDispatchSet := scrobbleDispatchSetFavorites
	originalModelSetLBZ := modelSetListenBrainzFavorite
	originalGetPending := modelGetPendingTrackFavoriteSnapshot
	t.Cleanup(func() {
		modelGetTrackByIdentityWithSubtitle = originalGetTrackWithSubtitle
		scrobbleDispatchProbeFavs = originalDispatchProbe
		lastfmExtendedAPIAvailable = originalExtendedAvailable
		scrobbleDispatchHasFavoriteTarget = originalHasTarget
		scrobbleDispatchSetFavoriteToProvider = originalSetProvider
		appleMusicSetFavorite = originalAppleSet
		scrobbleDispatchSetFavorites = originalDispatchSet
		modelSetListenBrainzFavorite = originalModelSetLBZ
		modelGetPendingTrackFavoriteSnapshot = originalGetPending
	})
}

func TestProbeAndSyncTrackFavoriteBackfillsListenBrainzForAudirvanaWhenLocallyFavorited(t *testing.T) {
	setupListenBrainzBackfillTestHooks(t)

	trackState := &model.Track{
		Artist:            "Roger Waters",
		Album:             "Is This The Life We Really Want?",
		Track:             "Smell the Roses",
		TrackNumber:       6,
		DiscNumber:        1,
		IsLastFmFav:       true,
		IsListenBrainzFav: false,
	}
	modelGetTrackByIdentityWithSubtitle = func(
		ctx context.Context, artist, album, albumSubtitle, track string, trackNumber, discNumber int8,
	) (*model.Track, error) {
		copied := *trackState
		return &copied, nil
	}
	scrobbleDispatchProbeFavs = func(
		ctx context.Context, req scrobbleprovider.TrackPayload,
	) map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteProbeResult {
		return map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteProbeResult{
			scrobbleprovider.ProviderListenBrainz: {
				Provider:  scrobbleprovider.ProviderListenBrainz,
				Known:     true,
				Favorited: false,
			},
			scrobbleprovider.ProviderLastFM: {
				Provider: scrobbleprovider.ProviderLastFM,
				Degraded: true,
				Err:      scrobbleprovider.ErrFavoriteUnsupported,
			},
		}
	}
	scrobbleDispatchHasFavoriteTarget = func(name scrobbleprovider.ProviderName) bool {
		return name == scrobbleprovider.ProviderListenBrainz
	}

	var (
		providerCalls int
		fullSetCalls  int
		appleSetCalls int
		modelLBZCalls int
	)
	scrobbleDispatchSetFavoriteToProvider = func(
		ctx context.Context, name scrobbleprovider.ProviderName, req scrobbleprovider.TrackPayload, favorited bool,
	) scrobbleprovider.FavoriteOpResult {
		providerCalls++
		require.Equal(t, scrobbleprovider.ProviderListenBrainz, name)
		require.True(t, favorited)
		return scrobbleprovider.FavoriteOpResult{
			Provider:  name,
			Attempted: true,
			Succeeded: true,
		}
	}
	scrobbleDispatchSetFavorites = func(
		ctx context.Context, req scrobbleprovider.TrackPayload, favorited bool,
	) map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteOpResult {
		fullSetCalls++
		return nil
	}
	appleMusicSetFavorite = func(ctx context.Context, favorited bool) error {
		appleSetCalls++
		return nil
	}
	modelSetListenBrainzFavorite = func(params model.SetFavoriteParams) error {
		modelLBZCalls++
		trackState.IsListenBrainzFav = params.IsFavorite
		return nil
	}
	modelGetPendingTrackFavoriteSnapshot = func(ctx context.Context, identity model.TrackIdentity) (*model.TrackFavoritePendingSnapshot, error) {
		return &model.TrackFavoritePendingSnapshot{}, nil
	}

	service := &TrackServiceImpl{}
	result := service.ProbeAndSyncTrackFavorite(t.Context(), PlaybackEventInput{
		Artist:       "Roger Waters",
		Album:        "Is This The Life We Really Want?",
		Track:        "Smell the Roses",
		TrackNumber:  6,
		DiscNumber:   1,
		PlayerSource: common.PlayerAudirvana,
		TrackChanged: true,
		Metadata: model.TrackMetadata{
			Confidence:  common.TrackMetadataConfidenceHigh,
			TrackNumber: 6,
			DiscNumber:  1,
		},
	})

	require.Equal(t, 1, providerCalls)
	require.Equal(t, 0, fullSetCalls)
	require.Equal(t, 0, appleSetCalls)
	require.Equal(t, 1, modelLBZCalls)
	require.True(t, result.ListenBrainz)
	require.Equal(t, common.TrackFavoriteStateFavorited, result.ListenBrainzState)
}

func TestProbeAndSyncTrackFavoriteBackfillsListenBrainzForAppleMusicWhenHistoryAlreadySyncedLastFm(t *testing.T) {
	setupListenBrainzBackfillTestHooks(t)

	trackState := &model.Track{
		Artist:            "Roger Waters",
		Album:             "Is This The Life We Really Want?",
		Track:             "Deja Vu",
		TrackNumber:       2,
		DiscNumber:        1,
		IsAppleMusicFav:   true,
		IsLastFmFav:       true,
		IsListenBrainzFav: false,
	}
	modelGetTrackByIdentityWithSubtitle = func(
		ctx context.Context, artist, album, albumSubtitle, track string, trackNumber, discNumber int8,
	) (*model.Track, error) {
		copied := *trackState
		return &copied, nil
	}
	scrobbleDispatchProbeFavs = func(
		ctx context.Context, req scrobbleprovider.TrackPayload,
	) map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteProbeResult {
		return map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteProbeResult{
			scrobbleprovider.ProviderListenBrainz: {
				Provider:  scrobbleprovider.ProviderListenBrainz,
				Known:     true,
				Favorited: false,
			},
		}
	}
	lastfmExtendedAPIAvailable = func() bool { return true }
	scrobbleDispatchHasFavoriteTarget = func(name scrobbleprovider.ProviderName) bool {
		return name == scrobbleprovider.ProviderListenBrainz
	}

	var (
		providerCalls int
		fullSetCalls  int
		appleSetCalls int
	)
	scrobbleDispatchSetFavoriteToProvider = func(
		ctx context.Context, name scrobbleprovider.ProviderName, req scrobbleprovider.TrackPayload, favorited bool,
	) scrobbleprovider.FavoriteOpResult {
		providerCalls++
		require.Equal(t, scrobbleprovider.ProviderListenBrainz, name)
		require.True(t, favorited)
		return scrobbleprovider.FavoriteOpResult{
			Provider:  name,
			Attempted: true,
			Succeeded: true,
		}
	}
	scrobbleDispatchSetFavorites = func(
		ctx context.Context, req scrobbleprovider.TrackPayload, favorited bool,
	) map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteOpResult {
		fullSetCalls++
		return nil
	}
	appleMusicSetFavorite = func(ctx context.Context, favorited bool) error {
		appleSetCalls++
		return nil
	}
	modelSetListenBrainzFavorite = func(params model.SetFavoriteParams) error {
		trackState.IsListenBrainzFav = params.IsFavorite
		return nil
	}
	modelGetPendingTrackFavoriteSnapshot = func(ctx context.Context, identity model.TrackIdentity) (*model.TrackFavoritePendingSnapshot, error) {
		return &model.TrackFavoritePendingSnapshot{}, nil
	}

	service := &TrackServiceImpl{}
	result := service.ProbeAndSyncTrackFavorite(t.Context(), PlaybackEventInput{
		Artist:                  "Roger Waters",
		Album:                   "Is This The Life We Really Want?",
		Track:                   "Deja Vu",
		TrackNumber:             2,
		DiscNumber:              1,
		PlayerSource:            common.PlayerAppleMusic,
		TrackChanged:            true,
		ControllerFavoriteKnown: true,
		ControllerFavorite:      true,
		Metadata: model.TrackMetadata{
			Confidence:  common.TrackMetadataConfidenceHigh,
			TrackNumber: 2,
			DiscNumber:  1,
		},
	})

	require.Equal(t, 1, providerCalls)
	require.Equal(t, 0, fullSetCalls)
	require.Equal(t, 0, appleSetCalls)
	require.True(t, result.ListenBrainz)
}

func TestProbeAndSyncTrackFavoriteSkipsListenBrainzBackfillWhenAlreadySyncedOnce(t *testing.T) {
	setupListenBrainzBackfillTestHooks(t)

	modelGetTrackByIdentityWithSubtitle = func(
		ctx context.Context, artist, album, albumSubtitle, track string, trackNumber, discNumber int8,
	) (*model.Track, error) {
		return &model.Track{
			Artist:            artist,
			Album:             album,
			Track:             track,
			TrackNumber:       trackNumber,
			DiscNumber:        discNumber,
			IsLastFmFav:       true,
			IsListenBrainzFav: true,
		}, nil
	}
	scrobbleDispatchProbeFavs = func(
		ctx context.Context, req scrobbleprovider.TrackPayload,
	) map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteProbeResult {
		return map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteProbeResult{
			scrobbleprovider.ProviderListenBrainz: {
				Provider:  scrobbleprovider.ProviderListenBrainz,
				Known:     true,
				Favorited: false,
			},
		}
	}
	scrobbleDispatchHasFavoriteTarget = func(name scrobbleprovider.ProviderName) bool {
		return name == scrobbleprovider.ProviderListenBrainz
	}
	providerCalls := 0
	scrobbleDispatchSetFavoriteToProvider = func(
		ctx context.Context, name scrobbleprovider.ProviderName, req scrobbleprovider.TrackPayload, favorited bool,
	) scrobbleprovider.FavoriteOpResult {
		providerCalls++
		return scrobbleprovider.FavoriteOpResult{Provider: name, Attempted: true, Succeeded: true}
	}
	modelGetPendingTrackFavoriteSnapshot = func(ctx context.Context, identity model.TrackIdentity) (*model.TrackFavoritePendingSnapshot, error) {
		return &model.TrackFavoritePendingSnapshot{}, nil
	}

	service := &TrackServiceImpl{}
	service.ProbeAndSyncTrackFavorite(t.Context(), PlaybackEventInput{
		Artist:       "Roger Waters",
		Album:        "Is This The Life We Really Want?",
		Track:        "Smell the Roses",
		TrackNumber:  6,
		DiscNumber:   1,
		PlayerSource: common.PlayerAudirvana,
		TrackChanged: true,
		Metadata: model.TrackMetadata{
			Confidence:  common.TrackMetadataConfidenceHigh,
			TrackNumber: 6,
			DiscNumber:  1,
		},
	})

	require.Equal(t, 0, providerCalls)
}

func TestProbeAndSyncTrackFavoriteSkipsListenBrainzBackfillWhenUnfavoritePending(t *testing.T) {
	setupListenBrainzBackfillTestHooks(t)

	modelGetTrackByIdentityWithSubtitle = func(
		ctx context.Context, artist, album, albumSubtitle, track string, trackNumber, discNumber int8,
	) (*model.Track, error) {
		return &model.Track{
			Artist:            artist,
			Album:             album,
			Track:             track,
			TrackNumber:       trackNumber,
			DiscNumber:        discNumber,
			IsLastFmFav:       true,
			IsListenBrainzFav: false,
		}, nil
	}
	scrobbleDispatchProbeFavs = func(
		ctx context.Context, req scrobbleprovider.TrackPayload,
	) map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteProbeResult {
		return map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteProbeResult{
			scrobbleprovider.ProviderListenBrainz: {
				Provider:  scrobbleprovider.ProviderListenBrainz,
				Known:     true,
				Favorited: false,
			},
		}
	}
	scrobbleDispatchHasFavoriteTarget = func(name scrobbleprovider.ProviderName) bool {
		return name == scrobbleprovider.ProviderListenBrainz
	}
	providerCalls := 0
	scrobbleDispatchSetFavoriteToProvider = func(
		ctx context.Context, name scrobbleprovider.ProviderName, req scrobbleprovider.TrackPayload, favorited bool,
	) scrobbleprovider.FavoriteOpResult {
		providerCalls++
		return scrobbleprovider.FavoriteOpResult{Provider: name, Attempted: true, Succeeded: true}
	}
	modelGetPendingTrackFavoriteSnapshot = func(ctx context.Context, identity model.TrackIdentity) (*model.TrackFavoritePendingSnapshot, error) {
		return &model.TrackFavoritePendingSnapshot{
			LastFmKnown:    true,
			LastFmFavorite: false,
		}, nil
	}

	service := &TrackServiceImpl{}
	service.ProbeAndSyncTrackFavorite(t.Context(), PlaybackEventInput{
		Artist:       "Roger Waters",
		Album:        "Is This The Life We Really Want?",
		Track:        "Smell the Roses",
		TrackNumber:  6,
		DiscNumber:   1,
		PlayerSource: common.PlayerAudirvana,
		TrackChanged: true,
		Metadata: model.TrackMetadata{
			Confidence:  common.TrackMetadataConfidenceHigh,
			TrackNumber: 6,
			DiscNumber:  1,
		},
	})

	require.Equal(t, 0, providerCalls)
}

func TestProbeAndSyncTrackFavoriteSkipsListenBrainzBackfillWhenListenBrainzDegraded(t *testing.T) {
	setupListenBrainzBackfillTestHooks(t)

	modelGetTrackByIdentityWithSubtitle = func(
		ctx context.Context, artist, album, albumSubtitle, track string, trackNumber, discNumber int8,
	) (*model.Track, error) {
		return &model.Track{
			Artist:            artist,
			Album:             album,
			Track:             track,
			TrackNumber:       trackNumber,
			DiscNumber:        discNumber,
			IsLastFmFav:       true,
			IsListenBrainzFav: false,
		}, nil
	}
	scrobbleDispatchProbeFavs = func(
		ctx context.Context, req scrobbleprovider.TrackPayload,
	) map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteProbeResult {
		return map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteProbeResult{
			scrobbleprovider.ProviderListenBrainz: {
				Provider: scrobbleprovider.ProviderListenBrainz,
				Known:    false,
				Degraded: true,
				Err:      scrobbleprovider.ErrMissingRecordingMBID,
			},
		}
	}
	scrobbleDispatchHasFavoriteTarget = func(name scrobbleprovider.ProviderName) bool {
		return name == scrobbleprovider.ProviderListenBrainz
	}
	providerCalls := 0
	scrobbleDispatchSetFavoriteToProvider = func(
		ctx context.Context, name scrobbleprovider.ProviderName, req scrobbleprovider.TrackPayload, favorited bool,
	) scrobbleprovider.FavoriteOpResult {
		providerCalls++
		return scrobbleprovider.FavoriteOpResult{Provider: name, Attempted: true, Succeeded: true}
	}
	modelGetPendingTrackFavoriteSnapshot = func(ctx context.Context, identity model.TrackIdentity) (*model.TrackFavoritePendingSnapshot, error) {
		return &model.TrackFavoritePendingSnapshot{}, nil
	}

	service := &TrackServiceImpl{}
	service.ProbeAndSyncTrackFavorite(t.Context(), PlaybackEventInput{
		Artist:       "Roger Waters",
		Album:        "Is This The Life We Really Want?",
		Track:        "Smell the Roses",
		TrackNumber:  6,
		DiscNumber:   1,
		PlayerSource: common.PlayerAudirvana,
		TrackChanged: true,
		Metadata: model.TrackMetadata{
			Confidence:  common.TrackMetadataConfidenceHigh,
			TrackNumber: 6,
			DiscNumber:  1,
		},
	})

	require.Equal(t, 0, providerCalls)
}

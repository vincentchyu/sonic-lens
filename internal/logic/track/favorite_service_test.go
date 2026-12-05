package track

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/lastfm"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

func TestSetTrackFavoriteAppleMusicDegradesGracefullyOnProRequired(t *testing.T) {
	originalAppleSet := appleMusicSetFavorite
	originalModelAppleSet := modelSetAppleMusicFavorite
	originalLastfmSet := lastfmSetFavorite
	originalModelLastSet := modelSetLastFmFavorite
	originalGetTrack := modelGetTrackByIdentity
	originalGetTrackWithSubtitle := modelGetTrackByIdentityWithSubtitle
	originalGetPending := modelGetPendingTrackFavoriteSnapshot
	t.Cleanup(func() {
		appleMusicSetFavorite = originalAppleSet
		modelSetAppleMusicFavorite = originalModelAppleSet
		lastfmSetFavorite = originalLastfmSet
		modelSetLastFmFavorite = originalModelLastSet
		modelGetTrackByIdentity = originalGetTrack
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
	lastfmSetFavorite = func(ctx context.Context, artist, track string, favorited bool) error {
		return lastfm.ErrProRequired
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
	originalLastfmSet := lastfmSetFavorite
	originalModelLastSet := modelSetLastFmFavorite
	originalGetTrackWithSubtitle := modelGetTrackByIdentityWithSubtitle
	originalGetPending := modelGetPendingTrackFavoriteSnapshot
	t.Cleanup(func() {
		appleMusicSetFavorite = originalAppleSet
		modelSetAppleMusicFavorite = originalModelAppleSet
		lastfmSetFavorite = originalLastfmSet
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
	lastfmSetFavorite = func(ctx context.Context, artist, track string, favorited bool) error {
		return lastfm.ErrProRequired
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

func TestSetTrackFavoriteNonAppleMusicWritesLocalOnProRequired(t *testing.T) {
	originalLastfmSet := lastfmSetFavorite
	originalModelLastSet := modelSetLastFmFavorite
	originalGetTrackWithSubtitle := modelGetTrackByIdentityWithSubtitle
	originalGetPending := modelGetPendingTrackFavoriteSnapshot
	t.Cleanup(func() {
		lastfmSetFavorite = originalLastfmSet
		modelSetLastFmFavorite = originalModelLastSet
		modelGetTrackByIdentityWithSubtitle = originalGetTrackWithSubtitle
		modelGetPendingTrackFavoriteSnapshot = originalGetPending
	})

	lastFmFav := false

	lastfmSetFavorite = func(ctx context.Context, artist, track string, favorited bool) error {
		return lastfm.ErrProRequired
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
			IsAppleMusicFav: false,
			IsLastFmFav:     lastFmFav,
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
			Confidence:  common.TrackMetadataConfidenceHigh,
			TrackNumber: 4,
			DiscNumber:  1,
		},
	)

	require.NoError(t, err)
	require.True(t, lastFmFav)
	require.True(t, projection.LastFM)
	require.Equal(t, common.TrackFavoriteStateFavorited, projection.LastFMState)
	require.Equal(t, common.TrackFavoriteStateFavorited, projection.FavoriteState)
}

func TestSetTrackFavoriteReturnsErrorOnNonProFailure(t *testing.T) {
	originalAppleSet := appleMusicSetFavorite
	originalModelAppleSet := modelSetAppleMusicFavorite
	originalLastfmSet := lastfmSetFavorite
	originalGetTrackWithSubtitle := modelGetTrackByIdentityWithSubtitle
	originalGetPending := modelGetPendingTrackFavoriteSnapshot
	t.Cleanup(func() {
		appleMusicSetFavorite = originalAppleSet
		modelSetAppleMusicFavorite = originalModelAppleSet
		lastfmSetFavorite = originalLastfmSet
		modelGetTrackByIdentityWithSubtitle = originalGetTrackWithSubtitle
		modelGetPendingTrackFavoriteSnapshot = originalGetPending
	})

	appleMusicSetFavorite = func(ctx context.Context, favorited bool) error {
		return nil
	}
	modelSetAppleMusicFavorite = func(params model.SetFavoriteParams) error {
		return nil
	}
	lastfmSetFavorite = func(ctx context.Context, artist, track string, favorited bool) error {
		return errors.New("network timeout")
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
	originalIsFavorite := lastfmIsFavorite
	originalExtendedAvailable := lastfmExtendedAPIAvailable
	originalAppleSet := appleMusicSetFavorite
	originalLastfmSet := lastfmSetFavorite
	originalGetPending := modelGetPendingTrackFavoriteSnapshot
	t.Cleanup(func() {
		modelGetTrackByIdentityWithSubtitle = originalGetTrackWithSubtitle
		lastfmIsFavorite = originalIsFavorite
		lastfmExtendedAPIAvailable = originalExtendedAvailable
		appleMusicSetFavorite = originalAppleSet
		lastfmSetFavorite = originalLastfmSet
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
	lastfmIsFavorite = func(ctx context.Context, artist, track string) (bool, error) {
		return false, lastfm.ErrProRequired
	}
	lastfmExtendedAPIAvailable = func() bool {
		return false
	}
	setCalls := 0
	appleMusicSetFavorite = func(ctx context.Context, favorited bool) error {
		setCalls++
		return nil
	}
	lastfmSetFavorite = func(ctx context.Context, artist, track string, favorited bool) error {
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

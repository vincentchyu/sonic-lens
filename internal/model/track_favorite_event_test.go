package model

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/common"
)

func TestGetPendingTrackFavoriteSnapshotReturnsLatestBySource(t *testing.T) {
	db := newTrackResolutionTestDB(t, "track_favorite_pending_snapshot")
	prevMySQL := GlobalDBForMysql
	GlobalDBForMysql = db
	t.Cleanup(func() {
		GlobalDBForMysql = prevMySQL
	})

	ctx := context.Background()
	events := []*TrackFavoriteEvent{
		{
			Source:           TrackFavoriteEventSourceAppleMusic,
			ProviderFavorite: true,
			Artist:           "Artist",
			Album:            "Album",
			AlbumSubtitle:    "Standard",
			Track:            "Track",
			TrackNumber:      0,
			DiscNumber:       0,
			ResolutionStatus: TrackFavoriteEventResolutionPending,
			Applied:          false,
		},
		{
			Source:           TrackFavoriteEventSourceLastFm,
			ProviderFavorite: true,
			Artist:           "Artist",
			Album:            "Album",
			AlbumSubtitle:    "Deluxe",
			Track:            "Track",
			TrackNumber:      3,
			DiscNumber:       1,
			ResolutionStatus: TrackFavoriteEventResolutionUnresolved,
			Applied:          false,
		},
		{
			Source:           TrackFavoriteEventSourceAppleMusic,
			ProviderFavorite: false,
			Artist:           "Artist",
			Album:            "Album",
			AlbumSubtitle:    "Deluxe",
			Track:            "Track",
			TrackNumber:      3,
			DiscNumber:       1,
			ResolutionStatus: TrackFavoriteEventResolutionAmbiguous,
			Applied:          false,
		},
		{
			Source:           TrackFavoriteEventSourceAppleMusic,
			ProviderFavorite: true,
			Artist:           "Artist",
			Album:            "Album",
			AlbumSubtitle:    "Deluxe",
			Track:            "Track",
			TrackNumber:      3,
			DiscNumber:       1,
			ResolutionStatus: TrackFavoriteEventResolutionResolved,
			Applied:          true,
		},
	}
	for _, event := range events {
		require.NoError(t, CreateTrackFavoriteEvent(ctx, event))
	}

	snapshot, err := GetPendingTrackFavoriteSnapshot(ctx, TrackIdentity{
		Artist:        "Artist",
		Album:         "Album",
		AlbumSubtitle: "Deluxe",
		Track:         "Track",
		TrackNumber:   3,
		DiscNumber:    1,
	})

	require.NoError(t, err)
	require.True(t, snapshot.AppleMusicKnown)
	require.False(t, snapshot.AppleMusicFavorite)
	require.True(t, snapshot.LastFmKnown)
	require.True(t, snapshot.LastFmFavorite)
}

func TestSetAppleMusicFavoriteUnresolvedWithZeroTrackAndDiscIsIdempotent(t *testing.T) {
	db := newTrackResolutionTestDB(t, "track_favorite_zero_position_idempotent")
	ctx := t.Context()

	params := SetFavoriteParams{
		Ctx:        ctx,
		Artist:     "Neil Young",
		Album:      "Le Noise",
		Track:      "Love and War",
		IsFavorite: true,
		TrackMetadata: TrackMetadata{
			AlbumSubtitle: "Deluxe Version",
			TrackNumber:   0,
			DiscNumber:    0,
			Confidence:    common.TrackMetadataConfidenceLow,
			Source:        "Apple Music",
		},
	}

	require.NoError(t, SetAppleMusicFavorite(params))
	require.NoError(t, SetAppleMusicFavorite(params))
	require.NoError(t, SetLastFmFavorite(params))
	require.NoError(t, SetLastFmFavorite(params))

	var events []TrackFavoriteEvent
	require.NoError(t, db.Order("id ASC").Find(&events).Error)
	require.Len(t, events, 2)
	require.Equal(t, TrackFavoriteEventSourceAppleMusic, events[0].Source)
	require.Equal(t, int8(1), events[0].DiscNumber)
	require.Equal(t, TrackFavoriteEventSourceLastFm, events[1].Source)
	require.Equal(t, int8(1), events[1].DiscNumber)
}

func TestGetOrCreateOpenTrackFavoriteEventMatchesLegacyZeroDisc(t *testing.T) {
	db := newTrackResolutionTestDB(t, "track_favorite_legacy_zero_disc")

	legacy := &TrackFavoriteEvent{
		Source:           TrackFavoriteEventSourceAppleMusic,
		ProviderFavorite: true,
		Artist:           "Neil Young",
		Album:            "Le Noise",
		AlbumSubtitle:    "Deluxe Version",
		Track:            "Love and War",
		TrackNumber:      0,
		DiscNumber:       0,
		ResolutionStatus: TrackFavoriteEventResolutionUnresolved,
		Applied:          false,
	}
	// 模拟历史测试库中显式写入 disc_number = 0 的未归因记录。
	require.NoError(t, db.Select("*").Create(legacy).Error)

	candidate := &TrackFavoriteEvent{
		Source:           TrackFavoriteEventSourceAppleMusic,
		ProviderFavorite: true,
		Artist:           "Neil Young",
		Album:            "Le Noise",
		AlbumSubtitle:    "Deluxe Version",
		Track:            "Love and War",
		TrackNumber:      0,
		DiscNumber:       0,
		ResolutionStatus: TrackFavoriteEventResolutionPending,
	}
	got, created, err := getOrCreateOpenTrackFavoriteEventTx(db, candidate)
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, legacy.ID, got.ID)
}

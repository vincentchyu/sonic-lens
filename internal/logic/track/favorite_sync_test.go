package track

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/core/scrobbleprovider"
	"github.com/vincentchyu/sonic-lens/internal/model"
	"github.com/vincentchyu/sonic-lens/internal/testutil"
)

func TestSyncTrackFavoriteToProviders(t *testing.T) {
	origDispatch := scrobbleDispatchSetFavoriteToProvider
	origSetLastFM := modelSetLastFmFavorite
	origSetLB := modelSetListenBrainzFavorite
	t.Cleanup(func() {
		scrobbleDispatchSetFavoriteToProvider = origDispatch
		modelSetLastFmFavorite = origSetLastFM
		modelSetListenBrainzFavorite = origSetLB
	})

	db := testutil.NewMemoryDB(t,
		`CREATE TABLE track (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL, album TEXT NOT NULL, album_subtitle TEXT DEFAULT '',
			track TEXT NOT NULL, play_count INTEGER DEFAULT 0,
			is_apple_music_fav BOOLEAN DEFAULT 0, is_last_fm_fav BOOLEAN DEFAULT 0, is_listenbrainz_fav BOOLEAN DEFAULT 0,
			version INTEGER DEFAULT 1, album_artist TEXT DEFAULT '', track_number INTEGER DEFAULT 0, disc_number INTEGER DEFAULT 1,
			duration INTEGER DEFAULT 0, genre TEXT DEFAULT '', composer TEXT DEFAULT '', release_date TEXT DEFAULT '',
			music_brainz_id TEXT DEFAULT '', source TEXT DEFAULT '', bundle_id TEXT DEFAULT '', unique_id TEXT DEFAULT '',
			merged_into_track_id INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE track_album (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER NOT NULL, album_id INTEGER NOT NULL, track_number INTEGER DEFAULT 0, disc_number INTEGER DEFAULT 1,
			track TEXT DEFAULT '', mb_recording_id TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE album_release_mb (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			album_id INTEGER NOT NULL, release_mb_id INTEGER NOT NULL, mbid TEXT NOT NULL, confirmed BOOLEAN DEFAULT 1,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE track_favorite_event (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			source TEXT NOT NULL, provider_favorite BOOLEAN DEFAULT 0,
			artist TEXT NOT NULL, album TEXT NOT NULL, album_subtitle TEXT DEFAULT '', track TEXT NOT NULL,
			album_artist TEXT DEFAULT '', track_number INTEGER DEFAULT 0, disc_number INTEGER DEFAULT 1,
			music_brainz_id TEXT DEFAULT '', duration INTEGER DEFAULT 0, bundle_id TEXT DEFAULT '', unique_id TEXT DEFAULT '',
			resolved_track_id INTEGER DEFAULT 0, resolution_status TEXT DEFAULT 'pending', resolution_confidence INTEGER DEFAULT 0,
			applied BOOLEAN DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE library_change_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			entity_type TEXT NOT NULL, entity_id INTEGER NOT NULL, operation TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE scrobble_outbox (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			provider TEXT NOT NULL, op_type TEXT NOT NULL, ref_id INTEGER NOT NULL,
			payload_json TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'pending',
			retry_count INTEGER NOT NULL DEFAULT 0, next_retry_at DATETIME, last_error TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(provider, op_type, ref_id)
		)`,
	)
	testutil.SetupTestGlobalMySQL(t, db)
	trackObj := &model.Track{
		Artist:        "万能青年旅店",
		Album:         "冀西南林路行",
		Track:         "山雀",
		TrackNumber:   5,
		DiscNumber:    1,
		Duration:      198,
		MusicBrainzID: "2d051fd1-e7cd-46e0-8a10-2804448ca0e8",
	}
	require.NoError(t, db.Create(trackObj).Error)

	var localLastFMCalls int
	var localLBCalls int

	scrobbleDispatchSetFavoriteToProvider = func(ctx context.Context, name scrobbleprovider.ProviderName, req scrobbleprovider.TrackPayload, favorited bool) scrobbleprovider.FavoriteOpResult {
		if name == scrobbleprovider.ProviderLastFM {
			return scrobbleprovider.FavoriteOpResult{Provider: name, Succeeded: true}
		}
		return scrobbleprovider.FavoriteOpResult{Provider: name, Err: errors.New("listenbrainz timeout")}
	}
	modelSetLastFmFavorite = func(params model.SetFavoriteParams) error {
		localLastFMCalls++
		return nil
	}
	modelSetListenBrainzFavorite = func(params model.SetFavoriteParams) error {
		localLBCalls++
		return nil
	}

	results, err := SyncTrackFavoriteToProviders(context.Background(), TrackFavoriteSyncInput{
		Track:      trackObj,
		Providers:  []string{"lastfm", "listenbrainz", "apple_music"},
		IsFavorite: true,
	})
	require.NoError(t, err)
	require.Len(t, results, 3)

	require.Equal(t, FavoriteSyncStatusSynced, results[0].Status)
	require.Equal(t, 1, localLastFMCalls)
	require.Greater(t, results[0].EventID, int64(0))

	require.Equal(t, FavoriteSyncStatusQueuedOutbox, results[1].Status)
	require.Equal(t, 0, localLBCalls)

	var outboxItems []model.ScrobbleOutbox
	require.NoError(t, db.Find(&outboxItems).Error)
	require.Len(t, outboxItems, 1)
	require.Equal(t, string(scrobbleprovider.ProviderListenBrainz), outboxItems[0].Provider)
	require.Equal(t, model.ScrobbleOutboxOpFavorite, outboxItems[0].OpType)

	require.Equal(t, FavoriteSyncStatusUnsupported, results[2].Status)

	var evLastFM, evLB model.TrackFavoriteEvent
	require.NoError(t, db.First(&evLastFM, results[0].EventID).Error)
	require.True(t, evLastFM.Applied)
	require.Equal(t, model.TrackFavoriteEventSourceLastFm, evLastFM.Source)

	require.NoError(t, db.First(&evLB, results[1].EventID).Error)
	require.False(t, evLB.Applied)
	require.Equal(t, model.TrackFavoriteEventSourceListenBrainz, evLB.Source)
}

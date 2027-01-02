package model

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/vincentchyu/sonic-lens/common"
)

func TestAlbumAliasUpsertAndFindConfirmed(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:album_alias_test?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(
		t, db.Exec(
			`
		CREATE TABLE album_alias (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			album_id INTEGER NOT NULL,
			alias_title TEXT NOT NULL,
			normalized_artist_key TEXT NOT NULL,
			normalized_alias_title TEXT NOT NULL,
			canonical_title TEXT DEFAULT '',
			source TEXT NOT NULL DEFAULT 'manual',
			status TEXT NOT NULL DEFAULT 'confirmed',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(normalized_artist_key, normalized_alias_title)
		);
	`,
		).Error,
	)

	err = UpsertAlbumAliasTx(
		db, &AlbumAlias{
			AlbumID:        4930,
			AliasTitle:     "他的歷史:昨日、今日、明日 第一輯 (套裝)",
			CanonicalTitle: "HIStory: Past, Present and Future, Book I",
			Source:         AlbumAliasSourceManual,
			Status:         AlbumAliasStatusConfirmed,
		}, "Michael Jackson",
	)
	require.NoError(t, err)

	// 繁简与大小写变化均应命中同一条已确认规则
	found, err := FindConfirmedAlbumAliasTx(db, "michael jackson", "他的历史:昨日、今日、明日 第一辑 (套装)")
	require.NoError(t, err)
	require.Equal(t, int64(4930), found.AlbumID)
	require.Equal(t, "HIStory: Past, Present and Future, Book I", found.CanonicalTitle)

	// pending 状态不得命中
	err = UpsertAlbumAliasTx(
		db, &AlbumAlias{
			AlbumID:    1234,
			AliasTitle: "未确认译名",
			Source:     AlbumAliasSourceManual,
			Status:     AlbumAliasStatusPending,
		}, "Michael Jackson",
	)
	require.NoError(t, err)
	_, err = FindConfirmedAlbumAliasTx(db, "Michael Jackson", "未确认译名")
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestProcessTrackPlayRecordUsesAlbumAliasPreservingRawAlbum(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:album_alias_sst_test?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(
		t, db.Exec(
			`
		CREATE TABLE album (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			name_subtitle TEXT DEFAULT '',
			release_type TEXT DEFAULT 'album',
			artist TEXT NOT NULL,
			release_date TEXT DEFAULT '',
			original_release_date TEXT DEFAULT '',
			genre TEXT DEFAULT '',
			country TEXT DEFAULT '',
			status TEXT DEFAULT '',
			packaging TEXT DEFAULT '',
			barcode TEXT DEFAULT '',
			total_discs INTEGER DEFAULT 1,
			disc_infos TEXT DEFAULT '',
			play_count INTEGER DEFAULT 0,
			cover_art_url TEXT DEFAULT '',
			cover_art_mime TEXT DEFAULT '',
			cover_art_object_key TEXT DEFAULT '',
			sync_status INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE track (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			album_subtitle TEXT DEFAULT '',
			track TEXT NOT NULL,
			album_artist TEXT DEFAULT '',
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 1,
			duration INTEGER DEFAULT 0,
			genre TEXT DEFAULT '',
			composer TEXT DEFAULT '',
			release_date TEXT DEFAULT '',
			music_brainz_id TEXT DEFAULT '',
			source TEXT DEFAULT '',
			bundle_id TEXT DEFAULT '',
			unique_id TEXT DEFAULT '',
			play_count INTEGER DEFAULT 0,
			is_apple_music_fav BOOLEAN DEFAULT 0,
			is_last_fm_fav BOOLEAN DEFAULT 0,
			is_listenbrainz_fav BOOLEAN DEFAULT 0,
			version INTEGER DEFAULT 1,
			merged_into_track_id INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE track_album (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER NOT NULL,
			album_id INTEGER NOT NULL,
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 1,
			track TEXT DEFAULT '',
			mb_recording_id TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE track_play_records (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL,
			album_artist TEXT DEFAULT '',
			track TEXT NOT NULL,
			album TEXT NOT NULL,
			album_subtitle TEXT DEFAULT '',
			genre TEXT DEFAULT '',
			duration INTEGER DEFAULT 0,
			play_time DATETIME NOT NULL,
			scrobbled BOOLEAN DEFAULT 0,
			music_brainz_id TEXT DEFAULT '',
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 1,
			source TEXT NOT NULL,
			release_type TEXT DEFAULT '',
			cover_art_path TEXT DEFAULT '',
			trace_id TEXT DEFAULT '',
			root_span_id TEXT DEFAULT '',
			trace_sampled BOOLEAN DEFAULT 0,
			resolved_track_id INTEGER DEFAULT 0,
			resolution_status TEXT DEFAULT 'pending',
			resolution_confidence INTEGER DEFAULT 0,
			library_applied BOOLEAN DEFAULT 0,
			album_id INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE track_favorite_event (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL,
			album_artist TEXT DEFAULT '',
			album TEXT NOT NULL,
			album_subtitle TEXT DEFAULT '',
			track TEXT NOT NULL,
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 1,
			source TEXT DEFAULT '',
			is_favorite BOOLEAN DEFAULT 0,
			resolved_track_id INTEGER DEFAULT 0,
			resolution_status TEXT DEFAULT 'pending',
			resolution_confidence INTEGER DEFAULT 0,
			applied BOOLEAN DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE album_alias (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			album_id INTEGER NOT NULL,
			alias_title TEXT NOT NULL,
			normalized_artist_key TEXT NOT NULL,
			normalized_alias_title TEXT NOT NULL,
			canonical_title TEXT DEFAULT '',
			source TEXT NOT NULL DEFAULT 'manual',
			status TEXT NOT NULL DEFAULT 'confirmed',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(normalized_artist_key, normalized_alias_title)
		);
		CREATE TABLE library_change_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			entity_type TEXT NOT NULL,
			entity_id INTEGER NOT NULL,
			operation TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE track_insight (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER DEFAULT 0,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			track TEXT NOT NULL
		);
		CREATE TABLE track_lyrics (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER DEFAULT 0,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			track TEXT NOT NULL
		);
	`,
		).Error,
	)

	origDB := GlobalDBForMysql
	GlobalDBForMysql = db
	t.Cleanup(func() { GlobalDBForMysql = origDB })

	common.RegisterAlbumAliasResolver(nil)
	t.Cleanup(func() { common.RegisterAlbumAliasResolver(nil) })

	require.NoError(
		t, db.Create(
			&Album{
				ID:         4930,
				Artist:     "Michael Jackson",
				Name:       "HIStory: Past, Present and Future, Book I",
				SyncStatus: 3,
				PlayCount:  10,
			},
		).Error,
	)
	trackObj := &Track{
		ID:            7678,
		Artist:        "Michael Jackson",
		AlbumArtist:   "Michael Jackson",
		Album:         "HIStory: Past, Present and Future, Book I",
		Track:         "Earth Song",
		DiscNumber:    2,
		TrackNumber:   5,
		Duration:      405,
		PlayCount:     2,
		MusicBrainzID: "mb-earth-song",
	}
	require.NoError(t, db.Create(trackObj).Error)
	require.NoError(
		t, db.Create(
			&TrackAlbum{
				TrackID:                7678,
				AlbumID:                4930,
				DiscNumber:             2,
				TrackNumber:            5,
				Track:                  "Earth Song",
				MusicBrainzRecordingID: "mb-earth-song",
			},
		).Error,
	)
	require.NoError(
		t, UpsertAlbumAliasTx(
			db, &AlbumAlias{
				AlbumID:        4930,
				AliasTitle:     "他的歷史:昨日、今日、明日 第一輯(套裝)",
				CanonicalTitle: "HIStory: Past, Present and Future, Book I",
				Source:         AlbumAliasSourceManual,
				Status:         AlbumAliasStatusConfirmed,
			}, "Michael Jackson",
		),
	)

	rawAlbum := "他的历史:昨日、今日、明日 第一辑 (套装)"
	record := &TrackPlayRecord{
		Artist:      "Michael Jackson",
		AlbumArtist: "Michael Jackson",
		Album:       rawAlbum,
		Track:       "Earth Song",
		DiscNumber:  2,
		TrackNumber: 5,
		Duration:    405,
		Source:      string(common.PlayerAppleMusic),
		PlayTime:    time.Date(2027, 1, 2, 15, 30, 0, 0, time.UTC),
	}
	require.NoError(t, InsertTrackPlayRecord(context.Background(), record))
	require.NoError(
		t, ProcessTrackPlayRecord(
			context.Background(), record.ID, TrackMetadata{
				AlbumArtist: "Michael Jackson",
				DiscNumber:  2,
				TrackNumber: 5,
				Duration:    405,
				Source:      string(common.PlayerAppleMusic),
				Confidence:  common.TrackMetadataConfidenceMedium,
			},
		),
	)

	var after TrackPlayRecord
	require.NoError(t, db.First(&after, record.ID).Error)
	// 核心 SST 不变量：原报专辑名必须原样保留
	require.Equal(t, rawAlbum, after.Album)
	require.Equal(t, int64(4930), after.AlbumID)
	require.Equal(t, int64(7678), after.ResolvedTrackID)
	require.Equal(t, "resolved", after.ResolutionStatus)
	require.True(t, after.LibraryApplied)

	var afterTrack Track
	require.NoError(t, db.First(&afterTrack, 7678).Error)
	require.EqualValues(t, 3, afterTrack.PlayCount)

	var afterAlbum Album
	require.NoError(t, db.First(&afterAlbum, 4930).Error)
	require.EqualValues(t, 11, afterAlbum.PlayCount)

	// 展示层装配验证：replaceDisplay=false 时保留 Album 原报，填充 ResolvedAlbum 规范名
	list := []*TrackPlayRecord{&after}
	hydrateResolvedTrackNames(context.Background(), list, false)
	require.Equal(t, rawAlbum, after.Album)
	require.Equal(t, "HIStory: Past, Present and Future, Book I", after.ResolvedAlbum)

	// 专辑改名后，ListConfirmedAlbumAliases 必须实时 LEFT JOIN 返回最新权威 album.name
	require.NoError(t, db.Model(&Album{}).Where("id = ?", 4930).Update("name", "HIStory (Renamed)").Error)
	confirmed, err := ListConfirmedAlbumAliases(context.Background())
	require.NoError(t, err)
	require.Len(t, confirmed, 1)
	require.Equal(t, "HIStory (Renamed)", confirmed[0].CanonicalTitle)
}

func TestAlbumAliasFullClosureReplayFavoriteAndDashboard(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:album_alias_full_closure?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(
		t, db.Exec(
			`
		CREATE TABLE album (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			name_subtitle TEXT DEFAULT '',
			title_metadata TEXT DEFAULT '',
			release_type TEXT DEFAULT 'album',
			artist TEXT NOT NULL,
			release_date TEXT DEFAULT '',
			original_release_date TEXT DEFAULT '',
			genre TEXT DEFAULT '',
			country TEXT DEFAULT '',
			status TEXT DEFAULT '',
			packaging TEXT DEFAULT '',
			barcode TEXT DEFAULT '',
			total_discs INTEGER DEFAULT 1,
			disc_infos TEXT DEFAULT '',
			play_count INTEGER DEFAULT 0,
			cover_art_url TEXT DEFAULT '',
			cover_art_mime TEXT DEFAULT '',
			cover_art_object_key TEXT DEFAULT '',
			sync_status INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE track (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			album_subtitle TEXT DEFAULT '',
			track TEXT NOT NULL,
			album_artist TEXT DEFAULT '',
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 1,
			duration INTEGER DEFAULT 0,
			genre TEXT DEFAULT '',
			composer TEXT DEFAULT '',
			release_date TEXT DEFAULT '',
			music_brainz_id TEXT DEFAULT '',
			source TEXT DEFAULT '',
			bundle_id TEXT DEFAULT '',
			unique_id TEXT DEFAULT '',
			play_count INTEGER DEFAULT 0,
			is_apple_music_fav BOOLEAN DEFAULT 0,
			is_last_fm_fav BOOLEAN DEFAULT 0,
			is_listenbrainz_fav BOOLEAN DEFAULT 0,
			version INTEGER DEFAULT 1,
			merged_into_track_id INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE track_album (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER NOT NULL,
			album_id INTEGER NOT NULL,
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 1,
			track TEXT DEFAULT '',
			mb_recording_id TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE track_play_records (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL,
			album_artist TEXT DEFAULT '',
			track TEXT NOT NULL,
			album TEXT NOT NULL,
			album_subtitle TEXT DEFAULT '',
			genre TEXT DEFAULT '',
			duration INTEGER DEFAULT 0,
			play_time DATETIME NOT NULL,
			scrobbled BOOLEAN DEFAULT 0,
			music_brainz_id TEXT DEFAULT '',
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 1,
			source TEXT NOT NULL,
			release_type TEXT DEFAULT '',
			cover_art_path TEXT DEFAULT '',
			trace_id TEXT DEFAULT '',
			root_span_id TEXT DEFAULT '',
			trace_sampled BOOLEAN DEFAULT 0,
			resolved_track_id INTEGER DEFAULT 0,
			resolution_status TEXT DEFAULT 'pending',
			resolution_confidence INTEGER DEFAULT 0,
			library_applied BOOLEAN DEFAULT 0,
			album_id INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE track_favorite_event (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			source TEXT DEFAULT '',
			provider_favorite BOOLEAN DEFAULT 0,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			album_subtitle TEXT DEFAULT '',
			track TEXT NOT NULL,
			album_artist TEXT DEFAULT '',
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 1,
			duration INTEGER DEFAULT 0,
			bundle_id TEXT DEFAULT '',
			unique_id TEXT DEFAULT '',
			music_brainz_id TEXT DEFAULT '',
			resolved_track_id INTEGER DEFAULT 0,
			resolution_status TEXT DEFAULT 'pending',
			resolution_confidence INTEGER DEFAULT 0,
			applied BOOLEAN DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE album_alias (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			album_id INTEGER NOT NULL,
			alias_title TEXT NOT NULL,
			normalized_artist_key TEXT NOT NULL,
			normalized_alias_title TEXT NOT NULL,
			canonical_title TEXT DEFAULT '',
			source TEXT NOT NULL DEFAULT 'manual',
			status TEXT NOT NULL DEFAULT 'confirmed',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(normalized_artist_key, normalized_alias_title)
		);
		CREATE TABLE top_album_stat (
			period_days INTEGER NOT NULL,
			rank INTEGER NOT NULL,
			album_id INTEGER NOT NULL DEFAULT 0,
			album TEXT NOT NULL,
			album_subtitle TEXT DEFAULT '',
			artist TEXT NOT NULL,
			play_count INTEGER NOT NULL DEFAULT 0,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (period_days, rank)
		);
		CREATE TABLE library_change_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			entity_type TEXT NOT NULL,
			entity_id INTEGER NOT NULL,
			operation TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE track_insight (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER DEFAULT 0,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			track TEXT NOT NULL
		);
		CREATE TABLE track_lyrics (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER DEFAULT 0,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			track TEXT NOT NULL
		);
	`,
		).Error,
	)

	origDB := GlobalDBForMysql
	GlobalDBForMysql = db
	t.Cleanup(func() { GlobalDBForMysql = origDB })

	common.RegisterAlbumAliasResolver(nil)
	t.Cleanup(func() { common.RegisterAlbumAliasResolver(nil) })

	require.NoError(
		t, db.Create(
			&Album{
				ID:         4935,
				Artist:     "Michael Jackson",
				Name:       "Invincible",
				SyncStatus: 3,
			},
		).Error,
	)
	trackObj := &Track{
		ID:          2967,
		Artist:      "Michael Jackson",
		AlbumArtist: "Michael Jackson",
		Album:       "Invincible",
		Track:       "Speechless",
		DiscNumber:  1,
		TrackNumber: 8,
		Duration:    198,
	}
	require.NoError(t, db.Create(trackObj).Error)
	require.NoError(
		t, db.Create(
			&TrackAlbum{
				TrackID:     2967,
				AlbumID:     4935,
				DiscNumber:  1,
				TrackNumber: 8,
				Track:       "Speechless",
			},
		).Error,
	)
	require.NoError(
		t, UpsertAlbumAliasTx(
			db, &AlbumAlias{
				AlbumID:        4935,
				AliasTitle:     "万夫莫敌",
				CanonicalTitle: "Invincible",
				Source:         AlbumAliasSourcePendingWorkItem,
				Status:         AlbumAliasStatusConfirmed,
			}, "Michael Jackson",
		),
	)

	now := time.Now().UTC()
	// 1. 流水重放：原报中文未入库流水经 replay 归因到 #4935，且保留原报
	pr := &TrackPlayRecord{
		Artist:      "Michael Jackson",
		AlbumArtist: "Michael Jackson",
		Album:       "万夫莫敌",
		Track:       "Speechless",
		DiscNumber:  1,
		TrackNumber: 8,
		Duration:    198,
		Source:      string(common.PlayerAppleMusic),
		PlayTime:    now,
	}
	require.NoError(t, db.Create(pr).Error)
	report, err := ReplayTrackPlayRecords(
		ReplayTrackPlayRecordsParams{
			Ctx:       context.Background(),
			RecordIDs: []int64{pr.ID},
			DryRun:    false,
		},
	)
	require.NoError(t, err)
	require.Len(t, report.Results, 1)
	require.True(t, report.Results[0].AfterApplied)
	require.Equal(t, int64(4935), report.Results[0].AfterAlbumID)
	require.Equal(t, int64(2967), report.Results[0].ResolvedTrackID)

	var afterPR TrackPlayRecord
	require.NoError(t, db.First(&afterPR, pr.ID).Error)
	require.Equal(t, "万夫莫敌", afterPR.Album)
	require.True(t, replayTrackMatchesSnapshot(trackObj, &afterPR, "Invincible"))

	// 2. 历史原报中文收藏事件回填到英文规范曲目
	fav := &TrackFavoriteEvent{
		Artist:           "Michael Jackson",
		AlbumArtist:      "Michael Jackson",
		Album:            "万夫莫敌",
		Track:            "Speechless",
		DiscNumber:       1,
		TrackNumber:      8,
		Source:           TrackFavoriteEventSourceAppleMusic,
		ProviderFavorite: true,
		ResolutionStatus: TrackFavoriteEventResolutionPending,
	}
	require.NoError(t, db.Create(fav).Error)
	favRes, err := ApplyTrackFavoriteEventsByIDs(context.Background(), []int64{fav.ID})
	require.NoError(t, err)
	require.Equal(t, 1, favRes.AppliedCount)

	var afterTrack Track
	require.NoError(t, db.First(&afterTrack, 2967).Error)
	require.True(t, afterTrack.IsAppleMusicFav)

	// 3. 热门专辑榜消费权威 album.name 而非原报中文
	require.NoError(t, refreshTopAlbumStats(db, 10))
	var topStat TopAlbumStat
	require.NoError(t, db.Where("album_id = ?", 4935).First(&topStat).Error)
	require.Equal(t, "Invincible", topStat.Album)
	require.Equal(t, "Michael Jackson", topStat.Artist)

	// 4. track_number = 0 且无 MBID 的历史收藏事件（含原报中文别名与规范英文名）也能通过 ApplyPendingFavoriteEventsForAlbum 全部回填
	favNoPos := &TrackFavoriteEvent{
		Artist:           "Michael Jackson",
		AlbumArtist:      "Michael Jackson",
		Album:            "万夫莫敌",
		Track:            "Speechless",
		DiscNumber:       1,
		TrackNumber:      0,
		Source:           TrackFavoriteEventSourceLastFm,
		ProviderFavorite: true,
		ResolutionStatus: TrackFavoriteEventResolutionUnresolved,
	}
	favPosFuzzy := &TrackFavoriteEvent{
		Artist:           "Michael Jackson",
		AlbumArtist:      "Michael Jackson",
		Album:            "Invincible",
		Track:            "Speechless (Live Version)",
		DiscNumber:       1,
		TrackNumber:      8,
		Source:           TrackFavoriteEventSourceListenBrainz,
		ProviderFavorite: true,
		ResolutionStatus: TrackFavoriteEventResolutionUnresolved,
	}
	require.NoError(t, db.Create(favNoPos).Error)
	require.NoError(t, db.Create(favPosFuzzy).Error)

	batchRes, err := ApplyPendingFavoriteEventsForAlbum(context.Background(), 4935)
	require.NoError(t, err)
	require.Equal(t, 2, batchRes.AppliedCount)

	require.NoError(t, db.First(&afterTrack, 2967).Error)
	require.True(t, afterTrack.IsLastFmFav)
	require.True(t, afterTrack.IsListenBrainzFav)
}

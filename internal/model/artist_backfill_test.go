package model

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupArtistBackfillTestDB(t *testing.T) (*gorm.DB, func()) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Exec(`
		CREATE TABLE album (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			name_subtitle TEXT DEFAULT '',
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
			sync_status INTEGER DEFAULT 0,
			release_type TEXT DEFAULT '',
			cover_art_url TEXT DEFAULT '',
			cover_art_mime TEXT DEFAULT '',
			cover_art_object_key TEXT DEFAULT '',
			play_count INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE track (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL,
			album_artist TEXT DEFAULT '',
			album TEXT NOT NULL,
			album_subtitle TEXT DEFAULT '',
			track TEXT NOT NULL,
			play_count INTEGER DEFAULT 0,
			is_apple_music_fav INTEGER DEFAULT 0,
			is_last_fm_fav INTEGER DEFAULT 0,
			is_listenbrainz_fav INTEGER DEFAULT 0,
			version INTEGER DEFAULT 1,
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
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			merged_into_track_id INTEGER NOT NULL DEFAULT 0
		);
		CREATE TABLE track_album (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			album_id INTEGER NOT NULL,
			track_id INTEGER NOT NULL,
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 1,
			name TEXT DEFAULT '',
			track TEXT DEFAULT '',
			mb_recording_id TEXT DEFAULT '',
			duration INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE track_play_records (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL,
			album_artist TEXT DEFAULT '',
			album TEXT NOT NULL,
			track TEXT NOT NULL,
			album_id INTEGER DEFAULT 0,
			resolved_track_id INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE track_favorite_event (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL,
			album_artist TEXT DEFAULT '',
			album TEXT NOT NULL,
			track TEXT NOT NULL,
			resolved_track_id INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE track_lyrics (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER DEFAULT 0,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			track TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(artist, album, track)
		);
		CREATE TABLE track_insight (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER DEFAULT 0,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			track TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE album_insight (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			album_id INTEGER DEFAULT 0,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE pending_album_work_item (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			album_id INTEGER DEFAULT 0,
			resolved_album_id INTEGER DEFAULT 0,
			artist TEXT NOT NULL,
			album_artist TEXT DEFAULT '',
			album TEXT NOT NULL,
			album_subtitle TEXT DEFAULT '',
			normalized_identity_key TEXT NOT NULL DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE album_neodb (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			album_id INTEGER NOT NULL,
			listened_marked_at DATETIME DEFAULT NULL
		);
		CREATE TABLE album_release_mb (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			album_id INTEGER NOT NULL,
			release_mb_id INTEGER DEFAULT 0,
			mbid TEXT DEFAULT '',
			confirmed INTEGER DEFAULT 0
		);
		CREATE TABLE release_mb (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			album_id INTEGER DEFAULT 0,
			mbid TEXT DEFAULT ''
		);
		CREATE TABLE artist_profile (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist_name TEXT NOT NULL,
			normalized_artist_key TEXT NOT NULL UNIQUE,
			artist_mbid TEXT DEFAULT '',
			avatar_url TEXT DEFAULT '',
			avatar_mime TEXT DEFAULT '',
			avatar_object_key TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE library_change_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			entity_type TEXT NOT NULL,
			entity_id INTEGER NOT NULL,
			operation TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
	`).Error)

	origDB := GlobalDBForMysql
	GlobalDBForMysql = db
	return db, func() { GlobalDBForMysql = origDB }
}

func TestBackfillArtistNameDryRunAndApply(t *testing.T) {
	db, cleanup := setupArtistBackfillTestDB(t)
	defer cleanup()
	ctx := t.Context()

	// 专辑 1 无冲突（应改名）；专辑 2/3 冲突（应安全合并）
	require.NoError(t, db.Exec(`
		INSERT INTO album (id, name, artist, play_count, sync_status) VALUES
		(1, 'Animals', '平克·弗洛伊德', 3, 3),
		(2, 'The Wall', '平克·弗洛伊德', 2, 3),
		(3, 'The Wall', 'Pink Floyd', 5, 3);
	`).Error)

	// 曲目 10 无冲突（应改名）；曲目 20/30 冲突（应安全合并）
	require.NoError(t, db.Exec(`
		INSERT INTO track (id, artist, album_artist, album, track, disc_number, track_number, play_count) VALUES
		(10, '平克·弗洛伊德', '平克·弗洛伊德', 'Animals', 'Dogs', 1, 2, 3),
		(20, '平克·弗洛伊德', '平克·弗洛伊德', 'The Wall', 'Time', 1, 1, 2),
		(30, 'Pink Floyd', 'Pink Floyd', 'The Wall', 'Time', 1, 1, 5);
	`).Error)

	// 播放流水 / 歌词（1 条无冲突 + 1 条冲突跳过）/ 待归因工单 / 资料（合并补 MBID 与头像）
	require.NoError(t, db.Exec(`
		INSERT INTO track_play_records (artist, album_artist, album, track, resolved_track_id, album_id) VALUES
		('平克·弗洛伊德', '平克·弗洛伊德', 'Animals', 'Dogs', 10, 1);
		INSERT INTO track_lyrics (track_id, artist, album, track) VALUES
		(10, '平克·弗洛伊德', 'Animals', 'Dogs'),
		(20, '平克·弗洛伊德', 'The Wall', 'Time'),
		(30, 'Pink Floyd', 'The Wall', 'Time');
		INSERT INTO pending_album_work_item (id, artist, album_artist, album, album_subtitle, normalized_identity_key) VALUES
		(7, '平克·弗洛伊德', '平克·弗洛伊德', 'Meddle', '', '平克·弗洛伊德||meddle||');
		INSERT INTO artist_profile (id, artist_name, normalized_artist_key, artist_mbid, avatar_url) VALUES
		(1, '平克·弗洛伊德', '平克·弗洛伊德', '83d91898-7763-47d7-b03b-b92132375c47', 'https://example.com/pf.jpg'),
		(2, 'Pink Floyd', 'pink floyd', '', '');
	`).Error)

	// 1. Dry-Run 预览不改库
	dryReport, err := BackfillArtistName(ctx, ArtistBackfillRequest{
		SourceArtist: "平克·弗洛伊德",
		TargetArtist: "Pink Floyd",
		DryRun:       true,
		MergeProfile: true,
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), dryReport.AlbumsRenamed)
	require.Equal(t, int64(1), dryReport.AlbumsMerged)
	require.Equal(t, int64(1), dryReport.TracksRenamed)
	require.Equal(t, int64(1), dryReport.TracksMerged)
	require.Equal(t, int64(1), dryReport.TrackLyricsUpdated)
	require.Equal(t, int64(1), dryReport.TrackLyricsSkippedConflicts)
	require.Equal(t, "merged_deleted_source", dryReport.ArtistProfileAction)

	var untouchedArtist string
	require.NoError(t, db.Raw(`SELECT artist FROM album WHERE id = 1`).Scan(&untouchedArtist).Error)
	require.Equal(t, "平克·弗洛伊德", untouchedArtist)

	// 2. 实际执行纠偏
	report, err := BackfillArtistName(ctx, ArtistBackfillRequest{
		SourceArtist: "平克·弗洛伊德",
		TargetArtist: "Pink Floyd",
		DryRun:       false,
		MergeProfile: true,
	})
	require.NoError(t, err)
	require.False(t, report.DryRun)

	// 验证专辑改名与合并（MergeAlbumsTx 按真实播放流水重算目标播放数，源专辑归零）
	var a1Artist string
	var a2Play, a3Play int64
	require.NoError(t, db.Raw(`SELECT artist FROM album WHERE id = 1`).Scan(&a1Artist).Error)
	require.NoError(t, db.Raw(`SELECT play_count FROM album WHERE id = 2`).Scan(&a2Play).Error)
	require.NoError(t, db.Raw(`SELECT play_count FROM album WHERE id = 3`).Scan(&a3Play).Error)
	require.Equal(t, "Pink Floyd", a1Artist)
	require.Equal(t, int64(0), a2Play)
	require.Equal(t, int64(0), a3Play)

	// 验证曲目改名与合并
	var t10Artist string
	var t20Play, t30Play int64
	require.NoError(t, db.Raw(`SELECT artist FROM track WHERE id = 10`).Scan(&t10Artist).Error)
	require.NoError(t, db.Raw(`SELECT play_count FROM track WHERE id = 20`).Scan(&t20Play).Error)
	require.NoError(t, db.Raw(`SELECT play_count FROM track WHERE id = 30`).Scan(&t30Play).Error)
	require.Equal(t, "Pink Floyd", t10Artist)
	require.Equal(t, int64(0), t20Play)
	require.Equal(t, int64(7), t30Play)

	// 验证 artist_profile 合并并保留 MBID 与头像
	var profileCount int64
	require.NoError(t, db.Model(&ArtistProfile{}).Count(&profileCount).Error)
	require.Equal(t, int64(1), profileCount)
	var dstProfile ArtistProfile
	require.NoError(t, db.First(&dstProfile, 2).Error)
	require.Equal(t, "83d91898-7763-47d7-b03b-b92132375c47", dstProfile.ArtistMBID)
	require.Equal(t, "https://example.com/pf.jpg", dstProfile.AvatarURL)

	// 验证待归因工单同步更新了 artist、album_artist 与 normalized_identity_key
	var wi PendingAlbumWorkItem
	require.NoError(t, db.First(&wi, 7).Error)
	require.Equal(t, "Pink Floyd", wi.Artist)
	require.Equal(t, "Pink Floyd", wi.AlbumArtist)
	require.Equal(t, "pink floyd||meddle||", wi.NormalizedIdentityKey)
}

func TestBackfillArtistNameSameNormalizedKeyUpdatesProfileNameAndMBID(t *testing.T) {
	db, cleanup := setupArtistBackfillTestDB(t)
	defer cleanup()
	ctx := t.Context()

	require.NoError(t, db.Exec(`
		INSERT INTO artist_profile (id, artist_name, normalized_artist_key, artist_mbid, avatar_url) VALUES
		(42, '平井坚', '平井坚', '', '');
	`).Error)

	dryReport, err := BackfillArtistName(ctx, ArtistBackfillRequest{
		SourceArtist:     "平井坚",
		TargetArtist:     "平井堅",
		TargetArtistMBID: "0a3ca23c-a730-4bae-b99e-c90e12566a35",
		DryRun:           true,
		MergeProfile:     true,
	})
	require.NoError(t, err)
	require.Equal(t, "renamed", dryReport.ArtistProfileAction)

	report, err := BackfillArtistName(ctx, ArtistBackfillRequest{
		SourceArtist:     "平井坚",
		TargetArtist:     "平井堅",
		TargetArtistMBID: "0a3ca23c-a730-4bae-b99e-c90e12566a35",
		DryRun:           false,
		MergeProfile:     true,
	})
	require.NoError(t, err)
	require.Equal(t, "renamed", report.ArtistProfileAction)

	var updated ArtistProfile
	require.NoError(t, db.First(&updated, 42).Error)
	require.Equal(t, "平井堅", updated.ArtistName)
	require.Equal(t, "0a3ca23c-a730-4bae-b99e-c90e12566a35", updated.ArtistMBID)
}

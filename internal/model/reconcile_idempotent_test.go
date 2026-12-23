package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestReconcilePlayCountsSkipUnchangedRows(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	for _, ddl := range []string{
		`CREATE TABLE track (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL, album TEXT NOT NULL, album_subtitle TEXT DEFAULT '',
			track TEXT NOT NULL, play_count INTEGER DEFAULT 0,
			is_apple_music_fav BOOLEAN DEFAULT 0, is_last_fm_fav BOOLEAN DEFAULT 0, is_listenbrainz_fav BOOLEAN DEFAULT 0,
			version INTEGER DEFAULT 1, album_artist TEXT DEFAULT '', track_number INTEGER DEFAULT 0, disc_number INTEGER DEFAULT 1,
			duration INTEGER DEFAULT 0, genre TEXT DEFAULT '', composer TEXT DEFAULT '', release_date TEXT DEFAULT '',
			music_brainz_id TEXT DEFAULT '', source TEXT DEFAULT '', bundle_id TEXT DEFAULT '', unique_id TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE album (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL, name_subtitle TEXT DEFAULT '', artist TEXT NOT NULL,
			release_date TEXT DEFAULT '', original_release_date TEXT DEFAULT '', genre TEXT DEFAULT '',
			country TEXT DEFAULT '', status TEXT DEFAULT '', packaging TEXT DEFAULT '', barcode TEXT DEFAULT '',
			total_discs INTEGER DEFAULT 1, disc_infos TEXT DEFAULT '', sync_status INTEGER DEFAULT 0,
			release_type TEXT DEFAULT '', cover_art_url TEXT DEFAULT '', cover_art_mime TEXT DEFAULT '',
			cover_art_object_key TEXT DEFAULT '', play_count INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE track_album (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER NOT NULL, album_id INTEGER NOT NULL, track_number INTEGER DEFAULT 0, disc_number INTEGER DEFAULT 1,
			track TEXT DEFAULT '', mb_recording_id TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE genre (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL, name_zh TEXT DEFAULT '', play_count INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE track_play_records (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL, album_artist TEXT DEFAULT '', track TEXT NOT NULL, album TEXT NOT NULL,
			album_subtitle TEXT DEFAULT '', genre TEXT DEFAULT '', album_id INTEGER DEFAULT 0, duration INTEGER DEFAULT 0,
			play_time DATETIME DEFAULT CURRENT_TIMESTAMP, scrobbled BOOLEAN DEFAULT 0, music_brainz_id TEXT DEFAULT '',
			track_number INTEGER DEFAULT 0, disc_number INTEGER DEFAULT 1, source TEXT NOT NULL, release_type TEXT DEFAULT '',
			cover_art_path TEXT DEFAULT '', trace_id TEXT DEFAULT '', root_span_id TEXT DEFAULT '', trace_sampled BOOLEAN DEFAULT 0,
			resolved_track_id INTEGER DEFAULT 0, resolution_status TEXT DEFAULT 'pending', resolution_confidence INTEGER DEFAULT 0,
			library_applied BOOLEAN DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE library_change_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			entity_type TEXT NOT NULL, entity_id INTEGER NOT NULL, operation TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
	} {
		require.NoError(t, db.Exec(ddl).Error)
	}

	oldTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	// 写入两条曲目：id=1 播放数准确(2)，id=2 播放数有偏差(5 != 1)
	require.NoError(t, db.Exec(
		`INSERT INTO track (id, artist, album, track, play_count, created_at, updated_at) VALUES
		 (1, 'A', 'AL', 'T1', 2, ?, ?),
		 (2, 'A', 'AL', 'T2', 5, ?, ?)`,
		oldTime, oldTime, oldTime, oldTime,
	).Error)

	// 写入两条专辑：id=1 准确(2)，id=2 偏差(9 != 1)
	require.NoError(t, db.Exec(
		`INSERT INTO album (id, name, artist, play_count, created_at, updated_at) VALUES
		 (1, 'AL1', 'A', 2, ?, ?),
		 (2, 'AL2', 'A', 9, ?, ?)`,
		oldTime, oldTime, oldTime, oldTime,
	).Error)

	require.NoError(t, db.Exec(
		`INSERT INTO track_album (track_id, album_id, track_number, disc_number) VALUES (1, 1, 1, 1), (2, 2, 1, 1)`,
	).Error)

	// 写入两个流派：Rock 准确(2)，Jazz 偏差(10 != 1)
	require.NoError(t, db.Exec(
		`INSERT INTO genre (id, name, name_zh, play_count, created_at, updated_at) VALUES
		 (1, 'Rock', '摇滚', 2, ?, ?),
		 (2, 'Jazz', '爵士', 10, ?, ?)`,
		oldTime, oldTime, oldTime, oldTime,
	).Error)

	// 播放流水：T1/AL1/Rock 共 2 条；T2/AL2/Jazz 共 1 条
	require.NoError(t, db.Exec(
		`INSERT INTO track_play_records (artist, album, track, source, genre, album_id, resolved_track_id) VALUES
		 ('A', 'AL1', 'T1', 'Apple Music', 'Rock', 1, 1),
		 ('A', 'AL1', 'T1', 'Apple Music', 'Rock', 1, 1),
		 ('A', 'AL2', 'T2', 'Apple Music', 'Jazz', 2, 2)`,
	).Error)

	require.NoError(t, ReconcileTrackPlayCountsTx(db))
	require.NoError(t, ReconcileAlbumPlayCountsTx(db))
	require.NoError(t, ReconcileGenrePlayCountsTx(db))

	// 断言 Track
	var t1, t2 Track
	require.NoError(t, db.First(&t1, 1).Error)
	require.NoError(t, db.First(&t2, 2).Error)
	require.Equal(t, 2, t1.PlayCount)
	require.True(t, t1.UpdatedAt.Equal(oldTime), "无偏差的 track 不应刷新 updated_at: got %v", t1.UpdatedAt)
	require.Equal(t, 1, t2.PlayCount)

	// 断言 Album
	var a1, a2 Album
	require.NoError(t, db.First(&a1, 1).Error)
	require.NoError(t, db.First(&a2, 2).Error)
	require.Equal(t, int64(2), a1.PlayCount)
	require.True(t, a1.UpdatedAt.Equal(oldTime), "无偏差的 album 不应刷新 updated_at: got %v", a1.UpdatedAt)
	require.Equal(t, int64(1), a2.PlayCount)

	// 断言 Genre
	var g1, g2 Genre
	require.NoError(t, db.First(&g1, 1).Error)
	require.NoError(t, db.First(&g2, 2).Error)
	require.Equal(t, int64(2), g1.PlayCount)
	require.True(t, g1.UpdatedAt.Equal(oldTime), "无偏差的 genre 不应刷新 updated_at: got %v", g1.UpdatedAt)
	require.Equal(t, int64(1), g2.PlayCount)
}

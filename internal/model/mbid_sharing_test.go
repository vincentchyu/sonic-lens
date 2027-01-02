package model

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupMBIDSharingTestDB(t *testing.T) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(
		t, db.Exec(
			`CREATE TABLE IF NOT EXISTS track (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL DEFAULT '',
			album TEXT NOT NULL DEFAULT '',
			album_subtitle TEXT DEFAULT '',
			track TEXT NOT NULL DEFAULT '',
			play_count INTEGER DEFAULT 0,
			is_apple_music_fav INTEGER DEFAULT 0,
			is_last_fm_fav INTEGER DEFAULT 0,
			is_listenbrainz_fav INTEGER DEFAULT 0,
			version INTEGER DEFAULT 1,
			album_artist TEXT DEFAULT '',
			track_number INTEGER NOT NULL DEFAULT 0,
			disc_number INTEGER NOT NULL DEFAULT 1,
			duration INTEGER DEFAULT 0,
			genre TEXT DEFAULT '',
			composer TEXT DEFAULT '',
			release_date TEXT DEFAULT '',
			music_brainz_id TEXT DEFAULT '',
			source TEXT DEFAULT '',
			bundle_id TEXT DEFAULT '',
			unique_id TEXT DEFAULT '',
			merged_into_track_id INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME,
			updated_at DATETIME
		);
		CREATE TABLE IF NOT EXISTS track_album (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER NOT NULL,
			album_id INTEGER NOT NULL,
			disc_number INTEGER DEFAULT 1,
			track_number INTEGER DEFAULT 0,
			mb_recording_id TEXT DEFAULT '',
			track TEXT DEFAULT '',
			created_at DATETIME,
			updated_at DATETIME
		);
		CREATE TABLE IF NOT EXISTS track_lyrics (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER NOT NULL DEFAULT 0,
			artist TEXT NOT NULL DEFAULT '',
			album TEXT NOT NULL DEFAULT '',
			track TEXT NOT NULL DEFAULT '',
			lyrics_original TEXT DEFAULT '',
			lyrics_source TEXT DEFAULT '',
			lang_code TEXT DEFAULT '',
			synced INTEGER DEFAULT 0,
			created_at DATETIME,
			updated_at DATETIME
		);
		CREATE TABLE IF NOT EXISTS track_insight (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER NOT NULL DEFAULT 0,
			artist TEXT NOT NULL DEFAULT '',
			album TEXT NOT NULL DEFAULT '',
			track TEXT NOT NULL DEFAULT '',
			lyrics_translation TEXT DEFAULT '',
			analysis_summary TEXT DEFAULT '',
			analysis_by_section TEXT DEFAULT '{}',
			background_info TEXT DEFAULT '',
			era_context TEXT DEFAULT '',
			llm_provider TEXT DEFAULT '',
			lang_source TEXT DEFAULT '',
			lang_target TEXT DEFAULT '',
			metadata TEXT DEFAULT '',
			like_count INTEGER DEFAULT 0,
			dislike_count INTEGER DEFAULT 0,
			created_at DATETIME,
			updated_at DATETIME,
			last_used_at DATETIME,
			is_disabled INTEGER DEFAULT 0
		);
		CREATE TABLE IF NOT EXISTS library_change_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			entity_type TEXT NOT NULL DEFAULT '',
			entity_id INTEGER NOT NULL DEFAULT 0,
			operation TEXT NOT NULL DEFAULT '',
			created_at DATETIME
		);`,
		).Error,
	)
	oldDB := GlobalDBForMysql
	GlobalDBForMysql = db
	sqlDB, _ := db.DB()
	t.Cleanup(
		func() {
			GlobalDBForMysql = oldDB
			if sqlDB != nil {
				_ = sqlDB.Close()
			}
		},
	)
}

func TestMBIDSiblingSharingLyricsAndInsights(t *testing.T) {
	setupMBIDSharingTestDB(t)
	db := GetDB()
	ctx := t.Context()

	require.NoError(
		t,
		db.Exec(`INSERT INTO track (id, artist, album, track, duration, music_brainz_id) VALUES (381, '腰', 'Better Late Than Never (相见恨晚)', '情书', 417, '50344f3c-a004-44ed-9691-0be6a884eabb')`).Error,
	)
	require.NoError(
		t,
		db.Exec(`INSERT INTO track (id, artist, album, track, duration, music_brainz_id) VALUES (5603, '腰', '相见恨晚', '情书', 417, '50344f3c-a004-44ed-9691-0be6a884eabb')`).Error,
	)
	require.NoError(
		t,
		db.Exec(`INSERT INTO track_lyrics (id, track_id, artist, album, track, lyrics_original, lyrics_source, synced) VALUES (1, 381, '腰', 'Better Late Than Never (相见恨晚)', '情书', '[00:01.00]兄弟歌词', 'lrclib', 1)`).Error,
	)

	require.NoError(
		t, CreateTrackInsight(
			ctx, &TrackInsight{
				TrackID:         381,
				Artist:          "腰",
				Album:           "Better Late Than Never (相见恨晚)",
				Track:           "情书",
				AnalysisSummary: "兄弟音眸",
			},
		),
	)

	// 1. 验证 CreateTrackInsight 为兄弟曲目 5603 写入了 library_change_log 同步事件
	var changeIDs []int64
	require.NoError(
		t,
		db.Table("library_change_log").Where("entity_type = ?", LibraryEntityTrack).Pluck(
			"entity_id", &changeIDs,
		).Error,
	)
	require.Contains(t, changeIDs, int64(381))
	require.Contains(t, changeIDs, int64(5603))

	// 2. 5603 无自身歌词与音眸时，穿透共享命中 381
	lyrics, err := GetTrackLyricsByLookup(
		ctx, TrackLyricsLookup{TrackID: 5603, Artist: "腰", Album: "相见恨晚", Track: "情书"},
	)
	require.NoError(t, err)
	require.Equal(t, int64(381), lyrics.TrackID)
	require.Equal(t, "[00:01.00]兄弟歌词", lyrics.LyricsOriginal)

	insights, err := GetTrackInsightsByLookup(
		ctx, TrackInsightLookup{TrackID: 5603, Artist: "腰", Album: "相见恨晚", Track: "情书"},
	)
	require.NoError(t, err)
	require.Len(t, insights, 1)
	require.Equal(t, int64(381), insights[0].TrackID)
	require.Equal(t, "兄弟音眸", insights[0].AnalysisSummary)

	// 3. 精确查 5603 不应穿透到兄弟（供覆写分支保护）
	_, exactErr := GetTrackLyricsExactByLookup(
		ctx, TrackLyricsLookup{TrackID: 5603, Artist: "腰", Album: "相见恨晚", Track: "情书"},
	)
	require.Error(t, exactErr)

	// 4. 为 5603 写入独立 LRC 与独立音眸后，优先返回自身且不篡改 381
	ownLyrics, err := GetOrCreateTrackLyrics(
		ctx, &TrackLyrics{
			TrackID:        5603,
			Artist:         "腰",
			Album:          "相见恨晚",
			Track:          "情书",
			LyricsOriginal: "[00:02.00]自身定制歌词",
			Synced:         true,
		},
	)
	require.NoError(t, err)
	require.Equal(t, int64(5603), ownLyrics.TrackID)

	loaded5603, err := GetTrackLyricsByLookup(
		ctx, TrackLyricsLookup{TrackID: 5603, Artist: "腰", Album: "相见恨晚", Track: "情书"},
	)
	require.NoError(t, err)
	require.Equal(t, "[00:02.00]自身定制歌词", loaded5603.LyricsOriginal)

	loaded381, err := GetTrackLyricsExactByLookup(
		ctx, TrackLyricsLookup{TrackID: 381, Artist: "腰", Album: "Better Late Than Never (相见恨晚)", Track: "情书"},
	)
	require.NoError(t, err)
	require.Equal(t, "[00:01.00]兄弟歌词", loaded381.LyricsOriginal)

	require.NoError(
		t, CreateTrackInsight(
			ctx, &TrackInsight{
				TrackID:         5603,
				Artist:          "腰",
				Album:           "相见恨晚",
				Track:           "情书",
				AnalysisSummary: "自身定制音眸",
			},
		),
	)
	ownInsights, err := GetTrackInsightsByLookup(
		ctx, TrackInsightLookup{TrackID: 5603, Artist: "腰", Album: "相见恨晚", Track: "情书"},
	)
	require.NoError(t, err)
	require.Len(t, ownInsights, 1)
	require.Equal(t, "自身定制音眸", ownInsights[0].AnalysisSummary)
}

func TestMBIDSiblingGuardRejectsMismatchedArtistOrDuration(t *testing.T) {
	setupMBIDSharingTestDB(t)
	db := GetDB()
	ctx := t.Context()

	require.NoError(
		t,
		db.Exec(`INSERT INTO track (id, artist, album, track, duration, music_brainz_id) VALUES (1, '腰', '相见恨晚', '情书', 417, 'shared-mbid-1')`).Error,
	)
	require.NoError(
		t,
		db.Exec(`INSERT INTO track (id, artist, album, track, duration, music_brainz_id) VALUES (2, '其他艺人', '其他专辑', '情书', 417, 'shared-mbid-1')`).Error,
	)
	require.NoError(
		t,
		db.Exec(`INSERT INTO track (id, artist, album, track, duration, music_brainz_id) VALUES (3, '腰', 'Live', '情书', 430, 'shared-mbid-1')`).Error,
	)
	require.NoError(
		t,
		db.Exec(`INSERT INTO track (id, artist, album, track, duration, music_brainz_id) VALUES (4, '腰', '再版', '情书', 420, 'shared-mbid-1')`).Error,
	)

	siblings, err := GetSiblingTrackIDsByMBID(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, []int64{4}, siblings)
}

func TestPopulateTracksHasInsightIncludesMBIDSiblings(t *testing.T) {
	setupMBIDSharingTestDB(t)
	db := GetDB()
	ctx := t.Context()

	require.NoError(
		t,
		db.Exec(`INSERT INTO track (id, artist, album, track, duration, music_brainz_id) VALUES (10, '腰', '版A', '晚春', 300, 'mbid-wc')`).Error,
	)
	require.NoError(
		t,
		db.Exec(`INSERT INTO track (id, artist, album, track, duration, music_brainz_id) VALUES (20, '腰', '版B', '晚春', 301, 'mbid-wc')`).Error,
	)
	require.NoError(
		t,
		db.Exec(`INSERT INTO track_insight (id, track_id, artist, album, track, analysis_summary, is_disabled) VALUES (100, 10, '腰', '版A', '晚春', '已分析', 0)`).Error,
	)

	tracks := []*Track{
		{ID: 20, Artist: "腰", Album: "版B", Track: "晚春", Duration: 301, MusicBrainzID: "mbid-wc"},
	}
	require.NoError(t, PopulateTracksHasInsight(ctx, tracks))
	require.True(t, tracks[0].HasInsight)
}

func TestAdminUpdateMBIDBidirectionalSync(t *testing.T) {
	setupMBIDSharingTestDB(t)
	db := GetDB()
	ctx := t.Context()

	require.NoError(
		t,
		db.Exec(`INSERT INTO track (id, artist, album, track, music_brainz_id) VALUES (1, 'A', 'AL', 'T1', 'old-1')`).Error,
	)
	require.NoError(
		t,
		db.Exec(`INSERT INTO track (id, artist, album, track, music_brainz_id) VALUES (2, 'A', 'AL', 'T2', 'old-2')`).Error,
	)
	require.NoError(
		t,
		db.Exec(`INSERT INTO track_album (id, track_id, album_id, mb_recording_id) VALUES (11, 1, 99, 'old-1')`).Error,
	)
	require.NoError(
		t,
		db.Exec(`INSERT INTO track_album (id, track_id, album_id, mb_recording_id) VALUES (12, 2, 99, 'old-2')`).Error,
	)

	// 1. AdminUpdateTrackFields 同步到 track_album
	_, err := AdminUpdateTrackFields(ctx, 1, map[string]any{"music_brainz_id": "new-1"})
	require.NoError(t, err)
	var ta1 TrackAlbum
	require.NoError(t, db.First(&ta1, 11).Error)
	require.Equal(t, "new-1", ta1.MusicBrainzRecordingID)

	// 2. AdminUpdateTrackAlbum 同步回 track
	_, err = AdminUpdateTrackAlbum(ctx, 12, map[string]any{"mb_recording_id": "new-2"})
	require.NoError(t, err)
	var t2 Track
	require.NoError(t, db.First(&t2, 2).Error)
	require.Equal(t, "new-2", t2.MusicBrainzID)

	// 3. AdminBatchUpdateTracks 同步到 track_album
	_, err = AdminBatchUpdateTracks(ctx, []int64{1, 2}, map[string]any{"music_brainz_id": "batch-mbid"})
	require.NoError(t, err)
	var ta2 TrackAlbum
	require.NoError(t, db.First(&ta1, 11).Error)
	require.NoError(t, db.First(&ta2, 12).Error)
	require.Equal(t, "batch-mbid", ta1.MusicBrainzRecordingID)
	require.Equal(t, "batch-mbid", ta2.MusicBrainzRecordingID)

	// 4. ClearTrackAlbumMBRecordingIDByAlbumIDTx 同时清空 track 与 track_album
	require.NoError(t, ClearTrackAlbumMBRecordingIDByAlbumID(ctx, 99))
	var t1 Track
	require.NoError(t, db.First(&t1, 1).Error)
	require.NoError(t, db.First(&t2, 2).Error)
	require.NoError(t, db.First(&ta1, 11).Error)
	require.NoError(t, db.First(&ta2, 12).Error)
	require.Equal(t, "", t1.MusicBrainzID)
	require.Equal(t, "", t2.MusicBrainzID)
	require.Equal(t, "", ta1.MusicBrainzRecordingID)
	require.Equal(t, "", ta2.MusicBrainzRecordingID)
}

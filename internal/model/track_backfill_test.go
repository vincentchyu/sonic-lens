package model

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newTrackBackfillTestDB(t *testing.T, name string) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", name)), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Exec(`
		CREATE TABLE track (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			album_subtitle TEXT DEFAULT '',
			track TEXT NOT NULL,
			play_count INTEGER DEFAULT 0,
			is_apple_music_fav BOOLEAN DEFAULT 0,
			is_last_fm_fav BOOLEAN DEFAULT 0,
			is_listenbrainz_fav BOOLEAN DEFAULT 0,
			version INTEGER DEFAULT 1,
			album_artist TEXT DEFAULT '',
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 0,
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
		CREATE TABLE library_change_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			entity_type TEXT NOT NULL,
			entity_id INTEGER NOT NULL,
			operation TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE track_insight (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER NOT NULL DEFAULT 0,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			track TEXT NOT NULL,
			lyrics_translation TEXT,
			analysis_summary TEXT,
			analysis_by_section TEXT,
			background_info TEXT,
			era_context TEXT,
			llm_provider TEXT NOT NULL DEFAULT '',
			lang_source TEXT NOT NULL DEFAULT '',
			lang_target TEXT NOT NULL DEFAULT '',
			metadata TEXT,
			like_count INTEGER NOT NULL DEFAULT 0,
			dislike_count INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			last_used_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			is_disabled BOOLEAN NOT NULL DEFAULT 0
		);
		CREATE TABLE track_lyrics (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER NOT NULL DEFAULT 0,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			track TEXT NOT NULL,
			lyrics_original TEXT,
			lyrics_source TEXT NOT NULL DEFAULT '',
			lang_code TEXT NOT NULL DEFAULT '',
			synced BOOLEAN NOT NULL DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
	`).Error)

	t.Cleanup(func() {
		sqlDB, closeErr := db.DB()
		if closeErr == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func TestTrackAfterCreateBackfillsInsightAndLyricsTrackID(t *testing.T) {
	db := newTrackBackfillTestDB(t, "track_backfill_after_create")
	ctx := t.Context()

	require.NoError(t, db.WithContext(ctx).Create(&TrackInsight{
		TrackID:           0,
		Artist:            "Nirvana",
		Album:             "Nevermind",
		Track:             "Come As You Are",
		AnalysisBySection: JSONText{"appreciate_analysis": "test"},
		LLMProvider:       "gemini:test",
	}).Error)
	require.NoError(t, db.WithContext(ctx).Create(&TrackInsight{
		TrackID:           999,
		Artist:            "Nirvana",
		Album:             "Nevermind",
		Track:             "Come As You Are",
		AnalysisBySection: JSONText{"appreciate_analysis": "test"},
		LLMProvider:       "gemini:existing",
	}).Error)
	require.NoError(t, db.WithContext(ctx).Create(&TrackInsight{
		TrackID:           0,
		Artist:            "Sting",
		Album:             "Ten Summoner's Tales",
		Track:             "Shape of My Heart",
		AnalysisBySection: JSONText{"appreciate_analysis": "test"},
		LLMProvider:       "gemini:other",
	}).Error)
	require.NoError(t, db.WithContext(ctx).Create(&TrackLyrics{
		TrackID:        0,
		Artist:         "Nirvana",
		Album:          "Nevermind",
		Track:          "Come As You Are",
		LyricsOriginal: "Come as you are",
	}).Error)

	createdTrack, err := GetOrCreateTrackByIdentityTx(
		db.WithContext(ctx),
		&Track{
			Artist:      "Nirvana",
			Album:       "Nevermind",
			Track:       "Come as You Are",
			TrackNumber: 3,
			DiscNumber:  1,
		},
	)
	require.NoError(t, err)
	require.NotNil(t, createdTrack)
	require.Positive(t, createdTrack.ID)

	var insights []TrackInsight
	require.NoError(t, db.WithContext(ctx).Select("id, track_id, llm_provider").Order("id ASC").Find(&insights).Error)
	require.Len(t, insights, 3)
	require.Equal(t, createdTrack.ID, insights[0].TrackID)
	require.Equal(t, int64(999), insights[1].TrackID)
	require.Equal(t, int64(0), insights[2].TrackID)

	var lyrics TrackLyrics
	require.NoError(t, db.WithContext(ctx).First(&lyrics).Error)
	require.Equal(t, createdTrack.ID, lyrics.TrackID)
}

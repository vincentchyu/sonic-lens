package model

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/vincentchyu/sonic-lens/config"
)

func TestGetTrackInsightByID(t *testing.T) {
	_, mock := newModelTestDB(t)
	ctx := context.Background()

	rows := sqlmock.NewRows(
		[]string{
			"id", "track_id", "artist", "album", "track", "lyrics_translation", "analysis_summary",
			"analysis_by_section", "background_info", "era_context", "llm_provider", "lang_source",
			"lang_target", "metadata", "like_count", "dislike_count", "created_at", "updated_at",
			"last_used_at", "is_disabled",
		},
	).AddRow(
		17, 90, "Pink Floyd", "The Wall", "Comfortably Numb", "译文", "总结",
		[]byte(`{"verse":"..."}`), "背景", "时代", "openai:gpt-4.1", "en",
		"zh-CN", `{"source":"test"}`, 3, 0, modelTestNow, modelTestNow, modelTestNow, false,
	)

	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `track_insight` WHERE `track_insight`.`id` = ? ORDER BY `track_insight`.`id` LIMIT ?")).
		WithArgs(int64(17), 1).
		WillReturnRows(rows)

	insight, err := GetTrackInsightByID(ctx, 17)
	require.NoError(t, err)
	require.Equal(t, int64(17), insight.ID)
	require.Equal(t, "Comfortably Numb", insight.Track)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetTrackInsightByIDPropagatesNotFound(t *testing.T) {
	_, mock := newModelTestDB(t)
	ctx := context.Background()

	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `track_insight` WHERE `track_insight`.`id` = ? ORDER BY `track_insight`.`id` LIMIT ?")).
		WithArgs(int64(18), 1).
		WillReturnRows(
			sqlmock.NewRows(
				[]string{
					"id", "track_id", "artist", "album", "track", "lyrics_translation", "analysis_summary",
					"analysis_by_section", "background_info", "era_context", "llm_provider", "lang_source",
					"lang_target", "metadata", "like_count", "dislike_count", "created_at", "updated_at",
					"last_used_at", "is_disabled",
				},
			),
		)

	_, err := GetTrackInsightByID(ctx, 18)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	require.NoError(t, mock.ExpectationsWereMet())
}

func newTrackInsightMemoryDB(t *testing.T, name string) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", name)), &gorm.Config{})
	require.NoError(t, err)

	require.NoError(
		t, db.Exec(
			`
			CREATE TABLE track_insight (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				track_id INTEGER NOT NULL DEFAULT 0,
				artist TEXT NOT NULL DEFAULT '',
				album TEXT NOT NULL DEFAULT '',
				track TEXT NOT NULL DEFAULT '',
				lyrics_translation TEXT,
				analysis_summary TEXT,
				analysis_by_section BLOB,
				background_info TEXT,
				era_context TEXT,
				llm_provider TEXT NOT NULL DEFAULT '',
				lang_source TEXT NOT NULL DEFAULT '',
				lang_target TEXT NOT NULL DEFAULT '',
				metadata TEXT,
				like_count INTEGER NOT NULL DEFAULT 0,
				dislike_count INTEGER NOT NULL DEFAULT 0,
				created_at DATETIME,
				updated_at DATETIME,
				last_used_at DATETIME,
				is_disabled INTEGER NOT NULL DEFAULT 0
			)
		`,
		).Error,
	)
	require.NoError(
		t, db.Exec(
			`
			CREATE TABLE library_change_log (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				entity_type TEXT NOT NULL,
				entity_id INTEGER NOT NULL,
				operation TEXT NOT NULL,
				created_at DATETIME
			)
		`,
		).Error,
	)
	require.NoError(
		t, db.Exec(
			`
			CREATE TABLE llm_call_logs (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				request_id TEXT,
				job_id TEXT,
				analysis_target_type TEXT,
				target_key TEXT,
				track_info TEXT
			)
		`,
		).Error,
	)

	prevConfig := *config.ConfigObj
	prevMySQL := GlobalDBForMysql
	GlobalDBForMysql = db
	t.Cleanup(
		func() {
			sqlDB, err := db.DB()
			if err == nil {
				_ = sqlDB.Close()
			}
			*config.ConfigObj = prevConfig
			GlobalDBForMysql = prevMySQL
		},
	)

	return db
}

func TestPopulateTracksHasInsight(t *testing.T) {
	db := newTrackInsightMemoryDB(t, t.Name())
	ctx := t.Context()

	require.NoError(
		t, db.Create(
			&TrackInsight{
				TrackID:    11,
				Artist:     "Pink Floyd",
				Album:      "Wish You Were Here",
				Track:      "Welcome to the Machine",
				IsDisabled: false,
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&TrackInsight{
				TrackID:    0,
				Artist:     "Pink Floyd",
				Album:      "Wish You Were Here",
				Track:      "Wish You Were Here",
				IsDisabled: false,
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&TrackInsight{
				TrackID:    13,
				Artist:     "Pink Floyd",
				Album:      "Wish You Were Here",
				Track:      "Have a Cigar",
				IsDisabled: true,
			},
		).Error,
	)

	tracks := []*Track{
		{ID: 11, Artist: "Pink Floyd", Album: "Wish You Were Here", Track: "Welcome to the Machine"},
		{ID: 12, Artist: "Pink Floyd", Album: "Wish You Were Here", Track: "Wish You Were Here"},
		{ID: 13, Artist: "Pink Floyd", Album: "Wish You Were Here", Track: "Have a Cigar"},
		{ID: 14, Artist: "Pink Floyd", Album: "Wish You Were Here", Track: "Shine On You Crazy Diamond"},
	}

	require.NoError(t, PopulateTracksHasInsight(ctx, tracks))
	require.True(t, tracks[0].HasInsight)
	require.True(t, tracks[1].HasInsight)
	require.False(t, tracks[2].HasInsight)
	require.False(t, tracks[3].HasInsight)
}

func TestTrackInsightLifecycleRecordsLibraryChanges(t *testing.T) {
	db := newTrackInsightMemoryDB(t, t.Name())
	require.NoError(
		t, db.Exec(
			`CREATE TABLE IF NOT EXISTS track (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		artist TEXT NOT NULL DEFAULT '',
		duration INTEGER DEFAULT 0,
		music_brainz_id TEXT DEFAULT '',
		merged_into_track_id INTEGER NOT NULL DEFAULT 0
	)`,
		).Error,
	)
	ctx := t.Context()

	insight := &TrackInsight{
		TrackID:           99,
		Artist:            "Pink Floyd",
		Album:             "Wish You Were Here",
		Track:             "Wish You Were Here",
		AnalysisBySection: JSONText{"verse": "test"},
		LLMProvider:       "openai:gpt-4.1",
	}
	require.NoError(t, CreateTrackInsight(ctx, insight))

	updated, err := UpdateTrackInsightDisabled(ctx, insight.ID, true)
	require.NoError(t, err)
	require.True(t, updated.IsDisabled)

	require.NoError(t, DeleteTrackInsight(ctx, uint64(insight.ID)))

	var changes []LibraryChangeLog
	require.NoError(t, db.Order("id ASC").Find(&changes).Error)
	require.Len(t, changes, 3)
	for _, change := range changes {
		require.Equal(t, LibraryEntityTrack, change.EntityType)
		require.Equal(t, int64(99), change.EntityID)
		require.Equal(t, LibraryOpUpsert, change.Operation)
	}
}

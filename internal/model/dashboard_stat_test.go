package model

import (
	"context"
	"fmt"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestGetTopArtistsFromStatReturnsRawRows(t *testing.T) {
	_, mock := newModelTestDB(t)

	topArtistRows := sqlmock.NewRows(
		[]string{"period_days", "metric_type", "artist", "metric_value", "rank", "updated_at"},
	).
		AddRow(0, "plays", "Pink Floyd", 305, 1, modelTestNow).
		AddRow(0, "plays", "Radiohead", 266, 2, modelTestNow)
	mock.ExpectQuery("SELECT .* FROM `top_artist_stat`").
		WithArgs(0, "plays", 2).
		WillReturnRows(topArtistRows)

	result, err := GetTopArtistsFromStat(context.Background(), "plays", 2)
	require.NoError(t, err)
	require.Len(t, result, 2)

	assert.Equal(t, "Pink Floyd", result[0]["artist"])
	assert.EqualValues(t, 305, result[0]["play_count"])

	assert.Equal(t, "Radiohead", result[1]["artist"])
	assert.EqualValues(t, 266, result[1]["play_count"])

	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetTopTracksByPlayCountFromStatReturnsCoverArtURL(t *testing.T) {
	_, mock := newModelTestDB(t)

	rows := sqlmock.NewRows(
		[]string{"track_id", "track", "album", "artist", "play_count", "rank", "cover_art_url", "cover_art_mime", "cover_art_object_key"},
	).
		AddRow(0, "Here Comes the Sun (2019 Mix)", "Abbey Road", "The Beatles", 4, 1, "/album/v1/originals/42f3ba944229ed8629f32bc4375f3ed5c87dcc38", "image/jpeg", "").
		AddRow(123, "你的城市", "劳动之余", "声音玩具", 3, 2, "/album/v1/originals/aac8c6e69cf34225620859e37673c249139a53f7", "image/jpeg", "v1/originals/aac8c6e69cf34225620859e37673c249139a53f7")

	mock.ExpectQuery("SELECT track_id, track, album, artist, play_count, `rank`, cover_art_url, cover_art_mime, cover_art_object_key FROM `track_rank_stat` WHERE period_type = \\? AND TRIM\\(COALESCE\\(track, ''\\)\\) <> '' ORDER BY play_count DESC, `rank` ASC LIMIT \\?").
		WithArgs("month", 2).
		WillReturnRows(rows)

	result, err := GetTopTracksByPlayCountFromStat(context.Background(), 30, 2)
	require.NoError(t, err)
	require.Len(t, result, 2)

	assert.Equal(t, "Here Comes the Sun (2019 Mix)", result[0].Track)
	assert.Equal(t, "/album/v1/originals/42f3ba944229ed8629f32bc4375f3ed5c87dcc38", result[0].CoverArtURL)
	assert.Equal(t, "image/jpeg", result[0].CoverArtMime)
	assert.Equal(t, 1, result[0].Rank)

	assert.Equal(t, "你的城市", result[1].Track)
	assert.Equal(t, "/album/v1/originals/aac8c6e69cf34225620859e37673c249139a53f7", result[1].CoverArtURL)

	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetPlayTrendFromStatByDaysUsesHalfOpenWindow(t *testing.T) {
	_, mock := newModelTestDB(t)

	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	startDateKey := today.AddDate(0, 0, -6).Format("2006-01-02")
	todayKey := today.Format("2006-01-02")
	nextDayKey := today.AddDate(0, 0, 1).Format("2006-01-02")

	dailyRows := sqlmock.NewRows([]string{"stat_date", "play_count"}).
		AddRow(todayKey, 8)
	hourlyRows := sqlmock.NewRows([]string{"stat_date", "hour", "play_count"}).
		AddRow(todayKey, 14, 5).
		AddRow(todayKey, 20, 3)

	mock.ExpectQuery(`SELECT DATE\(stat_date\) as stat_date, play_count FROM play_trend_daily_stat WHERE stat_date >= \? AND stat_date < \?`).
		WithArgs(startDateKey, nextDayKey).
		WillReturnRows(dailyRows)
	mock.ExpectQuery(`SELECT DATE\(stat_date\) as stat_date, hour, play_count FROM play_trend_hourly_stat WHERE stat_date >= \? AND stat_date < \?`).
		WithArgs(startDateKey, nextDayKey).
		WillReturnRows(hourlyRows)

	daily, hourly, err := GetPlayTrendFromStatByDays(t.Context(), 7)
	require.NoError(t, err)
	assert.Equal(t, 8, daily[todayKey])
	require.Contains(t, hourly, todayKey)
	assert.Equal(t, 5, hourly[todayKey].Hourly[14])
	assert.Equal(t, 3, hourly[todayKey].Hourly[20])

	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRefreshDashboardStatsLightRebuildsBrokenDashboardStatTable(t *testing.T) {
	dsn := fmt.Sprintf("file:dashboard_stat_rebuild_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)

	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	origDB := GlobalDBForMysql
	GlobalDBForMysql = db
	t.Cleanup(func() { GlobalDBForMysql = origDB })

	// 使用 SQLite 兼容 DDL 初始化业务表与其余快照表，刻意用旧版缺陷 DDL 创建无 id 列的 dashboard_stat
	schemaDDLs := []string{
		`CREATE TABLE track (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			album_subtitle TEXT DEFAULT '',
			track TEXT NOT NULL,
			play_count INTEGER DEFAULT 0,
			is_apple_music_fav INTEGER DEFAULT 0,
			is_last_fm_fav INTEGER DEFAULT 0,
			version INTEGER DEFAULT 1,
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
			created_at DATETIME,
			updated_at DATETIME
		)`,
		`CREATE TABLE track_play_records (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL,
			album_artist TEXT DEFAULT '',
			track TEXT NOT NULL,
			album TEXT NOT NULL,
			album_subtitle TEXT DEFAULT '',
			genre TEXT DEFAULT '',
			album_id INTEGER DEFAULT 0,
			duration INTEGER DEFAULT 0,
			play_time DATETIME,
			scrobbled INTEGER DEFAULT 0,
			music_brainz_id TEXT DEFAULT '',
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 1,
			source TEXT DEFAULT '',
			release_type TEXT DEFAULT '',
			cover_art_path TEXT DEFAULT '',
			trace_id TEXT DEFAULT '',
			root_span_id TEXT DEFAULT '',
			trace_sampled INTEGER DEFAULT 0,
			resolved_track_id INTEGER DEFAULT 0,
			resolution_status TEXT DEFAULT 'pending',
			resolution_confidence INTEGER DEFAULT 0,
			library_applied INTEGER DEFAULT 0,
			created_at DATETIME,
			updated_at DATETIME
		)`,
		`CREATE TABLE play_source_stat (
			source TEXT PRIMARY KEY,
			count INTEGER DEFAULT 0,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE track_rank_stat (
			period_type TEXT NOT NULL,
			rank INTEGER NOT NULL,
			track_id INTEGER DEFAULT 0,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			track TEXT NOT NULL,
			track_number INTEGER DEFAULT 1,
			disc_number INTEGER DEFAULT 1,
			play_count INTEGER DEFAULT 0,
			cover_art_url TEXT DEFAULT '',
			cover_art_mime TEXT DEFAULT '',
			cover_art_object_key TEXT DEFAULT '',
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (period_type, rank),
			UNIQUE (period_type, artist, album, track, disc_number, track_number)
		)`,
		`CREATE TABLE album (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			name_subtitle TEXT DEFAULT '',
			artist TEXT NOT NULL,
			cover_art_url TEXT DEFAULT '',
			cover_art_mime TEXT DEFAULT '',
			cover_art_object_key TEXT DEFAULT ''
		)`,
		`CREATE TABLE track_album (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER NOT NULL,
			album_id INTEGER NOT NULL,
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 1
		)`,
		`CREATE TABLE library_change_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			entity_type TEXT NOT NULL,
			entity_id INTEGER NOT NULL,
			operation TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE dashboard_stat (
			total_plays INTEGER DEFAULT 0,
			total_tracks INTEGER DEFAULT 0,
			total_artist INTEGER DEFAULT 0,
			total_albums INTEGER DEFAULT 0,
			updated_at DATETIME
		)`,
	}
	for _, ddl := range schemaDDLs {
		require.NoError(t, db.Exec(ddl).Error)
	}

	now := time.Date(2026, 12, 3, 19, 30, 0, 0, time.UTC)
	require.NoError(
		t,
		db.Create(&Track{
			Artist:      "Pink Floyd",
			Album:       "Wish You Were Here",
			Track:       "Shine On You Crazy Diamond",
			PlayCount:   5,
			TrackNumber: 1,
			DiscNumber:  1,
			CreatedAt:   now,
			UpdatedAt:   now,
		}).Error,
	)
	require.NoError(
		t,
		db.Create(&TrackPlayRecord{
			Artist:      "Pink Floyd",
			Album:       "Wish You Were Here",
			Track:       "Shine On You Crazy Diamond",
			PlayTime:    now,
			Source:      "Apple Music",
			TrackNumber: 1,
			DiscNumber:  1,
			CreatedAt:   now,
			UpdatedAt:   now,
		}).Error,
	)

	// 应自动捕获缺列异常、重建 dashboard_stat 并完成整套轻量统计刷新
	require.NoError(t, RefreshDashboardStatsLight(t.Context()))

	overview, err := GetDashboardOverviewFromStat(t.Context())
	require.NoError(t, err)
	assert.Equal(t, int64(1), overview.ID)
	assert.Equal(t, int64(5), overview.TotalPlays)
	assert.Equal(t, int64(1), overview.TotalTracks)
	assert.Equal(t, int64(1), overview.TotalArtist)
	assert.Equal(t, int64(1), overview.TotalAlbums)

	sources, err := GetPlayCountsBySourceFromStat(t.Context())
	require.NoError(t, err)
	assert.Equal(t, int64(1), sources["Apple Music"])
}

package model

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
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
		[]string{
			"track_id", "track", "album", "artist", "play_count", "rank", "cover_art_url", "cover_art_mime",
			"cover_art_object_key",
		},
	).
		AddRow(
			0, "Here Comes the Sun (2019 Mix)", "Abbey Road", "The Beatles", 4, 1,
			"/album/v1/originals/42f3ba944229ed8629f32bc4375f3ed5c87dcc38", "image/jpeg", "",
		).
		AddRow(
			123, "你的城市", "劳动之余", "声音玩具", 3, 2,
			"/album/v1/originals/aac8c6e69cf34225620859e37673c249139a53f7",
			"image/jpeg", "v1/originals/aac8c6e69cf34225620859e37673c249139a53f7",
		)

	mock.ExpectQuery("SELECT track_id, track, album, artist, play_count, `rank`, cover_art_url, cover_art_mime, cover_art_object_key FROM `track_rank_stat` WHERE period_type = \\? AND \\(track_id = 0 OR EXISTS \\(SELECT 1 FROM track t WHERE t.id = track_rank_stat.track_id AND t.merged_into_track_id = 0\\)\\) AND TRIM\\(COALESCE\\(track, ''\\)\\) <> '' ORDER BY play_count DESC, `rank` ASC LIMIT \\?").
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
			is_listenbrainz_fav INTEGER DEFAULT 0,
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
			merged_into_track_id INTEGER NOT NULL DEFAULT 0,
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
		db.Create(
			&Track{
				Artist:      "Pink Floyd",
				Album:       "Wish You Were Here",
				Track:       "Shine On You Crazy Diamond",
				PlayCount:   5,
				TrackNumber: 1,
				DiscNumber:  1,
				CreatedAt:   now,
				UpdatedAt:   now,
			},
		).Error,
	)
	require.NoError(
		t,
		db.Create(
			&TrackPlayRecord{
				Artist:      "Pink Floyd",
				Album:       "Wish You Were Here",
				Track:       "Shine On You Crazy Diamond",
				PlayTime:    now,
				Source:      "Apple Music",
				TrackNumber: 1,
				DiscNumber:  1,
				CreatedAt:   now,
				UpdatedAt:   now,
			},
		).Error,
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

func TestDashboardPeriodHelpersAndTrackMapping(t *testing.T) {
	assert.Equal(t, "all", normalizeTrackPeriodByDays(0))
	assert.Equal(t, "week", normalizeTrackPeriodByDays(7))
	assert.Equal(t, "month", normalizeTrackPeriodByDays(30))
	assert.Equal(t, "quarter", normalizeTrackPeriodByDays(90))
	assert.Equal(t, "year", normalizeTrackPeriodByDays(365))

	ref := time.Date(2026, 12, 13, 18, 25, 40, 0, time.Local)
	assert.Equal(t, time.Date(2026, 12, 7, 0, 0, 0, 0, time.Local), dashboardPeriodStartTime(ref, 7))
	assert.Equal(t, time.Date(2026, 11, 14, 0, 0, 0, 0, time.Local), dashboardPeriodStartTime(ref, 30))
	assert.Equal(t, time.Date(2026, 9, 15, 0, 0, 0, 0, time.Local), dashboardPeriodStartTime(ref, 90))
	assert.Equal(t, time.Date(2025, 12, 14, 0, 0, 0, 0, time.Local), dashboardPeriodStartTime(ref, 365))
}

func TestDashboardAllDimensionsPeriodConsistency(t *testing.T) {
	dsn := fmt.Sprintf("file:dashboard_all_dim_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)

	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	origDB := GlobalDBForMysql
	GlobalDBForMysql = db
	t.Cleanup(func() { GlobalDBForMysql = origDB })

	ddls := []string{
		`CREATE TABLE track (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			album_subtitle TEXT DEFAULT '',
			track TEXT NOT NULL,
			play_count INTEGER DEFAULT 0,
			is_apple_music_fav INTEGER DEFAULT 0,
			is_last_fm_fav INTEGER DEFAULT 0,
			is_listenbrainz_fav INTEGER DEFAULT 0,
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
			merged_into_track_id INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME,
			updated_at DATETIME
		)`,
		`CREATE TABLE album (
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
			created_at DATETIME,
			updated_at DATETIME
		)`,
		`CREATE TABLE track_album (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER NOT NULL,
			album_id INTEGER NOT NULL,
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 1,
			created_at DATETIME,
			updated_at DATETIME
		)`,
		`CREATE TABLE genre (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE,
			name_zh TEXT DEFAULT '',
			extra TEXT DEFAULT '',
			play_count INTEGER DEFAULT 0,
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
		`CREATE TABLE dashboard_stat (
			id INTEGER PRIMARY KEY,
			total_plays INTEGER DEFAULT 0,
			total_tracks INTEGER DEFAULT 0,
			total_artist INTEGER DEFAULT 0,
			total_albums INTEGER DEFAULT 0,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE play_source_stat (
			source TEXT PRIMARY KEY,
			count INTEGER DEFAULT 0,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE top_artist_stat (
			period_days INTEGER NOT NULL DEFAULT 0,
			metric_type TEXT NOT NULL,
			rank INTEGER NOT NULL,
			artist TEXT NOT NULL,
			metric_value INTEGER DEFAULT 0,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (period_days, metric_type, rank)
		)`,
		`CREATE TABLE top_album_stat (
			period_days INTEGER NOT NULL,
			rank INTEGER NOT NULL,
			album_id INTEGER DEFAULT 0,
			album TEXT NOT NULL,
			album_subtitle TEXT DEFAULT '',
			artist TEXT DEFAULT '',
			play_count INTEGER DEFAULT 0,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (period_days, rank)
		)`,
		`CREATE TABLE top_genre_stat (
			rank INTEGER PRIMARY KEY,
			genre_name TEXT NOT NULL UNIQUE,
			genre_name_zh TEXT DEFAULT '',
			track_genre_count INTEGER DEFAULT 0,
			genre_count INTEGER DEFAULT 0,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE play_trend_daily_stat (
			stat_date DATE PRIMARY KEY,
			play_count INTEGER DEFAULT 0,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE play_trend_hourly_stat (
			stat_date DATE NOT NULL,
			hour INTEGER NOT NULL,
			play_count INTEGER DEFAULT 0,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (stat_date, hour)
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
		`CREATE TABLE library_change_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			entity_type TEXT NOT NULL,
			entity_id INTEGER NOT NULL,
			operation TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
	}
	for _, ddl := range ddls {
		require.NoError(t, db.Exec(ddl).Error)
	}

	now := time.Now()
	todayNoon := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, now.Location())

	// 准备流派权威表
	require.NoError(t, db.Create(&Genre{Name: "Rock", NameZh: "摇滚", CreatedAt: now, UpdatedAt: now}).Error)
	require.NoError(t, db.Create(&Genre{Name: "Jazz", NameZh: "爵士", CreatedAt: now, UpdatedAt: now}).Error)

	// 准备两张同名不同艺人专辑，校验 total_albums 不会被 Distinct("album") 合并
	album1 := Album{Name: "Self Titled", Artist: "Artist A", CreatedAt: now, UpdatedAt: now}
	album2 := Album{Name: "Self Titled", Artist: "Artist B", CreatedAt: now, UpdatedAt: now}
	require.NoError(t, db.Create(&album1).Error)
	require.NoError(t, db.Create(&album2).Error)

	track1 := Track{
		Artist: "Artist A", Album: "Self Titled", Track: "Song A1", PlayCount: 3, TrackNumber: 1, DiscNumber: 1,
		Genre: "Rock", CreatedAt: now, UpdatedAt: now,
	}
	track2 := Track{
		Artist: "Artist B", Album: "Self Titled", Track: "Song B1", PlayCount: 2, TrackNumber: 1, DiscNumber: 1,
		Genre: "Jazz", CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, db.Create(&track1).Error)
	require.NoError(t, db.Create(&track2).Error)

	// 插入分布在 2天前 / 15天前 / 60天前 / 200天前 / 400天前 的播放流水
	records := []TrackPlayRecord{
		{
			Artist: "Artist A", Album: "Self Titled", Track: "Song A1", AlbumID: album1.ID, ResolvedTrackID: track1.ID,
			TrackNumber: 1, DiscNumber: 1, Genre: "Rock", Source: "Apple Music", PlayTime: todayNoon.AddDate(0, 0, -2),
			CreatedAt: now, UpdatedAt: now,
		},
		{
			Artist: "Artist A", Album: "Self Titled", Track: "Song A1", AlbumID: album1.ID, ResolvedTrackID: track1.ID,
			TrackNumber: 1, DiscNumber: 1, Genre: "Rock", Source: "Apple Music", PlayTime: todayNoon.AddDate(0, 0, -15),
			CreatedAt: now, UpdatedAt: now,
		},
		{
			Artist: "Artist B", Album: "Self Titled", Track: "Song B1", AlbumID: album2.ID, ResolvedTrackID: track2.ID,
			TrackNumber: 1, DiscNumber: 1, Genre: "Jazz", Source: "Roon", PlayTime: todayNoon.AddDate(0, 0, -60),
			CreatedAt: now, UpdatedAt: now,
		},
		{
			Artist: "Artist B", Album: "Self Titled", Track: "Song B1", AlbumID: album2.ID, ResolvedTrackID: track2.ID,
			TrackNumber: 1, DiscNumber: 1, Genre: "Jazz", Source: "Audirvana", PlayTime: todayNoon.AddDate(0, 0, -200),
			CreatedAt: now, UpdatedAt: now,
		},
		{
			Artist: "Artist A", Album: "Self Titled", Track: "Song A1", AlbumID: album1.ID, ResolvedTrackID: track1.ID,
			TrackNumber: 1, DiscNumber: 1, Genre: "Rock", Source: "Apple Music",
			PlayTime: todayNoon.AddDate(0, 0, -400), CreatedAt: now, UpdatedAt: now,
		},
	}
	for i := range records {
		require.NoError(t, db.Create(&records[i]).Error)
	}

	require.NoError(t, RefreshDashboardStats(t.Context()))

	// 1. 校验同名不同艺人专辑总数应为 2 而非 1
	overview, err := GetDashboardOverviewFromStat(t.Context())
	require.NoError(t, err)
	assert.Equal(t, int64(2), overview.TotalAlbums)

	// 2. 校验 7 / 30 / 90 / 365 天全维度聚合数量完全一致
	expectedTotals := map[int]int{
		7:   1, // 仅 -2d
		30:  2, // -2d, -15d
		90:  3, // -2d, -15d, -60d
		365: 4, // -2d, -15d, -60d, -200d（排除 -400d）
	}
	for days, expected := range expectedTotals {
		daily, _, err := GetPlayTrendFromStatByDays(t.Context(), days)
		require.NoError(t, err)
		trendSum := 0
		for _, c := range daily {
			trendSum += c
		}
		assert.Equal(t, expected, trendSum, "trend sum mismatch for days=%d", days)

		sources, err := GetPlayCountsBySourceWithDays(t.Context(), days)
		require.NoError(t, err)
		sourceSum := int64(0)
		for _, c := range sources {
			sourceSum += c
		}
		assert.Equal(t, int64(expected), sourceSum, "source sum mismatch for days=%d", days)

		albums, err := GetTopAlbumsByPlayCountFromStat(t.Context(), days, 10)
		require.NoError(t, err)
		albumSum := 0
		for _, a := range albums {
			albumSum += a.PlayCount
		}
		assert.Equal(t, expected, albumSum, "album sum mismatch for days=%d", days)

		tracks, err := GetTopTracksByPlayCountFromStat(t.Context(), days, 10)
		require.NoError(t, err)
		trackSum := 0
		for _, tr := range tracks {
			trackSum += tr.PlayCount
		}
		assert.Equal(t, expected, trackSum, "track sum mismatch for days=%d", days)

		genres, err := GetTopGenresWithDetailsByDays(t.Context(), days, 10)
		require.NoError(t, err)
		genreSum := int64(0)
		for _, g := range genres {
			genreSum += g.TrackGenreCount
		}
		assert.Equal(t, int64(expected), genreSum, "genre sum mismatch for days=%d", days)

		artists, err := GetTopArtistsByPlayCountWithDays(t.Context(), days, 10)
		require.NoError(t, err)
		artistSum := int64(0)
		for _, a := range artists {
			if v, ok := a["play_count"].(int64); ok {
				artistSum += v
			}
		}
		assert.Equal(t, int64(expected), artistSum, "artist sum mismatch for days=%d", days)
	}
}

func TestBuildAlbumListeningStatsAndGetFromDB(t *testing.T) {
	now := time.Date(2026, 12, 13, 15, 0, 0, 0, time.Local)

	// 1. 纯聚合逻辑验证（含跨年 12 个月窗口、更早历史记录、峰值月、24 小时分桶、最近 20 条上限）
	records := make([]*TrackPlayRecord, 0, 25)
	for i := range 25 {
		playTime := now.Add(time.Duration(-i) * time.Hour)
		if i == 22 {
			playTime = time.Date(2026, 10, 24, 22, 15, 0, 0, time.Local)
		}
		if i == 23 || i == 24 {
			playTime = time.Date(2025, 6, 10, 8, 30, 0, 0, time.Local) // 超出近 12 个月但计入总次数与初次相遇
		}
		records = append(
			records, &TrackPlayRecord{
				ID:       int64(100 - i),
				Artist:   "万能青年旅店",
				Track:    "大石碎胸口",
				Source:   "Apple Music",
				Duration: 420,
				PlayTime: playTime,
			},
		)
	}

	stats := buildAlbumListeningStats(42, records, now)
	require.Equal(t, int64(42), stats.AlbumID)
	require.Equal(t, 25, stats.TotalPlays)
	require.Equal(t, int64(25*420), stats.TotalDurationSeconds)
	require.NotNil(t, stats.FirstPlayedAt)
	require.NotNil(t, stats.LastPlayedAt)
	require.Equal(t, "2025-06-10", stats.FirstPlayedAt.Format("2006-01-02"))
	require.Equal(t, now.Format("2006-01-02"), stats.LastPlayedAt.Format("2006-01-02"))
	require.Len(t, stats.MonthlyCounts, 12)
	require.Equal(t, "2026-01", stats.MonthlyCounts[0].Month)
	require.Equal(t, "2026-12", stats.MonthlyCounts[11].Month)
	require.Equal(t, "2026-12", stats.PeakMonth)
	require.Equal(t, 22, stats.PeakMonthCount)
	require.Equal(t, 1, stats.MonthlyCounts[9].Count) // 2026-10
	require.Equal(t, 3, stats.HourlyCounts[8])        // i=7(08:00) + i=23,24(08:30)
	require.Len(t, stats.RecentPlays, 20)

	// 2. DB 查库验证
	db := newTrackResolutionTestDB(t, "album_listening_stats_db")
	require.NoError(
		t, db.Exec(
			`
		CREATE TABLE IF NOT EXISTS track_play_records (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT,
			album_artist TEXT,
			track TEXT,
			album TEXT,
			album_subtitle TEXT,
			genre TEXT,
			album_id INTEGER DEFAULT 0,
			duration INTEGER DEFAULT 0,
			play_time DATETIME,
			scrobbled INTEGER DEFAULT 0,
			music_brainz_id TEXT,
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 1,
			source TEXT,
			release_type TEXT,
			cover_art_path TEXT,
			trace_id TEXT,
			root_span_id TEXT,
			trace_sampled INTEGER DEFAULT 0,
			resolved_track_id INTEGER DEFAULT 0,
			resolution_status TEXT,
			resolution_confidence INTEGER DEFAULT 0,
			library_applied INTEGER DEFAULT 0,
			created_at DATETIME,
			updated_at DATETIME
		)
	`,
		).Error,
	)
	require.NoError(
		t, db.Create(
			&TrackPlayRecord{
				ID: 1, Artist: "A", Album: "Album1", Track: "T1", AlbumID: 7, Duration: 240, Source: "Apple Music",
				PlayTime: now.Add(-2 * time.Hour),
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&TrackPlayRecord{
				ID: 2, Artist: "A", Album: "Album1", Track: "T2", AlbumID: 7, Duration: 180, Source: "Roon",
				PlayTime: now.Add(-1 * time.Hour),
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&TrackPlayRecord{
				ID: 3, Artist: "B", Album: "Album2", Track: "T3", AlbumID: 8, Duration: 300, Source: "Roon",
				PlayTime: now,
			},
		).Error,
	)

	dbStats, err := GetAlbumListeningStats(t.Context(), 7)
	require.NoError(t, err)
	require.Equal(t, 2, dbStats.TotalPlays)
	require.Equal(t, int64(420), dbStats.TotalDurationSeconds)
	require.Len(t, dbStats.RecentPlays, 2)
	require.Equal(t, "T2", dbStats.RecentPlays[0].Track)
}

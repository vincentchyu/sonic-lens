package d1sync

import (
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/internal/model"
	"github.com/vincentchyu/sonic-lens/internal/testutil"
)

func newSQLiteD1Client(t *testing.T) *D1Client {
	t.Helper()
	gormDB := testutil.NewMemoryDB(t)
	sqlDB, err := gormDB.DB()
	require.NoError(t, err)

	client := &D1Client{
		db:                 sqlDB,
		maxIncrementalRows: d1DefaultMaxIncrementalRowsPerTable,
	}
	require.NoError(t, client.ensureSchema(t.Context()))
	return client
}

func TestD1ClientSyncSingleFlight(t *testing.T) {
	client := &D1Client{}

	if !client.tryBeginSync() {
		t.Fatal("expected first sync attempt to acquire the lock")
	}
	if client.tryBeginSync() {
		t.Fatal("expected second sync attempt to be rejected while running")
	}

	client.endSync()
	if !client.tryBeginSync() {
		t.Fatal("expected sync lock to be reusable after release")
	}
	client.endSync()
}

func TestSeedSyncMetadataBootstrap(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	defer db.Close()

	client := &D1Client{db: db}

	// 已有 tracks，缺失其余 3 张表
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COALESCE(GROUP_CONCAT(table_name, ','), '') FROM sync_metadata")).
		WillReturnRows(sqlmock.NewRows([]string{"existing"}).AddRow("tracks"))

	missingTables := []string{"track_play_records", "genres", "dashboard_stats"}
	for _, tableName := range missingTables {
		mock.ExpectExec(regexp.QuoteMeta("INSERT OR IGNORE INTO sync_metadata")).
			WithArgs(tableName, sqlmock.AnyArg(), 0, sqlmock.AnyArg(), sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(0, 1))
	}

	require.NoError(t, client.seedSyncMetadataBootstrap(t.Context()))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetLastSyncTimeErrorNotSwallowed(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	defer db.Close()

	client := &D1Client{db: db}
	queryRegex := regexp.QuoteMeta("SELECT COALESCE(MAX(last_sync_time), '') FROM sync_metadata WHERE table_name = ?")

	// 1. 模拟网络抖动（非可重试错误，立即返回错误，严禁吞成零时间）
	mock.ExpectQuery(queryRegex).
		WithArgs("track_play_records").
		WillReturnError(errors.New("D1 API permission error"))

	ts, err := client.getLastSyncTime(t.Context(), "track_play_records")
	require.Error(t, err)
	require.True(t, ts.IsZero())

	// 2. 模拟可重试错误先失败后恢复成功
	expectedTime := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(queryRegex).
		WithArgs("track_play_records").
		WillReturnError(errors.New("connection reset by peer"))
	mock.ExpectQuery(queryRegex).
		WithArgs("track_play_records").
		WillReturnRows(sqlmock.NewRows([]string{"last_sync_time"}).AddRow(expectedTime.Format(time.RFC3339)))

	ts, err = client.getLastSyncTime(t.Context(), "track_play_records")
	require.NoError(t, err)
	require.Equal(t, expectedTime, ts)

	// 3. 模拟 sql.ErrNoRows 与空字符串，均安全返回零时间且无错
	mock.ExpectQuery(queryRegex).
		WithArgs("tracks").
		WillReturnError(sql.ErrNoRows)
	ts, err = client.getLastSyncTime(t.Context(), "tracks")
	require.NoError(t, err)
	require.True(t, ts.IsZero())

	mock.ExpectQuery(queryRegex).
		WithArgs("tracks").
		WillReturnRows(sqlmock.NewRows([]string{"last_sync_time"}).AddRow(""))
	ts, err = client.getLastSyncTime(t.Context(), "tracks")
	require.NoError(t, err)
	require.True(t, ts.IsZero())

	require.NoError(t, mock.ExpectationsWereMet())
}

func TestResolveSyncWatermarkRejectsErrorAndMissingWatermark(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	defer db.Close()

	client := &D1Client{db: db}
	queryRegex := regexp.QuoteMeta("SELECT COALESCE(MAX(last_sync_time), '') FROM sync_metadata WHERE table_name = ?")

	// 增量模式下查询报错：严禁降级全量
	mock.ExpectQuery(queryRegex).
		WithArgs("track_play_records").
		WillReturnError(errors.New("fatal query error"))
	_, err = client.resolveSyncWatermark(t.Context(), "track_play_records", true)
	require.Error(t, err)

	// 增量模式下水位为空：严禁降级全量，返回 ErrD1SyncWatermarkMissing
	mock.ExpectQuery(queryRegex).
		WithArgs("track_play_records").
		WillReturnRows(sqlmock.NewRows([]string{"last_sync_time"}).AddRow(""))
	_, err = client.resolveSyncWatermark(t.Context(), "track_play_records", true)
	require.ErrorIs(t, err, ErrD1SyncWatermarkMissing)

	// 显式全量模式（incremental=false）：允许返回零时间且不查 sync_metadata
	ts, err := client.resolveSyncWatermark(t.Context(), "track_play_records", false)
	require.NoError(t, err)
	require.True(t, ts.IsZero())

	require.NoError(t, mock.ExpectationsWereMet())
}

func TestIncrementalRowLimitCircuitBreaker(t *testing.T) {
	client := &D1Client{maxIncrementalRows: 100}

	require.NoError(t, client.checkIncrementalLimit(t.Context(), "track_play_records", true, 100))

	err := client.checkIncrementalLimit(t.Context(), "track_play_records", true, 101)
	require.ErrorIs(t, err, ErrD1IncrementalLimitExceeded)

	// 显式全量同步不受增量熔断限制
	require.NoError(t, client.checkIncrementalLimit(t.Context(), "track_play_records", false, 15000))
}

func TestSQLiteOnConflictDoUpdateAndZeroWriteSkip(t *testing.T) {
	client := newSQLiteD1Client(t)
	ctx := t.Context()

	// 验证二次 ensureSchema 幂等且不报错
	require.NoError(t, client.ensureSchema(ctx))

	// 验证精简后索引已建立（含局部索引）
	playIdx, err := client.listTableIndexes(ctx, "track_play_records")
	require.NoError(t, err)
	require.Contains(t, playIdx, "idx_play_records_play_time")
	require.Contains(t, playIdx, "idx_play_records_unscrobbled")
	for _, dead := range d1RedundantPlayRecordIndexes {
		require.NotContains(t, playIdx, dead)
	}

	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)

	// 1. tracks ON CONFLICT DO UPDATE 与 0 写跳过验证
	track := &model.Track{
		Artist:          "Pink Floyd",
		Album:           "The Wall",
		Track:           "Comfortably Numb",
		AlbumArtist:     "Pink Floyd",
		PlayCount:       5,
		Genre:           "Progressive Rock",
		Duration:        382,
		Source:          "Apple Music",
		TrackNumber:     6,
		DiscNumber:      2,
		IsAppleMusicFav: true,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	require.NoError(t, client.upsertTracksBatch(ctx, []*model.Track{track}))
	// 相同数据重放：WHERE 过滤，受影响行数应为 0（无多余更新）
	require.NoError(t, client.upsertTracksBatch(ctx, []*model.Track{track}))
	// 修改 play_count 后应原地更新，总行数仍为 1
	track.PlayCount = 6
	track.UpdatedAt = now.Add(time.Minute)
	require.NoError(t, client.upsertTracksBatch(ctx, []*model.Track{track}))

	trackCount, err := client.queryRowInt64WithRetry(ctx, "SELECT COUNT(*) FROM tracks")
	require.NoError(t, err)
	require.Equal(t, int64(1), trackCount)
	playCount, err := client.queryRowInt64WithRetry(ctx, "SELECT play_count FROM tracks WHERE track = 'Comfortably Numb'")
	require.NoError(t, err)
	require.Equal(t, int64(6), playCount)

	// 2. track_play_records 主键 id 幂等更新验证
	rec := &model.TrackPlayRecord{
		ID:               10086,
		Artist:           "Pink Floyd",
		AlbumArtist:      "Pink Floyd",
		Album:            "The Wall",
		Track:            "Comfortably Numb",
		AlbumID:          42,
		Duration:         382,
		PlayTime:         now,
		Scrobbled:        false,
		TrackNumber:      6,
		DiscNumber:       2,
		Source:           "Apple Music",
		ResolutionStatus: "resolved",
		LibraryApplied:   true,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	require.NoError(t, client.upsertPlayRecordsBatch(ctx, []*model.TrackPlayRecord{rec}))
	// 重放不产生重复行
	require.NoError(t, client.upsertPlayRecordsBatch(ctx, []*model.TrackPlayRecord{rec}))
	// 状态变化原地更新
	rec.Scrobbled = true
	rec.UpdatedAt = now.Add(time.Minute)
	require.NoError(t, client.upsertPlayRecordsBatch(ctx, []*model.TrackPlayRecord{rec}))

	recCount, err := client.queryRowInt64WithRetry(ctx, "SELECT COUNT(*) FROM track_play_records")
	require.NoError(t, err)
	require.Equal(t, int64(1), recCount)
	scrobbledVal, err := client.queryRowInt64WithRetry(ctx, "SELECT scrobbled FROM track_play_records WHERE id = 10086")
	require.NoError(t, err)
	require.Equal(t, int64(1), scrobbledVal)

	// 3. genres 与 7 张 Dashboard 统计表 ON CONFLICT DO UPDATE 验证
	genre := &model.Genre{Name: "Progressive Rock", NameZh: "前卫摇滚", PlayCount: 100, CreatedAt: now, UpdatedAt: now}
	require.NoError(t, client.upsertGenresBatch(ctx, []*model.Genre{genre}))
	genre.PlayCount = 101
	genre.UpdatedAt = now.Add(time.Minute)
	require.NoError(t, client.upsertGenresBatch(ctx, []*model.Genre{genre}))
	genreCount, err := client.queryRowInt64WithRetry(ctx, "SELECT COUNT(*) FROM genres")
	require.NoError(t, err)
	require.Equal(t, int64(1), genreCount)

	require.NoError(t, client.upsertDashboardOverviewBatch(ctx, []*model.DashboardStat{{ID: 1, TotalPlays: 100, UpdatedAt: now}}))
	require.NoError(t, client.upsertDashboardOverviewBatch(ctx, []*model.DashboardStat{{ID: 1, TotalPlays: 105, UpdatedAt: now.Add(time.Minute)}}))
	require.NoError(t, client.upsertPlaySourceStatsBatch(ctx, []*model.PlaySourceStat{{Source: "Apple Music", Count: 10, UpdatedAt: now}}))
	require.NoError(t, client.upsertPlaySourceStatsBatch(ctx, []*model.PlaySourceStat{{Source: "Apple Music", Count: 11, UpdatedAt: now.Add(time.Minute)}}))
	require.NoError(t, client.upsertTopArtistStatsBatch(ctx, []*model.TopArtistStat{{PeriodDays: 0, MetricType: "plays", Artist: "Pink Floyd", MetricValue: 50, Rank: 1, UpdatedAt: now}}))
	require.NoError(t, client.upsertTopAlbumStatsBatch(ctx, []*model.TopAlbumStat{{PeriodDays: 0, AlbumID: 1, Album: "The Wall", Artist: "Pink Floyd", PlayCount: 30, Rank: 1, UpdatedAt: now}}))
	require.NoError(t, client.upsertTopGenreStatsBatch(ctx, []*model.TopGenreStat{{GenreName: "Rock", GenreNameZh: "摇滚", TrackGenreCount: 10, GenreCount: 5, Rank: 1, UpdatedAt: now}}))
	require.NoError(t, client.upsertPlayTrendDailyStatsBatch(ctx, []*model.PlayTrendDailyStat{{StatDate: now, PlayCount: 12, UpdatedAt: now}}))
	require.NoError(t, client.upsertPlayTrendHourlyStatsBatch(ctx, []*model.PlayTrendHourlyStat{{StatDate: now, Hour: 10, PlayCount: 3, UpdatedAt: now}}))

	// 4. 验证 cleanupStaleDashboardStatRows 仅清理有变更的表，不误删未变更的表
	require.NoError(t, client.cleanupStaleDashboardStatRows(ctx, now.Add(30*time.Second), []string{"dashboard_stat"}))
	srcCnt, err := client.queryRowInt64WithRetry(ctx, "SELECT COUNT(*) FROM play_source_stat")
	require.NoError(t, err)
	require.Equal(t, int64(1), srcCnt)
}

func TestD1DailyLimitErrorDetectionAndResetDuration(t *testing.T) {
	cfErr := errors.New("Your account has exceeded D1's free tier daily row write limit. Upgrade to a paid plan or wait until tomorrow (midnight UTC) to continue.: SQLITE_ERROR")
	require.True(t, isD1DailyLimitError(cfErr))
	require.False(t, isRetryableD1Error(cfErr))
	require.True(t, isRetryableD1Error(errors.New("unexpected EOF")))

	nowUTC := time.Date(2026, 12, 2, 13, 30, 0, 0, time.UTC)
	wait := durationUntilNextD1Reset(nowUTC)
	require.Equal(t, 10*time.Hour+35*time.Minute, wait)

	// 接近 UTC 0 点也至少等待 1 分钟
	nearMidnight := time.Date(2026, 12, 2, 23, 59, 50, 0, time.UTC)
	waitNear := durationUntilNextD1Reset(nearMidnight)
	require.Equal(t, 5*time.Minute+10*time.Second, waitNear)
}

func TestD1MaintainPruneAndDedupOnSQLite(t *testing.T) {
	client := newSQLiteD1Client(t)
	ctx := t.Context()

	// 人为制造历史遗留的死索引
	for _, idxName := range d1RedundantTracksIndexes {
		_, err := client.db.ExecContext(ctx, fmt.Sprintf("CREATE INDEX IF NOT EXISTS %s ON tracks(artist)", idxName))
		require.NoError(t, err)
	}
	for _, idxName := range d1RedundantPlayRecordIndexes {
		_, err := client.db.ExecContext(ctx, fmt.Sprintf("CREATE INDEX IF NOT EXISTS %s ON track_play_records(artist)", idxName))
		require.NoError(t, err)
	}

	// 插入 3 组重复流水（每组 2 条，共 6 条）+ 1 条唯一流水 = 7 条
	baseTime := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	for group := range 3 {
		playAt := baseTime.Add(time.Duration(group) * time.Minute).Format(time.RFC3339)
		for copyIdx := range 2 {
			_, err := client.db.ExecContext(
				ctx,
				`INSERT INTO track_play_records (artist, album, track, play_time, source, created_at, updated_at)
				 VALUES (?, ?, ?, ?, ?, ?, ?)`,
				"Pink Floyd", "Animals", fmt.Sprintf("Track-%d-%d", group, copyIdx*0), playAt, "Apple Music", playAt, playAt,
			)
			require.NoError(t, err)
		}
	}
	_, err := client.db.ExecContext(
		ctx,
		`INSERT INTO track_play_records (artist, album, track, play_time, source, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		"Radiohead", "Kid A", "Everything In Its Right Place", baseTime.Add(10*time.Minute).Format(time.RFC3339), "Apple Music", baseTime.Format(time.RFC3339), baseTime.Format(time.RFC3339),
	)
	require.NoError(t, err)

	// 1. 只读审计
	report, err := client.InspectD1Maintenance(ctx, false)
	require.NoError(t, err)
	require.Len(t, report.RedundantTracksIndexes, len(d1RedundantTracksIndexes))
	require.Len(t, report.RedundantPlayRecordIndexes, len(d1RedundantPlayRecordIndexes))
	require.Equal(t, int64(7), report.D1PlayRecordsTotal)
	require.Equal(t, int64(3), report.D1PlayRecordsDuplicateCount)

	// 2. 分批去重（batchSize=2 强制多批次删除）
	deleted, err := client.DeduplicatePlayRecords(ctx, 2, 100)
	require.NoError(t, err)
	require.Equal(t, int64(3), deleted)

	// 3. 验证去重后总行数、冗余死索引已清理、核心索引仍保留
	afterReport, err := client.InspectD1Maintenance(ctx, false)
	require.NoError(t, err)
	require.Empty(t, afterReport.RedundantTracksIndexes)
	require.Empty(t, afterReport.RedundantPlayRecordIndexes)
	require.Equal(t, int64(4), afterReport.D1PlayRecordsTotal)
	require.Equal(t, int64(0), afterReport.D1PlayRecordsDuplicateCount)

	playIdx, err := client.listTableIndexes(ctx, "track_play_records")
	require.NoError(t, err)
	require.Contains(t, playIdx, "idx_play_records_play_time")
	require.Contains(t, playIdx, "idx_play_records_unscrobbled")
}

func TestSliceIncrementalBatchByTime(t *testing.T) {
	t0 := time.Date(2026, 12, 8, 12, 38, 28, 0, time.UTC)
	t1 := t0.Add(time.Second)
	t2 := t1.Add(time.Second)
	syncStartedAt := time.Date(2026, 12, 15, 17, 0, 0, 0, time.UTC)

	getUpdatedAt := func(tr *model.Track) time.Time { return tr.UpdatedAt }

	t.Run("未超过上限时全部同步并推进到syncStartedAt", func(t *testing.T) {
		items := []*model.Track{
			{ID: 1, UpdatedAt: t0},
			{ID: 2, UpdatedAt: t1},
		}
		batch, nextWM, hasMore := sliceIncrementalBatchByTime(items, 3, syncStartedAt, getUpdatedAt)
		require.False(t, hasMore)
		require.Len(t, batch, 2)
		require.Equal(t, syncStartedAt, nextWM)
	})

	t.Run("跨秒超过上限时按安全秒边界截断且不拆散同秒记录", func(t *testing.T) {
		items := []*model.Track{
			{ID: 1, UpdatedAt: t0},
			{ID: 2, UpdatedAt: t0},
			{ID: 3, UpdatedAt: t1},
			{ID: 4, UpdatedAt: t1}, // 第4条（下标3=limit）落在 t1
		}
		batch, nextWM, hasMore := sliceIncrementalBatchByTime(items, 3, syncStartedAt, getUpdatedAt)
		require.True(t, hasMore)
		require.Len(t, batch, 2)
		require.Equal(t, int64(1), batch[0].ID)
		require.Equal(t, int64(2), batch[1].ID)
		require.Equal(t, t1, nextWM)
	})

	t.Run("恰好在秒边界截断时保留全部limit条", func(t *testing.T) {
		items := []*model.Track{
			{ID: 1, UpdatedAt: t0},
			{ID: 2, UpdatedAt: t0},
			{ID: 3, UpdatedAt: t1},
			{ID: 4, UpdatedAt: t2}, // 下标3=limit 已经进入 t2
		}
		batch, nextWM, hasMore := sliceIncrementalBatchByTime(items, 3, syncStartedAt, getUpdatedAt)
		require.True(t, hasMore)
		require.Len(t, batch, 3)
		require.Equal(t, t2, nextWM)
	})

	t.Run("单秒内条数超过上限时保留超限切片触发熔断保护", func(t *testing.T) {
		items := []*model.Track{
			{ID: 1, UpdatedAt: t0},
			{ID: 2, UpdatedAt: t0},
			{ID: 3, UpdatedAt: t0},
			{ID: 4, UpdatedAt: t0},
		}
		batch, _, hasMore := sliceIncrementalBatchByTime(items, 3, syncStartedAt, getUpdatedAt)
		require.True(t, hasMore)
		require.Len(t, batch, 4)
	})
}

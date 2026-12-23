package d1sync

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/XSAM/otelsql"
	_ "github.com/peterheb/cfd1"
	"go.opentelemetry.io/otel/attribute"
	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/config"
	coredb "github.com/vincentchyu/sonic-lens/core/db"
	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/core/telemetry"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

// D1Client D1 客户端封装
type D1Client struct {
	db                 *sql.DB
	cfg                *config.CloudflareConfig
	syncRunning        atomic.Bool
	maxIncrementalRows int
}

const (
	// D1 单条语句最多支持 100 个参数，保留余量至 84 以兼容各表字段数并提升批大小。
	d1MaxParamsPerStatement            = 84
	d1ExecMaxRetries                   = 5
	d1TrackUpsertFields                = 15
	d1PlayRecordUpsertFields           = 21
	d1TopAlbumUpsertFields             = 8
	d1DriverName                       = "cfd1"
	d1DefaultMaxIncrementalRowsPerTable = 2000
)

var (
	// ErrD1SyncAlreadyRunning 表示已有 D1 同步任务在执行。
	ErrD1SyncAlreadyRunning = errors.New("D1 sync already running")
	// ErrD1DailyLimitExceeded 表示已触达 Cloudflare D1 每日行写入限额。
	ErrD1DailyLimitExceeded = errors.New("D1 daily row write limit exceeded")
	// ErrD1SyncWatermarkMissing 表示增量同步缺少有效水位，拒绝降级为全量扫描。
	ErrD1SyncWatermarkMissing = errors.New("D1 sync watermark missing for incremental sync")
	// ErrD1IncrementalLimitExceeded 表示单轮单表增量行数超过安全熔断阈值。
	ErrD1IncrementalLimitExceeded = errors.New("D1 incremental sync row limit exceeded")

	// Worker 实际未消费的冗余死索引清单（清理后可大幅降低写入放大）。
	d1RedundantTracksIndexes = []string{
		"idx_tracks_artist",
		"idx_tracks_album",
		"idx_tracks_genre",
		"idx_tracks_source",
		"idx_tracks_genre_play_count",
	}
	d1RedundantPlayRecordIndexes = []string{
		"idx_play_records_artist",
		"idx_play_records_source",
		"idx_play_records_album_id",
		"idx_play_records_music_brainz_id",
		"idx_play_records_resolved_track_id",
		"idx_play_records_resolution_status",
		"idx_play_records_library_applied",
	}
)

func batchSizeByParams(paramsPerRow int) int {
	if paramsPerRow <= 0 {
		return 1
	}
	return max(1, d1MaxParamsPerStatement/paramsPerRow)
}

func isD1DailyLimitError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrD1DailyLimitExceeded) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "exceeded d1's free tier daily") ||
		strings.Contains(msg, "daily row write limit") ||
		(strings.Contains(msg, "d1") && strings.Contains(msg, "row write limit"))
}

func isRetryableD1Error(err error) bool {
	if err == nil || isD1DailyLimitError(err) {
		return false
	}
	msg := strings.ToLower(err.Error())
	retryableKeywords := []string{
		"unexpected eof",
		"timeout",
		"temporarily unavailable",
		"connection reset",
		"connection refused",
		"broken pipe",
		"server closed idle connection",
		"429",
		"502",
		"503",
		"504",
	}
	return slices.ContainsFunc(
		retryableKeywords, func(keyword string) bool {
			return strings.Contains(msg, keyword)
		},
	)
}

func d1OpenOptions() []otelsql.Option {
	return []otelsql.Option{
		otelsql.WithTracerProvider(telemetry.GetTracerProvider()),
		otelsql.WithMeterProvider(telemetry.GetMeterProvider()),
		otelsql.WithAttributes(
			attribute.String("db.system", "sqlite"),
			attribute.String("db.name", "cloudflare_d1"),
			attribute.String("db.operation.mode", "rest_api"),
		),
	}
}

func (c *D1Client) execWithRetry(ctx context.Context, query string, args ...any) (sql.Result, error) {
	var lastErr error
	for attempt := 1; attempt <= d1ExecMaxRetries; attempt++ {
		result, err := c.db.ExecContext(ctx, query, args...)
		if err == nil {
			return result, nil
		}
		if isD1DailyLimitError(err) {
			return nil, fmt.Errorf("%w: %w", ErrD1DailyLimitExceeded, err)
		}
		lastErr = err
		if !isRetryableD1Error(err) || attempt == d1ExecMaxRetries {
			break
		}

		backoff := time.Duration(attempt) * time.Second
		log.Warn(
			ctx, "D1 执行失败，准备重试",
			zap.Int("attempt", attempt),
			zap.Int("max_retries", d1ExecMaxRetries),
			zap.Duration("backoff", backoff),
			zap.Error(err),
		)

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(backoff):
		}
	}
	return nil, lastErr
}

// queryRowStringWithRetry 执行单列字符串查询并在遇到可重试网络异常时退避重试。
func (c *D1Client) queryRowStringWithRetry(ctx context.Context, query string, args ...any) (string, error) {
	var lastErr error
	for attempt := 1; attempt <= d1ExecMaxRetries; attempt++ {
		var value sql.NullString
		err := c.db.QueryRowContext(ctx, query, args...).Scan(&value)
		if err == nil {
			return value.String, nil
		}
		if errors.Is(err, sql.ErrNoRows) {
			return "", sql.ErrNoRows
		}
		lastErr = err
		if !isRetryableD1Error(err) || attempt == d1ExecMaxRetries {
			break
		}

		backoff := time.Duration(attempt) * time.Second
		log.Warn(
			ctx, "D1 查询失败，准备重试",
			zap.Int("attempt", attempt),
			zap.Int("max_retries", d1ExecMaxRetries),
			zap.Duration("backoff", backoff),
			zap.Error(err),
		)

		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(backoff):
		}
	}
	return "", lastErr
}

func (c *D1Client) ensureSchema(ctx context.Context) error {
	if err := c.ensureSyncMetadataSchema(ctx); err != nil {
		return err
	}
	if err := c.ensureTracksSchema(ctx); err != nil {
		return err
	}
	if err := c.ensureTrackPlayRecordsSchema(ctx); err != nil {
		return err
	}
	if err := c.ensureGenresSchema(ctx); err != nil {
		return err
	}
	if err := c.ensureDashboardOverviewSchema(ctx); err != nil {
		return err
	}
	if err := c.ensurePlaySourceStatSchema(ctx); err != nil {
		return err
	}
	if err := c.ensureTopArtistStatSchema(ctx); err != nil {
		return err
	}
	if err := c.ensureTopAlbumStatSchema(ctx); err != nil {
		return err
	}
	if err := c.ensureTopGenreStatSchema(ctx); err != nil {
		return err
	}
	if err := c.ensurePlayTrendDailyStatSchema(ctx); err != nil {
		return err
	}
	if err := c.ensurePlayTrendHourlyStatSchema(ctx); err != nil {
		return err
	}
	return nil
}

func (c *D1Client) ensureSyncMetadataSchema(ctx context.Context) error {
	exists, err := c.tableExists(ctx, "sync_metadata")
	if err != nil {
		return err
	}
	if !exists {
		if _, err := c.execWithRetry(
			ctx, `
		CREATE TABLE IF NOT EXISTS sync_metadata (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			table_name TEXT NOT NULL UNIQUE,
			last_sync_time TEXT NOT NULL,
			sync_count INTEGER DEFAULT 0,
			last_error TEXT,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)
	`,
		); err != nil {
			return fmt.Errorf("failed to ensure sync_metadata schema: %w", err)
		}
	}
	if err := c.seedSyncMetadataBootstrap(ctx); err != nil {
		return err
	}
	return nil
}

func (c *D1Client) seedSyncMetadataBootstrap(ctx context.Context) error {
	// 使用聚合查询确保永远返回 1 行，避免 cfd1 在空结果集下触发越界。
	existingCSV, err := c.queryRowStringWithRetry(
		ctx,
		"SELECT COALESCE(GROUP_CONCAT(table_name, ','), '') FROM sync_metadata",
	)
	if err != nil {
		return fmt.Errorf("failed to query existing sync_metadata: %w", err)
	}
	existing := make(map[string]struct{})
	for name := range strings.SplitSeq(existingCSV, ",") {
		trimmed := strings.TrimSpace(name)
		if trimmed != "" {
			existing[trimmed] = struct{}{}
		}
	}

	bootstrapAt := time.Now().Add(-72 * time.Hour).Format(time.RFC3339)
	now := time.Now().Format(time.RFC3339)
	tableNames := []string{"tracks", "track_play_records", "genres", "dashboard_stats"}

	for _, tableName := range tableNames {
		if _, ok := existing[tableName]; ok {
			continue
		}
		_, err := c.execWithRetry(
			ctx,
			`
			INSERT OR IGNORE INTO sync_metadata (
				table_name, last_sync_time, sync_count, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?)
		`,
			tableName, bootstrapAt, 0, now, now,
		)
		if err != nil {
			return fmt.Errorf("failed to seed sync_metadata for %s: %w", tableName, err)
		}
	}

	return nil
}

func (c *D1Client) tableExists(ctx context.Context, tableName string) (bool, error) {
	var count int
	err := c.db.QueryRowContext(
		ctx,
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?",
		tableName,
	).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (c *D1Client) tableHasColumn(ctx context.Context, tableName, columnName string) (bool, error) {
	var count int
	query := fmt.Sprintf("SELECT COUNT(*) FROM pragma_table_info('%s') WHERE name = ?", tableName)
	err := c.db.QueryRowContext(ctx, query, columnName).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// listTableIndexes 查询指定表上所有显式索引名（聚合查询保证至少返回一行）。
func (c *D1Client) listTableIndexes(ctx context.Context, tableName string) (map[string]struct{}, error) {
	csv, err := c.queryRowStringWithRetry(
		ctx,
		"SELECT COALESCE(GROUP_CONCAT(name, ','), '') FROM sqlite_master WHERE type = 'index' AND tbl_name = ? AND name NOT LIKE 'sqlite_autoindex_%'",
		tableName,
	)
	if err != nil {
		return nil, err
	}
	indexes := make(map[string]struct{})
	for name := range strings.SplitSeq(csv, ",") {
		trimmed := strings.TrimSpace(name)
		if trimmed != "" {
			indexes[trimmed] = struct{}{}
		}
	}
	return indexes, nil
}

type d1IndexSpec struct {
	name      string
	createSQL string
}

func (c *D1Client) ensureIndexesIfMissing(ctx context.Context, tableName string, specs []d1IndexSpec) error {
	existing, err := c.listTableIndexes(ctx, tableName)
	if err != nil {
		return fmt.Errorf("failed to inspect indexes for %s: %w", tableName, err)
	}
	for _, spec := range specs {
		if _, ok := existing[spec.name]; ok {
			continue
		}
		if _, err := c.execWithRetry(ctx, spec.createSQL); err != nil {
			return fmt.Errorf("failed to ensure index %s on %s: %w", spec.name, tableName, err)
		}
	}
	return nil
}

func (c *D1Client) ensureTracksSchema(ctx context.Context) error {
	exists, err := c.tableExists(ctx, "tracks")
	if err != nil {
		return err
	}
	if !exists {
		return c.createTracksTable(ctx)
	}

	hasTrackNumber, err := c.tableHasColumn(ctx, "tracks", "track_number")
	if err != nil {
		return err
	}
	hasDiscNumber, err := c.tableHasColumn(ctx, "tracks", "disc_number")
	if err != nil {
		return err
	}
	if hasTrackNumber && hasDiscNumber {
		if hasListenBrainzFav, colErr := c.tableHasColumn(ctx, "tracks", "is_listenbrainz_fav"); colErr != nil {
			return colErr
		} else if !hasListenBrainzFav {
			if _, alterErr := c.execWithRetry(
				ctx, "ALTER TABLE tracks ADD COLUMN is_listenbrainz_fav INTEGER DEFAULT 0",
			); alterErr != nil {
				return fmt.Errorf("failed to add is_listenbrainz_fav column to tracks table: %w", alterErr)
			}
		}
		return c.ensureTracksIndexes(ctx)
	}

	return c.migrateTracksTable(ctx, hasTrackNumber, hasDiscNumber)
}

func (c *D1Client) createTracksTable(ctx context.Context) error {
	if _, err := c.execWithRetry(
		ctx, `
		CREATE TABLE IF NOT EXISTS tracks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			track TEXT NOT NULL,
			album_artist TEXT,
			play_count INTEGER DEFAULT 0,
			genre TEXT,
			duration INTEGER,
			source TEXT,
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 1,
			is_apple_music_fav INTEGER DEFAULT 0,
			is_last_fm_fav INTEGER DEFAULT 0,
			is_listenbrainz_fav INTEGER DEFAULT 0,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			UNIQUE (artist, album, track, disc_number, track_number)
		)
	`,
	); err != nil {
		return fmt.Errorf("failed to create tracks table: %w", err)
	}
	return c.ensureTracksIndexes(ctx)
}

func (c *D1Client) ensureTracksIndexes(ctx context.Context) error {
	// 仅保留 Worker 查询真实消费的索引，削减写入放大。
	return c.ensureIndexesIfMissing(
		ctx, "tracks", []d1IndexSpec{
			{
				name:      "idx_tracks_play_count",
				createSQL: "CREATE INDEX IF NOT EXISTS idx_tracks_play_count ON tracks(play_count DESC)",
			},
			{
				name:      "idx_tracks_artist_track",
				createSQL: "CREATE INDEX IF NOT EXISTS idx_tracks_artist_track ON tracks(artist, track)",
			},
		},
	)
}

func (c *D1Client) migrateTracksTable(ctx context.Context, hasTrackNumber, hasDiscNumber bool) error {
	log.Info(
		ctx, "Migrating D1 tracks schema",
		zap.Bool("has_track_number", hasTrackNumber),
		zap.Bool("has_disc_number", hasDiscNumber),
	)

	if _, err := c.execWithRetry(ctx, "DROP TABLE IF EXISTS tracks_legacy_backup"); err != nil {
		return fmt.Errorf("failed to cleanup tracks backup table: %w", err)
	}
	if _, err := c.execWithRetry(ctx, "ALTER TABLE tracks RENAME TO tracks_legacy_backup"); err != nil {
		return fmt.Errorf("failed to rename tracks table: %w", err)
	}
	if err := c.createTracksTable(ctx); err != nil {
		return err
	}

	trackNumberExpr := "0"
	if hasTrackNumber {
		trackNumberExpr = "COALESCE(track_number, 0)"
	}
	discNumberExpr := "1"
	if hasDiscNumber {
		discNumberExpr = "COALESCE(NULLIF(disc_number, 0), 1)"
	}

	copySQL := fmt.Sprintf(
		`INSERT INTO tracks (
			artist, album, track, album_artist, play_count, genre, duration, source,
			track_number, disc_number, is_apple_music_fav, is_last_fm_fav, is_listenbrainz_fav, created_at, updated_at
		)
		SELECT
			artist, album, track, album_artist, COALESCE(play_count, 0), genre, duration, source,
			%s, %s, COALESCE(is_apple_music_fav, 0), COALESCE(is_last_fm_fav, 0), 0, created_at, updated_at
		FROM tracks_legacy_backup`,
		trackNumberExpr, discNumberExpr,
	)
	if _, err := c.execWithRetry(ctx, copySQL); err != nil {
		return fmt.Errorf("failed to copy tracks data into new schema: %w", err)
	}
	if _, err := c.execWithRetry(ctx, "DROP TABLE tracks_legacy_backup"); err != nil {
		return fmt.Errorf("failed to drop tracks legacy table: %w", err)
	}
	return nil
}

func (c *D1Client) ensureTrackPlayRecordsSchema(ctx context.Context) error {
	exists, err := c.tableExists(ctx, "track_play_records")
	if err != nil {
		return err
	}
	if !exists {
		return c.createTrackPlayRecordsTable(ctx)
	}

	hasTrackNumber, err := c.tableHasColumn(ctx, "track_play_records", "track_number")
	if err != nil {
		return err
	}
	hasDiscNumber, err := c.tableHasColumn(ctx, "track_play_records", "disc_number")
	if err != nil {
		return err
	}
	hasResolvedTrackID, err := c.tableHasColumn(ctx, "track_play_records", "resolved_track_id")
	if err != nil {
		return err
	}
	hasResolutionStatus, err := c.tableHasColumn(ctx, "track_play_records", "resolution_status")
	if err != nil {
		return err
	}
	hasResolutionConfidence, err := c.tableHasColumn(ctx, "track_play_records", "resolution_confidence")
	if err != nil {
		return err
	}
	hasLibraryApplied, err := c.tableHasColumn(ctx, "track_play_records", "library_applied")
	if err != nil {
		return err
	}
	hasAlbumID, err := c.tableHasColumn(ctx, "track_play_records", "album_id")
	if err != nil {
		return err
	}
	hasCoverArtPath, err := c.tableHasColumn(ctx, "track_play_records", "cover_art_path")
	if err != nil {
		return err
	}
	hasMusicBrainzID, err := c.tableHasColumn(ctx, "track_play_records", "music_brainz_id")
	if err != nil {
		return err
	}
	hasAlbumSubtitle, err := c.tableHasColumn(ctx, "track_play_records", "album_subtitle")
	if err != nil {
		return err
	}
	if hasTrackNumber && hasDiscNumber && hasResolvedTrackID && hasResolutionStatus &&
		hasResolutionConfidence && hasLibraryApplied && hasAlbumID && hasCoverArtPath && hasMusicBrainzID && hasAlbumSubtitle {
		return c.ensureTrackPlayRecordsIndexes(ctx)
	}

	return c.migrateTrackPlayRecordsTable(
		ctx,
		hasTrackNumber,
		hasDiscNumber,
		hasResolvedTrackID,
		hasResolutionStatus,
		hasResolutionConfidence,
		hasLibraryApplied,
		hasAlbumID,
		hasCoverArtPath,
		hasMusicBrainzID,
		hasAlbumSubtitle,
	)
}

func (c *D1Client) createTrackPlayRecordsTable(ctx context.Context) error {
	if err := c.createTrackPlayRecordsTableWithoutIndexes(ctx); err != nil {
		return err
	}
	return c.ensureTrackPlayRecordsIndexes(ctx)
}

func (c *D1Client) createTrackPlayRecordsTableWithoutIndexes(ctx context.Context) error {
	if _, err := c.execWithRetry(
		ctx, `
		CREATE TABLE IF NOT EXISTS track_play_records (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL,
			album_artist TEXT,
			album TEXT NOT NULL,
			album_subtitle TEXT,
			track TEXT NOT NULL,
			album_id INTEGER DEFAULT 0,
			duration INTEGER,
			play_time TEXT NOT NULL,
			scrobbled INTEGER DEFAULT 0,
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 1,
			music_brainz_id TEXT,
			source TEXT,
			cover_art_path TEXT,
			resolved_track_id INTEGER DEFAULT 0,
			resolution_status TEXT NOT NULL DEFAULT 'pending',
			resolution_confidence INTEGER DEFAULT 0,
			library_applied INTEGER DEFAULT 0,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)
	`,
	); err != nil {
		return fmt.Errorf("failed to create track_play_records table: %w", err)
	}
	return nil
}

func (c *D1Client) ensureTrackPlayRecordsIndexes(ctx context.Context) error {
	// 仅保留 Worker 真正使用的查询索引；scrobbled=0 使用局部索引，避免日常已同步记录产生额外索引写入。
	return c.ensureIndexesIfMissing(
		ctx, "track_play_records", []d1IndexSpec{
			{
				name:      "idx_play_records_play_time",
				createSQL: "CREATE INDEX IF NOT EXISTS idx_play_records_play_time ON track_play_records(play_time DESC)",
			},
			{
				name:      "idx_play_records_unscrobbled",
				createSQL: "CREATE INDEX IF NOT EXISTS idx_play_records_unscrobbled ON track_play_records(play_time DESC) WHERE scrobbled = 0",
			},
		},
	)
}

func (c *D1Client) migrateTrackPlayRecordsTable(
	ctx context.Context,
	hasTrackNumber, hasDiscNumber, hasResolvedTrackID, hasResolutionStatus,
	hasResolutionConfidence, hasLibraryApplied, hasAlbumID, hasCoverArtPath, hasMusicBrainzID, hasAlbumSubtitle bool,
) error {
	log.Info(
		ctx, "Migrating D1 track_play_records schema",
		zap.Bool("has_track_number", hasTrackNumber),
		zap.Bool("has_disc_number", hasDiscNumber),
		zap.Bool("has_resolved_track_id", hasResolvedTrackID),
		zap.Bool("has_resolution_status", hasResolutionStatus),
		zap.Bool("has_resolution_confidence", hasResolutionConfidence),
		zap.Bool("has_library_applied", hasLibraryApplied),
		zap.Bool("has_album_id", hasAlbumID),
		zap.Bool("has_cover_art_path", hasCoverArtPath),
		zap.Bool("has_music_brainz_id", hasMusicBrainzID),
		zap.Bool("has_album_subtitle", hasAlbumSubtitle),
	)

	if _, err := c.execWithRetry(ctx, "DROP TABLE IF EXISTS track_play_records_legacy_backup"); err != nil {
		return fmt.Errorf("failed to cleanup track_play_records backup table: %w", err)
	}
	if _, err := c.execWithRetry(ctx, "ALTER TABLE track_play_records RENAME TO track_play_records_legacy_backup"); err != nil {
		return fmt.Errorf("failed to rename track_play_records table: %w", err)
	}
	if err := c.createTrackPlayRecordsTable(ctx); err != nil {
		return err
	}

	trackNumberExpr := "0"
	if hasTrackNumber {
		trackNumberExpr = "COALESCE(track_number, 0)"
	}
	discNumberExpr := "1"
	if hasDiscNumber {
		discNumberExpr = "COALESCE(NULLIF(disc_number, 0), 1)"
	}
	resolvedTrackIDExpr := "0"
	if hasResolvedTrackID {
		resolvedTrackIDExpr = "COALESCE(resolved_track_id, 0)"
	}
	resolutionStatusExpr := "'pending'"
	if hasResolutionStatus {
		resolutionStatusExpr = "COALESCE(NULLIF(resolution_status, ''), 'pending')"
	}
	resolutionConfidenceExpr := "0"
	if hasResolutionConfidence {
		resolutionConfidenceExpr = "COALESCE(resolution_confidence, 0)"
	}
	libraryAppliedExpr := "0"
	if hasLibraryApplied {
		libraryAppliedExpr = "COALESCE(library_applied, 0)"
	}
	albumIDExpr := "0"
	if hasAlbumID {
		albumIDExpr = "COALESCE(album_id, 0)"
	}
	musicBrainzIDExpr := "''"
	if hasMusicBrainzID {
		musicBrainzIDExpr = "COALESCE(music_brainz_id, '')"
	}
	coverArtPathExpr := "''"
	if hasCoverArtPath {
		coverArtPathExpr = "COALESCE(cover_art_path, '')"
	}
	albumSubtitleExpr := "''"
	if hasAlbumSubtitle {
		albumSubtitleExpr = "COALESCE(album_subtitle, '')"
	}

	copySQL := fmt.Sprintf(
		`INSERT INTO track_play_records (
			artist, album_artist, album, album_subtitle, track, album_id, duration, play_time, scrobbled,
			track_number, disc_number, music_brainz_id, source, cover_art_path, resolved_track_id, resolution_status, resolution_confidence, library_applied, created_at, updated_at
		)
		SELECT
			artist, album_artist, album, %s, track, %s, duration, play_time, COALESCE(scrobbled, 0),
			%s, %s, %s, source, %s, %s, %s, %s, %s, created_at, updated_at
		FROM track_play_records_legacy_backup`,
		albumSubtitleExpr,
		albumIDExpr,
		trackNumberExpr,
		discNumberExpr,
		musicBrainzIDExpr,
		coverArtPathExpr,
		resolvedTrackIDExpr,
		resolutionStatusExpr,
		resolutionConfidenceExpr,
		libraryAppliedExpr,
	)
	if _, err := c.execWithRetry(ctx, copySQL); err != nil {
		return fmt.Errorf("failed to copy track_play_records data into new schema: %w", err)
	}
	if _, err := c.execWithRetry(ctx, "DROP TABLE track_play_records_legacy_backup"); err != nil {
		return fmt.Errorf("failed to drop track_play_records legacy table: %w", err)
	}
	return nil
}

func (c *D1Client) ensureGenresSchema(ctx context.Context) error {
	exists, err := c.tableExists(ctx, "genres")
	if err != nil {
		return err
	}
	if !exists {
		if _, err := c.execWithRetry(
			ctx, `
		CREATE TABLE IF NOT EXISTS genres (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE,
			name_zh TEXT,
			play_count INTEGER DEFAULT 0,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)
	`,
		); err != nil {
			return fmt.Errorf("failed to create genres table: %w", err)
		}
	}
	return c.ensureIndexesIfMissing(
		ctx, "genres", []d1IndexSpec{
			{
				name:      "idx_genres_play_count",
				createSQL: "CREATE INDEX IF NOT EXISTS idx_genres_play_count ON genres(play_count DESC)",
			},
		},
	)
}

func (c *D1Client) ensureDashboardOverviewSchema(ctx context.Context) error {
	exists, err := c.tableExists(ctx, "dashboard_stat")
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	if _, err := c.execWithRetry(
		ctx, `
		CREATE TABLE IF NOT EXISTS dashboard_stat (
			id INTEGER PRIMARY KEY,
			total_plays INTEGER DEFAULT 0,
			total_tracks INTEGER DEFAULT 0,
			total_artist INTEGER DEFAULT 0,
			total_albums INTEGER DEFAULT 0,
			updated_at TEXT NOT NULL
		)
	`,
	); err != nil {
		return fmt.Errorf("failed to create dashboard_stat table: %w", err)
	}
	return nil
}

func (c *D1Client) ensurePlaySourceStatSchema(ctx context.Context) error {
	exists, err := c.tableExists(ctx, "play_source_stat")
	if err != nil {
		return err
	}
	if !exists {
		if _, err := c.execWithRetry(
			ctx, `
		CREATE TABLE IF NOT EXISTS play_source_stat (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			source TEXT NOT NULL UNIQUE,
			count INTEGER DEFAULT 0,
			updated_at TEXT NOT NULL
		)
	`,
		); err != nil {
			return fmt.Errorf("failed to create play_source_stat table: %w", err)
		}
	}
	return c.ensureIndexesIfMissing(
		ctx, "play_source_stat", []d1IndexSpec{
			{
				name:      "idx_play_source_stat_count",
				createSQL: "CREATE INDEX IF NOT EXISTS idx_play_source_stat_count ON play_source_stat(count DESC)",
			},
		},
	)
}

func (c *D1Client) ensureTopArtistStatSchema(ctx context.Context) error {
	exists, err := c.tableExists(ctx, "top_artist_stat")
	if err != nil {
		return err
	}
	if !exists {
		if _, err := c.execWithRetry(
			ctx, `
		CREATE TABLE IF NOT EXISTS top_artist_stat (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			period_days INTEGER NOT NULL DEFAULT 0,
			metric_type TEXT NOT NULL,
			artist TEXT NOT NULL,
			metric_value INTEGER DEFAULT 0,
			rank INTEGER NOT NULL,
			updated_at TEXT NOT NULL,
			UNIQUE (period_days, metric_type, artist)
		)
	`,
		); err != nil {
			return fmt.Errorf("failed to create top_artist_stat table: %w", err)
		}
	}
	return c.ensureIndexesIfMissing(
		ctx, "top_artist_stat", []d1IndexSpec{
			{
				name:      "idx_top_artist_period_metric_rank",
				createSQL: "CREATE INDEX IF NOT EXISTS idx_top_artist_period_metric_rank ON top_artist_stat(period_days, metric_type, rank)",
			},
		},
	)
}

func (c *D1Client) ensureTopAlbumStatSchema(ctx context.Context) error {
	exists, err := c.tableExists(ctx, "top_album_stat")
	if err != nil {
		return err
	}
	if !exists {
		if _, err := c.execWithRetry(
			ctx, `
		CREATE TABLE IF NOT EXISTS top_album_stat (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			period_days INTEGER NOT NULL,
			album_id INTEGER DEFAULT 0,
			album TEXT NOT NULL,
			album_subtitle TEXT,
			artist TEXT DEFAULT '',
			play_count INTEGER DEFAULT 0,
			rank INTEGER NOT NULL,
			updated_at TEXT NOT NULL,
			UNIQUE (period_days, album, artist)
		)
	`,
		); err != nil {
			return fmt.Errorf("failed to create top_album_stat table: %w", err)
		}
	}

	hasAlbumID, err := c.tableHasColumn(ctx, "top_album_stat", "album_id")
	if err != nil {
		return err
	}
	if !hasAlbumID {
		if _, err := c.execWithRetry(ctx, "ALTER TABLE top_album_stat ADD COLUMN album_id INTEGER DEFAULT 0"); err != nil {
			return fmt.Errorf("failed to add album_id column to top_album_stat: %w", err)
		}
	}
	hasAlbumSubtitle, err := c.tableHasColumn(ctx, "top_album_stat", "album_subtitle")
	if err != nil {
		return err
	}
	if !hasAlbumSubtitle {
		if _, err := c.execWithRetry(ctx, "ALTER TABLE top_album_stat ADD COLUMN album_subtitle TEXT"); err != nil {
			return fmt.Errorf("failed to add album_subtitle column to top_album_stat: %w", err)
		}
	}

	return c.ensureIndexesIfMissing(
		ctx, "top_album_stat", []d1IndexSpec{
			{
				name:      "idx_top_album_period_rank",
				createSQL: "CREATE INDEX IF NOT EXISTS idx_top_album_period_rank ON top_album_stat(period_days, rank)",
			},
		},
	)
}

func (c *D1Client) ensureTopGenreStatSchema(ctx context.Context) error {
	exists, err := c.tableExists(ctx, "top_genre_stat")
	if err != nil {
		return err
	}
	if !exists {
		if _, err := c.execWithRetry(
			ctx, `
		CREATE TABLE IF NOT EXISTS top_genre_stat (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			genre_name TEXT NOT NULL UNIQUE,
			genre_name_zh TEXT DEFAULT '',
			track_genre_count INTEGER DEFAULT 0,
			genre_count INTEGER DEFAULT 0,
			rank INTEGER NOT NULL,
			updated_at TEXT NOT NULL
		)
	`,
		); err != nil {
			return fmt.Errorf("failed to create top_genre_stat table: %w", err)
		}
	}
	return c.ensureIndexesIfMissing(
		ctx, "top_genre_stat", []d1IndexSpec{
			{
				name:      "idx_top_genre_rank",
				createSQL: "CREATE INDEX IF NOT EXISTS idx_top_genre_rank ON top_genre_stat(rank)",
			},
		},
	)
}

func (c *D1Client) ensurePlayTrendDailyStatSchema(ctx context.Context) error {
	exists, err := c.tableExists(ctx, "play_trend_daily_stat")
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	if _, err := c.execWithRetry(
		ctx, `
		CREATE TABLE IF NOT EXISTS play_trend_daily_stat (
			stat_date TEXT PRIMARY KEY,
			play_count INTEGER DEFAULT 0,
			updated_at TEXT NOT NULL
		)
	`,
	); err != nil {
		return fmt.Errorf("failed to create play_trend_daily_stat table: %w", err)
	}
	return nil
}

func (c *D1Client) ensurePlayTrendHourlyStatSchema(ctx context.Context) error {
	exists, err := c.tableExists(ctx, "play_trend_hourly_stat")
	if err != nil {
		return err
	}
	if !exists {
		if _, err := c.execWithRetry(
			ctx, `
		CREATE TABLE IF NOT EXISTS play_trend_hourly_stat (
			stat_date TEXT NOT NULL,
			hour INTEGER NOT NULL,
			play_count INTEGER DEFAULT 0,
			updated_at TEXT NOT NULL,
			PRIMARY KEY (stat_date, hour)
		)
	`,
		); err != nil {
			return fmt.Errorf("failed to create play_trend_hourly_stat table: %w", err)
		}
	}
	return c.ensureIndexesIfMissing(
		ctx, "play_trend_hourly_stat", []d1IndexSpec{
			{
				name:      "idx_play_trend_hourly_date",
				createSQL: "CREATE INDEX IF NOT EXISTS idx_play_trend_hourly_date ON play_trend_hourly_stat(stat_date)",
			},
		},
	)
}

func openD1Connection(cfg *config.CloudflareConfig) (*sql.DB, error) {
	if cfg == nil {
		return nil, fmt.Errorf("cloudflare config is nil")
	}
	if cfg.AccountID == "" || cfg.APIToken == "" || cfg.D1DatabaseID == "" {
		return nil, fmt.Errorf("cloudflare D1 config incomplete")
	}
	dsn := fmt.Sprintf("d1://%s:%s@%s", cfg.AccountID, cfg.APIToken, cfg.D1DatabaseID)

	db, err := otelsql.Open(d1DriverName, dsn, d1OpenOptions()...)
	if err != nil {
		return nil, fmt.Errorf("failed to open D1 connection: %w", err)
	}
	if config.ConfigObj.Telemetry.DBStatsMetricsEnabled {
		if err := coredb.RegisterDBStatsMetrics(db, "sqlite"); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("failed to register D1 db stats metrics: %w", err)
		}
	}

	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("failed to ping D1 database: %w", err)
	}
	return db, nil
}

// NewD1Client 创建 D1 客户端并确保表结构与索引就绪。
func NewD1Client(cfg *config.CloudflareConfig) (*D1Client, error) {
	db, err := openD1Connection(cfg)
	if err != nil {
		return nil, err
	}

	client := &D1Client{
		db:                 db,
		cfg:                cfg,
		maxIncrementalRows: d1DefaultMaxIncrementalRowsPerTable,
	}

	if err := client.ensureSchema(context.Background()); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("failed to ensure D1 schema: %w", err)
	}

	return client, nil
}

// NewD1ClientReadOnly 创建仅用于只读审计的 D1 客户端（不执行任何 DDL 或引导写入）。
func NewD1ClientReadOnly(cfg *config.CloudflareConfig) (*D1Client, error) {
	db, err := openD1Connection(cfg)
	if err != nil {
		return nil, err
	}
	return &D1Client{
		db:                 db,
		cfg:                cfg,
		maxIncrementalRows: d1DefaultMaxIncrementalRowsPerTable,
	}, nil
}

// Close 关闭 D1 连接
func (c *D1Client) Close() error {
	if c.db != nil {
		return c.db.Close()
	}
	return nil
}

func (c *D1Client) incrementalRowLimit() int {
	if c.maxIncrementalRows > 0 {
		return c.maxIncrementalRows
	}
	return d1DefaultMaxIncrementalRowsPerTable
}

// resolveSyncWatermark 解析同步水位；增量模式下严禁因网络异常或缺少水位而降级为全量扫描。
func (c *D1Client) resolveSyncWatermark(ctx context.Context, tableName string, incremental bool) (time.Time, error) {
	if !incremental {
		return time.Time{}, nil
	}

	lastSyncTime, err := c.getLastSyncTime(ctx, tableName)
	if err != nil {
		return time.Time{}, fmt.Errorf("failed to resolve watermark for %s: %w", tableName, err)
	}
	if lastSyncTime.IsZero() {
		return time.Time{}, fmt.Errorf("%w: table=%s", ErrD1SyncWatermarkMissing, tableName)
	}
	return lastSyncTime, nil
}

// checkIncrementalLimit 校验单次增量同步行数，防止异常拉全表打爆 D1 每日限额。
func (c *D1Client) checkIncrementalLimit(ctx context.Context, tableName string, incremental bool, count int) error {
	if !incremental {
		return nil
	}
	limit := c.incrementalRowLimit()
	if count > limit {
		log.Error(
			ctx, "D1 单次增量同步行数超过安全熔断阈值，已中止写入",
			zap.String("table", tableName),
			zap.Int("count", count),
			zap.Int("limit", limit),
		)
		return fmt.Errorf("%w: table=%s count=%d limit=%d", ErrD1IncrementalLimitExceeded, tableName, count, limit)
	}
	return nil
}

// sliceIncrementalBatchByTime 在增量拉取超出单批上限时按时间边界安全截断，确保同秒记录不被拆散且水位线可逐步推进。
func sliceIncrementalBatchByTime[T any](
	items []*T,
	limit int,
	syncStartedAt time.Time,
	getUpdatedAt func(*T) time.Time,
) (batch []*T, nextWatermark time.Time, hasMore bool) {
	if limit <= 0 || len(items) <= limit {
		return items, syncStartedAt, false
	}

	overflowTS := getUpdatedAt(items[limit])
	cutLen := 0
	for i := limit - 1; i >= 0; i-- {
		if getUpdatedAt(items[i]).Before(overflowTS) {
			cutLen = i + 1
			break
		}
	}
	// 单秒内更新条数已超过单批上限，保留超限切片交由 checkIncrementalLimit 触发熔断保护。
	if cutLen == 0 {
		return items, syncStartedAt, true
	}

	return items[:cutLen], getUpdatedAt(items[cutLen]), true
}

// SyncTracks 同步曲目数据到 D1
func (c *D1Client) SyncTracks(ctx context.Context, incremental bool) error {
	log.Info(ctx, "Starting D1 tracks sync", zap.Bool("incremental", incremental))
	syncStartedAt := time.Now()

	lastSyncTime, err := c.resolveSyncWatermark(ctx, "tracks", incremental)
	if err != nil {
		return err
	}

	// 从本地数据库获取曲目数据（增量模式多拉 1 条用于判断是否需要按时间边界分批推进）
	tracks, err := c.getTracksFromLocal(ctx, incremental, lastSyncTime)
	if err != nil {
		return fmt.Errorf("failed to get tracks from local db: %w", err)
	}

	if len(tracks) == 0 {
		log.Info(ctx, "No tracks to sync")
		return nil
	}
	nextWatermark := syncStartedAt
	hasMore := false
	if incremental {
		tracks, nextWatermark, hasMore = sliceIncrementalBatchByTime(
			tracks, c.incrementalRowLimit(), syncStartedAt, func(t *model.Track) time.Time { return t.UpdatedAt },
		)
	}
	if err := c.checkIncrementalLimit(ctx, "tracks", incremental, len(tracks)); err != nil {
		return err
	}

	log.Info(ctx, "Got tracks from local db", zap.Int("count", len(tracks)), zap.Bool("has_more", hasMore))

	// 批量同步到 D1
	if err := c.batchUpsertTracks(ctx, tracks); err != nil {
		return fmt.Errorf("failed to batch upsert tracks: %w", err)
	}

	// 更新同步元数据水位为本批推进水位（全部追平则为本轮开始时间，截断则停在下一批首条时间戳）
	if err := c.updateSyncMetadataAt(ctx, "tracks", len(tracks), nextWatermark); err != nil {
		log.Warn(ctx, "Failed to update sync metadata", zap.Error(err))
		if isD1DailyLimitError(err) {
			return err
		}
	}

	log.Info(
		ctx, "D1 tracks sync completed",
		zap.Int("synced_count", len(tracks)),
		zap.Bool("has_more", hasMore),
		zap.Time("next_watermark", nextWatermark),
	)
	return nil
}

// getTracksFromLocal 从本地数据库获取曲目数据
func (c *D1Client) getTracksFromLocal(ctx context.Context, incremental bool, lastSyncTime time.Time) (
	[]*model.Track, error,
) {
	if incremental {
		// 增量同步:仅获取自上次同步后更新的记录（多取 1 条判断是否有后续批次）
		log.Info(ctx, "Performing incremental sync", zap.Time("last_sync_time", lastSyncTime))
		return model.GetTracksUpdatedSinceLimited(ctx, lastSyncTime, c.incrementalRowLimit()+1)
	}

	// 全量同步:获取所有记录
	log.Info(ctx, "Performing full sync")
	return model.GetAllTrackPlayCounts(ctx)
}

// batchUpsertTracks 批量插入或更新曲目数据
func (c *D1Client) batchUpsertTracks(ctx context.Context, tracks []*model.Track) error {
	// 14 params per row -> floor(84/14)=6
	batchSize := batchSizeByParams(d1TrackUpsertFields)
	totalBatches := (len(tracks) + batchSize - 1) / batchSize

	for i := 0; i < len(tracks); i += batchSize {
		end := min(i+batchSize, len(tracks))
		batch := tracks[i:end]
		currentBatch := (i / batchSize) + 1

		log.Info(
			ctx, "Syncing batch",
			zap.Int("batch", currentBatch),
			zap.Int("total_batches", totalBatches),
			zap.Int("batch_size", len(batch)),
		)

		if err := c.upsertTracksBatch(ctx, batch); err != nil {
			return fmt.Errorf("failed to upsert batch %d: %w", currentBatch, err)
		}
	}

	return nil
}

// upsertTracksBatch 插入或更新一批曲目
func (c *D1Client) upsertTracksBatch(ctx context.Context, tracks []*model.Track) error {
	if len(tracks) == 0 {
		return nil
	}

	const numFields = d1TrackUpsertFields
	placeholders := make([]string, len(tracks))
	args := make([]any, 0, len(tracks)*numFields)

	for i, track := range tracks {
		placeholders[i] = "(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)"
		args = append(
			args,
			track.Artist,
			track.Album,
			track.Track,
			track.AlbumArtist,
			track.PlayCount,
			track.Genre,
			track.Duration,
			track.Source,
			track.TrackNumber,
			track.DiscNumber,
			boolToInt(track.IsAppleMusicFav),
			boolToInt(track.IsLastFmFav),
			boolToInt(track.IsListenBrainzFav),
			track.CreatedAt.Format(time.RFC3339),
			track.UpdatedAt.Format(time.RFC3339),
		)
	}

	query := fmt.Sprintf(
		`
		INSERT INTO tracks (
			artist, album, track, album_artist, play_count, genre, duration, source, track_number, disc_number,
			is_apple_music_fav, is_last_fm_fav, is_listenbrainz_fav, created_at, updated_at
		) VALUES %s
		ON CONFLICT(artist, album, track, disc_number, track_number) DO UPDATE SET
			album_artist = excluded.album_artist,
			play_count = excluded.play_count,
			genre = excluded.genre,
			duration = excluded.duration,
			source = excluded.source,
			is_apple_music_fav = excluded.is_apple_music_fav,
			is_last_fm_fav = excluded.is_last_fm_fav,
			is_listenbrainz_fav = excluded.is_listenbrainz_fav,
			updated_at = excluded.updated_at
		WHERE tracks.album_artist IS NOT excluded.album_artist
			OR tracks.play_count IS NOT excluded.play_count
			OR tracks.genre IS NOT excluded.genre
			OR tracks.duration IS NOT excluded.duration
			OR tracks.source IS NOT excluded.source
			OR tracks.is_apple_music_fav IS NOT excluded.is_apple_music_fav
			OR tracks.is_last_fm_fav IS NOT excluded.is_last_fm_fav
			OR tracks.is_listenbrainz_fav IS NOT excluded.is_listenbrainz_fav
			OR tracks.updated_at IS NOT excluded.updated_at
	`, strings.Join(placeholders, ", "),
	)

	if _, err := c.execWithRetry(ctx, query, args...); err != nil {
		return fmt.Errorf("failed to batch upsert tracks: %w", err)
	}

	return nil
}

// SyncPlayRecords 同步播放记录到 D1
func (c *D1Client) SyncPlayRecords(ctx context.Context, incremental bool) error {
	log.Info(ctx, "Starting D1 play records sync", zap.Bool("incremental", incremental))
	syncStartedAt := time.Now()

	lastSyncTime, err := c.resolveSyncWatermark(ctx, "track_play_records", incremental)
	if err != nil {
		return err
	}

	records, err := c.getPlayRecordsFromLocal(ctx, incremental, lastSyncTime)
	if err != nil {
		return fmt.Errorf("failed to get play records from local db: %w", err)
	}

	if len(records) == 0 {
		log.Info(ctx, "No play records to sync")
		return nil
	}
	nextWatermark := syncStartedAt
	hasMore := false
	if incremental {
		records, nextWatermark, hasMore = sliceIncrementalBatchByTime(
			records, c.incrementalRowLimit(), syncStartedAt, func(r *model.TrackPlayRecord) time.Time { return r.UpdatedAt },
		)
	}
	if err := c.checkIncrementalLimit(ctx, "track_play_records", incremental, len(records)); err != nil {
		return err
	}

	log.Info(ctx, "Got play records from local db", zap.Int("count", len(records)), zap.Bool("has_more", hasMore))

	if err := c.batchUpsertPlayRecords(ctx, records); err != nil {
		return fmt.Errorf("failed to batch upsert play records: %w", err)
	}

	if err := c.updateSyncMetadataAt(ctx, "track_play_records", len(records), nextWatermark); err != nil {
		log.Warn(ctx, "Failed to update sync metadata", zap.Error(err))
		if isD1DailyLimitError(err) {
			return err
		}
	}

	log.Info(
		ctx, "D1 play records sync completed",
		zap.Int("synced_count", len(records)),
		zap.Bool("has_more", hasMore),
		zap.Time("next_watermark", nextWatermark),
	)
	return nil
}

func (c *D1Client) getPlayRecordsFromLocal(ctx context.Context, incremental bool, lastSyncTime time.Time) (
	[]*model.TrackPlayRecord, error,
) {
	if incremental {
		log.Info(ctx, "Performing incremental sync for play records", zap.Time("last_sync_time", lastSyncTime))
		return model.GetPlayRecordsUpdatedSinceLimited(ctx, lastSyncTime, c.incrementalRowLimit()+1)
	}
	log.Info(ctx, "Performing full sync for play records")
	return model.GetPlayRecordsUpdatedSince(ctx, time.Time{})
}

func (c *D1Client) batchUpsertPlayRecords(ctx context.Context, records []*model.TrackPlayRecord) error {
	// 21 params per row -> floor(84/21)=4
	batchSize := batchSizeByParams(d1PlayRecordUpsertFields)
	totalBatches := (len(records) + batchSize - 1) / batchSize

	for i := 0; i < len(records); i += batchSize {
		end := min(i+batchSize, len(records))
		batch := records[i:end]
		currentBatch := (i / batchSize) + 1

		log.Info(
			ctx, "Syncing play records batch",
			zap.Int("batch", currentBatch),
			zap.Int("total_batches", totalBatches),
			zap.Int("batch_size", len(batch)),
		)

		if err := c.upsertPlayRecordsBatch(ctx, batch); err != nil {
			return fmt.Errorf("failed to upsert play records batch %d: %w", currentBatch, err)
		}
	}
	return nil
}

func (c *D1Client) upsertPlayRecordsBatch(ctx context.Context, records []*model.TrackPlayRecord) error {
	if len(records) == 0 {
		return nil
	}

	const numFields = d1PlayRecordUpsertFields
	placeholders := make([]string, len(records))
	args := make([]any, 0, len(records)*numFields)

	for i, record := range records {
		placeholders[i] = "(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)"
		args = append(
			args,
			record.ID,
			record.Artist,
			record.AlbumArtist,
			record.Album,
			record.AlbumSubtitle,
			record.Track,
			record.AlbumID,
			record.Duration,
			record.PlayTime.Format(time.RFC3339),
			boolToInt(record.Scrobbled),
			record.TrackNumber,
			record.DiscNumber,
			record.MusicBrainzID,
			record.Source,
			record.CoverArtPath,
			record.ResolvedTrackID,
			record.ResolutionStatus,
			record.ResolutionConfidence,
			boolToInt(record.LibraryApplied),
			record.CreatedAt.Format(time.RFC3339),
			record.UpdatedAt.Format(time.RFC3339),
		)
	}

	query := fmt.Sprintf(
		`
		INSERT INTO track_play_records (
			id, artist, album_artist, album, album_subtitle, track, album_id, duration, play_time, scrobbled, track_number, disc_number, music_brainz_id, source, cover_art_path, resolved_track_id, resolution_status, resolution_confidence, library_applied, created_at, updated_at
		) VALUES %s
		ON CONFLICT(id) DO UPDATE SET
			artist = excluded.artist,
			album_artist = excluded.album_artist,
			album = excluded.album,
			album_subtitle = excluded.album_subtitle,
			track = excluded.track,
			album_id = excluded.album_id,
			duration = excluded.duration,
			play_time = excluded.play_time,
			scrobbled = excluded.scrobbled,
			track_number = excluded.track_number,
			disc_number = excluded.disc_number,
			music_brainz_id = excluded.music_brainz_id,
			source = excluded.source,
			cover_art_path = excluded.cover_art_path,
			resolved_track_id = excluded.resolved_track_id,
			resolution_status = excluded.resolution_status,
			resolution_confidence = excluded.resolution_confidence,
			library_applied = excluded.library_applied,
			updated_at = excluded.updated_at
		WHERE track_play_records.artist IS NOT excluded.artist
			OR track_play_records.album_artist IS NOT excluded.album_artist
			OR track_play_records.album IS NOT excluded.album
			OR track_play_records.album_subtitle IS NOT excluded.album_subtitle
			OR track_play_records.track IS NOT excluded.track
			OR track_play_records.album_id IS NOT excluded.album_id
			OR track_play_records.duration IS NOT excluded.duration
			OR track_play_records.play_time IS NOT excluded.play_time
			OR track_play_records.scrobbled IS NOT excluded.scrobbled
			OR track_play_records.track_number IS NOT excluded.track_number
			OR track_play_records.disc_number IS NOT excluded.disc_number
			OR track_play_records.music_brainz_id IS NOT excluded.music_brainz_id
			OR track_play_records.source IS NOT excluded.source
			OR track_play_records.cover_art_path IS NOT excluded.cover_art_path
			OR track_play_records.resolved_track_id IS NOT excluded.resolved_track_id
			OR track_play_records.resolution_status IS NOT excluded.resolution_status
			OR track_play_records.resolution_confidence IS NOT excluded.resolution_confidence
			OR track_play_records.library_applied IS NOT excluded.library_applied
			OR track_play_records.updated_at IS NOT excluded.updated_at
	`, strings.Join(placeholders, ", "),
	)

	if _, err := c.execWithRetry(ctx, query, args...); err != nil {
		return fmt.Errorf("failed to batch upsert play records: %w", err)
	}
	return nil
}

// SyncGenres 同步流派数据到 D1
func (c *D1Client) SyncGenres(ctx context.Context, incremental bool) error {
	log.Info(ctx, "Starting D1 genres sync", zap.Bool("incremental", incremental))
	syncStartedAt := time.Now()

	lastSyncTime, err := c.resolveSyncWatermark(ctx, "genres", incremental)
	if err != nil {
		return err
	}

	genres, err := c.getGenresFromLocal(ctx, incremental, lastSyncTime)
	if err != nil {
		return fmt.Errorf("failed to get genres from local db: %w", err)
	}

	if len(genres) == 0 {
		log.Info(ctx, "No genres to sync")
		return nil
	}
	nextWatermark := syncStartedAt
	hasMore := false
	if incremental {
		genres, nextWatermark, hasMore = sliceIncrementalBatchByTime(
			genres, c.incrementalRowLimit(), syncStartedAt, func(g *model.Genre) time.Time { return g.UpdatedAt },
		)
	}
	if err := c.checkIncrementalLimit(ctx, "genres", incremental, len(genres)); err != nil {
		return err
	}

	log.Info(ctx, "Got genres from local db", zap.Int("count", len(genres)), zap.Bool("has_more", hasMore))

	if err := c.batchUpsertGenres(ctx, genres); err != nil {
		return fmt.Errorf("failed to batch upsert genres: %w", err)
	}

	if err := c.updateSyncMetadataAt(ctx, "genres", len(genres), nextWatermark); err != nil {
		log.Warn(ctx, "Failed to update sync metadata", zap.Error(err))
		if isD1DailyLimitError(err) {
			return err
		}
	}

	log.Info(
		ctx, "D1 genres sync completed",
		zap.Int("synced_count", len(genres)),
		zap.Bool("has_more", hasMore),
		zap.Time("next_watermark", nextWatermark),
	)
	return nil
}

// SyncDashboardStats 同步 dashboard 统计表到 D1
func (c *D1Client) SyncDashboardStats(ctx context.Context, incremental bool) error {
	log.Info(ctx, "Starting D1 dashboard stats sync", zap.Bool("incremental", incremental))
	syncStartedAt := time.Now()

	lastSyncTime, err := c.resolveSyncWatermark(ctx, "dashboard_stats", incremental)
	if err != nil {
		return err
	}

	overviewRows, err := model.GetDashboardStatsUpdatedSince(ctx, lastSyncTime)
	if err != nil {
		return fmt.Errorf("failed to get dashboard_stat from local db: %w", err)
	}
	sourceRows, err := model.GetPlaySourceStatsUpdatedSince(ctx, lastSyncTime)
	if err != nil {
		return fmt.Errorf("failed to get play_source_stat from local db: %w", err)
	}
	artistRows, err := model.GetTopArtistStatsUpdatedSince(ctx, lastSyncTime)
	if err != nil {
		return fmt.Errorf("failed to get top_artist_stat from local db: %w", err)
	}
	albumRows, err := model.GetTopAlbumStatsUpdatedSince(ctx, lastSyncTime)
	if err != nil {
		return fmt.Errorf("failed to get top_album_stat from local db: %w", err)
	}
	genreRows, err := model.GetTopGenreStatsUpdatedSince(ctx, lastSyncTime)
	if err != nil {
		return fmt.Errorf("failed to get top_genre_stat from local db: %w", err)
	}
	trendDailyRows, err := model.GetPlayTrendDailyStatsUpdatedSince(ctx, lastSyncTime)
	if err != nil {
		return fmt.Errorf("failed to get play_trend_daily_stat from local db: %w", err)
	}
	trendHourlyRows, err := model.GetPlayTrendHourlyStatsUpdatedSince(ctx, lastSyncTime)
	if err != nil {
		return fmt.Errorf("failed to get play_trend_hourly_stat from local db: %w", err)
	}

	totalCount := len(overviewRows) + len(sourceRows) + len(artistRows) + len(albumRows) + len(genreRows) + len(trendDailyRows) + len(trendHourlyRows)
	if totalCount == 0 {
		log.Info(ctx, "No dashboard stats changes to sync")
		return nil
	}
	if err := c.checkIncrementalLimit(ctx, "dashboard_stats", incremental, totalCount); err != nil {
		return err
	}

	// 仅显式全量同步时才重置全部统计表，避免增量异常误删线上一览。
	if !incremental {
		if err := c.resetDashboardStatTables(ctx); err != nil {
			return fmt.Errorf("failed to reset D1 dashboard stat tables: %w", err)
		}
	}

	if err := c.batchUpsertDashboardOverview(ctx, overviewRows); err != nil {
		return fmt.Errorf("failed to sync dashboard overview: %w", err)
	}
	if err := c.batchUpsertPlaySourceStats(ctx, sourceRows); err != nil {
		return fmt.Errorf("failed to sync play source stats: %w", err)
	}
	if err := c.batchUpsertTopArtistStats(ctx, artistRows); err != nil {
		return fmt.Errorf("failed to sync top artist stats: %w", err)
	}
	if err := c.batchUpsertTopAlbumStats(ctx, albumRows); err != nil {
		return fmt.Errorf("failed to sync top album stats: %w", err)
	}
	if err := c.batchUpsertTopGenreStats(ctx, genreRows); err != nil {
		return fmt.Errorf("failed to sync top genre stats: %w", err)
	}
	if err := c.batchUpsertPlayTrendDailyStats(ctx, trendDailyRows); err != nil {
		return fmt.Errorf("failed to sync daily trend stats: %w", err)
	}
	if err := c.batchUpsertPlayTrendHourlyStats(ctx, trendHourlyRows); err != nil {
		return fmt.Errorf("failed to sync hourly trend stats: %w", err)
	}

	// 增量同步模式下，仅对本轮实际发生整批刷新的表清理历史遗留旧行，避免空表被误清空。
	if incremental {
		var changedTables []string
		if len(overviewRows) > 0 {
			changedTables = append(changedTables, "dashboard_stat")
		}
		if len(sourceRows) > 0 {
			changedTables = append(changedTables, "play_source_stat")
		}
		if len(artistRows) > 0 {
			changedTables = append(changedTables, "top_artist_stat")
		}
		if len(albumRows) > 0 {
			changedTables = append(changedTables, "top_album_stat")
		}
		if len(genreRows) > 0 {
			changedTables = append(changedTables, "top_genre_stat")
		}
		if len(trendDailyRows) > 0 {
			changedTables = append(changedTables, "play_trend_daily_stat")
		}
		if len(trendHourlyRows) > 0 {
			changedTables = append(changedTables, "play_trend_hourly_stat")
		}
		if err := c.cleanupStaleDashboardStatRows(ctx, lastSyncTime, changedTables); err != nil {
			return fmt.Errorf("failed to cleanup stale dashboard stats rows: %w", err)
		}
	}

	if err := c.updateSyncMetadataAt(ctx, "dashboard_stats", totalCount, syncStartedAt); err != nil {
		log.Warn(ctx, "Failed to update dashboard stats sync metadata", zap.Error(err))
		if isD1DailyLimitError(err) {
			return err
		}
	}

	log.Info(
		ctx, "D1 dashboard stats sync completed",
		zap.Int("dashboard_stat", len(overviewRows)),
		zap.Int("play_source_stat", len(sourceRows)),
		zap.Int("top_artist_stat", len(artistRows)),
		zap.Int("top_album_stat", len(albumRows)),
		zap.Int("top_genre_stat", len(genreRows)),
		zap.Int("play_trend_daily_stat", len(trendDailyRows)),
		zap.Int("play_trend_hourly_stat", len(trendHourlyRows)),
	)
	return nil
}

func (c *D1Client) cleanupStaleDashboardStatRows(ctx context.Context, lastSyncTime time.Time, tables []string) error {
	if len(tables) == 0 {
		return nil
	}
	lastSyncAt := lastSyncTime.Format(time.RFC3339)

	for _, table := range tables {
		query := fmt.Sprintf("DELETE FROM %s WHERE updated_at < ?", table)
		if _, err := c.execWithRetry(ctx, query, lastSyncAt); err != nil {
			return fmt.Errorf("failed to cleanup stale rows from table %s: %w", table, err)
		}
	}
	return nil
}

func (c *D1Client) resetDashboardStatTables(ctx context.Context) error {
	tables := []string{
		"dashboard_stat",
		"play_source_stat",
		"top_artist_stat",
		"top_album_stat",
		"top_genre_stat",
		"play_trend_daily_stat",
		"play_trend_hourly_stat",
	}
	for _, table := range tables {
		if _, err := c.execWithRetry(ctx, "DELETE FROM "+table); err != nil {
			return fmt.Errorf("failed to clear table %s: %w", table, err)
		}
	}
	return nil
}

func (c *D1Client) batchUpsertDashboardOverview(ctx context.Context, rows []*model.DashboardStat) error {
	if len(rows) == 0 {
		return nil
	}
	batchSize := batchSizeByParams(6)
	for i := 0; i < len(rows); i += batchSize {
		end := min(i+batchSize, len(rows))
		if err := c.upsertDashboardOverviewBatch(ctx, rows[i:end]); err != nil {
			return err
		}
	}
	return nil
}

func (c *D1Client) upsertDashboardOverviewBatch(ctx context.Context, rows []*model.DashboardStat) error {
	placeholders := make([]string, len(rows))
	args := make([]any, 0, len(rows)*6)
	for i, row := range rows {
		placeholders[i] = "(?, ?, ?, ?, ?, ?)"
		args = append(args, row.ID, row.TotalPlays, row.TotalTracks, row.TotalArtist, row.TotalAlbums, row.UpdatedAt.Format(time.RFC3339))
	}
	query := fmt.Sprintf(
		`INSERT INTO dashboard_stat (id, total_plays, total_tracks, total_artist, total_albums, updated_at) VALUES %s
		ON CONFLICT(id) DO UPDATE SET
			total_plays = excluded.total_plays,
			total_tracks = excluded.total_tracks,
			total_artist = excluded.total_artist,
			total_albums = excluded.total_albums,
			updated_at = excluded.updated_at`,
		strings.Join(placeholders, ", "),
	)
	_, err := c.execWithRetry(ctx, query, args...)
	return err
}

func (c *D1Client) batchUpsertPlaySourceStats(ctx context.Context, rows []*model.PlaySourceStat) error {
	if len(rows) == 0 {
		return nil
	}
	batchSize := batchSizeByParams(3)
	for i := 0; i < len(rows); i += batchSize {
		end := min(i+batchSize, len(rows))
		if err := c.upsertPlaySourceStatsBatch(ctx, rows[i:end]); err != nil {
			return err
		}
	}
	return nil
}

func (c *D1Client) upsertPlaySourceStatsBatch(ctx context.Context, rows []*model.PlaySourceStat) error {
	placeholders := make([]string, len(rows))
	args := make([]any, 0, len(rows)*3)
	for i, row := range rows {
		placeholders[i] = "(?, ?, ?)"
		args = append(args, row.Source, row.Count, row.UpdatedAt.Format(time.RFC3339))
	}
	query := fmt.Sprintf(
		`INSERT INTO play_source_stat (source, count, updated_at) VALUES %s
		ON CONFLICT(source) DO UPDATE SET
			count = excluded.count,
			updated_at = excluded.updated_at`,
		strings.Join(placeholders, ", "),
	)
	_, err := c.execWithRetry(ctx, query, args...)
	return err
}

func (c *D1Client) batchUpsertTopArtistStats(ctx context.Context, rows []*model.TopArtistStat) error {
	if len(rows) == 0 {
		return nil
	}
	batchSize := batchSizeByParams(6)
	for i := 0; i < len(rows); i += batchSize {
		end := min(i+batchSize, len(rows))
		if err := c.upsertTopArtistStatsBatch(ctx, rows[i:end]); err != nil {
			return err
		}
	}
	return nil
}

func (c *D1Client) upsertTopArtistStatsBatch(ctx context.Context, rows []*model.TopArtistStat) error {
	placeholders := make([]string, len(rows))
	args := make([]any, 0, len(rows)*6)
	for i, row := range rows {
		placeholders[i] = "(?, ?, ?, ?, ?, ?)"
		args = append(args, row.PeriodDays, row.MetricType, row.Artist, row.MetricValue, row.Rank, row.UpdatedAt.Format(time.RFC3339))
	}
	query := fmt.Sprintf(
		`INSERT INTO top_artist_stat (period_days, metric_type, artist, metric_value, rank, updated_at) VALUES %s
		ON CONFLICT(period_days, metric_type, artist) DO UPDATE SET
			metric_value = excluded.metric_value,
			rank = excluded.rank,
			updated_at = excluded.updated_at`,
		strings.Join(placeholders, ", "),
	)
	_, err := c.execWithRetry(ctx, query, args...)
	return err
}

func (c *D1Client) batchUpsertTopAlbumStats(ctx context.Context, rows []*model.TopAlbumStat) error {
	if len(rows) == 0 {
		return nil
	}
	batchSize := batchSizeByParams(d1TopAlbumUpsertFields)
	for i := 0; i < len(rows); i += batchSize {
		end := min(i+batchSize, len(rows))
		if err := c.upsertTopAlbumStatsBatch(ctx, rows[i:end]); err != nil {
			return err
		}
	}
	return nil
}

func (c *D1Client) upsertTopAlbumStatsBatch(ctx context.Context, rows []*model.TopAlbumStat) error {
	placeholders := make([]string, len(rows))
	args := make([]any, 0, len(rows)*d1TopAlbumUpsertFields)
	for i, row := range rows {
		placeholders[i] = "(?, ?, ?, ?, ?, ?, ?, ?)"
		args = append(args, row.PeriodDays, row.AlbumID, row.Album, row.AlbumSubtitle, row.Artist, row.PlayCount, row.Rank, row.UpdatedAt.Format(time.RFC3339))
	}
	query := fmt.Sprintf(
		`INSERT INTO top_album_stat (period_days, album_id, album, album_subtitle, artist, play_count, rank, updated_at) VALUES %s
		ON CONFLICT(period_days, album, artist) DO UPDATE SET
			album_id = excluded.album_id,
			album_subtitle = excluded.album_subtitle,
			play_count = excluded.play_count,
			rank = excluded.rank,
			updated_at = excluded.updated_at`,
		strings.Join(placeholders, ", "),
	)
	_, err := c.execWithRetry(ctx, query, args...)
	return err
}

func (c *D1Client) batchUpsertTopGenreStats(ctx context.Context, rows []*model.TopGenreStat) error {
	if len(rows) == 0 {
		return nil
	}
	batchSize := batchSizeByParams(6)
	for i := 0; i < len(rows); i += batchSize {
		end := min(i+batchSize, len(rows))
		if err := c.upsertTopGenreStatsBatch(ctx, rows[i:end]); err != nil {
			return err
		}
	}
	return nil
}

func (c *D1Client) upsertTopGenreStatsBatch(ctx context.Context, rows []*model.TopGenreStat) error {
	placeholders := make([]string, len(rows))
	args := make([]any, 0, len(rows)*6)
	for i, row := range rows {
		placeholders[i] = "(?, ?, ?, ?, ?, ?)"
		args = append(args, row.GenreName, row.GenreNameZh, row.TrackGenreCount, row.GenreCount, row.Rank, row.UpdatedAt.Format(time.RFC3339))
	}
	query := fmt.Sprintf(
		`INSERT INTO top_genre_stat (genre_name, genre_name_zh, track_genre_count, genre_count, rank, updated_at) VALUES %s
		ON CONFLICT(genre_name) DO UPDATE SET
			genre_name_zh = excluded.genre_name_zh,
			track_genre_count = excluded.track_genre_count,
			genre_count = excluded.genre_count,
			rank = excluded.rank,
			updated_at = excluded.updated_at`,
		strings.Join(placeholders, ", "),
	)
	_, err := c.execWithRetry(ctx, query, args...)
	return err
}

func (c *D1Client) batchUpsertPlayTrendDailyStats(ctx context.Context, rows []*model.PlayTrendDailyStat) error {
	if len(rows) == 0 {
		return nil
	}
	batchSize := batchSizeByParams(3)
	for i := 0; i < len(rows); i += batchSize {
		end := min(i+batchSize, len(rows))
		if err := c.upsertPlayTrendDailyStatsBatch(ctx, rows[i:end]); err != nil {
			return err
		}
	}
	return nil
}

func (c *D1Client) upsertPlayTrendDailyStatsBatch(ctx context.Context, rows []*model.PlayTrendDailyStat) error {
	placeholders := make([]string, len(rows))
	args := make([]any, 0, len(rows)*3)
	for i, row := range rows {
		placeholders[i] = "(?, ?, ?)"
		args = append(args, row.StatDate.Format("2006-01-02"), row.PlayCount, row.UpdatedAt.Format(time.RFC3339))
	}
	query := fmt.Sprintf(
		`INSERT INTO play_trend_daily_stat (stat_date, play_count, updated_at) VALUES %s
		ON CONFLICT(stat_date) DO UPDATE SET
			play_count = excluded.play_count,
			updated_at = excluded.updated_at`,
		strings.Join(placeholders, ", "),
	)
	_, err := c.execWithRetry(ctx, query, args...)
	return err
}

func (c *D1Client) batchUpsertPlayTrendHourlyStats(ctx context.Context, rows []*model.PlayTrendHourlyStat) error {
	if len(rows) == 0 {
		return nil
	}
	batchSize := batchSizeByParams(4)
	for i := 0; i < len(rows); i += batchSize {
		end := min(i+batchSize, len(rows))
		if err := c.upsertPlayTrendHourlyStatsBatch(ctx, rows[i:end]); err != nil {
			return err
		}
	}
	return nil
}

func (c *D1Client) upsertPlayTrendHourlyStatsBatch(ctx context.Context, rows []*model.PlayTrendHourlyStat) error {
	placeholders := make([]string, len(rows))
	args := make([]any, 0, len(rows)*4)
	for i, row := range rows {
		placeholders[i] = "(?, ?, ?, ?)"
		args = append(args, row.StatDate.Format("2006-01-02"), row.Hour, row.PlayCount, row.UpdatedAt.Format(time.RFC3339))
	}
	query := fmt.Sprintf(
		`INSERT INTO play_trend_hourly_stat (stat_date, hour, play_count, updated_at) VALUES %s
		ON CONFLICT(stat_date, hour) DO UPDATE SET
			play_count = excluded.play_count,
			updated_at = excluded.updated_at`,
		strings.Join(placeholders, ", "),
	)
	_, err := c.execWithRetry(ctx, query, args...)
	return err
}

func (c *D1Client) getGenresFromLocal(ctx context.Context, incremental bool, lastSyncTime time.Time) (
	[]*model.Genre, error,
) {
	if incremental {
		log.Info(ctx, "Performing incremental sync for genres", zap.Time("last_sync_time", lastSyncTime))
		return model.GetGenresUpdatedSinceLimited(ctx, lastSyncTime, c.incrementalRowLimit()+1)
	}
	log.Info(ctx, "Performing full sync for genres")
	return model.GetGenresUpdatedSince(ctx, time.Time{})
}

func (c *D1Client) batchUpsertGenres(ctx context.Context, genres []*model.Genre) error {
	batchSize := batchSizeByParams(5)
	totalBatches := (len(genres) + batchSize - 1) / batchSize

	for i := 0; i < len(genres); i += batchSize {
		end := min(i+batchSize, len(genres))
		batch := genres[i:end]
		currentBatch := (i / batchSize) + 1

		log.Info(
			ctx, "Syncing genres batch",
			zap.Int("batch", currentBatch),
			zap.Int("total_batches", totalBatches),
			zap.Int("batch_size", len(batch)),
		)

		if err := c.upsertGenresBatch(ctx, batch); err != nil {
			return fmt.Errorf("failed to upsert genres batch %d: %w", currentBatch, err)
		}
	}
	return nil
}

func (c *D1Client) upsertGenresBatch(ctx context.Context, genres []*model.Genre) error {
	if len(genres) == 0 {
		return nil
	}

	const numFields = 5
	placeholders := make([]string, len(genres))
	args := make([]any, 0, len(genres)*numFields)

	for i, genre := range genres {
		placeholders[i] = "(?, ?, ?, ?, ?)"
		args = append(
			args,
			genre.Name,
			genre.NameZh,
			genre.PlayCount,
			genre.CreatedAt.Format(time.RFC3339),
			genre.UpdatedAt.Format(time.RFC3339),
		)
	}

	query := fmt.Sprintf(
		`
		INSERT INTO genres (
			name, name_zh, play_count, created_at, updated_at
		) VALUES %s
		ON CONFLICT(name) DO UPDATE SET
			name_zh = excluded.name_zh,
			play_count = excluded.play_count,
			updated_at = excluded.updated_at
		WHERE genres.name_zh IS NOT excluded.name_zh
			OR genres.play_count IS NOT excluded.play_count
			OR genres.updated_at IS NOT excluded.updated_at
	`, strings.Join(placeholders, ", "),
	)

	if _, err := c.execWithRetry(ctx, query, args...); err != nil {
		return fmt.Errorf("failed to batch upsert genres: %w", err)
	}
	return nil
}

// getLastSyncTime 获取最后同步时间；网络/驱动查询错误严禁被空字符串吞没。
func (c *D1Client) getLastSyncTime(ctx context.Context, tableName string) (time.Time, error) {
	lastSyncTimeStr, err := c.queryRowStringWithRetry(
		ctx,
		"SELECT COALESCE(MAX(last_sync_time), '') FROM sync_metadata WHERE table_name = ?",
		tableName,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("failed to query last_sync_time for %s: %w", tableName, err)
	}

	lastSyncTimeStr = strings.TrimSpace(lastSyncTimeStr)
	if lastSyncTimeStr == "" {
		return time.Time{}, nil
	}

	parsed, err := time.Parse(time.RFC3339, lastSyncTimeStr)
	if err != nil {
		return time.Time{}, fmt.Errorf("failed to parse last_sync_time %q for %s: %w", lastSyncTimeStr, tableName, err)
	}
	return parsed, nil
}

// updateSyncMetadata 更新同步元数据（以当前时间推进水位）。
func (c *D1Client) updateSyncMetadata(ctx context.Context, tableName string, syncCount int) error {
	return c.updateSyncMetadataAt(ctx, tableName, syncCount, time.Now())
}

// updateSyncMetadataAt 更新同步元数据至指定水位时间。
func (c *D1Client) updateSyncMetadataAt(ctx context.Context, tableName string, syncCount int, syncAt time.Time) error {
	nowStr := time.Now().Format(time.RFC3339)
	syncAtStr := syncAt.Format(time.RFC3339)

	_, err := c.execWithRetry(
		ctx, `
		INSERT INTO sync_metadata (
			table_name, last_sync_time, sync_count, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(table_name) DO UPDATE SET
			last_sync_time = excluded.last_sync_time,
			sync_count = excluded.sync_count,
			updated_at = excluded.updated_at
	`, tableName, syncAtStr, syncCount, nowStr, nowStr,
	)

	return err
}

// boolToInt 将 bool 转换为 int
func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (c *D1Client) tryBeginSync() bool {
	return c.syncRunning.CompareAndSwap(false, true)
}

func (c *D1Client) endSync() {
	c.syncRunning.Store(false)
}

// SyncAll 同步所有数据
func (c *D1Client) SyncAll(ctx context.Context, incremental bool) error {
	if !c.tryBeginSync() {
		return ErrD1SyncAlreadyRunning
	}
	defer c.endSync()

	log.Info(ctx, "Starting D1 sync", zap.Bool("incremental", incremental))

	// 同步曲目数据
	if err := c.SyncTracks(ctx, incremental); err != nil {
		log.Error(ctx, "Failed to sync tracks", zap.Error(err))
		return err
	}

	// 同步播放记录
	if err := c.SyncPlayRecords(ctx, incremental); err != nil {
		log.Error(ctx, "Failed to sync play records", zap.Error(err))
		return err
	}

	// 同步流派数据
	if err := c.SyncGenres(ctx, incremental); err != nil {
		log.Error(ctx, "Failed to sync genres", zap.Error(err))
		return err
	}

	// 同步 dashboard 统计数据
	if err := c.SyncDashboardStats(ctx, incremental); err != nil {
		if isD1DailyLimitError(err) {
			log.Error(ctx, "Failed to sync dashboard stats due to D1 daily limit", zap.Error(err))
			return err
		}
		log.Warn(ctx, "Failed to sync dashboard stats, skipping", zap.Error(err))
	}

	log.Info(ctx, "D1 sync completed successfully", zap.Bool("incremental", incremental))
	return nil
}

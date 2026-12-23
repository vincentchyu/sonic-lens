package d1sync

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/vincentchyu/sonic-lens/config"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

type d1ChunkCursor struct {
	watermark time.Time
	lastID    int64
}

var (
	d1ChunkCursorMu sync.Mutex
	d1ChunkCursors  = make(map[string]d1ChunkCursor)
)

func getD1ChunkAfterID(table string, watermark time.Time) int64 {
	d1ChunkCursorMu.Lock()
	defer d1ChunkCursorMu.Unlock()
	cur, ok := d1ChunkCursors[table]
	if ok && cur.watermark.Equal(watermark) {
		return cur.lastID
	}
	return 0
}

func setD1ChunkCursor(table string, watermark time.Time, lastID int64) {
	d1ChunkCursorMu.Lock()
	defer d1ChunkCursorMu.Unlock()
	d1ChunkCursors[table] = d1ChunkCursor{watermark: watermark, lastID: lastID}
}

func clearD1ChunkCursor(table string) {
	d1ChunkCursorMu.Lock()
	defer d1ChunkCursorMu.Unlock()
	delete(d1ChunkCursors, table)
}

const (
	d1DefaultChunkLimit = 500
	d1MinChunkLimit     = 50
	d1MaxChunkLimit     = 1500
)

var d1ManagedTables = []string{"tracks", "play_records", "genres", "dashboard_stats"}

// D1TableSyncStatus 描述单张 D1 同步表的水位与本地积压状况。
type D1TableSyncStatus struct {
	Table        string `json:"table"`
	LastSyncTime string `json:"last_sync_time"`
	PendingRows  int64  `json:"pending_rows"`
	Limit        int    `json:"limit"`
	OverLimit    bool   `json:"over_limit"`
	Error        string `json:"error,omitempty"`
}

// D1SyncStatusReport 描述 D1 同步调度器与各表水位的整体诊断报告。
type D1SyncStatusReport struct {
	Enabled            bool                `json:"enabled"`
	Configured         bool                `json:"configured"`
	Running            bool                `json:"running"`
	IntervalHours      int                 `json:"interval_hours"`
	MaxIncrementalRows int                 `json:"max_incremental_rows"`
	LastAttemptAt      string              `json:"last_attempt_at,omitempty"`
	LastError          string              `json:"last_error,omitempty"`
	Tables             []D1TableSyncStatus `json:"tables"`
}

// D1SyncActionResult 描述手动同步或水位推进操作的结果。
type D1SyncActionResult struct {
	Table         string `json:"table"`
	Mode          string `json:"mode"`
	SyncedRows    int    `json:"synced_rows"`
	NewWatermark  string `json:"new_watermark,omitempty"`
	RemainingRows int64  `json:"remaining_rows"`
	Message       string `json:"message"`
}

func isValidD1Table(table string) bool {
	return slices.Contains(d1ManagedTables, table)
}

func clampD1ChunkLimit(limit int) int {
	if limit <= 0 {
		return d1DefaultChunkLimit
	}
	if limit < d1MinChunkLimit {
		return d1MinChunkLimit
	}
	if limit > d1MaxChunkLimit {
		return d1MaxChunkLimit
	}
	return limit
}

func parseD1WatermarkTarget(raw string) (time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Now(), nil
	}
	parsed, err := time.Parse(time.RFC3339, trimmed)
	if err != nil {
		return time.Time{}, fmt.Errorf("无效的水位时间格式（需 RFC3339）: %w", err)
	}
	return parsed, nil
}

func countPendingRowsForD1Table(ctx context.Context, table string, since time.Time) (int64, error) {
	afterID := getD1ChunkAfterID(table, since)
	switch table {
	case "tracks":
		return model.CountTracksUpdatedAfterCursor(ctx, since, afterID)
	case "play_records":
		return model.CountPlayRecordsUpdatedAfterCursor(ctx, since, afterID)
	case "genres":
		return model.CountGenresUpdatedSince(ctx, since)
	case "dashboard_stats":
		return model.CountDashboardStatsUpdatedSince(ctx, since)
	default:
		return 0, fmt.Errorf("不支持的 D1 同步表: %s", table)
	}
}

func d1Configured(cfg *config.CloudflareConfig) bool {
	return cfg != nil && cfg.AccountID != "" && cfg.APIToken != "" && cfg.D1DatabaseID != ""
}

// GetD1SyncStatus 读取 D1 调度状态、各表水位及本地待同步积压行数（纯只读）。
func GetD1SyncStatus(ctx context.Context) (*D1SyncStatusReport, error) {
	cfg := config.ConfigObj.Cloudflare
	lastAttempt, lastErr := getD1SchedulerLastStatus()
	report := &D1SyncStatusReport{
		Enabled:            cfg.SyncEnabled,
		Configured:         d1Configured(&cfg),
		IntervalHours:      cfg.SyncInterval,
		MaxIncrementalRows: d1DefaultMaxIncrementalRowsPerTable,
		LastError:          lastErr,
		Tables:             make([]D1TableSyncStatus, 0, len(d1ManagedTables)),
	}
	if !lastAttempt.IsZero() {
		report.LastAttemptAt = lastAttempt.Format(time.RFC3339)
	}
	if !report.Enabled || !report.Configured {
		return report, nil
	}

	client, err := ensureD1Client(ctx, &cfg)
	if err != nil {
		report.LastError = err.Error()
		return report, nil
	}
	report.Running = client.syncRunning.Load()
	report.MaxIncrementalRows = client.incrementalRowLimit()

	for _, table := range d1ManagedTables {
		st := D1TableSyncStatus{
			Table: table,
			Limit: client.incrementalRowLimit(),
		}
		watermark, wmErr := client.getLastSyncTime(ctx, table)
		if wmErr != nil {
			st.Error = wmErr.Error()
			report.Tables = append(report.Tables, st)
			continue
		}
		if !watermark.IsZero() {
			st.LastSyncTime = watermark.Format(time.RFC3339)
		}
		pending, cntErr := countPendingRowsForD1Table(ctx, table, watermark)
		if cntErr != nil {
			st.Error = cntErr.Error()
		} else {
			st.PendingRows = pending
			st.OverLimit = pending > int64(st.Limit)
		}
		report.Tables = append(report.Tables, st)
	}

	return report, nil
}

// RunD1ManualSync 从管理后台手动触发 D1 同步，支持 incremental / chunked / full 三种模式。
func RunD1ManualSync(ctx context.Context, table, mode string, batchLimit int) (*D1SyncActionResult, error) {
	table = strings.TrimSpace(table)
	mode = strings.ToLower(strings.TrimSpace(mode))
	if table == "" {
		table = "all"
	}
	if mode == "" {
		mode = "incremental"
	}
	if table != "all" && !isValidD1Table(table) {
		return nil, fmt.Errorf("不支持的 D1 同步表: %s", table)
	}
	if mode != "incremental" && mode != "chunked" && mode != "full" {
		return nil, fmt.Errorf("不支持的同步模式: %s", mode)
	}
	if mode == "chunked" && table != "tracks" && table != "play_records" {
		return nil, fmt.Errorf("分批同步仅支持 tracks 或 play_records")
	}

	cfg := config.ConfigObj.Cloudflare
	if !cfg.SyncEnabled || !d1Configured(&cfg) {
		return nil, fmt.Errorf("D1 同步未启用或配置不完整")
	}
	client, err := ensureD1Client(ctx, &cfg)
	if err != nil {
		return nil, fmt.Errorf("初始化 D1 客户端失败: %w", err)
	}

	// SyncAll 内部会自行加 tryBeginSync 锁，避免此处重复加锁。
	if table == "all" {
		incremental := mode != "full"
		if err := client.SyncAll(ctx, incremental); err != nil {
			recordD1SchedulerStatus(time.Now(), err)
			return nil, err
		}
		recordD1SchedulerStatus(time.Now(), nil)
		return &D1SyncActionResult{
			Table:   "all",
			Mode:    mode,
			Message: "全表同步已完成",
		}, nil
	}

	if !client.tryBeginSync() {
		return nil, ErrD1SyncAlreadyRunning
	}
	defer client.endSync()

	if mode == "chunked" {
		limit := clampD1ChunkLimit(batchLimit)
		watermark, err := client.getLastSyncTime(ctx, table)
		if err != nil {
			return nil, err
		}
		afterID := getD1ChunkAfterID(table, watermark)
		var syncedRows int
		var nextWM time.Time
		var lastID int64
		switch table {
		case "tracks":
			rows, err := model.GetTracksUpdatedAfterCursor(ctx, watermark, afterID, limit)
			if err != nil {
				return nil, fmt.Errorf("读取待分批曲目失败: %w", err)
			}
			if len(rows) == 0 {
				clearD1ChunkCursor(table)
				return &D1SyncActionResult{Table: table, Mode: mode, SyncedRows: 0, RemainingRows: 0, Message: "当前无待同步数据"}, nil
			}
			if err := client.batchUpsertTracks(ctx, rows); err != nil {
				return nil, err
			}
			syncedRows = len(rows)
			nextWM = rows[len(rows)-1].UpdatedAt
			lastID = rows[len(rows)-1].ID
		case "play_records":
			rows, err := model.GetPlayRecordsUpdatedAfterCursor(ctx, watermark, afterID, limit)
			if err != nil {
				return nil, fmt.Errorf("读取待分批播放流水失败: %w", err)
			}
			if len(rows) == 0 {
				clearD1ChunkCursor(table)
				return &D1SyncActionResult{Table: table, Mode: mode, SyncedRows: 0, RemainingRows: 0, Message: "当前无待同步数据"}, nil
			}
			if err := client.batchUpsertPlayRecords(ctx, rows); err != nil {
				return nil, err
			}
			syncedRows = len(rows)
			nextWM = rows[len(rows)-1].UpdatedAt
			lastID = rows[len(rows)-1].ID
		}

		// 处理“同一秒内存在超过 limit 条记录”导致的 RFC3339 秒级水位死锁：
		// - 若本批最后一条与当前水位在同一秒内（Truncate(time.Second) 相等）：
		//   - 若取满 limit 条：先推进内存复合游标 (watermark, lastID)，防止重推同一批，同时不漏同秒剩余数据；
		//   - 若未取满 limit 条：说明当前秒及之后已全部推完，将水位 +1s 并清理游标。
		// - 若本批最后一条已严格晚于当前水位所在秒：直接推进 DB 水位并清理游标。
		wmSec := watermark.Truncate(time.Second)
		nextSec := nextWM.Truncate(time.Second)
		if !watermark.IsZero() && !nextSec.After(wmSec) {
			if syncedRows >= limit {
				setD1ChunkCursor(table, watermark, lastID)
				remaining, _ := countPendingRowsForD1Table(ctx, table, watermark)
				return &D1SyncActionResult{
					Table:         table,
					Mode:          mode,
					SyncedRows:    syncedRows,
					NewWatermark:  watermark.Format(time.RFC3339),
					RemainingRows: remaining,
					Message:       fmt.Sprintf("已分批同步 %d 行（同秒游标推进至 id=%d），请继续点击下一批；总待同步 %d 行", syncedRows, lastID, remaining),
				}, nil
			}
			nextWM = wmSec.Add(time.Second)
		}

		clearD1ChunkCursor(table)
		if err := client.updateSyncMetadataAt(ctx, table, syncedRows, nextWM); err != nil {
			return nil, fmt.Errorf("更新水位失败: %w", err)
		}
		remaining, _ := countPendingRowsForD1Table(ctx, table, nextWM)
		return &D1SyncActionResult{
			Table:         table,
			Mode:          mode,
			SyncedRows:    syncedRows,
			NewWatermark:  nextWM.Format(time.RFC3339),
			RemainingRows: remaining,
			Message:       fmt.Sprintf("已分批同步 %d 行至 D1，水位推进至 %s，剩余 %d 行", syncedRows, nextWM.Format(time.RFC3339), remaining),
		}, nil
	}

	incremental := mode == "incremental"
	switch table {
	case "tracks":
		err = client.SyncTracks(ctx, incremental)
	case "play_records":
		err = client.SyncPlayRecords(ctx, incremental)
	case "genres":
		err = client.SyncGenres(ctx, incremental)
	case "dashboard_stats":
		err = client.SyncDashboardStats(ctx, incremental)
	}
	if err != nil {
		recordD1SchedulerStatus(time.Now(), err)
		return nil, err
	}
	newWM, _ := client.getLastSyncTime(ctx, table)
	remaining, _ := countPendingRowsForD1Table(ctx, table, newWM)
	var wmStr string
	if !newWM.IsZero() {
		wmStr = newWM.Format(time.RFC3339)
	}
	return &D1SyncActionResult{
		Table:         table,
		Mode:          mode,
		NewWatermark:  wmStr,
		RemainingRows: remaining,
		Message:       fmt.Sprintf("%s %s 同步完成，剩余待同步 %d 行", table, mode, remaining),
	}, nil
}

// AdvanceD1Watermark 手动推进指定 D1 同步表的水位，跳过当前积压（不写入业务数据行）。
func AdvanceD1Watermark(ctx context.Context, table, targetTimeRaw string) (*D1SyncActionResult, error) {
	table = strings.TrimSpace(table)
	if !isValidD1Table(table) {
		return nil, fmt.Errorf("不支持的 D1 同步表: %s", table)
	}
	targetTime, err := parseD1WatermarkTarget(targetTimeRaw)
	if err != nil {
		return nil, err
	}
	cfg := config.ConfigObj.Cloudflare
	if !cfg.SyncEnabled || !d1Configured(&cfg) {
		return nil, fmt.Errorf("D1 同步未启用或配置不完整")
	}
	client, err := ensureD1Client(ctx, &cfg)
	if err != nil {
		return nil, fmt.Errorf("初始化 D1 客户端失败: %w", err)
	}
	if !client.tryBeginSync() {
		return nil, ErrD1SyncAlreadyRunning
	}
	defer client.endSync()

	if err := client.updateSyncMetadataAt(ctx, table, 0, targetTime); err != nil {
		return nil, fmt.Errorf("推进 D1 水位失败: %w", err)
	}
	clearD1ChunkCursor(table)
	remaining, _ := countPendingRowsForD1Table(ctx, table, targetTime)
	return &D1SyncActionResult{
		Table:         table,
		Mode:          "advance_watermark",
		NewWatermark:  targetTime.Format(time.RFC3339),
		RemainingRows: remaining,
		Message:       fmt.Sprintf("已将 %s 水位推进至 %s，剩余待同步 %d 行", table, targetTime.Format(time.RFC3339), remaining),
	}, nil
}

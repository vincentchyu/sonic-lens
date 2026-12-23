package admin

import (
	"context"
	"fmt"
	"time"

	"github.com/vincentchyu/sonic-lens/internal/cache"
	"github.com/vincentchyu/sonic-lens/internal/model"
	d1sync "github.com/vincentchyu/sonic-lens/internal/sync"
)

// ReconcileStatusResponse 描述数据对账就绪状态快照。
type ReconcileStatusResponse struct {
	Status           string `json:"status"`
	TotalAlbums      int64  `json:"total_albums"`
	TotalPlayRecords int64  `json:"total_play_records"`
	UpdatedAt        string `json:"updated_at"`
}

// GetAllowedStatTables 返回白名单统计快照表元信息。
func (s *Service) GetAllowedStatTables() []model.AdminStatTableMeta {
	return model.GetAllowedStatTables()
}

// QueryStatTablePage 只读分页查询白名单内的派生统计快照表。
func (s *Service) QueryStatTablePage(ctx context.Context, tableName string, limit, offset int) ([]map[string]any, int64, error) {
	return model.QueryStatTablePage(ctx, tableName, limit, offset)
}

// GetReconcileStatus 聚合对账基线状态（替换旧 api/server.go 直调 model.GetDB 的写法）。
func (s *Service) GetReconcileStatus(ctx context.Context) (*ReconcileStatusResponse, error) {
	tables, err := model.GetAllTableRowCounts(ctx)
	if err != nil {
		return nil, err
	}
	var totalAlbums, totalPlayRecords int64
	for _, t := range tables {
		switch t.TableName {
		case "album":
			if t.RowCount > 0 {
				totalAlbums = t.RowCount
			}
		case "track_play_records":
			if t.RowCount > 0 {
				totalPlayRecords = t.RowCount
			}
		}
	}
	return &ReconcileStatusResponse{
		Status:           "ok",
		TotalAlbums:      totalAlbums,
		TotalPlayRecords: totalPlayRecords,
		UpdatedAt:        time.Now().Format(time.RFC3339),
	}, nil
}

// RunFullStatsReconcile 编排曲目、专辑、流派与 Dashboard 快照的全量一致性对账。
func (s *Service) RunFullStatsReconcile(ctx context.Context) error {
	if err := model.ReconcileTrackPlayCounts(ctx); err != nil {
		return fmt.Errorf("单曲播放数对账失败: %w", err)
	}
	if err := model.ReconcileAlbumPlayCounts(ctx); err != nil {
		return fmt.Errorf("专辑播放数对账失败: %w", err)
	}
	if err := model.ReconcileGenrePlayCounts(ctx); err != nil {
		return fmt.Errorf("流派播放数对账失败: %w", err)
	}
	if err := model.RefreshDashboardStats(ctx); err != nil {
		return fmt.Errorf("Dashboard 快照刷写失败: %w", err)
	}
	_ = cache.GetGenreCache().RefreshFromDB(ctx)
	s.invalidateCache(ctx, "api:/api/dashboard/*", "api:/api/albums*", "api:/api/genres*")
	return nil
}

// CleanAlbumSuffixes 复用 CleanAlbumReleaseTypeSuffixes 提供网页端 Dry-Run 预演与 Apply 落库。
func (s *Service) CleanAlbumSuffixes(ctx context.Context, apply bool) (*model.AlbumSuffixCleanupReport, error) {
	report, err := model.CleanAlbumReleaseTypeSuffixes(ctx, apply)
	if err != nil {
		return nil, fmt.Errorf("执行专辑发行后缀清洗失败: %w", err)
	}
	if apply {
		s.invalidateCache(ctx, "api:/api/albums*", "api:/api/track*", "api:/api/dashboard/*")
	}
	return report, nil
}

// GetD1SyncStatus 读取 Cloudflare D1 同步调度器与各表水位积压状况。
func (s *Service) GetD1SyncStatus(ctx context.Context) (*d1sync.D1SyncStatusReport, error) {
	return d1sync.GetD1SyncStatus(ctx)
}

// RunD1ManualSync 手动触发 D1 同步（incremental / chunked / full）。
func (s *Service) RunD1ManualSync(ctx context.Context, table, mode string, batchLimit int) (*d1sync.D1SyncActionResult, error) {
	return d1sync.RunD1ManualSync(ctx, table, mode, batchLimit)
}

// AdvanceD1Watermark 手动推进指定 D1 同步表的水位以跳过积压。
func (s *Service) AdvanceD1Watermark(ctx context.Context, table, targetTimeRaw string) (*d1sync.D1SyncActionResult, error) {
	return d1sync.AdvanceD1Watermark(ctx, table, targetTimeRaw)
}

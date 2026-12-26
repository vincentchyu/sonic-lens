package admin

import (
	"context"
	"fmt"
	"time"

	"github.com/vincentchyu/sonic-lens/config"
	"github.com/vincentchyu/sonic-lens/core/objectstorage"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

// GetOverview 获取 28 张库表的体量、异常待办计数与最新变更版本号（带 30 秒进程内短缓存）。
func (s *Service) GetOverview(ctx context.Context) (*OverviewResponse, error) {
	s.overviewMu.RLock()
	if s.overviewCache != nil && time.Since(s.overviewCachedAt) < overviewCacheTTL {
		cached := s.overviewCache
		s.overviewMu.RUnlock()
		return cached, nil
	}
	s.overviewMu.RUnlock()

	tables, err := model.GetAllTableRowCounts(ctx)
	if err != nil {
		return nil, fmt.Errorf("获取全表行数统计失败: %w", err)
	}
	alerts, err := model.GetAdminOverviewAlerts(ctx)
	if err != nil {
		return nil, fmt.Errorf("获取异常待办统计失败: %w", err)
	}
	var latestVer int64
	if ver, verErr := model.GetLatestLibraryChangeVersion(ctx); verErr == nil {
		latestVer = ver
	}
	var demoSeed *model.DemoSeedStatus
	if ds, dsErr := model.GetDeveloperDemoSeedStatus(ctx); dsErr == nil && ds != nil && ds.Active {
		demoSeed = ds
	}
	var totalRows int64
	for _, t := range tables {
		if t.RowCount > 0 {
			totalRows += t.RowCount
		}
	}
	resp := &OverviewResponse{
		Tables:          tables,
		Alerts:          alerts,
		DemoSeed:        demoSeed,
		TotalTables:     len(tables),
		TotalRows:       totalRows,
		LatestChangeVer: latestVer,
		MediaBaseURL:    objectstorage.ResolvePublicBaseURL(config.ConfigObj.ObjectStorage),
	}

	s.overviewMu.Lock()
	s.overviewCache = resp
	s.overviewCachedAt = time.Now()
	s.overviewMu.Unlock()

	return resp, nil
}

// RunHealthCheck 执行全库一致性体检并返回异常项与专辑播放数偏差样本。
func (s *Service) RunHealthCheck(ctx context.Context) (*model.AdminHealthCheckReport, error) {
	report, err := model.RunAdminHealthCheck(ctx)
	if err != nil {
		return nil, fmt.Errorf("执行全库一致性体检失败: %w", err)
	}
	return report, nil
}

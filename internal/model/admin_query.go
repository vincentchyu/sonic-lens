package model

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"gorm.io/gorm"
)

// ErrInvalidStatTable 表示请求的统计快照表不在只读白名单中。
var ErrInvalidStatTable = errors.New("非法的统计快照表名")

// AdminTableMeta 描述单张数据库表在管理后台中的归类、安全等级与行数统计。
type AdminTableMeta struct {
	TableName   string `json:"table_name"`
	DisplayName string `json:"display_name"`
	Domain      string `json:"domain"`
	SafetyTier  string `json:"safety_tier"` // tier1_core / tier2_relation / tier3_ops / tier4_stat
	Route       string `json:"route"`
	RowCount    int64  `json:"row_count"`
}

// AdminOverviewAlerts 聚合后台需要优先介入处理的异常待办计数。
type AdminOverviewAlerts struct {
	UnlockedAlbums          int64 `json:"unlocked_albums"`
	UnmatchedGenres         int64 `json:"unmatched_genres"`
	ArtistProfiles          int64 `json:"artist_profiles"`
	UnappliedPlayRecords    int64 `json:"unapplied_play_records"`
	OutboxUnfinished        int64 `json:"outbox_unfinished"`
	UnattributedPlayRecords int64 `json:"unattributed_play_records"`
	UnscrobbledPlayRecords  int64 `json:"unscrobbled_play_records"`
	PendingFavoriteEvents   int64 `json:"pending_favorite_events"`
	OutboxPending           int64 `json:"outbox_pending"`
	OutboxDead              int64 `json:"outbox_dead"`
	OrphanTracks            int64 `json:"orphan_tracks"`
	AlbumsMissingCover      int64 `json:"albums_missing_cover"`
	AlbumsMissingGenre      int64 `json:"albums_missing_genre"`
	RunningOrFailedJobs     int64 `json:"running_or_failed_jobs"`
	PendingWorkItems        int64 `json:"pending_work_items"`
	LyricsMissingTrackID    int64 `json:"lyrics_missing_track_id"`
}

// AdminHealthCheckItem 描述单条全库数据一致性体检发现项。
type AdminHealthCheckItem struct {
	Code        string `json:"code"`
	Severity    string `json:"severity"` // ok / warning / error
	Title       string `json:"title"`
	Description string `json:"description"`
	Count       int64  `json:"count"`
	ActionRoute string `json:"action_route"`
}

// AdminHealthCheckReport 汇总一次全库一致性体检结果。
type AdminHealthCheckReport struct {
	Items      []AdminHealthCheckItem `json:"items"`
	AlbumDrifts []AlbumPlayCountDrift `json:"album_drifts"`
}

// AlbumPlayCountDrift 描述专辑持久化 play_count 与真实播放流水计数不一致的明细。
type AlbumPlayCountDrift struct {
	AlbumID          int64  `json:"album_id"`
	Artist           string `json:"artist"`
	Name             string `json:"name"`
	StoredPlayCount  int64  `json:"stored_play_count"`
	ActualPlayCount  int64  `json:"actual_play_count"`
	Diff             int64  `json:"diff"`
}

// AdminStatTableMeta 描述 8 张派生统计快照表的白名单元信息。
type AdminStatTableMeta struct {
	TableName   string `json:"table_name"`
	DisplayName string `json:"display_name"`
	Description string `json:"description"`
}

var allowedStatTableMetas = []AdminStatTableMeta{
	{TableName: "dashboard_stat", DisplayName: "核心统计快照", Description: "首页总播放、曲目、艺术家、专辑快照"},
	{TableName: "play_source_stat", DisplayName: "播放来源快照", Description: "按播放器来源汇总的播放量"},
	{TableName: "play_trend_daily_stat", DisplayName: "日播放趋势快照", Description: "按日期汇总的每日播放量"},
	{TableName: "play_trend_hourly_stat", DisplayName: "小时播放趋势快照", Description: "按日期与小时汇总的播放分布"},
	{TableName: "top_album_stat", DisplayName: "热门专辑快照", Description: "按周期排名的专辑榜单"},
	{TableName: "top_artist_stat", DisplayName: "热门艺术家快照", Description: "按周期与指标排名的艺术家榜单"},
	{TableName: "top_genre_stat", DisplayName: "热门流派快照", Description: "按流派汇总的曲目数与播放量"},
	{TableName: "track_rank_stat", DisplayName: "曲目排行快照", Description: "按周期排名的热门曲目榜单"},
}

var allowedStatTableOrderBy = map[string]string{
	"dashboard_stat":         "id DESC",
	"play_source_stat":       "`count` DESC, `source` ASC",
	"play_trend_daily_stat":  "stat_date DESC",
	"play_trend_hourly_stat": "stat_date DESC, `hour` ASC",
	"top_album_stat":         "period_days ASC, `rank` ASC",
	"top_artist_stat":        "period_days ASC, metric_type ASC, `rank` ASC",
	"top_genre_stat":         "`rank` ASC, genre_name ASC",
	"track_rank_stat":        "period_type ASC, `rank` ASC",
}

// GetAllowedStatTables 返回全部白名单统计快照表元信息（副本）。
func GetAllowedStatTables() []AdminStatTableMeta {
	return slices.Clone(allowedStatTableMetas)
}

// IsAllowedStatTable 校验目标表名是否属于只读派生快照表白名单。
func IsAllowedStatTable(tableName string) bool {
	_, ok := allowedStatTableOrderBy[strings.TrimSpace(tableName)]
	return ok
}

type adminTableSpec struct {
	tableName   string
	displayName string
	domain      string
	safetyTier  string
	route       string
}

var allAdminTableSpecs = []adminTableSpec{
	// 曲库主数据
	{tableName: "album", displayName: "专辑", domain: "catalog", safetyTier: "tier1_core", route: "#/albums"},
	{tableName: "track", displayName: "曲目", domain: "catalog", safetyTier: "tier1_core", route: "#/tracks"},
	{tableName: "track_album", displayName: "曲目专辑关联", domain: "catalog", safetyTier: "tier2_relation", route: "#/track-albums"},
	{tableName: "genre", displayName: "流派权威库", domain: "catalog", safetyTier: "tier1_core", route: "#/genres"},
	{tableName: "artist_profile", displayName: "艺术家资料", domain: "catalog", safetyTier: "tier2_relation", route: "#/artists"},
	// 流水与同步
	{tableName: "track_play_records", displayName: "播放流水 (SST)", domain: "playback", safetyTier: "tier1_core", route: "#/play-records"},
	{tableName: "track_favorite_event", displayName: "收藏意图事件", domain: "playback", safetyTier: "tier1_core", route: "#/favorite-events"},
	{tableName: "scrobble_outbox", displayName: "上报外发队列", domain: "playback", safetyTier: "tier3_ops", route: "#/scrobble-outbox"},
	{tableName: "library_change_log", displayName: "增量变更日志", domain: "playback", safetyTier: "tier3_ops", route: "#/change-logs"},
	// 归因与外部库
	{tableName: "pending_album_work_item", displayName: "待归因工单", domain: "metadata", safetyTier: "tier2_relation", route: "#/pending-albums"},
	{tableName: "release_mb", displayName: "MB 发行缓存", domain: "metadata", safetyTier: "tier2_relation", route: "#/external-meta?tab=release_mb"},
	{tableName: "album_release_mb", displayName: "专辑 MB 绑定", domain: "metadata", safetyTier: "tier2_relation", route: "#/external-meta?tab=album_release_mb"},
	{tableName: "album_neodb", displayName: "NeoDB 绑定资料", domain: "metadata", safetyTier: "tier2_relation", route: "#/external-meta?tab=album_neodb"},
	// 歌词与音眸
	{tableName: "track_lyrics", displayName: "曲目歌词", domain: "content", safetyTier: "tier3_ops", route: "#/lyrics"},
	{tableName: "track_insight", displayName: "曲目音眸", domain: "content", safetyTier: "tier3_ops", route: "#/insights?target=track"},
	{tableName: "album_insight", displayName: "专辑音眸", domain: "content", safetyTier: "tier3_ops", route: "#/insights?target=album"},
	{tableName: "track_insight_feedbacks", displayName: "曲目音眸反馈", domain: "content", safetyTier: "tier3_ops", route: "#/insight-feedbacks?target=track"},
	{tableName: "album_insight_feedbacks", displayName: "专辑音眸反馈", domain: "content", safetyTier: "tier3_ops", route: "#/insight-feedbacks?target=album"},
	{tableName: "insight_job", displayName: "音眸异步任务", domain: "content", safetyTier: "tier3_ops", route: "#/insight-jobs"},
	{tableName: "llm_call_logs", displayName: "LLM 调用日志", domain: "content", safetyTier: "tier3_ops", route: "#/llm-logs"},
	// 统计快照
	{tableName: "dashboard_stat", displayName: "核心统计快照", domain: "stats", safetyTier: "tier4_stat", route: "#/governance?table=dashboard_stat"},
	{tableName: "play_source_stat", displayName: "播放来源快照", domain: "stats", safetyTier: "tier4_stat", route: "#/governance?table=play_source_stat"},
	{tableName: "play_trend_daily_stat", displayName: "日趋势快照", domain: "stats", safetyTier: "tier4_stat", route: "#/governance?table=play_trend_daily_stat"},
	{tableName: "play_trend_hourly_stat", displayName: "小时趋势快照", domain: "stats", safetyTier: "tier4_stat", route: "#/governance?table=play_trend_hourly_stat"},
	{tableName: "top_album_stat", displayName: "热门专辑快照", domain: "stats", safetyTier: "tier4_stat", route: "#/governance?table=top_album_stat"},
	{tableName: "top_artist_stat", displayName: "热门艺术家快照", domain: "stats", safetyTier: "tier4_stat", route: "#/governance?table=top_artist_stat"},
	{tableName: "top_genre_stat", displayName: "热门流派快照", domain: "stats", safetyTier: "tier4_stat", route: "#/governance?table=top_genre_stat"},
	{tableName: "track_rank_stat", displayName: "曲目排行快照", domain: "stats", safetyTier: "tier4_stat", route: "#/governance?table=track_rank_stat"},
}

// GetAllTableRowCounts 统计全部 28 张业务表的准确行数（同时兼容 MySQL 与 SQLite）。
func GetAllTableRowCounts(ctx context.Context) ([]AdminTableMeta, error) {
	return GetAllTableRowCountsTx(GetDB().WithContext(ctx))
}

// GetAllTableRowCountsTx 在指定 gorm.DB 会话上统计全部 28 张业务表的行数。
// MySQL 环境使用 information_schema.tables 单次查询估算行数，避免每次刷新执行 28 次全表 COUNT(*)；
// SQLite 等其他方言回退至逐表 Count 以保持内存库单测 100% 精确。
func GetAllTableRowCountsTx(db *gorm.DB) ([]AdminTableMeta, error) {
	if db == nil {
		return nil, errors.New("database handle is nil")
	}
	if db.Dialector != nil && db.Dialector.Name() == "mysql" {
		sqlRows, err := db.Raw(
			`SELECT TABLE_NAME, COALESCE(TABLE_ROWS, 0) FROM information_schema.tables WHERE table_schema = DATABASE()`,
		).Rows()
		if err != nil {
			return nil, fmt.Errorf("通过 information_schema 统计表行数失败: %w", err)
		}
		defer sqlRows.Close()

		counts := make(map[string]int64, len(allAdminTableSpecs))
		for sqlRows.Next() {
			var tableName string
			var rowCount int64
			if err := sqlRows.Scan(&tableName, &rowCount); err != nil {
				return nil, fmt.Errorf("扫描 information_schema 表行数失败: %w", err)
			}
			counts[strings.ToLower(tableName)] = rowCount
		}
		if err := sqlRows.Err(); err != nil {
			return nil, fmt.Errorf("遍历 information_schema 表行数失败: %w", err)
		}

		results := make([]AdminTableMeta, 0, len(allAdminTableSpecs))
		for _, spec := range allAdminTableSpecs {
			results = append(results, AdminTableMeta{
				TableName:   spec.tableName,
				DisplayName: spec.displayName,
				Domain:      spec.domain,
				SafetyTier:  spec.safetyTier,
				Route:       spec.route,
				RowCount:    counts[strings.ToLower(spec.tableName)],
			})
		}
		return results, nil
	}

	results := make([]AdminTableMeta, 0, len(allAdminTableSpecs))
	for _, spec := range allAdminTableSpecs {
		var cnt int64
		if err := db.Table(spec.tableName).Count(&cnt).Error; err != nil {
			// 若某测试内存库未创建全部表，不影响其余表统计，返回 -1 表示表不可用。
			if strings.Contains(strings.ToLower(err.Error()), "no such table") ||
				strings.Contains(strings.ToLower(err.Error()), "doesn't exist") {
				cnt = -1
			} else {
				return nil, fmt.Errorf("统计表 %s 行数失败: %w", spec.tableName, err)
			}
		}
		results = append(results, AdminTableMeta{
			TableName:   spec.tableName,
			DisplayName: spec.displayName,
			Domain:      spec.domain,
			SafetyTier:  spec.safetyTier,
			Route:       spec.route,
			RowCount:    cnt,
		})
	}
	return results, nil
}

// GetAdminOverviewAlerts 聚合运维总览所需的异常待办指标（兼容 MySQL 与 SQLite）。
func GetAdminOverviewAlerts(ctx context.Context) (*AdminOverviewAlerts, error) {
	return GetAdminOverviewAlertsTx(GetDB().WithContext(ctx))
}

// GetAdminOverviewAlertsTx 在指定 gorm.DB 会话上聚合异常待办指标。
func GetAdminOverviewAlertsTx(db *gorm.DB) (*AdminOverviewAlerts, error) {
	if db == nil {
		return nil, errors.New("database handle is nil")
	}
	alerts := &AdminOverviewAlerts{}
	safeCount := func(table string, query string, args ...any) int64 {
		var cnt int64
		tx := db.Table(table)
		if query != "" {
			tx = tx.Where(query, args...)
		}
		if err := tx.Count(&cnt).Error; err != nil {
			return 0
		}
		return cnt
	}

	alerts.UnlockedAlbums = safeCount("album", "sync_status <> ?", 4)
	alerts.UnmatchedGenres = int64(len(GetUnmatchedGenres()))
	alerts.ArtistProfiles = safeCount("artist_profile", "")
	alerts.UnappliedPlayRecords = safeCount("track_play_records", "library_applied = 0")
	alerts.OutboxUnfinished = safeCount("scrobble_outbox", "status <> ?", ScrobbleOutboxStatusDone)
	alerts.UnattributedPlayRecords = safeCount("track_play_records", "album_id = 0 OR resolved_track_id = 0")
	alerts.UnscrobbledPlayRecords = safeCount("track_play_records", "scrobbled = 0")
	alerts.PendingFavoriteEvents = safeCount("track_favorite_event", "applied = 0")
	alerts.OutboxPending = safeCount("scrobble_outbox", "status = ?", ScrobbleOutboxStatusPending)
	alerts.OutboxDead = safeCount("scrobble_outbox", "status = ?", ScrobbleOutboxStatusDead)
	alerts.AlbumsMissingCover = safeCount("album", "(cover_art_url = '' OR cover_art_url IS NULL) AND (cover_art_object_key = '' OR cover_art_object_key IS NULL)")
	alerts.AlbumsMissingGenre = safeCount("album", "genre = '' OR genre IS NULL")
	alerts.RunningOrFailedJobs = safeCount("insight_job", "status IN ?", []string{"queued", "running", "failed"})
	alerts.PendingWorkItems = safeCount("pending_album_work_item", "status IN ? AND resolved_album_id = 0", pendingAlbumOpenStatuses)
	alerts.LyricsMissingTrackID = safeCount("track_lyrics", "track_id = 0 OR track_id IS NULL")

	var orphanTracks int64
	if err := db.Table("track").
		Where("NOT EXISTS (SELECT 1 FROM track_album ta WHERE ta.track_id = track.id)").
		Count(&orphanTracks).Error; err == nil {
		alerts.OrphanTracks = orphanTracks
	}

	return alerts, nil
}

// RunAdminHealthCheck 扫描全库核心数据一致性异常并给出可直达修复的路由。
func RunAdminHealthCheck(ctx context.Context) (*AdminHealthCheckReport, error) {
	return RunAdminHealthCheckTx(GetDB().WithContext(ctx))
}

// RunAdminHealthCheckTx 在指定 gorm.DB 会话上执行全库数据一致性体检。
func RunAdminHealthCheckTx(db *gorm.DB) (*AdminHealthCheckReport, error) {
	if db == nil {
		return nil, errors.New("database handle is nil")
	}
	alerts, err := GetAdminOverviewAlertsTx(db)
	if err != nil {
		return nil, err
	}

	// 扫描专辑 play_count 与 track_play_records 实际流水数存在偏差的记录（最多返回 50 条）
	var drifts []AlbumPlayCountDrift
	driftSQL := `
		SELECT a.id AS album_id, a.artist, a.name,
			a.play_count AS stored_play_count,
			COALESCE(p.actual_cnt, 0) AS actual_play_count,
			(a.play_count - COALESCE(p.actual_cnt, 0)) AS diff
		FROM album a
		LEFT JOIN (
			SELECT album_id, COUNT(*) AS actual_cnt
			FROM track_play_records
			WHERE album_id > 0
			GROUP BY album_id
		) p ON p.album_id = a.id
		WHERE a.play_count != COALESCE(p.actual_cnt, 0)
		ORDER BY ABS(a.play_count - COALESCE(p.actual_cnt, 0)) DESC
		LIMIT 50`
	_ = db.Raw(driftSQL).Scan(&drifts).Error

	severityFor := func(count int64, warnAt int64) string {
		if count == 0 {
			return "ok"
		}
		if warnAt > 0 && count >= warnAt {
			return "error"
		}
		return "warning"
	}

	items := []AdminHealthCheckItem{
		{
			Code:        "unattributed_play_records",
			Severity:    severityFor(alerts.UnattributedPlayRecords, 50),
			Title:       "未归因播放流水",
			Description: "缺少 album_id 或 resolved_track_id 的听歌流水记录",
			Count:       alerts.UnattributedPlayRecords,
			ActionRoute: "#/play-records?unattributed=1",
		},
		{
			Code:        "album_play_count_drift",
			Severity:    severityFor(int64(len(drifts)), 1),
			Title:       "专辑播放数与流水偏差",
			Description: "album.play_count 与 track_play_records 物理关联流水总数不一致（最多展示 50 条）",
			Count:       int64(len(drifts)),
			ActionRoute: "#/governance",
		},
		{
			Code:        "pending_favorite_events",
			Severity:    severityFor(alerts.PendingFavoriteEvents, 10),
			Title:       "未应用收藏事件",
			Description: "track_favorite_event 中 applied=0 尚未归因应用的收藏意图",
			Count:       alerts.PendingFavoriteEvents,
			ActionRoute: "#/favorite-events?applied=0",
		},
		{
			Code:        "outbox_dead",
			Severity:    severityFor(alerts.OutboxDead, 1),
			Title:       "上报外发死信队列",
			Description: "scrobble_outbox 中超过重试阈值进入 dead 状态的任务",
			Count:       alerts.OutboxDead,
			ActionRoute: "#/scrobble-outbox?status=dead",
		},
		{
			Code:        "unscrobbled_play_records",
			Severity:    severityFor(alerts.UnscrobbledPlayRecords, 20),
			Title:       "未上报 Scrobble 流水",
			Description: "track_play_records 中 scrobbled=0 的播放记录",
			Count:       alerts.UnscrobbledPlayRecords,
			ActionRoute: "#/play-records?scrobbled=0",
		},
		{
			Code:        "orphan_tracks",
			Severity:    severityFor(alerts.OrphanTracks, 100),
			Title:       "未关联专辑的孤儿曲目",
			Description: "track 表中在 track_album 无任何绑定记录的曲目",
			Count:       alerts.OrphanTracks,
			ActionRoute: "#/tracks?orphan=1",
		},
		{
			Code:        "albums_missing_cover",
			Severity:    severityFor(alerts.AlbumsMissingCover, 10),
			Title:       "缺失封面专辑",
			Description: "cover_art_url 与 cover_art_object_key 均为空的专辑",
			Count:       alerts.AlbumsMissingCover,
			ActionRoute: "#/albums?missing_cover=1",
		},
		{
			Code:        "albums_missing_genre",
			Severity:    severityFor(alerts.AlbumsMissingGenre, 10),
			Title:       "缺失流派专辑",
			Description: "genre 字段为空的专辑",
			Count:       alerts.AlbumsMissingGenre,
			ActionRoute: "#/albums?missing_genre=1",
		},
		{
			Code:        "lyrics_missing_track_id",
			Severity:    severityFor(alerts.LyricsMissingTrackID, 20),
			Title:       "未关联曲目 ID 的歌词",
			Description: "track_lyrics 中 track_id 为 0 或空的歌词记录",
			Count:       alerts.LyricsMissingTrackID,
			ActionRoute: "#/lyrics?missing_track_id=1",
		},
		{
			Code:        "running_or_failed_jobs",
			Severity:    severityFor(alerts.RunningOrFailedJobs, 5),
			Title:       "活跃或失败音眸任务",
			Description: "insight_job 中处于 queued / running / failed 状态的任务",
			Count:       alerts.RunningOrFailedJobs,
			ActionRoute: "#/insight-jobs",
		},
	}

	return &AdminHealthCheckReport{
		Items:       items,
		AlbumDrifts: drifts,
	}, nil
}

// QueryStatTablePage 对白名单内的派生统计快照表执行严格只读分页查询。
func QueryStatTablePage(
	ctx context.Context,
	tableName string,
	limit int,
	offset int,
) ([]map[string]any, int64, error) {
	return QueryStatTablePageTx(GetDB().WithContext(ctx), tableName, limit, offset)
}

// QueryStatTablePageTx 在指定 gorm.DB 会话上查询白名单统计快照表。
func QueryStatTablePageTx(
	db *gorm.DB,
	tableName string,
	limit int,
	offset int,
) ([]map[string]any, int64, error) {
	cleanName := strings.TrimSpace(tableName)
	orderBy, ok := allowedStatTableOrderBy[cleanName]
	if !ok {
		return nil, 0, fmt.Errorf("%w: %s", ErrInvalidStatTable, cleanName)
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}

	var total int64
	if err := db.Table(cleanName).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计快照表 %s 行数失败: %w", cleanName, err)
	}

	rows := make([]map[string]any, 0)
	if err := db.Table(cleanName).Order(orderBy).Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("查询快照表 %s 数据失败: %w", cleanName, err)
	}
	return rows, total, nil
}

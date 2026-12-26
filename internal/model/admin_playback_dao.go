package model

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

// AdminPlayRecordFilter 定义全量播放流水管理筛选条件。
type AdminPlayRecordFilter struct {
	Keyword          string
	Source           string
	Genre            string
	ResolutionStatus string
	TraceID          string
	AlbumID          *int64
	ResolvedTrackID  *int64
	HasAlbumID       *bool
	HasTrackID       *bool
	Scrobbled        *bool
	LibraryApplied   *bool
	Unattributed     bool
	StartTime        *time.Time
	EndTime          *time.Time
	SortBy           string
	SortOrder        string
	Limit            int
	Offset           int
}

var playRecordSortWhitelist = map[string]string{
	"id":                "id",
	"play_time":         "play_time",
	"artist":            "artist",
	"album":             "album",
	"track":             "track",
	"album_id":          "album_id",
	"resolved_track_id": "resolved_track_id",
	"source":            "source",
}

// AdminListTrackPlayRecords 全量多维分页查询听歌流水。
func AdminListTrackPlayRecords(ctx context.Context, filter AdminPlayRecordFilter) ([]*TrackPlayRecord, int64, error) {
	limit, offset := normalizeAdminPage(filter.Limit, filter.Offset)
	q := GetDB().WithContext(ctx).Model(&TrackPlayRecord{})
	if kw := strings.TrimSpace(filter.Keyword); kw != "" {
		like := "%" + kw + "%"
		if idVal, ok := parsePositiveID(kw); ok {
			q = q.Where("id = ? OR album_id = ? OR resolved_track_id = ? OR track LIKE ? OR artist LIKE ? OR album LIKE ? OR album_subtitle LIKE ? OR genre LIKE ?", idVal, idVal, idVal, like, like, like, like, like)
		} else {
			q = q.Where("track LIKE ? OR artist LIKE ? OR album LIKE ? OR album_subtitle LIKE ? OR genre LIKE ?", like, like, like, like, like)
		}
	}
	if src := strings.TrimSpace(filter.Source); src != "" {
		q = q.Where("source = ?", src)
	}
	if g := strings.TrimSpace(filter.Genre); g != "" {
		q = q.Where("genre = ?", g)
	}
	if st := strings.TrimSpace(filter.ResolutionStatus); st != "" {
		q = q.Where("resolution_status = ?", st)
	}
	if tid := strings.TrimSpace(filter.TraceID); tid != "" {
		q = q.Where("trace_id = ?", tid)
	}
	if filter.AlbumID != nil {
		q = q.Where("album_id = ?", *filter.AlbumID)
	}
	if filter.ResolvedTrackID != nil {
		q = q.Where("resolved_track_id = ?", *filter.ResolvedTrackID)
	}
	if filter.HasAlbumID != nil {
		if *filter.HasAlbumID {
			q = q.Where("album_id > 0")
		} else {
			q = q.Where("album_id = 0")
		}
	}
	if filter.HasTrackID != nil {
		if *filter.HasTrackID {
			q = q.Where("resolved_track_id > 0")
		} else {
			q = q.Where("resolved_track_id = 0")
		}
	}
	if filter.Scrobbled != nil {
		q = q.Where("scrobbled = ?", *filter.Scrobbled)
	}
	if filter.LibraryApplied != nil {
		q = q.Where("library_applied = ?", *filter.LibraryApplied)
	}
	if filter.Unattributed {
		q = q.Where("album_id = 0 OR resolved_track_id = 0")
	}
	if filter.StartTime != nil {
		q = q.Where("play_time >= ?", *filter.StartTime)
	}
	if filter.EndTime != nil {
		q = q.Where("play_time <= ?", *filter.EndTime)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计播放流水总数失败: %w", err)
	}
	orderExpr := resolveSortExpr(playRecordSortWhitelist, filter.SortBy, filter.SortOrder, "play_time DESC, id DESC")
	rows := make([]*TrackPlayRecord, 0)
	if err := q.Order(orderExpr).Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("查询播放流水列表失败: %w", err)
	}
	hydrateResolvedTrackNames(ctx, rows, false)
	return rows, total, nil
}

// AdminUpdateTrackPlayRecord 更新单条播放流水受控字段。
func AdminUpdateTrackPlayRecord(ctx context.Context, id int64, fields map[string]any) (*TrackPlayRecord, error) {
	if id <= 0 || len(fields) == 0 {
		return nil, errors.New("无效的流水 ID 或空更新字段")
	}
	var updated TrackPlayRecord
	err := InTx(ctx, func(tx *gorm.DB) error {
		if err := tx.First(&updated, id).Error; err != nil {
			return err
		}
		if err := tx.Model(&updated).Updates(fields).Error; err != nil {
			return err
		}
		return tx.First(&updated, id).Error
	})
	if err != nil {
		return nil, fmt.Errorf("更新播放流水 %d 失败: %w", id, err)
	}
	return &updated, nil
}

// AdminBatchUpdateTrackPlayRecords 批量修正播放流水受控字段。
func AdminBatchUpdateTrackPlayRecords(ctx context.Context, ids []int64, fields map[string]any) (int64, error) {
	if len(ids) == 0 || len(fields) == 0 {
		return 0, errors.New("ids 与更新字段不能为空")
	}
	res := GetDB().WithContext(ctx).Model(&TrackPlayRecord{}).Where("id IN ?", ids).Updates(fields)
	if res.Error != nil {
		return 0, fmt.Errorf("批量更新播放流水失败: %w", res.Error)
	}
	return res.RowsAffected, nil
}

// AdminFavoriteEventFilter 定义收藏意图事件管理筛选条件。
type AdminFavoriteEventFilter struct {
	Keyword          string
	Source           string
	ResolutionStatus string
	Applied          *bool
	ProviderFavorite *bool
	Limit            int
	Offset           int
}

// AdminListTrackFavoriteEvents 分页多维查询收藏意图事件。
func AdminListTrackFavoriteEvents(ctx context.Context, filter AdminFavoriteEventFilter) ([]*TrackFavoriteEvent, int64, error) {
	limit, offset := normalizeAdminPage(filter.Limit, filter.Offset)
	q := GetDB().WithContext(ctx).Model(&TrackFavoriteEvent{})
	if kw := strings.TrimSpace(filter.Keyword); kw != "" {
		like := "%" + kw + "%"
		if idVal, ok := parsePositiveID(kw); ok {
			q = q.Where("id = ? OR resolved_track_id = ? OR track LIKE ? OR artist LIKE ? OR album LIKE ?", idVal, idVal, like, like, like)
		} else {
			q = q.Where("track LIKE ? OR artist LIKE ? OR album LIKE ?", like, like, like)
		}
	}
	if src := strings.TrimSpace(filter.Source); src != "" {
		q = q.Where("source = ?", src)
	}
	if st := strings.TrimSpace(filter.ResolutionStatus); st != "" {
		q = q.Where("resolution_status = ?", st)
	}
	if filter.Applied != nil {
		q = q.Where("applied = ?", *filter.Applied)
	}
	if filter.ProviderFavorite != nil {
		q = q.Where("provider_favorite = ?", *filter.ProviderFavorite)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计收藏事件失败: %w", err)
	}
	rows := make([]*TrackFavoriteEvent, 0)
	if err := q.Order("id DESC").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("查询收藏事件失败: %w", err)
	}
	return rows, total, nil
}

// AdminUpdateTrackFavoriteEvent 更新单条收藏事件受控字段。
func AdminUpdateTrackFavoriteEvent(ctx context.Context, id int64, fields map[string]any) (*TrackFavoriteEvent, error) {
	if id <= 0 || len(fields) == 0 {
		return nil, errors.New("无效的收藏事件 ID 或空更新字段")
	}
	var updated TrackFavoriteEvent
	err := InTx(ctx, func(tx *gorm.DB) error {
		if err := tx.First(&updated, id).Error; err != nil {
			return err
		}
		if updated.Applied {
			return errors.New("已应用归档的收藏事件处于终态，严禁修改")
		}
		if err := tx.Model(&updated).Updates(fields).Error; err != nil {
			return err
		}
		return tx.First(&updated, id).Error
	})
	if err != nil {
		return nil, fmt.Errorf("更新收藏事件 %d 失败: %w", id, err)
	}
	return &updated, nil
}

// AdminListScrobbleOutbox 分页查询上报外发队列。
func AdminListScrobbleOutbox(ctx context.Context, provider, opType, status string, limit, offset int) ([]*ScrobbleOutbox, int64, error) {
	limit, offset = normalizeAdminPage(limit, offset)
	q := GetDB().WithContext(ctx).Model(&ScrobbleOutbox{})
	if p := strings.TrimSpace(provider); p != "" {
		q = q.Where("provider = ?", p)
	}
	if op := strings.TrimSpace(opType); op != "" {
		q = q.Where("op_type = ?", op)
	}
	if st := strings.TrimSpace(status); st != "" {
		q = q.Where("status = ?", st)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计 Outbox 队列失败: %w", err)
	}
	rows := make([]*ScrobbleOutbox, 0)
	if err := q.Order("id DESC").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("查询 Outbox 队列失败: %w", err)
	}
	return rows, total, nil
}

// AdminResetScrobbleOutboxRetry 批量将未完结（pending/dead）的 Outbox 记录重置为待立即重试状态。
func AdminResetScrobbleOutboxRetry(ctx context.Context, ids []int64) (int64, error) {
	if len(ids) == 0 {
		return 0, errors.New("ids 不能为空")
	}
	res := GetDB().WithContext(ctx).Model(&ScrobbleOutbox{}).
		Where("id IN ? AND status IN ?", ids, []string{ScrobbleOutboxStatusPending, ScrobbleOutboxStatusDead}).
		Updates(map[string]any{
			"status":        ScrobbleOutboxStatusPending,
			"retry_count":   0,
			"next_retry_at": time.Now(),
			"last_error":    "",
		})
	return res.RowsAffected, res.Error
}

// AdminDismissScrobbleOutbox 批量将未完结（pending/dead）的 Outbox 记录标记为 done（人工忽略/完结）。
func AdminDismissScrobbleOutbox(ctx context.Context, ids []int64) (int64, error) {
	if len(ids) == 0 {
		return 0, errors.New("ids 不能为空")
	}
	res := GetDB().WithContext(ctx).Model(&ScrobbleOutbox{}).
		Where("id IN ? AND status IN ?", ids, []string{ScrobbleOutboxStatusPending, ScrobbleOutboxStatusDead}).
		Updates(map[string]any{
			"status":     ScrobbleOutboxStatusDone,
			"last_error": "admin_dismissed",
		})
	return res.RowsAffected, res.Error
}

// AdminCleanupDoneScrobbleOutbox 清理指定天数前已完结的 Outbox 历史记录。
func AdminCleanupDoneScrobbleOutbox(ctx context.Context, olderThanDays int) (int64, error) {
	if olderThanDays < 1 {
		olderThanDays = 7
	}
	cutoff := time.Now().AddDate(0, 0, -olderThanDays)
	res := GetDB().WithContext(ctx).
		Where("status = ? AND updated_at < ?", ScrobbleOutboxStatusDone, cutoff).
		Delete(&ScrobbleOutbox{})
	return res.RowsAffected, res.Error
}

// AdminListLibraryChangeLogs 分页查询资料库增量变更日志。
func AdminListLibraryChangeLogs(ctx context.Context, entityType string, entityID int64, operation string, limit, offset int) ([]*LibraryChangeLog, int64, error) {
	limit, offset = normalizeAdminPage(limit, offset)
	q := GetDB().WithContext(ctx).Model(&LibraryChangeLog{})
	if et := strings.TrimSpace(entityType); et != "" {
		q = q.Where("entity_type = ?", et)
	}
	if entityID > 0 {
		q = q.Where("entity_id = ?", entityID)
	}
	if op := strings.TrimSpace(operation); op != "" {
		q = q.Where("operation = ?", op)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计变更日志失败: %w", err)
	}
	rows := make([]*LibraryChangeLog, 0)
	if err := q.Order("id DESC").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("查询变更日志失败: %w", err)
	}
	return rows, total, nil
}

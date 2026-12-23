package model

import (
	"context"
	"time"
)

// getUpdatedSince 通用的增量更新记录查询，limit > 0 时限制最大返回行数。
func getUpdatedSince[T any](ctx context.Context, since time.Time, limit int) ([]*T, error) {
	var rows []*T
	db := GetDB().WithContext(ctx).
		Where("updated_at >= ?", since).
		Order("updated_at ASC, id ASC")
	if limit > 0 {
		db = db.Limit(limit)
	}
	if err := db.Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// GetTracksUpdatedSince 获取自指定时间后更新的曲目
func GetTracksUpdatedSince(ctx context.Context, since time.Time) ([]*Track, error) {
	return getUpdatedSince[Track](ctx, since, 0)
}

// GetTracksUpdatedSinceLimited 分批获取自指定时间后更新的曲目
func GetTracksUpdatedSinceLimited(ctx context.Context, since time.Time, limit int) ([]*Track, error) {
	return getUpdatedSince[Track](ctx, since, limit)
}

// GetPlayRecordsUpdatedSince 获取自指定时间后更新的播放记录
func GetPlayRecordsUpdatedSince(ctx context.Context, since time.Time) ([]*TrackPlayRecord, error) {
	return getUpdatedSince[TrackPlayRecord](ctx, since, 0)
}

// GetPlayRecordsUpdatedSinceLimited 分批获取自指定时间后更新的播放记录
func GetPlayRecordsUpdatedSinceLimited(ctx context.Context, since time.Time, limit int) ([]*TrackPlayRecord, error) {
	return getUpdatedSince[TrackPlayRecord](ctx, since, limit)
}

// GetTracksUpdatedAfterCursor 按 (updated_at, id) 复合游标严格往后分批拉取曲目，避免同秒大量记录导致水位死锁。
func GetTracksUpdatedAfterCursor(ctx context.Context, since time.Time, afterID int64, limit int) ([]*Track, error) {
	return getUpdatedAfterCursor[Track](ctx, since, afterID, limit)
}

// GetPlayRecordsUpdatedAfterCursor 按 (updated_at, id) 复合游标严格往后分批拉取播放流水，避免同秒大量记录导致水位死锁。
func GetPlayRecordsUpdatedAfterCursor(ctx context.Context, since time.Time, afterID int64, limit int) ([]*TrackPlayRecord, error) {
	return getUpdatedAfterCursor[TrackPlayRecord](ctx, since, afterID, limit)
}

func getUpdatedAfterCursor[T any](ctx context.Context, since time.Time, afterID int64, limit int) ([]*T, error) {
	var rows []*T
	db := GetDB().WithContext(ctx).
		Where("updated_at > ? OR (updated_at = ? AND id > ?)", since, since, afterID).
		Order("updated_at ASC, id ASC")
	if limit > 0 {
		db = db.Limit(limit)
	}
	if err := db.Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// GetGenresUpdatedSince 获取自指定时间后更新的流派
func GetGenresUpdatedSince(ctx context.Context, since time.Time) ([]*Genre, error) {
	return getUpdatedSince[Genre](ctx, since, 0)
}

// GetGenresUpdatedSinceLimited 分批获取自指定时间后更新的流派
func GetGenresUpdatedSinceLimited(ctx context.Context, since time.Time, limit int) ([]*Genre, error) {
	return getUpdatedSince[Genre](ctx, since, limit)
}

// GetPlayRecordsAfterID 按主键升序分页拉取播放记录（供 D1 维护重建与断点续传使用）。
func GetPlayRecordsAfterID(ctx context.Context, afterID int64, limit int) ([]*TrackPlayRecord, error) {
	if limit <= 0 {
		limit = 500
	}
	var records []*TrackPlayRecord
	err := GetDB().WithContext(ctx).
		Where("id > ?", afterID).
		Order("id ASC").
		Limit(limit).
		Find(&records).Error
	if err != nil {
		return nil, err
	}
	return records, nil
}

// GetPlayRecordStats 返回本地 track_play_records 表的总行数与最大主键 ID。
func GetPlayRecordStats(ctx context.Context) (count int64, maxID int64, err error) {
	var row struct {
		TotalCount int64 `gorm:"column:total_count"`
		MaxID      int64 `gorm:"column:max_id"`
	}
	err = GetDB().WithContext(ctx).
		Model(&TrackPlayRecord{}).
		Select("COUNT(*) AS total_count, COALESCE(MAX(id), 0) AS max_id").
		Scan(&row).Error
	if err != nil {
		return 0, 0, err
	}
	return row.TotalCount, row.MaxID, nil
}

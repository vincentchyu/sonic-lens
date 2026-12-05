package model

import (
	"context"
	"time"
)

// GetTracksUpdatedSince 获取自指定时间后更新的曲目
func GetTracksUpdatedSince(ctx context.Context, since time.Time) ([]*Track, error) {
	var tracks []*Track
	err := GetDB().WithContext(ctx).
		Where("updated_at >= ?", since).
		Order("updated_at ASC").
		Find(&tracks).Error
	if err != nil {
		return nil, err
	}
	return tracks, nil
}

// GetPlayRecordsUpdatedSince 获取自指定时间后更新的播放记录
func GetPlayRecordsUpdatedSince(ctx context.Context, since time.Time) ([]*TrackPlayRecord, error) {
	var records []*TrackPlayRecord
	err := GetDB().WithContext(ctx).
		Where("updated_at >= ?", since).
		Order("updated_at ASC").
		Find(&records).Error
	if err != nil {
		return nil, err
	}
	return records, nil
}

// GetGenresUpdatedSince 获取自指定时间后更新的流派
func GetGenresUpdatedSince(ctx context.Context, since time.Time) ([]*Genre, error) {
	var genres []*Genre
	err := GetDB().WithContext(ctx).
		Where("updated_at >= ?", since).
		Order("updated_at ASC").
		Find(&genres).Error
	if err != nil {
		return nil, err
	}
	return genres, nil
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

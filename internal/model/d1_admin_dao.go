package model

import (
	"context"
	"time"
)

func countUpdatedSince(ctx context.Context, modelObj any, since time.Time) (int64, error) {
	q := GetDB().WithContext(ctx).Model(modelObj)
	if !since.IsZero() {
		q = q.Where("updated_at > ?", since)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return 0, err
	}
	return total, nil
}

// CountTracksUpdatedSince 统计指定水位之后变更的曲目行数；since 为零值时统计全表。
func CountTracksUpdatedSince(ctx context.Context, since time.Time) (int64, error) {
	return countUpdatedSince(ctx, &Track{}, since)
}

// CountPlayRecordsUpdatedSince 统计指定水位之后变更的播放流水行数；since 为零值时统计全表。
func CountPlayRecordsUpdatedSince(ctx context.Context, since time.Time) (int64, error) {
	return countUpdatedSince(ctx, &TrackPlayRecord{}, since)
}

// CountTracksUpdatedAfterCursor 按 (updated_at, id) 复合游标统计剩余待同步曲目数。
func CountTracksUpdatedAfterCursor(ctx context.Context, since time.Time, afterID int64) (int64, error) {
	if since.IsZero() || afterID <= 0 {
		return CountTracksUpdatedSince(ctx, since)
	}
	var total int64
	err := GetDB().WithContext(ctx).Model(&Track{}).
		Where("updated_at > ? OR (updated_at = ? AND id > ?)", since, since, afterID).
		Count(&total).Error
	return total, err
}

// CountPlayRecordsUpdatedAfterCursor 按 (updated_at, id) 复合游标统计剩余待同步播放流水数。
func CountPlayRecordsUpdatedAfterCursor(ctx context.Context, since time.Time, afterID int64) (int64, error) {
	if since.IsZero() || afterID <= 0 {
		return CountPlayRecordsUpdatedSince(ctx, since)
	}
	var total int64
	err := GetDB().WithContext(ctx).Model(&TrackPlayRecord{}).
		Where("updated_at > ? OR (updated_at = ? AND id > ?)", since, since, afterID).
		Count(&total).Error
	return total, err
}

// CountGenresUpdatedSince 统计指定水位之后变更的流派行数；since 为零值时统计全表。
func CountGenresUpdatedSince(ctx context.Context, since time.Time) (int64, error) {
	return countUpdatedSince(ctx, &Genre{}, since)
}

// CountDashboardStatsUpdatedSince 汇总 D1 消费的 7 张统计快照表在指定水位之后的变更行数。
func CountDashboardStatsUpdatedSince(ctx context.Context, since time.Time) (int64, error) {
	models := []any{
		&DashboardStat{},
		&PlaySourceStat{},
		&TopArtistStat{},
		&TopAlbumStat{},
		&TopGenreStat{},
		&PlayTrendDailyStat{},
		&PlayTrendHourlyStat{},
	}
	var sum int64
	for _, m := range models {
		cnt, err := countUpdatedSince(ctx, m, since)
		if err != nil {
			return 0, err
		}
		sum += cnt
	}
	return sum, nil
}

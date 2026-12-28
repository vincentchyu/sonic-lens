package model

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
)

// TrackMergeReport 描述曲目安全合并（Dry-Run 预览或实际执行）的影响明细。
type TrackMergeReport struct {
	DryRun                 bool   `json:"dry_run"`
	SourceID               int64  `json:"source_id"`
	TargetID               int64  `json:"target_id"`
	SourceTitle            string `json:"source_title"`
	TargetTitle            string `json:"target_title"`
	PlayRecordsMigrated    int64  `json:"play_records_migrated"`
	FavoriteEventsMigrated int64  `json:"favorite_events_migrated"`
	LyricsMigrated         int64  `json:"lyrics_migrated"`
	TrackInsightsMigrated  int64  `json:"track_insights_migrated"`
	TrackAlbumMigrated     int64  `json:"track_album_migrated"`
	TrackAlbumConflicts    int64  `json:"track_album_conflicts"`
	TargetPlayCountAfter   int64  `json:"target_play_count_after"`
}

// MergeTracks 在不执行物理 DELETE 源曲目的前提下，将源曲目全部关联引用安全迁移至目标曲目。
func MergeTracks(ctx context.Context, sourceID, targetID int64, dryRun bool) (*TrackMergeReport, error) {
	if sourceID <= 0 || targetID <= 0 {
		return nil, errors.New("source_id 与 target_id 必须为正整数")
	}
	if sourceID == targetID {
		return nil, errors.New("source_id 与 target_id 不能相同")
	}

	var report *TrackMergeReport
	err := InTx(
		ctx, func(tx *gorm.DB) error {
			var err error
			report, err = MergeTracksTx(tx, sourceID, targetID, dryRun)
			return err
		},
	)
	if err != nil {
		return nil, err
	}
	return report, nil
}

// MergeTracksTx 在调用方事务内执行曲目安全合并预演或落库迁移。
func MergeTracksTx(tx *gorm.DB, sourceID, targetID int64, dryRun bool) (*TrackMergeReport, error) {
	if tx == nil {
		return nil, errors.New("transaction handle is nil")
	}
	var source, target Track
	if err := tx.First(&source, sourceID).Error; err != nil {
		return nil, fmt.Errorf("查询源曲目 %d 失败: %w", sourceID, err)
	}
	if err := tx.First(&target, targetID).Error; err != nil {
		return nil, fmt.Errorf("查询目标曲目 %d 失败: %w", targetID, err)
	}

	report := &TrackMergeReport{
		DryRun:      dryRun,
		SourceID:    sourceID,
		TargetID:    targetID,
		SourceTitle: fmt.Sprintf("%s - %s (%s)", source.Artist, source.Track, source.Album),
		TargetTitle: fmt.Sprintf("%s - %s (%s)", target.Artist, target.Track, target.Album),
	}

	// 1. 迁移 track_play_records.resolved_track_id
	if err := tx.Model(&TrackPlayRecord{}).Where(
		"resolved_track_id = ?", sourceID,
	).Count(&report.PlayRecordsMigrated).Error; err != nil {
		return nil, fmt.Errorf("统计源曲目播放流水失败: %w", err)
	}
	if !dryRun && report.PlayRecordsMigrated > 0 {
		if err := tx.Model(&TrackPlayRecord{}).Where("resolved_track_id = ?", sourceID).Update(
			"resolved_track_id", targetID,
		).Error; err != nil {
			return nil, fmt.Errorf("迁移源曲目播放流水失败: %w", err)
		}
	}

	// 2. 迁移 track_favorite_event.resolved_track_id
	if err := tx.Model(&TrackFavoriteEvent{}).Where(
		"resolved_track_id = ?", sourceID,
	).Count(&report.FavoriteEventsMigrated).Error; err != nil {
		return nil, fmt.Errorf("统计源曲目收藏事件失败: %w", err)
	}
	if !dryRun && report.FavoriteEventsMigrated > 0 {
		if err := tx.Model(&TrackFavoriteEvent{}).Where("resolved_track_id = ?", sourceID).Update(
			"resolved_track_id", targetID,
		).Error; err != nil {
			return nil, fmt.Errorf("迁移源曲目收藏事件失败: %w", err)
		}
	}

	// 3. 迁移 track_lyrics.track_id
	if err := tx.Model(&TrackLyrics{}).Where("track_id = ?", sourceID).Count(&report.LyricsMigrated).Error; err != nil {
		return nil, fmt.Errorf("统计源曲目歌词失败: %w", err)
	}
	if !dryRun && report.LyricsMigrated > 0 {
		if err := tx.Model(&TrackLyrics{}).Where("track_id = ?", sourceID).Update(
			"track_id", targetID,
		).Error; err != nil {
			return nil, fmt.Errorf("迁移源曲目歌词失败: %w", err)
		}
	}

	// 4. 迁移 track_insight.track_id
	if err := tx.Model(&TrackInsight{}).Where(
		"track_id = ?", sourceID,
	).Count(&report.TrackInsightsMigrated).Error; err != nil {
		return nil, fmt.Errorf("统计源曲目音眸失败: %w", err)
	}
	if !dryRun && report.TrackInsightsMigrated > 0 {
		if err := tx.Model(&TrackInsight{}).Where("track_id = ?", sourceID).Update(
			"track_id", targetID,
		).Error; err != nil {
			return nil, fmt.Errorf("迁移源曲目音眸失败: %w", err)
		}
	}

	// 5. 迁移 track_album（按 album_id 去重）
	var srcLinks, dstLinks []TrackAlbum
	if err := tx.Where("track_id = ?", sourceID).Find(&srcLinks).Error; err != nil {
		return nil, fmt.Errorf("查询源曲目专辑关联失败: %w", err)
	}
	if err := tx.Where("track_id = ?", targetID).Find(&dstLinks).Error; err != nil {
		return nil, fmt.Errorf("查询目标曲目专辑关联失败: %w", err)
	}
	dstAlbumIDs := make(map[int64]bool, len(dstLinks))
	for _, dl := range dstLinks {
		dstAlbumIDs[dl.AlbumID] = true
	}
	for _, sl := range srcLinks {
		if dstAlbumIDs[sl.AlbumID] {
			report.TrackAlbumConflicts++
			continue
		}
		report.TrackAlbumMigrated++
		if !dryRun {
			if err := tx.Model(&TrackAlbum{}).Where("id = ?", sl.ID).Update("track_id", targetID).Error; err != nil {
				return nil, fmt.Errorf("迁移 track_album %d 失败: %w", sl.ID, err)
			}
			dstAlbumIDs[sl.AlbumID] = true
		}
	}

	// 计算目标曲目合并后播放数（取迁移后流水总数与原累加值的较大值）
	var targetActualPlays int64
	if err := tx.Model(&TrackPlayRecord{}).Where(
		"resolved_track_id = ?", targetID,
	).Count(&targetActualPlays).Error; err != nil {
		return nil, fmt.Errorf("统计目标曲目流水总数失败: %w", err)
	}
	if dryRun {
		report.TargetPlayCountAfter = max(
			targetActualPlays+report.PlayRecordsMigrated, int64(target.PlayCount+source.PlayCount),
		)
		return report, nil
	}

	mergedPlays := max(targetActualPlays, int64(target.PlayCount+source.PlayCount))
	report.TargetPlayCountAfter = mergedPlays

	targetUpdates := map[string]any{
		"play_count": mergedPlays,
	}
	if source.IsAppleMusicFav && !target.IsAppleMusicFav {
		targetUpdates["is_apple_music_fav"] = true
	}
	if source.IsLastFmFav && !target.IsLastFmFav {
		targetUpdates["is_last_fm_fav"] = true
	}
	if source.IsListenBrainzFav && !target.IsListenBrainzFav {
		targetUpdates["is_listenbrainz_fav"] = true
	}
	if err := tx.Model(&Track{}).Where("id = ?", targetID).Updates(targetUpdates).Error; err != nil {
		return nil, fmt.Errorf("更新目标曲目合并状态失败: %w", err)
	}

	// 仅软合并来源曲目，保留历史实体以满足核心事实表不可物理删除的约束。
	if err := tx.Model(&Track{}).Where("id = ?", sourceID).Updates(
		map[string]any{
			"play_count":           0,
			"merged_into_track_id": targetID,
		},
	).Error; err != nil {
		return nil, fmt.Errorf("标记源曲目已合并失败: %w", err)
	}

	if err := appendLibraryChangeTx(tx, LibraryEntityTrack, targetID, LibraryOpUpsert); err != nil {
		return nil, fmt.Errorf("写入目标曲目变更日志失败: %w", err)
	}
	if err := appendLibraryChangeTx(tx, LibraryEntityTrack, sourceID, LibraryOpDelete); err != nil {
		return nil, fmt.Errorf("写入源曲目变更日志失败: %w", err)
	}
	return report, nil
}

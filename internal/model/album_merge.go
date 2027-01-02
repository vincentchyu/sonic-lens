package model

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/vincentchyu/sonic-lens/common"
)

// AlbumMergeReport 描述专辑安全合并（Dry-Run 预览或实际执行）的影响明细。
type AlbumMergeReport struct {
	DryRun                  bool   `json:"dry_run"`
	SourceID                int64  `json:"source_id"`
	TargetID                int64  `json:"target_id"`
	SourceName              string `json:"source_name"`
	TargetName              string `json:"target_name"`
	TrackAlbumMigrated      int64  `json:"track_album_migrated"`
	TrackAlbumConflicts     int64  `json:"track_album_conflicts"`
	PlayRecordsMigrated     int64  `json:"play_records_migrated"`
	AlbumInsightsMigrated   int64  `json:"album_insights_migrated"`
	AlbumNeoDBAction        string `json:"album_neodb_action"`
	AlbumReleaseMBAction    string `json:"album_release_mb_action"`
	PendingWorkItemsUpdated int64  `json:"pending_work_items_updated"`
	ReleaseMBMigrated       int64  `json:"release_mb_migrated"`
	TargetPlayCountAfter    int64  `json:"target_play_count_after"`
}

// MergeAlbums 在不执行物理 DELETE 源专辑的前提下，将源专辑全部关联数据安全迁移至目标专辑。
func MergeAlbums(ctx context.Context, sourceID, targetID int64, dryRun bool) (*AlbumMergeReport, error) {
	if sourceID <= 0 || targetID <= 0 {
		return nil, errors.New("source_id 与 target_id 必须为正整数")
	}
	if sourceID == targetID {
		return nil, errors.New("source_id 与 target_id 不能相同")
	}

	var report *AlbumMergeReport
	err := InTx(
		ctx, func(tx *gorm.DB) error {
			var err error
			report, err = MergeAlbumsTx(tx, sourceID, targetID, dryRun)
			return err
		},
	)
	if err != nil {
		return nil, err
	}
	return report, nil
}

// MergeAlbumsTx 在调用方事务内执行专辑安全合并预演或落库迁移。
func MergeAlbumsTx(tx *gorm.DB, sourceID, targetID int64, dryRun bool) (*AlbumMergeReport, error) {
	if tx == nil {
		return nil, errors.New("transaction handle is nil")
	}
	var source, target Album
	if err := tx.First(&source, sourceID).Error; err != nil {
		return nil, fmt.Errorf("查询源专辑 %d 失败: %w", sourceID, err)
	}
	if err := tx.First(&target, targetID).Error; err != nil {
		return nil, fmt.Errorf("查询目标专辑 %d 失败: %w", targetID, err)
	}
	if source.SyncStatus == 4 || target.SyncStatus == 4 {
		return nil, errors.New("已锁定专辑 (sync_status=4) 不可参与安全合并，请先解锁")
	}

	report := &AlbumMergeReport{
		DryRun:     dryRun,
		SourceID:   sourceID,
		TargetID:   targetID,
		SourceName: fmt.Sprintf("%s - %s", source.Artist, source.Name),
		TargetName: fmt.Sprintf("%s - %s", target.Artist, target.Name),
	}

	// 统计并迁移 track_album（按 track_id 去重，按 (disc_number, track_number) 检测位置冲突）
	var srcLinks, dstLinks []TrackAlbum
	if err := tx.Where("album_id = ?", sourceID).Find(&srcLinks).Error; err != nil {
		return nil, fmt.Errorf("查询源专辑曲目关联失败: %w", err)
	}
	if err := tx.Where("album_id = ?", targetID).Find(&dstLinks).Error; err != nil {
		return nil, fmt.Errorf("查询目标专辑曲目关联失败: %w", err)
	}
	dstTrackIDs := make(map[int64]bool, len(dstLinks))
	dstPositions := make(map[string]bool, len(dstLinks))
	for _, dl := range dstLinks {
		dstTrackIDs[dl.TrackID] = true
		if dl.TrackNumber > 0 {
			tn, dn := normalizeTrackAlbumPosition(dl.TrackNumber, dl.DiscNumber)
			dstPositions[fmt.Sprintf("%d:%d", dn, tn)] = true
		}
	}
	for _, sl := range srcLinks {
		tn, dn := normalizeTrackAlbumPosition(sl.TrackNumber, sl.DiscNumber)
		posKey := fmt.Sprintf("%d:%d", dn, tn)
		isConflict := dstTrackIDs[sl.TrackID] || (sl.TrackNumber > 0 && dstPositions[posKey])
		if isConflict {
			report.TrackAlbumConflicts++
			continue
		}
		report.TrackAlbumMigrated++
		if !dryRun {
			if err := tx.Model(&TrackAlbum{}).Where("id = ?", sl.ID).Update("album_id", targetID).Error; err != nil {
				return nil, fmt.Errorf("迁移 track_album %d 失败: %w", sl.ID, err)
			}
			dstTrackIDs[sl.TrackID] = true
			if sl.TrackNumber > 0 {
				dstPositions[posKey] = true
			}
		}
	}

	// 统计并迁移 track_play_records
	if err := tx.Model(&TrackPlayRecord{}).Where(
		"album_id = ?", sourceID,
	).Count(&report.PlayRecordsMigrated).Error; err != nil {
		return nil, fmt.Errorf("统计源专辑播放流水失败: %w", err)
	}
	if !dryRun && report.PlayRecordsMigrated > 0 {
		if err := tx.Model(&TrackPlayRecord{}).Where("album_id = ?", sourceID).Update(
			"album_id", targetID,
		).Error; err != nil {
			return nil, fmt.Errorf("迁移源专辑播放流水失败: %w", err)
		}
	}

	// 统计并迁移 album_insight
	if err := tx.Model(&AlbumInsight{}).Where(
		"album_id = ?", sourceID,
	).Count(&report.AlbumInsightsMigrated).Error; err != nil {
		return nil, fmt.Errorf("统计源专辑音眸失败: %w", err)
	}
	if !dryRun && report.AlbumInsightsMigrated > 0 {
		if err := tx.Model(&AlbumInsight{}).Where("album_id = ?", sourceID).Update(
			"album_id", targetID,
		).Error; err != nil {
			return nil, fmt.Errorf("迁移源专辑音眸失败: %w", err)
		}
	}

	// 统计并迁移 release_mb
	if err := tx.Model(&ReleaseMB{}).Where(
		"album_id = ?", sourceID,
	).Count(&report.ReleaseMBMigrated).Error; err != nil {
		return nil, fmt.Errorf("统计源专辑 MB 候选缓存失败: %w", err)
	}
	if !dryRun && report.ReleaseMBMigrated > 0 {
		if err := tx.Model(&ReleaseMB{}).Where("album_id = ?", sourceID).Update(
			"album_id", targetID,
		).Error; err != nil {
			return nil, fmt.Errorf("迁移源专辑 MB 候选缓存失败: %w", err)
		}
	}

	// 统计并迁移 pending_album_work_item.resolved_album_id
	if err := tx.Model(&PendingAlbumWorkItem{}).Where(
		"resolved_album_id = ?", sourceID,
	).Count(&report.PendingWorkItemsUpdated).Error; err != nil {
		return nil, fmt.Errorf("统计待归因工单引用失败: %w", err)
	}
	if !dryRun && report.PendingWorkItemsUpdated > 0 {
		if err := tx.Model(&PendingAlbumWorkItem{}).Where("resolved_album_id = ?", sourceID).Update(
			"resolved_album_id", targetID,
		).Error; err != nil {
			return nil, fmt.Errorf("迁移待归因工单引用失败: %w", err)
		}
	}

	// 处理 album_neodb（唯一键为 album_id，若目标已绑定则保留目标）
	var srcNeoDBCount, dstNeoDBCount int64
	_ = tx.Model(&AlbumNeoDB{}).Where("album_id = ?", sourceID).Count(&srcNeoDBCount).Error
	_ = tx.Model(&AlbumNeoDB{}).Where("album_id = ?", targetID).Count(&dstNeoDBCount).Error
	switch {
	case srcNeoDBCount == 0:
		report.AlbumNeoDBAction = "none"
	case dstNeoDBCount > 0:
		report.AlbumNeoDBAction = "keep_target"
	default:
		report.AlbumNeoDBAction = "migrate_to_target"
		if !dryRun {
			if err := tx.Model(&AlbumNeoDB{}).Where("album_id = ?", sourceID).Update(
				"album_id", targetID,
			).Error; err != nil {
				return nil, fmt.Errorf("迁移 NeoDB 绑定失败: %w", err)
			}
		}
	}

	// 处理 album_release_mb
	var srcMBLinkCount, dstMBLinkCount int64
	_ = tx.Model(&AlbumReleaseMB{}).Where("album_id = ?", sourceID).Count(&srcMBLinkCount).Error
	_ = tx.Model(&AlbumReleaseMB{}).Where("album_id = ?", targetID).Count(&dstMBLinkCount).Error
	switch {
	case srcMBLinkCount == 0:
		report.AlbumReleaseMBAction = "none"
	case dstMBLinkCount > 0:
		report.AlbumReleaseMBAction = "keep_target"
	default:
		report.AlbumReleaseMBAction = "migrate_to_target"
		if !dryRun {
			if err := tx.Model(&AlbumReleaseMB{}).Where("album_id = ?", sourceID).Update(
				"album_id", targetID,
			).Error; err != nil {
				return nil, fmt.Errorf("迁移 album_release_mb 绑定失败: %w", err)
			}
		}
	}

	// 计算目标专辑合并后播放数
	var targetActualPlays int64
	if err := tx.Model(&TrackPlayRecord{}).Where("album_id = ?", targetID).Count(&targetActualPlays).Error; err != nil {
		return nil, fmt.Errorf("计算目标专辑流水总数失败: %w", err)
	}
	if dryRun {
		targetActualPlays += report.PlayRecordsMigrated
		report.TargetPlayCountAfter = targetActualPlays
		return report, nil
	}

	// 严格遵守安全红线：不物理 DELETE 源专辑，仅归零 play_count
	if err := tx.Model(&Album{}).Where("id = ?", sourceID).Update("play_count", 0).Error; err != nil {
		return nil, fmt.Errorf("归零源专辑播放数失败: %w", err)
	}
	if err := tx.Model(&Album{}).Where("id = ?", targetID).Update("play_count", targetActualPlays).Error; err != nil {
		return nil, fmt.Errorf("更新目标专辑播放数失败: %w", err)
	}
	report.TargetPlayCountAfter = targetActualPlays

	if err := appendLibraryChangeTx(tx, LibraryEntityAlbum, targetID, LibraryOpUpsert); err != nil {
		return nil, fmt.Errorf("写入目标专辑变更日志失败: %w", err)
	}
	if err := appendLibraryChangeTx(tx, LibraryEntityAlbum, sourceID, LibraryOpUpsert); err != nil {
		return nil, fmt.Errorf("写入源专辑变更日志失败: %w", err)
	}

	// 批量将源专辑下已有 album_alias 迁移至目标专辑，避免旧别名继续指向已归零的源专辑。
	if err := tx.Model(&AlbumAlias{}).
		Where("album_id = ?", sourceID).
		Updates(
			map[string]any{
				"album_id":        targetID,
				"canonical_title": target.Name,
			},
		).Error; err != nil && !strings.Contains(strings.ToLower(err.Error()), "no such table") {
		return nil, fmt.Errorf("迁移源专辑 album_alias 失败: %w", err)
	}

	// 若被合并源专辑与目标专辑标题归一化键不同，自动沉淀 confirmed 专辑别名，防止未来再次产生重复专辑。
	if srcKey, dstKey := common.NormalizeAlbumAliasTitleKey(source.Name), common.NormalizeAlbumAliasTitleKey(target.Name); srcKey != "" && srcKey != dstKey {
		ownerArtist := target.Artist
		if ownerArtist == "" {
			ownerArtist = source.Artist
		}
		if ownerArtist != "" {
			if err := UpsertAlbumAliasTx(
				tx,
				&AlbumAlias{
					AlbumID:        targetID,
					AliasTitle:     source.Name,
					CanonicalTitle: target.Name,
					Source:         AlbumAliasSourceMerge,
					Status:         AlbumAliasStatusConfirmed,
				},
				ownerArtist,
			); err != nil && !strings.Contains(strings.ToLower(err.Error()), "no such table") {
				return nil, fmt.Errorf("沉淀专辑别名失败: %w", err)
			}
		}
	}
	return report, nil
}

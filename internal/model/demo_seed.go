package model

import (
	"context"
	"fmt"
	"strings"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/vincentchyu/sonic-lens/internal/model/seed"
)

// DemoSeedStatus 描述当前数据库是否包含开发者 Top 10 演示数据。
type DemoSeedStatus struct {
	Active      bool   `json:"active"`
	Source      string `json:"source,omitempty"`
	PlayRecords int64  `json:"play_records,omitempty"`
	Albums      int64  `json:"albums,omitempty"`
	Message     string `json:"message,omitempty"`
}

// DemoSeedClearReport 记录一次清理开发者 Top 10 演示数据的删除明细。
type DemoSeedClearReport struct {
	PlayRecordsDeleted int64 `json:"play_records_deleted"`
	AlbumsDeleted      int64 `json:"albums_deleted"`
	TracksDeleted      int64 `json:"tracks_deleted"`
}

// SeedDeveloperTop10IfEmpty 在目标库为空库时（album 与 track_play_records 均为 0 行），
// 自动导入内嵌的开发者 Top 10 唱片演示数据并刷新仪表盘统计快照。
// 已有任意真实数据的数据库会安全跳过，避免污染用户个人库。
func SeedDeveloperTop10IfEmpty(ctx context.Context, db *gorm.DB, logger *zap.Logger) (bool, error) {
	if db == nil {
		return false, nil
	}

	var albumCnt, playCnt int64
	if err := db.WithContext(ctx).Model(&Album{}).Count(&albumCnt).Error; err != nil {
		return false, fmt.Errorf("检查 album 空库状态失败: %w", err)
	}
	if err := db.WithContext(ctx).Model(&TrackPlayRecord{}).Count(&playCnt).Error; err != nil {
		return false, fmt.Errorf("检查 track_play_records 空库状态失败: %w", err)
	}
	if albumCnt > 0 || playCnt > 0 {
		if logger != nil {
			logger.Info("检测到数据库已有数据，跳过开发者 Top 10 演示数据导入",
				zap.Int64("album_count", albumCnt),
				zap.Int64("play_record_count", playCnt),
			)
		}
		return false, nil
	}

	stmts := parseSeedSQLStatements(seed.DeveloperTop10SQL)
	if len(stmts) == 0 {
		return false, nil
	}

	if err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for idx, stmt := range stmts {
			if err := tx.Exec(stmt).Error; err != nil {
				return fmt.Errorf("执行演示种子语句 #%d 失败: %w", idx+1, err)
			}
		}
		return nil
	}); err != nil {
		return false, err
	}

	// 导入完成后刷新 8 张派生统计快照，确保首页热力图与榜单开箱即可见。
	if err := RefreshDashboardStats(ctx); err != nil && logger != nil {
		logger.Warn("演示数据导入后刷新统计快照失败（不影响主数据）", zap.Error(err))
	}

	if logger != nil {
		logger.Info("已为空库自动导入开发者 Top 10 唱片演示数据，希望你会喜欢这些声音",
			zap.Int("statements", len(stmts)),
			zap.String("source", seed.DeveloperTop10Source),
		)
	}
	return true, nil
}

// GetDeveloperDemoSeedStatus 查询库中是否仍存在开发者 Top 10 演示数据，用于向用户展示友好提示。
func GetDeveloperDemoSeedStatus(ctx context.Context) (*DemoSeedStatus, error) {
	db := GetDB()
	if db == nil {
		return &DemoSeedStatus{}, nil
	}
	var playCnt int64
	if err := db.WithContext(ctx).
		Model(&TrackPlayRecord{}).
		Where("source = ?", seed.DeveloperTop10Source).
		Count(&playCnt).Error; err != nil {
		return nil, fmt.Errorf("查询演示数据流水失败: %w", err)
	}
	if playCnt == 0 {
		return &DemoSeedStatus{Active: false}, nil
	}
	var albumCnt int64
	_ = db.WithContext(ctx).
		Model(&Album{}).
		Where("id IN ?", seed.DeveloperTop10AlbumIDs).
		Count(&albumCnt).Error

	return &DemoSeedStatus{
		Active:      true,
		Source:      seed.DeveloperTop10Source,
		PlayRecords: playCnt,
		Albums:      albumCnt,
		Message:     seed.DeveloperTop10Greeting,
	}, nil
}

// ClearDeveloperDemoData 清理开发者 Top 10 演示数据；若用户已产生真实播放记录，仅安全移除演示流水而不误删真实记录。
func ClearDeveloperDemoData(ctx context.Context, db *gorm.DB) (*DemoSeedClearReport, error) {
	if db == nil {
		db = GetDB()
	}
	report := &DemoSeedClearReport{}
	if db == nil {
		return report, nil
	}

	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. 删除所有标记为 Developer Top 10 的播放流水
		res := tx.Where("source = ?", seed.DeveloperTop10Source).Delete(&TrackPlayRecord{})
		if res.Error != nil {
			return fmt.Errorf("删除演示播放流水失败: %w", res.Error)
		}
		report.PlayRecordsDeleted = res.RowsAffected

		// 2. 仅清理不再被任何真实播放流水引用的演示专辑及其关联内容
		for _, albumID := range seed.DeveloperTop10AlbumIDs {
			var realPlays int64
			if err := tx.Model(&TrackPlayRecord{}).Where("album_id = ?", albumID).Count(&realPlays).Error; err != nil {
				return err
			}
			if realPlays > 0 {
				continue
			}

			var trackIDs []int64
			if err := tx.Model(&TrackAlbum{}).Where("album_id = ?", albumID).Pluck("track_id", &trackIDs).Error; err != nil {
				return err
			}
			if len(trackIDs) > 0 {
				_ = tx.Where("track_id IN ?", trackIDs).Delete(&TrackInsight{}).Error
				_ = tx.Where("track_id IN ?", trackIDs).Delete(&TrackLyrics{}).Error
				_ = tx.Where("album_id = ?", albumID).Delete(&TrackAlbum{}).Error
				tRes := tx.Where("id IN ?", trackIDs).Delete(&Track{})
				if tRes.Error != nil {
					return tRes.Error
				}
				report.TracksDeleted += tRes.RowsAffected
			}
			_ = tx.Where("album_id = ?", albumID).Delete(&AlbumInsight{}).Error
			_ = tx.Where("album_id = ?", albumID).Delete(&AlbumNeoDB{}).Error
			_ = tx.Where("album_id = ?", albumID).Delete(&AlbumReleaseMB{}).Error
			aRes := tx.Where("id = ?", albumID).Delete(&Album{})
			if aRes.Error != nil {
				return aRes.Error
			}
			report.AlbumsDeleted += aRes.RowsAffected
		}

		// 3. 若整库已无任何专辑与流水，一并清理演示残留的 release_mb / artist_profile（以封面/头像路径识别）
		var leftAlbums int64
		if err := tx.Model(&Album{}).Count(&leftAlbums).Error; err == nil && leftAlbums == 0 {
			_ = tx.Where("avatar_url LIKE ?", "/static/seed/avatars/%").Delete(&ArtistProfile{}).Error
			_ = tx.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&ReleaseMB{}).Error
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// 重新刷新派生统计快照，确保看板数据同步归零或对齐用户真实记录
	_ = RefreshDashboardStats(ctx)
	return report, nil
}

// parseSeedSQLStatements 按行提取以分号结尾的单行 INSERT 语句（跳过注释与空行）。
func parseSeedSQLStatements(raw string) []string {
	var stmts []string
	for line := range strings.SplitSeq(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "--") {
			continue
		}
		stmts = append(stmts, trimmed)
	}
	return stmts
}

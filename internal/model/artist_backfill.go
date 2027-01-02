package model

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// ArtistBackfillRequest 描述艺术家历史数据纠偏/回填请求。
type ArtistBackfillRequest struct {
	SourceArtist     string `json:"source_artist"`
	TargetArtist     string `json:"target_artist"`
	TargetArtistMBID string `json:"target_artist_mbid"`
	DryRun           bool   `json:"dry_run"`
	SaveAlias        bool   `json:"save_alias"`
	MergeProfile     bool   `json:"merge_profile"`
	RunReconcile     bool   `json:"run_reconcile"`
}

// ArtistBackfillReport 描述艺术家历史纠偏（Dry-Run 预览或实际执行）的影响明细。
type ArtistBackfillReport struct {
	DryRun                        bool     `json:"dry_run"`
	SourceArtist                  string   `json:"source_artist"`
	TargetArtist                  string   `json:"target_artist"`
	AlbumsRenamed                 int64    `json:"albums_renamed"`
	AlbumsMerged                  int64    `json:"albums_merged"`
	LockedAlbumConflicts          []string `json:"locked_album_conflicts,omitempty"`
	TracksRenamed                 int64    `json:"tracks_renamed"`
	TracksMerged                  int64    `json:"tracks_merged"`
	TracksAlbumArtistUpdated      int64    `json:"tracks_album_artist_updated"`
	PlayRecordsArtistUpdated      int64    `json:"play_records_artist_updated"`
	PlayRecordsAlbumArtistUpdated int64    `json:"play_records_album_artist_updated"`
	FavoriteEventsUpdated         int64    `json:"favorite_events_updated"`
	FavoriteEventsAlbumArtist     int64    `json:"favorite_events_album_artist_updated"`
	TrackLyricsUpdated            int64    `json:"track_lyrics_updated"`
	TrackLyricsSkippedConflicts   int64    `json:"track_lyrics_skipped_conflicts"`
	TrackInsightsUpdated          int64    `json:"track_insights_updated"`
	AlbumInsightsUpdated          int64    `json:"album_insights_updated"`
	PendingWorkItemsUpdated       int64    `json:"pending_work_items_updated"`
	ArtistProfileAction           string   `json:"artist_profile_action"`
	AliasSaved                    bool     `json:"alias_saved"`
}

// BackfillArtistName 在单事务内将历史表中的源艺术家名安全纠偏为目标规范名：
// 无冲突直接改名，撞到同名专辑/曲目复用安全合并（绝不物理 DELETE 事实表）。
func BackfillArtistName(ctx context.Context, req ArtistBackfillRequest) (*ArtistBackfillReport, error) {
	source := strings.TrimSpace(req.SourceArtist)
	target := strings.TrimSpace(req.TargetArtist)
	if source == "" || target == "" {
		return nil, errors.New("source_artist 与 target_artist 不能为空")
	}
	if source == target {
		return nil, errors.New("source_artist 与 target_artist 不能相同")
	}

	report := &ArtistBackfillReport{
		DryRun:              req.DryRun,
		SourceArtist:        source,
		TargetArtist:        target,
		ArtistProfileAction: "none",
	}

	err := InTx(
		ctx, func(tx *gorm.DB) error {
			if err := backfillAlbumsTx(tx, source, target, req.DryRun, report); err != nil {
				return err
			}
			if err := backfillTracksTx(tx, source, target, req.DryRun, report); err != nil {
				return err
			}
			if err := backfillRecordsAndContentTx(tx, source, target, req.DryRun, report); err != nil {
				return err
			}
			if req.MergeProfile {
				if err := backfillArtistProfileTx(
					tx, source, target, strings.TrimSpace(req.TargetArtistMBID), req.DryRun, report,
				); err != nil {
					return err
				}
			}
			return nil
		},
	)
	if err != nil {
		return nil, err
	}
	return report, nil
}

func backfillAlbumsTx(tx *gorm.DB, source, target string, dryRun bool, report *ArtistBackfillReport) error {
	var srcAlbums []Album
	if err := tx.Where("artist = ?", source).Order("id ASC").Find(&srcAlbums).Error; err != nil {
		return fmt.Errorf("查询源艺术家专辑失败: %w", err)
	}
	for _, src := range srcAlbums {
		var dst Album
		err := tx.Where(
			"artist = ? AND name = ? AND COALESCE(name_subtitle, '') = ? AND COALESCE(release_date, '') = ?",
			target, src.Name, src.NameSubtitle, src.ReleaseDate,
		).First(&dst).Error
		if err == nil && dst.ID != src.ID {
			if src.SyncStatus == 4 || dst.SyncStatus == 4 {
				report.LockedAlbumConflicts = append(
					report.LockedAlbumConflicts,
					fmt.Sprintf("%s (#%d ↔ #%d)", src.Name, src.ID, dst.ID),
				)
				continue
			}
			if _, mergeErr := MergeAlbumsTx(tx, src.ID, dst.ID, dryRun); mergeErr != nil {
				return fmt.Errorf("安全合并专辑 %s (#%d → #%d) 失败: %w", src.Name, src.ID, dst.ID, mergeErr)
			}
			report.AlbumsMerged++
			continue
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("检索目标同名专辑失败: %w", err)
		}
		report.AlbumsRenamed++
		if !dryRun {
			if err := tx.Model(&Album{}).Where("id = ?", src.ID).Update("artist", target).Error; err != nil {
				return fmt.Errorf("更新专辑 #%d 艺术家失败: %w", src.ID, err)
			}
			if err := appendLibraryChangeTx(tx, LibraryEntityAlbum, src.ID, LibraryOpUpsert); err != nil {
				return err
			}
		}
	}
	return nil
}

func backfillTracksTx(tx *gorm.DB, source, target string, dryRun bool, report *ArtistBackfillReport) error {
	var srcTracks []Track
	if err := tx.Where("artist = ?", source).Order("id ASC").Find(&srcTracks).Error; err != nil {
		return fmt.Errorf("查询源艺术家曲目失败: %w", err)
	}
	for _, src := range srcTracks {
		var dst Track
		err := tx.Where(
			"artist = ? AND album = ? AND COALESCE(album_subtitle, '') = ? AND track = ? AND disc_number = ? AND track_number = ?",
			target, src.Album, src.AlbumSubtitle, src.Track, src.DiscNumber, src.TrackNumber,
		).First(&dst).Error
		if err == nil && dst.ID != src.ID {
			if _, mergeErr := MergeTracksTx(tx, src.ID, dst.ID, dryRun); mergeErr != nil {
				return fmt.Errorf("安全合并曲目 %s (#%d → #%d) 失败: %w", src.Track, src.ID, dst.ID, mergeErr)
			}
			report.TracksMerged++
			continue
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("检索目标同名曲目失败: %w", err)
		}
		report.TracksRenamed++
		if !dryRun {
			updates := map[string]any{"artist": target}
			if src.AlbumArtist == source {
				updates["album_artist"] = target
			}
			if err := tx.Model(&Track{}).Where("id = ?", src.ID).Updates(updates).Error; err != nil {
				return fmt.Errorf("更新曲目 #%d 艺术家失败: %w", src.ID, err)
			}
			if err := appendLibraryChangeTx(tx, LibraryEntityTrack, src.ID, LibraryOpUpsert); err != nil {
				return err
			}
		}
	}

	// 处理 artist 已不同但 album_artist 仍是旧名的残余曲目。
	if err := tx.Model(&Track{}).Where("artist <> ? AND album_artist = ?", target, source).
		Count(&report.TracksAlbumArtistUpdated).Error; err != nil {
		return err
	}
	if !dryRun && report.TracksAlbumArtistUpdated > 0 {
		if err := tx.Model(&Track{}).Where("artist <> ? AND album_artist = ?", target, source).
			Update("album_artist", target).Error; err != nil {
			return fmt.Errorf("更新曲目专辑艺术家失败: %w", err)
		}
	}
	return nil
}

func backfillRecordsAndContentTx(tx *gorm.DB, source, target string, dryRun bool, report *ArtistBackfillReport) error {
	// 1. track_play_records
	if err := tx.Model(&TrackPlayRecord{}).Where(
		"artist = ?", source,
	).Count(&report.PlayRecordsArtistUpdated).Error; err != nil {
		return err
	}
	if !dryRun && report.PlayRecordsArtistUpdated > 0 {
		if err := tx.Model(&TrackPlayRecord{}).Where("artist = ?", source).Update("artist", target).Error; err != nil {
			return err
		}
	}
	if err := tx.Model(&TrackPlayRecord{}).Where(
		"album_artist = ?", source,
	).Count(&report.PlayRecordsAlbumArtistUpdated).Error; err != nil {
		return err
	}
	if !dryRun && report.PlayRecordsAlbumArtistUpdated > 0 {
		if err := tx.Model(&TrackPlayRecord{}).Where("album_artist = ?", source).Update(
			"album_artist", target,
		).Error; err != nil {
			return err
		}
	}

	// 2. track_favorite_event
	if err := tx.Model(&TrackFavoriteEvent{}).Where(
		"artist = ?", source,
	).Count(&report.FavoriteEventsUpdated).Error; err != nil {
		return err
	}
	if !dryRun && report.FavoriteEventsUpdated > 0 {
		if err := tx.Model(&TrackFavoriteEvent{}).Where("artist = ?", source).Update(
			"artist", target,
		).Error; err != nil {
			return err
		}
	}
	if err := tx.Model(&TrackFavoriteEvent{}).Where(
		"album_artist = ?", source,
	).Count(&report.FavoriteEventsAlbumArtist).Error; err != nil {
		return err
	}
	if !dryRun && report.FavoriteEventsAlbumArtist > 0 {
		if err := tx.Model(&TrackFavoriteEvent{}).Where("album_artist = ?", source).Update(
			"album_artist", target,
		).Error; err != nil {
			return err
		}
	}

	// 3. track_lyrics（按唯一索引 (artist, album, track) 逐条避冲突）
	var srcLyrics []TrackLyrics
	if err := tx.Where("artist = ?", source).Find(&srcLyrics).Error; err != nil {
		return err
	}
	for _, row := range srcLyrics {
		var cnt int64
		if err := tx.Model(&TrackLyrics{}).
			Where("artist = ? AND album = ? AND track = ?", target, row.Album, row.Track).
			Count(&cnt).Error; err != nil {
			return err
		}
		if cnt > 0 {
			report.TrackLyricsSkippedConflicts++
			continue
		}
		report.TrackLyricsUpdated++
		if !dryRun {
			if err := tx.Model(&TrackLyrics{}).Where("id = ?", row.ID).Update("artist", target).Error; err != nil {
				return err
			}
		}
	}

	// 4. track_insight & album_insight
	if err := tx.Model(&TrackInsight{}).Where(
		"artist = ?", source,
	).Count(&report.TrackInsightsUpdated).Error; err != nil {
		return err
	}
	if !dryRun && report.TrackInsightsUpdated > 0 {
		if err := tx.Model(&TrackInsight{}).Where("artist = ?", source).Update("artist", target).Error; err != nil {
			return err
		}
	}
	if err := tx.Model(&AlbumInsight{}).Where(
		"artist = ?", source,
	).Count(&report.AlbumInsightsUpdated).Error; err != nil {
		return err
	}
	if !dryRun && report.AlbumInsightsUpdated > 0 {
		if err := tx.Model(&AlbumInsight{}).Where("artist = ?", source).Update("artist", target).Error; err != nil {
			return err
		}
	}

	// 5. pending_album_work_item（同步重算 normalized_identity_key，避免纠偏后工单与聚合键脱节）
	var workItems []PendingAlbumWorkItem
	if err := tx.Where("artist = ? OR album_artist = ?", source, source).Find(&workItems).Error; err != nil {
		return err
	}
	report.PendingWorkItemsUpdated = int64(len(workItems))
	if !dryRun && len(workItems) > 0 {
		for _, item := range workItems {
			newArtist := item.Artist
			if newArtist == source {
				newArtist = target
			}
			newAlbumArtist := item.AlbumArtist
			if newAlbumArtist == source {
				newAlbumArtist = target
			}
			newKey := normalizePendingAlbumIdentity(newArtist, newAlbumArtist, item.Album, item.AlbumSubtitle)
			if err := tx.Model(&PendingAlbumWorkItem{}).Where("id = ?", item.ID).Updates(
				map[string]any{
					"artist":                  newArtist,
					"album_artist":            newAlbumArtist,
					"normalized_identity_key": newKey,
				},
			).Error; err != nil {
				return fmt.Errorf("更新待归因工单 #%d 艺术家与身份键失败: %w", item.ID, err)
			}
		}
	}
	return nil
}

func backfillArtistProfileTx(
	tx *gorm.DB, source, target, targetMBID string, dryRun bool, report *ArtistBackfillReport,
) error {
	srcKey := NormalizeArtistProfileKey(source)
	dstKey := NormalizeArtistProfileKey(target)
	if srcKey == "" || dstKey == "" {
		report.ArtistProfileAction = "none"
		return nil
	}

	srcProfile, srcErr := getArtistProfileByNormalizedKeyTx(tx, srcKey)
	if errors.Is(srcErr, gorm.ErrRecordNotFound) {
		report.ArtistProfileAction = "none"
		return nil
	}
	if srcErr != nil {
		return srcErr
	}

	// 繁简或日文汉字同归一化 Key 场景（如 平井坚 → 平井堅）：
	// 不能直接跳过，否则既不会修正展示名，也不会写入关联的 artist_mbid。
	if srcKey == dstKey {
		updates := map[string]any{}
		if srcProfile.ArtistName != target {
			updates["artist_name"] = target
		}
		if strings.TrimSpace(srcProfile.ArtistMBID) == "" && targetMBID != "" {
			updates["artist_mbid"] = targetMBID
		}
		if len(updates) == 0 {
			report.ArtistProfileAction = "none"
			return nil
		}
		report.ArtistProfileAction = "renamed"
		if !dryRun {
			updates["updated_at"] = tx.NowFunc()
			return tx.Model(&ArtistProfile{}).Where("id = ?", srcProfile.ID).Updates(updates).Error
		}
		return nil
	}

	dstProfile, dstErr := getArtistProfileByNormalizedKeyTx(tx, dstKey)
	if errors.Is(dstErr, gorm.ErrRecordNotFound) {
		report.ArtistProfileAction = "renamed"
		if !dryRun {
			updates := map[string]any{
				"artist_name":           target,
				"normalized_artist_key": dstKey,
				"updated_at":            tx.NowFunc(),
			}
			if strings.TrimSpace(srcProfile.ArtistMBID) == "" && targetMBID != "" {
				updates["artist_mbid"] = targetMBID
			}
			return tx.Model(&ArtistProfile{}).Where("id = ?", srcProfile.ID).Updates(updates).Error
		}
		return nil
	}
	if dstErr != nil {
		return dstErr
	}

	report.ArtistProfileAction = "merged_deleted_source"
	if !dryRun {
		updates := map[string]any{}
		if strings.TrimSpace(dstProfile.ArtistMBID) == "" {
			if mbid := cmp.Or(strings.TrimSpace(srcProfile.ArtistMBID), targetMBID); mbid != "" {
				updates["artist_mbid"] = mbid
			}
		}
		if strings.TrimSpace(dstProfile.AvatarURL) == "" && strings.TrimSpace(srcProfile.AvatarURL) != "" {
			updates["avatar_url"] = strings.TrimSpace(srcProfile.AvatarURL)
			updates["avatar_mime"] = cmp.Or(strings.TrimSpace(srcProfile.AvatarMime), dstProfile.AvatarMime)
			updates["avatar_object_key"] = cmp.Or(
				strings.TrimSpace(srcProfile.AvatarObjectKey), dstProfile.AvatarObjectKey,
			)
		}
		if len(updates) > 0 {
			updates["updated_at"] = tx.NowFunc()
			if err := tx.Model(&ArtistProfile{}).Where("id = ?", dstProfile.ID).Updates(updates).Error; err != nil {
				return err
			}
		}
		return tx.Where("id = ?", srcProfile.ID).Delete(&ArtistProfile{}).Error
	}
	return nil
}

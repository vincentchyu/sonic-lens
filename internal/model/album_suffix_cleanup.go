package model

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/vincentchyu/sonic-lens/common"
)

// AlbumSuffixConflictItem 描述清洗过程中因唯一索引冲突而跳过、迁移引用或合并去重的明细样本。
type AlbumSuffixConflictItem struct {
	Table      string `json:"table"`
	SourceID   int64  `json:"source_id"`
	TargetID   int64  `json:"target_id,omitempty"`
	Artist     string `json:"artist"`
	DirtyAlbum string `json:"dirty_album"`
	CleanAlbum string `json:"clean_album"`
	Track      string `json:"track,omitempty"`
	Reason     string `json:"reason"`
}

// AlbumSuffixCleanupReport 描述全站专辑发行类型后缀存量清洗与对账结果。
type AlbumSuffixCleanupReport struct {
	Apply                  bool                                      `json:"apply"`
	TrackScanned           int64                                     `json:"track_scanned"`
	TrackUpdated           int64                                     `json:"track_updated"`
	TrackConflicts         int64                                     `json:"track_conflicts"`
	TrackRefsMigrated      int64                                     `json:"track_refs_migrated"`
	LyricsScanned          int64                                     `json:"lyrics_scanned"`
	LyricsUpdated          int64                                     `json:"lyrics_updated"`
	LyricsMerged           int64                                     `json:"lyrics_merged"`
	LyricsTrackIDBackfill  int64                                     `json:"lyrics_track_id_backfill"`
	PlayRecordsScanned     int64                                     `json:"play_records_scanned"`
	PlayRecordsUpdated     int64                                     `json:"play_records_updated"`
	PlayRecordsReconciled  *RepairAndReconcileTrackPlayRecordsReport `json:"play_records_reconciled,omitempty"`
	TrackInsightScanned    int64                                     `json:"track_insight_scanned"`
	TrackInsightUpdated    int64                                     `json:"track_insight_updated"`
	AlbumInsightScanned    int64                                     `json:"album_insight_scanned"`
	AlbumInsightUpdated    int64                                     `json:"album_insight_updated"`
	InsightJobScanned      int64                                     `json:"insight_job_scanned"`
	InsightJobUpdated      int64                                     `json:"insight_job_updated"`
	FavoriteEventScanned   int64                                     `json:"favorite_event_scanned"`
	FavoriteEventUpdated   int64                                     `json:"favorite_event_updated"`
	PendingWorkItemScanned int64                                     `json:"pending_work_item_scanned"`
	PendingWorkItemUpdated int64                                     `json:"pending_work_item_updated"`
	ConflictSamples        []AlbumSuffixConflictItem                 `json:"conflict_samples,omitempty"`
}

const maxCleanupConflictSamples = 50

func (r *AlbumSuffixCleanupReport) addConflictSample(item AlbumSuffixConflictItem) {
	if len(r.ConflictSamples) >= maxCleanupConflictSamples {
		return
	}
	r.ConflictSamples = append(r.ConflictSamples, item)
}

func cleanupTableAvailable(tx *gorm.DB, modelPtr any) bool {
	if tx == nil {
		return false
	}
	if tx.Dialector != nil && tx.Dialector.Name() == "sqlite" {
		return tx.Migrator().HasTable(modelPtr)
	}
	return true
}

func buildTrackIdentityLookupKey(
	artist, album, subtitle, track string, discNumber, trackNumber int8,
) string {
	return strings.ToLower(normalizeTrackStorageText(artist)) +
		"\x00" + strings.ToLower(normalizeTrackStorageText(album)) +
		"\x00" + strings.ToLower(normalizeTrackStorageText(subtitle)) +
		"\x00" + strings.ToLower(normalizeTrackStorageText(track)) +
		fmt.Sprintf("\x00%d\x00%d", discNumber, trackNumber)
}

func buildLyricsTripleLookupKey(artist, album, track string) string {
	return strings.ToLower(normalizeTrackStorageText(artist)) +
		"\x00" + strings.ToLower(normalizeTrackStorageText(album)) +
		"\x00" + strings.ToLower(normalizeTrackStorageText(track))
}

// CleanAlbumReleaseTypeSuffixes 扫描并清洗全站各业务表中残留的 " - EP"/" - Single"/" - LP" 后缀。
// 默认 apply=false 仅执行只读审计与预演；apply=true 时在单一事务中落库并触发播放流水对账。
func CleanAlbumReleaseTypeSuffixes(ctx context.Context, apply bool) (*AlbumSuffixCleanupReport, error) {
	db := GetDB()
	if db == nil {
		return nil, errors.New("database is not initialized")
	}

	report := &AlbumSuffixCleanupReport{Apply: apply}
	run := func(tx *gorm.DB) error {
		trackMigrationMap, err := cleanTracksAlbumSuffixTx(tx, apply, report)
		if err != nil {
			return fmt.Errorf("clean track album suffix: %w", err)
		}
		if err := cleanTrackLyricsAlbumSuffixTx(tx, apply, trackMigrationMap, report); err != nil {
			return fmt.Errorf("clean track_lyrics album suffix: %w", err)
		}
		if err := cleanPlayRecordsAlbumSuffixTx(tx, apply, report); err != nil {
			return fmt.Errorf("clean track_play_records album suffix: %w", err)
		}
		if err := cleanSimpleAlbumColumnTx[TrackInsight](
			tx, apply, "album",
			func(r *TrackInsight) (int64, string) { return r.ID, r.Album },
			&report.TrackInsightScanned, &report.TrackInsightUpdated,
		); err != nil {
			return fmt.Errorf("clean track_insight album suffix: %w", err)
		}
		if err := cleanSimpleAlbumColumnTx[AlbumInsight](
			tx, apply, "album",
			func(r *AlbumInsight) (int64, string) { return r.ID, r.Album },
			&report.AlbumInsightScanned, &report.AlbumInsightUpdated,
		); err != nil {
			return fmt.Errorf("clean album_insight album suffix: %w", err)
		}
		if err := cleanInsightJobsAlbumSuffixTx(tx, apply, report); err != nil {
			return fmt.Errorf("clean insight_job album suffix: %w", err)
		}
		if err := cleanSimpleAlbumColumnTx[TrackFavoriteEvent](
			tx, apply, "album",
			func(r *TrackFavoriteEvent) (int64, string) { return r.ID, r.Album },
			&report.FavoriteEventScanned, &report.FavoriteEventUpdated,
		); err != nil {
			return fmt.Errorf("clean track_favorite_event album suffix: %w", err)
		}
		if err := cleanPendingWorkItemsAlbumSuffixTx(tx, apply, report); err != nil {
			return fmt.Errorf("clean pending_album_work_item album suffix: %w", err)
		}
		if apply {
			reconcileReport, err := RepairAndReconcileTrackPlayRecordsTx(tx)
			if err != nil {
				return fmt.Errorf("reconcile track_play_records after cleanup: %w", err)
			}
			report.PlayRecordsReconciled = reconcileReport
		}
		return nil
	}

	if apply {
		if err := db.WithContext(ctx).Transaction(run); err != nil {
			return nil, err
		}
		return report, nil
	}

	if err := run(db.WithContext(ctx)); err != nil {
		return nil, err
	}
	return report, nil
}

func cleanTracksAlbumSuffixTx(
	tx *gorm.DB, apply bool, report *AlbumSuffixCleanupReport,
) (map[int64]int64, error) {
	migrationMap := make(map[int64]int64)
	if !cleanupTableAvailable(tx, &Track{}) {
		return migrationMap, nil
	}

	var rows []*Track
	if err := tx.Where("album LIKE ?", "% - %").Order("id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}

	// 在 dry-run 与批内处理时跟踪已经占据的干净身份键，保证预览与落库统计一致。
	claimedKeys := make(map[string]int64)
	for _, row := range rows {
		cleanAlbum, rt := normalizeAlbumTitleForStorage(row.Album)
		if rt == "" || cleanAlbum == "" || cleanAlbum == row.Album {
			continue
		}
		report.TrackScanned++

		normArtist := normalizeTrackStorageText(row.Artist)
		normSubtitle := normalizeTrackStorageText(row.AlbumSubtitle)
		normTrack := normalizeTrackStorageText(row.Track)
		identityKey := buildTrackIdentityLookupKey(normArtist, cleanAlbum, normSubtitle, normTrack, row.DiscNumber, row.TrackNumber)

		var targetID int64
		if existingClaimedID, ok := claimedKeys[identityKey]; ok && existingClaimedID != row.ID {
			targetID = existingClaimedID
		} else {
			var existing Track
			err := tx.Where(
				"id <> ? AND LOWER(artist) = LOWER(?) AND LOWER(album) = LOWER(?) AND COALESCE(album_subtitle, '') = ? AND LOWER(track) = LOWER(?) AND disc_number = ? AND track_number = ?",
				row.ID, normArtist, cleanAlbum, normSubtitle, normTrack, row.DiscNumber, row.TrackNumber,
			).Order("id ASC").First(&existing).Error
			if err == nil {
				targetID = existing.ID
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, err
			}
		}

		if targetID > 0 {
			report.TrackConflicts++
			migrationMap[row.ID] = targetID
			report.addConflictSample(
				AlbumSuffixConflictItem{
					Table:      "track",
					SourceID:   row.ID,
					TargetID:   targetID,
					Artist:     row.Artist,
					DirtyAlbum: row.Album,
					CleanAlbum: cleanAlbum,
					Track:      row.Track,
					Reason:     "存在同身份干净曲目，保留原行不删除并迁移关联引用",
				},
			)
			if apply {
				migrated, err := migrateTrackReferencesTx(tx, row.ID, targetID)
				if err != nil {
					return nil, err
				}
				report.TrackRefsMigrated += migrated
			}
			continue
		}

		claimedKeys[identityKey] = row.ID
		if apply {
			if err := tx.Session(&gorm.Session{SkipHooks: true}).
				Model(&Track{}).
				Where("id = ?", row.ID).
				Update("album", cleanAlbum).Error; err != nil {
				return nil, err
			}
			if err := appendLibraryChangeTx(tx, LibraryEntityTrack, row.ID, LibraryOpUpsert); err != nil {
				return nil, err
			}
		}
		report.TrackUpdated++
	}

	return migrationMap, nil
}

func migrateTrackReferencesTx(tx *gorm.DB, fromTrackID, toTrackID int64) (int64, error) {
	if fromTrackID <= 0 || toTrackID <= 0 || fromTrackID == toTrackID {
		return 0, nil
	}
	var total int64

	if cleanupTableAvailable(tx, &TrackPlayRecord{}) {
		res := tx.Model(&TrackPlayRecord{}).
			Where("resolved_track_id = ?", fromTrackID).
			Update("resolved_track_id", toTrackID)
		if res.Error != nil {
			return total, res.Error
		}
		total += res.RowsAffected
	}
	if cleanupTableAvailable(tx, &TrackInsight{}) {
		res := tx.Model(&TrackInsight{}).
			Where("track_id = ?", fromTrackID).
			Update("track_id", toTrackID)
		if res.Error != nil {
			return total, res.Error
		}
		total += res.RowsAffected
	}
	if cleanupTableAvailable(tx, &TrackFavoriteEvent{}) {
		res := tx.Model(&TrackFavoriteEvent{}).
			Where("resolved_track_id = ?", fromTrackID).
			Update("resolved_track_id", toTrackID)
		if res.Error != nil {
			return total, res.Error
		}
		total += res.RowsAffected
	}
	if cleanupTableAvailable(tx, &TrackLyrics{}) {
		res := tx.Model(&TrackLyrics{}).
			Where("track_id = ?", fromTrackID).
			Update("track_id", toTrackID)
		if res.Error != nil {
			return total, res.Error
		}
		total += res.RowsAffected
	}
	return total, nil
}

func cleanTrackLyricsAlbumSuffixTx(
	tx *gorm.DB, apply bool, trackMigrationMap map[int64]int64, report *AlbumSuffixCleanupReport,
) error {
	if !cleanupTableAvailable(tx, &TrackLyrics{}) {
		return nil
	}

	var rows []*TrackLyrics
	if err := tx.Where("album LIKE ?", "% - %").Order("id ASC").Find(&rows).Error; err != nil {
		return err
	}

	claimedTriples := make(map[string]int64)
	for _, row := range rows {
		cleanAlbum, rt := normalizeAlbumTitleForStorage(row.Album)
		if rt == "" || cleanAlbum == "" || cleanAlbum == row.Album {
			continue
		}
		report.LyricsScanned++

		normArtist := normalizeTrackStorageText(row.Artist)
		normTrack := normalizeTrackStorageText(row.Track)
		tripleKey := buildLyricsTripleLookupKey(normArtist, cleanAlbum, normTrack)

		effectiveTrackID := row.TrackID
		if mappedID, ok := trackMigrationMap[row.TrackID]; ok && mappedID > 0 {
			effectiveTrackID = mappedID
		}

		var targetRow TrackLyrics
		var hasTarget bool
		if claimedID, ok := claimedTriples[tripleKey]; ok && claimedID != row.ID {
			if apply {
				if err := tx.First(&targetRow, claimedID).Error; err != nil {
					return err
				}
			} else {
				targetRow.ID = claimedID
			}
			hasTarget = true
		} else {
			err := tx.Where(
				"id <> ? AND LOWER(artist) = LOWER(?) AND LOWER(album) = LOWER(?) AND LOWER(track) = LOWER(?)",
				row.ID, normArtist, cleanAlbum, normTrack,
			).Order("id ASC").First(&targetRow).Error
			if err == nil {
				hasTarget = true
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}

		if hasTarget {
			report.LyricsMerged++
			report.addConflictSample(
				AlbumSuffixConflictItem{
					Table:      "track_lyrics",
					SourceID:   row.ID,
					TargetID:   targetRow.ID,
					Artist:     row.Artist,
					DirtyAlbum: row.Album,
					CleanAlbum: cleanAlbum,
					Track:      row.Track,
					Reason:     "存在同三元组歌词缓存，合并 track_id/歌词后清理冗余缓存行",
				},
			)
			if apply {
				targetUpdates := map[string]any{}
				if targetRow.TrackID == 0 {
					backfillID := effectiveTrackID
					if backfillID == 0 {
						backfillID = lookupTrackIDByTripleTx(tx, normArtist, cleanAlbum, normTrack)
					}
					if backfillID > 0 {
						targetUpdates["track_id"] = backfillID
						report.LyricsTrackIDBackfill++
					}
				}
				if strings.TrimSpace(targetRow.LyricsOriginal) == "" && strings.TrimSpace(row.LyricsOriginal) != "" {
					targetUpdates["lyrics_original"] = row.LyricsOriginal
					targetUpdates["lyrics_source"] = row.LyricsSource
					targetUpdates["lang_code"] = row.LangCode
					targetUpdates["synced"] = row.Synced
				}
				if len(targetUpdates) > 0 {
					if err := tx.Model(&TrackLyrics{}).Where("id = ?", targetRow.ID).Updates(targetUpdates).Error; err != nil {
						return err
					}
				}
				// track_lyrics 为可重建的歌词缓存表，唯一索引要求合并后移除冗余脏缓存行。
				if err := tx.Delete(&TrackLyrics{}, row.ID).Error; err != nil {
					return err
				}
			}
			continue
		}

		claimedTriples[tripleKey] = row.ID
		if apply {
			updates := map[string]any{"album": cleanAlbum}
			if effectiveTrackID == 0 {
				effectiveTrackID = lookupTrackIDByTripleTx(tx, normArtist, cleanAlbum, normTrack)
			}
			if effectiveTrackID > 0 && effectiveTrackID != row.TrackID {
				updates["track_id"] = effectiveTrackID
				report.LyricsTrackIDBackfill++
			}
			if err := tx.Model(&TrackLyrics{}).Where("id = ?", row.ID).Updates(updates).Error; err != nil {
				return err
			}
		}
		report.LyricsUpdated++
	}

	return nil
}

func lookupTrackIDByTripleTx(tx *gorm.DB, artist, cleanAlbum, track string) int64 {
	if !cleanupTableAvailable(tx, &Track{}) {
		return 0
	}
	var matched Track
	err := tx.Select("id").
		Where(
			"LOWER(artist) = LOWER(?) AND LOWER(album) = LOWER(?) AND LOWER(track) = LOWER(?)",
			artist, cleanAlbum, track,
		).
		Order("play_count DESC, id ASC").
		First(&matched).Error
	if err != nil {
		return 0
	}
	return matched.ID
}

func cleanPlayRecordsAlbumSuffixTx(tx *gorm.DB, apply bool, report *AlbumSuffixCleanupReport) error {
	if !cleanupTableAvailable(tx, &TrackPlayRecord{}) {
		return nil
	}

	var rows []*TrackPlayRecord
	if err := tx.Where("album LIKE ?", "% - %").Order("id ASC").Find(&rows).Error; err != nil {
		return err
	}

	for _, row := range rows {
		cleanAlbum, rt := normalizeAlbumTitleForStorage(row.Album)
		if rt == "" || cleanAlbum == "" || cleanAlbum == row.Album {
			continue
		}
		report.PlayRecordsScanned++

		if apply {
			updates := map[string]any{"album": cleanAlbum}
			if row.ReleaseType == "" || row.ReleaseType == "album" {
				updates["release_type"] = rt
			}
			if err := tx.Model(&TrackPlayRecord{}).Where("id = ?", row.ID).Updates(updates).Error; err != nil {
				return err
			}
		}
		report.PlayRecordsUpdated++
	}

	return nil
}

func cleanSimpleAlbumColumnTx[T any](
	tx *gorm.DB,
	apply bool,
	albumColumn string,
	extract func(*T) (int64, string),
	scanned, updated *int64,
) error {
	var zero T
	if !cleanupTableAvailable(tx, &zero) {
		return nil
	}

	var rows []*T
	if err := tx.Where(albumColumn+" LIKE ?", "% - %").Order("id ASC").Find(&rows).Error; err != nil {
		return err
	}

	for _, row := range rows {
		id, rawAlbum := extract(row)
		cleanAlbum, rt := normalizeAlbumTitleForStorage(rawAlbum)
		if rt == "" || cleanAlbum == "" || cleanAlbum == rawAlbum {
			continue
		}
		*scanned++

		if apply {
			if err := tx.Model(&zero).Where("id = ?", id).Update(albumColumn, cleanAlbum).Error; err != nil {
				return err
			}
		}
		*updated++
	}

	return nil
}

func cleanInsightJobsAlbumSuffixTx(tx *gorm.DB, apply bool, report *AlbumSuffixCleanupReport) error {
	if !cleanupTableAvailable(tx, &InsightJob{}) {
		return nil
	}

	var rows []*InsightJob
	if err := tx.Where("album LIKE ?", "% - %").Order("created_at ASC, id ASC").Find(&rows).Error; err != nil {
		return err
	}

	for _, row := range rows {
		cleanAlbum, rt := normalizeAlbumTitleForStorage(row.Album)
		if rt == "" || cleanAlbum == "" || cleanAlbum == row.Album {
			continue
		}
		report.InsightJobScanned++

		if apply {
			updates := map[string]any{"album": cleanAlbum}
			if row.AnalysisTargetType == common.AnalysisTargetTypeTrack {
				updates["target_key"] = BuildTrackInsightJobTargetKey(
					row.Artist,
					cleanAlbum,
					row.Track,
					row.TrackNumber,
					row.DiscNumber,
				)
			}
			if err := tx.Model(&InsightJob{}).Where("id = ?", row.ID).Updates(updates).Error; err != nil {
				return err
			}
		}
		report.InsightJobUpdated++
	}

	return nil
}

func cleanPendingWorkItemsAlbumSuffixTx(tx *gorm.DB, apply bool, report *AlbumSuffixCleanupReport) error {
	if !cleanupTableAvailable(tx, &PendingAlbumWorkItem{}) {
		return nil
	}

	var rows []*PendingAlbumWorkItem
	if err := tx.Where("album LIKE ?", "% - %").Order("id ASC").Find(&rows).Error; err != nil {
		return err
	}

	for _, row := range rows {
		cleanAlbum, rt := normalizeAlbumTitleForStorage(row.Album)
		if rt == "" || cleanAlbum == "" || cleanAlbum == row.Album {
			continue
		}
		report.PendingWorkItemScanned++

		if apply {
			updates := map[string]any{
				"album":                   cleanAlbum,
				"normalized_identity_key": normalizePendingAlbumIdentity(row.Artist, row.AlbumArtist, cleanAlbum, row.AlbumSubtitle),
			}
			if err := tx.Model(&PendingAlbumWorkItem{}).Where("id = ?", row.ID).Updates(updates).Error; err != nil {
				return err
			}
		}
		report.PendingWorkItemUpdated++
	}

	return nil
}

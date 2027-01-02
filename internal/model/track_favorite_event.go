package model

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/vincentchyu/sonic-lens/common"
)

// TrackFavoriteEvent 对应收藏事件表，用于“先记事件，再归因回填”。
type TrackFavoriteEvent struct {
	ID                   int64                          `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	Source               string                         `gorm:"column:source;type:varchar(64);not null;index:idx_tfe_source" json:"source"`
	ProviderFavorite     bool                           `gorm:"column:provider_favorite;type:tinyint(1);not null;default:0" json:"provider_favorite"`
	Artist               string                         `gorm:"column:artist;type:varchar(180);not null;index:idx_tfe_identity_subtitle" json:"artist"`
	Album                string                         `gorm:"column:album;type:varchar(180);not null;index:idx_tfe_identity_subtitle" json:"album"`
	AlbumSubtitle        string                         `gorm:"column:album_subtitle;type:varchar(60);index:idx_tfe_identity_subtitle" json:"album_subtitle"`
	Track                string                         `gorm:"column:track;type:varchar(255);not null;index:idx_tfe_identity_subtitle" json:"track"`
	AlbumArtist          string                         `gorm:"column:album_artist;type:varchar(255)" json:"album_artist"`
	TrackNumber          int8                           `gorm:"column:track_number;type:tinyint;index:idx_tfe_identity_subtitle" json:"track_number"`
	DiscNumber           int8                           `gorm:"column:disc_number;type:tinyint;default:1;index:idx_tfe_identity_subtitle" json:"disc_number"`
	MusicBrainzID        string                         `gorm:"column:music_brainz_id;type:varchar(255)" json:"music_brainz_id"`
	Duration             int64                          `gorm:"column:duration;type:bigint" json:"duration"`
	BundleID             string                         `gorm:"column:bundle_id;type:varchar(255)" json:"bundle_id"`
	UniqueID             string                         `gorm:"column:unique_id;type:varchar(255)" json:"unique_id"`
	ResolvedTrackID      int64                          `gorm:"column:resolved_track_id;type:bigint;default:0;index:idx_tfe_resolved_track_id" json:"resolved_track_id"`
	ResolutionStatus     string                         `gorm:"column:resolution_status;type:varchar(32);not null;default:'pending';index:idx_tfe_resolution_status" json:"resolution_status"`
	ResolutionConfidence common.TrackMetadataConfidence `gorm:"column:resolution_confidence;type:tinyint;default:0" json:"resolution_confidence"`
	Applied              bool                           `gorm:"column:applied;type:tinyint(1);not null;default:0;index:idx_tfe_applied" json:"applied"`
	CreatedAt            time.Time                      `gorm:"column:created_at;type:timestamp;default:CURRENT_TIMESTAMP" json:"created_at"`
	UpdatedAt            time.Time                      `gorm:"column:updated_at;type:timestamp;default:CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP" json:"updated_at"`
}

// TrackFavoritePendingSnapshot 描述同一首歌当前尚未归因完成的收藏意图。
type TrackFavoritePendingSnapshot struct {
	AppleMusicKnown      bool `json:"-"`
	AppleMusicFavorite   bool `json:"-"`
	LastFmKnown          bool `json:"-"`
	LastFmFavorite       bool `json:"-"`
	ListenBrainzKnown    bool `json:"-"`
	ListenBrainzFavorite bool `json:"-"`
}

const (
	TrackFavoriteEventSourceAppleMusic   = "Apple Music"
	TrackFavoriteEventSourceLastFm       = "Last.fm"
	TrackFavoriteEventSourceListenBrainz = "ListenBrainz"

	TrackFavoriteEventResolutionPending    = "pending"
	TrackFavoriteEventResolutionResolved   = "resolved"
	TrackFavoriteEventResolutionUnresolved = "unresolved"
	TrackFavoriteEventResolutionAmbiguous  = "ambiguous"
)

// TableName sets the table name for the TrackFavoriteEvent model.
func (TrackFavoriteEvent) TableName() string {
	return "track_favorite_event"
}

// normalizeTrackFavoriteEventPosition 对齐 track_favorite_event.disc_number 默认值 1，
// 避免 track_number=0 且 disc_number=0 时查询条件与 MySQL 默认落库值错位导致幂等失效。
func normalizeTrackFavoriteEventPosition(trackNumber, discNumber int8) (int8, int8) {
	if discNumber <= 0 {
		discNumber = 1
	}
	return trackNumber, discNumber
}

// normalizeTrackFavoriteEventFields 统一规整收藏事件写入与查询身份字段，保证读写口径一致。
func normalizeTrackFavoriteEventFields(event *TrackFavoriteEvent) {
	if event == nil {
		return
	}
	event.Artist = normalizeTrackStorageText(event.Artist)
	event.Album, _ = normalizeAlbumTitleForStorage(event.Album)
	event.AlbumSubtitle = normalizeTrackStorageText(event.AlbumSubtitle)
	event.Track = normalizeTrackStorageText(event.Track)
	event.AlbumArtist = normalizeTrackStorageText(event.AlbumArtist)
	event.TrackNumber, event.DiscNumber = normalizeTrackFavoriteEventPosition(event.TrackNumber, event.DiscNumber)
}

// CreateTrackFavoriteEvent 创建收藏事件，作为后续归因和回填的上下文。
func CreateTrackFavoriteEvent(ctx context.Context, event *TrackFavoriteEvent) error {
	if event == nil {
		return errors.New("track favorite event is nil")
	}
	normalizeTrackFavoriteEventFields(event)
	if event.ResolutionStatus == "" {
		event.ResolutionStatus = TrackFavoriteEventResolutionPending
	}
	return GetDB().WithContext(ctx).Create(event).Error
}

// GetPendingTrackFavoriteSnapshot 按曲目身份读取尚未归因完成的最新收藏意图。
func GetPendingTrackFavoriteSnapshot(ctx context.Context, identity TrackIdentity) (
	*TrackFavoritePendingSnapshot, error,
) {
	return getPendingTrackFavoriteSnapshotTx(GetDB().WithContext(ctx), identity)
}

func getPendingTrackFavoriteSnapshotTx(
	tx *gorm.DB, identity TrackIdentity,
) (*TrackFavoritePendingSnapshot, error) {
	if tx == nil {
		return nil, gorm.ErrInvalidDB
	}

	identity = normalizeTrackIdentity(identity)
	var events []*TrackFavoriteEvent
	query := tx.Model(&TrackFavoriteEvent{}).
		Where("applied = ?", false).
		Where("artist = ? AND album = ? AND track = ?", identity.Artist, identity.Album, identity.Track).
		Where("COALESCE(album_subtitle, '') = ?", identity.AlbumSubtitle).
		Where(
			"resolution_status IN ?", []string{
				TrackFavoriteEventResolutionPending,
				TrackFavoriteEventResolutionUnresolved,
				TrackFavoriteEventResolutionAmbiguous,
			},
		)

	if identity.TrackNumber > 0 {
		query = query.Where(
			"(track_number = 0 OR (track_number = ? AND (disc_number = 0 OR disc_number = ?)))",
			identity.TrackNumber,
			identity.DiscNumber,
		)
	}

	if err := query.Order("id DESC").Find(&events).Error; err != nil {
		return nil, err
	}

	snapshot := &TrackFavoritePendingSnapshot{}
	for _, event := range events {
		if event == nil {
			continue
		}
		switch event.Source {
		case TrackFavoriteEventSourceAppleMusic, "":
			if !snapshot.AppleMusicKnown {
				snapshot.AppleMusicKnown = true
				snapshot.AppleMusicFavorite = event.ProviderFavorite
			}
		case TrackFavoriteEventSourceLastFm:
			if !snapshot.LastFmKnown {
				snapshot.LastFmKnown = true
				snapshot.LastFmFavorite = event.ProviderFavorite
			}
		case TrackFavoriteEventSourceListenBrainz:
			if !snapshot.ListenBrainzKnown {
				snapshot.ListenBrainzKnown = true
				snapshot.ListenBrainzFavorite = event.ProviderFavorite
			}
		}
		if snapshot.AppleMusicKnown && snapshot.LastFmKnown && snapshot.ListenBrainzKnown {
			break
		}
	}

	return snapshot, nil
}

func getOpenTrackFavoriteEventTx(tx *gorm.DB, candidate *TrackFavoriteEvent) (*TrackFavoriteEvent, error) {
	if tx == nil || candidate == nil {
		return nil, gorm.ErrRecordNotFound
	}

	cleanAlbum, _ := normalizeAlbumTitleForStorage(candidate.Album)
	trackNumber, discNumber := normalizeTrackFavoriteEventPosition(candidate.TrackNumber, candidate.DiscNumber)
	var event TrackFavoriteEvent
	query := tx.Where("source = ? AND provider_favorite = ?", candidate.Source, candidate.ProviderFavorite).
		Where(
			"artist = ? AND album = ? AND track = ?", normalizeTrackStorageText(candidate.Artist), cleanAlbum,
			normalizeTrackStorageText(candidate.Track),
		).
		Where("COALESCE(album_subtitle, '') = ?", normalizeTrackStorageText(candidate.AlbumSubtitle)).
		Where("track_number = ?", trackNumber)
	if discNumber == 1 {
		query = query.Where("disc_number IN ?", []int8{0, 1})
	} else {
		query = query.Where("disc_number = ?", discNumber)
	}
	err := query.
		Where("applied = ?", false).
		Where(
			"resolution_status IN ?", []string{
				TrackFavoriteEventResolutionPending,
				TrackFavoriteEventResolutionUnresolved,
			},
		).
		Order("id DESC").
		First(&event).Error
	if err != nil {
		return nil, err
	}
	return &event, nil
}

func getOrCreateOpenTrackFavoriteEventTx(
	tx *gorm.DB, candidate *TrackFavoriteEvent,
) (*TrackFavoriteEvent, bool, error) {
	if candidate == nil {
		return nil, false, errors.New("track favorite event is nil")
	}
	normalizeTrackFavoriteEventFields(candidate)

	existing, err := getOpenTrackFavoriteEventTx(tx, candidate)
	if err == nil {
		return existing, false, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, err
	}

	if candidate.ResolutionStatus == "" {
		candidate.ResolutionStatus = TrackFavoriteEventResolutionPending
	}
	if err := tx.Create(candidate).Error; err != nil {
		return nil, false, err
	}
	return candidate, true, nil
}

func updateTrackFavoriteEventResolutionTx(
	tx *gorm.DB, eventID, resolvedTrackID int64, status string, confidence common.TrackMetadataConfidence, applied bool,
) error {
	fields := map[string]interface{}{
		"resolution_status":     status,
		"resolution_confidence": confidence,
		"applied":               applied,
	}
	if resolvedTrackID > 0 {
		fields["resolved_track_id"] = resolvedTrackID
	}
	return tx.Model(&TrackFavoriteEvent{}).Where("id = ?", eventID).Updates(fields).Error
}

// ResolvePendingTrackFavoriteEventsByTrackTx 将待归因收藏事件回填到已解析曲目上。
func ResolvePendingTrackFavoriteEventsByTrackTx(
	tx *gorm.DB, resolvedTrack *Track, confidence common.TrackMetadataConfidence,
) error {
	if tx == nil || resolvedTrack == nil || resolvedTrack.ID <= 0 {
		return nil
	}

	cleanAlbum, _ := normalizeAlbumTitleForStorage(resolvedTrack.Album)
	albumCandidates := []string{cleanAlbum}
	artistKey := NormalizeArtistAliasKey(preferredPlaybackAlbumArtist(resolvedTrack.Artist, resolvedTrack.AlbumArtist))
	if artistKey != "" && cleanAlbum != "" {
		var aliasRows []struct {
			AliasTitle string `gorm:"column:alias_title"`
		}
		if err := tx.Table("album_alias").
			Select("album_alias.alias_title").
			Joins("LEFT JOIN album a ON a.id = album_alias.album_id").
			Where(
				"album_alias.status = ? AND album_alias.normalized_artist_key = ? AND (a.name = ? OR album_alias.canonical_title = ?)",
				AlbumAliasStatusConfirmed, artistKey, cleanAlbum, cleanAlbum,
			).
			Find(&aliasRows).Error; err == nil {
			seen := map[string]struct{}{cleanAlbum: {}}
			for _, ar := range aliasRows {
				for _, cand := range []string{
					strings.TrimSpace(ar.AliasTitle), normalizeTrackStorageText(ar.AliasTitle),
				} {
					if cand == "" {
						continue
					}
					if _, dup := seen[cand]; dup {
						continue
					}
					seen[cand] = struct{}{}
					albumCandidates = append(albumCandidates, cand)
				}
			}
		}
	}
	query := tx.Where("applied = ?", false).
		Where(
			"artist = ? AND album IN ? AND track = ?", normalizeTrackStorageText(resolvedTrack.Artist), albumCandidates,
			normalizeTrackStorageText(resolvedTrack.Track),
		).
		Where("COALESCE(album_subtitle, '') = ?", normalizeTrackStorageText(resolvedTrack.AlbumSubtitle)).
		Where(
			"resolution_status IN ?", []string{
				TrackFavoriteEventResolutionPending,
				TrackFavoriteEventResolutionUnresolved,
			},
		).
		Where(
			"(track_number = 0 OR (track_number = ? AND (disc_number = 0 OR disc_number = ?)))",
			resolvedTrack.TrackNumber, resolvedTrack.DiscNumber,
		)

	var events []TrackFavoriteEvent
	if err := query.Order("id ASC").Find(&events).Error; err != nil {
		return err
	}

	for i := range events {
		event := events[i]
		if err := applyTrackFavoriteBySourceTx(tx, resolvedTrack.ID, event.Source, event.ProviderFavorite); err != nil {
			return err
		}
		if err := updateTrackFavoriteEventResolutionTx(
			tx,
			event.ID,
			resolvedTrack.ID,
			TrackFavoriteEventResolutionResolved,
			confidence,
			true,
		); err != nil {
			return err
		}
	}

	return nil
}

// ApplyTrackFavoriteEventsByIDsResult 返回按指定事件列表回填收藏的结果。
type ApplyTrackFavoriteEventsByIDsResult struct {
	AppliedCount int `json:"applied_count"`
}

// ApplyTrackFavoriteEventsByIDs 按指定事件列表尝试回填收藏状态。
func ApplyTrackFavoriteEventsByIDs(ctx context.Context, eventIDs []int64) (
	*ApplyTrackFavoriteEventsByIDsResult, error,
) {
	return applyTrackFavoriteEventsByIDsTx(GetDB().WithContext(ctx), eventIDs)
}

func applyTrackFavoriteEventsByIDsTx(
	tx *gorm.DB, eventIDs []int64,
) (*ApplyTrackFavoriteEventsByIDsResult, error) {
	events, err := GetTrackFavoriteEventsByIDsTx(tx, eventIDs)
	if err != nil {
		return nil, err
	}

	result := &ApplyTrackFavoriteEventsByIDsResult{}
	for _, event := range events {
		if event == nil || event.Applied {
			continue
		}
		canonicalAlbum := event.Album
		var aliasAlbumID int64
		owner := preferredPlaybackAlbumArtist(event.Artist, event.AlbumArtist)
		if owner != "" && strings.TrimSpace(canonicalAlbum) != "" {
			if res, ok := common.ResolveAlbumAlias(owner, canonicalAlbum); ok && res.AlbumID > 0 {
				aliasAlbumID = res.AlbumID
				var dbAlbum struct {
					Name string `gorm:"column:name"`
				}
				if err := tx.Table("album").Select("name").Where(
					"id = ?", res.AlbumID,
				).First(&dbAlbum).Error; err == nil && strings.TrimSpace(dbAlbum.Name) != "" {
					canonicalAlbum = strings.TrimSpace(dbAlbum.Name)
				} else if strings.TrimSpace(res.CanonicalTitle) != "" {
					canonicalAlbum = strings.TrimSpace(res.CanonicalTitle)
				}
			} else if aliasRow, err := FindConfirmedAlbumAliasTx(
				tx, owner, canonicalAlbum,
			); err == nil && aliasRow != nil && aliasRow.AlbumID > 0 {
				aliasAlbumID = aliasRow.AlbumID
				var dbAlbum struct {
					Name string `gorm:"column:name"`
				}
				if err := tx.Table("album").Select("name").Where(
					"id = ?", aliasRow.AlbumID,
				).First(&dbAlbum).Error; err == nil && strings.TrimSpace(dbAlbum.Name) != "" {
					canonicalAlbum = strings.TrimSpace(dbAlbum.Name)
				} else if strings.TrimSpace(aliasRow.CanonicalTitle) != "" {
					canonicalAlbum = strings.TrimSpace(aliasRow.CanonicalTitle)
				}
			}
		}
		trackObj, resolveErr := findTrackByIdentityWithOptions(
			tx,
			TrackIdentity{
				Artist:        event.Artist,
				Album:         canonicalAlbum,
				AlbumSubtitle: event.AlbumSubtitle,
				Track:         event.Track,
				TrackNumber:   event.TrackNumber,
				DiscNumber:    event.DiscNumber,
			},
			trackIdentityResolveOptions{allowLooseNameFallback: event.TrackNumber == 0 || strings.TrimSpace(event.MusicBrainzID) != ""},
		)
		if errors.Is(resolveErr, gorm.ErrRecordNotFound) && event.TrackNumber > 0 {
			// 曲名因繁简/版本后缀未命中时，复用已维护权威专辑（sync_status >= 3）的 track_album 物理位置兜底。
			targetAlbumID := aliasAlbumID
			if targetAlbumID <= 0 && owner != "" && strings.TrimSpace(canonicalAlbum) != "" {
				var matchedAlbums []Album
				if err := tx.Model(&Album{}).
					Select("id, sync_status").
					Where(
						"artist = ? AND name = ? AND COALESCE(name_subtitle, '') = ?",
						owner, normalizeReplayAlbumTitle(canonicalAlbum),
						normalizeTrackStorageText(event.AlbumSubtitle),
					).
					Limit(2).Find(&matchedAlbums).Error; err == nil && len(matchedAlbums) == 1 && matchedAlbums[0].SyncStatus >= 3 {
					targetAlbumID = matchedAlbums[0].ID
				}
			}
			if targetAlbumID > 0 {
				discNum := event.DiscNumber
				if discNum <= 0 {
					discNum = 1
				}
				if ta, taErr := FindTrackAlbumByPositionTx(
					tx, targetAlbumID, event.TrackNumber, discNum,
				); taErr == nil && ta != nil && ta.TrackID > 0 {
					if boundTrack, getErr := GetTrackByIDTx(tx, ta.TrackID); getErr == nil && boundTrack != nil {
						trackObj = boundTrack
						resolveErr = nil
					}
				}
			}
		}
		if resolveErr != nil {
			if errors.Is(resolveErr, gorm.ErrRecordNotFound) {
				if err := updateTrackFavoriteEventResolutionTx(
					tx,
					event.ID,
					0,
					TrackFavoriteEventResolutionUnresolved,
					event.ResolutionConfidence,
					false,
				); err != nil {
					return nil, err
				}
				continue
			}
			return nil, resolveErr
		}
		if err := applyTrackFavoriteBySourceTx(tx, trackObj.ID, event.Source, event.ProviderFavorite); err != nil {
			return nil, err
		}
		if err := updateTrackFavoriteEventResolutionTx(
			tx,
			event.ID,
			trackObj.ID,
			TrackFavoriteEventResolutionResolved,
			common.TrackMetadataConfidenceHigh,
			true,
		); err != nil {
			return nil, err
		}
		result.AppliedCount++
	}

	return result, nil
}

// collectAlbumAliasNamesTx 收集专辑规范名及全部已确认别名（含原文与繁简归一去重），供历史事件扫回放复用。
func collectAlbumAliasNamesTx(tx *gorm.DB, album *Album) []string {
	if tx == nil || album == nil || album.ID <= 0 {
		return nil
	}
	seen := make(map[string]struct{})
	var names []string
	add := func(raw string) {
		for _, cand := range []string{strings.TrimSpace(raw), normalizeTrackStorageText(raw)} {
			if cand == "" {
				continue
			}
			if _, ok := seen[cand]; ok {
				continue
			}
			seen[cand] = struct{}{}
			names = append(names, cand)
		}
	}
	add(album.Name)
	var aliasRows []struct {
		AliasTitle string `gorm:"column:alias_title"`
	}
	if err := tx.Table("album_alias").
		Select("alias_title").
		Where("album_id = ? AND status = ?", album.ID, AlbumAliasStatusConfirmed).
		Find(&aliasRows).Error; err == nil {
		for _, ar := range aliasRows {
			add(ar.AliasTitle)
		}
	}
	return names
}

// ApplyPendingFavoriteEventsForAlbum 扫描并尝试应用归属指定专辑（含其已确认别名）的全部未应用收藏事件。
func ApplyPendingFavoriteEventsForAlbum(ctx context.Context, albumID int64) (
	*ApplyTrackFavoriteEventsByIDsResult, error,
) {
	db := GetDB()
	if db == nil || albumID <= 0 {
		return &ApplyTrackFavoriteEventsByIDsResult{}, nil
	}
	var album Album
	if err := db.WithContext(ctx).First(&album, albumID).Error; err != nil {
		return &ApplyTrackFavoriteEventsByIDsResult{}, err
	}
	albumNames := collectAlbumAliasNamesTx(db.WithContext(ctx), &album)
	if len(albumNames) == 0 {
		return &ApplyTrackFavoriteEventsByIDsResult{}, nil
	}
	var ids []int64
	if err := db.WithContext(ctx).Model(&TrackFavoriteEvent{}).
		Where(
			"applied = ? AND resolution_status IN ? AND album IN ? AND (artist = ? OR album_artist = ?)",
			false,
			[]string{
				TrackFavoriteEventResolutionPending, TrackFavoriteEventResolutionUnresolved,
				TrackFavoriteEventResolutionAmbiguous,
			},
			albumNames, album.Artist, album.Artist,
		).
		Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return &ApplyTrackFavoriteEventsByIDsResult{}, nil
	}
	return ApplyTrackFavoriteEventsByIDs(ctx, ids)
}

// ReplayUnappliedPlayRecordsForAlbum 扫描并重放归属指定专辑（含其已确认别名）的全部未入库播放流水。
func ReplayUnappliedPlayRecordsForAlbum(ctx context.Context, albumID int64) (*ReplayTrackPlayRecordsReport, error) {
	db := GetDB()
	if db == nil || albumID <= 0 {
		return &ReplayTrackPlayRecordsReport{}, nil
	}
	var album Album
	if err := db.WithContext(ctx).First(&album, albumID).Error; err != nil {
		return &ReplayTrackPlayRecordsReport{}, err
	}
	albumNames := collectAlbumAliasNamesTx(db.WithContext(ctx), &album)
	if len(albumNames) == 0 {
		return &ReplayTrackPlayRecordsReport{}, nil
	}
	var ids []int64
	if err := db.WithContext(ctx).Model(&TrackPlayRecord{}).
		Where(
			"library_applied = ? AND (album_id = ? OR ((artist = ? OR album_artist = ?) AND album IN ?))",
			false, albumID, album.Artist, album.Artist, albumNames,
		).
		Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return &ReplayTrackPlayRecordsReport{}, nil
	}
	return ReplayTrackPlayRecords(
		ReplayTrackPlayRecordsParams{
			Ctx:       ctx,
			RecordIDs: ids,
			DryRun:    false,
		},
	)
}

// ApplyTrackFavoriteEventToResolvedTrackTx 将指定收藏事件显式绑定到目标曲目并应用收藏状态。
func ApplyTrackFavoriteEventToResolvedTrackTx(
	tx *gorm.DB, eventID, trackID int64, confidence common.TrackMetadataConfidence,
) (bool, error) {
	if tx == nil || eventID <= 0 || trackID <= 0 {
		return false, nil
	}

	var event TrackFavoriteEvent
	if err := tx.First(&event, eventID).Error; err != nil {
		return false, err
	}
	if !event.Applied {
		if err := applyTrackFavoriteBySourceTx(tx, trackID, event.Source, event.ProviderFavorite); err != nil {
			return false, err
		}
	}
	if err := updateTrackFavoriteEventResolutionTx(
		tx,
		event.ID,
		trackID,
		TrackFavoriteEventResolutionResolved,
		confidence,
		true,
	); err != nil {
		return false, err
	}
	return !event.Applied, nil
}

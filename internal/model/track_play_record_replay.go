package model

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/vincentchyu/sonic-lens/common"
)

type replayTrackBinding struct {
	AlbumID        int64
	TrackID        int64
	DiscNumber     int8
	TrackNumber    int8
	Duration       int64
	Artist         string
	Title          string
	RecordingID    string
	TrackRecording string
}

type replayAttribution struct {
	albumID, trackID int64
	trackNumber      int8
	discNumber       int8
	confidence       common.TrackMetadataConfidence
	oldTrackExists   bool
	bound            bool
	permitCreation   bool
	ambiguous        bool
	notes            []string
}

// normalizeReplayAlbumTitle 仅剥离发行类型后缀并做文本规整，保留 [Deluxe] 等版本标记，避免误合并不同发行版本。
func normalizeReplayAlbumTitle(raw string) string {
	meta := common.ParseAlbumTitleMetadata(raw)
	return normalizeTrackStorageText(meta.NormalizedDisplayTitle)
}

// findReplayAlbumsTx 先核对流水的结构化身份；若未直接命中则通过已确认的 album_alias 规则反查目标专辑。
func findReplayAlbumsTx(tx *gorm.DB, record *TrackPlayRecord) ([]Album, error) {
	albumName := normalizeReplayAlbumTitle(record.Album)
	if albumName == "" {
		return nil, nil
	}
	ownerArtist := preferredPlaybackAlbumArtist(record.Artist, record.AlbumArtist)
	var albums []Album
	err := tx.Model(&Album{}).Select("id", "sync_status").Where(
		"artist = ? AND name = ? AND COALESCE(name_subtitle, '') = ?",
		ownerArtist, albumName,
		normalizeTrackStorageText(record.AlbumSubtitle),
	).Find(&albums).Error
	if err != nil || len(albums) > 0 {
		return albums, err
	}
	if res, ok := common.ResolveAlbumAlias(ownerArtist, record.Album); ok && res.AlbumID > 0 {
		if err := tx.Model(&Album{}).Select("id", "sync_status").Where(
			"id = ?", res.AlbumID,
		).Find(&albums).Error; err == nil && len(albums) > 0 {
			return albums, nil
		}
	}
	if aliasRow, aliasErr := FindConfirmedAlbumAliasTx(
		tx, ownerArtist, record.Album,
	); aliasErr == nil && aliasRow != nil && aliasRow.AlbumID > 0 {
		if err := tx.Model(&Album{}).Select("id", "sync_status").Where(
			"id = ?", aliasRow.AlbumID,
		).Find(&albums).Error; err == nil && len(albums) > 0 {
			return albums, nil
		}
	}
	return albums, nil
}

func findReplayBindingsTx(tx *gorm.DB, albumIDs []int64) ([]replayTrackBinding, error) {
	if len(albumIDs) == 0 {
		return nil, nil
	}
	query := tx.Table("track_album AS ta").
		Select("DISTINCT ta.album_id, ta.track_id, ta.disc_number, ta.track_number, t.duration, t.artist, t.track AS title, ta.mb_recording_id AS recording_id, t.music_brainz_id AS track_recording").
		Joins("JOIN track AS t ON t.id = ta.track_id").Where("ta.album_id IN ?", albumIDs)
	var bindings []replayTrackBinding
	err := query.Scan(&bindings).Error
	return bindings, err
}

func matchReplayBinding(bindings []replayTrackBinding, record *TrackPlayRecord) []replayTrackBinding {
	var byRecording, byTitle []replayTrackBinding
	artist := normalizeTrackStorageText(record.Artist)
	title := common.NormalizeForIdentity(record.Track)
	recordingID := strings.TrimSpace(record.MusicBrainzID)
	for _, binding := range bindings {
		if normalizeTrackStorageText(binding.Artist) != artist {
			continue
		}
		if recordingID != "" && (recordingID == binding.RecordingID || recordingID == binding.TrackRecording) {
			byRecording = append(byRecording, binding)
		} else if title != "" && title == common.NormalizeForIdentity(binding.Title) &&
			(recordingID == "" || (binding.RecordingID == "" && binding.TrackRecording == "")) {
			byTitle = append(byTitle, binding)
		}
	}
	if len(byRecording) > 0 {
		return narrowReplayBindings(byRecording, record)
	}
	return narrowReplayBindings(byTitle, record)
}

// narrowReplayBindings 在存在多条同名绑定（如多碟同名曲目）时，优先按盘号、轨号和时长误差消歧。
func narrowReplayBindings(candidates []replayTrackBinding, record *TrackPlayRecord) []replayTrackBinding {
	if len(candidates) <= 1 || record == nil {
		return candidates
	}
	filter := func(items []replayTrackBinding, keep func(replayTrackBinding) bool) []replayTrackBinding {
		filtered := make([]replayTrackBinding, 0, len(items))
		for _, item := range items {
			if keep(item) {
				filtered = append(filtered, item)
			}
		}
		if len(filtered) > 0 {
			return filtered
		}
		return items
	}
	if record.DiscNumber > 0 && record.TrackNumber > 0 {
		candidates = filter(
			candidates, func(b replayTrackBinding) bool {
				return b.DiscNumber == record.DiscNumber && b.TrackNumber == record.TrackNumber
			},
		)
	} else if record.DiscNumber > 0 {
		candidates = filter(
			candidates, func(b replayTrackBinding) bool {
				return b.DiscNumber == record.DiscNumber
			},
		)
	} else if record.TrackNumber > 0 {
		candidates = filter(
			candidates, func(b replayTrackBinding) bool {
				return b.TrackNumber == record.TrackNumber
			},
		)
	}
	if len(candidates) > 1 && record.Duration > 0 {
		candidates = filter(
			candidates, func(b replayTrackBinding) bool {
				if b.Duration <= 0 {
					return false
				}
				diff := b.Duration - record.Duration
				if diff < 0 {
					diff = -diff
				}
				return diff <= 3
			},
		)
	}
	return candidates
}

func inspectReplayAttributionTx(tx *gorm.DB, record *TrackPlayRecord, metadata TrackMetadata) (
	replayAttribution, error,
) {
	a := replayAttribution{confidence: metadataConfidence(metadata)}
	canonicalAlbum, _ := resolveCanonicalAlbumForRecordTx(tx, record)
	albums, err := findReplayAlbumsTx(tx, record)
	if err != nil {
		return a, fmt.Errorf("查询候选专辑: %w", err)
	}
	var albumIDs []int64
	for _, album := range albums {
		albumIDs = append(albumIDs, album.ID)
	}
	oldAlbumMatches := record.AlbumID > 0 && slices.Contains(albumIDs, record.AlbumID)
	if len(albumIDs) == 1 {
		a.albumID = albumIDs[0]
	}
	if record.AlbumID > 0 && !oldAlbumMatches {
		var oldAlbum Album
		lookup := tx.Model(&Album{}).Select("id").Where("id = ?", record.AlbumID).Find(&oldAlbum)
		switch {
		case lookup.Error != nil:
			return a, fmt.Errorf("校验旧专辑: %w", lookup.Error)
		case lookup.RowsAffected == 0:
			a.notes = append(a.notes, fmt.Sprintf("旧专辑 #%d 不存在", record.AlbumID))
		default:
			a.notes = append(a.notes, fmt.Sprintf("旧专辑 #%d 与流水的专辑身份不符", record.AlbumID))
		}
	}
	var oldTrack *Track
	if record.ResolvedTrackID > 0 {
		var track Track
		lookup := tx.Model(&Track{}).Select("id").Where("id = ?", record.ResolvedTrackID).Find(&track)
		switch {
		case lookup.Error != nil:
			return a, fmt.Errorf("校验旧曲目: %w", lookup.Error)
		case lookup.RowsAffected == 0:
			a.notes = append(a.notes, fmt.Sprintf("旧曲目 #%d 不存在", record.ResolvedTrackID))
		default:
			oldTrack, err = GetTrackByIDTx(tx, record.ResolvedTrackID)
			if err != nil {
				return a, fmt.Errorf("读取旧曲目: %w", err)
			}
			a.oldTrackExists = true
		}
	}

	bindings, err := findReplayBindingsTx(tx, albumIDs)
	if err != nil {
		return a, fmt.Errorf("查询专辑曲目绑定: %w", err)
	}
	matches := matchReplayBinding(bindings, record)
	if len(matches) == 0 && record.TrackNumber > 0 && record.Duration > 0 {
		trackNumber, discNumber := normalizeTrackAlbumPosition(record.TrackNumber, record.DiscNumber)
		albumName := normalizeReplayAlbumTitle(canonicalAlbum)
		candidate, matchErr := FindTrackByFuzzyIdentityTx(
			tx, TrackIdentity{
				Artist: record.Artist, Album: albumName, AlbumSubtitle: normalizeTrackStorageText(record.AlbumSubtitle),
				Track: record.Track, TrackNumber: trackNumber, DiscNumber: discNumber,
			}, record.Duration,
		)
		if matchErr != nil && !errors.Is(matchErr, gorm.ErrRecordNotFound) {
			return a, fmt.Errorf("按专辑位置和时长查找替代曲目: %w", matchErr)
		}
		if candidate != nil {
			for _, binding := range bindings {
				if binding.TrackID == candidate.ID && binding.TrackNumber == trackNumber && binding.DiscNumber == discNumber {
					matches = append(matches, binding)
				}
			}
		}
	}
	if oldAlbumMatches {
		// 有效旧发行只在它自己的曲目表支持时才能消除多版本歧义。
		if preferred := slices.DeleteFunc(
			slices.Clone(matches), func(m replayTrackBinding) bool { return m.AlbumID != record.AlbumID },
		); len(preferred) > 0 {
			matches = preferred
		}
		a.albumID = record.AlbumID
	}
	switch {
	case len(matches) == 1:
		m := matches[0]
		a.albumID, a.trackID, a.bound = m.AlbumID, m.TrackID, true
		if oldAlbumMatches && record.AlbumID != m.AlbumID {
			a.notes = append(a.notes, fmt.Sprintf("旧专辑 #%d 没有匹配的曲目绑定", record.AlbumID))
		}
		a.trackNumber, a.discNumber = m.TrackNumber, m.DiscNumber
		for _, album := range albums {
			if album.ID == m.AlbumID && album.SyncStatus >= 3 && m.TrackNumber > 0 && m.DiscNumber > 0 {
				a.confidence = common.TrackMetadataConfidenceAuthoritative
				break
			}
		}
	case len(matches) > 1:
		a.ambiguous = true
		a.notes = append(
			a.notes, fmt.Sprintf("找到 %d 个匹配的专辑曲目位置，无法唯一归因；请核对专辑版本、碟号或轨号", len(matches)),
		)
	case len(albumIDs) > 1:
		a.ambiguous = true
		a.notes = append(
			a.notes, fmt.Sprintf("找到 %d 张同名同版本说明的专辑，且没有唯一的曲目绑定；请确认具体发行", len(albumIDs)),
		)
	default:
		// 没有曲目表证据时，保留仍与原报或别名规范身份一致的旧曲目，否则复用常规归因查找。
		if oldTrack != nil && replayTrackMatchesSnapshot(oldTrack, record, canonicalAlbum) {
			a.trackID = oldTrack.ID
		} else {
			track, _, confidence, err := resolveTrackForPlayRecord(
				tx, record.Artist, canonicalAlbum, record.Track, metadata,
			)
			if err != nil {
				return a, fmt.Errorf("查找替代曲目: %w", err)
			}
			if track != nil && replayTrackMatchesSnapshot(track, record, canonicalAlbum) {
				a.trackID, a.confidence = track.ID, confidence
			}
		}
		// 无历史引用的新流水仍保留已有的高置信采集入库行为；不借修复旧引用新建实体。
		a.permitCreation = record.AlbumID <= 0 && record.ResolvedTrackID <= 0 &&
			metadataAllowsLibraryMutation(metadata) && (len(albums) == 0 || albums[0].SyncStatus < 3)
		if a.albumID == 0 {
			a.notes = append(a.notes, "资料库中未找到匹配的专辑；请检查专辑艺人、名称和版本说明")
		} else {
			a.notes = append(
				a.notes, fmt.Sprintf("专辑 #%d 的曲目表未找到匹配的曲目绑定；请检查曲名、碟号和轨号", a.albumID),
			)
		}
	}
	if a.oldTrackExists && record.ResolvedTrackID != a.trackID {
		if a.trackID > 0 && len(matches) == 1 {
			a.notes = append(
				a.notes, fmt.Sprintf("旧曲目 #%d 与专辑 #%d 的有效曲目绑定不符", record.ResolvedTrackID, a.albumID),
			)
		} else if !replayTrackMatchesSnapshot(oldTrack, record, canonicalAlbum) {
			a.notes = append(a.notes, fmt.Sprintf("旧曲目 #%d 与流水的曲目身份不符", record.ResolvedTrackID))
		} else {
			// 仍有效且与流水快照一致的旧引用不因候选歧义而清空。
			a.trackID = record.ResolvedTrackID
		}
	}
	return a, nil
}

func replayTrackMatchesSnapshot(track *Track, record *TrackPlayRecord, canonicalAlbum string) bool {
	identity := normalizeTrackIdentity(
		TrackIdentity{
			Artist: record.Artist, Album: record.Album, AlbumSubtitle: record.AlbumSubtitle, Track: record.Track,
		},
	)
	rawNormAlbum := normalizeReplayAlbumTitle(record.Album)
	canonicalNormAlbum := normalizeReplayAlbumTitle(canonicalAlbum)
	trackNormAlbum := normalizeReplayAlbumTitle(track.Album)
	albumMatched := trackNormAlbum == rawNormAlbum || (canonicalNormAlbum != "" && trackNormAlbum == canonicalNormAlbum)
	title := common.NormalizeForIdentity(identity.Track)
	return title != "" && normalizeTrackStorageText(track.Artist) == identity.Artist &&
		albumMatched && normalizeTrackStorageText(track.AlbumSubtitle) == identity.AlbumSubtitle &&
		common.NormalizeForIdentity(track.Track) == title &&
		(record.TrackNumber <= 0 || record.TrackNumber == track.TrackNumber) &&
		(record.DiscNumber <= 0 || record.DiscNumber == track.DiscNumber) &&
		(record.MusicBrainzID == "" || track.MusicBrainzID == "" || record.MusicBrainzID == track.MusicBrainzID)
}

func replayTrackPlayRecord(ctx context.Context, id int64, dryRun bool, result *ReplayTrackPlayRecordResult) error {
	return InTx(
		ctx, func(tx *gorm.DB) error {
			var record TrackPlayRecord
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&record, id).Error; err != nil {
				return fmt.Errorf("读取待自检流水 #%d: %w", id, err)
			}
			result.BeforeStatus, result.BeforeApplied, result.BeforeConfidence = record.ResolutionStatus, record.LibraryApplied, record.ResolutionConfidence
			result.BeforeAlbumID, result.BeforeTrackID = record.AlbumID, record.ResolvedTrackID
			result.AfterStatus, result.AfterApplied, result.AfterConfidence = result.BeforeStatus, result.BeforeApplied, result.BeforeConfidence
			result.AfterAlbumID, result.ResolvedTrackID = result.BeforeAlbumID, result.BeforeTrackID
			if record.LibraryApplied {
				result.Reason = "流水已入库，未重复处理"
				return nil
			}
			metadata := inferReplayTrackMetadata(&record)
			a, err := inspectReplayAttributionTx(tx, &record, metadata)
			if err != nil {
				return fmt.Errorf("自检流水 #%d: %w", id, err)
			}
			complete := a.trackID > 0 && a.albumID > 0 && a.bound && !a.ambiguous
			if dryRun {
				result.AfterStatus, result.AfterApplied, result.AfterConfidence = record.ResolutionStatus, complete, a.confidence
				result.AfterAlbumID, result.ResolvedTrackID = a.albumID, a.trackID
				result.Reason = "仅预览，未写入。" + replayAttributionReason(&record, a, complete)
				return nil
			}
			if complete {
				result.AlbumMatchMode = "identity"
			}
			if !complete && a.permitCreation {
				canonicalAlbum, _ := resolveCanonicalAlbumForRecordTx(tx, &record)
				mutationParams := buildIncrementTrackPlayCountParamsFromRecord(ctx, &record, metadata)
				mutationParams.Album = canonicalAlbum
				mutation, err := applyTrackPlayMutationTx(tx, mutationParams)
				if err != nil {
					return fmt.Errorf("应用高置信流水 #%d: %w", id, err)
				}
				a.trackID = mutation.TrackID
				if mutation.AlbumID > 0 {
					a.albumID = mutation.AlbumID
					complete = mutation.Applied
				}
				if complete {
					a.notes = nil
					result.AlbumMatchMode = "mutation"
				}
				result.TrackPlayCountIncremented = mutation.Applied
			}
			if err := persistReplayAttributionTx(tx, &record, a, complete, result); err != nil {
				return fmt.Errorf("写入自检流水 #%d: %w", id, err)
			}
			return nil
		},
	)
}

func persistReplayAttributionTx(
	tx *gorm.DB, record *TrackPlayRecord, a replayAttribution, complete bool, result *ReplayTrackPlayRecordResult,
) error {
	status := TrackPlayRecordResolutionUnresolved
	if a.ambiguous {
		status = TrackPlayRecordResolutionAmbiguous
	} else if a.trackID > 0 {
		status = TrackPlayRecordResolutionResolved
	}
	fields := make(map[string]any)
	if a.trackID > 0 && (a.bound || complete) {
		track, err := GetTrackByIDTx(tx, a.trackID)
		if err != nil {
			return err
		}
		if err := ResolvePendingTrackFavoriteEventsByTrackTx(tx, track, a.confidence); err != nil {
			return err
		}
		fields = buildTrackPlayRecordResolvedFields(tx, record, track, a.albumID)
	}
	if a.trackNumber > 0 {
		fields["track_number"] = a.trackNumber
		fields["disc_number"] = a.discNumber
	}
	fields["resolved_track_id"], fields["album_id"] = a.trackID, a.albumID
	fields["resolution_status"], fields["resolution_confidence"], fields["library_applied"] = status, a.confidence, complete
	if err := tx.Model(&TrackPlayRecord{}).Where("id = ?", record.ID).Updates(fields).Error; err != nil {
		return err
	}
	if a.trackID != record.ResolvedTrackID && !result.TrackPlayCountIncremented {
		if a.oldTrackExists {
			ids := []int64{record.ResolvedTrackID}
			if a.trackID > 0 {
				ids = append(ids, a.trackID)
			}
			if err := ReconcileTrackPlayCountsTx(tx, ids...); err != nil {
				return err
			}
			a.notes = append(a.notes, "已按播放流水对账受影响的曲目播放数")
		} else if a.trackID > 0 {
			if err := incrementExistingTrackPlayCountTx(tx, a.trackID); err != nil {
				return err
			}
			result.TrackPlayCountIncremented = true
		}
	}
	if complete {
		if err := IncrementAlbumPlayCountTx(tx, a.albumID); err != nil {
			return err
		}
		result.AlbumPlayCountIncremented = true
	}
	result.AfterStatus, result.AfterConfidence, result.AfterApplied = status, a.confidence, complete
	result.AfterAlbumID, result.ResolvedTrackID = a.albumID, a.trackID
	result.Reason = replayAttributionReason(record, a, complete)
	return nil
}

func replayAttributionReason(record *TrackPlayRecord, a replayAttribution, complete bool) string {
	messages := slices.Clone(a.notes)
	if a.albumID != record.AlbumID {
		if a.albumID > 0 {
			messages = append(messages, fmt.Sprintf("归因到专辑 #%d", a.albumID))
		} else {
			messages = append(messages, "未找到唯一可确认的替代专辑，清空旧专辑引用")
		}
	}
	if a.trackID != record.ResolvedTrackID {
		if a.trackID > 0 {
			messages = append(messages, fmt.Sprintf("归因到曲目 #%d", a.trackID))
		} else {
			messages = append(messages, "未找到唯一可确认的替代曲目，清空旧曲目引用")
		}
	}
	switch {
	case complete:
		messages = append(messages, "已确认专辑与曲目绑定")
	case a.trackID == 0:
		messages = append(messages, "无法确认曲目，暂不入库")
	default:
		messages = append(messages, "无法确认曲目所属专辑的有效绑定，暂不入库")
	}
	return strings.Join(messages, "；")
}

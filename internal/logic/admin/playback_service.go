package admin

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/vincentchyu/sonic-lens/internal/model"
)

// ListPlayRecords 分页多维查询全量播放流水。
func (s *Service) ListPlayRecords(ctx context.Context, filter model.AdminPlayRecordFilter) ([]*model.TrackPlayRecord, int64, error) {
	return model.AdminListTrackPlayRecords(ctx, filter)
}

// GetPlayRecord 读取单条播放流水详情。
func (s *Service) GetPlayRecord(ctx context.Context, id int64) (*model.TrackPlayRecord, error) {
	return model.GetTrackPlayRecordByID(ctx, id)
}

var allowedPlayRecordUpdateFields = []string{
	"artist", "album_artist", "track", "album", "album_subtitle",
	"genre", "album_id", "duration", "scrobbled", "music_brainz_id",
	"track_number", "disc_number", "source", "release_type",
	"cover_art_path", "resolved_track_id", "resolution_status",
	"resolution_confidence", "library_applied",
}

// UpdatePlayRecord 按白名单字段修正单条播放流水。
func (s *Service) UpdatePlayRecord(ctx context.Context, id int64, fields map[string]any, skipNormalize bool) (*model.TrackPlayRecord, error) {
	filtered := filterAllowedFields(fields, allowedPlayRecordUpdateFields)
	if len(filtered) == 0 {
		return nil, errors.New("未提供任何可更新的播放流水字段")
	}
	normalizeTextFields(filtered, []string{"artist", "album_artist", "track", "album", "album_subtitle"}, skipNormalize)
	updated, err := model.AdminUpdateTrackPlayRecord(ctx, id, filtered)
	if err != nil {
		return nil, err
	}
	s.invalidateCache(ctx, "api:/api/dashboard/*", "api:/api/albums*")
	return updated, nil
}

// BatchUpdatePlayRecords 批量修正播放流水受控字段。
func (s *Service) BatchUpdatePlayRecords(ctx context.Context, ids []int64, fields map[string]any, skipNormalize bool) (int64, error) {
	filtered := filterAllowedFields(fields, allowedPlayRecordUpdateFields)
	if len(filtered) == 0 {
		return 0, errors.New("未提供任何可批量更新的播放流水字段")
	}
	normalizeTextFields(filtered, []string{"artist", "album_artist", "track", "album", "album_subtitle"}, skipNormalize)
	affected, err := model.AdminBatchUpdateTrackPlayRecords(ctx, ids, filtered)
	if err != nil {
		return 0, err
	}
	s.invalidateCache(ctx, "api:/api/dashboard/*", "api:/api/albums*")
	return affected, nil
}

// ReplayPlayRecords 复用底层 ReplayTrackPlayRecords 对指定流水重新执行归因重放。
func (s *Service) ReplayPlayRecords(ctx context.Context, recordIDs []int64, limit int, dryRun bool) (*model.ReplayTrackPlayRecordsReport, error) {
	if limit <= 0 {
		limit = 200
	}
	report, err := model.ReplayTrackPlayRecords(model.ReplayTrackPlayRecordsParams{
		Ctx:       ctx,
		RecordIDs: recordIDs,
		Limit:     limit,
		DryRun:    dryRun,
	})
	if err != nil {
		return nil, fmt.Errorf("重放播放流水归因失败: %w", err)
	}
	if !dryRun {
		s.invalidateCache(ctx, "api:/api/dashboard/*", "api:/api/albums*", "api:/api/track*")
	}
	return report, nil
}

// ListFavoriteEvents 分页多维查询收藏意图事件。
func (s *Service) ListFavoriteEvents(ctx context.Context, filter model.AdminFavoriteEventFilter) ([]*model.TrackFavoriteEvent, int64, error) {
	return model.AdminListTrackFavoriteEvents(ctx, filter)
}

var allowedFavoriteEventUpdateFields = []string{
	"source", "provider_favorite", "artist", "album", "album_subtitle",
	"track", "album_artist", "track_number", "disc_number",
	"music_brainz_id", "duration", "resolved_track_id",
	"resolution_status", "resolution_confidence", "applied",
}

// UpdateFavoriteEvent 修正单条收藏意图事件字段。
func (s *Service) UpdateFavoriteEvent(ctx context.Context, id int64, fields map[string]any, skipNormalize bool) (*model.TrackFavoriteEvent, error) {
	filtered := filterAllowedFields(fields, allowedFavoriteEventUpdateFields)
	if len(filtered) == 0 {
		return nil, errors.New("未提供任何可更新的收藏事件字段")
	}
	normalizeTextFields(filtered, []string{"artist", "album", "album_subtitle", "track", "album_artist"}, skipNormalize)
	updated, err := model.AdminUpdateTrackFavoriteEvent(ctx, id, filtered)
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// ApplyFavoriteEvents 批量调用底层 ApplyTrackFavoriteEventsByIDs 补写应用收藏意图。
func (s *Service) ApplyFavoriteEvents(ctx context.Context, eventIDs []int64) (*model.ApplyTrackFavoriteEventsByIDsResult, error) {
	if len(eventIDs) == 0 {
		return nil, errors.New("event_ids 不能为空")
	}
	res, err := model.ApplyTrackFavoriteEventsByIDs(ctx, eventIDs)
	if err != nil {
		return nil, fmt.Errorf("应用收藏意图事件失败: %w", err)
	}
	s.invalidateCache(ctx, "api:/api/track*", "api:/api/albums*")
	return res, nil
}

// ListScrobbleOutbox 分页查询异步上报外发队列。
func (s *Service) ListScrobbleOutbox(ctx context.Context, provider, opType, status string, limit, offset int) ([]*model.ScrobbleOutbox, int64, error) {
	return model.AdminListScrobbleOutbox(ctx, provider, opType, status, limit, offset)
}

// RetryScrobbleOutbox 批量重置 Outbox 任务为待立即重试状态。
func (s *Service) RetryScrobbleOutbox(ctx context.Context, ids []int64) (int64, error) {
	return model.AdminResetScrobbleOutboxRetry(ctx, ids)
}

// DismissScrobbleOutbox 批量标记 Outbox 任务为人工完结/忽略。
func (s *Service) DismissScrobbleOutbox(ctx context.Context, ids []int64) (int64, error) {
	return model.AdminDismissScrobbleOutbox(ctx, ids)
}

// CleanupScrobbleOutbox 清理指定天数前已完结的 Outbox 历史。
func (s *Service) CleanupScrobbleOutbox(ctx context.Context, olderThanDays int) (int64, error) {
	return model.AdminCleanupDoneScrobbleOutbox(ctx, olderThanDays)
}

// ListLibraryChangeLogs 分页查询资料库增量同步变更日志。
func (s *Service) ListLibraryChangeLogs(ctx context.Context, entityType string, entityID int64, operation string, limit, offset int) ([]*model.LibraryChangeLog, int64, error) {
	return model.AdminListLibraryChangeLogs(ctx, entityType, entityID, operation, limit, offset)
}

// BumpLibraryChangeLog 手动追加一条资料库变更信号以触发 Bridge 客户端增量同步。
func (s *Service) BumpLibraryChangeLog(ctx context.Context, entityType string, entityID int64, operation string) error {
	et := strings.TrimSpace(entityType)
	if et != model.LibraryEntityAlbum && et != model.LibraryEntityTrack {
		return errors.New("entity_type 仅支持 album 或 track")
	}
	if entityID <= 0 {
		return errors.New("entity_id 必须为正整数")
	}
	op := strings.TrimSpace(operation)
	if op == "" {
		op = model.LibraryOpUpsert
	}
	if err := model.AppendLibraryChange(ctx, et, entityID, op); err != nil {
		return err
	}
	s.clearOverviewCache()
	return nil
}

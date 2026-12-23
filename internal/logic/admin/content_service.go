package admin

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/vincentchyu/sonic-lens/internal/model"
)

// ListLyrics 分页多维查询歌词库。
func (s *Service) ListLyrics(ctx context.Context, filter model.AdminLyricsFilter) ([]*model.TrackLyrics, int64, error) {
	return model.AdminListTrackLyrics(ctx, filter)
}

// GetLyrics 读取单条歌词记录详情。
func (s *Service) GetLyrics(ctx context.Context, id int64) (*model.TrackLyrics, error) {
	return model.AdminGetTrackLyricsByID(ctx, id)
}

// CreateLyrics 手工创建一条歌词记录。
func (s *Service) CreateLyrics(ctx context.Context, item *model.TrackLyrics) (*model.TrackLyrics, error) {
	if item == nil {
		return nil, errors.New("歌词数据不能为空")
	}
	item.Artist = strings.TrimSpace(item.Artist)
	item.Album = strings.TrimSpace(item.Album)
	item.Track = strings.TrimSpace(item.Track)
	if item.Artist == "" || item.Track == "" {
		return nil, errors.New("artist 与 track 必填")
	}
	if item.LyricsSource == "" {
		item.LyricsSource = "admin_manual"
	}
	if err := model.CreateTrackLyrics(ctx, item); err != nil {
		return nil, fmt.Errorf("创建歌词记录失败: %w", err)
	}
	s.invalidateCache(ctx, "api:/api/track-lyrics*")
	return item, nil
}

var allowedLyricsUpdateFields = []string{
	"track_id", "artist", "album", "track", "lyrics_original", "lyrics_source", "lang_code", "synced",
}

// UpdateLyrics 在线修改歌词正文或关联字段。
func (s *Service) UpdateLyrics(ctx context.Context, id int64, fields map[string]any) (*model.TrackLyrics, error) {
	filtered := filterAllowedFields(fields, allowedLyricsUpdateFields)
	if len(filtered) == 0 {
		return nil, errors.New("未提供任何可更新的歌词字段")
	}
	updated, err := model.AdminUpdateTrackLyricsByID(ctx, id, filtered)
	if err != nil {
		return nil, err
	}
	s.invalidateCache(ctx, "api:/api/track-lyrics*")
	return updated, nil
}

// DeleteLyrics 删除单条错误歌词记录。
func (s *Service) DeleteLyrics(ctx context.Context, id int64) error {
	if err := model.AdminDeleteTrackLyricsByID(ctx, id); err != nil {
		return fmt.Errorf("删除歌词 %d 失败: %w", id, err)
	}
	s.invalidateCache(ctx, "api:/api/track-lyrics*")
	return nil
}

// RefetchLyrics 触发歌词服务对指定歌词记录执行强制回源重抓。
func (s *Service) RefetchLyrics(ctx context.Context, id int64) (string, error) {
	row, err := model.AdminGetTrackLyricsByID(ctx, id)
	if err != nil {
		return "", fmt.Errorf("查询歌词 %d 失败: %w", id, err)
	}
	if s.deps.InsightService == nil {
		return "", errors.New("歌词/音眸服务未初始化")
	}
	res, err := s.deps.InsightService.GetLyricsAsync(ctx, row.Artist, row.Album, row.Track, 0, 1, true)
	if err != nil {
		return "", fmt.Errorf("触发歌词重抓失败: %w", err)
	}
	s.invalidateCache(ctx, "api:/api/track-lyrics*")
	if res == nil {
		return "pending", nil
	}
	return string(res.Status), nil
}

var allowedTrackInsightUpdateFields = []string{
	"track_id", "artist", "album", "track", "lyrics_translation",
	"analysis_summary", "analysis_by_section", "background_info",
	"era_context", "lang_source", "lang_target", "metadata", "is_disabled",
}

var allowedAlbumInsightUpdateFields = []string{
	"album_id", "artist", "album", "analysis_summary", "analysis_by_section",
	"background_info", "era_context", "metadata", "is_disabled",
}

// UpdateInsightContent 在线修订曲目或专辑音眸正文。
func (s *Service) UpdateInsightContent(ctx context.Context, targetType string, id int64, fields map[string]any) (any, error) {
	if strings.EqualFold(strings.TrimSpace(targetType), "album") {
		filtered := filterAllowedFields(fields, allowedAlbumInsightUpdateFields)
		if len(filtered) == 0 {
			return nil, errors.New("未提供任何可更新的专辑音眸字段")
		}
		updated, err := model.AdminUpdateAlbumInsightContent(ctx, id, filtered)
		if err != nil {
			return nil, err
		}
		s.invalidateCache(ctx, "api:/api/album-insight*")
		return updated, nil
	}
	filtered := filterAllowedFields(fields, allowedTrackInsightUpdateFields)
	if len(filtered) == 0 {
		return nil, errors.New("未提供任何可更新的曲目音眸字段")
	}
	updated, err := model.AdminUpdateTrackInsightContent(ctx, id, filtered)
	if err != nil {
		return nil, err
	}
	s.invalidateCache(ctx, "api:/api/track-insight*")
	return updated, nil
}

// ListInsightFeedbacks 分页查询全局音眸反馈收件箱。
func (s *Service) ListInsightFeedbacks(ctx context.Context, targetType string, score *int, keyword string, limit, offset int) ([]model.AdminInsightFeedbackItem, int64, error) {
	return model.AdminListInsightFeedbacks(ctx, targetType, score, keyword, limit, offset)
}

// DeleteInsightFeedback 删除单条音眸反馈记录。
func (s *Service) DeleteInsightFeedback(ctx context.Context, targetType string, id int64) error {
	return model.AdminDeleteInsightFeedback(ctx, targetType, id)
}

// ListLLMCallLogs 全局多维分页查询 LLM 调用日志。
func (s *Service) ListLLMCallLogs(ctx context.Context, filter model.AdminLLMCallLogFilter) ([]*model.LLMCallLog, int64, error) {
	return model.AdminListLLMCallLogs(ctx, filter)
}

// GetLLMCallLog 读取单条完整 LLM 调用日志。
func (s *Service) GetLLMCallLog(ctx context.Context, id int64) (*model.LLMCallLog, error) {
	return model.AdminGetLLMCallLogByID(ctx, id)
}

// CleanupLLMCallLogs 按保留天数预演或清理历史 LLM 调用日志。
func (s *Service) CleanupLLMCallLogs(ctx context.Context, retentionDays int, onlySuccess, dryRun bool) (int64, error) {
	return model.AdminCleanupLLMCallLogs(ctx, retentionDays, onlySuccess, dryRun)
}

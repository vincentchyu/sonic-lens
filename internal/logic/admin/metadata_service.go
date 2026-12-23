package admin

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"go.uploadedlobster.com/mbtypes"
	"go.uploadedlobster.com/musicbrainzws2"
	"gorm.io/gorm"

	coremusicbrainz "github.com/vincentchyu/sonic-lens/core/musicbrainz"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

var allowedPendingWorkItemUpdateFields = []string{
	"artist", "album", "album_subtitle", "album_artist",
	"selected_release_mb_id", "selected_mbid", "staging_draft_json",
	"status", "resolved_album_id", "last_error",
}

// UpdatePendingWorkItem 修正待归因工单底层字段或草稿 JSON。
func (s *Service) UpdatePendingWorkItem(ctx context.Context, id int64, fields map[string]any) (*model.PendingAlbumWorkItem, error) {
	filtered := filterAllowedFields(fields, allowedPendingWorkItemUpdateFields)
	if len(filtered) == 0 {
		return nil, errors.New("未提供任何可更新的工单字段")
	}
	return model.AdminUpdatePendingWorkItem(ctx, id, filtered)
}

// ResetPendingWorkItem 将卡死或失败的待归因工单重置为 pending 状态并清空错误信息。
func (s *Service) ResetPendingWorkItem(ctx context.Context, id int64) (*model.PendingAlbumWorkItem, error) {
	return model.AdminUpdatePendingWorkItem(ctx, id, map[string]any{
		"status":     "pending",
		"last_error": "",
	})
}

// ListReleaseMBs 分页检索 MusicBrainz 发行缓存。
func (s *Service) ListReleaseMBs(ctx context.Context, keyword string, albumID int64, limit, offset int) ([]*model.ReleaseMB, int64, error) {
	return model.AdminListReleaseMBs(ctx, keyword, albumID, limit, offset)
}

// GetReleaseMB 读取单条 MusicBrainz 发行缓存（含完整 json_data）。
func (s *Service) GetReleaseMB(ctx context.Context, id int64) (*model.ReleaseMB, error) {
	return model.AdminGetReleaseMBByID(ctx, id)
}

// DeleteReleaseMB 删除单条孤立或无效的 MB 发行缓存。
func (s *Service) DeleteReleaseMB(ctx context.Context, id int64) error {
	if err := model.AdminDeleteReleaseMB(ctx, id); err != nil {
		return fmt.Errorf("删除 release_mb %d 失败: %w", id, err)
	}
	return nil
}

// RefreshReleaseMB 复用 MusicBrainzService 按所属专辑重新搜索并刷新候选缓存。
func (s *Service) RefreshReleaseMB(ctx context.Context, id int64) (*model.ReleaseMB, error) {
	row, err := model.AdminGetReleaseMBByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("查询 release_mb %d 失败: %w", id, err)
	}
	if row.AlbumID <= 0 {
		return nil, errors.New("该发行缓存未关联 album_id，无法自动刷新")
	}
	if s.deps.MusicBrainzService == nil {
		return nil, errors.New("MusicBrainz 服务未初始化")
	}
	if err := s.deps.MusicBrainzService.SearchAndCacheReleases(ctx, row.AlbumID); err != nil {
		return nil, fmt.Errorf("从 MusicBrainz 刷新专辑 %d 候选失败: %w", row.AlbumID, err)
	}
	s.invalidateCache(ctx, "api:/api/musicbrainz/*")
	return model.AdminGetReleaseMBByID(ctx, id)
}

// LookupReleaseMBDetail 通过 MusicBrainz Lookup 接口拉取包含碟片与曲目列表的完整发行详情；
// 若传入的 releaseMBID 在库中存在则同步回写最新缓存。
func (s *Service) LookupReleaseMBDetail(ctx context.Context, releaseMBID int64, mbid string) (*model.ReleaseMB, error) {
	trimmedMBID := strings.TrimSpace(mbid)
	var existing *model.ReleaseMB
	if releaseMBID > 0 {
		row, err := model.AdminGetReleaseMBByID(ctx, releaseMBID)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("查询 release_mb %d 失败: %w", releaseMBID, err)
		}
		// 仅当未传 mbid 或库中记录的 mbid 与请求 mbid 一致时才复用该缓存行，
		// 防止未落库候选的序号 ID 误撞库中其他专辑的历史记录并覆写其 JSON。
		if err == nil && (trimmedMBID == "" || strings.EqualFold(strings.TrimSpace(row.MBID), trimmedMBID)) {
			existing = row
			trimmedMBID = cmp.Or(trimmedMBID, strings.TrimSpace(row.MBID))
		}
	}
	if trimmedMBID == "" {
		return nil, errors.New("mbid 必填")
	}

	release, err := coremusicbrainz.LookupRelease(
		ctx,
		mbtypes.MBID(trimmedMBID),
		musicbrainzws2.IncludesFilter{
			Includes: []string{"recordings", "media", "artist-credits", "genres", "release-groups"},
		},
	)
	if err != nil {
		return nil, fmt.Errorf("从 MusicBrainz 拉取发行版 %s 详情失败: %w", trimmedMBID, err)
	}
	raw, err := json.Marshal(release)
	if err != nil {
		return nil, fmt.Errorf("序列化 MusicBrainz 发行版 %s 详情失败: %w", trimmedMBID, err)
	}
	jsonData := string(raw)

	if existing != nil {
		updated, updateErr := model.AdminUpdateReleaseMBDetail(ctx, existing.ID, release.Title, jsonData)
		if updateErr != nil {
			return nil, fmt.Errorf("回写 release_mb %d 详情缓存失败: %w", existing.ID, updateErr)
		}
		s.invalidateCache(ctx, "api:/api/musicbrainz/*")
		return updated, nil
	}

	return &model.ReleaseMB{
		ID:       releaseMBID,
		MBID:     trimmedMBID,
		Name:     release.Title,
		JSONData: jsonData,
	}, nil
}

// ListAlbumReleaseMBs 全局联表分页查询专辑与 MB 的绑定关系。
func (s *Service) ListAlbumReleaseMBs(ctx context.Context, keyword string, confirmed *bool, limit, offset int) ([]model.AdminAlbumReleaseMBRow, int64, error) {
	return model.AdminListAlbumReleaseMBs(ctx, keyword, confirmed, limit, offset)
}

// CreateAlbumReleaseMB 新增专辑 MB 绑定关系。
func (s *Service) CreateAlbumReleaseMB(ctx context.Context, item *model.AlbumReleaseMB) (*model.AlbumReleaseMB, error) {
	if err := model.AdminCreateAlbumReleaseMB(ctx, item); err != nil {
		return nil, fmt.Errorf("创建 album_release_mb 失败: %w", err)
	}
	s.invalidateCache(ctx, "api:/api/musicbrainz/*")
	return item, nil
}

var allowedAlbumReleaseMBUpdateFields = []string{"release_mb_id", "mbid", "confirmed"}

// UpdateAlbumReleaseMB 更新专辑 MB 绑定确认状态或 MBID。
func (s *Service) UpdateAlbumReleaseMB(ctx context.Context, id int64, fields map[string]any) (*model.AlbumReleaseMB, error) {
	filtered := filterAllowedFields(fields, allowedAlbumReleaseMBUpdateFields)
	if len(filtered) == 0 {
		return nil, errors.New("未提供任何可更新的绑定字段")
	}
	updated, err := model.AdminUpdateAlbumReleaseMB(ctx, id, filtered)
	if err != nil {
		return nil, err
	}
	s.invalidateCache(ctx, "api:/api/musicbrainz/*")
	return updated, nil
}

// DeleteAlbumReleaseMB 解除专辑 MB 绑定。
func (s *Service) DeleteAlbumReleaseMB(ctx context.Context, id int64) error {
	if err := model.AdminDeleteAlbumReleaseMB(ctx, id); err != nil {
		return fmt.Errorf("解除 album_release_mb %d 失败: %w", id, err)
	}
	s.invalidateCache(ctx, "api:/api/musicbrainz/*")
	return nil
}

// ListAlbumNeoDBs 全局联表分页查询 NeoDB 绑定资料。
func (s *Service) ListAlbumNeoDBs(ctx context.Context, keyword string, confirmed *bool, limit, offset int) ([]model.AdminAlbumNeoDBRow, int64, error) {
	return model.AdminListAlbumNeoDBs(ctx, keyword, confirmed, limit, offset)
}

var allowedAlbumNeoDBUpdateFields = []string{
	"neodb_uuid", "neodb_url", "confirmed", "title", "description", "company", "release_date",
}

// UpdateAlbumNeoDB 更新 NeoDB 资料受控字段。
func (s *Service) UpdateAlbumNeoDB(ctx context.Context, id int64, fields map[string]any) (*model.AlbumNeoDB, error) {
	filtered := filterAllowedFields(fields, allowedAlbumNeoDBUpdateFields)
	if len(filtered) == 0 {
		return nil, errors.New("未提供任何可更新的 NeoDB 字段")
	}
	return model.AdminUpdateAlbumNeoDB(ctx, id, filtered)
}

package model

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

// AdminUpdatePendingWorkItem 更新待归因工单底层字段或草稿（终态 completed 严禁改写或重置）。
func AdminUpdatePendingWorkItem(ctx context.Context, id int64, fields map[string]any) (*PendingAlbumWorkItem, error) {
	if id <= 0 || len(fields) == 0 {
		return nil, errors.New("无效的工单 ID 或空更新字段")
	}
	var updated PendingAlbumWorkItem
	err := InTx(ctx, func(tx *gorm.DB) error {
		if err := tx.First(&updated, id).Error; err != nil {
			return err
		}
		if updated.Status == PendingAlbumWorkItemStatusCompleted || updated.ResolvedAlbumID > 0 {
			return errors.New("已深度维护完成的工单处于终态，严禁修改或重置；请前往对应专辑工作台维护")
		}
		if err := tx.Model(&updated).Updates(fields).Error; err != nil {
			return err
		}
		return tx.First(&updated, id).Error
	})
	if err != nil {
		return nil, fmt.Errorf("更新待归因工单 %d 失败: %w", id, err)
	}
	return &updated, nil
}

// AdminListReleaseMBs 分页检索 MusicBrainz 发行缓存。
func AdminListReleaseMBs(ctx context.Context, keyword string, albumID int64, limit, offset int) ([]*ReleaseMB, int64, error) {
	limit, offset = normalizeAdminPage(limit, offset)
	q := GetDB().WithContext(ctx).Model(&ReleaseMB{})
	if albumID > 0 {
		q = q.Where("album_id = ?", albumID)
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		if idVal, ok := parsePositiveID(kw); ok {
			q = q.Where("id = ? OR album_id = ? OR mbid LIKE ? OR name LIKE ?", idVal, idVal, like, like)
		} else {
			q = q.Where("mbid LIKE ? OR name LIKE ?", like, like)
		}
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计 release_mb 失败: %w", err)
	}
	rows := make([]*ReleaseMB, 0)
	if err := q.Order("updated_at DESC, id DESC").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("查询 release_mb 失败: %w", err)
	}
	return rows, total, nil
}

// AdminGetReleaseMBByID 读取单条 MB 发行缓存。
func AdminGetReleaseMBByID(ctx context.Context, id int64) (*ReleaseMB, error) {
	var row ReleaseMB
	if err := GetDB().WithContext(ctx).First(&row, id).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// AdminDeleteReleaseMB 删除单条孤立或无效 MB 发行缓存。
func AdminDeleteReleaseMB(ctx context.Context, id int64) error {
	return GetDB().WithContext(ctx).Delete(&ReleaseMB{}, id).Error
}

// AdminUpdateReleaseMBDetail 更新已有 MB 发行缓存的名称与完整 JSON 详情。
func AdminUpdateReleaseMBDetail(ctx context.Context, id int64, name, jsonData string) (*ReleaseMB, error) {
	if id <= 0 {
		return nil, errors.New("无效的 release_mb ID")
	}
	var updated ReleaseMB
	err := InTx(ctx, func(tx *gorm.DB) error {
		if err := tx.First(&updated, id).Error; err != nil {
			return err
		}
		updates := map[string]any{
			"json_data": jsonData,
		}
		if trimmed := strings.TrimSpace(name); trimmed != "" {
			updates["name"] = trimmed
		}
		if err := tx.Model(&updated).Updates(updates).Error; err != nil {
			return err
		}
		return tx.First(&updated, id).Error
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

// AdminAlbumReleaseMBRow 描述联表查询的专辑-MB 绑定记录。
type AdminAlbumReleaseMBRow struct {
	ID          int64     `gorm:"column:id" json:"id"`
	AlbumID     int64     `gorm:"column:album_id" json:"album_id"`
	ReleaseMBID int64     `gorm:"column:release_mb_id" json:"release_mb_id"`
	MBID        string    `gorm:"column:mbid" json:"mbid"`
	Confirmed   bool      `gorm:"column:confirmed" json:"confirmed"`
	CreatedAt   time.Time `gorm:"column:created_at" json:"created_at"`
	AlbumName   string    `gorm:"column:album_name" json:"album_name"`
	AlbumArtist string    `gorm:"column:album_artist" json:"album_artist"`
	ReleaseName string    `gorm:"column:release_name" json:"release_name"`
}

// AdminListAlbumReleaseMBs 全局联表分页查询专辑 MB 绑定关系。
func AdminListAlbumReleaseMBs(ctx context.Context, keyword string, confirmed *bool, limit, offset int) ([]AdminAlbumReleaseMBRow, int64, error) {
	limit, offset = normalizeAdminPage(limit, offset)
	base := GetDB().WithContext(ctx).Table("album_release_mb arm").
		Joins("LEFT JOIN album a ON a.id = arm.album_id").
		Joins("LEFT JOIN release_mb r ON r.id = arm.release_mb_id")
	if confirmed != nil {
		base = base.Where("arm.confirmed = ?", *confirmed)
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		if idVal, ok := parsePositiveID(kw); ok {
			base = base.Where("arm.id = ? OR arm.album_id = ? OR arm.release_mb_id = ? OR arm.mbid LIKE ? OR a.name LIKE ? OR a.artist LIKE ? OR r.name LIKE ?", idVal, idVal, idVal, like, like, like, like)
		} else {
			base = base.Where("arm.mbid LIKE ? OR a.name LIKE ? OR a.artist LIKE ? OR r.name LIKE ?", like, like, like, like)
		}
	}
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计 album_release_mb 失败: %w", err)
	}
	rows := make([]AdminAlbumReleaseMBRow, 0)
	err := base.Select(`
		arm.id, arm.album_id, arm.release_mb_id, arm.mbid, arm.confirmed, arm.created_at,
		COALESCE(a.name, '') AS album_name,
		COALESCE(a.artist, '') AS album_artist,
		COALESCE(r.name, '') AS release_name
	`).Order("arm.id DESC").Limit(limit).Offset(offset).Scan(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("查询 album_release_mb 失败: %w", err)
	}
	return rows, total, nil
}

// AdminCreateAlbumReleaseMB 新增专辑 MB 绑定记录。
func AdminCreateAlbumReleaseMB(ctx context.Context, item *AlbumReleaseMB) error {
	if item == nil || item.AlbumID <= 0 || strings.TrimSpace(item.MBID) == "" {
		return errors.New("album_id 与 mbid 必填")
	}
	return GetDB().WithContext(ctx).Create(item).Error
}

// AdminUpdateAlbumReleaseMB 更新专辑 MB 绑定确认状态或字段。
func AdminUpdateAlbumReleaseMB(ctx context.Context, id int64, fields map[string]any) (*AlbumReleaseMB, error) {
	if id <= 0 || len(fields) == 0 {
		return nil, errors.New("无效的绑定 ID 或空更新字段")
	}
	var updated AlbumReleaseMB
	err := InTx(ctx, func(tx *gorm.DB) error {
		if err := tx.First(&updated, id).Error; err != nil {
			return err
		}
		if err := tx.Model(&updated).Updates(fields).Error; err != nil {
			return err
		}
		return tx.First(&updated, id).Error
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

// AdminDeleteAlbumReleaseMB 解除单条专辑 MB 绑定。
func AdminDeleteAlbumReleaseMB(ctx context.Context, id int64) error {
	return GetDB().WithContext(ctx).Delete(&AlbumReleaseMB{}, id).Error
}

// AdminAlbumNeoDBRow 描述联表查询的 NeoDB 绑定快照。
type AdminAlbumNeoDBRow struct {
	ID          int64     `gorm:"column:id" json:"id"`
	AlbumID     int64     `gorm:"column:album_id" json:"album_id"`
	NeoDBUUID   string    `gorm:"column:neodb_uuid" json:"neodb_uuid"`
	NeoDBURL    string    `gorm:"column:neodb_url" json:"neodb_url"`
	Confirmed   bool      `gorm:"column:confirmed" json:"confirmed"`
	Title       string    `gorm:"column:title" json:"title"`
	Description string    `gorm:"column:description" json:"description"`
	Company     string    `gorm:"column:company" json:"company"`
	ReleaseDate string    `gorm:"column:release_date" json:"release_date"`
	Rating      float64   `gorm:"column:rating" json:"rating"`
	RatingCount int       `gorm:"column:rating_count" json:"rating_count"`
	FetchedAt   time.Time `gorm:"column:fetched_at" json:"fetched_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at" json:"updated_at"`
	AlbumName   string    `gorm:"column:album_name" json:"album_name"`
	AlbumArtist string    `gorm:"column:album_artist" json:"album_artist"`
}

// AdminListAlbumNeoDBs 全局联表分页查询 NeoDB 绑定资料。
func AdminListAlbumNeoDBs(ctx context.Context, keyword string, confirmed *bool, limit, offset int) ([]AdminAlbumNeoDBRow, int64, error) {
	limit, offset = normalizeAdminPage(limit, offset)
	base := GetDB().WithContext(ctx).Table("album_neodb an").
		Joins("LEFT JOIN album a ON a.id = an.album_id")
	if confirmed != nil {
		base = base.Where("an.confirmed = ?", *confirmed)
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		if idVal, ok := parsePositiveID(kw); ok {
			base = base.Where("an.id = ? OR an.album_id = ? OR an.title LIKE ? OR an.neodb_uuid LIKE ? OR an.company LIKE ? OR a.name LIKE ? OR a.artist LIKE ?", idVal, idVal, like, like, like, like, like)
		} else {
			base = base.Where("an.title LIKE ? OR an.neodb_uuid LIKE ? OR an.company LIKE ? OR a.name LIKE ? OR a.artist LIKE ?", like, like, like, like, like)
		}
	}
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计 album_neodb 失败: %w", err)
	}
	rows := make([]AdminAlbumNeoDBRow, 0)
	err := base.Select(`
		an.id, an.album_id, an.neodb_uuid, an.neodb_url, an.confirmed, an.title,
		an.description, an.company, an.release_date, an.rating, an.rating_count,
		an.fetched_at, an.updated_at,
		COALESCE(a.name, '') AS album_name,
		COALESCE(a.artist, '') AS album_artist
	`).Order("an.updated_at DESC, an.id DESC").Limit(limit).Offset(offset).Scan(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("查询 album_neodb 失败: %w", err)
	}
	return rows, total, nil
}

// AdminUpdateAlbumNeoDB 更新 NeoDB 绑定资料受控字段。
func AdminUpdateAlbumNeoDB(ctx context.Context, id int64, fields map[string]any) (*AlbumNeoDB, error) {
	if id <= 0 || len(fields) == 0 {
		return nil, errors.New("无效的 NeoDB ID 或空更新字段")
	}
	var updated AlbumNeoDB
	err := InTx(ctx, func(tx *gorm.DB) error {
		if err := tx.First(&updated, id).Error; err != nil {
			return err
		}
		// 专辑处于已锁定状态 (sync_status=4) 时冻结 NeoDB 本地字段维护，与专辑主表更新口径一致。
		var album Album
		err := tx.Select("sync_status").First(&album, updated.AlbumID).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err == nil && album.SyncStatus == 4 {
			return errors.New("专辑已锁定 (sync_status=4)，请先解锁后再修改 NeoDB 本地字段")
		}
		if err := tx.Model(&updated).Updates(fields).Error; err != nil {
			return err
		}
		return tx.First(&updated, id).Error
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

// AdminLyricsFilter 定义歌词管理筛选条件。
type AdminLyricsFilter struct {
	Keyword        string
	Source         string
	Synced         *bool
	MissingTrackID bool
	EmptyOnly      bool
	Limit          int
	Offset         int
}

// AdminListTrackLyrics 多维分页检索歌词库。
func AdminListTrackLyrics(ctx context.Context, filter AdminLyricsFilter) ([]*TrackLyrics, int64, error) {
	limit, offset := normalizeAdminPage(filter.Limit, filter.Offset)
	q := GetDB().WithContext(ctx).Model(&TrackLyrics{})
	if kw := strings.TrimSpace(filter.Keyword); kw != "" {
		like := "%" + kw + "%"
		if idVal, ok := parsePositiveID(kw); ok {
			q = q.Where("id = ? OR track_id = ? OR track LIKE ? OR artist LIKE ? OR album LIKE ?", idVal, idVal, like, like, like)
		} else {
			q = q.Where("track LIKE ? OR artist LIKE ? OR album LIKE ?", like, like, like)
		}
	}
	if src := strings.TrimSpace(filter.Source); src != "" {
		q = q.Where("lyrics_source = ?", src)
	}
	if filter.Synced != nil {
		q = q.Where("synced = ?", *filter.Synced)
	}
	if filter.MissingTrackID {
		q = q.Where("track_id = 0 OR track_id IS NULL")
	}
	if filter.EmptyOnly {
		q = q.Where("lyrics_original = '' OR lyrics_original IS NULL")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计歌词数量失败: %w", err)
	}
	rows := make([]*TrackLyrics, 0)
	if err := q.Order("updated_at DESC, id DESC").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("查询歌词列表失败: %w", err)
	}
	return rows, total, nil
}

// AdminGetTrackLyricsByID 读取单条歌词记录。
func AdminGetTrackLyricsByID(ctx context.Context, id int64) (*TrackLyrics, error) {
	var row TrackLyrics
	if err := GetDB().WithContext(ctx).First(&row, id).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// AdminUpdateTrackLyricsByID 更新单条歌词记录。
func AdminUpdateTrackLyricsByID(ctx context.Context, id int64, fields map[string]any) (*TrackLyrics, error) {
	if id <= 0 || len(fields) == 0 {
		return nil, errors.New("无效的歌词 ID 或空更新字段")
	}
	var updated TrackLyrics
	err := InTx(ctx, func(tx *gorm.DB) error {
		if err := tx.First(&updated, id).Error; err != nil {
			return err
		}
		if err := tx.Model(&updated).Updates(fields).Error; err != nil {
			return err
		}
		return tx.First(&updated, id).Error
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

// AdminDeleteTrackLyricsByID 删除单条错误歌词记录（Tier 3 内容表允许删除重抓）。
func AdminDeleteTrackLyricsByID(ctx context.Context, id int64) error {
	return GetDB().WithContext(ctx).Delete(&TrackLyrics{}, id).Error
}

// normalizeInsightJSONFields 校验并规范化音眸 JSON 文本列，严禁非法 JSON 写入破坏库表。
func normalizeInsightJSONFields(fields map[string]any) error {
	if raw, ok := fields["analysis_by_section"]; ok {
		normalized, err := normalizeJSONTextColumnValue(raw)
		if err != nil {
			return fmt.Errorf("analysis_by_section 参数非法: %w", err)
		}
		fields["analysis_by_section"] = normalized
	}
	if raw, ok := fields["metadata"]; ok {
		normalized, err := normalizeJSONStringColumnValue(raw)
		if err != nil {
			return fmt.Errorf("metadata 参数非法: %w", err)
		}
		fields["metadata"] = normalized
	}
	return nil
}

// normalizeJSONTextColumnValue 校验并归一化 JSONText (map[string]string) 列写入值。
func normalizeJSONTextColumnValue(raw any) (string, error) {
	if raw == nil {
		return "", nil
	}
	var text string
	switch v := raw.(type) {
	case string:
		text = strings.TrimSpace(v)
	case []byte:
		text = strings.TrimSpace(string(v))
	default:
		encoded, err := json.Marshal(v)
		if err != nil {
			return "", fmt.Errorf("JSON 序列化失败: %w", err)
		}
		text = strings.TrimSpace(string(encoded))
	}
	if text == "" || text == "null" {
		return "", nil
	}
	if !json.Valid([]byte(text)) {
		return "", errors.New("必须为合法的 JSON 格式")
	}
	var parsed JSONText
	if err := json.Unmarshal([]byte(text), &parsed); err != nil {
		return "", fmt.Errorf("必须为合法的 JSON 键值对对象 (map[string]string): %w", err)
	}
	return text, nil
}

// normalizeJSONStringColumnValue 校验并归一化通用 JSON 字符串列写入值。
func normalizeJSONStringColumnValue(raw any) (string, error) {
	if raw == nil {
		return "", nil
	}
	var text string
	switch v := raw.(type) {
	case string:
		text = strings.TrimSpace(v)
	case []byte:
		text = strings.TrimSpace(string(v))
	default:
		encoded, err := json.Marshal(v)
		if err != nil {
			return "", fmt.Errorf("JSON 序列化失败: %w", err)
		}
		text = strings.TrimSpace(string(encoded))
	}
	if text == "" || text == "null" {
		return "", nil
	}
	if !json.Valid([]byte(text)) {
		return "", errors.New("必须为合法的 JSON 格式")
	}
	return text, nil
}

// AdminUpdateTrackInsightContent 更新曲目音眸正文或元数据。
func AdminUpdateTrackInsightContent(ctx context.Context, id int64, fields map[string]any) (*TrackInsight, error) {
	if err := normalizeInsightJSONFields(fields); err != nil {
		return nil, err
	}
	var updated TrackInsight
	err := InTx(ctx, func(tx *gorm.DB) error {
		if err := tx.First(&updated, id).Error; err != nil {
			return err
		}
		if err := tx.Model(&updated).Updates(fields).Error; err != nil {
			return err
		}
		return tx.First(&updated, id).Error
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

// AdminUpdateAlbumInsightContent 更新专辑音眸正文或元数据。
func AdminUpdateAlbumInsightContent(ctx context.Context, id int64, fields map[string]any) (*AlbumInsight, error) {
	if err := normalizeInsightJSONFields(fields); err != nil {
		return nil, err
	}
	var updated AlbumInsight
	err := InTx(ctx, func(tx *gorm.DB) error {
		if err := tx.First(&updated, id).Error; err != nil {
			return err
		}
		if err := tx.Model(&updated).Updates(fields).Error; err != nil {
			return err
		}
		return tx.First(&updated, id).Error
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

// AdminInsightFeedbackItem 合并展示曲目与专辑音眸反馈。
type AdminInsightFeedbackItem struct {
	ID             int64     `json:"id"`
	TargetType     string    `json:"target_type"`
	InsightID      int64     `json:"insight_id"`
	Score          int       `json:"score"`
	Comment        string    `json:"comment"`
	ReasonCodes    string    `json:"reason_codes"`
	SectionKey     string    `json:"section_key"`
	SourcePlatform string    `json:"source_platform"`
	CreatedAt      time.Time `json:"created_at"`
	Artist         string    `json:"artist"`
	Album          string    `json:"album"`
	Track          string    `json:"track"`
}

// AdminListInsightFeedbacks 分页查询音眸反馈（支持 track 或 album 类型）。
func AdminListInsightFeedbacks(ctx context.Context, targetType string, score *int, keyword string, limit, offset int) ([]AdminInsightFeedbackItem, int64, error) {
	limit, offset = normalizeAdminPage(limit, offset)
	isAlbum := strings.EqualFold(strings.TrimSpace(targetType), "album")
	var base *gorm.DB
	var selectSQL string
	if isAlbum {
		base = GetDB().WithContext(ctx).Table("album_insight_feedbacks f").
			Joins("LEFT JOIN album_insight i ON i.id = f.insight_id")
		selectSQL = `
			f.id, 'album' AS target_type, f.insight_id, f.score, COALESCE(f.comment,'') AS comment,
			COALESCE(f.reason_codes,'') AS reason_codes, COALESCE(f.section_key,'') AS section_key,
			COALESCE(f.source_platform,'') AS source_platform, f.created_at,
			COALESCE(i.artist,'') AS artist, COALESCE(i.album,'') AS album, '' AS track`
		if kw := strings.TrimSpace(keyword); kw != "" {
			like := "%" + kw + "%"
			if idVal, ok := parsePositiveID(kw); ok {
				base = base.Where("f.id = ? OR f.insight_id = ? OR f.comment LIKE ? OR i.artist LIKE ? OR i.album LIKE ?", idVal, idVal, like, like, like)
			} else {
				base = base.Where("f.comment LIKE ? OR i.artist LIKE ? OR i.album LIKE ?", like, like, like)
			}
		}
	} else {
		base = GetDB().WithContext(ctx).Table("track_insight_feedbacks f").
			Joins("LEFT JOIN track_insight i ON i.id = f.insight_id")
		selectSQL = `
			f.id, 'track' AS target_type, f.insight_id, f.score, COALESCE(f.comment,'') AS comment,
			COALESCE(f.reason_codes,'') AS reason_codes, COALESCE(f.section_key,'') AS section_key,
			COALESCE(f.source_platform,'') AS source_platform, f.created_at,
			COALESCE(i.artist,'') AS artist, COALESCE(i.album,'') AS album, COALESCE(i.track,'') AS track`
		if kw := strings.TrimSpace(keyword); kw != "" {
			like := "%" + kw + "%"
			if idVal, ok := parsePositiveID(kw); ok {
				base = base.Where("f.id = ? OR f.insight_id = ? OR f.comment LIKE ? OR i.artist LIKE ? OR i.album LIKE ? OR i.track LIKE ?", idVal, idVal, like, like, like, like)
			} else {
				base = base.Where("f.comment LIKE ? OR i.artist LIKE ? OR i.album LIKE ? OR i.track LIKE ?", like, like, like, like)
			}
		}
	}
	if score != nil {
		base = base.Where("f.score = ?", *score)
	}
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计音眸反馈失败: %w", err)
	}
	rows := make([]AdminInsightFeedbackItem, 0)
	if err := base.Select(selectSQL).Order("f.id DESC").Limit(limit).Offset(offset).Scan(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("查询音眸反馈失败: %w", err)
	}
	return rows, total, nil
}

// AdminDeleteInsightFeedback 删除单条音眸反馈记录。
func AdminDeleteInsightFeedback(ctx context.Context, targetType string, id int64) error {
	if strings.EqualFold(strings.TrimSpace(targetType), "album") {
		return GetDB().WithContext(ctx).Delete(&AlbumInsightFeedback{}, id).Error
	}
	return GetDB().WithContext(ctx).Delete(&TrackInsightFeedback{}, id).Error
}

// AdminLLMCallLogFilter 定义 LLM 调用日志筛选条件。
type AdminLLMCallLogFilter struct {
	Keyword  string
	Provider string
	Model    string
	Status   string
	CallType string
	JobID    string
	Limit    int
	Offset   int
}

// AdminListLLMCallLogs 全局多维分页查询 LLM 调用日志（列表模式不返回大字段 request/response JSON）。
func AdminListLLMCallLogs(ctx context.Context, filter AdminLLMCallLogFilter) ([]*LLMCallLog, int64, error) {
	limit, offset := normalizeAdminPage(filter.Limit, filter.Offset)
	q := GetDB().WithContext(ctx).Model(&LLMCallLog{})
	if kw := strings.TrimSpace(filter.Keyword); kw != "" {
		like := "%" + kw + "%"
		if idVal, ok := parsePositiveID(kw); ok {
			q = q.Where("id = ? OR track_info LIKE ? OR target_key LIKE ? OR error_msg LIKE ?", idVal, like, like, like)
		} else {
			q = q.Where("track_info LIKE ? OR target_key LIKE ? OR error_msg LIKE ?", like, like, like)
		}
	}
	if p := strings.TrimSpace(filter.Provider); p != "" {
		q = q.Where("provider = ?", p)
	}
	if m := strings.TrimSpace(filter.Model); m != "" {
		q = q.Where("model = ?", m)
	}
	if st := strings.TrimSpace(filter.Status); st != "" {
		q = q.Where("status = ?", st)
	}
	if ct := strings.TrimSpace(filter.CallType); ct != "" {
		q = q.Where("call_type = ?", ct)
	}
	if jid := strings.TrimSpace(filter.JobID); jid != "" {
		q = q.Where("job_id = ?", jid)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计 LLM 调用日志失败: %w", err)
	}
	rows := make([]*LLMCallLog, 0)
	err := q.Select("id, job_id, provider, model, status, error_msg, duration_ms, analysis_target_type, target_key, track_info, call_type, created_at").
		Order("id DESC").Limit(limit).Offset(offset).Find(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("查询 LLM 调用日志失败: %w", err)
	}
	return rows, total, nil
}

// AdminGetLLMCallLogByID 读取单条完整 LLM 调用日志（含 request_json 与 response_json）。
func AdminGetLLMCallLogByID(ctx context.Context, id int64) (*LLMCallLog, error) {
	var row LLMCallLog
	if err := GetDB().WithContext(ctx).First(&row, id).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// AdminCleanupLLMCallLogs 按保留天数预演或清理历史 LLM 调用日志（默认仅清理非失败或全部过期日志）。
func AdminCleanupLLMCallLogs(ctx context.Context, retentionDays int, onlySuccess bool, dryRun bool) (int64, error) {
	if retentionDays < 1 {
		retentionDays = 30
	}
	cutoff := time.Now().AddDate(0, 0, -retentionDays)
	q := GetDB().WithContext(ctx).Model(&LLMCallLog{}).Where("created_at < ?", cutoff)
	if onlySuccess {
		q = q.Where("status = ?", "success")
	}
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return 0, fmt.Errorf("统计待清理 LLM 日志失败: %w", err)
	}
	if dryRun || count == 0 {
		return count, nil
	}
	res := GetDB().WithContext(ctx).Where("created_at < ?", cutoff)
	if onlySuccess {
		res = res.Where("status = ?", "success")
	}
	if err := res.Delete(&LLMCallLog{}).Error; err != nil {
		return 0, fmt.Errorf("清理 LLM 日志失败: %w", err)
	}
	return count, nil
}

package model

import (
	"bytes"
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/vincentchyu/sonic-lens/common"
)

// TrackInsight 存储单首歌曲的 AI 歌词解析结果
type TrackInsight struct {
	ID      int64  `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	TrackID int64  `gorm:"column:track_id;type:bigint;not null;default:0;index" json:"track_id"` // 关联 track 表
	Artist  string `gorm:"column:artist;type:varchar(255);not null;default:'';index:idx_insight_artist_album_track" json:"artist"`
	Album   string `gorm:"column:album;type:varchar(255);not null;default:'';index:idx_insight_artist_album_track" json:"album"`
	Track   string `gorm:"column:track;type:varchar(255);not null;default:'';index:idx_insight_artist_album_track" json:"track"`
	// 信雅达式中文翻译
	LyricsTranslation string `gorm:"column:lyrics_translation;type:text" json:"lyrics_translation"`
	// 总体摘要性解读
	AnalysisSummary string `gorm:"column:analysis_summary;type:text" json:"analysis_summary"`
	// 按段落/主题的细粒度解析，JSON 字符串
	AnalysisBySection JSONText `gorm:"column:analysis_by_section;type:text" json:"analysis_by_section"` // 歌曲或专辑的创作背景
	BackgroundInfo    string   `gorm:"column:background_info;type:text" json:"background_info"`
	// 时代语境、文化/社会背景
	EraContext string `gorm:"column:era_context;type:text" json:"era_context"`
	// 使用的大模型提供方，例如 openai:gpt-4.1、gemini:1.5-pro 等
	LLMProvider string `gorm:"column:llm_provider;type:varchar(255);not null;default:''" json:"llm_provider"`
	// 原文与目标语言
	LangSource string `gorm:"column:lang_source;type:varchar(32);not null;default:''" json:"lang_source"`
	LangTarget string `gorm:"column:lang_target;type:varchar(32);not null;default:''" json:"lang_target"`
	// 额外元信息，例如引用资料链接、检索摘要等，JSON 字符串
	Metadata string `gorm:"column:metadata;type:text" json:"metadata"`

	// 简单的统计字段，便于后期快速过滤
	LikeCount    int64 `gorm:"column:like_count;type:bigint;not null;default:0" json:"like_count"`
	DislikeCount int64 `gorm:"column:dislike_count;type:bigint;not null;default:0" json:"dislike_count"`

	CreatedAt  time.Time `gorm:"column:created_at;type:timestamp;not null;default:CURRENT_TIMESTAMP" json:"created_at"`
	UpdatedAt  time.Time `gorm:"column:updated_at;type:timestamp;not null;default:CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP" json:"updated_at"`
	LastUsedAt time.Time `gorm:"column:last_used_at;type:timestamp;not null;default:CURRENT_TIMESTAMP" json:"last_used_at"`

	// 管理字段：是否禁用（禁用后 Dashboard 默认不可见）
	IsDisabled bool `gorm:"column:is_disabled;type:tinyint(1);not null;default:0;index" json:"is_disabled"`

	// AlbumID 为非持久化派生字段，用于向客户端透传关联专辑 ID。
	AlbumID int64 `gorm:"-" json:"album_id,omitzero"`

	// TotalScore 为非持久化派生字段，由 feedback 聚合分值填充，供排序与展示使用。
	TotalScore int `gorm:"-" json:"total_score"`
}

// TrackInsightListItem 音眸列表摘要项，仅承载列表展示所需字段。
type TrackInsightListItem struct {
	ID              int64     `json:"id"`
	Artist          string    `json:"artist"`
	Album           string    `json:"album"`
	Track           string    `json:"track"`
	AnalysisSummary string    `json:"analysis_summary"`
	LLMProvider     string    `json:"llm_provider"`
	CreatedAt       time.Time `json:"created_at"`
	IsDisabled      bool      `json:"is_disabled"`
}

type JSONText map[string]string

type TrackInsightLookup struct {
	TrackID int64
	Artist  string
	Album   string
	Track   string
}

func (j JSONText) Value() (driver.Value, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	err := enc.Encode(j)
	return strings.TrimSpace(buf.String()), err
}

func (j *JSONText) Scan(value any) error {
	switch v := value.(type) {
	case nil:
		*j = nil
		return nil
	case []byte:
		if len(v) == 0 {
			*j = nil
			return nil
		}
		return json.Unmarshal(v, j)
	case string:
		if v == "" {
			*j = nil
			return nil
		}
		return json.Unmarshal([]byte(v), j)
	default:
		return fmt.Errorf("invalid scan")
	}
}

// TableName 自定义表名
func (TrackInsight) TableName() string {
	return "track_insight"
}

// ToSimplifiedJSON 将结果转换为简化版 JSON 字符串，模拟 AI 返回格式
func (ti *TrackInsight) ToSimplifiedJSON() string {
	res := map[string]interface{}{
		"lyrics_translation":  ti.LyricsTranslation,
		"analysis_by_section": ti.AnalysisBySection,
		"analysis_summary":    ti.AnalysisSummary,
		"background_info":     ti.BackgroundInfo,
		"era_context":         ti.EraContext,
		"llm_provider":        ti.LLMProvider,
		"metadata":            ti.Metadata,
	}
	b, _ := json.Marshal(res)
	return string(b)
}

// TrackInsightFeedback 存储用户对某次解析结果的反馈
type TrackInsightFeedback struct {
	ID        int64 `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	InsightID int64 `gorm:"column:insight_id;type:bigint;not null;index" json:"insight_id"`
	// 评分：+1 点赞，-1 点踩
	Score          int         `gorm:"column:score;type:int;not null" json:"score"`
	Comment        string      `gorm:"column:comment;type:text" json:"comment"`
	ReasonCodes    StringArray `gorm:"column:reason_codes;type:longtext" json:"reason_codes"`
	SectionKey     string      `gorm:"column:section_key;type:varchar(128);not null;default:''" json:"section_key"`
	SourcePlatform string      `gorm:"column:source_platform;type:varchar(64);not null;default:''" json:"source_platform"`

	CreatedAt time.Time `gorm:"column:created_at;type:timestamp;not null;default:CURRENT_TIMESTAMP" json:"created_at"`
}

// normalizeTrackInsightLookup 统一规范化曲目音眸查询三元组。
func normalizeTrackInsightLookup(lookup TrackInsightLookup) TrackInsightLookup {
	lookup.Artist = normalizeTrackStorageText(lookup.Artist)
	lookup.Album, _ = normalizeAlbumTitleForStorage(lookup.Album)
	lookup.Track = normalizeTrackStorageText(lookup.Track)
	return lookup
}

// normalizeTrackInsightForStorage 在曲目音眸落库前统一规范化艺术家、专辑与曲目字段。
func normalizeTrackInsightForStorage(insight *TrackInsight) {
	if insight == nil {
		return
	}
	insight.Artist = normalizeTrackStorageText(insight.Artist)
	insight.Album, _ = normalizeAlbumTitleForStorage(insight.Album)
	insight.Track = normalizeTrackStorageText(insight.Track)
}

// CreateTrackInsight 创建曲目音眸记录，并在关联曲目有效时同步写入本曲目与同 MBID 兄弟曲目的资料库变更日志。
func CreateTrackInsight(ctx context.Context, insight *TrackInsight) error {
	normalizeTrackInsightForStorage(insight)
	return InTx(
		ctx, func(tx *gorm.DB) error {
			if err := tx.Create(insight).Error; err != nil {
				return err
			}
			if insight.TrackID > 0 {
				if err := appendLibraryChangeTx(tx, LibraryEntityTrack, insight.TrackID, LibraryOpUpsert); err != nil {
					return err
				}
				return appendSiblingTrackLibraryChangesTx(tx, insight.TrackID)
			}
			return nil
		},
	)
}

func GetTrackInsightByLookup(ctx context.Context, lookup TrackInsightLookup) (*TrackInsight, error) {
	lookup = normalizeTrackInsightLookup(lookup)
	var insight TrackInsight
	base := GetDB().WithContext(ctx).Where("is_disabled = ?", false)
	if lookup.TrackID > 0 {
		err := base.Session(&gorm.Session{}).Where("track_id = ?", lookup.TrackID).First(&insight).Error
		if err == nil {
			return &insight, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		if siblingIDs, sibErr := GetSiblingTrackIDsByMBID(ctx, lookup.TrackID); sibErr == nil && len(siblingIDs) > 0 {
			err := base.Session(&gorm.Session{}).Where(
				"track_id IN ?", siblingIDs,
			).Order("created_at DESC, id DESC").First(&insight).Error
			if err == nil {
				return &insight, nil
			}
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, err
			}
		}
	}
	err := base.Session(&gorm.Session{}).Where(
		"artist = ? AND album = ? AND track = ?", lookup.Artist, lookup.Album, lookup.Track,
	).First(&insight).Error
	if err != nil {
		return nil, err
	}
	return &insight, nil
}

func GetTrackInsight(ctx context.Context, artist, album, track string) (*TrackInsight, error) {
	return GetTrackInsightByLookup(ctx, TrackInsightLookup{Artist: artist, Album: album, Track: track})
}

// GetTrackInsightByID 按主键获取单条解析记录，避免上层直接查询 track_insight 表。
func GetTrackInsightByID(ctx context.Context, id int64) (*TrackInsight, error) {
	var insight TrackInsight
	err := GetDB().WithContext(ctx).First(&insight, id).Error
	if err != nil {
		return nil, err
	}
	return &insight, nil
}

// GetTrackInsightsByIDs 批量按主键获取曲目解析记录，供反馈提纯器构建被评原文切片。
func GetTrackInsightsByIDs(ctx context.Context, ids []int64) ([]*TrackInsight, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var insights []*TrackInsight
	err := GetDB().WithContext(ctx).Where("id IN ?", ids).Find(&insights).Error
	if err != nil {
		return nil, err
	}
	return insights, nil
}

func UpdateTrackInsight(ctx context.Context, insight *TrackInsight) error {
	normalizeTrackInsightForStorage(insight)
	return GetDB().WithContext(ctx).Save(insight).Error
}

// BackfillTrackInsightTrackIDTx 将历史未绑定曲目（track_id = 0）的音眸记录回填到新入库的 track.id。
func BackfillTrackInsightTrackIDTx(tx *gorm.DB, track *Track) (int64, error) {
	return backfillTrackIDByTripleTx(tx, &TrackInsight{}, track)
}

// UpdateTrackInsightDisabled 更新曲目解析的禁用状态，并同步刷新曲目资料库索引。
func UpdateTrackInsightDisabled(ctx context.Context, id int64, disabled bool) (*TrackInsight, error) {
	var updated TrackInsight
	err := InTx(
		ctx, func(tx *gorm.DB) error {
			if err := tx.First(&updated, id).Error; err != nil {
				return err
			}
			if updated.IsDisabled == disabled {
				return nil
			}
			updated.IsDisabled = disabled
			if err := tx.Save(&updated).Error; err != nil {
				return err
			}
			if updated.TrackID > 0 {
				return appendLibraryChangeTx(tx, LibraryEntityTrack, updated.TrackID, LibraryOpUpsert)
			}
			return nil
		},
	)
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

type trackInsightTripleKey struct {
	Artist string
	Album  string
	Track  string
}

// PopulateTracksHasInsight 批量标记曲目是否已存在有效（未禁用）的音眸解析记录（含同 Recording MBID 兄弟共享）。
func PopulateTracksHasInsight(ctx context.Context, tracks []*Track) error {
	if len(tracks) == 0 {
		return nil
	}

	trackIDSet := make(map[int64]struct{}, len(tracks))
	artistSet := make(map[string]struct{}, len(tracks))
	albumSet := make(map[string]struct{}, len(tracks))
	titleSet := make(map[string]struct{}, len(tracks))
	for _, track := range tracks {
		if track == nil {
			continue
		}
		track.HasInsight = false
		if track.ID > 0 {
			trackIDSet[track.ID] = struct{}{}
		}
		if track.Artist != "" && track.Album != "" && track.Track != "" {
			artistSet[track.Artist] = struct{}{}
			albumSet[track.Album] = struct{}{}
			titleSet[track.Track] = struct{}{}
		}
	}

	siblingMap, sibErr := GetSiblingTrackIDsMapByMBID(ctx, tracks)
	if sibErr == nil {
		for _, siblingIDs := range siblingMap {
			for _, siblingID := range siblingIDs {
				trackIDSet[siblingID] = struct{}{}
			}
		}
	}

	trackIDs := slices.Collect(maps.Keys(trackIDSet))
	artists := slices.Collect(maps.Keys(artistSet))
	albums := slices.Collect(maps.Keys(albumSet))
	titles := slices.Collect(maps.Keys(titleSet))

	if len(trackIDs) == 0 && (len(artists) == 0 || len(albums) == 0 || len(titles) == 0) {
		return nil
	}

	type insightPresenceRow struct {
		TrackID int64  `gorm:"column:track_id"`
		Artist  string `gorm:"column:artist"`
		Album   string `gorm:"column:album"`
		Track   string `gorm:"column:track"`
	}

	query := GetDB().WithContext(ctx).
		Table("track_insight").
		Select("track_id, artist, album, track").
		Where("is_disabled = ?", false)

	switch {
	case len(trackIDs) > 0 && len(artists) > 0 && len(albums) > 0 && len(titles) > 0:
		query = query.Where(
			"track_id IN ? OR ((track_id = 0 OR track_id IS NULL) AND artist IN ? AND album IN ? AND track IN ?)",
			trackIDs, artists, albums, titles,
		)
	case len(trackIDs) > 0:
		query = query.Where("track_id IN ?", trackIDs)
	default:
		query = query.Where(
			"(track_id = 0 OR track_id IS NULL) AND artist IN ? AND album IN ? AND track IN ?",
			artists, albums, titles,
		)
	}

	var rows []insightPresenceRow
	if err := query.Scan(&rows).Error; err != nil {
		return err
	}

	matchedByID := make(map[int64]struct{}, len(rows))
	matchedByTriple := make(map[trackInsightTripleKey]struct{}, len(rows))
	for _, row := range rows {
		if row.TrackID > 0 {
			matchedByID[row.TrackID] = struct{}{}
			continue
		}
		matchedByTriple[trackInsightTripleKey{
			Artist: row.Artist,
			Album:  row.Album,
			Track:  row.Track,
		}] = struct{}{}
	}

	for _, track := range tracks {
		if track == nil {
			continue
		}
		if _, ok := matchedByID[track.ID]; ok {
			track.HasInsight = true
			continue
		}
		if siblingIDs := siblingMap[track.ID]; len(siblingIDs) > 0 {
			foundSibling := false
			for _, siblingID := range siblingIDs {
				if _, ok := matchedByID[siblingID]; ok {
					track.HasInsight = true
					foundSibling = true
					break
				}
			}
			if foundSibling {
				continue
			}
		}
		if _, ok := matchedByTriple[trackInsightTripleKey{
			Artist: track.Artist,
			Album:  track.Album,
			Track:  track.Track,
		}]; ok {
			track.HasInsight = true
		}
	}

	return nil
}

func GetTrackInsightsByLookup(ctx context.Context, lookup TrackInsightLookup) ([]*TrackInsight, error) {
	lookup = normalizeTrackInsightLookup(lookup)
	var insights []*TrackInsight
	base := GetDB().WithContext(ctx).Where("is_disabled = ?", false).Order("created_at DESC")
	if lookup.TrackID > 0 {
		err := base.Session(&gorm.Session{}).Where("track_id = ?", lookup.TrackID).Find(&insights).Error
		if err == nil && len(insights) > 0 {
			return insights, nil
		}
		if err != nil {
			return nil, err
		}
		if siblingIDs, sibErr := GetSiblingTrackIDsByMBID(ctx, lookup.TrackID); sibErr == nil && len(siblingIDs) > 0 {
			err := base.Session(&gorm.Session{}).Where("track_id IN ?", siblingIDs).Find(&insights).Error
			if err == nil && len(insights) > 0 {
				return insights, nil
			}
			if err != nil {
				return nil, err
			}
		}
	}
	err := base.Session(&gorm.Session{}).Where(
		"artist = ? AND album = ? AND track = ?", lookup.Artist, lookup.Album, lookup.Track,
	).Find(&insights).Error
	if err != nil {
		return nil, err
	}
	return insights, nil
}

func GetTrackInsights(ctx context.Context, artist, album, track string) ([]*TrackInsight, error) {
	return GetTrackInsightsByLookup(ctx, TrackInsightLookup{Artist: artist, Album: album, Track: track})
}

// GetAllTrackInsightSummaries 获取音眸列表摘要（用于管理列表）。
func GetAllTrackInsightSummaries(ctx context.Context, limit, offset int, keyword string) (
	[]*TrackInsightListItem, int64, error,
) {
	var insights []*TrackInsightListItem
	var total int64
	db := GetDB().WithContext(ctx).Model(&TrackInsight{})

	if keyword != "" {
		db = db.Where("track LIKE ?", "%"+keyword+"%")
	}

	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	err := db.Select("id, artist, album, track, analysis_summary, llm_provider, created_at, is_disabled").
		Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&insights).Error
	return insights, total, err
}

// DeleteTrackInsight 删除解析记录
func DeleteTrackInsight(ctx context.Context, id uint64) error {
	return InTx(
		ctx, func(tx *gorm.DB) error {
			var insight TrackInsight
			if err := tx.First(&insight, id).Error; err != nil {
				return err
			}

			if err := deleteLLMCallLogsByTargetTx(
				tx,
				common.AnalysisTargetTypeTrack,
				BuildLLMCallLogTrackKey(insight.Artist, insight.Album, insight.Track),
				insight.Artist+" - "+insight.Track,
			); err != nil {
				return err
			}

			if err := tx.Delete(&insight).Error; err != nil {
				return err
			}
			if insight.TrackID > 0 {
				return appendLibraryChangeTx(tx, LibraryEntityTrack, insight.TrackID, LibraryOpUpsert)
			}
			return nil
		},
	)
}

func CreateTrackInsightFeedback(ctx context.Context, feedback *TrackInsightFeedback) error {
	return GetDB().WithContext(ctx).Create(feedback).Error
}

// GetTrackInsightFeedbacks 获取某次解析的所有反馈
func GetTrackInsightFeedbacks(ctx context.Context, insightID int64) ([]*TrackInsightFeedback, error) {
	var feedbacks []*TrackInsightFeedback
	err := GetDB().WithContext(ctx).
		Where("insight_id = ?", insightID).
		Order("created_at DESC, id DESC").
		Find(&feedbacks).Error
	return feedbacks, err
}

// GetTrackInsightFeedbacksLimited 获取某次解析的最近若干条反馈，默认按时间倒序返回。
func GetTrackInsightFeedbacksLimited(ctx context.Context, insightID int64, limit int) ([]*TrackInsightFeedback, error) {
	if limit <= 0 {
		return GetTrackInsightFeedbacks(ctx, insightID)
	}

	var feedbacks []*TrackInsightFeedback
	err := GetDB().WithContext(ctx).
		Where("insight_id = ?", insightID).
		Order("created_at DESC, id DESC").
		Limit(limit).
		Find(&feedbacks).Error
	return feedbacks, err
}

func GetInsightsTotalScores(ctx context.Context, insightIDs []int64) (map[int64]int, error) {
	if len(insightIDs) == 0 {
		return make(map[int64]int), nil
	}
	type scoreResult struct {
		InsightID  int64 `gorm:"column:insight_id"`
		TotalScore int   `gorm:"column:total_score"`
	}
	var results []scoreResult
	err := GetDB().WithContext(ctx).
		Model(&TrackInsightFeedback{}).
		Where("insight_id IN ?", insightIDs).
		Select("insight_id, SUM(score) as total_score").
		Group("insight_id").
		Scan(&results).Error
	if err != nil {
		return nil, err
	}

	scoreMap := make(map[int64]int)
	for _, r := range results {
		scoreMap[r.InsightID] = r.TotalScore
	}
	return scoreMap, nil
}

func GetNegativeFeedbacksByLookup(ctx context.Context, lookup TrackInsightLookup) ([]*TrackInsightFeedback, error) {
	lookup = normalizeTrackInsightLookup(lookup)
	var feedbacks []*TrackInsightFeedback
	base := GetDB().WithContext(ctx).
		Table("track_insight_feedbacks").
		Joins("JOIN track_insight ON track_insight_feedbacks.insight_id = track_insight.id").
		Where("track_insight_feedbacks.score < 0").
		Order("track_insight_feedbacks.created_at DESC")
	if lookup.TrackID > 0 {
		err := base.Session(&gorm.Session{}).
			Where("track_insight.track_id = ?", lookup.TrackID).
			Find(&feedbacks).Error
		if err == nil && len(feedbacks) > 0 {
			return feedbacks, nil
		}
		if err != nil {
			return nil, err
		}
	}
	err := base.Session(&gorm.Session{}).Where(
		"track_insight.artist = ? AND track_insight.album = ? AND track_insight.track = ?",
		lookup.Artist, lookup.Album, lookup.Track,
	).Find(&feedbacks).Error
	if err != nil {
		return nil, err
	}
	return feedbacks, nil
}

// GetTrackFeedbacksByLookup 获取某首曲目对应的有效正负反馈（全部差评以及附带文字评论的好评），供下次分析注入上下文。
func GetTrackFeedbacksByLookup(ctx context.Context, lookup TrackInsightLookup) ([]*TrackInsightFeedback, error) {
	lookup = normalizeTrackInsightLookup(lookup)
	var feedbacks []*TrackInsightFeedback
	base := GetDB().WithContext(ctx).
		Table("track_insight_feedbacks").
		Joins("JOIN track_insight ON track_insight_feedbacks.insight_id = track_insight.id").
		Where("track_insight_feedbacks.score < 0 OR (track_insight_feedbacks.score > 0 AND TRIM(track_insight_feedbacks.comment) <> '')").
		Order("track_insight_feedbacks.created_at DESC, track_insight_feedbacks.id DESC")
	if lookup.TrackID > 0 {
		err := base.Session(&gorm.Session{}).
			Where("track_insight.track_id = ?", lookup.TrackID).
			Find(&feedbacks).Error
		if err == nil && len(feedbacks) > 0 {
			return feedbacks, nil
		}
		if err != nil {
			return nil, err
		}
	}
	err := base.Session(&gorm.Session{}).Where(
		"track_insight.artist = ? AND track_insight.album = ? AND track_insight.track = ?",
		lookup.Artist, lookup.Album, lookup.Track,
	).Find(&feedbacks).Error
	if err != nil {
		return nil, err
	}
	return feedbacks, nil
}

// GetTrackInsightLatestFeedbackScores 获取指定曲目音眸的最新反馈分值，供列表轻量状态展示。
func GetTrackInsightLatestFeedbackScores(ctx context.Context, insightIDs []int64) (map[int64]int, error) {
	result := make(map[int64]int)
	if len(insightIDs) == 0 {
		return result, nil
	}

	type latestFeedbackRow struct {
		InsightID int64 `gorm:"column:insight_id"`
		Score     int   `gorm:"column:score"`
	}

	var rows []latestFeedbackRow
	err := GetDB().WithContext(ctx).
		Model(&TrackInsightFeedback{}).
		Select("insight_id, score").
		Where("insight_id IN ?", insightIDs).
		Order("created_at DESC, id DESC").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}

	for _, row := range rows {
		if _, ok := result[row.InsightID]; ok {
			continue
		}
		result[row.InsightID] = row.Score
	}

	return result, nil
}

func GetNegativeFeedbacksByTrack(ctx context.Context, artist, album, track string) ([]*TrackInsightFeedback, error) {
	return GetNegativeFeedbacksByLookup(ctx, TrackInsightLookup{Artist: artist, Album: album, Track: track})
}

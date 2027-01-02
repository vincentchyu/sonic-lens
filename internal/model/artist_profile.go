package model

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/vincentchyu/sonic-lens/common"
)

// ArtistProfile 维护艺术家轻量资料，供首页热门艺术家在响应层补充头像信息。
type ArtistProfile struct {
	ID                  int64  `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	ArtistName          string `gorm:"column:artist_name;type:varchar(255);not null;uniqueIndex:uk_artist_profile_artist_name" json:"artist_name"`
	NormalizedArtistKey string `gorm:"column:normalized_artist_key;type:varchar(255);not null;uniqueIndex:uk_artist_profile_normalized_key" json:"normalized_artist_key"`
	ArtistMBID          string `gorm:"column:artist_mbid;type:varchar(64);default:'';index:idx_artist_profile_mbid" json:"artist_mbid"`
	AvatarURL           string `gorm:"column:avatar_url;type:varchar(1024)" json:"avatar_url"`
	AvatarMime          string `gorm:"column:avatar_mime;type:varchar(128)" json:"avatar_mime"`
	AvatarObjectKey     string `gorm:"column:avatar_object_key;type:varchar(512);index:idx_artist_profile_avatar_object_key" json:"avatar_object_key"`
	// AvatarSourceMeta 保存最近一次外部头像拉取的原始响应 JSON，用于溯源核对来源与候选图片。
	AvatarSourceMeta string     `gorm:"column:avatar_source_meta;type:text" json:"avatar_source_meta"`
	Bio              string     `gorm:"column:bio;type:text" json:"bio"`
	BioSource        string     `gorm:"column:bio_source;type:varchar(64);not null;default:''" json:"bio_source"`
	BioSourceURL     string     `gorm:"column:bio_source_url;type:varchar(512);not null;default:''" json:"bio_source_url"`
	BioUpdatedAt     *time.Time `gorm:"column:bio_updated_at;type:timestamp;default:null" json:"bio_updated_at"`
	BioMeta          string     `gorm:"column:bio_meta;type:text" json:"bio_meta"`
	CreatedAt        time.Time  `gorm:"column:created_at;type:timestamp;default:CURRENT_TIMESTAMP" json:"created_at"`
	UpdatedAt        time.Time  `gorm:"column:updated_at;type:timestamp;default:CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP" json:"updated_at"`
}

func (ArtistProfile) TableName() string {
	return "artist_profile"
}

// ListArtistProfiles 返回艺术家资料分页结果。
func ListArtistProfiles(ctx context.Context, limit, offset int, keyword string) ([]ArtistProfile, int64, error) {
	return ListArtistProfilesWithFilter(ctx, limit, offset, keyword, false)
}

// ListArtistProfilesWithFilter 返回支持缺头像筛选的艺术家资料分页结果。
func ListArtistProfilesWithFilter(
	ctx context.Context, limit, offset int, keyword string, missingAvatarOnly bool,
) ([]ArtistProfile, int64, error) {
	return ListArtistProfilesWithOptions(ctx, limit, offset, keyword, missingAvatarOnly, "")
}

// resolveArtistProfileOrder 将排序参数安全映射为 SQL ORDER BY 子句（白名单防注入）。
func resolveArtistProfileOrder(sort string) string {
	switch strings.ToLower(strings.TrimSpace(sort)) {
	case "id_asc":
		return "id ASC"
	case "id_desc":
		return "id DESC"
	default:
		return "updated_at DESC, id DESC"
	}
}

// ListArtistProfilesWithOptions 返回支持缺头像筛选与安全排序（id_asc / id_desc / updated_desc）的艺术家资料分页结果。
func ListArtistProfilesWithOptions(
	ctx context.Context, limit, offset int, keyword string, missingAvatarOnly bool, sort string,
) ([]ArtistProfile, int64, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	db := GetDB().WithContext(ctx).Model(&ArtistProfile{})
	if missingAvatarOnly {
		db = db.Where("(avatar_url = '' OR avatar_url IS NULL) AND (avatar_object_key = '' OR avatar_object_key IS NULL)")
	}
	keyword = strings.TrimSpace(keyword)
	if keyword != "" {
		like := "%" + keyword + "%"
		normalized := NormalizeArtistProfileKey(keyword)
		if idVal, ok := parsePositiveID(keyword); ok {
			if normalized != "" {
				db = db.Where(
					"id = ? OR artist_name LIKE ? OR normalized_artist_key LIKE ?", idVal, like, "%"+normalized+"%",
				)
			} else {
				db = db.Where("id = ? OR artist_name LIKE ?", idVal, like)
			}
		} else if normalized != "" {
			db = db.Where("artist_name LIKE ? OR normalized_artist_key LIKE ?", like, "%"+normalized+"%")
		} else {
			db = db.Where("artist_name LIKE ?", like)
		}
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []ArtistProfile
	if err := db.Order(resolveArtistProfileOrder(sort)).Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// ArtistCandidateRow 描述从曲库聚合出的热门艺术家候选统计。
type ArtistCandidateRow struct {
	ArtistName string `gorm:"column:artist_name" json:"artist_name"`
	PlayCount  int64  `gorm:"column:play_count" json:"play_count"`
	TrackCount int64  `gorm:"column:track_count" json:"track_count"`
}

// ListArtistCandidatesFromTracks 从 track 表按播放量与曲目数双维度聚合候选艺术家，
// 确保“播放最多”和“收歌最全”两个维度的头部艺人均能进入候选列表，不受 top_artist_stat 快照行数限制。
func ListArtistCandidatesFromTracks(ctx context.Context, limit int) ([]ArtistCandidateRow, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	db := GetDB().WithContext(ctx)

	var byPlays []ArtistCandidateRow
	if err := db.Table("track").
		Select("TRIM(artist) AS artist_name, COALESCE(SUM(play_count), 0) AS play_count, COUNT(*) AS track_count").
		Where("artist <> '' AND TRIM(artist) <> ''").
		Group("TRIM(artist)").
		Order("play_count DESC, track_count DESC, artist_name ASC").
		Limit(limit).
		Scan(&byPlays).Error; err != nil {
		return nil, err
	}

	var byTracks []ArtistCandidateRow
	if err := db.Table("track").
		Select("TRIM(artist) AS artist_name, COALESCE(SUM(play_count), 0) AS play_count, COUNT(*) AS track_count").
		Where("artist <> '' AND TRIM(artist) <> ''").
		Group("TRIM(artist)").
		Order("track_count DESC, play_count DESC, artist_name ASC").
		Limit(limit).
		Scan(&byTracks).Error; err != nil {
		return nil, err
	}

	merged := make([]ArtistCandidateRow, 0, min(len(byPlays)+len(byTracks), limit))
	seen := make(map[string]int, len(byPlays)+len(byTracks))
	appendRows := func(rows []ArtistCandidateRow) {
		for _, r := range rows {
			name := strings.TrimSpace(r.ArtistName)
			key := NormalizeArtistProfileKey(name)
			if key == "" {
				continue
			}
			if idx, exists := seen[key]; exists {
				if r.PlayCount > merged[idx].PlayCount {
					merged[idx].PlayCount = r.PlayCount
				}
				if r.TrackCount > merged[idx].TrackCount {
					merged[idx].TrackCount = r.TrackCount
				}
				continue
			}
			if len(merged) >= limit {
				continue
			}
			r.ArtistName = name
			seen[key] = len(merged)
			merged = append(merged, r)
		}
	}

	// 交替插入两个维度的头部，保证播放榜与收歌榜在 limit 内都能完整覆盖。
	maxLen := max(len(byPlays), len(byTracks))
	for i := range maxLen {
		if i < len(byPlays) {
			appendRows(byPlays[i : i+1])
		}
		if i < len(byTracks) {
			appendRows(byTracks[i : i+1])
		}
		if len(merged) >= limit {
			break
		}
	}
	return merged, nil
}

// SearchArtistCandidatesFromTracks 按关键字在全量 track 表中模糊检索艺术家候选，不受热门榜数量截断。
func SearchArtistCandidatesFromTracks(ctx context.Context, keyword string, limit int) ([]ArtistCandidateRow, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	kw := strings.TrimSpace(keyword)
	if kw == "" {
		return ListArtistCandidatesFromTracks(ctx, limit)
	}
	db := GetDB().WithContext(ctx)
	like := "%" + kw + "%"
	var rows []ArtistCandidateRow
	if err := db.Table("track").
		Select("TRIM(artist) AS artist_name, COALESCE(SUM(play_count), 0) AS play_count, COUNT(*) AS track_count").
		Where("artist <> '' AND TRIM(artist) <> '' AND artist LIKE ?", like).
		Group("TRIM(artist)").
		Order("play_count DESC, track_count DESC, artist_name ASC").
		Limit(limit).
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].ArtistName = strings.TrimSpace(rows[i].ArtistName)
	}
	return rows, nil
}

// GetArtistProfilesByNames 按艺术家名批量查询资料。
func GetArtistProfilesByNames(ctx context.Context, artistNames []string) (map[string]ArtistProfile, error) {
	result := make(map[string]ArtistProfile, len(artistNames))
	if len(artistNames) == 0 {
		return result, nil
	}

	normalizedKeys := make([]string, 0, len(artistNames))
	for _, artistName := range artistNames {
		if key := NormalizeArtistProfileKey(artistName); key != "" {
			normalizedKeys = append(normalizedKeys, key)
		}
	}
	if len(normalizedKeys) == 0 {
		return result, nil
	}

	var rows []ArtistProfile
	if err := GetDB().WithContext(ctx).Where(
		"normalized_artist_key IN ?", normalizedKeys,
	).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.NormalizedArtistKey] = row
	}
	return result, nil
}

// UpsertArtistProfile 按 normalized key 写入或更新艺术家资料。
func UpsertArtistProfile(ctx context.Context, profile *ArtistProfile) error {
	return upsertArtistProfileTx(GetDB().WithContext(ctx), profile)
}

// NormalizeArtistProfileKey 统一艺术家资料索引键，避免上层重复散落归一规则。
func NormalizeArtistProfileKey(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	return strings.ToLower(common.ConversionSimplifiedFx(common.UnityFixAll(raw)))
}

func ensureArtistProfileIndexes(ctx context.Context) error {
	db := GetDB().WithContext(ctx)
	if !isMySQL(db) {
		return nil
	}

	migrator := db.Migrator()

	if !migrator.HasIndex(&ArtistProfile{}, "uk_artist_profile_normalized_key") {
		if err := db.Exec(
			"ALTER TABLE artist_profile ADD UNIQUE KEY uk_artist_profile_normalized_key (normalized_artist_key)",
		).Error; err != nil {
			return err
		}
	}

	return nil
}

func ensureDefaultArtistProfiles(ctx context.Context) error {
	defaultProfiles := []ArtistProfile{
		{
			ArtistName:          "Pink Floyd",
			NormalizedArtistKey: NormalizeArtistProfileKey("Pink Floyd"),
			AvatarMime:          "image/jpeg",
			AvatarObjectKey:     "artist/v1/originals/0081fdc20d001db4cab309e315b54888d8f17d68",
		},
	}

	for _, profile := range defaultProfiles {
		if err := GetDB().WithContext(ctx).Clauses(
			clause.OnConflict{
				Columns:   []clause.Column{{Name: "normalized_artist_key"}},
				DoNothing: true,
			},
		).Create(&profile).Error; err != nil {
			if isLegacyDashboardSchemaError(err) {
				return nil
			}
			return err
		}
	}

	return nil
}

func upsertArtistProfileTx(tx *gorm.DB, profile *ArtistProfile) error {
	if tx == nil || profile == nil {
		return nil
	}
	profile.ArtistName = strings.TrimSpace(profile.ArtistName)
	profile.NormalizedArtistKey = NormalizeArtistProfileKey(profile.ArtistName)
	profile.AvatarURL = strings.TrimSpace(profile.AvatarURL)
	profile.AvatarMime = strings.TrimSpace(profile.AvatarMime)
	profile.AvatarObjectKey = strings.TrimSpace(profile.AvatarObjectKey)
	profile.AvatarSourceMeta = strings.TrimSpace(profile.AvatarSourceMeta)
	profile.ArtistMBID = strings.TrimSpace(profile.ArtistMBID)
	if profile.ArtistName == "" || profile.NormalizedArtistKey == "" {
		return fmt.Errorf("artist name is required")
	}

	now := tx.NowFunc()
	profile.UpdatedAt = now
	if profile.CreatedAt.IsZero() {
		profile.CreatedAt = now
	}

	if err := tx.Clauses(
		clause.OnConflict{
			Columns: []clause.Column{{Name: "normalized_artist_key"}},
			DoUpdates: clause.Assignments(
				map[string]interface{}{
					"artist_name":           profile.ArtistName,
					"normalized_artist_key": profile.NormalizedArtistKey,
					"avatar_url":            profile.AvatarURL,
					"avatar_mime":           profile.AvatarMime,
					"avatar_object_key":     profile.AvatarObjectKey,
					"avatar_source_meta":    profile.AvatarSourceMeta,
					// artist_mbid 仅在数据库原值为空且传入非空时补齐，绝不覆盖人工维护的权威 MBID。
					"artist_mbid": gorm.Expr(
						"CASE WHEN (artist_mbid = '' OR artist_mbid IS NULL) AND ? <> '' THEN ? ELSE artist_mbid END",
						profile.ArtistMBID, profile.ArtistMBID,
					),
					"updated_at": now,
				},
			),
		},
	).Create(profile).Error; err != nil {
		return err
	}

	stored, err := getArtistProfileByNormalizedKeyTx(tx, profile.NormalizedArtistKey)
	if err != nil {
		return err
	}
	*profile = *stored
	return nil
}

func getArtistProfileByNormalizedKeyTx(tx *gorm.DB, normalizedKey string) (*ArtistProfile, error) {
	var profile ArtistProfile
	err := tx.Where("normalized_artist_key = ?", strings.TrimSpace(normalizedKey)).First(&profile).Error
	if err != nil {
		return nil, err
	}
	return &profile, nil
}

// GetArtistProfileByID 按主键查询艺术家资料。
func GetArtistProfileByID(ctx context.Context, id int64) (*ArtistProfile, error) {
	if id <= 0 {
		return nil, gorm.ErrRecordNotFound
	}
	var profile ArtistProfile
	if err := GetDB().WithContext(ctx).Where("id = ?", id).First(&profile).Error; err != nil {
		return nil, err
	}
	return &profile, nil
}

// UpdateArtistProfileAvatar 仅更新头像三字段与溯源 JSON，不触碰 artist_name/artist_mbid 等其他列。
func UpdateArtistProfileAvatar(
	ctx context.Context, normalizedKey string, avatarURL, avatarMime, avatarObjectKey, sourceMeta string,
) error {
	if strings.TrimSpace(normalizedKey) == "" {
		return fmt.Errorf("normalized artist key is required")
	}
	return GetDB().WithContext(ctx).Model(&ArtistProfile{}).
		Where("normalized_artist_key = ?", strings.TrimSpace(normalizedKey)).
		Updates(
			map[string]interface{}{
				"avatar_url":         strings.TrimSpace(avatarURL),
				"avatar_mime":        strings.TrimSpace(avatarMime),
				"avatar_object_key":  strings.TrimSpace(avatarObjectKey),
				"avatar_source_meta": strings.TrimSpace(sourceMeta),
				"updated_at":         time.Now(),
			},
		).Error
}

// UpdateArtistProfileMBID 仅在档案 MBID 为空时回填，避免覆盖人工确认过的权威 MBID。
func UpdateArtistProfileMBID(ctx context.Context, id int64, mbid string) error {
	if id <= 0 || strings.TrimSpace(mbid) == "" {
		return fmt.Errorf("artist profile id and mbid are required")
	}
	return GetDB().WithContext(ctx).Model(&ArtistProfile{}).
		Where("id = ? AND (artist_mbid = '' OR artist_mbid IS NULL)", id).
		Update("artist_mbid", strings.TrimSpace(mbid)).Error
}

// UpdateArtistProfileBio 仅更新艺术家简介相关字段（含结构化 Infobox JSON），不触碰头像、MBID 等其他档案字段。
func UpdateArtistProfileBio(ctx context.Context, id int64, bio, source, sourceURL, bioMeta string) (
	*ArtistProfile, error,
) {
	if id <= 0 {
		return nil, gorm.ErrRecordNotFound
	}
	now := time.Now()
	var updated ArtistProfile
	err := InTx(
		ctx, func(tx *gorm.DB) error {
			if err := tx.First(&updated, id).Error; err != nil {
				return err
			}
			updates := map[string]any{
				"bio":            strings.TrimSpace(bio),
				"bio_source":     strings.TrimSpace(source),
				"bio_source_url": strings.TrimSpace(sourceURL),
				"bio_updated_at": now,
				"updated_at":     now,
			}
			if strings.TrimSpace(bioMeta) != "" {
				updates["bio_meta"] = strings.TrimSpace(bioMeta)
			}
			if err := tx.Model(&updated).Updates(updates).Error; err != nil {
				return err
			}
			return tx.First(&updated, id).Error
		},
	)
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

// GetArtistProfileByNormalizedKey 按归一化索引键查询艺术家资料。
func GetArtistProfileByNormalizedKey(ctx context.Context, normalizedKey string) (*ArtistProfile, error) {
	if strings.TrimSpace(normalizedKey) == "" {
		return nil, gorm.ErrRecordNotFound
	}
	var profile ArtistProfile
	if err := GetDB().WithContext(ctx).
		Where("normalized_artist_key = ?", strings.TrimSpace(normalizedKey)).
		First(&profile).Error; err != nil {
		return nil, err
	}
	return &profile, nil
}

// ArtistCatalogDigest 描述客户端艺术家目录快照的轻量变更指纹，避免全量拉取。
type ArtistCatalogDigest struct {
	Total        int64  `gorm:"column:total"`
	SumID        int64  `gorm:"column:sum_id"`
	AvatarCount  int64  `gorm:"column:avatar_count"`
	MaxUpdatedAt string `gorm:"column:max_updated_at"`
}

// ArtistCatalogItem 描述客户端艺术家目录快照的精简列，排除 bio/bio_meta/avatar_source_meta 等重字段。
type ArtistCatalogItem struct {
	ID                  int64  `gorm:"column:id"`
	ArtistName          string `gorm:"column:artist_name"`
	NormalizedArtistKey string `gorm:"column:normalized_artist_key"`
	ArtistMBID          string `gorm:"column:artist_mbid"`
	AvatarURL           string `gorm:"column:avatar_url"`
	AvatarObjectKey     string `gorm:"column:avatar_object_key"`
}

// GetArtistCatalogDigest 通过单条聚合 SQL 计算已建档艺术家目录的变更指纹。
func GetArtistCatalogDigest(ctx context.Context) (ArtistCatalogDigest, error) {
	var digest ArtistCatalogDigest
	err := GetDB().WithContext(ctx).
		Table("artist_profile").
		Select(
			`COUNT(*) AS total,
			COALESCE(SUM(id), 0) AS sum_id,
			COALESCE(SUM(CASE WHEN (avatar_url <> '' AND avatar_url IS NOT NULL) OR (avatar_object_key <> '' AND avatar_object_key IS NOT NULL) THEN 1 ELSE 0 END), 0) AS avatar_count,
			COALESCE(MAX(updated_at), '') AS max_updated_at`,
		).
		Scan(&digest).Error
	if err != nil {
		return ArtistCatalogDigest{}, err
	}
	return digest, nil
}

// ListArtistCatalogItems 查询面向客户端目录快照的全部精简艺术家记录。
func ListArtistCatalogItems(ctx context.Context) ([]ArtistCatalogItem, error) {
	var rows []ArtistCatalogItem
	err := GetDB().WithContext(ctx).
		Table("artist_profile").
		Select("id, artist_name, normalized_artist_key, artist_mbid, avatar_url, avatar_object_key").
		Order("artist_name ASC, id ASC").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

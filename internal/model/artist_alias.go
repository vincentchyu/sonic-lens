package model

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/vincentchyu/sonic-lens/common"
)

const (
	// ArtistAliasStatusPending 表示由曲库反查自动发现、等待人工确认的别名候选。
	ArtistAliasStatusPending = "pending"
	// ArtistAliasStatusConfirmed 表示已确认并在实时采集热路径生效的别名规则。
	ArtistAliasStatusConfirmed = "confirmed"
	// ArtistAliasStatusIgnored 表示已忽略的别名候选，避免重复打扰。
	ArtistAliasStatusIgnored = "ignored"

	// ArtistAliasScopeBoth 同时作用于曲目艺术家与专辑艺术家。
	ArtistAliasScopeBoth = "both"
	// ArtistAliasScopeArtist 仅作用于曲目艺术家。
	ArtistAliasScopeArtist = "artist"
	// ArtistAliasScopeAlbumArtist 仅作用于专辑艺术家。
	ArtistAliasScopeAlbumArtist = "album_artist"

	// ArtistAliasSourceSeed 内置默认映射种子。
	ArtistAliasSourceSeed = "seed"
	// ArtistAliasSourceManual Admin 手动维护。
	ArtistAliasSourceManual = "manual"
	// ArtistAliasSourceMusicBrainz 来自 MusicBrainz Artist Aliases 导入。
	ArtistAliasSourceMusicBrainz = "musicbrainz"
	// ArtistAliasSourceLibraryHint 来自已归因曲库反查自动提示。
	ArtistAliasSourceLibraryHint = "library_hint"
)

// ErrArtistAliasCycle 表示待写入或启用的别名规则会与现有已确认规则形成反向或循环映射。
var ErrArtistAliasCycle = errors.New("检测到反向或循环艺术家别名规则")

// ArtistAlias 维护艺术家别名到权威规范名的持久化映射规则，
// 解决 Apple Music 等播放器按地区强行翻译繁体名或罗马字的问题。
type ArtistAlias struct {
	ID                 int64     `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	AliasName          string    `gorm:"column:alias_name;type:varchar(255);not null" json:"alias_name"`
	NormalizedAliasKey string    `gorm:"column:normalized_alias_key;type:varchar(255);not null;uniqueIndex:uk_artist_alias_normalized_key" json:"normalized_alias_key"`
	CanonicalName      string    `gorm:"column:canonical_name;type:varchar(255);not null;index:idx_artist_alias_canonical_name" json:"canonical_name"`
	Scope              string    `gorm:"column:scope;type:varchar(16);not null;default:'both'" json:"scope"`
	ArtistMBID         string    `gorm:"column:artist_mbid;type:varchar(64);default:'';index:idx_artist_alias_mbid" json:"artist_mbid"`
	Source             string    `gorm:"column:source;type:varchar(32);not null;default:'manual'" json:"source"`
	Status             string    `gorm:"column:status;type:varchar(16);not null;default:'confirmed';index:idx_artist_alias_status" json:"status"`
	SampleAlbum        string    `gorm:"column:sample_album;type:varchar(255);default:''" json:"sample_album"`
	CreatedAt          time.Time `gorm:"column:created_at;type:timestamp;default:CURRENT_TIMESTAMP" json:"created_at"`
	UpdatedAt          time.Time `gorm:"column:updated_at;type:timestamp;default:CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP" json:"updated_at"`
}

func (ArtistAlias) TableName() string {
	return "artist_alias"
}

// NormalizeArtistAliasKey 生成艺术家别名唯一归一化键，确保繁简异体与大小写自动去重。
func NormalizeArtistAliasKey(name string) string {
	return strings.ToLower(common.ConversionSimplifiedFx(strings.TrimSpace(name)))
}

func normalizeArtistAliasScope(scope string) string {
	switch strings.TrimSpace(strings.ToLower(scope)) {
	case ArtistAliasScopeArtist:
		return ArtistAliasScopeArtist
	case ArtistAliasScopeAlbumArtist:
		return ArtistAliasScopeAlbumArtist
	default:
		return ArtistAliasScopeBoth
	}
}

func normalizeArtistAliasStatus(status string) string {
	switch strings.TrimSpace(strings.ToLower(status)) {
	case ArtistAliasStatusPending:
		return ArtistAliasStatusPending
	case ArtistAliasStatusIgnored:
		return ArtistAliasStatusIgnored
	default:
		return ArtistAliasStatusConfirmed
	}
}

func normalizeArtistAliasRecord(alias *ArtistAlias) error {
	if alias == nil {
		return errors.New("artist alias is nil")
	}
	alias.AliasName = strings.TrimSpace(alias.AliasName)
	alias.CanonicalName = strings.TrimSpace(alias.CanonicalName)
	if alias.AliasName == "" {
		return errors.New("alias_name 不能为空")
	}
	if alias.CanonicalName == "" {
		return errors.New("canonical_name 不能为空")
	}
	alias.NormalizedAliasKey = NormalizeArtistAliasKey(alias.AliasName)
	if alias.NormalizedAliasKey == "" {
		return errors.New("normalized_alias_key 不能为空")
	}
	alias.Scope = normalizeArtistAliasScope(alias.Scope)
	alias.Status = normalizeArtistAliasStatus(alias.Status)
	alias.Source = cmp.Or(strings.TrimSpace(alias.Source), ArtistAliasSourceManual)
	alias.ArtistMBID = strings.TrimSpace(alias.ArtistMBID)
	alias.SampleAlbum = strings.TrimSpace(alias.SampleAlbum)
	return nil
}

// ListConfirmedArtistAliases 返回全部已确认生效的别名规则，供内存缓存全量加载。
func ListConfirmedArtistAliases(ctx context.Context) ([]ArtistAlias, error) {
	db := GetDB()
	if db == nil {
		return nil, errors.New("database is not initialized")
	}
	var rows []ArtistAlias
	if err := db.WithContext(ctx).
		Where("status = ?", ArtistAliasStatusConfirmed).
		Order("id ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// ListArtistAliasesByKeys 批量按归一化键查询已有别名记录。
func ListArtistAliasesByKeys(ctx context.Context, keys []string) (map[string]ArtistAlias, error) {
	result := make(map[string]ArtistAlias)
	if len(keys) == 0 {
		return result, nil
	}
	var rows []ArtistAlias
	if err := GetDB().WithContext(ctx).
		Where("normalized_alias_key IN ?", keys).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.NormalizedAliasKey] = row
	}
	return result, nil
}

// ListArtistAliases 分页检索艺术家别名规则，支持按状态与关键字过滤。
func ListArtistAliases(ctx context.Context, status, keyword string, limit, offset int) ([]ArtistAlias, int64, error) {
	limit, offset = normalizeAdminPage(limit, offset)
	db := GetDB().WithContext(ctx).Model(&ArtistAlias{})

	if s := strings.TrimSpace(strings.ToLower(status)); s != "" {
		db = db.Where("status = ?", s)
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		normKey := NormalizeArtistAliasKey(kw)
		if idVal, ok := parsePositiveID(kw); ok {
			db = db.Where(
				"id = ? OR alias_name LIKE ? OR normalized_alias_key LIKE ? OR canonical_name LIKE ? OR sample_album LIKE ?",
				idVal, like, "%"+normKey+"%", like, like,
			)
		} else {
			db = db.Where(
				"alias_name LIKE ? OR normalized_alias_key LIKE ? OR canonical_name LIKE ? OR artist_mbid LIKE ? OR sample_album LIKE ?",
				like, "%"+normKey+"%", like, like, like,
			)
		}
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []ArtistAlias
	if err := db.Order("CASE WHEN status = 'pending' THEN 0 WHEN status = 'confirmed' THEN 1 ELSE 2 END, updated_at DESC, id DESC").
		Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// CountPendingArtistAliases 返回待确认的别名候选数量，供 Admin 徽标展示。
func CountPendingArtistAliases(ctx context.Context) (int64, error) {
	var cnt int64
	err := GetDB().WithContext(ctx).Model(&ArtistAlias{}).
		Where("status = ?", ArtistAliasStatusPending).
		Count(&cnt).Error
	return cnt, err
}

// detectArtistAliasCycleTx 沿着已确认别名映射链检查写入 aliasKey -> canonicalName 是否会成环。
// 若检测到环路，返回直接构成环路的已确认规则。
func detectArtistAliasCycleTx(tx *gorm.DB, aliasKey, canonicalName string, excludeID int64) (*ArtistAlias, error) {
	if aliasKey == "" {
		return nil, nil
	}
	nextKey := NormalizeArtistAliasKey(canonicalName)
	if nextKey == "" || nextKey == aliasKey {
		return nil, nil
	}
	visited := map[string]struct{}{aliasKey: {}}
	const maxHops = 16
	for range maxHops {
		if _, seen := visited[nextKey]; seen {
			return nil, nil
		}
		visited[nextKey] = struct{}{}

		query := tx.Model(&ArtistAlias{}).
			Where("normalized_alias_key = ? AND status = ?", nextKey, ArtistAliasStatusConfirmed)
		if excludeID > 0 {
			query = query.Where("id <> ?", excludeID)
		}
		var hop ArtistAlias
		err := query.First(&hop).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		hopTargetKey := NormalizeArtistAliasKey(hop.CanonicalName)
		if hopTargetKey == aliasKey {
			return &hop, nil
		}
		if hopTargetKey == "" || hopTargetKey == nextKey {
			return nil, nil
		}
		nextKey = hopTargetKey
	}
	return nil, nil
}

// ReconcileReverseAndChainedAliases 在纠偏确定 target 为权威规范名后，
// 自动将反向规则 target -> source 置为 ignored，并将其他指向 source 的规则改指 target。
func ReconcileReverseAndChainedAliases(ctx context.Context, sourceArtist, targetArtist string) (int64, int64, error) {
	source := strings.TrimSpace(sourceArtist)
	target := strings.TrimSpace(targetArtist)
	sourceKey := NormalizeArtistAliasKey(source)
	targetKey := NormalizeArtistAliasKey(target)
	if sourceKey == "" || targetKey == "" || sourceKey == targetKey {
		return 0, 0, nil
	}
	var ignoredCount, redirectedCount int64
	err := InTx(
		ctx, func(tx *gorm.DB) error {
			now := tx.NowFunc()
			var reverseRows []ArtistAlias
			if err := tx.Model(&ArtistAlias{}).
				Where("normalized_alias_key = ? AND status = ?", targetKey, ArtistAliasStatusConfirmed).
				Find(&reverseRows).Error; err != nil {
				return fmt.Errorf("查询反向别名规则失败: %w", err)
			}
			for _, row := range reverseRows {
				if NormalizeArtistAliasKey(row.CanonicalName) != sourceKey {
					continue
				}
				if err := tx.Model(&ArtistAlias{}).
					Where("id = ?", row.ID).
					Updates(
						map[string]any{
							"status":     ArtistAliasStatusIgnored,
							"updated_at": now,
						},
					).Error; err != nil {
					return fmt.Errorf("禁用反向别名规则 #%d 失败: %w", row.ID, err)
				}
				ignoredCount++
			}

			var chainedRows []ArtistAlias
			if err := tx.Model(&ArtistAlias{}).
				Where(
					"canonical_name = ? AND normalized_alias_key <> ? AND normalized_alias_key <> ?", source, sourceKey,
					targetKey,
				).
				Find(&chainedRows).Error; err != nil {
				return fmt.Errorf("查询链式别名规则失败: %w", err)
			}
			for _, row := range chainedRows {
				if err := tx.Model(&ArtistAlias{}).
					Where("id = ?", row.ID).
					Updates(
						map[string]any{
							"canonical_name": target,
							"updated_at":     now,
						},
					).Error; err != nil {
					return fmt.Errorf("重定向链式别名规则 #%d 失败: %w", row.ID, err)
				}
				redirectedCount++
			}
			return nil
		},
	)
	return ignoredCount, redirectedCount, err
}

// UpsertArtistAlias 按 normalized_alias_key 幂等新增或覆盖别名规则。
func UpsertArtistAlias(ctx context.Context, alias *ArtistAlias) (*ArtistAlias, error) {
	if err := normalizeArtistAliasRecord(alias); err != nil {
		return nil, err
	}
	db := GetDB().WithContext(ctx)
	if alias.Status == ArtistAliasStatusConfirmed {
		conflict, err := detectArtistAliasCycleTx(db, alias.NormalizedAliasKey, alias.CanonicalName, 0)
		if err != nil {
			return nil, fmt.Errorf("检测别名环路失败: %w", err)
		}
		if conflict != nil {
			return nil, fmt.Errorf(
				"%w：已存在 %q → %q (#%d)，请先修改或忽略反向规则",
				ErrArtistAliasCycle, conflict.AliasName, conflict.CanonicalName, conflict.ID,
			)
		}
	}
	now := db.NowFunc()
	alias.UpdatedAt = now
	if alias.CreatedAt.IsZero() {
		alias.CreatedAt = now
	}

	err := db.Clauses(
		clause.OnConflict{
			Columns: []clause.Column{{Name: "normalized_alias_key"}},
			DoUpdates: clause.Assignments(
				map[string]any{
					"alias_name":     alias.AliasName,
					"canonical_name": alias.CanonicalName,
					"scope":          alias.Scope,
					"artist_mbid":    alias.ArtistMBID,
					"source":         alias.Source,
					"status":         alias.Status,
					"sample_album":   alias.SampleAlbum,
					"updated_at":     now,
				},
			),
		},
	).Create(alias).Error
	if err != nil {
		return nil, err
	}

	var stored ArtistAlias
	if err := db.
		Where("normalized_alias_key = ?", alias.NormalizedAliasKey).
		First(&stored).Error; err != nil {
		return nil, err
	}
	return &stored, nil
}

// SeedArtistAliasesIfAbsent 幂等写入内置映射种子，仅在键不存在时插入，不覆盖用户修改。
func SeedArtistAliasesIfAbsent(ctx context.Context, seeds []ArtistAlias) error {
	if len(seeds) == 0 {
		return nil
	}
	db := GetDB()
	if db == nil {
		return errors.New("database is not initialized")
	}
	now := db.WithContext(ctx).NowFunc()
	valid := make([]ArtistAlias, 0, len(seeds))
	for _, s := range seeds {
		item := s
		if item.Source == "" {
			item.Source = ArtistAliasSourceSeed
		}
		if item.Status == "" {
			item.Status = ArtistAliasStatusConfirmed
		}
		if err := normalizeArtistAliasRecord(&item); err != nil {
			continue
		}
		item.CreatedAt = now
		item.UpdatedAt = now
		valid = append(valid, item)
	}
	if len(valid) == 0 {
		return nil
	}
	return db.WithContext(ctx).Clauses(
		clause.OnConflict{
			Columns:   []clause.Column{{Name: "normalized_alias_key"}},
			DoNothing: true,
		},
	).Create(&valid).Error
}

// UpsertPendingArtistAliasHint 由曲库反查触发，写入或更新待确认别名候选；
// 若已存在 confirmed 或 ignored 记录则直接跳过，绝不覆盖人工决策。
func UpsertPendingArtistAliasHint(ctx context.Context, aliasName, canonicalName, sampleAlbum string) error {
	aliasKey := NormalizeArtistAliasKey(aliasName)
	canonicalKey := NormalizeArtistAliasKey(canonicalName)
	if aliasKey == "" || canonicalKey == "" || aliasKey == canonicalKey {
		return nil
	}
	db := GetDB()
	if db == nil {
		return nil
	}
	var existing ArtistAlias
	err := db.WithContext(ctx).
		Where("normalized_alias_key = ?", aliasKey).
		First(&existing).Error
	if err == nil {
		if existing.Status == ArtistAliasStatusConfirmed || existing.Status == ArtistAliasStatusIgnored {
			return nil
		}
		return db.WithContext(ctx).Model(&ArtistAlias{}).
			Where("id = ?", existing.ID).
			Updates(
				map[string]any{
					"canonical_name": strings.TrimSpace(canonicalName),
					"sample_album":   strings.TrimSpace(sampleAlbum),
					"updated_at":     db.NowFunc(),
				},
			).Error
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	hint := &ArtistAlias{
		AliasName:          strings.TrimSpace(aliasName),
		NormalizedAliasKey: aliasKey,
		CanonicalName:      strings.TrimSpace(canonicalName),
		Scope:              ArtistAliasScopeBoth,
		Source:             ArtistAliasSourceLibraryHint,
		Status:             ArtistAliasStatusPending,
		SampleAlbum:        strings.TrimSpace(sampleAlbum),
	}
	return db.WithContext(ctx).Clauses(
		clause.OnConflict{
			Columns:   []clause.Column{{Name: "normalized_alias_key"}},
			DoNothing: true,
		},
	).Create(hint).Error
}

// UpdateArtistAlias 按白名单字段更新别名规则并同步归一化键。
func UpdateArtistAlias(ctx context.Context, id int64, fields map[string]any) (*ArtistAlias, error) {
	if id <= 0 {
		return nil, errors.New("无效的别名规则 ID")
	}
	updates := make(map[string]any, len(fields)+1)
	for k, v := range fields {
		switch k {
		case "alias_name":
			if s, ok := v.(string); ok {
				s = strings.TrimSpace(s)
				if s == "" {
					return nil, errors.New("alias_name 不能为空")
				}
				updates["alias_name"] = s
				updates["normalized_alias_key"] = NormalizeArtistAliasKey(s)
			}
		case "canonical_name":
			if s, ok := v.(string); ok {
				s = strings.TrimSpace(s)
				if s == "" {
					return nil, errors.New("canonical_name 不能为空")
				}
				updates["canonical_name"] = s
			}
		case "scope":
			if s, ok := v.(string); ok {
				updates["scope"] = normalizeArtistAliasScope(s)
			}
		case "status":
			if s, ok := v.(string); ok {
				updates["status"] = normalizeArtistAliasStatus(s)
			}
		case "artist_mbid":
			if s, ok := v.(string); ok {
				updates["artist_mbid"] = strings.TrimSpace(s)
			}
		case "sample_album":
			if s, ok := v.(string); ok {
				updates["sample_album"] = strings.TrimSpace(s)
			}
		}
	}
	if len(updates) == 0 {
		return nil, errors.New("未提供任何可更新的别名字段")
	}
	db := GetDB().WithContext(ctx)
	var current ArtistAlias
	if err := db.Where("id = ?", id).First(&current).Error; err != nil {
		return nil, err
	}
	finalStatus := current.Status
	if s, ok := updates["status"].(string); ok {
		finalStatus = s
	}
	finalAliasKey := current.NormalizedAliasKey
	if s, ok := updates["normalized_alias_key"].(string); ok {
		finalAliasKey = s
	}
	finalCanonical := current.CanonicalName
	if s, ok := updates["canonical_name"].(string); ok {
		finalCanonical = s
	}
	if finalStatus == ArtistAliasStatusConfirmed {
		conflict, err := detectArtistAliasCycleTx(db, finalAliasKey, finalCanonical, id)
		if err != nil {
			return nil, fmt.Errorf("检测别名环路失败: %w", err)
		}
		if conflict != nil {
			return nil, fmt.Errorf(
				"%w：已存在 %q → %q (#%d)，请先修改或忽略反向规则",
				ErrArtistAliasCycle, conflict.AliasName, conflict.CanonicalName, conflict.ID,
			)
		}
	}
	updates["updated_at"] = db.NowFunc()

	res := db.Model(&ArtistAlias{}).Where("id = ?", id).Updates(updates)
	if res.Error != nil {
		return nil, fmt.Errorf("更新艺术家别名失败: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	var updated ArtistAlias
	if err := GetDB().WithContext(ctx).Where("id = ?", id).First(&updated).Error; err != nil {
		return nil, err
	}
	return &updated, nil
}

// DeleteArtistAlias 删除指定艺术家别名规则。
func DeleteArtistAlias(ctx context.Context, id int64) error {
	if id <= 0 {
		return errors.New("无效的别名规则 ID")
	}
	return GetDB().WithContext(ctx).Where("id = ?", id).Delete(&ArtistAlias{}).Error
}

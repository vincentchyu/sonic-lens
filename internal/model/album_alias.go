package model

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/vincentchyu/sonic-lens/common"
)

const (
	// AlbumAliasStatusPending 表示等待人工确认的专辑别名候选。
	AlbumAliasStatusPending = "pending"
	// AlbumAliasStatusConfirmed 表示已确认并在实时采集与流水重放热路径生效的规则。
	AlbumAliasStatusConfirmed = "confirmed"
	// AlbumAliasStatusIgnored 表示已忽略的别名候选，避免重复提示。
	AlbumAliasStatusIgnored = "ignored"

	// AlbumAliasSourceManual Admin 手动维护。
	AlbumAliasSourceManual = "manual"
	// AlbumAliasSourcePendingWorkItem 待归因工单归并后自动沉淀。
	AlbumAliasSourcePendingWorkItem = "pending_work_item"
	// AlbumAliasSourceMerge 专辑合并后自动沉淀。
	AlbumAliasSourceMerge = "merge"
	// AlbumAliasSourceMusicBrainz 来自 MusicBrainz Release Alias。
	AlbumAliasSourceMusicBrainz = "musicbrainz"
	// AlbumAliasSourceSeed 内置种子。
	AlbumAliasSourceSeed = "seed"
)

// AlbumAlias 维护本地化/异体专辑标题到权威 album.id 的映射规则，
// 用于弹性消化 Apple Music 等播放器按地区翻译专辑标题的问题。
type AlbumAlias struct {
	ID                   int64     `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	AlbumID              int64     `gorm:"column:album_id;type:bigint;not null;index:idx_album_alias_album_id" json:"album_id"`
	AliasTitle           string    `gorm:"column:alias_title;type:varchar(255);not null" json:"alias_title"`
	NormalizedArtistKey  string    `gorm:"column:normalized_artist_key;type:varchar(255);not null;uniqueIndex:uk_album_alias_artist_title" json:"normalized_artist_key"`
	NormalizedAliasTitle string    `gorm:"column:normalized_alias_title;type:varchar(255);not null;uniqueIndex:uk_album_alias_artist_title" json:"normalized_alias_title"`
	CanonicalTitle       string    `gorm:"column:canonical_title;type:varchar(255);default:''" json:"canonical_title"`
	Source               string    `gorm:"column:source;type:varchar(32);not null;default:'manual'" json:"source"`
	Status               string    `gorm:"column:status;type:varchar(16);not null;default:'confirmed';index:idx_album_alias_status" json:"status"`
	CreatedAt            time.Time `gorm:"column:created_at;type:timestamp;default:CURRENT_TIMESTAMP" json:"created_at"`
	UpdatedAt            time.Time `gorm:"column:updated_at;type:timestamp;default:CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP" json:"updated_at"`
}

func (AlbumAlias) TableName() string {
	return "album_alias"
}

func normalizeAlbumAliasStatus(status string) string {
	switch strings.TrimSpace(strings.ToLower(status)) {
	case AlbumAliasStatusPending:
		return AlbumAliasStatusPending
	case AlbumAliasStatusIgnored:
		return AlbumAliasStatusIgnored
	default:
		return AlbumAliasStatusConfirmed
	}
}

func normalizeAlbumAliasRecord(alias *AlbumAlias, artist string) error {
	if alias == nil {
		return errors.New("album alias is nil")
	}
	if alias.AlbumID <= 0 {
		return errors.New("album_id 必须大于 0")
	}
	alias.AliasTitle = strings.TrimSpace(alias.AliasTitle)
	if alias.AliasTitle == "" {
		return errors.New("alias_title 不能为空")
	}
	if strings.TrimSpace(artist) != "" {
		alias.NormalizedArtistKey = NormalizeArtistAliasKey(artist)
	} else {
		alias.NormalizedArtistKey = strings.ToLower(strings.TrimSpace(alias.NormalizedArtistKey))
	}
	if alias.NormalizedArtistKey == "" {
		return errors.New("normalized_artist_key 不能为空")
	}
	alias.NormalizedAliasTitle = common.NormalizeAlbumAliasTitleKey(alias.AliasTitle)
	if alias.NormalizedAliasTitle == "" {
		return errors.New("normalized_alias_title 不能为空")
	}
	alias.CanonicalTitle = strings.TrimSpace(alias.CanonicalTitle)
	alias.Source = cmp.Or(strings.TrimSpace(alias.Source), AlbumAliasSourceManual)
	alias.Status = normalizeAlbumAliasStatus(alias.Status)
	return nil
}

// ListConfirmedAlbumAliases 返回全部已确认生效的专辑别名规则，实时关联 album.name 作为权威标题，
// 防止专辑改名后 canonical_title 快照过期导致内存缓存返回旧名称。
func ListConfirmedAlbumAliases(ctx context.Context) ([]AlbumAlias, error) {
	db := GetDB()
	if db == nil {
		return nil, errors.New("database is not initialized")
	}
	var rows []AlbumAlias
	err := db.WithContext(ctx).
		Table("album_alias").
		Select("album_alias.id, album_alias.album_id, album_alias.alias_title, album_alias.normalized_artist_key, album_alias.normalized_alias_title, COALESCE(NULLIF(a.name, ''), album_alias.canonical_title) AS canonical_title, album_alias.source, album_alias.status, album_alias.created_at, album_alias.updated_at").
		Joins("LEFT JOIN album a ON a.id = album_alias.album_id").
		Where("album_alias.status = ?", AlbumAliasStatusConfirmed).
		Order("album_alias.id ASC").
		Find(&rows).Error
	return rows, err
}

// ListAlbumAliasesByAlbumID 返回指定专辑下的全部别名规则（含 confirmed / pending / ignored），供管理后台展示。
func ListAlbumAliasesByAlbumID(ctx context.Context, albumID int64) ([]AlbumAlias, error) {
	db := GetDB()
	if db == nil {
		return nil, errors.New("database is not initialized")
	}
	var rows []AlbumAlias
	err := db.WithContext(ctx).
		Where("album_id = ?", albumID).
		Order("CASE WHEN status = 'confirmed' THEN 0 WHEN status = 'pending' THEN 1 ELSE 2 END, id DESC").
		Find(&rows).Error
	return rows, err
}

// SetAlbumAliasStatus 更新专辑别名状态（用于启停切换）。
func SetAlbumAliasStatus(ctx context.Context, id int64, status string) (*AlbumAlias, error) {
	db := GetDB()
	if db == nil {
		return nil, errors.New("database is not initialized")
	}
	normalized := normalizeAlbumAliasStatus(status)
	var row AlbumAlias
	if err := db.WithContext(ctx).First(&row, id).Error; err != nil {
		return nil, err
	}
	if err := db.WithContext(ctx).Model(&row).Updates(
		map[string]any{
			"status": normalized,
		},
	).Error; err != nil {
		return nil, err
	}
	row.Status = normalized
	return &row, nil
}

// DeleteAlbumAlias 删除指定的专辑别名映射规则（配置规则表，允许清理误录条目）。
func DeleteAlbumAlias(ctx context.Context, id int64) error {
	db := GetDB()
	if db == nil {
		return errors.New("database is not initialized")
	}
	return db.WithContext(ctx).Delete(&AlbumAlias{}, id).Error
}

// UpsertAlbumAliasTx 在事务内幂等写入或更新专辑别名规则。
func UpsertAlbumAliasTx(tx *gorm.DB, alias *AlbumAlias, artist string) error {
	if tx == nil {
		return errors.New("tx is nil")
	}
	if err := normalizeAlbumAliasRecord(alias, artist); err != nil {
		return err
	}
	return tx.Clauses(
		clause.OnConflict{
			Columns: []clause.Column{{Name: "normalized_artist_key"}, {Name: "normalized_alias_title"}},
			DoUpdates: clause.AssignmentColumns(
				[]string{
					"album_id", "alias_title", "canonical_title", "source", "status", "updated_at",
				},
			),
		},
	).Create(alias).Error
}

// UpsertAlbumAlias 幂等写入或更新专辑别名规则。
func UpsertAlbumAlias(ctx context.Context, alias *AlbumAlias, artist string) error {
	return InTx(
		ctx, func(tx *gorm.DB) error {
			return UpsertAlbumAliasTx(tx, alias, artist)
		},
	)
}

// FindConfirmedAlbumAliasTx 在事务内按归一化 (artist, aliasTitle) 查询已确认规则。
func FindConfirmedAlbumAliasTx(tx *gorm.DB, artist, aliasTitle string) (*AlbumAlias, error) {
	if tx == nil {
		return nil, errors.New("tx is nil")
	}
	artistKey := NormalizeArtistAliasKey(artist)
	titleKey := common.NormalizeAlbumAliasTitleKey(aliasTitle)
	if artistKey == "" || titleKey == "" {
		return nil, gorm.ErrRecordNotFound
	}
	var row AlbumAlias
	err := tx.Where(
		"normalized_artist_key = ? AND normalized_alias_title = ? AND status = ?",
		artistKey, titleKey, AlbumAliasStatusConfirmed,
	).First(&row).Error
	if err != nil {
		// 兼容未建 album_alias 表的轻量 SQLite 单元测试库，回退为未命中。
		if strings.Contains(strings.ToLower(err.Error()), "no such table") {
			return nil, gorm.ErrRecordNotFound
		}
		return nil, err
	}
	return &row, nil
}

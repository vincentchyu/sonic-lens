package model

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
)

// AlbumNeoDB 存储专辑与 NeoDB 作品条目的持久化绑定及详情快照。
type AlbumNeoDB struct {
	ID                     int64      `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	AlbumID                int64      `gorm:"column:album_id;type:bigint;not null;uniqueIndex:uidx_album_neodb_album_id" json:"album_id"`
	NeoDBUUID              string     `gorm:"column:neodb_uuid;type:varchar(64);not null;index:idx_album_neodb_uuid" json:"neodb_uuid"`
	NeoDBURL               string     `gorm:"column:neodb_url;type:varchar(255)" json:"neodb_url"`
	Confirmed              bool       `gorm:"column:confirmed;type:tinyint(1);default:0" json:"confirmed"`
	Title                  string     `gorm:"column:title;type:varchar(255)" json:"title"`
	Description            string     `gorm:"column:description;type:longtext" json:"description"`
	Company                string     `gorm:"column:company;type:varchar(255)" json:"company"`
	ReleaseDate            string     `gorm:"column:release_date;type:varchar(50)" json:"release_date"`
	Rating                 float64    `gorm:"column:rating;type:double;default:0" json:"rating"`
	RatingCount            int        `gorm:"column:rating_count;type:int;default:0" json:"rating_count"`
	RatingDistributionJSON string     `gorm:"column:rating_distribution_json;type:text" json:"rating_distribution_json"`
	TagsJSON               string     `gorm:"column:tags_json;type:text" json:"tags_json"`
	ExternalResourcesJSON  string     `gorm:"column:external_resources_json;type:text" json:"external_resources_json"`
	TrackList              string     `gorm:"column:track_list;type:longtext" json:"track_list"`
	RawJSON                string     `gorm:"column:raw_json;type:longtext" json:"raw_json"`
	FetchedAt              time.Time  `gorm:"column:fetched_at;type:timestamp;default:CURRENT_TIMESTAMP" json:"fetched_at"`
	ListenedMarkedAt       *time.Time `gorm:"column:listened_marked_at;type:timestamp;default:null" json:"listened_marked_at,omitempty"`
	ReviewUUID             string     `gorm:"column:review_uuid;type:varchar(64);not null;default:''" json:"review_uuid,omitempty"`
	ReviewURL              string     `gorm:"column:review_url;type:varchar(255);not null;default:''" json:"review_url,omitempty"`
	ReviewTitle            string     `gorm:"column:review_title;type:varchar(255);not null;default:''" json:"review_title,omitempty"`
	ReviewContent          string     `gorm:"column:review_content;type:longtext" json:"review_content,omitempty"`
	ReviewVisibility       int        `gorm:"column:review_visibility;type:tinyint;not null;default:0" json:"review_visibility"`
	ReviewSyncedAt         *time.Time `gorm:"column:review_synced_at;type:timestamp;default:null" json:"review_synced_at,omitempty"`
	CreatedAt              time.Time  `gorm:"column:created_at;type:timestamp;default:CURRENT_TIMESTAMP" json:"created_at"`
	UpdatedAt              time.Time  `gorm:"column:updated_at;type:timestamp;default:CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP" json:"updated_at"`
}

// TableName 指定 AlbumNeoDB 对应的底层表名。
func (AlbumNeoDB) TableName() string {
	return "album_neodb"
}

// GetAlbumNeoDBByAlbumID 按专辑 ID 获取已绑定的 NeoDB 快照记录。
func GetAlbumNeoDBByAlbumID(ctx context.Context, albumID int64) (*AlbumNeoDB, error) {
	var record AlbumNeoDB
	err := GetDB().WithContext(ctx).Where("album_id = ?", albumID).First(&record).Error
	if err != nil {
		return nil, err
	}
	return &record, nil
}

// UpsertAlbumNeoDB 按 album_id 插入或更新 NeoDB 绑定快照，保留既有的主键和创建时间。
func UpsertAlbumNeoDB(ctx context.Context, record *AlbumNeoDB) error {
	if record == nil {
		return errors.New("album neodb record is nil")
	}
	if record.AlbumID <= 0 {
		return errors.New("专辑 ID 必须大于 0")
	}

	db := GetDB().WithContext(ctx)
	var existing AlbumNeoDB
	err := db.Where("album_id = ?", record.AlbumID).First(&existing).Error
	if err == nil {
		record.ID = existing.ID
		record.CreatedAt = existing.CreatedAt
		if record.NeoDBUUID == existing.NeoDBUUID {
			if record.ListenedMarkedAt == nil {
				record.ListenedMarkedAt = existing.ListenedMarkedAt
			}
			// 刷新远端专辑元数据时保留本地已记录的个人长评快照。
			if record.ReviewSyncedAt == nil && existing.ReviewSyncedAt != nil {
				record.ReviewUUID = existing.ReviewUUID
				record.ReviewURL = existing.ReviewURL
				record.ReviewTitle = existing.ReviewTitle
				record.ReviewContent = existing.ReviewContent
				record.ReviewVisibility = existing.ReviewVisibility
				record.ReviewSyncedAt = existing.ReviewSyncedAt
			}
		}
		return db.Save(record).Error
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	return db.Create(record).Error
}

// MarkAlbumNeoDBListened 记录本地已确认的 NeoDB 已听标记时间。
func MarkAlbumNeoDBListened(ctx context.Context, albumID int64, markedAt time.Time) error {
	if albumID <= 0 {
		return errors.New("专辑 ID 必须大于 0")
	}
	return GetDB().WithContext(ctx).Model(&AlbumNeoDB{}).
		Where("album_id = ?", albumID).
		Update("listened_marked_at", markedAt).Error
}

// SaveAlbumNeoDBReview 持久化已发布或从远端同步的 NeoDB 长评快照，方便离线查看与防丢备份。
func SaveAlbumNeoDBReview(
	ctx context.Context,
	albumID int64,
	reviewUUID string,
	reviewURL string,
	title string,
	content string,
	visibility int,
	syncedAt time.Time,
) error {
	if albumID <= 0 {
		return errors.New("专辑 ID 必须大于 0")
	}
	updates := map[string]any{
		"review_uuid":       reviewUUID,
		"review_url":        reviewURL,
		"review_title":      title,
		"review_content":    content,
		"review_visibility": visibility,
		"review_synced_at":  syncedAt,
	}
	return GetDB().WithContext(ctx).Model(&AlbumNeoDB{}).
		Where("album_id = ?", albumID).
		Updates(updates).Error
}

// DeleteAlbumNeoDBByAlbumID 解除并删除指定专辑的 NeoDB 绑定快照。
func DeleteAlbumNeoDBByAlbumID(ctx context.Context, albumID int64) error {
	return GetDB().WithContext(ctx).Where("album_id = ?", albumID).Delete(&AlbumNeoDB{}).Error
}

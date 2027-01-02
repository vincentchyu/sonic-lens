package model

import (
	"context"
	"time"

	"gorm.io/gorm"
)

// TrackLyrics 存储歌曲歌词数据
type TrackLyrics struct {
	ID             int64     `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	TrackID        int64     `gorm:"column:track_id;type:bigint;not null;default:0;index" json:"track_id"`
	Artist         string    `gorm:"column:artist;type:varchar(255);not null;default:'';uniqueIndex:idx_lyrics_artist_album_track" json:"artist"`
	Album          string    `gorm:"column:album;type:varchar(255);not null;default:'';uniqueIndex:idx_lyrics_artist_album_track" json:"album"`
	Track          string    `gorm:"column:track;type:varchar(255);not null;default:'';uniqueIndex:idx_lyrics_artist_album_track" json:"track"`
	LyricsOriginal string    `gorm:"column:lyrics_original;type:text" json:"lyrics_original"`
	LyricsSource   string    `gorm:"column:lyrics_source;type:varchar(64);not null;default:''" json:"lyrics_source"`
	LangCode       string    `gorm:"column:lang_code;type:varchar(16);not null;default:''" json:"lang_code"`
	Synced         bool      `gorm:"column:synced;type:tinyint(1);not null;default:0" json:"synced"`
	CreatedAt      time.Time `gorm:"column:created_at;type:timestamp;not null;default:CURRENT_TIMESTAMP" json:"created_at"`
	UpdatedAt      time.Time `gorm:"column:updated_at;type:timestamp;not null;default:CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP;index:idx_lyrics_updated_at" json:"updated_at"`
}

type TrackLyricsLookup struct {
	TrackID int64
	Artist  string
	Album   string
	Track   string
}

// TableName 自定义表名
func (TrackLyrics) TableName() string {
	return "track_lyrics"
}

// normalizeTrackLyricsLookup 统一规范化歌词查询三元组（剥离专辑后缀并做繁简/标点规整）。
func normalizeTrackLyricsLookup(lookup TrackLyricsLookup) TrackLyricsLookup {
	lookup.Artist = normalizeTrackStorageText(lookup.Artist)
	lookup.Album, _ = normalizeAlbumTitleForStorage(lookup.Album)
	lookup.Track = normalizeTrackStorageText(lookup.Track)
	return lookup
}

// normalizeTrackLyricsForStorage 在歌词落库前统一规范化艺术家、专辑（含剥离发行后缀）与曲目字段。
func normalizeTrackLyricsForStorage(lyrics *TrackLyrics) {
	if lyrics == nil {
		return
	}
	lyrics.Artist = normalizeTrackStorageText(lyrics.Artist)
	lyrics.Album, _ = normalizeAlbumTitleForStorage(lyrics.Album)
	lyrics.Track = normalizeTrackStorageText(lyrics.Track)
}

// getTrackLyricsByLookup 按「本 track_id -> 同 Recording MBID 兄弟 track_id（可选） -> 三元组」顺序查询歌词。
func getTrackLyricsByLookup(ctx context.Context, lookup TrackLyricsLookup, allowSiblingFallback bool) (
	*TrackLyrics, error,
) {
	lookup = normalizeTrackLyricsLookup(lookup)
	var lyrics TrackLyrics
	db := GetDB().WithContext(ctx)
	if lookup.TrackID > 0 {
		if err := db.Where("track_id = ?", lookup.TrackID).First(&lyrics).Error; err == nil {
			return &lyrics, nil
		}
		if allowSiblingFallback {
			if siblingIDs, sibErr := GetSiblingTrackIDsByMBID(
				ctx, lookup.TrackID,
			); sibErr == nil && len(siblingIDs) > 0 {
				if err := db.Where(
					"track_id IN ?", siblingIDs,
				).Order("updated_at DESC, id DESC").First(&lyrics).Error; err == nil {
					return &lyrics, nil
				}
			}
		}
	}
	if err := db.Where(
		"artist = ? AND album = ? AND track = ?", lookup.Artist, lookup.Album, lookup.Track,
	).First(&lyrics).Error; err != nil {
		return nil, err
	}
	return &lyrics, nil
}

// GetTrackLyricsByLookup 查询歌词，优先按 track_id 命中，未命中时允许穿透同 Recording MBID 兄弟曲目共享 LRC。
func GetTrackLyricsByLookup(ctx context.Context, lookup TrackLyricsLookup) (*TrackLyrics, error) {
	return getTrackLyricsByLookup(ctx, lookup, true)
}

// GetTrackLyricsExactByLookup 仅精确查询当前曲目自己的歌词记录（不穿透兄弟），供写入/覆盖分支使用以免误改兄弟曲目。
func GetTrackLyricsExactByLookup(ctx context.Context, lookup TrackLyricsLookup) (*TrackLyrics, error) {
	return getTrackLyricsByLookup(ctx, lookup, false)
}

// GetTrackLyrics 查询歌词
func GetTrackLyrics(ctx context.Context, artist, album, track string) (*TrackLyrics, error) {
	return GetTrackLyricsByLookup(
		ctx,
		TrackLyricsLookup{Artist: artist, Album: album, Track: track},
	)
}

// CreateTrackLyrics 创建歌词记录
func CreateTrackLyrics(ctx context.Context, lyrics *TrackLyrics) error {
	normalizeTrackLyricsForStorage(lyrics)
	return GetDB().WithContext(ctx).Create(lyrics).Error
}

// UpdateTrackLyrics 更新歌词
func UpdateTrackLyrics(ctx context.Context, lyrics *TrackLyrics) error {
	normalizeTrackLyricsForStorage(lyrics)
	return GetDB().WithContext(ctx).Save(lyrics).Error
}

// GetOrCreateTrackLyrics 获取或创建歌词记录(用于并发安全的获取，写入时不穿透兄弟曲目)
func GetOrCreateTrackLyrics(ctx context.Context, lyrics *TrackLyrics) (*TrackLyrics, error) {
	normalizeTrackLyricsForStorage(lyrics)
	lookup := TrackLyricsLookup{
		TrackID: lyrics.TrackID,
		Artist:  lyrics.Artist,
		Album:   lyrics.Album,
		Track:   lyrics.Track,
	}
	existing, err := GetTrackLyricsExactByLookup(ctx, lookup)
	if err == nil {
		return existing, nil
	}

	// 如果不存在,创建新记录
	if err := CreateTrackLyrics(ctx, lyrics); err != nil {
		// 可能是并发插入导致的唯一索引冲突,再次查询
		existing, err = GetTrackLyricsExactByLookup(ctx, lookup)
		if err != nil {
			return nil, err
		}
		return existing, nil
	}

	return lyrics, nil
}

// BackfillTrackLyricsTrackIDTx 将历史未绑定曲目（track_id = 0）的歌词记录回填到新入库的 track.id。
func BackfillTrackLyricsTrackIDTx(tx *gorm.DB, track *Track) (int64, error) {
	return backfillTrackIDByTripleTx(tx, &TrackLyrics{}, track)
}

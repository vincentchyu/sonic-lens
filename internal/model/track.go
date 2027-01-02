package model

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/log"
)

// Track represents a music track with play statistics and favorite status
/*type Track struct {
	ID              int64     `gorm:"primaryKey" json:"id"`
	Artist          string    `gorm:"index;uniqueIndex:uidx_artist_album_track" json:"artist"`
	AlbumArtist     string    `gorm:"index" json:"album_artist"` // 专辑艺术家
	Album           string    `gorm:"index;uniqueIndex:uidx_artist_album_track" json:"album"`
	Track           string    `gorm:"index;uniqueIndex:uidx_artist_album_track" json:"track"` // 歌曲名称
	TrackNumber     int8      `json:"track_number"`                                           // 曲目编号
	Duration        int64     `json:"duration"`                                               // 持续时间(秒)
	Genre           string    `gorm:"index" json:"genre"`                                     // 流派
	Composer        string    `json:"composer"`                                               // 作曲家
	ReleaseDate     string    `json:"release_date"`                                           // 发布日期
	MusicBrainzID   string    `gorm:"column:music_brainz_id;index" json:"musicbrainz_id"`     // MusicBrainz ID
	PlayCount       int       `json:"play_count"`                                             // 播放次数
	IsAppleMusicFav bool      `json:"is_apple_music_fav"`                                     // 是否Apple Music喜欢
	IsLastFmFav     bool      `gorm:"column:is_last_fm_fav" json:"is_lastfm_fav"`             // 是否Last.fm喜欢
	Source          string    `gorm:"index" json:"source"`                                    // 数据来源：Apple Music, Audirvana, Roon等
	BundleID        string    `json:"bundle_id"`                                              // 应用标识符 (用于media-control)
	UniqueID        string    `gorm:"index" json:"unique_id"`                                 // 唯一标识符 (用于media-control)
	Version         int       `gorm:"default:1" json:"version"`                               // 乐观锁版本号
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}*/
type Track struct {
	ID                int64     `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	Artist            string    `gorm:"column:artist;type:varchar(180);not null;uniqueIndex:uidx_t_aaastdntn" json:"artist"`
	Album             string    `gorm:"column:album;type:varchar(180);not null;index:idx_track_album;uniqueIndex:uidx_t_aaastdntn" json:"album"`
	AlbumSubtitle     string    `gorm:"column:album_subtitle;type:varchar(60);uniqueIndex:uidx_t_aaastdntn" json:"album_subtitle"`
	Track             string    `gorm:"column:track;type:varchar(180);not null;index:idx_track_track;uniqueIndex:uidx_t_aaastdntn" json:"track"`
	PlayCount         int       `gorm:"column:play_count;type:bigint;default:0;index:idx_track_play_count" json:"play_count"`
	IsAppleMusicFav   bool      `gorm:"column:is_apple_music_fav;type:tinyint(1);default:0" json:"is_apple_music_fav"`
	IsLastFmFav       bool      `gorm:"column:is_last_fm_fav;type:tinyint(1);default:0" json:"is_last_fm_fav"`
	IsListenBrainzFav bool      `gorm:"column:is_listenbrainz_fav;type:tinyint(1);default:0" json:"is_listenbrainz_fav"`
	Version           int       `gorm:"column:version;type:bigint;default:1" json:"version"`
	AlbumArtist       string    `gorm:"column:album_artist;type:varchar(255)" json:"album_artist"`
	TrackNumber       int8      `gorm:"column:track_number;type:tinyint;uniqueIndex:uidx_t_aaastdntn" json:"track_number"`
	DiscNumber        int8      `gorm:"column:disc_number;type:tinyint;default:1;uniqueIndex:uidx_t_aaastdntn" json:"disc_number"` // 碟号
	Duration          int64     `gorm:"column:duration;type:bigint" json:"duration"`
	Genre             string    `gorm:"column:genre;type:varchar(255);index:idx_track_genre" json:"genre"`
	Composer          string    `gorm:"column:composer;type:varchar(255)" json:"composer"`
	ReleaseDate       string    `gorm:"column:release_date;type:varchar(50)" json:"release_date"`
	MusicBrainzID     string    `gorm:"column:music_brainz_id;type:varchar(255);index:idx_track_music_brainz_id" json:"music_brainz_id"`
	Source            string    `gorm:"column:source;type:varchar(255);index:idx_track_source" json:"source"`
	BundleID          string    `gorm:"column:bundle_id;type:varchar(255)" json:"bundle_id"`
	UniqueID          string    `gorm:"column:unique_id;type:varchar(255);index:idx_track_unique_id" json:"unique_id"`
	MergedIntoTrackID int64     `gorm:"column:merged_into_track_id;type:bigint;not null;default:0;index:idx_track_merged_into" json:"merged_into_track_id,omitempty"`
	AlbumID           int64     `gorm:"-" json:"album_id,omitzero"`
	HasInsight        bool      `gorm:"-" json:"has_insight"`
	CreatedAt         time.Time `gorm:"column:created_at;type:timestamp;default:CURRENT_TIMESTAMP;index:idx_track_created_at" json:"created_at"`
	UpdatedAt         time.Time `gorm:"column:updated_at;type:timestamp;default:CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP;index:idx_track_updated_at" json:"updated_at"`
}

// TableName sets the table name for the Track model
func (Track) TableName() string {
	return "track"
}

func (t *Track) AfterCreate(tx *gorm.DB) error {
	if err := appendLibraryChangeTx(tx, LibraryEntityTrack, t.ID, LibraryOpUpsert); err != nil {
		return err
	}
	return BackfillTrackDerivedReferencesTx(tx, t)
}

// BackfillTrackDerivedReferencesTx 在新曲目实体落库后，统一回填历史未绑定 track_id 的派生记录。
func BackfillTrackDerivedReferencesTx(tx *gorm.DB, track *Track) error {
	if _, err := BackfillTrackInsightTrackIDTx(tx, track); err != nil {
		return err
	}
	if _, err := BackfillTrackLyricsTrackIDTx(tx, track); err != nil {
		return err
	}
	return nil
}

func backfillTrackIDByTripleTx(tx *gorm.DB, modelPtr any, track *Track) (int64, error) {
	if tx == nil || track == nil || track.ID <= 0 {
		return 0, nil
	}
	artist := normalizeTrackStorageText(track.Artist)
	album, _ := normalizeAlbumTitleForStorage(track.Album)
	title := normalizeTrackStorageText(track.Track)
	if artist == "" || album == "" || title == "" {
		return 0, nil
	}
	if tx.Dialector != nil && tx.Dialector.Name() == "sqlite" && !tx.Migrator().HasTable(modelPtr) {
		return 0, nil
	}
	result := tx.Session(&gorm.Session{NewDB: true, SkipHooks: true}).
		Model(modelPtr).
		Where(
			"track_id = 0 AND LOWER(artist) = LOWER(?) AND LOWER(album) = LOWER(?) AND LOWER(track) = LOWER(?)",
			artist, album, title,
		).
		Update("track_id", track.ID)
	return result.RowsAffected, result.Error
}

func (t *Track) AfterUpdate(tx *gorm.DB) error {
	return appendLibraryChangeTx(tx, LibraryEntityTrack, t.ID, LibraryOpUpsert)
}

func (t *Track) AfterDelete(tx *gorm.DB) error {
	return appendLibraryChangeTx(tx, LibraryEntityTrack, t.ID, LibraryOpDelete)
}

// TrackMetadata represents metadata for a music track
type TrackMetadata struct {
	AlbumArtist         string                         `json:"album_artist"`          // 专辑艺术家
	AlbumSubtitle       string                         `json:"album_subtitle"`        // 专辑补充说明
	TrackNumber         int8                           `json:"track_number"`          // 曲目编号
	Duration            int64                          `json:"duration"`              // 持续时间(秒)
	Genre               string                         `json:"genre"`                 // 流派
	Composer            string                         `json:"composer"`              // 作曲家
	ReleaseDate         string                         `json:"release_date"`          // 发布日期
	OriginalReleaseDate string                         `json:"original_release_date"` // 原始发布日期
	MusicBrainzID       string                         `json:"musicbrainz_id"`        // MusicBrainz ID
	Source              string                         `json:"source"`                // 数据来源：Apple Music, Audirvana, Roon等
	BundleID            string                         `json:"bundle_id"`             // 应用标识符 (用于media-control)
	UniqueID            string                         `json:"unique_id"`             // 唯一标识符 (用于media-control)
	DiscNumber          int8                           `json:"disc_number"`           // 盘编号
	PlayerType          string                         `json:"player_type"`           // 播放器类型
	Confidence          common.TrackMetadataConfidence `json:"confidence"`            // 元数据置信度
	ReleaseYear         int                            `json:"release_year"`          // 仅有年份时的弱提示
	CoverArtURL         string                         `json:"cover_art_url"`         // 播放期封面访问地址
	CoverArtMime        string                         `json:"cover_art_mime"`        // 封面 MIME
	CoverArtObjectKey   string                         `json:"cover_art_object_key"`  // 封面对象存储键
	ReleaseCountry      string                         `json:"release_country,omitempty"`
	ReleaseStatus       string                         `json:"release_status,omitempty"`
	Barcode             string                         `json:"barcode,omitempty"`
	ReleaseType         string                         `json:"release_type,omitempty"`
	TotalDiscs          int                            `json:"total_discs,omitempty"`
	DiscInfos           string                         `json:"disc_infos,omitempty"`
}

// IncrementTrackPlayCountParams represents parameters for IncrementTrackPlayCount function
type IncrementTrackPlayCountParams struct {
	Ctx           context.Context
	Artist        string
	Album         string
	Track         string
	TrackMetadata TrackMetadata
}

// SetFavoriteParams represents parameters for SetAppleMusicFavorite and SetLastFmFavorite functions
type SetFavoriteParams struct {
	Ctx           context.Context
	Artist        string
	Album         string
	Track         string
	IsFavorite    bool
	TrackMetadata TrackMetadata
}

// TrackIdentity 表示曲目的稳定身份键
type TrackIdentity struct {
	Artist        string
	Album         string
	AlbumSubtitle string
	Track         string
	TrackNumber   int8
	DiscNumber    int8
}

func normalizeTrackStorageText(value string) string {
	return strings.TrimSpace(common.ConversionSimplifiedFx(common.UnityFixAll(value)))
}

// normalizeAlbumTitleForStorage 剥离专辑名中的连字符发行类型后缀（如 " - EP"）并执行繁简与标点规整。
func normalizeAlbumTitleForStorage(raw string) (cleanAlbum string, releaseType string) {
	cleaned, rt := common.ParseAlbumTitleAndReleaseType(raw)
	return normalizeTrackStorageText(cleaned), rt
}

func normalizeTrackStorageMetadata(metadata *TrackMetadata) {
	if metadata == nil {
		return
	}

	metadata.AlbumArtist = normalizeTrackStorageText(metadata.AlbumArtist)
	metadata.AlbumSubtitle = normalizeTrackStorageText(metadata.AlbumSubtitle)
	metadata.Genre = NormalizeGenre(nil, metadata.Genre)
	metadata.Composer = normalizeTrackStorageText(metadata.Composer)
	metadata.ReleaseDate = strings.TrimSpace(metadata.ReleaseDate)
	metadata.OriginalReleaseDate = strings.TrimSpace(metadata.OriginalReleaseDate)
	metadata.MusicBrainzID = strings.TrimSpace(metadata.MusicBrainzID)
	metadata.Source = strings.TrimSpace(metadata.Source)
	metadata.BundleID = strings.TrimSpace(metadata.BundleID)
	metadata.UniqueID = strings.TrimSpace(metadata.UniqueID)
}

func normalizeTrackForStorage(track *Track) {
	if track == nil {
		return
	}

	track.Artist = normalizeTrackStorageText(track.Artist)
	// 剥离 Album 字段中可能存在的 Apple Music 发行类型连字符后缀（" - EP" 等），
	// 保证 track.Album 与 album 表的 name 字段均为干净主标题。
	track.Album, _ = normalizeAlbumTitleForStorage(track.Album)
	track.AlbumSubtitle = normalizeTrackStorageText(track.AlbumSubtitle)
	track.Track = normalizeTrackStorageText(track.Track)
	track.AlbumArtist = normalizeTrackStorageText(track.AlbumArtist)
	track.Genre = NormalizeGenre(nil, track.Genre)
	track.Composer = normalizeTrackStorageText(track.Composer)
	track.ReleaseDate = strings.TrimSpace(track.ReleaseDate)
	track.MusicBrainzID = strings.TrimSpace(track.MusicBrainzID)
	track.Source = strings.TrimSpace(track.Source)
	track.BundleID = strings.TrimSpace(track.BundleID)
	track.UniqueID = strings.TrimSpace(track.UniqueID)
}

func normalizeTrackIdentity(identity TrackIdentity) TrackIdentity {
	identity.Artist = normalizeTrackStorageText(identity.Artist)
	// 对 identity.Album 同样剥离发行类型后缀，确保查找条件与写入逻辑一致。
	identity.Album, _ = normalizeAlbumTitleForStorage(identity.Album)
	identity.AlbumSubtitle = normalizeTrackStorageText(identity.AlbumSubtitle)
	identity.Track = normalizeTrackStorageText(identity.Track)
	if identity.DiscNumber == 0 && identity.TrackNumber > 0 {
		identity.DiscNumber = 1
	}
	return identity
}

func mergeTrackIdentityWithMetadata(identity TrackIdentity, metadata TrackMetadata) TrackIdentity {
	identity = normalizeTrackIdentity(identity)

	if metadata.TrackNumber > 0 {
		identity.TrackNumber = metadata.TrackNumber
		if metadata.DiscNumber > 0 {
			identity.DiscNumber = metadata.DiscNumber
		} else if identity.DiscNumber == 0 {
			identity.DiscNumber = 1
		}
	}
	if metadata.DiscNumber > 0 {
		identity.DiscNumber = metadata.DiscNumber
	}

	return normalizeTrackIdentity(identity)
}

type trackIdentityResolveOptions struct {
	allowLooseNameFallback bool
	allowUniqueIDHint      bool
	durationSec            int64
}

func findTrackByIdentity(tx *gorm.DB, identity TrackIdentity) (*Track, error) {
	return findTrackByIdentityWithOptions(
		tx, identity, trackIdentityResolveOptions{allowLooseNameFallback: true},
	)
}

func hasConflictingTrackPosition(existing *Track, identity TrackIdentity) bool {
	if existing == nil || identity.TrackNumber <= 0 || existing.TrackNumber <= 0 {
		return false
	}
	existingDisc := existing.DiscNumber
	if existingDisc <= 0 {
		existingDisc = 1
	}
	targetDisc := identity.DiscNumber
	if targetDisc <= 0 {
		targetDisc = 1
	}
	return existingDisc != targetDisc || existing.TrackNumber != identity.TrackNumber
}

func findTrackByIdentityWithOptions(
	tx *gorm.DB, identity TrackIdentity, options trackIdentityResolveOptions,
) (*Track, error) {
	identity = normalizeTrackIdentity(identity)
	var record Track

	if identity.TrackNumber > 0 || identity.DiscNumber > 0 {
		q := tx.Where(
			"artist = ? AND album = ? AND track = ? AND track_number = ? AND disc_number = ?",
			identity.Artist, identity.Album, identity.Track, identity.TrackNumber, identity.DiscNumber,
		)
		if identity.AlbumSubtitle == "" {
			q = q.Where("(album_subtitle = '' OR album_subtitle IS NULL)")
		} else {
			q = q.Where("album_subtitle = ?", identity.AlbumSubtitle)
		}
		err := q.First(&record).Error
		if err == nil {
			authoritative, bindingErr := HasAuthoritativeTrackAlbumBindingTx(tx, record.ID)
			if bindingErr != nil {
				return nil, bindingErr
			}
			if authoritative {
				return &record, nil
			}
			if boundTrack, boundErr := findAuthoritativeTrackByPositionTx(
				tx, identity, options.durationSec,
			); boundErr == nil {
				return boundTrack, nil
			} else if !errors.Is(boundErr, gorm.ErrRecordNotFound) {
				return nil, boundErr
			}
			return &record, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}

		// 精确匹配失败，尝试进行位置优先的模糊对比 fallback
		if fuzzyTrack, err := FindTrackByFuzzyIdentityTx(tx, identity, options.durationSec); err == nil {
			return fuzzyTrack, nil
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}

	if !options.allowLooseNameFallback {
		return nil, gorm.ErrRecordNotFound
	}

	rows, err := findTracksByArtistAlbumTrack(tx, identity.Artist, identity.Album, identity.Track, 2)
	if err != nil {
		return nil, err
	}
	if len(rows) == 1 {
		if hasConflictingTrackPosition(&rows[0], identity) {
			return nil, gorm.ErrRecordNotFound
		}
		record = rows[0]
		return &record, nil
	}
	if len(rows) > 1 {
		return nil, gorm.ErrRecordNotFound
	}

	if normalizedTrack, err := findUniqueTrackByNormalizedTitleTx(tx, identity); err == nil {
		if hasConflictingTrackPosition(normalizedTrack, identity) {
			return nil, gorm.ErrRecordNotFound
		}
		return normalizedTrack, nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	return nil, gorm.ErrRecordNotFound
}

// findUniqueTrackByNormalizedTitleTx 在无曲目号精确匹配失败时，按同专辑语义归一化标题做唯一命中兜底。
func findUniqueTrackByNormalizedTitleTx(tx *gorm.DB, identity TrackIdentity) (*Track, error) {
	if identity.Artist == "" || identity.Album == "" || identity.Track == "" {
		return nil, gorm.ErrRecordNotFound
	}

	targetNorm := common.NormalizeForIdentity(identity.Track)
	if targetNorm == "" {
		return nil, gorm.ErrRecordNotFound
	}

	query := tx.Where("artist = ? AND album = ?", identity.Artist, identity.Album)
	if identity.AlbumSubtitle != "" {
		query = query.Where("COALESCE(album_subtitle, '') = ?", identity.AlbumSubtitle)
	}

	var candidates []Track
	if err := query.Order("disc_number ASC, track_number ASC, id ASC").Find(&candidates).Error; err != nil {
		return nil, err
	}

	var matched *Track
	for i := range candidates {
		if common.NormalizeForIdentity(candidates[i].Track) == targetNorm {
			if matched != nil {
				return nil, gorm.ErrRecordNotFound
			}
			matched = &candidates[i]
		}
	}
	if matched == nil {
		return nil, gorm.ErrRecordNotFound
	}
	return matched, nil
}

// findAuthoritativeTrackByPositionTx 通过深度同步专辑的唯一物理位置修正无绑定孤儿命中。
func findAuthoritativeTrackByPositionTx(tx *gorm.DB, identity TrackIdentity, durationSec int64) (*Track, error) {
	if identity.Artist == "" || identity.Album == "" || identity.TrackNumber <= 0 || identity.DiscNumber <= 0 || durationSec <= 0 {
		return nil, gorm.ErrRecordNotFound
	}

	type candidate struct {
		Track
		AlbumName          string `gorm:"column:album_name"`
		AlbumSubtitle      string `gorm:"column:album_subtitle_name"`
		AlbumSyncStatus    int    `gorm:"column:album_sync_status"`
		BindingTrackNumber int8   `gorm:"column:binding_track_number"`
		BindingDiscNumber  int8   `gorm:"column:binding_disc_number"`
	}
	var candidates []candidate
	err := tx.Table("track").
		Select("track.*, album.name AS album_name, album.name_subtitle AS album_subtitle_name, album.sync_status AS album_sync_status, track_album.track_number AS binding_track_number, track_album.disc_number AS binding_disc_number").
		Joins("JOIN track_album ON track_album.track_id = track.id").
		Joins("JOIN album ON album.id = track_album.album_id").
		Where(
			"track.artist = ? AND track_album.track_number = ? AND track_album.disc_number = ? AND album.sync_status = ?",
			identity.Artist, identity.TrackNumber, identity.DiscNumber, 3,
		).
		Find(&candidates).Error
	if err != nil {
		return nil, err
	}

	var matched *Track
	for i := range candidates {
		item := &candidates[i]
		if common.NormalizeForIdentity(item.AlbumName) != common.NormalizeForIdentity(identity.Album) ||
			common.NormalizeForIdentity(item.AlbumSubtitle) != common.NormalizeForIdentity(identity.AlbumSubtitle) {
			continue
		}
		diff := item.Duration - durationSec
		if diff < 0 {
			diff = -diff
		}
		if item.Duration <= 0 || diff > 3 {
			continue
		}
		if matched != nil {
			return nil, gorm.ErrRecordNotFound
		}
		matched = &item.Track
	}
	if matched == nil {
		return nil, gorm.ErrRecordNotFound
	}
	return matched, nil
}

func findTrackByFuzzyIdentityTx(tx *gorm.DB, identity TrackIdentity, durationSec int64) (*Track, error) {
	return FindTrackByFuzzyIdentityTx(tx, identity, durationSec)
}

// FindTrackByFuzzyIdentityTx 按曲库身份、物理位置和权威绑定安全匹配曲目，供播放解析与流水修复共用。
func FindTrackByFuzzyIdentityTx(tx *gorm.DB, identity TrackIdentity, durationSec int64) (*Track, error) {
	if identity.Artist == "" || identity.Album == "" || (identity.TrackNumber <= 0 && identity.DiscNumber <= 0) {
		return nil, gorm.ErrRecordNotFound
	}

	// 优先按 (artist, album, subtitle, disc, track_number) 获取候选。
	// 在资料库中，位置相同的曲目通常是同一首歌的唯一事实。
	var candidates []Track
	fq := tx.Where(
		"artist = ? AND album = ? AND track_number = ? AND disc_number = ?",
		identity.Artist, identity.Album, identity.TrackNumber, identity.DiscNumber,
	)
	if identity.AlbumSubtitle == "" {
		fq = fq.Where("(album_subtitle = '' OR album_subtitle IS NULL)")
	} else {
		fq = fq.Where("album_subtitle = ?", identity.AlbumSubtitle)
	}
	err := fq.Limit(2).Find(&candidates).Error
	if err != nil {
		return nil, err
	}

	if len(candidates) != 1 {
		return nil, gorm.ErrRecordNotFound
	}

	candidate := candidates[0]
	// 对标题进行松散对比
	if common.NormalizeForIdentity(candidate.Track) == common.NormalizeForIdentity(identity.Track) {
		return &candidate, nil
	}

	// 跨语种/罗马字兜底：当专辑已深度归因（权威绑定）、轨号明确且唯一命中、时长误差 <= 3 秒时，
	// 直接认领为同一曲目（如 Apple Music 报 Kazokuninarouyo 命中曲库 家族になろうよ）。
	if identity.TrackNumber > 0 && durationSec > 0 && candidate.Duration > 0 {
		diff := candidate.Duration - durationSec
		if diff < 0 {
			diff = -diff
		}
		if diff <= 3 {
			authoritative, authErr := HasAuthoritativeTrackAlbumBindingTx(tx, candidate.ID)
			if authErr != nil {
				return nil, authErr
			}
			if authoritative {
				return &candidate, nil
			}
		}
	}

	return nil, gorm.ErrRecordNotFound
}

func findTracksByArtistAlbumTrack(tx *gorm.DB, artist, album, track string, limit int) ([]Track, error) {
	var records []Track
	err := tx.Where(
		"artist = ? AND album = ? AND track = ?",
		artist, album, track,
	).Order("disc_number ASC, track_number ASC, id ASC").Limit(limit).Find(&records).Error
	if err != nil {
		return nil, err
	}
	return records, nil
}

func findUniqueTrackByDuration(
	tx *gorm.DB, artist, album, albumSubtitle, track string, duration int64,
) (*Track, error) {
	// todo 存在问题 duration只是播放歌曲的持续时间
	var records []Track
	err := tx.Where(
		"artist = ? AND album = ? AND COALESCE(album_subtitle, '') = ? AND track = ? AND duration BETWEEN ? AND ?",
		artist, album, albumSubtitle, track, duration-2, duration+2,
	).Order("disc_number ASC, track_number ASC, id ASC").Limit(2).Find(&records).Error
	if err != nil {
		return nil, err
	}
	if len(records) != 1 {
		return nil, gorm.ErrRecordNotFound
	}
	return &records[0], nil
}

func findSafeTrackByUniqueHint(
	tx *gorm.DB, artist, album, track string, metadata TrackMetadata,
) (*Track, error) {
	if metadata.UniqueID == "" {
		return nil, gorm.ErrRecordNotFound
	}

	query := tx.Where("unique_id = ?", metadata.UniqueID)
	if metadata.BundleID != "" {
		query = query.Where("bundle_id = ?", metadata.BundleID)
	}
	if metadata.Source != "" {
		query = query.Where("source = ?", metadata.Source)
	}

	var records []Track
	if err := query.Order("id ASC").Limit(2).Find(&records).Error; err != nil {
		return nil, err
	}
	if len(records) != 1 {
		return nil, gorm.ErrRecordNotFound
	}
	if records[0].Artist != artist || records[0].Album != album || records[0].Track != track {
		return nil, gorm.ErrRecordNotFound
	}
	return &records[0], nil
}

func resolveTrackIdentity(
	tx *gorm.DB, artist, album, track string, metadata TrackMetadata,
) (TrackIdentity, *Track, error) {
	return resolveTrackIdentityWithOptions(
		tx,
		artist,
		album,
		track,
		metadata,
		trackIdentityResolveOptions{
			allowLooseNameFallback: metadataConfidence(metadata) >= common.TrackMetadataConfidenceHigh,
			allowUniqueIDHint:      metadataConfidence(metadata) >= common.TrackMetadataConfidenceHigh,
		},
	)
}

func resolveTrackIdentityWithOptions(
	tx *gorm.DB, artist, album, track string, metadata TrackMetadata, options trackIdentityResolveOptions,
) (TrackIdentity, *Track, error) {
	identity := normalizeTrackIdentity(
		TrackIdentity{
			Artist:        artist,
			Album:         album,
			AlbumSubtitle: metadata.AlbumSubtitle,
			Track:         track,
			TrackNumber:   metadata.TrackNumber,
			DiscNumber:    metadata.DiscNumber,
		},
	)

	if options.allowUniqueIDHint {
		byUniqueID, err := findSafeTrackByUniqueHint(tx, artist, album, track, metadata)
		if err == nil {
			resolvedIdentity := mergeTrackIdentityWithMetadata(
				TrackIdentity{
					Artist:        byUniqueID.Artist,
					Album:         byUniqueID.Album,
					AlbumSubtitle: byUniqueID.AlbumSubtitle,
					Track:         byUniqueID.Track,
					TrackNumber:   byUniqueID.TrackNumber,
					DiscNumber:    byUniqueID.DiscNumber,
				}, metadata,
			)
			return resolvedIdentity, byUniqueID, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return identity, nil, err
		}
	}

	if metadata.MusicBrainzID != "" {
		mbQuery := tx.Where(
			"music_brainz_id = ? AND artist = ? AND album = ? AND track = ?",
			metadata.MusicBrainzID, artist, album, track,
		)
		if identity.TrackNumber > 0 {
			mbQuery = mbQuery.Where("track_number = ?", identity.TrackNumber)
		}
		if identity.DiscNumber > 0 {
			mbQuery = mbQuery.Where("disc_number = ?", identity.DiscNumber)
		}
		var mbCandidates []Track
		err := mbQuery.Order("disc_number ASC, track_number ASC, id ASC").Limit(2).Find(&mbCandidates).Error
		if err != nil {
			return identity, nil, err
		}
		if len(mbCandidates) == 1 {
			byMusicBrainzID := mbCandidates[0]
			resolvedIdentity := mergeTrackIdentityWithMetadata(
				TrackIdentity{
					Artist:        byMusicBrainzID.Artist,
					Album:         byMusicBrainzID.Album,
					AlbumSubtitle: byMusicBrainzID.AlbumSubtitle,
					Track:         byMusicBrainzID.Track,
					TrackNumber:   byMusicBrainzID.TrackNumber,
					DiscNumber:    byMusicBrainzID.DiscNumber,
				}, metadata,
			)
			return resolvedIdentity, &byMusicBrainzID, nil
		}
	}

	if options.durationSec <= 0 && metadata.Duration > 0 {
		options.durationSec = metadata.Duration
	}
	record, err := findTrackByIdentityWithOptions(tx, identity, options)
	if err == nil {
		resolvedIdentity := mergeTrackIdentityWithMetadata(
			TrackIdentity{
				Artist:        record.Artist,
				Album:         record.Album,
				AlbumSubtitle: record.AlbumSubtitle,
				Track:         record.Track,
				TrackNumber:   record.TrackNumber,
				DiscNumber:    record.DiscNumber,
			}, metadata,
		)
		return resolvedIdentity, record, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return identity, nil, err
	}

	if metadata.Duration > 0 {
		byDuration, err := findUniqueTrackByDuration(
			tx, artist, album, metadata.AlbumSubtitle, track, metadata.Duration,
		)
		if err == nil {
			resolvedIdentity := mergeTrackIdentityWithMetadata(
				TrackIdentity{
					Artist:        byDuration.Artist,
					Album:         byDuration.Album,
					AlbumSubtitle: byDuration.AlbumSubtitle,
					Track:         byDuration.Track,
					TrackNumber:   byDuration.TrackNumber,
					DiscNumber:    byDuration.DiscNumber,
				}, metadata,
			)
			return resolvedIdentity, byDuration, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return identity, nil, err
		}
	}

	if compilationTrack, compErr := findCompilationTrackByAlbumPositionTx(
		tx, identity, metadata.AlbumArtist,
	); compErr == nil {
		resolvedIdentity := mergeTrackIdentityWithMetadata(
			TrackIdentity{
				Artist:        compilationTrack.Artist,
				Album:         compilationTrack.Album,
				AlbumSubtitle: compilationTrack.AlbumSubtitle,
				Track:         compilationTrack.Track,
				TrackNumber:   compilationTrack.TrackNumber,
				DiscNumber:    compilationTrack.DiscNumber,
			}, metadata,
		)
		return resolvedIdentity, compilationTrack, nil
	} else if !errors.Is(compErr, gorm.ErrRecordNotFound) {
		return identity, nil, compErr
	}

	return identity, nil, nil
}

// findCompilationTrackByAlbumPositionTx 在合辑或专辑艺人（如 Various Artists）场景下，
// 通过 (album.artist, album.name, album.name_subtitle, disc_number, track_number) 关联 track_album 唯一位置，
// 并结合曲名归一化校验进行兜底归因，避免因单曲 artist 与合辑主艺人不一致导致漏归因。
func findCompilationTrackByAlbumPositionTx(
	tx *gorm.DB, identity TrackIdentity, albumArtist string,
) (*Track, error) {
	if identity.Album == "" || (identity.TrackNumber <= 0 && identity.DiscNumber <= 0) {
		return nil, gorm.ErrRecordNotFound
	}
	normalizedAlbumArtist := common.NormalizeAlbumArtist(albumArtist)
	if normalizedAlbumArtist == "" {
		return nil, gorm.ErrRecordNotFound
	}
	if !common.IsCompilationAlbumArtist(normalizedAlbumArtist) && normalizedAlbumArtist == identity.Artist {
		return nil, gorm.ErrRecordNotFound
	}

	query := tx.Table("track").
		Select("track.*").
		Joins("JOIN track_album ON track_album.track_id = track.id").
		Joins("JOIN album ON album.id = track_album.album_id").
		Where(
			"album.artist = ? AND album.name = ? AND COALESCE(album.name_subtitle, '') = ? AND track_album.track_number = ?",
			normalizedAlbumArtist, identity.Album, identity.AlbumSubtitle, identity.TrackNumber,
		)
	if identity.DiscNumber > 0 {
		query = query.Where("track_album.disc_number = ?", identity.DiscNumber)
	}

	var candidates []Track
	if err := query.Limit(2).Find(&candidates).Error; err != nil {
		return nil, err
	}
	if len(candidates) != 1 {
		return nil, gorm.ErrRecordNotFound
	}
	if common.NormalizeForIdentity(candidates[0].Track) != common.NormalizeForIdentity(identity.Track) {
		return nil, gorm.ErrRecordNotFound
	}
	return &candidates[0], nil
}

func metadataConfidence(metadata TrackMetadata) common.TrackMetadataConfidence {
	if metadata.Confidence <= 0 {
		return common.TrackMetadataConfidenceHigh
	}
	return metadata.Confidence
}

func metadataAllowsLibraryMutation(metadata TrackMetadata) bool {
	return metadataConfidence(metadata) >= common.TrackMetadataConfidenceHigh
}

func metadataAllowsAlbumCreation(metadata TrackMetadata) bool {
	return metadataAllowsLibraryMutation(metadata)
}

func metadataAllowsTrackAlbumMutation(metadata TrackMetadata) bool {
	return metadataAllowsLibraryMutation(metadata) && metadata.TrackNumber > 0
}

func preferredPlaybackAlbumArtist(artist, albumArtist string) string {
	if normalized := common.NormalizeAlbumArtist(albumArtist); normalized != "" {
		return normalizeTrackStorageText(normalized)
	}
	return normalizeTrackStorageText(artist)
}

func ensureGenreExistsTx(ctx context.Context, tx *gorm.DB, genreName string) error {
	cleanGenre := NormalizeGenre(tx, genreName)
	if cleanGenre == "" {
		return nil
	}

	var genre Genre
	err := tx.Where("name = ?", cleanGenre).First(&genre).Error
	if err == nil {
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	genre = Genre{
		Name:      cleanGenre,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	if err := tx.Create(&genre).Error; err != nil {
		log.Warn(ctx, "CreateGenre failed", zap.String("genre", cleanGenre), zap.Error(err))
	}
	return nil
}

func getOrCreatePlaybackAlbumTx(tx *gorm.DB, artist, albumName string, metadata TrackMetadata) (*Album, error) {
	albumArtist := preferredPlaybackAlbumArtist(artist, metadata.AlbumArtist)
	subtitle := normalizedAlbumSubtitle(metadata.AlbumSubtitle)
	releaseDate := strings.TrimSpace(metadata.ReleaseDate)
	var existing Album
	query := tx.Where(
		"artist = ? AND name = ? AND COALESCE(name_subtitle, '') = ?",
		albumArtist, albumName, subtitle,
	)
	if releaseDate != "" {
		query = query.Where("release_date = ? OR release_date = '' OR release_date IS NULL", releaseDate)
	}
	err := query.Order("sync_status DESC, id ASC").
		First(&existing).Error
	if err == nil && existing.SyncStatus >= 3 {
		// 深度维护完成后的专辑元数据冻结，播放链路不再改写专辑基础字段。
		return &existing, nil
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	album := &Album{
		Name:                albumName,
		NameSubtitle:        subtitle,
		Artist:              albumArtist,
		ReleaseDate:         releaseDate,
		OriginalReleaseDate: strings.TrimSpace(metadata.OriginalReleaseDate),
		Genre:               NormalizeGenre(tx, metadata.Genre),
		Country:             strings.TrimSpace(metadata.ReleaseCountry),
		Status:              strings.TrimSpace(metadata.ReleaseStatus),
		Barcode:             strings.TrimSpace(metadata.Barcode),
		ReleaseType:         strings.ToLower(strings.TrimSpace(metadata.ReleaseType)),
		TotalDiscs:          metadata.TotalDiscs,
		DiscInfos:           strings.TrimSpace(metadata.DiscInfos),
	}
	if err := getOrCreateAlbumTx(tx, album); err != nil {
		return nil, err
	}
	if metadata.AlbumSubtitle == "" {
		metadata.AlbumSubtitle = album.NameSubtitle
	}
	return album, nil
}

func hydrateTrackMetadataFromAlbumPlaceholderTx(
	tx *gorm.DB, albumID int64, trackName string, metadata *TrackMetadata,
) error {
	if metadata == nil {
		return nil
	}

	placeholder, err := FindTrackAlbumPlaceholderTx(
		tx, TrackAlbumPlaceholderLookup{
			AlbumID:     albumID,
			Track:       trackName,
			TrackNumber: metadata.TrackNumber,
			DiscNumber:  metadata.DiscNumber,
		},
	)
	if err == nil {
		if metadata.MusicBrainzID == "" {
			metadata.MusicBrainzID = placeholder.MusicBrainzRecordingID
		}
		if metadata.TrackNumber == 0 {
			metadata.TrackNumber = placeholder.TrackNumber
		}
		if metadata.DiscNumber == 0 {
			metadata.DiscNumber = placeholder.DiscNumber
		}
		return nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	return err
}

func upsertTrackPlayCountTx(
	tx *gorm.DB, artist, albumName, trackName string, metadata *TrackMetadata, existingTrack *Track,
) (*Track, error) {
	if metadata == nil {
		return nil, errors.New("track metadata is nil")
	}

	artist = normalizeTrackStorageText(artist)
	albumName, _ = normalizeAlbumTitleForStorage(albumName)
	trackName = normalizeTrackStorageText(trackName)

	var track Track
	var err error
	for range 3 {
		if existingTrack != nil {
			track = *existingTrack
			err = nil
			existingTrack = nil
		} else {
			err = tx.Where(
				"artist = ? AND album = ? AND COALESCE(album_subtitle, '') = ? AND track = ? AND track_number = ? AND disc_number = ?",
				artist, albumName, metadata.AlbumSubtitle, trackName, metadata.TrackNumber, metadata.DiscNumber,
			).First(&track).Error
		}
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				track = Track{
					Artist:        normalizeTrackStorageText(artist),
					AlbumArtist:   normalizeTrackStorageText(metadata.AlbumArtist),
					Album:         normalizeTrackStorageText(albumName),
					AlbumSubtitle: normalizeTrackStorageText(metadata.AlbumSubtitle),
					Track:         normalizeTrackStorageText(trackName),
					TrackNumber:   metadata.TrackNumber,
					Duration:      metadata.Duration,
					Genre:         normalizeTrackStorageText(metadata.Genre),
					Composer:      normalizeTrackStorageText(metadata.Composer),
					ReleaseDate:   strings.TrimSpace(metadata.ReleaseDate),
					MusicBrainzID: strings.TrimSpace(metadata.MusicBrainzID),
					Source:        strings.TrimSpace(metadata.Source),
					BundleID:      strings.TrimSpace(metadata.BundleID),
					UniqueID:      strings.TrimSpace(metadata.UniqueID),
					DiscNumber:    metadata.DiscNumber,
					PlayCount:     1,
					Version:       1,
				}
				if err := tx.Create(&track).Error; err != nil {
					if errors.Is(err, gorm.ErrDuplicatedKey) {
						continue
					}
					return nil, err
				}
				return &track, nil
			}
			return nil, err
		}

		updatedTrack := track
		updatedTrack.PlayCount = track.PlayCount + 1
		UpdateTrackWithTrackMetadata(&updatedTrack, metadata)
		updatedTrack.Version = track.Version + 1

		result := tx.Model(&Track{}).Where(
			"id = ? AND version = ?", track.ID, track.Version,
		).Updates(&updatedTrack)
		if result.Error != nil {
			return nil, result.Error
		}
		if result.RowsAffected > 0 {
			track = updatedTrack
			return &track, nil
		}
	}

	return nil, errors.New("track optimistic lock retries exhausted")
}

func upsertTrackAlbumLinkTx(tx *gorm.DB, albumID int64, track *Track) error {
	if track == nil {
		return nil
	}

	var ta TrackAlbum
	foundPlaceholder := false
	placeholder, err := FindTrackAlbumPlaceholderTx(
		tx, TrackAlbumPlaceholderLookup{
			AlbumID:     albumID,
			Track:       track.Track,
			TrackNumber: track.TrackNumber,
			DiscNumber:  track.DiscNumber,
		},
	)
	if err == nil {
		ta = *placeholder
		ta.TrackID = track.ID
		if track.TrackNumber > 0 {
			ta.TrackNumber = track.TrackNumber
		}
		if track.DiscNumber > 0 && ta.DiscNumber <= 0 {
			ta.DiscNumber = track.DiscNumber
		}
		if ta.Track == "" {
			ta.Track = track.Track
		}
		if ta.MusicBrainzRecordingID == "" {
			ta.MusicBrainzRecordingID = track.MusicBrainzID
		}
		if err := upsertTrackAlbumTx(tx, &ta, false, false); err != nil {
			return err
		}
		foundPlaceholder = true
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	if foundPlaceholder {
		return nil
	}

	ta = TrackAlbum{
		TrackID:                track.ID,
		AlbumID:                albumID,
		Track:                  track.Track,
		TrackNumber:            track.TrackNumber,
		DiscNumber:             track.DiscNumber,
		MusicBrainzRecordingID: track.MusicBrainzID,
	}
	return upsertTrackAlbumTx(tx, &ta, true, false)
}

func incrementExistingTrackPlayCountTx(tx *gorm.DB, trackID int64) error {
	if trackID <= 0 {
		return nil
	}

	for range 3 {
		current, err := GetTrackByIDTx(tx, trackID)
		if err != nil {
			return err
		}

		result := tx.Model(&Track{}).Where(
			"id = ? AND version = ?", current.ID, current.Version,
		).Updates(
			map[string]any{
				"play_count": current.PlayCount + 1,
				"version":    current.Version + 1,
			},
		)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected > 0 {
			return nil
		}
	}

	return errors.New("track optimistic lock retries exhausted")
}

type trackPlayMutationResult struct {
	Applied bool
	AlbumID int64
	TrackID int64
}

func applyPlayToLibraryTx(tx *gorm.DB, params IncrementTrackPlayCountParams) (trackPlayMutationResult, error) {
	// 流派更新
	if err := ensureGenreExistsTx(params.Ctx, tx, params.TrackMetadata.Genre); err != nil {
		return trackPlayMutationResult{}, err
	}
	//
	album, err := getOrCreatePlaybackAlbumTx(tx, params.Artist, params.Album, params.TrackMetadata)
	if err != nil {
		return trackPlayMutationResult{}, err
	}

	if err := hydrateTrackMetadataFromAlbumPlaceholderTx(
		tx, album.ID, params.Track, &params.TrackMetadata,
	); err != nil {
		return trackPlayMutationResult{}, err
	}

	identity, existingTrack, err := resolveTrackIdentity(
		tx, params.Artist, params.Album, params.Track, params.TrackMetadata,
	)
	if err != nil {
		return trackPlayMutationResult{}, err
	}
	params.TrackMetadata.TrackNumber = identity.TrackNumber
	params.TrackMetadata.DiscNumber = identity.DiscNumber

	track, err := upsertTrackPlayCountTx(
		tx, params.Artist, params.Album, params.Track, &params.TrackMetadata, existingTrack,
	)
	if err != nil {
		return trackPlayMutationResult{}, err
	}

	if !metadataAllowsTrackAlbumMutation(params.TrackMetadata) {
		return trackPlayMutationResult{Applied: true, TrackID: track.ID}, nil
	}

	if err := upsertTrackAlbumLinkTx(tx, album.ID, track); err != nil {
		return trackPlayMutationResult{}, err
	}
	return trackPlayMutationResult{Applied: true, AlbumID: album.ID, TrackID: track.ID}, nil
}

func applyTrackPlayMutationTx(tx *gorm.DB, params IncrementTrackPlayCountParams) (trackPlayMutationResult, error) {
	// common.TrackMetadataConfidenceHigh 不会来这里(也就是播放源的数据不足以全部信任)
	if !metadataAllowsLibraryMutation(params.TrackMetadata) {
		if historicalTrack, _, err := findLatestResolvedTrackByIdentityAndSourceTx(
			tx,
			params.Artist,
			params.Album,
			params.TrackMetadata.AlbumSubtitle,
			params.Track,
			params.TrackMetadata.Source,
			params.TrackMetadata.TrackNumber,
			params.TrackMetadata.DiscNumber,
		); err == nil {
			if err := incrementExistingTrackPlayCountTx(tx, historicalTrack.ID); err != nil {
				return trackPlayMutationResult{}, err
			}
			return trackPlayMutationResult{Applied: true, TrackID: historicalTrack.ID}, nil
		}

		identity, existingTrack, err := resolveTrackIdentityWithOptions(
			tx,
			params.Artist,
			params.Album,
			params.Track,
			params.TrackMetadata,
			trackIdentityResolveOptions{
				allowLooseNameFallback: false,
				allowUniqueIDHint:      false,
			},
		)
		if err != nil {
			return trackPlayMutationResult{}, err
		}
		if existingTrack == nil {
			return trackPlayMutationResult{}, nil
		}

		params.TrackMetadata.TrackNumber = identity.TrackNumber
		params.TrackMetadata.DiscNumber = identity.DiscNumber
		if err := incrementExistingTrackPlayCountTx(tx, existingTrack.ID); err != nil {
			return trackPlayMutationResult{}, err
		}
		return trackPlayMutationResult{Applied: true, TrackID: existingTrack.ID}, nil
	}
	// 这里是被认证过的（audir或者已经在Apple Music 下载过的数据）
	return applyPlayToLibraryTx(tx, params)
}

// IncrementTrackPlayCount increments the play count for a track and ensures associated entities exist
func IncrementTrackPlayCount(params IncrementTrackPlayCountParams) error {
	// 验证艺术家、专辑和曲目信息
	if err := common.ValidateTrackInfo(params.Ctx, params.Artist, params.Album, params.Track); err != nil {
		return err
	}

	return GetDB().WithContext(params.Ctx).Transaction(
		func(tx *gorm.DB) error {
			_, err := applyTrackPlayMutationTx(tx, params)
			return err
		},
	)
}

func setAppleMusicFavoriteByTrackIDTx(tx *gorm.DB, trackID int64, isFavorite bool) error {
	if trackID <= 0 {
		return gorm.ErrRecordNotFound
	}

	for range 3 {
		record, err := GetTrackByIDTx(tx, trackID)
		if err != nil {
			return err
		}

		updatedRecord := *record
		updatedRecord.IsAppleMusicFav = isFavorite
		updatedRecord.Version = record.Version + 1

		result := tx.Where("id = ? AND version = ?", record.ID, record.Version).Updates(&updatedRecord)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected > 0 {
			return nil
		}
	}

	return errors.New("track optimistic lock retries exhausted")
}

func setLastFmFavoriteByTrackIDTx(tx *gorm.DB, trackID int64, isFavorite bool) error {
	if trackID <= 0 {
		return gorm.ErrRecordNotFound
	}

	for range 3 {
		record, err := GetTrackByIDTx(tx, trackID)
		if err != nil {
			return err
		}

		updatedRecord := *record
		updatedRecord.IsLastFmFav = isFavorite
		updatedRecord.Version = record.Version + 1

		result := tx.Where("id = ? AND version = ?", record.ID, record.Version).Updates(&updatedRecord)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected > 0 {
			return nil
		}
	}

	return errors.New("track optimistic lock retries exhausted")
}

func setListenBrainzFavoriteByTrackIDTx(tx *gorm.DB, trackID int64, isFavorite bool) error {
	if trackID <= 0 {
		return gorm.ErrRecordNotFound
	}

	for range 3 {
		record, err := GetTrackByIDTx(tx, trackID)
		if err != nil {
			return err
		}

		updatedRecord := *record
		updatedRecord.IsListenBrainzFav = isFavorite
		updatedRecord.Version = record.Version + 1

		result := tx.Where("id = ? AND version = ?", record.ID, record.Version).Updates(&updatedRecord)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected > 0 {
			return nil
		}
	}

	return errors.New("track optimistic lock retries exhausted")
}

func findTrackForFavoriteWriteTx(
	tx *gorm.DB, params SetFavoriteParams,
) (*Track, TrackIdentity, error) {
	canonicalAlbum := params.Album
	owner := preferredPlaybackAlbumArtist(params.Artist, params.TrackMetadata.AlbumArtist)
	if owner != "" && strings.TrimSpace(canonicalAlbum) != "" {
		if res, ok := common.ResolveAlbumAlias(owner, canonicalAlbum); ok && res.AlbumID > 0 {
			var dbAlbum struct {
				Name string `gorm:"column:name"`
			}
			if err := tx.Table("album").Select("name").Where(
				"id = ?", res.AlbumID,
			).First(&dbAlbum).Error; err == nil && strings.TrimSpace(dbAlbum.Name) != "" {
				canonicalAlbum = strings.TrimSpace(dbAlbum.Name)
			} else if strings.TrimSpace(res.CanonicalTitle) != "" {
				canonicalAlbum = strings.TrimSpace(res.CanonicalTitle)
			}
		} else if aliasRow, err := FindConfirmedAlbumAliasTx(
			tx, owner, canonicalAlbum,
		); err == nil && aliasRow != nil && aliasRow.AlbumID > 0 {
			var dbAlbum struct {
				Name string `gorm:"column:name"`
			}
			if err := tx.Table("album").Select("name").Where(
				"id = ?", aliasRow.AlbumID,
			).First(&dbAlbum).Error; err == nil && strings.TrimSpace(dbAlbum.Name) != "" {
				canonicalAlbum = strings.TrimSpace(dbAlbum.Name)
			} else if strings.TrimSpace(aliasRow.CanonicalTitle) != "" {
				canonicalAlbum = strings.TrimSpace(aliasRow.CanonicalTitle)
			}
		}
	}

	identity, existingTrack, err := resolveTrackIdentityWithOptions(
		tx,
		params.Artist,
		canonicalAlbum,
		params.Track,
		params.TrackMetadata,
		trackIdentityResolveOptions{
			allowLooseNameFallback: false,
			allowUniqueIDHint:      false,
		},
	)
	if err != nil {
		return nil, identity, err
	}
	if existingTrack != nil {
		return existingTrack, identity, nil
	}

	if trackID, _, err := FindLatestResolvedTrackIDByIdentityTx(
		tx,
		params.Artist,
		canonicalAlbum,
		params.TrackMetadata.AlbumSubtitle,
		params.Track,
		params.TrackMetadata.TrackNumber,
		params.TrackMetadata.DiscNumber,
	); err == nil && trackID > 0 {
		trackObj, getErr := GetTrackByIDTx(tx, trackID)
		return trackObj, identity, getErr
	}

	return nil, identity, nil
}

func applyTrackFavoriteBySourceTx(tx *gorm.DB, trackID int64, source string, isFavorite bool) error {
	switch source {
	case TrackFavoriteEventSourceListenBrainz:
		return setListenBrainzFavoriteByTrackIDTx(tx, trackID, isFavorite)
	case TrackFavoriteEventSourceLastFm:
		return setLastFmFavoriteByTrackIDTx(tx, trackID, isFavorite)
	case TrackFavoriteEventSourceAppleMusic, "":
		return setAppleMusicFavoriteByTrackIDTx(tx, trackID, isFavorite)
	default:
		return setAppleMusicFavoriteByTrackIDTx(tx, trackID, isFavorite)
	}
}

func trackFavoriteMatchesSource(track *Track, source string, isFavorite bool) bool {
	if track == nil {
		return false
	}
	switch source {
	case TrackFavoriteEventSourceListenBrainz:
		return track.IsListenBrainzFav == isFavorite
	case TrackFavoriteEventSourceLastFm:
		return track.IsLastFmFav == isFavorite
	default:
		return track.IsAppleMusicFav == isFavorite
	}
}

// SetTrackFavoriteBySource 按来源统一写入收藏事件并尝试归因回填曲目收藏标识位。
func SetTrackFavoriteBySource(params SetFavoriteParams, source string) error {
	if err := common.ValidateTrackInfo(params.Ctx, params.Artist, params.Album, params.Track); err != nil {
		return err
	}

	return InTx(
		params.Ctx, func(tx *gorm.DB) error {
			existingTrack, identity, err := findTrackForFavoriteWriteTx(tx, params)
			if err != nil {
				return err
			}
			params.TrackMetadata.TrackNumber = identity.TrackNumber
			params.TrackMetadata.DiscNumber = identity.DiscNumber
			if existingTrack != nil && trackFavoriteMatchesSource(existingTrack, source, params.IsFavorite) {
				return nil
			}

			eventCandidate := &TrackFavoriteEvent{
				Source:           source,
				ProviderFavorite: params.IsFavorite,
				Artist:           params.Artist,
				Album:            params.Album,
				AlbumSubtitle:    params.TrackMetadata.AlbumSubtitle,
				Track:            params.Track,
				AlbumArtist:      params.TrackMetadata.AlbumArtist,
				TrackNumber:      params.TrackMetadata.TrackNumber,
				DiscNumber:       params.TrackMetadata.DiscNumber,
				MusicBrainzID:    params.TrackMetadata.MusicBrainzID,
				Duration:         params.TrackMetadata.Duration,
				BundleID:         params.TrackMetadata.BundleID,
				UniqueID:         params.TrackMetadata.UniqueID,
				ResolutionStatus: TrackFavoriteEventResolutionPending,
			}
			event, _, err := getOrCreateOpenTrackFavoriteEventTx(tx, eventCandidate)
			if err != nil {
				return err
			}

			if trackID, confidence, err := FindLatestResolvedTrackIDByIdentityTx(
				tx, params.Artist, params.Album, params.TrackMetadata.AlbumSubtitle, params.Track,
				params.TrackMetadata.TrackNumber,
				params.TrackMetadata.DiscNumber,
			); err == nil {
				if err := applyTrackFavoriteBySourceTx(tx, trackID, source, params.IsFavorite); err != nil {
					return err
				}
				return updateTrackFavoriteEventResolutionTx(
					tx,
					event.ID,
					trackID,
					TrackFavoriteEventResolutionResolved,
					common.TrackMetadataConfidence(confidence),
					true,
				)
			}

			if existingTrack == nil {
				return updateTrackFavoriteEventResolutionTx(
					tx,
					event.ID,
					0,
					TrackFavoriteEventResolutionUnresolved,
					metadataConfidence(params.TrackMetadata),
					false,
				)
			}

			if err := applyTrackFavoriteBySourceTx(tx, existingTrack.ID, source, params.IsFavorite); err != nil {
				return err
			}
			return updateTrackFavoriteEventResolutionTx(
				tx,
				event.ID,
				existingTrack.ID,
				TrackFavoriteEventResolutionResolved,
				metadataConfidence(params.TrackMetadata),
				true,
			)
		},
	)
}

// SetAppleMusicFavorite updates the Apple Music favorite status for a track
func SetAppleMusicFavorite(params SetFavoriteParams) error {
	return SetTrackFavoriteBySource(params, TrackFavoriteEventSourceAppleMusic)
}

// SetLastFmFavorite updates the Last.fm favorite status for a track
func SetLastFmFavorite(params SetFavoriteParams) error {
	return SetTrackFavoriteBySource(params, TrackFavoriteEventSourceLastFm)
}

// SetListenBrainzFavorite updates the ListenBrainz favorite status for a track.
func SetListenBrainzFavorite(params SetFavoriteParams) error {
	return SetTrackFavoriteBySource(params, TrackFavoriteEventSourceListenBrainz)
}

// GetTracks retrieves track play counts with pagination and optional keyword search
func GetTracks(ctx context.Context, limit, offset int, keyword string) ([]*Track, error) {
	if statRows, err := GetTrackPlayCountsFromStat(
		ctx, "all", limit, offset, keyword,
	); err == nil && len(statRows) > 0 {
		return statRows, nil
	}

	var records []*Track
	db := GetDB().WithContext(ctx).Model(&Track{}).Where("merged_into_track_id = 0")
	if keyword != "" {
		db = db.Where("MATCH(track, artist) AGAINST(? IN BOOLEAN MODE)", keyword)
	}
	err := db.Order("play_count DESC").Limit(limit).Offset(offset).Find(&records).Error
	if err != nil {
		return nil, err
	}
	return records, nil
}

// GetTrackCounts returns the total number of tracks
func GetTrackCounts(ctx context.Context) (int64, error) {
	stat, err := GetDashboardOverviewFromStat(ctx)
	if err == nil && stat != nil {
		return stat.TotalTracks, nil
	}
	var count int64
	err = GetDB().WithContext(ctx).Model(&Track{}).Where("merged_into_track_id = 0").Count(&count).Error
	if err != nil {
		return 0, err
	}
	return count, nil
}

// GetTrack retrieves a specific track's play count
func GetTrack(ctx context.Context, artist, album, track string) (*Track, error) {
	return GetTrackByIdentity(ctx, artist, album, track, 0, 0)
}

// GetTrackByIdentity 按五元组优先查询曲目，缺少编号时回退到旧三元组
func GetTrackByIdentity(ctx context.Context, artist, album, track string, trackNumber, discNumber int8) (
	*Track, error,
) {
	return GetTrackByIdentityWithSubtitle(ctx, artist, album, "", track, trackNumber, discNumber)
}

// GetTrackByIdentityWithSubtitle 按五元组和专辑副标题优先查询曲目，缺少编号时回退到旧三元组。
func GetTrackByIdentityWithSubtitle(
	ctx context.Context, artist, album, albumSubtitle, track string, trackNumber, discNumber int8,
) (*Track, error) {
	record, err := GetTrackByIdentityTx(
		GetDB().WithContext(ctx),
		artist,
		album,
		albumSubtitle,
		track,
		trackNumber,
		discNumber,
	)
	if err != nil {
		return nil, err
	}
	return record, nil
}

// GetTrackByIdentityTx 在事务内按五元组优先查询曲目，缺少编号时回退到旧三元组。
func GetTrackByIdentityTx(
	tx *gorm.DB, artist, album, albumSubtitle, track string, trackNumber, discNumber int8,
) (*Track, error) {
	return findTrackByIdentity(
		tx,
		TrackIdentity{
			Artist:        artist,
			Album:         album,
			AlbumSubtitle: albumSubtitle,
			Track:         track,
			TrackNumber:   trackNumber,
			DiscNumber:    discNumber,
		},
	)
}

// GetTrackByStrictIdentityTx 在事务内按结构化身份精确或位置模糊查询曲目，禁用忽略物理位置的松散同名兜底。
// 适用于多碟专辑深度维护等携带明确轨位信息的场景，防止同名曲目跨碟误复用。
func GetTrackByStrictIdentityTx(
	tx *gorm.DB, artist, album, albumSubtitle, track string, trackNumber, discNumber int8,
) (*Track, error) {
	return findTrackByIdentityWithOptions(
		tx,
		TrackIdentity{
			Artist:        artist,
			Album:         album,
			AlbumSubtitle: albumSubtitle,
			Track:         track,
			TrackNumber:   trackNumber,
			DiscNumber:    discNumber,
		},
		trackIdentityResolveOptions{allowLooseNameFallback: false},
	)
}

// ResolveTrackForFavoriteProjection 以只读方式复用收藏写入的弱匹配规则，给当前播放收藏投影读取稳定事实。
func ResolveTrackForFavoriteProjection(
	ctx context.Context, artist, album, track string, metadata TrackMetadata,
) (*Track, TrackIdentity, error) {
	trackObj, identity, err := findTrackForFavoriteWriteTx(
		GetDB().WithContext(ctx),
		SetFavoriteParams{
			Ctx:           ctx,
			Artist:        artist,
			Album:         album,
			Track:         track,
			TrackMetadata: metadata,
		},
	)
	if err != nil {
		return nil, identity, err
	}
	return trackObj, identity, nil
}

// GetTrackByID 按主键获取曲目，供上层逻辑按已归因 ID 读取规范实体信息。
func GetTrackByID(ctx context.Context, trackID int64) (*Track, error) {
	db := GetDB()
	if db == nil || trackID <= 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return GetTrackByIDTx(db.WithContext(ctx), trackID)
}

// GetTrackByIDTx 在事务内按主键获取曲目，供上层编排多个 DAO 时复用。
func GetTrackByIDTx(tx *gorm.DB, trackID int64) (*Track, error) {
	var track Track
	if err := tx.First(&track, trackID).Error; err != nil {
		return nil, err
	}
	return &track, nil
}

// GetTrackByMusicBrainzIDTx 在事务内按 MusicBrainz Recording ID 获取曲目。
func GetTrackByMusicBrainzIDTx(tx *gorm.DB, musicBrainzID string) (*Track, error) {
	if musicBrainzID == "" {
		return nil, gorm.ErrRecordNotFound
	}
	var track Track
	if err := tx.Where("music_brainz_id = ?", musicBrainzID).First(&track).Error; err != nil {
		return nil, err
	}
	return &track, nil
}

// GetTrackByMusicBrainzIdentityTx 在事务内按 MusicBrainz ID 和专辑身份获取曲目，避免跨版本误复用。
func GetTrackByMusicBrainzIdentityTx(
	tx *gorm.DB,
	musicBrainzID string,
	artist string,
	album string,
	albumSubtitle string,
	track string,
	trackNumber int8,
	discNumber int8,
) (*Track, error) {
	if musicBrainzID == "" {
		return nil, gorm.ErrRecordNotFound
	}

	identity := normalizeTrackIdentity(
		TrackIdentity{
			Artist:        artist,
			Album:         album,
			AlbumSubtitle: albumSubtitle,
			Track:         track,
			TrackNumber:   trackNumber,
			DiscNumber:    discNumber,
		},
	)

	query := tx.Where(
		"music_brainz_id = ? AND artist = ? AND album = ? AND COALESCE(album_subtitle, '') = ?",
		musicBrainzID,
		identity.Artist,
		identity.Album,
		identity.AlbumSubtitle,
	)
	if identity.TrackNumber > 0 {
		query = query.Where("track_number = ? AND disc_number = ?", identity.TrackNumber, identity.DiscNumber)
	}
	if identity.Track != "" {
		query = query.Where("track = ?", identity.Track)
	}

	var exact Track
	if err := query.Order("id ASC").First(&exact).Error; err == nil {
		return &exact, nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	if identity.TrackNumber > 0 {
		var positional Track
		err := tx.Where(
			"music_brainz_id = ? AND artist = ? AND album = ? AND COALESCE(album_subtitle, '') = ? AND track_number = ? AND disc_number = ?",
			musicBrainzID,
			identity.Artist,
			identity.Album,
			identity.AlbumSubtitle,
			identity.TrackNumber,
			identity.DiscNumber,
		).Order("id ASC").First(&positional).Error
		if err == nil {
			return &positional, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}

	return nil, gorm.ErrRecordNotFound
}

// GetOrCreateTrackByIdentityTx 在事务内按五元组获取或创建曲目，创建时默认播放次数为 0。
func GetOrCreateTrackByIdentityTx(tx *gorm.DB, candidate *Track) (*Track, error) {
	return getOrCreateTrackByIdentityWithOptionsTx(tx, candidate, false)
}

// GetOrCreateCuratedTrackByIdentityTx 用于待归因专辑工作台等人工审核落库场景：
// 查重阶段仍兼容繁简归一避免重复建曲，但落库阶段保留人工确认的原始字形（如 平井堅、順子、驚異の凡才），跳过强制转简体。
func GetOrCreateCuratedTrackByIdentityTx(tx *gorm.DB, candidate *Track) (*Track, error) {
	return getOrCreateTrackByIdentityWithOptionsTx(tx, candidate, true)
}

func normalizeCuratedTrackForStorage(track *Track) {
	if track == nil {
		return
	}
	track.Artist = strings.TrimSpace(track.Artist)
	track.AlbumArtist = strings.TrimSpace(track.AlbumArtist)
	meta := common.ParseAlbumTitleMetadata(strings.TrimSpace(track.Album))
	track.Album = strings.TrimSpace(meta.OfficialTitle)
	track.AlbumSubtitle = strings.TrimSpace(track.AlbumSubtitle)
	track.Track = strings.TrimSpace(track.Track)
	track.Genre = normalizeTrackStorageText(track.Genre)
	track.Composer = strings.TrimSpace(track.Composer)
	track.ReleaseDate = strings.TrimSpace(track.ReleaseDate)
	track.MusicBrainzID = strings.TrimSpace(track.MusicBrainzID)
	track.Source = strings.TrimSpace(track.Source)
	track.BundleID = strings.TrimSpace(track.BundleID)
	track.UniqueID = strings.TrimSpace(track.UniqueID)
}

func getOrCreateTrackByIdentityWithOptionsTx(tx *gorm.DB, candidate *Track, preserveOriginalScript bool) (
	*Track, error,
) {
	if candidate == nil {
		return nil, errors.New("candidate track is nil")
	}

	identity := TrackIdentity{
		Artist:        candidate.Artist,
		Album:         candidate.Album,
		AlbumSubtitle: candidate.AlbumSubtitle,
		Track:         candidate.Track,
		TrackNumber:   candidate.TrackNumber,
		DiscNumber:    candidate.DiscNumber,
	}

	applyExistingUpdate := func(existing *Track) (*Track, error) {
		updated := *existing
		UpdateTrackWithTrackMetadata(
			&updated,
			&TrackMetadata{
				AlbumArtist:   candidate.AlbumArtist,
				AlbumSubtitle: candidate.AlbumSubtitle,
				TrackNumber:   candidate.TrackNumber,
				DiscNumber:    candidate.DiscNumber,
				Duration:      candidate.Duration,
				Genre:         candidate.Genre,
				Composer:      candidate.Composer,
				ReleaseDate:   candidate.ReleaseDate,
				MusicBrainzID: candidate.MusicBrainzID,
				Source:        candidate.Source,
				BundleID:      candidate.BundleID,
				UniqueID:      candidate.UniqueID,
			},
		)
		fields := map[string]interface{}{
			"album_artist":    updated.AlbumArtist,
			"album_subtitle":  updated.AlbumSubtitle,
			"duration":        updated.Duration,
			"genre":           updated.Genre,
			"composer":        updated.Composer,
			"release_date":    updated.ReleaseDate,
			"music_brainz_id": updated.MusicBrainzID,
			"source":          updated.Source,
			"bundle_id":       updated.BundleID,
			"unique_id":       updated.UniqueID,
			"disc_number":     updated.DiscNumber,
			"track_number":    updated.TrackNumber,
		}
		if preserveOriginalScript {
			if a := strings.TrimSpace(candidate.Artist); a != "" {
				fields["artist"] = a
			}
			if aa := strings.TrimSpace(candidate.AlbumArtist); aa != "" {
				fields["album_artist"] = aa
			}
			if t := strings.TrimSpace(candidate.Track); t != "" {
				fields["track"] = t
			}
		}
		result := tx.Model(&Track{}).Where("id = ?", existing.ID).Updates(fields)
		if result.Error != nil {
			return nil, result.Error
		}
		if result.RowsAffected > 0 {
			if err := appendLibraryChangeTx(tx, LibraryEntityTrack, existing.ID, LibraryOpUpsert); err != nil {
				return nil, err
			}
		}
		return GetTrackByIDTx(tx, existing.ID)
	}

	existing, err := findTrackByIdentityWithOptions(
		tx,
		identity,
		trackIdentityResolveOptions{allowLooseNameFallback: false},
	)
	if err == nil {
		return applyExistingUpdate(existing)
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	cleanAlbum, _ := normalizeAlbumTitleForStorage(candidate.Album)
	normalizedIdentity := TrackIdentity{
		Artist:        normalizeTrackStorageText(candidate.Artist),
		Album:         cleanAlbum,
		AlbumSubtitle: normalizeTrackStorageText(candidate.AlbumSubtitle),
		Track:         normalizeTrackStorageText(candidate.Track),
		TrackNumber:   candidate.TrackNumber,
		DiscNumber:    candidate.DiscNumber,
	}
	if normalizedIdentity != identity {
		existing, err = findTrackByIdentityWithOptions(
			tx,
			normalizedIdentity,
			trackIdentityResolveOptions{allowLooseNameFallback: false},
		)
		if err == nil {
			return applyExistingUpdate(existing)
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}

	newTrack := *candidate
	newTrack.PlayCount = 0
	if newTrack.Version <= 0 {
		newTrack.Version = 1
	}
	if preserveOriginalScript {
		normalizeCuratedTrackForStorage(&newTrack)
	} else {
		normalizeTrackForStorage(&newTrack)
	}
	if err := tx.Create(&newTrack).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return getOrCreateTrackByIdentityWithOptionsTx(tx, candidate, preserveOriginalScript)
		}
		return nil, err
	}
	return &newTrack, nil
}

// UpdateTrackMusicBrainzPositionTx 在事务内同步曲目的 MusicBrainz 标识和物理位置。
func UpdateTrackMusicBrainzPositionTx(
	tx *gorm.DB, trackID int64, musicBrainzID string, discNumber, trackNumber int8,
) error {
	result := tx.Model(&Track{}).Where("id = ?", trackID).Updates(
		map[string]interface{}{
			"music_brainz_id": musicBrainzID,
			"disc_number":     discNumber,
			"track_number":    trackNumber,
		},
	)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected <= 0 {
		return nil
	}
	return appendLibraryChangeTx(tx, LibraryEntityTrack, trackID, LibraryOpUpsert)
}

// UpdateTrackMusicBrainzMetadataTx 在事务内同步曲目的 MB 标识、位置和时长。
func UpdateTrackMusicBrainzMetadataTx(
	tx *gorm.DB, trackID int64, musicBrainzID string, discNumber, trackNumber int8, duration int64,
) error {
	fields := map[string]interface{}{
		"music_brainz_id": musicBrainzID,
		"disc_number":     discNumber,
		"track_number":    trackNumber,
	}
	if duration > 0 {
		fields["duration"] = duration
	}
	result := tx.Model(&Track{}).Where("id = ?", trackID).Updates(fields)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected <= 0 {
		return nil
	}
	return appendLibraryChangeTx(tx, LibraryEntityTrack, trackID, LibraryOpUpsert)
}

// UpdateTrackCuratedMetadataTx 在事务内以精选维护优先的规则同步曲目身份和元数据。
func UpdateTrackCuratedMetadataTx(
	tx *gorm.DB, trackID int64, identity *TrackIdentity, metadata *TrackMetadata,
) error {
	if tx == nil || trackID <= 0 {
		return nil
	}

	for range 3 {
		current, err := GetTrackByIDTx(tx, trackID)
		if err != nil {
			return err
		}

		updated := *current
		if identity != nil {
			updated.Artist = normalizeTrackStorageText(identity.Artist)
			updated.Album, _ = normalizeAlbumTitleForStorage(identity.Album)
			updated.AlbumSubtitle = normalizeTrackStorageText(identity.AlbumSubtitle)
			updated.Track = normalizeTrackStorageText(identity.Track)
			if identity.TrackNumber > 0 {
				updated.TrackNumber = identity.TrackNumber
			}
			if identity.DiscNumber > 0 {
				updated.DiscNumber = identity.DiscNumber
			}
		}
		if metadata != nil {
			normalizedMetadata := *metadata
			normalizeTrackStorageMetadata(&normalizedMetadata)
			if metadata.TrackNumber > 0 {
				updated.TrackNumber = normalizedMetadata.TrackNumber
			}
			if metadata.DiscNumber > 0 {
				updated.DiscNumber = normalizedMetadata.DiscNumber
			}
			if metadata.Duration > 0 {
				updated.Duration = normalizedMetadata.Duration
			}
			if normalizedMetadata.AlbumArtist != "" {
				updated.AlbumArtist = normalizedMetadata.AlbumArtist
			}
			if normalizedMetadata.AlbumSubtitle != "" {
				updated.AlbumSubtitle = normalizedMetadata.AlbumSubtitle
			}
			if normalizedMetadata.Genre != "" {
				updated.Genre = normalizedMetadata.Genre
			}
			if normalizedMetadata.Composer != "" {
				updated.Composer = normalizedMetadata.Composer
			}
			if normalizedMetadata.ReleaseDate != "" {
				updated.ReleaseDate = normalizedMetadata.ReleaseDate
			}
			if normalizedMetadata.MusicBrainzID != "" {
				updated.MusicBrainzID = normalizedMetadata.MusicBrainzID
			}
			if normalizedMetadata.Source != "" {
				updated.Source = normalizedMetadata.Source
			}
			if normalizedMetadata.BundleID != "" {
				updated.BundleID = normalizedMetadata.BundleID
			}
			if normalizedMetadata.UniqueID != "" {
				updated.UniqueID = normalizedMetadata.UniqueID
			}
		}
		updated.Version = current.Version + 1

		updates := map[string]interface{}{
			"artist":          updated.Artist,
			"album":           updated.Album,
			"album_subtitle":  updated.AlbumSubtitle,
			"track":           updated.Track,
			"album_artist":    updated.AlbumArtist,
			"track_number":    updated.TrackNumber,
			"disc_number":     updated.DiscNumber,
			"duration":        updated.Duration,
			"genre":           updated.Genre,
			"composer":        updated.Composer,
			"release_date":    updated.ReleaseDate,
			"music_brainz_id": updated.MusicBrainzID,
			"source":          updated.Source,
			"bundle_id":       updated.BundleID,
			"unique_id":       updated.UniqueID,
			"version":         updated.Version,
		}

		result := tx.Model(&Track{}).Where("id = ? AND version = ?", current.ID, current.Version).Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected > 0 {
			return nil
		}
	}

	return errors.New("track optimistic lock retries exhausted")
}

// GetAllTrackPlayCounts retrieves all track play counts
func GetAllTrackPlayCounts(ctx context.Context) ([]*Track, error) {
	var allTracks []*Track
	pageSize := 100
	offset := 0

	for {
		var tracks []*Track
		err := GetDB().WithContext(ctx).Order("play_count DESC").Limit(pageSize).Offset(offset).Find(&tracks).Error
		if err != nil {
			return nil, err
		}

		allTracks = append(allTracks, tracks...)

		// 如果返回的记录数少于pageSize，说明已经获取完所有记录
		if len(tracks) < pageSize {
			break
		}

		offset += pageSize
	}

	return allTracks, nil
}

// GetTracksByArtist retrieves all tracks by a specific artist
func GetTracksByArtist(ctx context.Context, artist string) ([]*Track, error) {
	var tracks []*Track
	err := GetDB().WithContext(ctx).Where("artist = ?", artist).Find(&tracks).Error
	if err != nil {
		return nil, err
	}
	return tracks, nil
}

// GetTotalPlayCount returns the total play count across all tracks
func GetTotalPlayCount(ctx context.Context) (int64, error) {
	stat, err := GetDashboardOverviewFromStat(ctx)
	if err == nil && stat != nil {
		return stat.TotalPlays, nil
	}
	var total int64
	err = GetDB().WithContext(ctx).Model(&Track{}).Select("SUM(play_count)").Scan(&total).Error
	if err != nil {
		return 0, err
	}
	return total, nil
}

// GetArtistCounts returns the total number of unique artists
func GetArtistCounts(ctx context.Context) (int64, error) {
	stat, err := GetDashboardOverviewFromStat(ctx)
	if err == nil && stat != nil {
		return stat.TotalArtist, nil
	}
	var count int64
	err = GetDB().WithContext(ctx).Model(&Track{}).Distinct("artist").Count(&count).Error
	if err != nil {
		return 0, err
	}
	return count, nil
}

// GetAlbumCounts returns the total number of unique albums
func GetAlbumCounts(ctx context.Context) (int64, error) {
	stat, err := GetDashboardOverviewFromStat(ctx)
	if err == nil && stat != nil {
		return stat.TotalAlbums, nil
	}
	var count int64
	err = GetDB().WithContext(ctx).Model(&Track{}).Distinct("album").Count(&count).Error
	if err != nil {
		return 0, err
	}
	return count, nil
}

// GetTopArtistsByPlayCount returns the top artists by play count
func GetTopArtistsByPlayCount(ctx context.Context, limit int) ([]map[string]any, error) {
	return GetTopArtistsByPlayCountWithDays(ctx, 0, limit)
}

// GetTopArtistsByPlayCountWithDays 按指定周期天数统计播放次数最多的艺术家，days <= 0 表示全历史。
func GetTopArtistsByPlayCountWithDays(ctx context.Context, days int, limit int) ([]map[string]any, error) {
	periodDays := normalizeOptionalPeriodDays(days)
	statResult, err := GetTopArtistsFromStatByDays(ctx, "plays", periodDays, limit)
	if err == nil && len(statResult) > 0 {
		return statResult, nil
	}

	var result []map[string]any
	if periodDays > 0 {
		startTime := dashboardPeriodStartTime(time.Now(), periodDays)
		err = GetDB().WithContext(ctx).Model(&TrackPlayRecord{}).
			Where("play_time >= ? AND TRIM(COALESCE(artist, '')) <> ''", startTime).
			Select("artist, COUNT(*) as play_count").
			Group("artist").
			Order("COUNT(*) DESC").
			Limit(limit).
			Find(&result).Error
	} else {
		err = GetDB().WithContext(ctx).Model(&Track{}).
			Select("artist, SUM(play_count) as play_count").
			Group("artist").
			Order("SUM(play_count) DESC").
			Limit(limit).
			Find(&result).Error
	}
	if err != nil {
		return nil, err
	}
	for index := range result {
		result[index]["rank"] = index + 1
	}
	return result, nil
}

// GetTopArtistsByTrackCount returns the top artists by track count
func GetTopArtistsByTrackCount(ctx context.Context, limit int) ([]map[string]any, error) {
	return GetTopArtistsByTrackCountWithDays(ctx, 0, limit)
}

// GetTopArtistsByTrackCountWithDays 按指定周期天数统计独立曲目数最多的艺术家，days <= 0 表示全历史。
func GetTopArtistsByTrackCountWithDays(ctx context.Context, days int, limit int) ([]map[string]any, error) {
	periodDays := normalizeOptionalPeriodDays(days)
	statResult, err := GetTopArtistsFromStatByDays(ctx, "tracks", periodDays, limit)
	if err == nil && len(statResult) > 0 {
		return statResult, nil
	}

	var result []map[string]any
	if periodDays > 0 {
		startTime := dashboardPeriodStartTime(time.Now(), periodDays)
		distinctTrackExpr := "COUNT(DISTINCT (album || '|' || track || '|' || disc_number || '|' || track_number)) AS track_count"
		if isMySQL(GetDB()) {
			distinctTrackExpr = "COUNT(DISTINCT CONCAT(album, '|', track, '|', disc_number, '|', track_number)) AS track_count"
		}
		err = GetDB().WithContext(ctx).Model(&TrackPlayRecord{}).
			Where("play_time >= ? AND TRIM(COALESCE(artist, '')) <> ''", startTime).
			Select("artist, " + distinctTrackExpr).
			Group("artist").
			Order("track_count DESC").
			Limit(limit).
			Find(&result).Error
	} else {
		err = GetDB().WithContext(ctx).Model(&Track{}).
			Select("artist, COUNT(*) as track_count").
			Group("artist").
			Order("COUNT(*) DESC").
			Limit(limit).
			Find(&result).Error
	}
	if err != nil {
		return nil, err
	}
	for index := range result {
		result[index]["rank"] = index + 1
	}
	return result, nil
}

// GetTracksByPeriod retrieves track play counts for a specific period with optional keyword search
func GetTracksByPeriod(ctx context.Context, limit int, offset int, period string, keyword string) ([]*Track, error) {
	if statRows, err := GetTrackPlayCountsFromStat(
		ctx, period, limit, offset, keyword,
	); err == nil && len(statRows) > 0 {
		return statRows, nil
	}

	// 计算时间范围
	var startTime time.Time
	switch period {
	case "week":
		startTime = time.Now().AddDate(0, 0, -7)
	case "month":
		startTime = time.Now().AddDate(0, -1, 0)
	default:
		// 默认返回所有时间的数据
		return GetTracks(ctx, limit, offset, keyword)
	}

	type aggRow struct {
		Artist      string
		Album       string
		Track       string
		TrackNumber int8
		DiscNumber  int8
		PlayCount   int64
	}
	var rows []aggRow
	db := GetDB().WithContext(ctx).Model(&TrackPlayRecord{}).Where("play_time >= ?", startTime)
	if keyword != "" {
		if isMySQL(db) {
			db = db.Where("MATCH(track, artist, album) AGAINST(? IN BOOLEAN MODE)", keyword)
		} else {
			kw := "%" + keyword + "%"
			db = db.Where("track LIKE ? OR artist LIKE ? OR album LIKE ?", kw, kw, kw)
		}
	}
	err := db.Select("artist, album, track, track_number, disc_number, COUNT(*) as play_count").
		Group("artist, album, track, track_number, disc_number").
		Order("play_count DESC").
		Limit(limit).
		Offset(offset).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}

	result := make([]*Track, 0, len(rows))
	for _, row := range rows {
		result = append(
			result,
			&Track{
				Artist:      row.Artist,
				Album:       row.Album,
				Track:       row.Track,
				TrackNumber: row.TrackNumber,
				DiscNumber:  row.DiscNumber,
				PlayCount:   int(row.PlayCount),
			},
		)
	}
	return result, nil
}

// GetAppleMusicFavorite retrieves the Apple Music favorite status for a track
func GetAppleMusicFavorite(ctx context.Context, artist, album, track string) (bool, error) {
	record, err := GetTrack(ctx, artist, album, track)
	if err != nil {
		return false, err
	}
	return record.IsAppleMusicFav, nil
}

// GetAppleMusicFavoriteByIdentity 获取指定身份曲目的 Apple Music 收藏状态
func GetAppleMusicFavoriteByIdentity(
	ctx context.Context, artist, album, track string, trackNumber, discNumber int8,
) (bool, error) {
	record, err := GetTrackByIdentity(ctx, artist, album, track, trackNumber, discNumber)
	if err != nil {
		return false, err
	}
	return record.IsAppleMusicFav, nil
}

// GetLastFmFavorite retrieves the Last.fm favorite status for a track
func GetLastFmFavorite(ctx context.Context, artist, album, track string) (bool, error) {
	record, err := GetTrack(ctx, artist, album, track)
	if err != nil {
		return false, err
	}
	return record.IsLastFmFav, nil
}

// GetLastFmFavoriteByIdentity 获取指定身份曲目的 Last.fm 收藏状态
func GetLastFmFavoriteByIdentity(
	ctx context.Context, artist, album, track string, trackNumber, discNumber int8,
) (bool, error) {
	record, err := GetTrackByIdentity(ctx, artist, album, track, trackNumber, discNumber)
	if err != nil {
		return false, err
	}
	return record.IsLastFmFav, nil
}

func UpdateTrackWithTrackMetadata(track *Track, newTrack *TrackMetadata) {
	if track == nil || newTrack == nil {
		return
	}

	// Update fields that might be missing from exiftool but available in media control
	if track.Duration == 0 && newTrack.Duration > 0 {
		track.Duration = newTrack.Duration
	}

	if track.AlbumArtist == "" && newTrack.AlbumArtist != "" {
		track.AlbumArtist = normalizeTrackStorageText(newTrack.AlbumArtist)
	}

	if track.AlbumSubtitle == "" && newTrack.AlbumSubtitle != "" {
		track.AlbumSubtitle = normalizeTrackStorageText(newTrack.AlbumSubtitle)
	}

	if track.TrackNumber == 0 && newTrack.TrackNumber > 0 {
		track.TrackNumber = newTrack.TrackNumber
	}

	if track.DiscNumber == 0 && newTrack.DiscNumber > 0 {
		track.DiscNumber = newTrack.DiscNumber
	}

	if track.MusicBrainzID == "" && newTrack.MusicBrainzID != "" {
		track.MusicBrainzID = newTrack.MusicBrainzID
	}

	if track.Genre == "" && newTrack.Genre != "" {
		track.Genre = normalizeTrackStorageText(newTrack.Genre)
	}

	if track.ReleaseDate == "" && newTrack.ReleaseDate != "" {
		track.ReleaseDate = newTrack.ReleaseDate
	}

	if track.Composer == "" && newTrack.Composer != "" {
		track.Composer = normalizeTrackStorageText(newTrack.Composer)
	}

	if track.BundleID == "" && newTrack.BundleID != "" {
		track.BundleID = newTrack.BundleID
	}

	if track.UniqueID == "" && newTrack.UniqueID != "" {
		track.UniqueID = newTrack.UniqueID
	}

	// Update source if not set
	if track.Source == "" && newTrack.Source != "" {
		track.Source = strings.TrimSpace(newTrack.Source)
	}
}

// GetTracksOrderedByAlbum retrieves tracks ordered by album name, disc number and track number
func GetTracksOrderedByAlbum(ctx context.Context, limit, offset int, keyword string) ([]*Track, error) {
	var tracks []*Track
	db := GetDB().WithContext(ctx).Model(&Track{}).Where("merged_into_track_id = 0")
	if keyword != "" {
		kw := "%" + keyword + "%"
		db = db.Where("track LIKE ? OR artist LIKE ? OR album LIKE ?", kw, kw, kw)
	}
	err := db.Order("album ASC, disc_number ASC, track_number ASC").Limit(limit).Offset(offset).Find(&tracks).Error
	return tracks, err
}

func GetTracksOrderedByAlbumCount(ctx context.Context, keyword string) (int64, error) {
	var count int64
	db := GetDB().WithContext(ctx).Model(&Track{}).Where("merged_into_track_id = 0")
	if keyword != "" {
		kw := "%" + keyword + "%"
		db = db.Where("track LIKE ? OR artist LIKE ? OR album LIKE ?", kw, kw, kw)
	}
	err := db.Count(&count).Error
	return count, err
}

// ReconcileTrackPlayCountsTx 在事务中根据听歌流水对全量或指定曲目的 play_count 进行纠偏校准
func ReconcileTrackPlayCountsTx(tx *gorm.DB, targetTrackIDs ...int64) error {
	if tx == nil {
		return errors.New("tx is nil")
	}

	type trackStat struct {
		TrackID   int64 `gorm:"column:resolved_track_id"`
		PlayCount int64 `gorm:"column:play_count"`
	}

	var stats []trackStat
	query := tx.Model(&TrackPlayRecord{}).
		Select("resolved_track_id, COUNT(*) as play_count").
		Where("resolved_track_id > 0")
	if len(targetTrackIDs) > 0 {
		query = query.Where("resolved_track_id IN (?)", targetTrackIDs)
	}
	query = query.Group("resolved_track_id")

	if err := query.Scan(&stats).Error; err != nil {
		return err
	}

	// 批量预读现有 play_count，仅对真正有偏差的曲目发送 UPDATE，消除数万条无效空更新。
	var existingTracks []struct {
		ID        int64 `gorm:"column:id"`
		PlayCount int64 `gorm:"column:play_count"`
	}
	existingQuery := tx.Model(&Track{}).Select("id, play_count")
	if len(targetTrackIDs) > 0 {
		existingQuery = existingQuery.Where("id IN (?)", targetTrackIDs)
	}
	if err := existingQuery.Find(&existingTracks).Error; err != nil {
		return err
	}
	currentPlayMap := make(map[int64]int64, len(existingTracks))
	for _, t := range existingTracks {
		currentPlayMap[t.ID] = t.PlayCount
	}

	processedIDs := make(map[int64]bool, len(stats))
	for _, s := range stats {
		if s.TrackID > 0 {
			if current, ok := currentPlayMap[s.TrackID]; ok && current != s.PlayCount {
				if err := tx.Model(&Track{}).Where("id = ?", s.TrackID).Update(
					"play_count", s.PlayCount,
				).Error; err != nil {
					return err
				}
			}
			processedIDs[s.TrackID] = true
		}
	}

	// 2. 对账未出现的曲目 play_count 安全置 0
	if len(targetTrackIDs) > 0 {
		for _, tid := range targetTrackIDs {
			if !processedIDs[tid] {
				if err := tx.Model(&Track{}).Where("id = ? AND play_count != 0", tid).Update(
					"play_count", 0,
				).Error; err != nil {
					return err
				}
			}
		}
	} else if len(processedIDs) > 0 {
		var ids []int64
		for id := range processedIDs {
			ids = append(ids, id)
		}
		if err := tx.Where("id NOT IN (?) AND play_count != 0", ids).Model(&Track{}).Update(
			"play_count", 0,
		).Error; err != nil {
			return err
		}
	} else {
		if err := tx.Where("play_count != 0").Model(&Track{}).Update("play_count", 0).Error; err != nil {
			return err
		}
	}

	return nil
}

// ReconcileTrackPlayCounts 对全量或指定曲目执行播放对账
func ReconcileTrackPlayCounts(ctx context.Context, targetTrackIDs ...int64) error {
	return InTx(
		ctx, func(tx *gorm.DB) error {
			return ReconcileTrackPlayCountsTx(tx, targetTrackIDs...)
		},
	)
}

const mbidSiblingMaxDurationDiffSeconds int64 = 5

func absInt64Diff(a, b int64) int64 {
	if a >= b {
		return a - b
	}
	return b - a
}

// isCompatibleRecordingSibling 校验两个共享相同 Recording MBID 的曲目是否满足安全共享护栏（未软合并、艺人一致、时长差 <= 5s）。
func isCompatibleRecordingSibling(base, candidate *Track) bool {
	if base == nil || candidate == nil || base.ID <= 0 || candidate.ID <= 0 || candidate.ID == base.ID {
		return false
	}
	if candidate.MergedIntoTrackID != 0 {
		return false
	}
	baseArtist := normalizeTrackStorageText(base.Artist)
	candidateArtist := normalizeTrackStorageText(candidate.Artist)
	if baseArtist != "" && candidateArtist != "" && !strings.EqualFold(baseArtist, candidateArtist) {
		return false
	}
	if base.Duration > 0 && candidate.Duration > 0 && absInt64Diff(
		base.Duration, candidate.Duration,
	) > mbidSiblingMaxDurationDiffSeconds {
		return false
	}
	return true
}

// GetSiblingTrackIDsByMBIDTx 在事务内按 Recording MBID 查找当前曲目的安全共享兄弟曲目 ID 列表。
func GetSiblingTrackIDsByMBIDTx(tx *gorm.DB, trackID int64) ([]int64, error) {
	if tx == nil || trackID <= 0 {
		return nil, nil
	}
	var base Track
	if err := tx.Select("id, artist, duration, music_brainz_id, merged_into_track_id").
		Where("id = ? AND merged_into_track_id = 0", trackID).
		First(&base).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	mbid := strings.TrimSpace(base.MusicBrainzID)
	if mbid == "" {
		return nil, nil
	}
	var candidates []*Track
	if err := tx.Select("id, artist, duration, music_brainz_id, merged_into_track_id").
		Where("music_brainz_id = ? AND id <> ? AND merged_into_track_id = 0", mbid, trackID).
		Order("id ASC").
		Find(&candidates).Error; err != nil {
		return nil, err
	}
	siblingIDs := make([]int64, 0, len(candidates))
	for _, candidate := range candidates {
		if isCompatibleRecordingSibling(&base, candidate) {
			siblingIDs = append(siblingIDs, candidate.ID)
		}
	}
	return siblingIDs, nil
}

// GetSiblingTrackIDsByMBID 按 Recording MBID 查找当前曲目的安全共享兄弟曲目 ID 列表。
func GetSiblingTrackIDsByMBID(ctx context.Context, trackID int64) ([]int64, error) {
	return GetSiblingTrackIDsByMBIDTx(GetDB().WithContext(ctx), trackID)
}

// GetSiblingTrackIDsMapByMBID 批量按 Recording MBID 查找兄弟曲目映射，单条 SQL 完成以供专辑列表与索引同步复用。
func GetSiblingTrackIDsMapByMBID(ctx context.Context, tracks []*Track) (map[int64][]int64, error) {
	result := make(map[int64][]int64)
	if len(tracks) == 0 {
		return result, nil
	}
	mbidSet := make(map[string]struct{}, len(tracks))
	for _, t := range tracks {
		if t == nil || t.ID <= 0 {
			continue
		}
		if mbid := strings.TrimSpace(t.MusicBrainzID); mbid != "" {
			mbidSet[mbid] = struct{}{}
		}
	}
	if len(mbidSet) == 0 {
		return result, nil
	}
	mbids := slices.Collect(maps.Keys(mbidSet))
	var candidates []*Track
	if err := GetDB().WithContext(ctx).
		Select("id, artist, duration, music_brainz_id, merged_into_track_id").
		Where("music_brainz_id IN ? AND merged_into_track_id = 0", mbids).
		Find(&candidates).Error; err != nil {
		return nil, err
	}
	byMBID := make(map[string][]*Track, len(mbids))
	for _, candidate := range candidates {
		if candidate == nil || candidate.ID <= 0 {
			continue
		}
		mbid := strings.TrimSpace(candidate.MusicBrainzID)
		if mbid == "" {
			continue
		}
		byMBID[mbid] = append(byMBID[mbid], candidate)
	}
	for _, base := range tracks {
		if base == nil || base.ID <= 0 {
			continue
		}
		mbid := strings.TrimSpace(base.MusicBrainzID)
		if mbid == "" {
			continue
		}
		for _, candidate := range byMBID[mbid] {
			if isCompatibleRecordingSibling(base, candidate) {
				result[base.ID] = append(result[base.ID], candidate.ID)
			}
		}
	}
	return result, nil
}

// appendSiblingTrackLibraryChangesTx 在曲目音眸落库后为同 Recording MBID 的兄弟曲目追加增量同步事件。
func appendSiblingTrackLibraryChangesTx(tx *gorm.DB, trackID int64) error {
	siblingIDs, err := GetSiblingTrackIDsByMBIDTx(tx, trackID)
	if err != nil {
		return err
	}
	for _, siblingID := range siblingIDs {
		if err := appendLibraryChangeTx(tx, LibraryEntityTrack, siblingID, LibraryOpUpsert); err != nil {
			return err
		}
	}
	return nil
}

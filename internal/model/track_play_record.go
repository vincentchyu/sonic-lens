package model

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/config"
	"github.com/vincentchyu/sonic-lens/core/objectstorage"
)

// 索引优化建议:
// 1. 对于按时间范围查询的场景，建议在 play_time 字段上创建索引
//    例如: GetRecentPlayRecordsByDays 函数会按 play_time 进行筛选和排序
// 2. 对于按艺术家和专辑查询的场景，建议创建复合索引 (artist, album)
//    这可以优化同时按艺术家和专辑筛选的查询性能
// 3. 对于按来源和同步状态查询的场景，建议创建复合索引 (source, scrobbled)
//    这可以优化按来源筛选未同步记录的查询性能
// 4. 对于按专辑艺术家和艺术家查询的场景，建议创建复合索引 (album_artist, artist)
//    这可以优化同时按专辑艺术家和艺术家筛选的查询性能
/*
     优化策略                                                                                                  │
 │                                                                                                              │
 │     1. 避免在查询字段上使用函数：                                                                            │
 │       最佳实践是重写查询条件，避免在 play_time 字段上使用函数。可以将查询改写为：                            │
 │     1    SELECT * FROM `track_play_records`                                                                  │
 │     2    WHERE `play_time` > '2025-08-20 23:59:59'                                                           │
 │     3    ORDER BY play_time DESC;                                                                            │
 │       这样可以直接利用 play_time 字段上的索引。                                                              │
 │                                                                                                              │
 │     2. 添加合适的索引：                                                                                      │
 │       为 play_time 字段添加索引可以显著提高查询性能：                                                        │
 │     1    CREATE INDEX idx_track_play_records_play_time ON track_play_records (play_time);                    │
 │                                                                                                              │
 │       如果经常需要按日期范围查询并按来源(source)过滤，可以考虑创建复合索引：                                 │
 │     1    CREATE INDEX idx_track_play_records_play_time_source ON track_play_records (play_time,              │
 │       source);                                                                                               │
 │                                                                                                              │
 │     3. 函数索引（MySQL 8.0+）：                                                                              │
 │       如果您使用的是 MySQL 8.0 或更高版本，可以创建函数索引，直接针对 DATE_FORMAT 函数的结果建立索引：       │
 │     1    CREATE INDEX idx_track_play_records_play_time_date ON track_play_records                            │
 │       ((DATE_FORMAT(play_time, '%Y-%m-%d')));                                                                │
 │       这样即使在查询中使用 DATE_FORMAT 函数，也能利用索引。                                                  │
 │                                                                                                              │
 │     4. 考虑分区表：                                                                                          │
 │       如果数据量非常大且主要按日期查询，可以考虑按日期分区表，但这需要更复杂的表结构变更。                   │
 │                                                                                                              │
 │    实施建议                                                                                                  │
 │                                                                                                              │
 │     1. 首先添加 play_time 字段的索引：                                                                       │
 │     1    CREATE INDEX idx_track_play_records_play_time ON track_play_records (play_time);                    │
 │                                                                                                              │
 │     2. 修改查询语句，避免在 play_time 字段上使用函数：                                                       │
 │     1    SELECT * FROM `track_play_records`                                                                  │
 │     2    WHERE `play_time` > '2025-08-20 23:59:59'                                                           │
 │     3    ORDER BY play_time DESC;                                                                            │
 │                                                                                                              │
 │     3. 如果使用 MySQL 8.0+，可以考虑添加函数索引以支持现有查询模式：                                         │
 │     1    CREATE INDEX idx_track_play_records_play_time_date ON track_play_records                            │
 │       ((DATE_FORMAT(play_time, '%Y-%m-%d')));                                                                │
 │                                                                                                              │
 │    通过这些优化，查询性能应该会得到显著提升，避免全表扫描的问题。
*/

// PlayTrendData represents data for play trend visualization
type PlayTrendData struct {
	Date  string `json:"date"`  // 日期
	Count int    `json:"count"` // 播放次数
	Size  int    `json:"size"`  // 气泡大小（可以和count相同，或者根据其他因素计算）
}

// HourlyPlayTrendData represents hourly play trend data for a specific date
type HourlyPlayTrendData struct {
	Date   string      `json:"date"`   // 日期
	Total  int         `json:"total"`  // 当日总播放次数
	Hourly map[int]int `json:"hourly"` // 按小时统计的播放次数，key为小时(0-23)，value为播放次数
}

// TrackPlayRecord 对应 track_play_records 表
type TrackPlayRecord struct {
	ID                   int64                          `gorm:"column:id;type:bigint;primaryKey;autoIncrement;index:idx_play_time_id,sort:desc,priority:2" json:"id"`
	Artist               string                         `gorm:"column:artist;type:varchar(180);not null;index:idx_track_play_records_identity_subtitle" json:"artist"`
	AlbumArtist          string                         `gorm:"column:album_artist;type:varchar(180)" json:"album_artist"`
	Track                string                         `gorm:"column:track;type:varchar(180);not null;index:idx_track_play_records_identity_subtitle" json:"track"`
	Album                string                         `gorm:"column:album;type:varchar(180);not null;index:idx_track_play_records_identity_subtitle" json:"album"`
	AlbumSubtitle        string                         `gorm:"column:album_subtitle;type:varchar(60);index:idx_track_play_records_identity_subtitle" json:"album_subtitle"`
	Genre                string                         `gorm:"column:genre;type:varchar(255);index:idx_track_play_records_genre" json:"genre"`
	AlbumID              int64                          `gorm:"column:album_id;type:bigint;default:0;index:idx_track_play_records_album_id" json:"album_id"`
	Duration             int64                          `gorm:"column:duration;type:bigint" json:"duration"`
	PlayTime             time.Time                      `gorm:"column:play_time;type:timestamp;not null;default:CURRENT_TIMESTAMP;index:idx_play_time_id,sort:desc,priority:1" json:"play_time"`
	Scrobbled            bool                           `gorm:"column:scrobbled;type:tinyint(1);not null;default:0;index:idx_track_play_records_scrobbled" json:"scrobbled"`
	MusicBrainzID        string                         `gorm:"column:music_brainz_id;type:varchar(255)" json:"music_brainz_id"`
	TrackNumber          int8                           `gorm:"column:track_number;type:tinyint;index:idx_track_play_records_identity_subtitle" json:"track_number"`
	DiscNumber           int8                           `gorm:"column:disc_number;type:tinyint;default:1;index:idx_track_play_records_identity_subtitle" json:"disc_number"`
	Source               string                         `gorm:"column:source;type:varchar(100);not null;index:idx_track_play_records_source" json:"source"`
	ReleaseType          string                         `gorm:"column:release_type;type:varchar(20)" json:"release_type"`
	CoverArtPath         string                         `gorm:"column:cover_art_path;type:varchar(1024)" json:"cover_art_path"`                                                                               // 客户端可直接拼接或复用的封面路径
	TraceID              string                         `gorm:"column:trace_id;type:varchar(32);index:idx_track_play_records_trace_id" json:"trace_id"`                                                       // 关联当前播放链路的 TraceID，便于从播放流水反查观测链路
	RootSpanID           string                         `gorm:"column:root_span_id;type:varchar(16)" json:"root_span_id"`                                                                                     // 当前播放根 span 的 SpanID，便于从播放流水定位单首歌根节点
	TraceSampled         bool                           `gorm:"column:trace_sampled;type:tinyint(1);not null;default:0" json:"trace_sampled"`                                                                 // 记录该次播放链路是否命中采样，避免库里有 trace_id 但观测平台无样本时误判
	ResolvedTrackID      int64                          `gorm:"column:resolved_track_id;type:bigint;default:0;index:idx_track_play_records_resolved_track_id" json:"resolved_track_id"`                       // 本次播放最终归因到的 track.id，0 表示未归因
	ResolvedTrack        string                         `gorm:"-" json:"resolved_track,omitempty"`                                                                                                            // 已归因曲库规范曲名（非落库展示字段）
	ResolvedArtist       string                         `gorm:"-" json:"resolved_artist,omitempty"`                                                                                                           // 已归因曲库规范艺人（非落库展示字段）
	ResolvedAlbum        string                         `gorm:"-" json:"resolved_album,omitempty"`                                                                                                            // 已归因曲库规范专辑名（非落库展示字段）
	ResolutionStatus     string                         `gorm:"column:resolution_status;type:varchar(32);not null;default:'pending';index:idx_track_play_records_resolution_status" json:"resolution_status"` // 归因状态：pending/resolved/unresolved/ambiguous
	ResolutionConfidence common.TrackMetadataConfidence `gorm:"column:resolution_confidence;type:tinyint;default:0" json:"resolution_confidence"`                                                             // 归因置信度，取值对应 common.TrackMetadataConfidence*
	LibraryApplied       bool                           `gorm:"column:library_applied;type:tinyint(1);not null;default:0;index:idx_track_play_records_library_applied" json:"library_applied"`                // 是否已将该播放应用到主资料库(track/album/track_album)
	CreatedAt            time.Time                      `gorm:"column:created_at;type:timestamp;default:CURRENT_TIMESTAMP" json:"created_at"`
	UpdatedAt            time.Time                      `gorm:"column:updated_at;type:timestamp;default:CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP" json:"updated_at"`
}

type ReplayTrackPlayRecordsParams struct {
	Ctx            context.Context
	Limit          int
	Source         string
	RecordIDs      []int64
	PlayedFrom     time.Time
	PlayedTo       time.Time
	DryRun         bool
	OnlyUnapplied  bool
	OnlyUnresolved bool
}

type ReplayTrackPlayRecordResult struct {
	ID                        int64                          `json:"id"`
	Artist                    string                         `json:"artist"`
	Album                     string                         `json:"album"`
	Track                     string                         `json:"track"`
	Source                    string                         `json:"source"`
	BeforeStatus              string                         `json:"before_status"`
	BeforeApplied             bool                           `json:"before_applied"`
	BeforeAlbumID             int64                          `json:"before_album_id"`
	BeforeTrackID             int64                          `json:"before_track_id"`
	BeforeConfidence          common.TrackMetadataConfidence `json:"before_confidence"`
	AfterStatus               string                         `json:"after_status"`
	AfterApplied              bool                           `json:"after_applied"`
	AfterAlbumID              int64                          `json:"after_album_id"`
	ResolvedTrackID           int64                          `json:"resolved_track_id"`
	AfterConfidence           common.TrackMetadataConfidence `json:"after_confidence"`
	AlbumMatchMode            string                         `json:"album_match_mode,omitempty"` // mutation / identity / track_album_unique
	TrackPlayCountIncremented bool                           `json:"track_play_count_incremented"`
	AlbumPlayCountIncremented bool                           `json:"album_play_count_incremented"`
	Reason                    string                         `json:"reason,omitempty"`
}

type ReplayTrackPlayRecordsReport struct {
	Results []*ReplayTrackPlayRecordResult `json:"results"`
}

const (
	// TrackPlayRecordResolutionPending 表示播放已入库但尚未完成归因。
	TrackPlayRecordResolutionPending = "pending"
	// TrackPlayRecordResolutionResolved 表示播放已稳定归因到某条曲目。
	TrackPlayRecordResolutionResolved = "resolved"
	// TrackPlayRecordResolutionUnresolved 表示本轮未能稳定归因，后续可重试。
	TrackPlayRecordResolutionUnresolved = "unresolved"
	// TrackPlayRecordResolutionAmbiguous 表示存在多个候选，无法安全落单。
	TrackPlayRecordResolutionAmbiguous = "ambiguous"
)

// TableName sets the table name for the TrackPlayRecord model
func (TrackPlayRecord) TableName() string {
	return "track_play_records"
}

// BuildTrackPlayRecordArtworkPath 将对象键或已知地址统一收敛成客户端可直接消费的封面路径。
func BuildTrackPlayRecordArtworkPath(coverArtURL, coverArtObjectKey string) string {
	if path := strings.TrimSpace(coverArtURL); path != "" {
		return path
	}
	if objectKey := strings.TrimSpace(coverArtObjectKey); objectKey != "" {
		return buildTrackPlayRecordArtworkPathFromObjectKey(objectKey)
	}
	return ""
}

func buildTrackPlayRecordArtworkPathFromObjectKey(objectKey string) string {
	if !config.ConfigObj.ObjectStorage.Enabled {
		return ""
	}
	return objectstorage.BuildObjectCDNURL(config.ConfigObj.ObjectStorage, objectKey)
}

func buildTrackPlayRecordObjectStorageCDNPrefix() (string, bool) {
	objectStorage := config.ConfigObj.ObjectStorage
	if !objectStorage.Enabled {
		return "", false
	}

	cdnURL := strings.TrimSpace(objectStorage.CDNURL)
	if cdnURL != "" {
		base := ""
		if strings.HasPrefix(cdnURL, "/") {
			base = strings.TrimRight(cdnURL, "/")
		} else if parsed, err := url.Parse(cdnURL); err == nil {
			base = strings.TrimRight(parsed.Path, "/")
		}
		if base != "" {
			return base, true
		}
	}
	return "", true
}

// IsDuplicateTrackPlayRecord 检查在指定时间窗口内是否已存在同源同曲目的重复听歌流水
func IsDuplicateTrackPlayRecord(ctx context.Context, record *TrackPlayRecord, window time.Duration) (bool, error) {
	if record == nil || record.Artist == "" || record.Track == "" {
		return false, nil
	}
	db := GetDB()
	if db == nil {
		return false, nil
	}
	var count int64
	startTime := record.PlayTime.Add(-window)
	endTime := record.PlayTime.Add(window)
	err := db.WithContext(ctx).Model(&TrackPlayRecord{}).
		Where(
			"source = ? AND artist = ? AND track = ? AND play_time >= ? AND play_time <= ?",
			record.Source, record.Artist, record.Track, startTime, endTime,
		).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func InsertTrackPlayRecord(ctx context.Context, record *TrackPlayRecord) error {
	if record == nil {
		return errors.New("track play record is nil")
	}

	record.Artist = normalizeTrackStorageText(record.Artist)
	cleanAlbum, extractedReleaseType := normalizeAlbumTitleForStorage(record.Album)
	if cleanAlbum != "" {
		record.Album = cleanAlbum
	}
	record.AlbumSubtitle = normalizeTrackStorageText(record.AlbumSubtitle)
	record.Track = normalizeTrackStorageText(record.Track)
	record.AlbumArtist = normalizeTrackStorageText(record.AlbumArtist)
	if record.ReleaseType == "" && extractedReleaseType != "" {
		record.ReleaseType = extractedReleaseType
	}
	record.Genre = NormalizeGenre(nil, record.Genre)

	// 验证记录中的艺术家、专辑和曲目信息
	if err := common.ValidateTrackInfo(ctx, record.Artist, record.Album, record.Track); err != nil {
		return err
	}

	// 避免零时间被写入 MySQL 为 "0000-00-00 00:00:00"
	if record.PlayTime.IsZero() {
		record.PlayTime = time.Now()
	}

	// 自动填充 AlbumID
	if record.AlbumID == 0 {
		record.AlbumID = getAlbumIDByTrackInfo(
			ctx, record.Artist, record.Album, record.AlbumSubtitle, record.Track, record.TrackNumber, record.DiscNumber,
		)
	}
	if record.ResolutionStatus == "" {
		record.ResolutionStatus = TrackPlayRecordResolutionPending
	}

	return GetDB().WithContext(ctx).Create(record).Error
}

func resolveTrackForPlayRecord(
	tx *gorm.DB, artist, album, track string, metadata TrackMetadata,
) (*Track, string, common.TrackMetadataConfidence, error) {
	if historicalTrack, confidence, err := findLatestResolvedTrackByIdentityAndSourceTx(
		tx,
		artist,
		album,
		metadata.AlbumSubtitle,
		track,
		strings.TrimSpace(metadata.Source),
		metadata.TrackNumber,
		metadata.DiscNumber,
	); err == nil {
		return historicalTrack, TrackPlayRecordResolutionResolved, confidence, nil
	}

	identity, resolvedTrack, err := resolveTrackIdentityWithOptions(
		tx,
		artist,
		album,
		track,
		metadata,
		trackIdentityResolveOptions{
			allowLooseNameFallback: metadataAllowsLibraryMutation(metadata),
			allowUniqueIDHint:      metadataAllowsLibraryMutation(metadata),
		},
	)
	if err != nil {
		return nil, "", 0, err
	}
	if resolvedTrack != nil {
		confidence := metadataConfidence(metadata)
		if confidence < common.TrackMetadataConfidenceAuthoritative {
			authoritative, authErr := HasAuthoritativeTrackAlbumBindingTx(tx, resolvedTrack.ID)
			if authErr != nil {
				return nil, "", 0, authErr
			}
			if authoritative {
				confidence = common.TrackMetadataConfidenceAuthoritative
			}
		}
		return resolvedTrack, TrackPlayRecordResolutionResolved, confidence, nil
	}

	if identity.TrackNumber == 0 && identity.DiscNumber == 0 {
		return nil, TrackPlayRecordResolutionUnresolved, metadataConfidence(metadata), nil
	}
	return nil, TrackPlayRecordResolutionUnresolved, metadataConfidence(metadata), nil
}

// ResolveTrackPlayRecord 根据最新曲目解析结果回填播放记录归因状态。
func ResolveTrackPlayRecord(
	ctx context.Context, recordID int64, artist, album, track string, metadata TrackMetadata,
) error {
	if recordID <= 0 {
		return nil
	}

	return InTx(
		ctx, func(tx *gorm.DB) error {
			resolvedTrack, status, confidence, err := resolveTrackForPlayRecord(tx, artist, album, track, metadata)
			if err != nil {
				return err
			}

			fields := map[string]interface{}{
				"resolution_status":     status,
				"resolution_confidence": confidence,
			}
			if resolvedTrack != nil {
				if err := ResolvePendingTrackFavoriteEventsByTrackTx(tx, resolvedTrack, confidence); err != nil {
					return err
				}
				fields["resolved_track_id"] = resolvedTrack.ID
				if resolvedTrack.MusicBrainzID != "" {
					fields["music_brainz_id"] = resolvedTrack.MusicBrainzID
				}
				fields["album_id"] = getAlbumIDByTrackInfoTx(
					tx,
					resolvedTrack.Artist,
					resolvedTrack.Album,
					resolvedTrack.AlbumSubtitle,
					resolvedTrack.Track,
					resolvedTrack.TrackNumber,
					resolvedTrack.DiscNumber,
				)
			} else if status == TrackPlayRecordResolutionUnresolved {
				// 常规按 (artist, album, track) 未命中时，尝试跨歌手名反查已深度归因曲库，
				// 仅在唯一命中时写入 pending 别名候选，避免同名专辑误伤。
				if matched, findErr := FindUniqueAuthoritativeTrackByAlbumAndTrackTx(
					tx, album, track, metadata.TrackNumber, metadata.DiscNumber,
				); findErr == nil && matched != nil {
					if NormalizeArtistAliasKey(matched.Artist) != NormalizeArtistAliasKey(artist) {
						_ = UpsertPendingArtistAliasHint(ctx, artist, matched.Artist, album)
					}
				}
			}
			return tx.Model(&TrackPlayRecord{}).Where("id = ?", recordID).Updates(fields).Error
		},
	)
}

// FindUniqueAuthoritativeTrackByAlbumAndTrackTx 跨歌手名在已深度归因专辑（sync_status=3）中反查唯一曲目，
// 用于自动发现 Apple Music 等播放器本地化译名/罗马字导致的艺术家别名候选。
func FindUniqueAuthoritativeTrackByAlbumAndTrackTx(
	tx *gorm.DB, album, track string, trackNumber, discNumber int8,
) (*Track, error) {
	if tx == nil {
		return nil, nil
	}
	cleanAlbum := strings.TrimSpace(album)
	cleanTrack := strings.TrimSpace(track)
	if cleanAlbum == "" || cleanTrack == "" {
		return nil, nil
	}

	query := tx.Model(&Track{}).
		Select("track.*").
		Joins("JOIN track_album ta ON ta.track_id = track.id").
		Joins("JOIN album a ON a.id = ta.album_id").
		Where("a.sync_status = ? AND a.name = ? AND track.track = ?", 3, cleanAlbum, cleanTrack)

	normTrackNo, normDiscNo := normalizeTrackAlbumPosition(trackNumber, discNumber)
	if normTrackNo > 0 {
		query = query.Where("ta.track_number = ? AND ta.disc_number = ?", normTrackNo, normDiscNo)
	}

	var candidates []Track
	if err := query.Limit(2).Find(&candidates).Error; err != nil {
		return nil, err
	}
	if len(candidates) != 1 {
		return nil, nil
	}
	return &candidates[0], nil
}

func getTrackPlayRecordByIDTx(tx *gorm.DB, recordID int64) (*TrackPlayRecord, error) {
	var record TrackPlayRecord
	if err := tx.Where("id = ?", recordID).First(&record).Error; err != nil {
		return nil, err
	}
	return &record, nil
}

func findLatestResolvedTrackByIdentityAndSourceTx(
	tx *gorm.DB, artist, album, albumSubtitle, track, source string, trackNumber, discNumber int8,
) (*Track, common.TrackMetadataConfidence, error) {
	source = strings.TrimSpace(source)
	if source == "" {
		return nil, 0, gorm.ErrRecordNotFound
	}

	query := tx.Model(&TrackPlayRecord{}).
		Where("artist = ? AND album = ? AND track = ?", artist, album, track).
		Where("COALESCE(album_subtitle, '') = ?", normalizeTrackStorageText(albumSubtitle)).
		Where("source = ?", source).
		Where("resolution_status = ? AND resolved_track_id > 0", TrackPlayRecordResolutionResolved).
		Where("library_applied = ?", true)

	trackNumber, discNumber = normalizeTrackAlbumPosition(trackNumber, discNumber)
	if trackNumber > 0 {
		query = query.Where("track_number = ? AND disc_number = ?", trackNumber, discNumber)
	}

	var row struct {
		ResolvedTrackID      int64 `gorm:"column:resolved_track_id"`
		ResolutionConfidence int8  `gorm:"column:resolution_confidence"`
	}
	if err := query.Order("play_time DESC, id DESC").Limit(1).Scan(&row).Error; err != nil {
		return nil, 0, err
	}
	if row.ResolvedTrackID <= 0 {
		return nil, 0, gorm.ErrRecordNotFound
	}

	trackObj, err := GetTrackByIDTx(tx, row.ResolvedTrackID)
	if err != nil {
		return nil, 0, err
	}
	return trackObj, common.TrackMetadataConfidence(row.ResolutionConfidence), nil
}

// FindLatestResolvedTrackIDByIdentityTx 优先复用播放归因结果，降低收藏写入的误归因风险。
func FindLatestResolvedTrackIDByIdentityTx(
	tx *gorm.DB, artist, album, albumSubtitle, track string, trackNumber, discNumber int8,
) (int64, int8, error) {
	query := tx.Model(&TrackPlayRecord{}).
		Where("artist = ? AND album = ? AND track = ?", artist, album, track).
		Where("COALESCE(album_subtitle, '') = ?", normalizeTrackStorageText(albumSubtitle)).
		Where("resolution_status = ? AND resolved_track_id > 0", TrackPlayRecordResolutionResolved)

	trackNumber, discNumber = normalizeTrackAlbumPosition(trackNumber, discNumber)
	if trackNumber > 0 {
		query = query.Where("track_number = ? AND disc_number = ?", trackNumber, discNumber)
	}

	var row struct {
		ResolvedTrackID      int64 `gorm:"column:resolved_track_id"`
		ResolutionConfidence int8  `gorm:"column:resolution_confidence"`
	}
	err := query.Order("play_time DESC, id DESC").Limit(1).Scan(&row).Error
	if err != nil {
		return 0, 0, err
	}
	if row.ResolvedTrackID <= 0 {
		return 0, 0, gorm.ErrRecordNotFound
	}
	return row.ResolvedTrackID, row.ResolutionConfidence, nil
}

func buildIncrementTrackPlayCountParamsFromRecord(
	ctx context.Context, record *TrackPlayRecord, metadata TrackMetadata,
) IncrementTrackPlayCountParams {
	if metadata.AlbumSubtitle == "" && record != nil {
		metadata.AlbumSubtitle = record.AlbumSubtitle
	}
	return IncrementTrackPlayCountParams{
		Ctx:           ctx,
		Artist:        record.Artist,
		Album:         record.Album,
		Track:         record.Track,
		TrackMetadata: metadata,
	}
}

func buildTrackPlayRecordResolvedFields(
	tx *gorm.DB,
	record *TrackPlayRecord,
	resolvedTrack *Track,
	albumID int64,
) map[string]interface{} {
	/*
		INSERT INTO multimedia.track_play_records (id, artist, album_artist, track, album, duration, play_time, scrobbled, music_brainz_id, track_number, disc_number, source, cover_art_path, trace_id, root_span_id, trace_sampled, resolved_track_id, resolution_status, resolution_confidence, library_applied, created_at, updated_at, album_id) VALUES (6695, '万能青年旅店', '万能青年旅店', '十万嬉皮', '万能青年旅店', 284, '2026-04-03 12:34:05', 1, '24308649-8842-41e4-b515-c503d0d2932a', 7, 1, 'Apple Music', '/album/v1/originals/d82d06648b8f5f17547ef07d4f286081d53818e7', 'a6f19f00299498144d48c1364f79684f', '3d81ea6868795264', 1, 2795, 'resolved', 4, 1, '2026-04-03 12:36:41', '2026-04-03 12:36:42', 47);

	*/

	fields := map[string]interface{}{}
	albumCoverArtPath, _ := getAlbumCoverArtPathByIDTx(tx, albumID)
	if record != nil {
		if coverArtPath := normalizeTrackPlayRecordCoverArtPath(
			record.CoverArtPath, albumCoverArtPath,
		); coverArtPath != "" {
			fields["cover_art_path"] = coverArtPath
		}
	}
	if _, ok := fields["cover_art_path"]; !ok && albumCoverArtPath != "" {
		fields["cover_art_path"] = albumCoverArtPath
	}
	if resolvedTrack == nil {
		return fields
	}

	fields["resolved_track_id"] = resolvedTrack.ID
	if resolvedTrack.MusicBrainzID != "" {
		fields["music_brainz_id"] = resolvedTrack.MusicBrainzID
	}
	if record != nil {
		if record.TrackNumber <= 0 && resolvedTrack.TrackNumber > 0 {
			fields["track_number"] = resolvedTrack.TrackNumber
		}
		if record.DiscNumber <= 0 && resolvedTrack.DiscNumber > 0 {
			fields["disc_number"] = resolvedTrack.DiscNumber
		}
	}
	fields["album_id"] = albumID
	if albumID > 0 {
		if albumObj, err := GetAlbumTx(tx, albumID); err == nil && albumObj != nil {
			fields["album_subtitle"] = albumObj.NameSubtitle
			if record != nil && strings.TrimSpace(record.Genre) == "" && albumObj.Genre != "" {
				fields["genre"] = NormalizeGenre(tx, albumObj.Genre)
			}
			if albumObj.ReleaseType != "" {
				fields["release_type"] = albumObj.ReleaseType
			} else if record != nil && strings.TrimSpace(record.ReleaseType) != "" {
				fields["release_type"] = record.ReleaseType
				_ = tx.Model(&Album{}).Where("id = ?", albumID).Update("release_type", record.ReleaseType).Error
			} else {
				fields["release_type"] = "album"
				_ = tx.Model(&Album{}).Where("id = ?", albumID).Update("release_type", "album").Error
			}
		}
	}

	if record != nil && strings.TrimSpace(record.Genre) == "" && resolvedTrack.Genre != "" {
		fields["genre"] = NormalizeGenre(tx, resolvedTrack.Genre)
	}
	if _, ok := fields["release_type"]; !ok && record != nil && strings.TrimSpace(record.ReleaseType) != "" {
		fields["release_type"] = record.ReleaseType
	}

	if _, ok := fields["cover_art_path"]; !ok && albumCoverArtPath != "" {
		fields["cover_art_path"] = albumCoverArtPath
	}
	return fields
}

func normalizeTrackPlayRecordCoverArtPath(recordPath, albumPath string) string {
	recordPath = strings.TrimSpace(recordPath)
	albumPath = strings.TrimSpace(albumPath)
	if recordPath == "" {
		return albumPath
	}
	if strings.HasPrefix(recordPath, "/api/artwork/") {
		return albumPath
	}
	return recordPath
}

func getAlbumCoverArtPathByIDTx(tx *gorm.DB, albumID int64) (string, error) {
	if tx == nil || albumID <= 0 {
		return "", nil
	}

	var album Album
	if err := tx.First(&album, albumID).Error; err != nil {
		return "", err
	}
	return BuildTrackPlayRecordArtworkPath(album.CoverArtURL, album.CoverArtObjectKey), nil
}

func recentPlayRecordCoverArtPathExpr(tableAlias string) string {
	albumByIDExpr := buildAlbumCoverArtPathExpr("aa")
	albumByArtistExpr := buildAlbumCoverArtPathExpr("ab")

	return "COALESCE(NULLIF(" + tableAlias + ".cover_art_path, ''), " + albumByIDExpr + ", " + albumByArtistExpr + ") AS cover_art_path"
}

func buildAlbumCoverArtPathExpr(alias string) string {
	objectStoragePrefix, hasObjectStoragePrefix := buildTrackPlayRecordObjectStorageCDNPrefix()
	sqlPrefix := strings.TrimRight(objectStoragePrefix, "/") + "/"
	if isMySQL(GetDB()) {
		if hasObjectStoragePrefix {
			return "COALESCE(NULLIF(" + alias + ".cover_art_url, ''), CASE WHEN " + alias + ".cover_art_object_key IS NOT NULL AND " + alias + ".cover_art_object_key <> '' THEN CONCAT(" + sqlStringLiteral(sqlPrefix) + ", " + alias + ".cover_art_object_key) ELSE NULL END)"
		}
		return "NULLIF(" + alias + ".cover_art_url, '')"
	}
	if hasObjectStoragePrefix {
		return "COALESCE(NULLIF(" + alias + ".cover_art_url, ''), CASE WHEN " + alias + ".cover_art_object_key IS NOT NULL AND " + alias + ".cover_art_object_key <> '' THEN " + sqlStringLiteral(sqlPrefix) + " || " + alias + ".cover_art_object_key ELSE NULL END)"
	}
	return "NULLIF(" + alias + ".cover_art_url, '')"
}

func sqlStringLiteral(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

func recentPlayRecordsQuery(ctx context.Context) *gorm.DB {
	db := GetDB().WithContext(ctx)
	return db.Table("track_play_records AS tpr").
		Select("tpr.*, " + recentPlayRecordCoverArtPathExpr("tpr")).
		Joins(
			"LEFT JOIN album AS aa ON aa.id = tpr.album_id AND tpr.album_id > 0",
		).
		Joins(
			"LEFT JOIN (" +
				"SELECT artist, name, COALESCE(name_subtitle, '') AS name_subtitle, MIN(id) AS id FROM album GROUP BY artist, name, COALESCE(name_subtitle, '')" +
				") AS ac ON ac.artist = tpr.artist AND ac.name = tpr.album AND COALESCE(ac.name_subtitle, '') = COALESCE(tpr.album_subtitle, '')",
		).
		Joins("LEFT JOIN album AS ab ON ab.id = ac.id")
}

// resolveCanonicalAlbumForRecordTx 在事务内优先通过 album_alias 缓存或 DB 解析权威专辑名与 album_id；
// 仅用于归因匹配与资料库落账，绝不改写 track_play_records.album 原始快照。
func resolveCanonicalAlbumForRecordTx(tx *gorm.DB, record *TrackPlayRecord) (string, int64) {
	if record == nil {
		return "", 0
	}
	rawAlbum := record.Album
	owner := preferredPlaybackAlbumArtist(record.Artist, record.AlbumArtist)
	if owner == "" || strings.TrimSpace(rawAlbum) == "" {
		return rawAlbum, 0
	}
	var aliasAlbumID int64
	var canonicalTitle string
	if res, ok := common.ResolveAlbumAlias(owner, rawAlbum); ok && res.AlbumID > 0 {
		aliasAlbumID = res.AlbumID
		canonicalTitle = strings.TrimSpace(res.CanonicalTitle)
	} else if aliasRow, err := FindConfirmedAlbumAliasTx(
		tx, owner, rawAlbum,
	); err == nil && aliasRow != nil && aliasRow.AlbumID > 0 {
		aliasAlbumID = aliasRow.AlbumID
		canonicalTitle = strings.TrimSpace(aliasRow.CanonicalTitle)
	}
	if aliasAlbumID <= 0 {
		return rawAlbum, 0
	}
	var dbAlbum struct {
		Name string `gorm:"column:name"`
	}
	if err := tx.Table("album").Select("name").Where(
		"id = ?", aliasAlbumID,
	).First(&dbAlbum).Error; err == nil && strings.TrimSpace(dbAlbum.Name) != "" {
		return strings.TrimSpace(dbAlbum.Name), aliasAlbumID
	}
	if canonicalTitle != "" {
		return canonicalTitle, aliasAlbumID
	}
	return rawAlbum, aliasAlbumID
}

// ProcessTrackPlayRecord 统一处理播放流水的资料库写入和归因回填。
func ProcessTrackPlayRecord(ctx context.Context, recordID int64, metadata TrackMetadata) error {
	if recordID <= 0 {
		return nil
	}
	return InTx(
		ctx, func(tx *gorm.DB) error {
			record, err := getTrackPlayRecordByIDTx(tx, recordID)
			if err != nil {
				return err
			}
			canonicalAlbum, aliasAlbumID := resolveCanonicalAlbumForRecordTx(tx, record)
			// 若流水已入库，或此前已完成曲目归因（仅缺专辑绑定），禁止重复调用 applyTrackPlayMutationTx 累加 track.play_count。
			var mutation trackPlayMutationResult
			if !record.LibraryApplied && record.ResolvedTrackID == 0 {
				var mutErr error
				mutationParams := buildIncrementTrackPlayCountParamsFromRecord(ctx, record, metadata)
				mutationParams.Album = canonicalAlbum
				mutation, mutErr = applyTrackPlayMutationTx(tx, mutationParams)
				if mutErr != nil {
					return mutErr
				}
			}
			// 更新PlayRecord（保留 record.Album 原报快照，不写回 fields["album"]）
			resolvedTrack, status, confidence, err := resolveTrackForPlayRecord(
				tx, record.Artist, canonicalAlbum, record.Track, metadata,
			)
			if err != nil {
				return err
			}

			fields := map[string]any{
				"resolution_status":     status,
				"resolution_confidence": confidence,
			}
			if resolvedTrack != nil {
				// 只是闭环了喜欢的数据 回填了播放数据的
				if err := ResolvePendingTrackFavoriteEventsByTrackTx(tx, resolvedTrack, confidence); err != nil {
					return err
				}
				albumID := mutation.AlbumID
				if albumID <= 0 {
					albumID = getAlbumIDByTrackInfoTx(
						tx,
						resolvedTrack.Artist,
						resolvedTrack.Album,
						resolvedTrack.AlbumSubtitle,
						resolvedTrack.Track,
						resolvedTrack.TrackNumber,
						resolvedTrack.DiscNumber,
					)
				}
				if albumID <= 0 && aliasAlbumID > 0 {
					albumID = aliasAlbumID
				}
				// 字符串身份未命中时（如 track.album 与 album.name 简繁或历史改名不一致），
				// 若该曲目在 track_album 中仅关联唯一一张专辑，直接取其 album_id，避免永久卡在未入库。
				if albumID <= 0 {
					albumID = getUniqueAlbumIDByTrackIDTx(tx, resolvedTrack.ID)
				}
				for key, value := range buildTrackPlayRecordResolvedFields(tx, record, resolvedTrack, albumID) {
					fields[key] = value
				}
				if !record.LibraryApplied && albumID > 0 && (mutation.Applied || record.ResolvedTrackID > 0) {
					fields["library_applied"] = true
					if err := IncrementAlbumPlayCountTx(tx, albumID); err != nil {
						return err
					}
				}
			}
			return tx.Model(&TrackPlayRecord{}).Where("id = ?", recordID).Updates(fields).Error
		},
	)
}

func inferReplayTrackMetadata(record *TrackPlayRecord) TrackMetadata {
	metadata := TrackMetadata{
		AlbumArtist:   record.AlbumArtist,
		AlbumSubtitle: record.AlbumSubtitle,
		TrackNumber:   record.TrackNumber,
		DiscNumber:    record.DiscNumber,
		Duration:      record.Duration,
		MusicBrainzID: record.MusicBrainzID,
		Source:        record.Source,
		PlayerType:    record.Source,
		Genre:         NormalizeGenre(nil, record.Genre),
		Confidence:    common.TrackMetadataConfidenceLow,
	}

	switch strings.TrimSpace(record.Source) {
	case string(common.PlayerAudirvana):
		metadata.Confidence = common.TrackMetadataConfidenceHigh
	case string(common.PlayerAppleMusic):
		if record.TrackNumber > 0 && record.Duration > 0 {
			metadata.Confidence = common.TrackMetadataConfidenceMedium
		}
	case string(common.PlayerRoon):
		if record.TrackNumber > 0 && record.Duration > 0 {
			metadata.Confidence = common.TrackMetadataConfidenceMedium
		}
	default:
		if record.TrackNumber > 0 && record.Duration > 0 {
			metadata.Confidence = common.TrackMetadataConfidenceMedium
		}
	}

	if record.MusicBrainzID != "" {
		metadata.Confidence = common.TrackMetadataConfidenceHigh
	}

	return metadata
}

// GetReplayableTrackPlayRecords 获取待补归因或待应用到资料库的播放流水。
func GetReplayableTrackPlayRecords(
	ctx context.Context,
	limit int,
	source string,
	recordIDs []int64,
	playedFrom, playedTo time.Time,
	onlyUnapplied, onlyUnresolved bool,
) ([]*TrackPlayRecord, error) {
	var records []*TrackPlayRecord
	db := GetDB().WithContext(ctx).Model(&TrackPlayRecord{})

	if source != "" {
		db = db.Where("source = ?", source)
	}
	if len(recordIDs) > 0 {
		db = db.Where("id IN ?", recordIDs)
	}
	if !playedFrom.IsZero() {
		db = db.Where("play_time >= ?", playedFrom)
	}
	if !playedTo.IsZero() {
		db = db.Where("play_time <= ?", playedTo)
	}

	switch {
	case onlyUnapplied && onlyUnresolved:
		db = db.Where(
			"library_applied = ? OR resolution_status IN ?", false, []string{
				TrackPlayRecordResolutionPending,
				TrackPlayRecordResolutionUnresolved,
			},
		)
	case onlyUnapplied:
		db = db.Where("library_applied = ?", false)
	case onlyUnresolved:
		db = db.Where(
			"resolution_status IN ?", []string{
				TrackPlayRecordResolutionPending,
				TrackPlayRecordResolutionUnresolved,
			},
		)
	default:
		// 默认只处理尚未应用到资料库的新流程记录，避免已封板的历史流水继续进入 replay 队列。
		db = db.Where("library_applied = ?", false)
	}

	if limit > 0 {
		db = db.Limit(limit)
	}

	err := db.Order("play_time ASC, id ASC").Find(&records).Error
	if err != nil {
		return nil, err
	}
	return records, nil
}

// ReplayTrackPlayRecords 批量重放播放流水，用于后台补归因和资料库补写。
func ReplayTrackPlayRecords(params ReplayTrackPlayRecordsParams) (*ReplayTrackPlayRecordsReport, error) {
	ctx := params.Ctx
	if ctx == nil {
		ctx = context.Background()
	}
	// 获取待补归因或待应用到资料库的播放流水。
	records, err := GetReplayableTrackPlayRecords(
		ctx,
		params.Limit,
		params.Source,
		params.RecordIDs,
		params.PlayedFrom,
		params.PlayedTo,
		params.OnlyUnapplied,
		params.OnlyUnresolved,
	)
	if err != nil {
		return nil, err
	}

	report := &ReplayTrackPlayRecordsReport{
		Results: make([]*ReplayTrackPlayRecordResult, 0, len(records)),
	}

	for _, record := range records {
		result := &ReplayTrackPlayRecordResult{
			ID: record.ID, Artist: record.Artist, Album: record.Album, Track: record.Track, Source: record.Source,
		}
		if err := replayTrackPlayRecord(ctx, record.ID, params.DryRun, result); err != nil {
			return nil, err
		}

		report.Results = append(report.Results, result)
	}

	return report, nil
}

// ApplyTrackPlayRecordToResolvedTrackTx 将指定播放流水显式绑定到目标曲目，并同步资料库应用状态。
func ApplyTrackPlayRecordToResolvedTrackTx(
	tx *gorm.DB, recordID, trackID int64, confidence common.TrackMetadataConfidence,
) (bool, error) {
	if tx == nil || recordID <= 0 || trackID <= 0 {
		return false, nil
	}

	record, err := getTrackPlayRecordByIDTx(tx, recordID)
	if err != nil {
		return false, err
	}
	trackObj, err := GetTrackByIDTx(tx, trackID)
	if err != nil {
		return false, err
	}

	albumID := getAlbumIDByTrackInfoTx(
		tx,
		trackObj.Artist,
		trackObj.Album,
		trackObj.AlbumSubtitle,
		trackObj.Track,
		trackObj.TrackNumber,
		trackObj.DiscNumber,
	)
	if albumID <= 0 {
		return false, gorm.ErrRecordNotFound
	}

	appliedNow := false
	if !record.LibraryApplied {
		// 与 ProcessTrackPlayRecord 对齐：若流水此前已完成曲目归因（ResolvedTrackID > 0），
		// 说明播放发生时已累加过 track.play_count，此次仅补专辑绑定，严禁重复累加导致曲目与专辑播放数翻倍。
		if record.ResolvedTrackID == 0 {
			if err := incrementExistingTrackPlayCountTx(tx, trackID); err != nil {
				return false, err
			}
		}
		if albumID > 0 {
			if err := IncrementAlbumPlayCountTx(tx, albumID); err != nil {
				return false, err
			}
		}
		appliedNow = true
	}

	fields := map[string]interface{}{
		"resolution_status":     TrackPlayRecordResolutionResolved,
		"resolution_confidence": confidence,
		"library_applied":       true,
	}
	for key, value := range buildTrackPlayRecordResolvedFields(tx, record, trackObj, albumID) {
		fields[key] = value
	}
	if err := tx.Model(&TrackPlayRecord{}).Where("id = ?", recordID).Updates(fields).Error; err != nil {
		return false, err
	}
	return appliedNow, nil
}

// GetTrackPlayRecordByID 根据主键获取播放流水。
func GetTrackPlayRecordByID(ctx context.Context, recordID int64) (*TrackPlayRecord, error) {
	return getTrackPlayRecordByIDTx(GetDB().WithContext(ctx), recordID)
}

// getAlbumIDByTrackInfo 通过 Track -> TrackAlbum 关联获取 AlbumID
func getAlbumIDByTrackInfo(
	ctx context.Context, artist, album, albumSubtitle, track string, trackNumber, discNumber int8,
) int64 {
	return getAlbumIDByTrackInfoTx(
		GetDB().WithContext(ctx), artist, album, albumSubtitle, track, trackNumber, discNumber,
	)
}

func getAlbumIDByTrackInfoTx(
	tx *gorm.DB, artist, album, albumSubtitle, track string, trackNumber, discNumber int8,
) int64 {
	trackObj, err := findTrackByIdentityWithOptions(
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
	if err != nil {
		return 0
	}

	trackAlbum, err := GetTrackAlbumByTrackAndAlbumIdentityTx(
		tx,
		trackObj.ID,
		artist,
		album,
		albumSubtitle,
		trackNumber,
		discNumber,
	)
	if err != nil {
		return 0
	}
	return trackAlbum.AlbumID
}

// getUniqueAlbumIDByTrackIDTx 在 track_album 中查询指定曲目唯一关联的 album_id。
// 仅当该曲目恰好只绑定 1 张有效专辑时返回，多张或 0 张均返回 0 以避免误归因。
func getUniqueAlbumIDByTrackIDTx(tx *gorm.DB, trackID int64) int64 {
	if tx == nil || trackID <= 0 {
		return 0
	}
	var albumIDs []int64
	if err := tx.Model(&TrackAlbum{}).
		Where("track_id = ? AND album_id > 0", trackID).
		Distinct("album_id").
		Limit(2).
		Pluck("album_id", &albumIDs).Error; err != nil {
		return 0
	}
	if len(albumIDs) != 1 {
		return 0
	}
	return albumIDs[0]
}

func UpdateScrobbledStatus(ctx context.Context, id int64, scrobbled bool) error {
	return GetDB().WithContext(ctx).Model(&TrackPlayRecord{}).Where("id = ?", id).Update("scrobbled", scrobbled).Error
}

func GetUnscrobbledRecords(ctx context.Context, limit int) ([]*TrackPlayRecord, error) {
	var trackPlayRecords []*TrackPlayRecord
	err := GetDB().WithContext(ctx).Where(
		"scrobbled = ?", false,
	).Order("play_time ASC").Limit(limit).Find(&trackPlayRecords).Error
	if err != nil {
		return nil, err
	}
	return trackPlayRecords, nil
}

// hydrateResolvedTrackNames 批量回填播放流水对应的曲库规范曲名/艺人，
// replaceDisplay 为 true 时直接覆盖展示字段（用于客户端最近播放），为 false 时仅填充 resolved_* 字段（保留 Admin 原报审计值）。
func hydrateResolvedTrackNames(ctx context.Context, records []*TrackPlayRecord, replaceDisplay bool) {
	if len(records) == 0 {
		return
	}
	db := GetDB()
	if db == nil {
		return
	}
	seen := make(map[int64]struct{}, len(records))
	ids := make([]int64, 0, len(records))
	for _, r := range records {
		if r == nil || r.ResolvedTrackID <= 0 {
			continue
		}
		if _, ok := seen[r.ResolvedTrackID]; ok {
			continue
		}
		seen[r.ResolvedTrackID] = struct{}{}
		ids = append(ids, r.ResolvedTrackID)
	}
	if len(ids) == 0 {
		return
	}

	var rows []struct {
		ID     int64  `gorm:"column:id"`
		Artist string `gorm:"column:artist"`
		Track  string `gorm:"column:track"`
	}
	if err := db.WithContext(ctx).Table("track").Select("id, artist, track").Where(
		"id IN ?", ids,
	).Find(&rows).Error; err != nil {
		return
	}
	byID := make(map[int64]struct{ Artist, Track string }, len(rows))
	for _, row := range rows {
		byID[row.ID] = struct{ Artist, Track string }{Artist: row.Artist, Track: row.Track}
	}
	for _, r := range records {
		if r == nil || r.ResolvedTrackID <= 0 {
			continue
		}
		canonical, ok := byID[r.ResolvedTrackID]
		if !ok {
			continue
		}
		r.ResolvedTrack = canonical.Track
		r.ResolvedArtist = canonical.Artist
		if replaceDisplay {
			if strings.TrimSpace(canonical.Track) != "" {
				r.Track = canonical.Track
			}
			if strings.TrimSpace(canonical.Artist) != "" {
				r.Artist = canonical.Artist
			}
		}
	}

	// 同步批量装配已归因专辑的规范专辑名（不修改流水落库的原始 album 字段）
	albumSeen := make(map[int64]struct{}, len(records))
	albumIDs := make([]int64, 0, len(records))
	for _, r := range records {
		if r == nil || r.AlbumID <= 0 {
			continue
		}
		if _, ok := albumSeen[r.AlbumID]; ok {
			continue
		}
		albumSeen[r.AlbumID] = struct{}{}
		albumIDs = append(albumIDs, r.AlbumID)
	}
	if len(albumIDs) == 0 {
		return
	}
	var albumRows []struct {
		ID   int64  `gorm:"column:id"`
		Name string `gorm:"column:name"`
	}
	if err := db.WithContext(ctx).Table("album").Select("id, name").Where(
		"id IN ?", albumIDs,
	).Find(&albumRows).Error; err != nil {
		return
	}
	albumByID := make(map[int64]string, len(albumRows))
	for _, row := range albumRows {
		albumByID[row.ID] = row.Name
	}
	for _, r := range records {
		if r == nil || r.AlbumID <= 0 {
			continue
		}
		name, ok := albumByID[r.AlbumID]
		if !ok || strings.TrimSpace(name) == "" {
			continue
		}
		r.ResolvedAlbum = name
		if replaceDisplay {
			r.Album = name
		}
	}
}

// hydrateRecentPlayRecordCoverArt 仅对缺失 cover_art_path 的记录按 album_id 批量补齐封面，
// 避免在分页前对 track_play_records 做全表派生表 JOIN + filesort。
func hydrateRecentPlayRecordCoverArt(ctx context.Context, records []*TrackPlayRecord) {
	if len(records) == 0 {
		return
	}
	db := GetDB()
	if db == nil {
		return
	}
	albumIDSet := make(map[int64]struct{})
	albumIDs := make([]int64, 0)
	missingIdentity := make([]*TrackPlayRecord, 0)
	for _, r := range records {
		if r == nil || strings.TrimSpace(r.CoverArtPath) != "" {
			continue
		}
		if r.AlbumID > 0 {
			if _, ok := albumIDSet[r.AlbumID]; !ok {
				albumIDSet[r.AlbumID] = struct{}{}
				albumIDs = append(albumIDs, r.AlbumID)
			}
			continue
		}
		missingIdentity = append(missingIdentity, r)
	}

	if len(albumIDs) > 0 {
		var albums []struct {
			ID                int64  `gorm:"column:id"`
			CoverArtURL       string `gorm:"column:cover_art_url"`
			CoverArtObjectKey string `gorm:"column:cover_art_object_key"`
		}
		if err := db.WithContext(ctx).Table("album").
			Select("id, cover_art_url, cover_art_object_key").
			Where("id IN ?", albumIDs).
			Find(&albums).Error; err == nil {
			coverByID := make(map[int64]string, len(albums))
			for _, a := range albums {
				if path := BuildTrackPlayRecordArtworkPath(a.CoverArtURL, a.CoverArtObjectKey); path != "" {
					coverByID[a.ID] = path
				}
			}
			for _, r := range records {
				if r != nil && strings.TrimSpace(r.CoverArtPath) == "" && r.AlbumID > 0 {
					if path, ok := coverByID[r.AlbumID]; ok {
						r.CoverArtPath = path
					}
				}
			}
		}
	}

	// 对 album_id=0 的极少数未归因记录按 (artist, album, album_subtitle) 兜底补封面。
	if len(missingIdentity) > 0 {
		type key struct{ artist, album, subtitle string }
		seen := make(map[key]struct{}, len(missingIdentity))
		albumNames := make([]string, 0, len(missingIdentity))
		for _, r := range missingIdentity {
			k := key{r.Artist, r.Album, r.AlbumSubtitle}
			if _, ok := seen[k]; ok {
				continue
			}
			seen[k] = struct{}{}
			albumNames = append(albumNames, r.Album)
		}
		var albums []struct {
			ID                int64  `gorm:"column:id"`
			Artist            string `gorm:"column:artist"`
			Name              string `gorm:"column:name"`
			NameSubtitle      string `gorm:"column:name_subtitle"`
			CoverArtURL       string `gorm:"column:cover_art_url"`
			CoverArtObjectKey string `gorm:"column:cover_art_object_key"`
		}
		if err := db.WithContext(ctx).Table("album").
			Select("id, artist, name, name_subtitle, cover_art_url, cover_art_object_key").
			Where("name IN ?", albumNames).
			Order("id ASC").
			Find(&albums).Error; err == nil {
			coverByKey := make(map[key]string, len(albums))
			for _, a := range albums {
				k := key{a.Artist, a.Name, a.NameSubtitle}
				if _, exists := coverByKey[k]; exists {
					continue
				}
				if path := BuildTrackPlayRecordArtworkPath(a.CoverArtURL, a.CoverArtObjectKey); path != "" {
					coverByKey[k] = path
				}
			}
			for _, r := range missingIdentity {
				if strings.TrimSpace(r.CoverArtPath) != "" {
					continue
				}
				if path, ok := coverByKey[key{r.Artist, r.Album, r.AlbumSubtitle}]; ok {
					r.CoverArtPath = path
				}
			}
		}
	}
}

// GetRecentPlayRecords 获取最近播放的记录（单表走 idx_play_time_id 索引，再批量补封面与规范曲名）
func GetRecentPlayRecords(ctx context.Context, limit int) ([]*TrackPlayRecord, error) {
	var records []*TrackPlayRecord
	err := GetDB().WithContext(ctx).Model(&TrackPlayRecord{}).
		Order("play_time DESC, id DESC").
		Limit(limit).
		Find(&records).Error
	if err != nil {
		return nil, err
	}
	hydrateRecentPlayRecordCoverArt(ctx, records)
	hydrateResolvedTrackNames(ctx, records, true)
	return records, nil
}

// GetRecentPlayRecordsByDays 获取指定天数内的播放记录（直接按 play_time 范围走索引，避免 DATE_FORMAT 失效）
func GetRecentPlayRecordsByDays(ctx context.Context, days int) (map[string][]*TrackPlayRecord, error) {
	var records []*TrackPlayRecord
	now := time.Now()
	startTime := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -days+1)

	err := GetDB().WithContext(ctx).Model(&TrackPlayRecord{}).
		Where("play_time >= ?", startTime).
		Order("play_time DESC, id DESC").
		Find(&records).Error
	if err != nil {
		return nil, err
	}
	hydrateRecentPlayRecordCoverArt(ctx, records)
	result := make(map[string][]*TrackPlayRecord, len(records))
	for _, data := range records {
		format := data.PlayTime.Format("2006-01-02")
		if _, ok := result[format]; !ok {
			result[format] = make([]*TrackPlayRecord, 0)
		}
		result[format] = append(result[format], data)
	}
	return result, nil
}

// GetUnscrobbledRecordsWithPagination 分页获取未同步到Last.fm的播放记录
func GetUnscrobbledRecordsWithPagination(ctx context.Context, limit, offset int) ([]*TrackPlayRecord, error) {
	var trackPlayRecords []*TrackPlayRecord
	err := GetDB().WithContext(ctx).Where(
		"scrobbled = ?", false,
	).Order("play_time ASC").Limit(limit).Offset(offset).Find(&trackPlayRecords).Error
	if err != nil {
		return nil, err
	}
	return trackPlayRecords, nil
}

// GetUnscrobbledRecordsCount 获取未同步到Last.fm的播放记录总数
func GetUnscrobbledRecordsCount(ctx context.Context) (int64, error) {
	var count int64
	err := GetDB().WithContext(ctx).Model(&TrackPlayRecord{}).Where("scrobbled = ?", false).Count(&count).Error
	if err != nil {
		return 0, err
	}
	return count, nil
}

// BatchUpdateScrobbledStatus 批量更新播放记录的同步状态
func BatchUpdateScrobbledStatus(ctx context.Context, ids []int64, scrobbled bool) error {
	return GetDB().WithContext(ctx).Model(&TrackPlayRecord{}).Where("id IN ?", ids).Update("scrobbled", scrobbled).Error
}

// GetUnscrobbledRecordsByIds 通过ID列表获取未同步的播放记录
func GetUnscrobbledRecordsByIds(ctx context.Context, ids []int64) ([]*TrackPlayRecord, error) {
	// 获取指定ID的未同步记录
	var records []*TrackPlayRecord
	err := GetDB().WithContext(ctx).Where("id IN ? AND scrobbled = ?", ids, false).Find(&records).Error
	if err != nil {
		return nil, err
	}

	return records, nil
}

// GetPlayCountsBySource 获取按来源统计的播放次数（全历史）
func GetPlayCountsBySource(ctx context.Context) (map[string]int64, error) {
	return GetPlayCountsBySourceWithDays(ctx, 0)
}

// GetPlayCountsBySourceWithDays 按指定周期天数获取各播放渠道计数，days <= 0 表示全历史。
func GetPlayCountsBySourceWithDays(ctx context.Context, days int) (map[string]int64, error) {
	periodDays := normalizeOptionalPeriodDays(days)
	if periodDays == 0 {
		sourceCounts, err := GetPlayCountsBySourceFromStat(ctx)
		if err == nil && len(sourceCounts) > 0 {
			return sourceCounts, nil
		}
	}

	query := GetDB().WithContext(ctx).Model(&TrackPlayRecord{}).
		Where("TRIM(COALESCE(source, '')) <> ''")
	if periodDays > 0 {
		query = query.Where("play_time >= ?", dashboardPeriodStartTime(time.Now(), periodDays))
	}

	type sourceRow struct {
		Source string
		Count  int64
	}
	var rows []sourceRow
	if err := query.Select("source, COUNT(*) as count").Group("source").Find(&rows).Error; err != nil {
		return nil, err
	}

	sourceCounts := make(map[string]int64, len(rows))
	for _, row := range rows {
		if row.Source == "" {
			continue
		}
		sourceCounts[row.Source] = row.Count
	}
	return sourceCounts, nil
}

type TopAlbum struct {
	AlbumID           int64  `json:"album_id"`
	Album             string `json:"album"`
	AlbumSubtitle     string `json:"album_subtitle"`
	Artist            string `json:"artist"`
	ReleaseDate       string `json:"release_date"`
	PlayCount         int    `json:"play_count"`
	CoverArtURL       string `json:"cover_art_url"`
	CoverArtMime      string `json:"cover_art_mime"`
	CoverArtObjectKey string `json:"cover_art_object_key"`
}

type TopTrack struct {
	TrackID           int64  `json:"track_id"`
	Track             string `json:"track"`
	Album             string `json:"album"`
	Artist            string `json:"artist"`
	PlayCount         int    `json:"play_count"`
	Rank              int    `json:"rank"`
	CoverArtURL       string `json:"cover_art_url"`
	CoverArtMime      string `json:"cover_art_mime"`
	CoverArtObjectKey string `json:"cover_art_object_key"`
}

// GetTopAlbumsByPlayCount 获取按播放次数统计的热门专辑
func GetTopAlbumsByPlayCount(ctx context.Context, days int, limit int) ([]*TopAlbum, error) {
	if statRows, err := GetTopAlbumsByPlayCountFromStat(ctx, days, limit); err == nil && len(statRows) > 0 {
		return statRows, nil
	}

	type topAlbumRow struct {
		Album         string
		AlbumSubtitle string
		Artist        string
		PlayCount     int
	}
	var rows []topAlbumRow

	// 计算时间范围
	var startTime time.Time
	if days > 0 {
		startTime = time.Now().AddDate(0, 0, -days)
	}

	// 构建查询
	query := GetDB().WithContext(ctx).Model(&TrackPlayRecord{})

	// 如果指定了时间范围，则添加时间条件
	if days > 0 {
		query = query.Where("DATE_FORMAT(`play_time`, '%Y-%m-%d') > ?", startTime.Format("2006-01-02"))
	}

	err := query.Select("album, MIN(album_subtitle) as album_subtitle, MIN(artist) as artist, COUNT(album) as play_count").
		Group("album").
		Order("play_count DESC").
		Limit(limit).
		Find(&rows).Error

	if err != nil {
		return nil, err
	}

	result := make([]*TopAlbum, 0, len(rows))
	for _, row := range rows {
		var albumObj Album
		albumID := int64(0)
		if err := GetDB().WithContext(ctx).Where(
			"name = ? AND artist = ?", row.Album, row.Artist,
		).First(&albumObj).Error; err == nil {
			albumID = albumObj.ID
		}

		result = append(
			result, &TopAlbum{
				AlbumID:           albumID,
				Album:             row.Album,
				AlbumSubtitle:     row.AlbumSubtitle,
				Artist:            row.Artist,
				ReleaseDate:       albumObj.ReleaseDate,
				PlayCount:         row.PlayCount,
				CoverArtURL:       albumObj.CoverArtURL,
				CoverArtMime:      albumObj.CoverArtMime,
				CoverArtObjectKey: albumObj.CoverArtObjectKey,
			},
		)
	}

	return result, nil
}

// GetTopTracksByPlayCount 获取指定时间窗口内的热门曲目，并携带可复用的专辑封面信息。
func GetTopTracksByPlayCount(ctx context.Context, days int, limit int) ([]*TopTrack, error) {
	return GetTopTracksByPlayCountFromStat(ctx, days, limit)
}

// RepairAndReconcileTrackPlayRecordsReport 记录听歌流水修补统计。
type RepairAndReconcileTrackPlayRecordsReport struct {
	TotalProcessed      int64 `json:"total_processed"`
	RepairedTrackID     int64 `json:"repaired_track_id"`
	RepairedAlbumID     int64 `json:"repaired_album_id"`
	RepairedAlbum       int64 `json:"repaired_album"`
	RepairedGenre       int64 `json:"repaired_genre"`
	RepairedReleaseType int64 `json:"repaired_release_type"`
}

// RepairAndReconcileTrackPlayRecordsTx 自动分析并补全 track_play_records 中残缺的 genre, resolved_track_id, album_id, release_type 等核心字段。
func RepairAndReconcileTrackPlayRecordsTx(tx *gorm.DB) (*RepairAndReconcileTrackPlayRecordsReport, error) {
	if tx == nil {
		return nil, errors.New("tx is nil")
	}

	report := &RepairAndReconcileTrackPlayRecordsReport{}

	// 查找所有存在元数据残缺或专辑名仍含发行类型后缀的听歌流水
	var uncompletedRecords []*TrackPlayRecord
	err := tx.Model(&TrackPlayRecord{}).
		Where(
			"genre IS NULL OR genre = '' OR album_id IS NULL OR album_id = 0 OR resolved_track_id IS NULL OR resolved_track_id = 0 OR resolution_status != ? OR release_type IS NULL OR (release_type = '' AND album_id > 0) OR album LIKE '% - EP' OR album LIKE '% - Single' OR album LIKE '% - LP'",
			TrackPlayRecordResolutionResolved,
		).
		Find(&uncompletedRecords).Error
	if err != nil {
		return nil, err
	}

	report.TotalProcessed = int64(len(uncompletedRecords))
	if report.TotalProcessed == 0 {
		return report, nil
	}

	for _, rec := range uncompletedRecords {
		updates := map[string]interface{}{}

		// 剥离连字符发行后缀与规范化文本
		cleanAlbum, extractedReleaseType := common.ParseAlbumTitleAndReleaseType(rec.Album)
		artist := normalizeTrackStorageText(rec.Artist)
		album := normalizeTrackStorageText(cleanAlbum)
		trackName := normalizeTrackStorageText(rec.Track)
		subtitle := normalizeTrackStorageText(rec.AlbumSubtitle)

		resolvedTrackID := rec.ResolvedTrackID
		albumID := rec.AlbumID
		genre := NormalizeGenre(tx, rec.Genre)
		releaseType := rec.ReleaseType
		if extractedReleaseType != "" && (releaseType == "" || releaseType == "album") {
			releaseType = extractedReleaseType
		}

		// 1. Pass 1: 尝试通过同名已完备的其他流水记录继承
		if resolvedTrackID <= 0 || albumID <= 0 || genre == "" || releaseType == "" {
			var prototype TrackPlayRecord
			err := tx.Model(&TrackPlayRecord{}).
				Where(
					"artist = ? AND album = ? AND track = ? AND resolved_track_id > 0 AND album_id > 0 AND genre IS NOT NULL AND genre != ''",
					artist, album, trackName,
				).
				Order("play_time DESC, id DESC").
				First(&prototype).Error
			if err == nil {
				if resolvedTrackID <= 0 {
					resolvedTrackID = prototype.ResolvedTrackID
				}
				if albumID <= 0 {
					albumID = prototype.AlbumID
				}
				if genre == "" {
					genre = prototype.Genre
				}
				if subtitle == "" && prototype.AlbumSubtitle != "" {
					subtitle = prototype.AlbumSubtitle
				}
				if releaseType == "" && prototype.ReleaseType != "" {
					releaseType = prototype.ReleaseType
				}
			}
		}

		// 2. Pass 2: 匹配 Track 主表实体
		var trackObj *Track
		if resolvedTrackID <= 0 {
			t, err := findTrackByIdentityWithOptions(
				tx,
				TrackIdentity{
					Artist:        artist,
					Album:         album,
					AlbumSubtitle: subtitle,
					Track:         trackName,
					TrackNumber:   rec.TrackNumber,
					DiscNumber:    rec.DiscNumber,
				},
				trackIdentityResolveOptions{allowLooseNameFallback: true},
			)
			if err == nil && t != nil {
				trackObj = t
				resolvedTrackID = t.ID
			}
		} else if resolvedTrackID > 0 {
			t, err := GetTrackByIDTx(tx, resolvedTrackID)
			if err == nil {
				trackObj = t
			}
		}

		// 若匹配到 trackObj，提取与更新相关归因属性
		if trackObj != nil {
			if resolvedTrackID <= 0 {
				resolvedTrackID = trackObj.ID
			}
			if albumID <= 0 {
				albumID = getAlbumIDByTrackInfoTx(
					tx,
					trackObj.Artist,
					trackObj.Album,
					trackObj.AlbumSubtitle,
					trackObj.Track,
					trackObj.TrackNumber,
					trackObj.DiscNumber,
				)
			}
			if genre == "" && trackObj.Genre != "" {
				genre = NormalizeGenre(tx, trackObj.Genre)
			}
		}

		// 3. Pass 3: 匹配 Album 主表实体 (补全 album_id 与 genre, release_type)
		if albumID > 0 || albumID <= 0 {
			var albumObj Album
			var albumErr error
			if albumID > 0 {
				albumErr = tx.First(&albumObj, albumID).Error
			} else {
				albumErr = tx.Where("artist = ? AND name = ?", artist, album).
					Order("sync_status DESC, id ASC").
					First(&albumObj).Error
			}
			if albumErr == nil {
				if albumID <= 0 {
					albumID = albumObj.ID
				}
				if genre == "" && albumObj.Genre != "" {
					genre = NormalizeGenre(tx, albumObj.Genre)
				}
				if subtitle == "" && albumObj.NameSubtitle != "" {
					subtitle = albumObj.NameSubtitle
				}
				if releaseType == "" && albumObj.ReleaseType != "" {
					releaseType = albumObj.ReleaseType
				} else if releaseType != "" && albumObj.ReleaseType == "" {
					_ = tx.Model(&Album{}).Where("id = ?", albumObj.ID).Update("release_type", releaseType).Error
				} else if releaseType == "" && albumObj.ReleaseType == "" {
					releaseType = "album"
					_ = tx.Model(&Album{}).Where("id = ?", albumObj.ID).Update("release_type", "album").Error
				}
			}
		}

		// 4. Pass 4: 封面路径回填与终态推导
		if albumID > 0 {
			albumCoverPath, _ := getAlbumCoverArtPathByIDTx(tx, albumID)
			if coverPath := normalizeTrackPlayRecordCoverArtPath(rec.CoverArtPath, albumCoverPath); coverPath != "" {
				if coverPath != rec.CoverArtPath {
					updates["cover_art_path"] = coverPath
				}
			}
		}

		// 比对并收集需要更新的字段
		if resolvedTrackID > 0 && rec.ResolvedTrackID != resolvedTrackID {
			updates["resolved_track_id"] = resolvedTrackID
			updates["resolution_status"] = TrackPlayRecordResolutionResolved
			updates["resolution_confidence"] = common.TrackMetadataConfidenceHigh
			updates["library_applied"] = true
			report.RepairedTrackID++
		} else if resolvedTrackID > 0 && rec.ResolutionStatus != TrackPlayRecordResolutionResolved {
			updates["resolution_status"] = TrackPlayRecordResolutionResolved
			updates["library_applied"] = true
		}

		if albumID > 0 && rec.AlbumID != albumID {
			updates["album_id"] = albumID
			report.RepairedAlbumID++
		}

		if extractedReleaseType != "" && album != "" && rec.Album != album {
			updates["album"] = album
			report.RepairedAlbum++
		}

		if genre != "" && rec.Genre != genre {
			updates["genre"] = genre
			report.RepairedGenre++
		}

		if releaseType != "" && rec.ReleaseType != releaseType {
			updates["release_type"] = releaseType
			report.RepairedReleaseType++
		}

		if subtitle != "" && rec.AlbumSubtitle != subtitle {
			updates["album_subtitle"] = subtitle
		}

		if len(updates) > 0 {
			if err := tx.Model(&TrackPlayRecord{}).Where("id = ?", rec.ID).Updates(updates).Error; err != nil {
				return nil, err
			}
		}
	}

	return report, nil
}

// RepairAndReconcileTrackPlayRecords 在事务中执行听歌流水自动修复补全
func RepairAndReconcileTrackPlayRecords(ctx context.Context) (*RepairAndReconcileTrackPlayRecordsReport, error) {
	var report *RepairAndReconcileTrackPlayRecordsReport
	err := InTx(
		ctx, func(tx *gorm.DB) error {
			var err error
			report, err = RepairAndReconcileTrackPlayRecordsTx(tx)
			return err
		},
	)
	return report, err
}

// GetLatestCoverArtPathByAlbumID 查询已归因到指定专辑的最新有效流水封面路径，
// 供封面服务在不跨版本串图的前提下回收历史已上传对象存储封面。
func GetLatestCoverArtPathByAlbumID(ctx context.Context, albumID int64) (string, error) {
	db := GetDB()
	if albumID <= 0 || db == nil {
		return "", nil
	}

	var coverArtPath string
	err := db.WithContext(ctx).
		Model(&TrackPlayRecord{}).
		Select("cover_art_path").
		Where("album_id = ? AND cover_art_path IS NOT NULL AND TRIM(cover_art_path) <> ''", albumID).
		Order("play_time DESC, id DESC").
		Limit(1).
		Scan(&coverArtPath).Error
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(coverArtPath), nil
}

// AlbumListeningMonthBucket 描述单张专辑在某个月份的聆听次数。
type AlbumListeningMonthBucket struct {
	Month string `json:"month"` // 格式 YYYY-MM
	Count int    `json:"count"`
}

// AlbumListeningRecentPlay 描述单张专辑最近一次播放明细。
type AlbumListeningRecentPlay struct {
	ID       int64     `json:"id"`
	Track    string    `json:"track"`
	Artist   string    `json:"artist"`
	Source   string    `json:"source"`
	PlayTime time.Time `json:"play_time"`
	Duration int64     `json:"duration"`
}

// AlbumListeningStats 汇总单张专辑的播放时间维度分析数据，直接由 track_play_records 实时聚合。
type AlbumListeningStats struct {
	AlbumID              int64                       `json:"album_id"`
	TotalPlays           int                         `json:"total_plays"`
	TotalDurationSeconds int64                       `json:"total_duration_seconds"`
	FirstPlayedAt        *time.Time                  `json:"first_played_at,omitempty"`
	LastPlayedAt         *time.Time                  `json:"last_played_at,omitempty"`
	PeakMonth            string                      `json:"peak_month,omitempty"`
	PeakMonthCount       int                         `json:"peak_month_count"`
	MonthlyCounts        []AlbumListeningMonthBucket `json:"monthly_counts"`
	HourlyCounts         [24]int                     `json:"hourly_counts"`
	RecentPlays          []AlbumListeningRecentPlay  `json:"recent_plays"`
}

const (
	albumListeningMonthlyWindow = 12
	albumListeningRecentLimit   = 20
)

// AlbumPlayTimeSummary 描述按专辑归属的播放时间平均值和样本数。
type AlbumPlayTimeSummary struct {
	Count       int64
	AverageTime time.Time
}

// GetAlbumPlayTimeSummary 按结构化 album_id 统计所有有效播放时间的算术平均值。
func GetAlbumPlayTimeSummary(ctx context.Context, albumID int64) (*AlbumPlayTimeSummary, error) {
	if albumID <= 0 {
		return nil, errors.New("专辑 ID 必须大于 0")
	}

	var playTimes []time.Time
	if err := GetDB().WithContext(ctx).Model(&TrackPlayRecord{}).
		Select("play_time").
		Where("album_id = ? AND play_time IS NOT NULL", albumID).
		Order("play_time ASC, id ASC").
		Pluck("play_time", &playTimes).Error; err != nil {
		return nil, err
	}

	summary := &AlbumPlayTimeSummary{Count: int64(len(playTimes))}
	if len(playTimes) == 0 {
		return summary, nil
	}

	base := playTimes[0]
	var meanOffset time.Duration
	for index, playedAt := range playTimes {
		if index == 0 {
			continue
		}
		count := time.Duration(index + 1)
		meanOffset += (playedAt.Sub(base) - meanOffset) / count
	}
	summary.AverageTime = base.Add(meanOffset)
	return summary, nil
}

// GetAlbumListeningStats 查询并聚合指定专辑的播放时间分布（初次相遇、最近重温、近 12 个月轨迹与 24 小时生物钟）。
func GetAlbumListeningStats(ctx context.Context, albumID int64) (*AlbumListeningStats, error) {
	db := GetDB()
	if albumID <= 0 || db == nil {
		return buildAlbumListeningStats(albumID, nil, time.Now()), nil
	}

	var records []*TrackPlayRecord
	err := db.WithContext(ctx).
		Select("id, track, artist, source, play_time, duration").
		Where("album_id = ?", albumID).
		Order("play_time DESC, id DESC").
		Find(&records).Error
	if err != nil {
		return nil, err
	}
	return buildAlbumListeningStats(albumID, records, time.Now()), nil
}

func buildAlbumListeningStats(albumID int64, records []*TrackPlayRecord, now time.Time) *AlbumListeningStats {
	loc := now.Location()
	currentMonthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
	windowStart := currentMonthStart.AddDate(0, -(albumListeningMonthlyWindow - 1), 0)

	monthlyBuckets := make([]AlbumListeningMonthBucket, albumListeningMonthlyWindow)
	monthIndex := make(map[string]int, albumListeningMonthlyWindow)
	for i := range albumListeningMonthlyWindow {
		monthKey := windowStart.AddDate(0, i, 0).Format("2006-01")
		monthlyBuckets[i] = AlbumListeningMonthBucket{Month: monthKey}
		monthIndex[monthKey] = i
	}

	stats := &AlbumListeningStats{
		AlbumID:       albumID,
		MonthlyCounts: monthlyBuckets,
		RecentPlays:   make([]AlbumListeningRecentPlay, 0, min(len(records), albumListeningRecentLimit)),
	}

	var earliest time.Time
	var latest time.Time
	for _, rec := range records {
		if rec == nil || rec.PlayTime.IsZero() {
			continue
		}
		stats.TotalPlays++
		if rec.Duration > 0 {
			stats.TotalDurationSeconds += rec.Duration
		}

		localTime := rec.PlayTime.In(loc)
		if earliest.IsZero() || localTime.Before(earliest) {
			earliest = localTime
		}
		if latest.IsZero() || localTime.After(latest) {
			latest = localTime
		}

		stats.HourlyCounts[localTime.Hour()]++

		if idx, ok := monthIndex[localTime.Format("2006-01")]; ok {
			stats.MonthlyCounts[idx].Count++
		}

		if len(stats.RecentPlays) < albumListeningRecentLimit {
			stats.RecentPlays = append(
				stats.RecentPlays, AlbumListeningRecentPlay{
					ID:       rec.ID,
					Track:    rec.Track,
					Artist:   rec.Artist,
					Source:   rec.Source,
					PlayTime: rec.PlayTime,
					Duration: rec.Duration,
				},
			)
		}
	}

	if !earliest.IsZero() {
		stats.FirstPlayedAt = &earliest
	}
	if !latest.IsZero() {
		stats.LastPlayedAt = &latest
	}
	for _, bucket := range stats.MonthlyCounts {
		if bucket.Count > stats.PeakMonthCount {
			stats.PeakMonthCount = bucket.Count
			stats.PeakMonth = bucket.Month
		}
	}

	return stats
}

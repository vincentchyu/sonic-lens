package track

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/applemusic"
	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/core/scrobbleprovider"
	"github.com/vincentchyu/sonic-lens/core/telemetry"
	corews "github.com/vincentchyu/sonic-lens/core/websocket"
	artistprofilesvc "github.com/vincentchyu/sonic-lens/internal/logic/artistprofile"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

var (
	appleMusicSetFavorite        = applemusic.SetFavorite
	scrobbleDispatchSetFavorites = func(ctx context.Context, req scrobbleprovider.TrackPayload, favorited bool) map[scrobbleprovider.ProviderName]scrobbleprovider.FavoriteOpResult {
		return scrobbleprovider.DefaultDispatcher().SetFavorites(ctx, req, favorited)
	}
	scrobbleDispatchHasFavoriteTarget = func(name scrobbleprovider.ProviderName) bool {
		return scrobbleprovider.DefaultDispatcher().HasFavoriteTarget(name)
	}
	scrobbleDispatchSetFavoriteToProvider = func(ctx context.Context, name scrobbleprovider.ProviderName, req scrobbleprovider.TrackPayload, favorited bool) scrobbleprovider.FavoriteOpResult {
		return scrobbleprovider.DefaultDispatcher().SetFavoriteToProvider(ctx, name, req, favorited)
	}
	lastfmExtendedAPIAvailable = func() bool {
		return scrobbleprovider.DefaultDispatcher().HasFavoriteTarget(scrobbleprovider.ProviderListenBrainz) || scrobbleprovider.DefaultDispatcher().HasFavoriteTarget(scrobbleprovider.ProviderLastFM)
	}
	modelGetTrackByIdentity                = model.GetTrackByIdentity
	modelGetTrackByID                      = model.GetTrackByID
	modelGetTrackByIdentityWithSubtitle    = model.GetTrackByIdentityWithSubtitle
	modelInsertTrackPlayRecord             = model.InsertTrackPlayRecord
	modelBatchUpdateScrobbledStatus        = model.BatchUpdateScrobbledStatus
	modelIsDuplicateTrackPlayRecord        = model.IsDuplicateTrackPlayRecord
	modelProcessTrackPlayRecord            = model.ProcessTrackPlayRecord
	modelSetAppleMusicFavorite             = model.SetAppleMusicFavorite
	modelSetLastFmFavorite                 = model.SetLastFmFavorite
	modelSetListenBrainzFavorite           = model.SetListenBrainzFavorite
	modelGetAppleMusicFavorite             = model.GetAppleMusicFavorite
	modelGetAppleMusicFavoriteByIdentity   = model.GetAppleMusicFavoriteByIdentity
	modelGetLastFmFavorite                 = model.GetLastFmFavorite
	modelGetLastFmFavoriteByIdentity       = model.GetLastFmFavoriteByIdentity
	modelGetPendingTrackFavoriteSnapshot   = model.GetPendingTrackFavoriteSnapshot
	modelResolveTrackForFavoriteProjection = model.ResolveTrackForFavoriteProjection
	modelGetTrackPlayRecordByID            = model.GetTrackPlayRecordByID
	modelUpdateAlbumTitleMetadataByID      = model.UpdateAlbumTitleMetadataByID
	modelIncrementGenrePlayCount           = model.IncrementGenrePlayCount
	modelNormalizeGenre                    = model.NormalizeGenre
	telemetryGoOnlySafe                    = telemetry.GoOnlySafe
	websocketBroadcastRecentPlaysUpdated   = corews.BroadcastRecentPlaysUpdated
	favoriteProjectionVersion              atomic.Uint64
)

// TrackService 定义曲目相关服务接口
type TrackService interface {
	GetTrackPlayCounts(ctx context.Context, limit, offset int, keyword string) ([]*model.Track, error)
	GetTrack(ctx context.Context, artist, album, track string) (*model.Track, error)
	GetTrackByID(ctx context.Context, trackID int64) (*model.Track, error)
	GetAlbumByID(ctx context.Context, albumID int64) (*model.Album, error)
	GetTrackByIdentity(
		ctx context.Context, artist, album, track string, trackNumber, discNumber int8,
	) (*model.Track, error)
	GetTrackByIdentityWithSubtitle(
		ctx context.Context, artist, album, albumSubtitle, track string, trackNumber, discNumber int8,
	) (*model.Track, error)
	InsertTrackPlayRecord(ctx context.Context, record *model.TrackPlayRecord) error
	ResolveTrackPlayRecord(
		ctx context.Context, recordID int64, artist, album, track string, metadata model.TrackMetadata,
	) error
	ProcessTrackPlayRecord(ctx context.Context, recordID int64, metadata model.TrackMetadata) error
	IncrementTrackPlayCount(params model.IncrementTrackPlayCountParams) error
	GetTotalPlayCount(ctx context.Context) (int64, error)
	GetTrackCounts(ctx context.Context) (int64, error)
	GetArtistCounts(ctx context.Context) (int64, error)
	GetAlbumCounts(ctx context.Context) (int64, error)
	GetRecentPlayRecords(ctx context.Context, limit int) ([]*model.TrackPlayRecord, error)
	// GetRecentPlayRecordsByDays 获取指定天数内的播放记录
	GetRecentPlayRecordsByDays(ctx context.Context, days int) (map[string][]*model.TrackPlayRecord, error)
	// GetPlayTrendByDays 获取指定天数的趋势聚合数据
	GetPlayTrendByDays(ctx context.Context, days int) (map[string]int, map[string]*model.HourlyPlayTrendData, error)
	// GetTopArtistsByPlayCount 获取按播放次数统计的热门艺术家
	GetTopArtistsByPlayCount(ctx context.Context, limit int) ([]map[string]any, error)
	// GetTopArtistsByPlayCountByDays 按周期天数获取播放次数最多的艺术家，days <= 0 表示全历史
	GetTopArtistsByPlayCountByDays(ctx context.Context, days int, limit int) ([]map[string]any, error)
	// GetTopArtistsByTrackCount 获取按曲目数统计的热门艺术家
	GetTopArtistsByTrackCount(ctx context.Context, limit int) ([]map[string]any, error)
	// GetTopArtistsByTrackCountByDays 按周期天数获取曲目数最多的艺术家，days <= 0 表示全历史
	GetTopArtistsByTrackCountByDays(ctx context.Context, days int, limit int) ([]map[string]any, error)
	// GetTrackPlayCountsByPeriod 获取指定时间段内的曲目播放统计
	GetTrackPlayCountsByPeriod(ctx context.Context, limit, offset int, period string, keyword string) ([]*model.Track, error)
	// GetPlayCountsBySource 获取按来源统计的播放次数
	GetPlayCountsBySource(ctx context.Context) (map[string]int64, error)
	// GetPlayCountsBySourceByDays 按周期天数获取按来源统计的播放次数，days <= 0 表示全历史
	GetPlayCountsBySourceByDays(ctx context.Context, days int) (map[string]int64, error)
	// GetUnscrobbledRecordsWithPagination 分页获取未同步到Last.fm的播放记录
	GetUnscrobbledRecordsWithPagination(ctx context.Context, limit, offset int) ([]*model.TrackPlayRecord, error)
	// GetUnscrobbledRecordsCount 获取未同步到Last.fm的播放记录总数
	GetUnscrobbledRecordsCount(ctx context.Context) (int64, error)
	// SyncUnscrobbledRecords 同步未上报的数据到Last.fm并更新状态
	SyncUnscrobbledRecords(ctx context.Context, limit int) ([]*model.TrackPlayRecord, error)
	// SyncSelectedUnscrobbledRecords 同步选中的未同步记录到Last.fm
	SyncSelectedUnscrobbledRecords(ctx context.Context, ids []int64) (
		successCount int, failedRecords []*model.TrackPlayRecord, err error,
	)
	// SetAppleMusicFavorite 设置Apple Music喜欢状态
	SetAppleMusicFavorite(params model.SetFavoriteParams) error
	// SetLastFmFavorite 设置Last.fm喜欢状态
	SetLastFmFavorite(params model.SetFavoriteParams) error
	// GetAppleMusicFavorite 获取Apple Music喜欢状态
	GetAppleMusicFavorite(ctx context.Context, artist, album, track string) (bool, error)
	GetAppleMusicFavoriteByIdentity(
		ctx context.Context, artist, album, track string, trackNumber, discNumber int8,
	) (bool, error)
	// GetLastFmFavorite 获取Last.fm喜欢状态
	GetLastFmFavorite(ctx context.Context, artist, album, track string) (bool, error)
	GetLastFmFavoriteByIdentity(
		ctx context.Context, artist, album, track string, trackNumber, discNumber int8,
	) (bool, error)
	// SetTrackFavorite 设置曲目喜欢状态
	SetTrackFavorite(
		ctx context.Context, artist, album, track, source string, isFavorite bool, metadata model.TrackMetadata,
	) (TrackFavoriteProjection, error)
	// GetTopAlbumsByPlayCount 获取按播放次数统计的热门专辑
	GetTopAlbumsByPlayCount(ctx context.Context, days int, limit int) ([]*model.TopAlbum, error)
	// GetTopTracksByPlayCount 获取按播放次数统计的热门曲目
	GetTopTracksByPlayCount(ctx context.Context, days int, limit int) ([]*model.TopTrack, error)
	// Genre related methods
	// GetAlbums 获取专辑列表（分页）
	GetAlbums(ctx context.Context, limit, offset int, keyword string) ([]*model.Album, error)
	// GetAlbumsCount 获取专辑总数
	GetAlbumsCount(ctx context.Context, keyword string) (int64, error)
	// GetTracksOrderedByAlbum 按专辑排序获取曲目列表（分页）
	GetTracksOrderedByAlbum(ctx context.Context, limit, offset int, keyword string) ([]*model.Track, error)
	// GetTracksOrderedByAlbumCount 获取按专辑排序的曲目总数
	GetTracksOrderedByAlbumCount(ctx context.Context, keyword string) (int64, error)
	// GetLibrarySyncDelta 获取资料库同步增量
	GetLibrarySyncDelta(ctx context.Context, sinceVersion int64) (*model.LibrarySyncDelta, error)
	// GetTrackAlbumByTrackID 获取曲目当前首条专辑绑定，用于上层展示关联状态。
	GetTrackAlbumByTrackID(ctx context.Context, trackID int64) (*model.TrackAlbum, error)
	// GetAlbumDetail 获取专辑详情及其曲目列表。
	GetAlbumDetail(ctx context.Context, albumID int64) (*model.AlbumDetail, error)
	// GetAlbumListeningStats 获取单张专辑的播放时间统计与分布分析。
	GetAlbumListeningStats(ctx context.Context, albumID int64) (*model.AlbumListeningStats, error)
	// DeleteTrackAlbumLink 删除人工修复指定的曲目专辑关联。
	DeleteTrackAlbumLink(ctx context.Context, trackID, albumID int64) error
	ProbeAndSyncTrackFavorite(ctx context.Context, input PlaybackEventInput) TrackFavoriteProbeResult
	HandleNowPlayingStarted(ctx context.Context, input PlaybackEventInput)
	HandleTrackPlaybackThreshold(ctx context.Context, input PlaybackEventInput) PlaybackThresholdResult
	// IngestAppleMusicPlaybackBatch 批量接入移动端离线采集的 Apple Music 播放流水。
	IngestAppleMusicPlaybackBatch(ctx context.Context, records []ExternalPlaybackRecordInput) (*MobileScrobbleBatchResult, error)
}

// TrackServiceImpl 实现TrackService接口
type TrackServiceImpl struct {
	favoriteProbeMu sync.Mutex
	lastLikeKey     string
	lastLikeProbe   favoriteProbeState

	favoriteProjectionMu    sync.Mutex
	favoriteProjectionCache cachedFavoriteProjection
	lastfmFavoriteMu        sync.Mutex
	lastfmFavoriteCache     map[string]cachedLastfmFavorite
}

type cachedFavoriteProjection struct {
	key        string
	probe      favoriteProbeState
	projection TrackFavoriteProjection
	version    uint64
	valid      bool
}

type remoteFavoriteProbeSnapshot struct {
	lastKnown bool
	lastLiked bool
	lbzKnown  bool
	lbzLiked  bool
}

type cachedLastfmFavorite struct {
	favorited      bool
	probe          remoteFavoriteProbeSnapshot
	nextProbeAt    time.Time
	negativeStreak int
	version        uint64
}

// NewTrackService 创建TrackService实例
func NewTrackService() TrackService {
	return &TrackServiceImpl{
		lastfmFavoriteCache: make(map[string]cachedLastfmFavorite),
	}
}

// GetTrackPlayCounts 获取曲目播放统计列表
func (s *TrackServiceImpl) GetTrackPlayCounts(ctx context.Context, limit, offset int, keyword string) (
	[]*model.Track, error,
) {
	return model.GetTracks(ctx, limit, offset, keyword)
}

// GetTrackPlayCount 获取特定曲目的播放统计
func (s *TrackServiceImpl) GetTrack(ctx context.Context, artist, album, track string) (
	*model.Track, error,
) {
	return model.GetTrack(ctx, artist, album, track)
}

func (s *TrackServiceImpl) GetTrackByID(ctx context.Context, trackID int64) (*model.Track, error) {
	return modelGetTrackByID(ctx, trackID)
}

func (s *TrackServiceImpl) GetAlbumByID(ctx context.Context, albumID int64) (*model.Album, error) {
	return model.GetAlbum(ctx, albumID)
}

func (s *TrackServiceImpl) GetTrackByIdentity(
	ctx context.Context, artist, album, track string, trackNumber, discNumber int8,
) (*model.Track, error) {
	return modelGetTrackByIdentity(ctx, artist, album, track, trackNumber, discNumber)
}

func (s *TrackServiceImpl) GetTrackByIdentityWithSubtitle(
	ctx context.Context, artist, album, albumSubtitle, track string, trackNumber, discNumber int8,
) (*model.Track, error) {
	return modelGetTrackByIdentityWithSubtitle(ctx, artist, album, albumSubtitle, track, trackNumber, discNumber)
}

func (s *TrackServiceImpl) InsertTrackPlayRecord(ctx context.Context, record *model.TrackPlayRecord) error {
	return modelInsertTrackPlayRecord(ctx, record)
}

func (s *TrackServiceImpl) ResolveTrackPlayRecord(
	ctx context.Context, recordID int64, artist, album, track string, metadata model.TrackMetadata,
) error {
	return model.ResolveTrackPlayRecord(ctx, recordID, artist, album, track, metadata)
}

func (s *TrackServiceImpl) ProcessTrackPlayRecord(
	ctx context.Context, recordID int64, metadata model.TrackMetadata,
) error {
	return modelProcessTrackPlayRecord(ctx, recordID, metadata)
}

func (s *TrackServiceImpl) IncrementTrackPlayCount(params model.IncrementTrackPlayCountParams) error {
	return model.IncrementTrackPlayCount(params)
}

// GetTotalPlayCount 获取总播放次数
func (s *TrackServiceImpl) GetTotalPlayCount(ctx context.Context) (int64, error) {
	return model.GetTotalPlayCount(ctx)
}

// GetTrackCounts 获取曲目总数
func (s *TrackServiceImpl) GetTrackCounts(ctx context.Context) (int64, error) {
	return model.GetTrackCounts(ctx)
}

// GetArtistCounts 获取艺术家总数
func (s *TrackServiceImpl) GetArtistCounts(ctx context.Context) (int64, error) {
	return model.GetArtistCounts(ctx)
}

// GetAlbumCounts 获取专辑总数
func (s *TrackServiceImpl) GetAlbumCounts(ctx context.Context) (int64, error) {
	return model.GetAlbumCounts(ctx)
}

// GetRecentPlayRecords 获取最近播放记录
func (s *TrackServiceImpl) GetRecentPlayRecords(ctx context.Context, limit int) ([]*model.TrackPlayRecord, error) {
	return model.GetRecentPlayRecords(ctx, limit)
}

// GetRecentPlayRecordsByDays 获取指定天数内的播放记录
func (s *TrackServiceImpl) GetRecentPlayRecordsByDays(
	ctx context.Context, days int,
) (map[string][]*model.TrackPlayRecord, error) {
	return model.GetRecentPlayRecordsByDays(ctx, days)
}

func (s *TrackServiceImpl) GetPlayTrendByDays(
	ctx context.Context, days int,
) (map[string]int, map[string]*model.HourlyPlayTrendData, error) {
	return model.GetPlayTrendFromStatByDays(ctx, days)
}

// GetTopArtistsByPlayCount 获取按播放次数统计的热门艺术家
func (s *TrackServiceImpl) GetTopArtistsByPlayCount(ctx context.Context, limit int) ([]map[string]any, error) {
	return s.GetTopArtistsByPlayCountByDays(ctx, 0, limit)
}

// GetTopArtistsByPlayCountByDays 按周期天数获取播放次数最多的艺术家，days <= 0 表示全历史
func (s *TrackServiceImpl) GetTopArtistsByPlayCountByDays(
	ctx context.Context, days int, limit int,
) ([]map[string]any, error) {
	items, err := model.GetTopArtistsByPlayCountWithDays(ctx, days, limit)
	if err != nil {
		return nil, err
	}
	return artistprofilesvc.NewService().MergeProfilesIntoTopArtists(ctx, items)
}

// GetTopArtistsByTrackCount 获取按曲目数统计的热门艺术家
func (s *TrackServiceImpl) GetTopArtistsByTrackCount(ctx context.Context, limit int) ([]map[string]any, error) {
	return s.GetTopArtistsByTrackCountByDays(ctx, 0, limit)
}

// GetTopArtistsByTrackCountByDays 按周期天数获取曲目数最多的艺术家，days <= 0 表示全历史
func (s *TrackServiceImpl) GetTopArtistsByTrackCountByDays(
	ctx context.Context, days int, limit int,
) ([]map[string]any, error) {
	items, err := model.GetTopArtistsByTrackCountWithDays(ctx, days, limit)
	if err != nil {
		return nil, err
	}
	return artistprofilesvc.NewService().MergeProfilesIntoTopArtists(ctx, items)
}

// GetTrackPlayCountsByPeriod 获取指定时间段内的曲目播放统计
func (s *TrackServiceImpl) GetTrackPlayCountsByPeriod(
	ctx context.Context, limit, offset int, period string, keyword string,
) ([]*model.Track, error) {
	return model.GetTracksByPeriod(ctx, limit, offset, period, keyword)
}

// GetPlayCountsBySource 获取按来源统计的播放次数
func (s *TrackServiceImpl) GetPlayCountsBySource(ctx context.Context) (map[string]int64, error) {
	return s.GetPlayCountsBySourceByDays(ctx, 0)
}

// GetPlayCountsBySourceByDays 按周期天数获取按来源统计的播放次数，days <= 0 表示全历史
func (s *TrackServiceImpl) GetPlayCountsBySourceByDays(ctx context.Context, days int) (map[string]int64, error) {
	return model.GetPlayCountsBySourceWithDays(ctx, days)
}

// GetTopAlbumsByPlayCount 获取按播放次数统计的热门专辑
func (s *TrackServiceImpl) GetTopAlbumsByPlayCount(ctx context.Context, days int, limit int) (
	[]*model.TopAlbum, error,
) {
	return model.GetTopAlbumsByPlayCount(ctx, days, limit)
}

// GetTopTracksByPlayCount 获取按播放次数统计的热门曲目
func (s *TrackServiceImpl) GetTopTracksByPlayCount(ctx context.Context, days int, limit int) (
	[]*model.TopTrack, error,
) {
	return model.GetTopTracksByPlayCount(ctx, days, limit)
}

// GetUnscrobbledRecordsWithPagination 分页获取未同步到Last.fm的播放记录
func (s *TrackServiceImpl) GetUnscrobbledRecordsWithPagination(
	ctx context.Context, limit, offset int,
) ([]*model.TrackPlayRecord, error) {
	return model.GetUnscrobbledRecordsWithPagination(ctx, limit, offset)
}

// GetUnscrobbledRecordsCount 获取未同步到Last.fm的播放记录总数
func (s *TrackServiceImpl) GetUnscrobbledRecordsCount(ctx context.Context) (int64, error) {
	return model.GetUnscrobbledRecordsCount(ctx)
}

// SyncUnscrobbledRecords 同步未上报的数据到Last.fm并更新状态
func (s *TrackServiceImpl) SyncUnscrobbledRecords(ctx context.Context, limit int) ([]*model.TrackPlayRecord, error) {
	return nil, nil
}

// SyncSelectedUnscrobbledRecords 同步选中的未同步记录到Last.fm
func (s *TrackServiceImpl) SyncSelectedUnscrobbledRecords(ctx context.Context, ids []int64) (
	successCount int, failedRecords []*model.TrackPlayRecord, err error,
) {
	log.Info(
		ctx,
		"开始同步选中的未上报记录",
		zap.Int("record_count", len(ids)),
	)
	// 获取指定ID的未同步记录
	records, err := model.GetUnscrobbledRecordsByIds(ctx, ids)
	if err != nil {
		log.Error(ctx, "获取未上报记录失败", zap.Error(err), zap.Int("record_count", len(ids)))
		return 0, nil, err
	}
	if len(records) == 0 {
		log.Info(ctx, "没有需要同步的未上报记录", zap.Int("record_count", len(ids)))
		return 0, nil, nil
	}

	var successIDs []int64

	for _, record := range records {
		mbids := resolveScrobbleMBIDs(
			ctx,
			record.Artist,
			record.Album,
			record.AlbumSubtitle,
			record.Track,
			record.TrackNumber,
			record.DiscNumber,
			record.MusicBrainzID,
			record.AlbumID,
		)
		req := scrobbleprovider.TrackPayload{
			Artist:        record.Artist,
			AlbumArtist:   record.AlbumArtist,
			Track:         record.Track,
			Album:         record.Album,
			DurationSec:   record.Duration,
			PlayedAt:      record.PlayTime,
			RecordingMBID: mbids.RecordingMBID,
			ReleaseMBID:   mbids.ReleaseMBID,
			TrackNumber:   int64(record.TrackNumber),
			DiscNumber:    int64(record.DiscNumber),
			MediaPlayer:   record.Source,
		}

		if err := scrobbleDispatchScrobble(ctx, req); err != nil {
			log.Warn(ctx, "同步单条曲目到外部上报端失败", zap.String("track", record.Track), zap.Error(err))
			failedRecords = append(failedRecords, record)
			continue
		}

		successIDs = append(successIDs, record.ID)
	}

	// 批量更新成功同步的记录状态
	if len(successIDs) > 0 {
		if err := model.BatchUpdateScrobbledStatus(ctx, successIDs, true); err != nil {
			log.Error(ctx, "批量更新已同步状态失败", zap.Error(err), zap.Int("success_count", len(successIDs)))
			return 0, nil, err
		}
	}

	log.Info(
		ctx,
		"选中的未上报记录同步完成",
		zap.Int("success_count", len(successIDs)),
		zap.Int("failed_count", len(failedRecords)),
	)
	return len(successIDs), failedRecords, nil
}

// SetAppleMusicFavorite 设置Apple Music喜欢状态
func (s *TrackServiceImpl) SetAppleMusicFavorite(
	params model.SetFavoriteParams,
) error {
	err := appleMusicSetFavorite(params.Ctx, params.IsFavorite)
	if err != nil {
		return err
	}
	return modelSetAppleMusicFavorite(params)
}

// SetLastFmFavorite 设置Last.fm喜欢状态
func (s *TrackServiceImpl) SetLastFmFavorite(params model.SetFavoriteParams) error {
	return s.syncRemoteFavorites(params, false)
}

func (s *TrackServiceImpl) syncRemoteFavorites(
	params model.SetFavoriteParams,
	skipLocalOnDegradedFavorite bool,
) error {
	mbids := resolveScrobbleMBIDs(
		params.Ctx,
		params.Artist,
		params.Album,
		params.TrackMetadata.AlbumSubtitle,
		params.Track,
		params.TrackMetadata.TrackNumber,
		params.TrackMetadata.DiscNumber,
		params.TrackMetadata.MusicBrainzID,
		0,
	)
	payload := scrobbleprovider.TrackPayload{
		Artist:        params.Artist,
		AlbumArtist:   params.TrackMetadata.AlbumArtist,
		Album:         params.Album,
		Track:         params.Track,
		TrackNumber:   int64(params.TrackMetadata.TrackNumber),
		DiscNumber:    int64(params.TrackMetadata.DiscNumber),
		DurationSec:   params.TrackMetadata.Duration,
		RecordingMBID: mbids.RecordingMBID,
		ReleaseMBID:   mbids.ReleaseMBID,
		MediaPlayer:   params.TrackMetadata.PlayerType,
	}

	results := scrobbleDispatchSetFavorites(params.Ctx, payload, params.IsFavorite)
	var hardErr error
	anySucceeded := false

	if res, ok := results[scrobbleprovider.ProviderListenBrainz]; ok {
		if res.Succeeded {
			anySucceeded = true
			if err := modelSetListenBrainzFavorite(params); err != nil {
				hardErr = errors.Join(hardErr, err)
			}
		} else if res.Degraded {
			log.Info(
				params.Ctx,
				"ListenBrainz 远端收藏同步已降级跳过",
				zap.String("artist", params.Artist),
				zap.String("track", params.Track),
				zap.Error(res.Err),
			)
		} else if res.Err != nil {
			enqueueScrobbleOutbox(
				params.Ctx,
				scrobbleprovider.ProviderListenBrainz,
				model.ScrobbleOutboxOpFavorite,
				favoriteOutboxRefID(params.Artist, params.Album, params.Track, params.TrackMetadata.TrackNumber, params.TrackMetadata.DiscNumber),
				scrobbleOutboxPayload{
					Track:     payload,
					Favorited: params.IsFavorite,
					SetParams: &outboxFavoriteMeta{
						Artist:        params.Artist,
						Album:         params.Album,
						Track:         params.Track,
						TrackMetadata: params.TrackMetadata,
					},
				},
				res.Err,
			)
			hardErr = errors.Join(hardErr, res.Err)
		}
	}

	if res, ok := results[scrobbleprovider.ProviderLastFM]; ok {
		if res.Succeeded {
			anySucceeded = true
			if err := modelSetLastFmFavorite(params); err != nil {
				hardErr = errors.Join(hardErr, err)
			}
		} else if res.Degraded {
			log.Info(
				params.Ctx,
				"Last.fm 远端收藏接口受 Pro 订阅限制，已自动降级处理",
				zap.String("artist", params.Artist),
				zap.String("album", params.Album),
				zap.String("track", params.Track),
				zap.Bool("is_favorite", params.IsFavorite),
				zap.Bool("skip_local_on_degraded_favorite", skipLocalOnDegradedFavorite),
			)
		} else if res.Err != nil {
			enqueueScrobbleOutbox(
				params.Ctx,
				scrobbleprovider.ProviderLastFM,
				model.ScrobbleOutboxOpFavorite,
				favoriteOutboxRefID(params.Artist, params.Album, params.Track, params.TrackMetadata.TrackNumber, params.TrackMetadata.DiscNumber),
				scrobbleOutboxPayload{
					Track:     payload,
					Favorited: params.IsFavorite,
					SetParams: &outboxFavoriteMeta{
						Artist:        params.Artist,
						Album:         params.Album,
						Track:         params.Track,
						TrackMetadata: params.TrackMetadata,
					},
				},
				res.Err,
			)
			hardErr = errors.Join(hardErr, res.Err)
		}
	}

	if anySucceeded {
		return hardErr
	}
	if hardErr != nil {
		return hardErr
	}
	// 所有远端目标均处于降级状态（如 Last.fm Pro 冷却且 ListenBrainz 缺 MBID）时，按策略回退到本地收藏位。
	if skipLocalOnDegradedFavorite && params.IsFavorite {
		return nil
	}
	return modelSetLastFmFavorite(params)
}

// GetAppleMusicFavorite 获取Apple Music喜欢状态
func (s *TrackServiceImpl) GetAppleMusicFavorite(ctx context.Context, artist, album, track string) (bool, error) {
	return modelGetAppleMusicFavorite(ctx, artist, album, track)
}

func (s *TrackServiceImpl) GetAppleMusicFavoriteByIdentity(
	ctx context.Context, artist, album, track string, trackNumber, discNumber int8,
) (bool, error) {
	return modelGetAppleMusicFavoriteByIdentity(ctx, artist, album, track, trackNumber, discNumber)
}

// GetLastFmFavorite 获取Last.fm喜欢状态
func (s *TrackServiceImpl) GetLastFmFavorite(ctx context.Context, artist, album, track string) (bool, error) {
	return modelGetLastFmFavorite(ctx, artist, album, track)
}

func (s *TrackServiceImpl) GetLastFmFavoriteByIdentity(
	ctx context.Context, artist, album, track string, trackNumber, discNumber int8,
) (bool, error) {
	return modelGetLastFmFavoriteByIdentity(ctx, artist, album, track, trackNumber, discNumber)
}

// SetTrackFavorite 设置曲目喜欢状态
func (s *TrackServiceImpl) SetTrackFavorite(
	ctx context.Context, artist, album, track, source string, isFavorite bool, metadata model.TrackMetadata,
) (TrackFavoriteProjection, error) {
	ownerArtist := cmp.Or(strings.TrimSpace(metadata.AlbumArtist), strings.TrimSpace(artist))
	if res, ok := common.ResolveAlbumAlias(ownerArtist, album); ok && strings.TrimSpace(res.CanonicalTitle) != "" {
		album = strings.TrimSpace(res.CanonicalTitle)
	}
	log.Info(
		ctx,
		"开始设置曲目喜欢状态",
		zap.String("artist", artist),
		zap.String("album", album),
		zap.String("track", track),
		zap.String("source", source),
		zap.Bool("is_favorite", isFavorite),
	)
	params := model.SetFavoriteParams{
		Ctx:           ctx,
		Artist:        artist,
		Album:         album,
		Track:         track,
		IsFavorite:    isFavorite,
		TrackMetadata: metadata,
	}
	projectionInput := FavoriteProjectionInput{
		Artist:        artist,
		Album:         album,
		AlbumSubtitle: metadata.AlbumSubtitle,
		Track:         track,
		TrackNumber:   metadata.TrackNumber,
		DiscNumber:    metadata.DiscNumber,
		Metadata:      metadata,
	}

	var callErr error
	appleMusicSucceeded := false
	// Apple Music 来源维持双写：Apple + Last.fm。
	if strings.EqualFold(source, model.TrackFavoriteEventSourceAppleMusic) {
		if amErr := s.SetAppleMusicFavorite(params); amErr != nil {
			callErr = errors.Join(callErr, amErr)
		} else {
			appleMusicSucceeded = true
		}
	}
	// 远端上报平台（ListenBrainz / Last.fm）并行同步；单端降级不阻断整体请求。
	if remoteErr := s.syncRemoteFavorites(params, appleMusicSucceeded); remoteErr != nil {
		callErr = errors.Join(callErr, remoteErr)
	}

	projection, projectionErr := s.buildFavoriteProjection(ctx, projectionInput)
	if projectionErr != nil {
		callErr = errors.Join(callErr, projectionErr)
	}

	log.Info(
		ctx,
		"设置曲目喜欢状态完成",
		zap.String("artist", artist),
		zap.String("album", album),
		zap.String("track", track),
		zap.Bool("apple_music_favorite", projection.AppleMusic),
		zap.Bool("last_fm_favorite", projection.LastFM),
	)
	favoriteProjectionVersion.Add(1)
	return projection, callErr
}

// GetAllGenres 获取所有流派（分页）
func (s *TrackServiceImpl) GetAllGenres(ctx context.Context, limit, offset int) ([]*model.Genre, error) {
	return model.GetAllGenres(ctx, limit, offset)
}

// GetGenreByName 根据名称获取流派
func (s *TrackServiceImpl) GetGenreByName(ctx context.Context, name string) (*model.Genre, error) {
	return model.GetGenreByName(ctx, name)
}

// GetGenreCount 获取流派总数
func (s *TrackServiceImpl) GetGenreCount(ctx context.Context) (int64, error) {
	return model.GetGenreCount(ctx)
}

// GetTopGenresByPlayCount 获取按播放次数排序的流派
func (s *TrackServiceImpl) GetTopGenresByPlayCount(ctx context.Context, limit int) ([]*model.Genre, error) {
	return model.GetTopGenresByPlayCount(ctx, limit)
}

// GetAlbums 获取专辑列表
func (s *TrackServiceImpl) GetAlbums(ctx context.Context, limit, offset int, keyword string) ([]*model.Album, error) {
	return model.GetAlbums(ctx, limit, offset, keyword)
}

// GetAlbumsCount 获取专辑总数
func (s *TrackServiceImpl) GetAlbumsCount(ctx context.Context, keyword string) (int64, error) {
	return model.GetAlbumsCount(ctx, keyword)
}

// GetTracksOrderedByAlbum 获取曲目列表
func (s *TrackServiceImpl) GetTracksOrderedByAlbum(ctx context.Context, limit, offset int, keyword string) ([]*model.Track, error) {
	return model.GetTracksOrderedByAlbum(ctx, limit, offset, keyword)
}

// GetTracksOrderedByAlbumCount 获取曲目总数
func (s *TrackServiceImpl) GetTracksOrderedByAlbumCount(ctx context.Context, keyword string) (int64, error) {
	return model.GetTracksOrderedByAlbumCount(ctx, keyword)
}

func (s *TrackServiceImpl) GetLibrarySyncDelta(ctx context.Context, sinceVersion int64) (*model.LibrarySyncDelta, error) {
	return model.GetLibrarySyncDelta(ctx, sinceVersion)
}

// GetTrackAlbumByTrackID 获取曲目当前首条专辑绑定。
func (s *TrackServiceImpl) GetTrackAlbumByTrackID(ctx context.Context, trackID int64) (*model.TrackAlbum, error) {
	return model.GetTrackAlbumByTrackID(ctx, trackID)
}

// GetAlbumDetail 获取专辑详情及其曲目列表。
func (s *TrackServiceImpl) GetAlbumDetail(ctx context.Context, albumID int64) (*model.AlbumDetail, error) {
	return model.GetAlbumWithTracks(ctx, albumID)
}

// GetAlbumListeningStats 获取单张专辑的播放时间统计与分布分析。
func (s *TrackServiceImpl) GetAlbumListeningStats(ctx context.Context, albumID int64) (*model.AlbumListeningStats, error) {
	return model.GetAlbumListeningStats(ctx, albumID)
}

// DeleteTrackAlbumLink 删除指定的曲目专辑关联。
func (s *TrackServiceImpl) DeleteTrackAlbumLink(ctx context.Context, trackID, albumID int64) error {
	return model.DeleteTrackAlbumLink(ctx, trackID, albumID)
}

package scrobbleprovider

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	redisgo "github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/core/listenbrainz"
	alog "github.com/vincentchyu/sonic-lens/core/log"
	coreredis "github.com/vincentchyu/sonic-lens/core/redis"
)

const (
	listenBrainzFavoriteCacheTTL = 4 * time.Minute
	listenBrainzMBIDCacheTTL     = 7 * 24 * time.Hour
	listenBrainzMBIDNegativeTTL  = 24 * time.Hour
	submissionClientName         = "SonicLens"
	submissionClientVersion      = "2.0"
)

type cachedMBIDLookup struct {
	RecordingMBID string   `json:"recording_mbid,omitempty"`
	ReleaseMBID   string   `json:"release_mbid,omitempty"`
	ArtistMBIDs   []string `json:"artist_mbids,omitempty"`
}

// ListenBrainzAdapter 将 core/listenbrainz 客户端适配为统一的 Provider 接口。
type ListenBrainzAdapter struct {
	client      *listenbrainz.Client
	redisClient *redisgo.Client
}

// NewListenBrainzAdapter 创建 ListenBrainz 适配器实例。
func NewListenBrainzAdapter(client *listenbrainz.Client) *ListenBrainzAdapter {
	return &ListenBrainzAdapter{
		client:      client,
		redisClient: coreredis.GetRedisClient(),
	}
}

// Name 返回平台标识 listenbrainz。
func (a *ListenBrainzAdapter) Name() ProviderName {
	return ProviderListenBrainz
}

// Capabilities 返回 ListenBrainz 平台能力声明。
func (a *ListenBrainzAdapter) Capabilities() Capabilities {
	return Capabilities{
		NowPlaying:              true,
		Scrobble:                true,
		BatchImport:             true,
		FavoriteRead:            true,
		FavoriteWrite:           true,
		RequiresMBIDForFavorite: true,
	}
}

// IsFavoriteAvailable 判断 ListenBrainz 客户端是否已就绪。
func (a *ListenBrainzAdapter) IsFavoriteAvailable() bool {
	return a != nil && a.client != nil
}

// UpdateNowPlaying 向 ListenBrainz 上报当前正在播放曲目。
func (a *ListenBrainzAdapter) UpdateNowPlaying(ctx context.Context, req TrackPayload) error {
	if a == nil || a.client == nil {
		return ErrProviderNotConfigured
	}
	if err := a.client.SubmitNowPlaying(ctx, toListenBrainzMetadata(req)); err != nil {
		return err
	}
	alog.Info(
		ctx,
		"ListenBrainz NowPlaying 上报成功",
		zap.String("artist", req.Artist),
		zap.String("album", req.Album),
		zap.String("track", req.Track),
		zap.String("recording_mbid", req.RecordingMBID),
		zap.String("release_mbid", req.ReleaseMBID),
	)
	return nil
}

// Scrobble 向 ListenBrainz 上报单条达标听歌记录；本地缺 MBID 时按需通过缓存与 metadata/lookup 兜底。
func (a *ListenBrainzAdapter) Scrobble(ctx context.Context, req TrackPayload) error {
	if a == nil || a.client == nil {
		return ErrProviderNotConfigured
	}
	req = a.resolveMBIDsWithLookup(ctx, req)
	listenedAt := req.PlayedAt.UTC().Unix()
	if err := a.client.SubmitSingle(ctx, listenedAt, toListenBrainzMetadata(req)); err != nil {
		return err
	}
	alog.Info(
		ctx,
		"ListenBrainz Scrobble 上报成功",
		zap.String("artist", req.Artist),
		zap.String("album", req.Album),
		zap.String("track", req.Track),
		zap.Int64("listened_at", listenedAt),
		zap.String("recording_mbid", req.RecordingMBID),
		zap.String("release_mbid", req.ReleaseMBID),
	)
	return nil
}

// ScrobbleBatch 批量向 ListenBrainz 导入听歌记录。
func (a *ListenBrainzAdapter) ScrobbleBatch(ctx context.Context, reqs []TrackPayload) error {
	if a == nil || a.client == nil {
		return ErrProviderNotConfigured
	}
	if len(reqs) == 0 {
		return nil
	}
	payloads := make([]listenbrainz.ListenPayload, 0, len(reqs))
	for _, req := range reqs {
		payloads = append(payloads, listenbrainz.ListenPayload{
			ListenedAt:    req.PlayedAt.UTC().Unix(),
			TrackMetadata: toListenBrainzMetadata(req),
		})
	}
	if err := a.client.SubmitImport(ctx, payloads); err != nil {
		return err
	}
	alog.Info(
		ctx,
		"ListenBrainz 批量 Scrobble 上报成功",
		zap.Int("batch_size", len(payloads)),
	)
	return nil
}

// IsFavorite 查询曲目在 ListenBrainz 上的收藏状态（需 recording_mbid，内置 4 分钟 Redis 热缓存）。
func (a *ListenBrainzAdapter) IsFavorite(ctx context.Context, req TrackPayload) (bool, error) {
	if a == nil || a.client == nil {
		return false, ErrProviderNotConfigured
	}
	mbid := strings.TrimSpace(req.RecordingMBID)
	if mbid == "" {
		return false, ErrMissingRecordingMBID
	}

	cacheKey := listenBrainzFavoriteCacheKey(mbid)
	if a.redisClient != nil {
		if val, err := a.redisClient.Get(ctx, cacheKey).Result(); err == nil {
			return val == "true", nil
		} else if !errors.Is(err, redisgo.Nil) {
			alog.Debug(ctx, "读取 ListenBrainz 收藏状态 Redis 缓存异常", zap.Error(err))
		}
	}

	scores, err := a.client.GetUserFeedbackForRecordings(ctx, "", []string{mbid})
	if err != nil {
		return false, err
	}
	isLoved := scores[mbid] == listenbrainz.FeedbackScoreLove

	if a.redisClient != nil {
		cacheVal := "false"
		if isLoved {
			cacheVal = "true"
		}
		if err := a.redisClient.Set(ctx, cacheKey, cacheVal, listenBrainzFavoriteCacheTTL).Err(); err != nil {
			alog.Debug(ctx, "写入 ListenBrainz 收藏状态 Redis 缓存失败", zap.Error(err))
		}
	}
	return isLoved, nil
}

// SetFavorite 在 ListenBrainz 上提交喜欢/取消喜欢反馈（score: 1/0）；缺失 MBID 时先走缓存+lookup 兜底。
func (a *ListenBrainzAdapter) SetFavorite(ctx context.Context, req TrackPayload, favorited bool) error {
	if a == nil || a.client == nil {
		return ErrProviderNotConfigured
	}
	req = a.resolveMBIDsWithLookup(ctx, req)
	mbid := strings.TrimSpace(req.RecordingMBID)
	if mbid == "" {
		return ErrMissingRecordingMBID
	}

	score := listenbrainz.FeedbackScoreNeutral
	if favorited {
		score = listenbrainz.FeedbackScoreLove
	}
	if err := a.client.SubmitRecordingFeedback(ctx, mbid, score); err != nil {
		return err
	}

	if a.redisClient != nil {
		cacheKey := listenBrainzFavoriteCacheKey(mbid)
		if err := a.redisClient.Del(ctx, cacheKey).Err(); err != nil {
			alog.Debug(ctx, "清理 ListenBrainz 收藏状态 Redis 缓存失败", zap.Error(err))
		}
	}
	return nil
}

func (a *ListenBrainzAdapter) resolveMBIDsWithLookup(ctx context.Context, req TrackPayload) TrackPayload {
	if strings.TrimSpace(req.RecordingMBID) != "" {
		return req
	}
	artist := strings.TrimSpace(req.Artist)
	track := strings.TrimSpace(req.Track)
	album := strings.TrimSpace(req.Album)
	if artist == "" || track == "" {
		return req
	}

	cacheKey := fmt.Sprintf("cache:lbz:mbid:%s:%s:%s", artist, album, track)
	if a.redisClient != nil {
		if val, err := a.redisClient.Get(ctx, cacheKey).Result(); err == nil {
			if val == "not_found" {
				return req
			}
			var cached cachedMBIDLookup
			if json.Unmarshal([]byte(val), &cached) == nil && cached.RecordingMBID != "" {
				req.RecordingMBID = cmp.Or(req.RecordingMBID, cached.RecordingMBID)
				req.ReleaseMBID = cmp.Or(req.ReleaseMBID, cached.ReleaseMBID)
				if len(req.ArtistMBIDs) == 0 && len(cached.ArtistMBIDs) > 0 {
					req.ArtistMBIDs = cached.ArtistMBIDs
				}
				return req
			}
		}
	}

	resp, err := a.client.LookupMetadata(ctx, artist, track, album)
	if err != nil {
		alog.Debug(ctx, "ListenBrainz metadata lookup 兜底失败，跳过 MBID 补齐", zap.Error(err))
		return req
	}
	if resp == nil || strings.TrimSpace(resp.RecordingMBID) == "" {
		if a.redisClient != nil {
			_ = a.redisClient.Set(ctx, cacheKey, "not_found", listenBrainzMBIDNegativeTTL).Err()
		}
		return req
	}

	req.RecordingMBID = strings.TrimSpace(resp.RecordingMBID)
	req.ReleaseMBID = cmp.Or(req.ReleaseMBID, strings.TrimSpace(resp.ReleaseMBID))
	if len(req.ArtistMBIDs) == 0 && len(resp.ArtistMBIDs) > 0 {
		req.ArtistMBIDs = resp.ArtistMBIDs
	}

	if a.redisClient != nil {
		if encoded, mErr := json.Marshal(cachedMBIDLookup{
			RecordingMBID: req.RecordingMBID,
			ReleaseMBID:   strings.TrimSpace(resp.ReleaseMBID),
			ArtistMBIDs:   resp.ArtistMBIDs,
		}); mErr == nil {
			_ = a.redisClient.Set(ctx, cacheKey, string(encoded), listenBrainzMBIDCacheTTL).Err()
		}
	}
	return req
}

func listenBrainzFavoriteCacheKey(recordingMBID string) string {
	return fmt.Sprintf("cache:isFavorite:listenbrainz:%s", recordingMBID)
}

func toListenBrainzMetadata(req TrackPayload) listenbrainz.TrackMetadata {
	var durationMs int64
	if req.DurationSec > 0 {
		durationMs = req.DurationSec * 1000
	}
	return listenbrainz.TrackMetadata{
		ArtistName:  strings.TrimSpace(req.Artist),
		TrackName:   strings.TrimSpace(req.Track),
		ReleaseName: strings.TrimSpace(req.Album),
		AdditionalInfo: &listenbrainz.AdditionalInfo{
			RecordingMBID:           strings.TrimSpace(req.RecordingMBID),
			ReleaseMBID:             strings.TrimSpace(req.ReleaseMBID),
			ReleaseGroupMBID:        strings.TrimSpace(req.ReleaseGroupMBID),
			ArtistMBIDs:             req.ArtistMBIDs,
			TrackNumber:             req.TrackNumber,
			DiscNumber:              req.DiscNumber,
			DurationMs:              durationMs,
			MediaPlayer:             strings.TrimSpace(req.MediaPlayer),
			SubmissionClient:        submissionClientName,
			SubmissionClientVersion: submissionClientVersion,
		},
	}
}

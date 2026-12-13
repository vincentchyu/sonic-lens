package insight

import (
	"cmp"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/core/lyrics"
	coreredis "github.com/vincentchyu/sonic-lens/core/redis"
	"github.com/vincentchyu/sonic-lens/core/telemetry"
	"github.com/vincentchyu/sonic-lens/core/websocket"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

const (
	lyricsAsyncFetchTimeout      = 45 * time.Second
	lyricsNotFoundCacheTTL       = 7 * 24 * time.Hour
	lyricsFailedCacheTTL         = 3 * time.Minute
	lyricsNegativeRedisTimeout   = 2 * time.Second
	lyricsNegativeRedisKeyPrefix = "lyrics:negative:"
)

var broadcastTrackLyricsUpdate = websocket.BroadcastTrackLyricsUpdate

type lyricsNegativeEntry struct {
	status    common.TrackLyricsFetchStatus
	errMsg    string
	expiresAt time.Time
}

type lyricsNegativeStore interface {
	Get(ctx context.Context, key string) (lyricsNegativeEntry, bool, error)
	Set(ctx context.Context, key string, entry lyricsNegativeEntry, ttl time.Duration) error
	Delete(ctx context.Context, key string) error
}

type lyricsNegativeRedisPayload struct {
	Status        common.TrackLyricsFetchStatus `json:"status"`
	ErrMsg        string                        `json:"err_msg,omitempty"`
	ExpiresAtUnix int64                         `json:"expires_at_unix,omitempty"`
}

type redisLyricsNegativeStore struct{}

func newRedisLyricsNegativeStore() lyricsNegativeStore {
	return &redisLyricsNegativeStore{}
}

func (s *redisLyricsNegativeStore) redisKey(key string) string {
	sum := sha1.Sum([]byte(key))
	return lyricsNegativeRedisKeyPrefix + hex.EncodeToString(sum[:])
}

func (s *redisLyricsNegativeStore) Get(ctx context.Context, key string) (lyricsNegativeEntry, bool, error) {
	client := coreredis.GetRedisClient()
	if client == nil {
		return lyricsNegativeEntry{}, false, nil
	}

	readCtx, cancel := context.WithTimeout(ctx, lyricsNegativeRedisTimeout)
	defer cancel()

	raw, err := client.Get(readCtx, s.redisKey(key)).Result()
	if err != nil {
		if errors.Is(err, goredis.Nil) {
			return lyricsNegativeEntry{}, false, nil
		}
		return lyricsNegativeEntry{}, false, err
	}

	var payload lyricsNegativeRedisPayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return lyricsNegativeEntry{}, false, err
	}
	if payload.Status == "" {
		return lyricsNegativeEntry{}, false, nil
	}

	expiresAt := time.Now().Add(lyricsFailedCacheTTL)
	if payload.ExpiresAtUnix > 0 {
		expiresAt = time.Unix(payload.ExpiresAtUnix, 0)
		if time.Now().After(expiresAt) {
			return lyricsNegativeEntry{}, false, nil
		}
	}

	return lyricsNegativeEntry{
		status:    payload.Status,
		errMsg:    payload.ErrMsg,
		expiresAt: expiresAt,
	}, true, nil
}

func (s *redisLyricsNegativeStore) Set(ctx context.Context, key string, entry lyricsNegativeEntry, ttl time.Duration) error {
	client := coreredis.GetRedisClient()
	if client == nil || ttl <= 0 {
		return nil
	}

	payloadBytes, err := json.Marshal(lyricsNegativeRedisPayload{
		Status:        entry.status,
		ErrMsg:        entry.errMsg,
		ExpiresAtUnix: entry.expiresAt.Unix(),
	})
	if err != nil {
		return err
	}

	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), lyricsNegativeRedisTimeout)
	defer cancel()
	return client.Set(writeCtx, s.redisKey(key), string(payloadBytes), ttl).Err()
}

func (s *redisLyricsNegativeStore) Delete(ctx context.Context, key string) error {
	client := coreredis.GetRedisClient()
	if client == nil {
		return nil
	}

	delCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), lyricsNegativeRedisTimeout)
	defer cancel()
	return client.Del(delCtx, s.redisKey(key)).Err()
}

type lyricsFetchCoordinator struct {
	mu            sync.Mutex
	inFlight      map[string]struct{}
	negativeCache map[string]lyricsNegativeEntry
	notFoundTTL   time.Duration
	failedTTL     time.Duration
	fetchTimeout  time.Duration
	store         lyricsNegativeStore
}

func newLyricsFetchCoordinator() *lyricsFetchCoordinator {
	return &lyricsFetchCoordinator{
		inFlight:      make(map[string]struct{}),
		negativeCache: make(map[string]lyricsNegativeEntry),
		notFoundTTL:   lyricsNotFoundCacheTTL,
		failedTTL:     lyricsFailedCacheTTL,
		fetchTimeout:  lyricsAsyncFetchTimeout,
		store:         newRedisLyricsNegativeStore(),
	}
}

func normalizedLyricsKey(artist, album, track string) string {
	return strings.ToLower(strings.TrimSpace(artist)) +
		"\x00" + strings.ToLower(normalizeInsightAlbumTitle(album)) +
		"\x00" + strings.ToLower(strings.TrimSpace(track))
}

func (c *lyricsFetchCoordinator) ttlForStatus(status common.TrackLyricsFetchStatus) time.Duration {
	if status == common.TrackLyricsStatusNotFound {
		return cmp.Or(c.notFoundTTL, lyricsNotFoundCacheTTL)
	}
	return cmp.Or(c.failedTTL, lyricsFailedCacheTTL)
}

func (c *lyricsFetchCoordinator) checkNegativeCache(ctx context.Context, key string) (lyricsNegativeEntry, bool) {
	if c == nil {
		return lyricsNegativeEntry{}, false
	}
	now := time.Now()
	c.mu.Lock()
	for k, entry := range c.negativeCache {
		if now.After(entry.expiresAt) {
			delete(c.negativeCache, k)
		}
	}
	entry, ok := c.negativeCache[key]
	store := c.store
	c.mu.Unlock()
	if ok {
		return entry, true
	}

	if store == nil {
		return lyricsNegativeEntry{}, false
	}
	stored, hit, err := store.Get(ctx, key)
	if err != nil {
		log.Warn(ctx, "读取歌词 Redis 负缓存失败，降级继续", zap.Error(err))
		return lyricsNegativeEntry{}, false
	}
	if !hit || time.Now().After(stored.expiresAt) {
		return lyricsNegativeEntry{}, false
	}

	c.mu.Lock()
	c.negativeCache[key] = stored
	c.mu.Unlock()
	return stored, true
}

func (c *lyricsFetchCoordinator) setNegativeCache(ctx context.Context, key string, status common.TrackLyricsFetchStatus, errMsg string) {
	if c == nil {
		return
	}
	ttl := c.ttlForStatus(status)
	if ttl <= 0 {
		return
	}
	entry := lyricsNegativeEntry{
		status:    status,
		errMsg:    errMsg,
		expiresAt: time.Now().Add(ttl),
	}
	c.mu.Lock()
	c.negativeCache[key] = entry
	store := c.store
	c.mu.Unlock()

	if store != nil {
		if err := store.Set(ctx, key, entry, ttl); err != nil {
			log.Warn(ctx, "写入歌词 Redis 负缓存失败", zap.Error(err), zap.String("status", string(status)))
		}
	}
}

func (c *lyricsFetchCoordinator) clearNegativeCache(ctx context.Context, key string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	delete(c.negativeCache, key)
	store := c.store
	c.mu.Unlock()

	if store != nil {
		if err := store.Delete(ctx, key); err != nil {
			log.Warn(ctx, "清理歌词 Redis 负缓存失败", zap.Error(err))
		}
	}
}

func (c *lyricsFetchCoordinator) tryAcquire(key string) bool {
	if c == nil {
		return true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.inFlight[key]; exists {
		return false
	}
	c.inFlight[key] = struct{}{}
	return true
}

func (c *lyricsFetchCoordinator) release(key string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.inFlight, key)
}

// GetLyricsAsync 优先从数据库返回歌词；未命中时单飞触发后台异步抓取并在完成后广播 WebSocket 通知。
func (s *serviceImpl) GetLyricsAsync(
	ctx context.Context, artist, album, track string, trackNumber, discNumber int8, force bool,
) (*GetLyricsResult, error) {
	artist = strings.TrimSpace(artist)
	album = normalizeInsightAlbumTitle(album)
	track = strings.TrimSpace(track)

	if artist == "" || track == "" {
		return nil, errors.New("artist 和 track 不能为空")
	}

	if s.lyricsCoordinator == nil {
		s.lyricsCoordinator = newLyricsFetchCoordinator()
	}

	lookup := s.buildTrackLyricsLookup(ctx, artist, album, track, trackNumber, discNumber)
	key := normalizedLyricsKey(artist, album, track)

	if !force {
		if lyricsData, err := model.GetTrackLyricsByLookup(ctx, lookup); err == nil && lyricsData != nil && strings.TrimSpace(lyricsData.LyricsOriginal) != "" {
			s.normalizeSyncedTrackLyrics(ctx, lyricsData)
			log.Info(
				ctx,
				"获取歌词命中数据库缓存",
				zap.String("artist", artist),
				zap.String("album", album),
				zap.String("track", track),
			)
			return &GetLyricsResult{
				Lyrics: lyricsData,
				Status: common.TrackLyricsStatusReady,
			}, nil
		}

		if neg, hit := s.lyricsCoordinator.checkNegativeCache(ctx, key); hit {
			log.Info(
				ctx,
				"获取歌词命中分级负缓存",
				zap.String("artist", artist),
				zap.String("album", album),
				zap.String("track", track),
				zap.String("status", string(neg.status)),
			)
			return &GetLyricsResult{
				Status: neg.status,
			}, nil
		}
	} else {
		s.lyricsCoordinator.clearNegativeCache(ctx, key)
	}

	if !s.lyricsCoordinator.tryAcquire(key) {
		log.Info(
			ctx,
			"歌词已在后台抓取中，复用单飞任务",
			zap.String("artist", artist),
			zap.String("album", album),
			zap.String("track", track),
		)
		return &GetLyricsResult{
			Status: common.TrackLyricsStatusPending,
		}, nil
	}

	log.Info(
		ctx,
		"数据库未命中歌词，已投递后台异步抓取任务",
		zap.String("artist", artist),
		zap.String("album", album),
		zap.String("track", track),
		zap.Bool("force", force),
	)

	telemetry.GoSafeDetached(
		ctx, "insight.lyrics.fetch", func(asyncCtx context.Context) {
			defer s.lyricsCoordinator.release(key)

			timeout := s.lyricsCoordinator.fetchTimeout
			if timeout <= 0 {
				timeout = lyricsAsyncFetchTimeout
			}
			fetchCtx, cancel := context.WithTimeout(asyncCtx, timeout)
			defer cancel()

			s.executeAsyncLyricsFetch(fetchCtx, lookup, key, artist, album, track, trackNumber, discNumber, force)
		},
	)

	return &GetLyricsResult{
		Status: common.TrackLyricsStatusPending,
	}, nil
}

func (s *serviceImpl) executeAsyncLyricsFetch(
	ctx context.Context,
	lookup model.TrackLyricsLookup,
	key, artist, album, track string,
	trackNumber, discNumber int8,
	force bool,
) {
	lyricsText, source, fetchErr := s.fetchLyricsFromProviders(ctx, artist, album, track)
	if fetchErr != nil {
		log.Warn(
			ctx,
			"后台异步获取歌词失败",
			zap.String("artist", artist),
			zap.String("album", album),
			zap.String("track", track),
			zap.Error(fetchErr),
		)
		s.lyricsCoordinator.setNegativeCache(ctx, key, common.TrackLyricsStatusFailed, fetchErr.Error())
		broadcastTrackLyricsUpdate(
			ctx,
			&websocket.WsTrackLyricsUpdateData{
				Artist:      artist,
				Album:       album,
				Track:       track,
				TrackNumber: trackNumber,
				DiscNumber:  discNumber,
				Status:      common.TrackLyricsStatusFailed,
				Error:       fetchErr.Error(),
			},
		)
		return
	}

	if strings.TrimSpace(lyricsText) == "" {
		log.Info(
			ctx,
			"后台异步获取歌词为空，标记为暂无歌词",
			zap.String("artist", artist),
			zap.String("album", album),
			zap.String("track", track),
		)
		s.lyricsCoordinator.setNegativeCache(ctx, key, common.TrackLyricsStatusNotFound, "")
		broadcastTrackLyricsUpdate(
			ctx,
			&websocket.WsTrackLyricsUpdateData{
				Artist:      artist,
				Album:       album,
				Track:       track,
				TrackNumber: trackNumber,
				DiscNumber:  discNumber,
				Status:      common.TrackLyricsStatusNotFound,
			},
		)
		return
	}

	saved, saveErr := s.saveTrackLyrics(ctx, lookup, artist, album, track, lyricsText, source, force)
	if saveErr != nil {
		log.Warn(ctx, "后台异步保存歌词失败", zap.Error(saveErr))
	}
	s.lyricsCoordinator.clearNegativeCache(ctx, key)

	synced := lyrics.IsSyncedLRC(lyricsText)
	if saved != nil {
		synced = saved.Synced
	}

	log.Info(
		ctx,
		"后台异步获取歌词完成并广播通知",
		zap.String("artist", artist),
		zap.String("album", album),
		zap.String("track", track),
		zap.String("source", source),
		zap.Bool("has_lrc", synced),
	)
	broadcastTrackLyricsUpdate(
		ctx,
		&websocket.WsTrackLyricsUpdateData{
			Artist:      artist,
			Album:       album,
			Track:       track,
			TrackNumber: trackNumber,
			DiscNumber:  discNumber,
			Status:      common.TrackLyricsStatusReady,
			Lyrics:      lyricsText,
			HasLRC:      synced,
			Source:      source,
		},
	)
}

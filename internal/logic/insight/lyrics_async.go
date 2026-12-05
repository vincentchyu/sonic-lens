package insight

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/core/lyrics"
	"github.com/vincentchyu/sonic-lens/core/telemetry"
	"github.com/vincentchyu/sonic-lens/core/websocket"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

const (
	lyricsAsyncFetchTimeout = 45 * time.Second
	lyricsNegativeCacheTTL  = 60 * time.Second
)

var broadcastTrackLyricsUpdate = websocket.BroadcastTrackLyricsUpdate

type lyricsNegativeEntry struct {
	status    common.TrackLyricsFetchStatus
	errMsg    string
	expiresAt time.Time
}

type lyricsFetchCoordinator struct {
	mu            sync.Mutex
	inFlight      map[string]struct{}
	negativeCache map[string]lyricsNegativeEntry
	negativeTTL   time.Duration
	fetchTimeout  time.Duration
}

func newLyricsFetchCoordinator() *lyricsFetchCoordinator {
	return &lyricsFetchCoordinator{
		inFlight:      make(map[string]struct{}),
		negativeCache: make(map[string]lyricsNegativeEntry),
		negativeTTL:   lyricsNegativeCacheTTL,
		fetchTimeout:  lyricsAsyncFetchTimeout,
	}
}

func normalizedLyricsKey(artist, album, track string) string {
	return strings.ToLower(strings.TrimSpace(artist)) +
		"\x00" + strings.ToLower(strings.TrimSpace(album)) +
		"\x00" + strings.ToLower(strings.TrimSpace(track))
}

func (c *lyricsFetchCoordinator) checkNegativeCache(key string) (lyricsNegativeEntry, bool) {
	if c == nil {
		return lyricsNegativeEntry{}, false
	}
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()

	for k, entry := range c.negativeCache {
		if now.After(entry.expiresAt) {
			delete(c.negativeCache, k)
		}
	}
	entry, ok := c.negativeCache[key]
	if !ok {
		return lyricsNegativeEntry{}, false
	}
	return entry, true
}

func (c *lyricsFetchCoordinator) setNegativeCache(key string, status common.TrackLyricsFetchStatus, errMsg string) {
	if c == nil || c.negativeTTL <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.negativeCache[key] = lyricsNegativeEntry{
		status:    status,
		errMsg:    errMsg,
		expiresAt: time.Now().Add(c.negativeTTL),
	}
}

func (c *lyricsFetchCoordinator) clearNegativeCache(key string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.negativeCache, key)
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
	album = strings.TrimSpace(album)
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

		if neg, hit := s.lyricsCoordinator.checkNegativeCache(key); hit {
			log.Info(
				ctx,
				"获取歌词命中短期负缓存",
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
		s.lyricsCoordinator.clearNegativeCache(key)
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
		s.lyricsCoordinator.setNegativeCache(key, common.TrackLyricsStatusFailed, fetchErr.Error())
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
		s.lyricsCoordinator.setNegativeCache(key, common.TrackLyricsStatusNotFound, "")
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
	s.lyricsCoordinator.clearNegativeCache(key)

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

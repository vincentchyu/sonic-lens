package scrobbler

import (
	"context"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/artwork"
	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/core/objectstorage"
	"github.com/vincentchyu/sonic-lens/core/telemetry"
	"github.com/vincentchyu/sonic-lens/core/websocket"
	artworklogic "github.com/vincentchyu/sonic-lens/internal/logic/artwork"
	"github.com/vincentchyu/sonic-lens/internal/logic/track"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

var (
	resolveArtworkFn   = (*BasePlayerChecker).resolveArtwork
	ensureAlbumCoverFn = artworklogic.EnsureAlbumCover
)

// NewBasePlayerChecker 创建基础播放器检查器
func NewBasePlayerChecker(
	controller common.PlayerController,
	source common.PlayerType,
	pushCount *atomic.Uint32,
	atomicPlaying *atomic.Bool,
	currentPlayingCache *sync.Map,
	trackService track.TrackService,
) *BasePlayerChecker {
	return &BasePlayerChecker{
		controller:          controller,
		source:              source,
		defaultSleep:        time.Second * defaultSleep,
		longSleep:           time.Second * longSleep,
		checkCount:          checkCount,
		percentScrobble:     percentScrobble,
		scrobbledTracks:     make(map[string]bool),
		nowPlayingCh:        make(chan nowPlayingTask, 1),
		scrobbleCh:          make(chan scrobbleTask, scrobbleQueueSize),
		wakeCh:              make(chan struct{}, 1),
		workerStopCh:        make(chan struct{}),
		healthChannels:      newInitialHealthChannels(),
		pushCount:           pushCount,
		atomicPlaying:       atomicPlaying,
		currentPlayingCache: currentPlayingCache,
		trackService:        trackService,
	}
}

func (b *BasePlayerChecker) attachSharedPlaybackState(
	pausedCache *sync.Map,
	lastActive *atomic.Pointer[common.PlayerType],
) {
	if b == nil {
		return
	}
	b.pausedPlayingCache = pausedCache
	b.lastActiveSource = lastActive
}

// TriggerImmediateCheck 唤醒处于等待或慢轮询的检查器，立即执行一次状态采集与推送对账。
func (b *BasePlayerChecker) TriggerImmediateCheck() {
	if b == nil || b.wakeCh == nil {
		return
	}
	select {
	case b.wakeCh <- struct{}{}:
	default:
	}
}

func newInitialHealthChannels() map[string]*AsyncChannelHealth {
	return map[string]*AsyncChannelHealth{
		asyncChannelArtwork:    {Channel: asyncChannelArtwork},
		asyncChannelFavorite:   {Channel: asyncChannelFavorite},
		asyncChannelNowPlaying: {Channel: asyncChannelNowPlaying},
		asyncChannelScrobble:   {Channel: asyncChannelScrobble},
	}
}

func (b *BasePlayerChecker) buildTrackMetadata(playerInfo common.PlayerInfoHandler) model.TrackMetadata {
	metadata := model.TrackMetadata{
		AlbumArtist:         playerInfo.GetAlbumArtist(),
		AlbumSubtitle:       playerInfo.GetAlbumSubtitle(),
		TrackNumber:         int8(playerInfo.GetTrackNumber()),
		Duration:            playerInfo.GetDuration(),
		Genre:               playerInfo.GetGenre(),
		Composer:            playerInfo.GetComposer(),
		ReleaseDate:         playerInfo.GetReleaseDate(),
		OriginalReleaseDate: playerInfo.GetOriginalReleaseDate(),
		MusicBrainzID:       playerInfo.GetMusicBrainzID(),
		Source:              playerInfo.GetSource(),
		BundleID:            playerInfo.GetBundleID(),
		UniqueID:            playerInfo.GetUniqueID(),
		DiscNumber:          playerInfo.GetDiscNumber(),
		PlayerType:          string(b.source),
	}
	if metadata.Source == "" {
		metadata.Source = string(b.source)
	}

	metadata.Confidence = common.TrackMetadataConfidenceMedium
	switch b.source {
	case common.PlayerAudirvana:
		metadata.Confidence = common.TrackMetadataConfidenceHigh
	case common.PlayerRoon, common.PlayerFoobar2000, common.PlayerNetEase:
		metadata.Confidence = common.TrackMetadataConfidenceLow
	case common.PlayerAppleMusic:
		metadata.Confidence = b.appleMusicMetadataConfidence(playerInfo)
	}

	if appleInfo, ok := playerInfo.(*AppleMusicTrackInfoWrapper); ok && appleInfo != nil && appleInfo.TrackInfo != nil {
		metadata.ReleaseYear = appleInfo.Year
	}
	if audirvanaInfo, ok := playerInfo.(*AudirvanaTrackInfoWrapper); ok && audirvanaInfo != nil {
		audirvanaInfo.populateAlbumMetadata(&metadata)
	}

	return metadata
}

func (b *BasePlayerChecker) appleMusicMetadataConfidence(
	playerInfo common.PlayerInfoHandler,
) common.TrackMetadataConfidence {
	appleInfo, ok := playerInfo.(*AppleMusicTrackInfoWrapper)
	if !ok || appleInfo == nil || appleInfo.TrackInfo == nil {
		return common.TrackMetadataConfidenceMedium
	}

	kind := strings.TrimSpace(strings.ToLower(appleInfo.Kind))
	switch {
	case strings.Contains(kind, "保真"), strings.Contains(kind, "lossless"), strings.Contains(
		kind, "wav",
	), strings.Contains(kind, "aiff"), strings.Contains(kind, "mpeg"):
		return common.TrackMetadataConfidenceHigh
	case strings.Contains(kind, "apple music aac"):
		return common.TrackMetadataConfidenceMedium
	case kind == "":
		return common.TrackMetadataConfidenceLow
	default:
		return common.TrackMetadataConfidenceMedium
	}
}

// CheckPlayingTrack 基础播放检查主循环
func (b *BasePlayerChecker) CheckPlayingTrack(ctx context.Context, stop <-chan struct{}) {
	b.ensureWorkersStarted()
	b.timer = time.NewTicker(b.defaultSleep)
	defer b.timer.Stop()
	defer b.endCurrentTrackPlaybackSpan()
	defer b.stopWorkers()

	b.tmpCount = 0
	b.previousTrack = ""
	b.previousPosition = 0
	b.currentTrackCtx = nil
	b.currentTrackSpan = nil
	b.currentTrackSpanKey = ""

	b.stateMu.Lock()
	b.currentTrack = ""
	b.currentArtURL = ""
	b.currentArtMime = ""
	b.currentArtObjectKey = ""
	b.currentArtTrackKey = ""
	b.currentArtResolved = false
	b.currentAlbumID = 0
	b.artworkInFlightCount = 0
	b.artworkInFlightSessionSeq = 0
	b.artworkNextRetryAt = time.Time{}
	b.currentFavorite = track.TrackFavoriteProjection{}
	b.currentFavoriteKey = ""
	b.favoriteKnown = false
	b.favoriteInFlightCount = 0
	b.favoriteInFlightSessionSeq = 0
	b.favoriteInFlightStartedAt = time.Time{}
	b.favoriteProbedSessionSeq = 0
	b.controllerFavoriteValue = false
	b.controllerFavoriteCheckedAt = time.Time{}
	b.controllerFavoriteTrackKey = ""
	b.activePlaying = false
	b.latestWsInfo = nil
	b.pausedWsInfo = nil
	b.stateMu.Unlock()

	if b.wakeCh == nil {
		b.wakeCh = make(chan struct{}, 1)
	}

	var eventCh <-chan struct{}
	if ed, ok := b.controller.(eventDrivenPlayerController); ok {
		var stopController func()
		eventCh, stopController = ed.Start(ctx)
		if stopController != nil {
			defer stopController()
		}
	}

	b.trackChanged = true // 第一次启动
	for {
		select {
		case <-b.wakeCh:
			if b.isLongCheck {
				b.isLongCheck = false
				b.timer.Reset(b.defaultSleep)
			}
			b.tmpCount = 0
			b.checkCycle(ctx)
		case <-eventCh:
			if b.isLongCheck {
				b.isLongCheck = false
				b.timer.Reset(b.defaultSleep)
			}
			b.tmpCount = 0
			b.checkCycle(ctx)
		case <-b.timer.C:
			b.checkCycle(ctx)
		case <-stop:
			log.Info(ctx, string(b.source)+" check playing track exit")
			return
		}
	}
}

// checkCycle 执行一次检查周期
func (b *BasePlayerChecker) checkCycle(ctx context.Context) {
	// Start a new span for this check cycle
	/*	ctx, span := telemetry.StartSpanForTracerName(
			ctx, _TracerName, string(b.source)+"_CheckPlayingTrack",
		)
		defer span.End()*/

	log.Debug(ctx, string(b.source)+" Checking playing track..."+time.Now().String())

	// 我觉得这里做的监控就几件事 检查新的信息 信息是什么触发上报，提供上下文数据 仅此而已
	b.tmpCount++
	if b.tmpCount > b.checkCount && !b.isLongCheck { // 检查100次依旧没有播放检查轮训放大到60秒
		b.timer.Reset(b.longSleep)
		b.isLongCheck = true
		log.Info(
			ctx, string(b.source)+"检查100次依旧没有播放检查轮训放大到60秒",
			zap.Uint32("共计上传歌曲标记", b.pushCount.Load()),
		)
	}
	if b.isLongCheck {
		log.Info(ctx, string(b.source)+"60秒检查", zap.Uint32("共计上传歌曲标记", b.pushCount.Load()))
	}

	var running bool
	var state string
	var playerInfo common.PlayerInfoHandler
	if sc, ok := b.controller.(snapshotPlayerController); ok {
		var snapErr error
		running, state, playerInfo, snapErr = sc.Snapshot(ctx)
		if snapErr != nil {
			log.Debug(ctx, string(b.source)+" 获取播放器快照失败", zap.Error(snapErr))
		}
		log.Debug(ctx, string(b.source)+" 程序运行与播放状态", zap.Bool("running", running), zap.String("state", state))
	} else {
		running = b.controller.IsRunning(ctx)
		log.Debug(ctx, string(b.source)+" 程序运行是否运行", zap.Bool("running", running))
		if running {
			state, _ = b.controller.GetState(ctx)
			log.Debug(ctx, string(b.source)+" 播放状态", zap.Any("state", state))
			if state == common.PlayerStatePlaying {
				playerInfo = b.controller.GetNowPlayingTrackInfo(ctx)
			}
		}
	}

	if running {
		if state == common.PlayerStatePlaying {
			if b.isLongCheck || b.tmpCount > b.checkCount {
				b.isLongCheck = false
				b.timer.Reset(b.defaultSleep)
			}
			b.tmpCount = 0
			if playerInfo == nil {
				log.Warn(ctx, string(b.source)+" 当前处于播放态但未获取到曲目信息")
			}
		} else if state == common.PlayerStatePaused {
			playerInfo = nil
			b.stateMu.Lock()
			alreadyPaused := b.pausedWsInfo != nil
			b.stateMu.Unlock()
			_, playingCached := b.currentPlayingCache.Load(b.source)
			if playingCached || !alreadyPaused && b.hasCachedTrackForPause() {
				log.Info(ctx, string(b.source)+" 检测到播放已暂停", zap.String("state", state))
				b.handlePauseEvent(ctx)
			}
		} else {
			playerInfo = nil
			if b.clearCachedPlaybackState() {
				log.Info(ctx, string(b.source)+" 检测到播放已停止", zap.String("state", state))
				b.handleStopEvent(ctx)
			}
		}
	} else {
		playerInfo = nil
		if b.clearCachedPlaybackState() {
			log.Info(ctx, string(b.source)+" 检测到播放器已退出")
			b.handleStopEvent(ctx)
		}
	}

	if playerInfo != nil {
		// todo 怎么解耦 现在只是暂时拆去service，后续考虑异步分发
		b.processPlayingTrack(ctx, playerInfo)
	}
}

func (b *BasePlayerChecker) hasCachedTrackForPause() bool {
	b.stateMu.Lock()
	defer b.stateMu.Unlock()
	return b.latestWsInfo != nil
}

func (b *BasePlayerChecker) clearCachedPlaybackState() bool {
	_, playingCached := b.currentPlayingCache.Load(b.source)
	if playingCached {
		b.currentPlayingCache.Delete(b.source)
	}
	pausedCached := false
	if b.pausedPlayingCache != nil {
		_, pausedCached = b.pausedPlayingCache.Load(b.source)
		if pausedCached {
			b.pausedPlayingCache.Delete(b.source)
		}
	}
	b.stateMu.Lock()
	hadLocalSnapshot := b.latestWsInfo != nil || b.pausedWsInfo != nil
	b.stateMu.Unlock()
	return playingCached || pausedCached || hadLocalSnapshot
}

func (b *BasePlayerChecker) hasOtherActivePlaying() bool {
	for _, src := range []common.PlayerType{
		common.PlayerAudirvana,
		common.PlayerFoobar2000,
		common.PlayerNetEase,
		common.PlayerRoon,
		common.PlayerAppleMusic,
	} {
		if src == b.source {
			continue
		}
		if _, ok := b.currentPlayingCache.Load(src); ok {
			return true
		}
	}
	return false
}

func (b *BasePlayerChecker) findOtherPausedSnapshot() *websocket.WsInfo {
	if b.pausedPlayingCache == nil {
		return nil
	}
	if b.lastActiveSource != nil {
		if ptr := b.lastActiveSource.Load(); ptr != nil && *ptr != "" && *ptr != b.source {
			if raw, ok := b.pausedPlayingCache.Load(*ptr); ok {
				if info, ok := raw.(*websocket.WsInfo); ok && info != nil {
					return cloneWsInfo(info)
				}
			}
		}
	}
	for _, src := range []common.PlayerType{
		common.PlayerAppleMusic,
		common.PlayerAudirvana,
		common.PlayerRoon,
		common.PlayerNetEase,
		common.PlayerFoobar2000,
	} {
		if src == b.source {
			continue
		}
		if raw, ok := b.pausedPlayingCache.Load(src); ok {
			if info, ok := raw.(*websocket.WsInfo); ok && info != nil {
				return cloneWsInfo(info)
			}
		}
	}
	return nil
}

// handlePauseEvent 处理暂停事件：保留最近曲目与快照并向外广播 paused，供客户端冻结进度并在二次触发时恢复。
func (b *BasePlayerChecker) handlePauseEvent(ctx context.Context) {
	pauseCtx := ctx
	if b.currentTrackCtx != nil {
		pauseCtx = b.currentTrackCtx
	}

	var cachedPlaying *websocket.WsInfo
	if raw, ok := b.currentPlayingCache.Load(b.source); ok {
		if ws, ok := raw.(*websocket.WsInfo); ok && ws != nil {
			cachedPlaying = cloneWsInfo(ws)
		}
		b.currentPlayingCache.Delete(b.source)
	}

	b.stateMu.Lock()
	b.sessionSeq++
	b.activePlaying = false
	var pausedWS *websocket.WsInfo
	switch {
	case b.latestWsInfo != nil:
		pausedWS = cloneWsInfo(b.latestWsInfo)
	case cachedPlaying != nil:
		pausedWS = cloneWsInfo(cachedPlaying)
	default:
		pausedWS = &websocket.WsInfo{Source: string(b.source)}
	}
	pausedWS.Type = "paused"
	pausedWS.Source = string(b.source)
	b.pausedWsInfo = cloneWsInfo(pausedWS)
	b.stateMu.Unlock()

	if b.pausedPlayingCache != nil {
		b.pausedPlayingCache.Store(b.source, cloneWsInfo(pausedWS))
	}

	if !b.hasOtherActivePlaying() {
		addTrackPlaybackEvent(
			b.currentTrackSpan,
			"player_paused",
			attribute.String("player.source", string(b.source)),
		)
		websocket.BroadcastMessage(pauseCtx, pausedWS)
		b.atomicPlaying.Store(false)
		log.Info(ctx, string(b.source)+" 已广播暂停播放事件")
	}
}

// handleStopEvent 处理停止事件
func (b *BasePlayerChecker) handleStopEvent(ctx context.Context) {
	stopCtx := ctx
	if b.currentTrackCtx != nil {
		stopCtx = b.currentTrackCtx
	}

	// 先推进会话世代并清空活跃播放快照，阻断任何在途异步回调误推 now_playing
	b.stateMu.Lock()
	b.sessionSeq++
	b.activePlaying = false
	b.latestWsInfo = nil
	b.pausedWsInfo = nil
	b.stateMu.Unlock()

	if b.pausedPlayingCache != nil {
		b.pausedPlayingCache.Delete(b.source)
	}

	// 如果没有其他播放器在播放，则检查是否还有其他处于暂停态的监听源
	if !b.hasOtherActivePlaying() {
		if otherPaused := b.findOtherPausedSnapshot(); otherPaused != nil {
			websocket.BroadcastMessage(stopCtx, otherPaused)
			b.atomicPlaying.Store(false)
			log.Info(
				ctx, string(b.source)+" 已停止，保留其他暂停中监听源状态",
				zap.String("paused_source", otherPaused.Source),
			)
		} else {
			addTrackPlaybackEvent(
				b.currentTrackSpan,
				"player_stopped",
				attribute.String("player.source", string(b.source)),
			)
			websocket.BroadcastMessage(
				stopCtx,
				&websocket.WsInfo{
					Type:   "stop",
					Source: string(b.source),
				},
			)
			b.atomicPlaying.Store(false)
			log.Info(ctx, string(b.source)+" 已广播停止播放事件")
		}
	}

	b.endCurrentTrackPlaybackSpan()
}

// processPlayingTrack 处理正在播放的曲目：热路径仅依赖本地状态秒级推送，重 IO 副作用全量异步解耦。
func (b *BasePlayerChecker) processPlayingTrack(ctx context.Context, playerInfo common.PlayerInfoHandler) {
	b.ensureWorkersStarted()

	trackKey := b.buildCurrentTrackKey(playerInfo)
	trackRestarted := b.didTrackRestart(playerInfo, trackKey)
	trackChanged := trackKey != b.previousTrack || trackRestarted || !b.hasActiveTrackPlaybackSpan(trackKey)
	trackCtx := b.ensureTrackPlaybackContext(ctx, trackKey, trackChanged)

	if trackChanged {
		delete(b.scrobbledTracks, b.previousTrack)
		if trackRestarted {
			delete(b.scrobbledTracks, trackKey)
		}
		b.now = time.Now()
		log.Info(
			trackCtx, string(b.source)+"NowPlayingTrackInfo", zap.Any("playerInfo", playerInfo),
		)
	}

	snapshot, sessionSeq, wsInfo := b.prepareLocalPlayingSnapshot(playerInfo, trackKey, trackChanged)

	setTrackPlaybackSpanAttributes(b.currentTrackSpan, b.source, snapshot)

	// 热路径第一时间更新本地缓存并广播 now_playing，绝不等待 Last.fm / 对象存储 / AppleScript
	if b.pausedPlayingCache != nil {
		b.pausedPlayingCache.Delete(b.source)
	}
	b.currentPlayingCache.Store(b.source, wsInfo)
	if b.lastActiveSource != nil {
		b.lastActiveSource.Store(new(b.source))
	}
	b.atomicPlaying.Store(true)
	websocket.BroadcastMessage(trackCtx, wsInfo)

	if snapshot.trackChanged {
		addTrackPlaybackEvent(
			b.currentTrackSpan,
			"track_started",
			attribute.String("track.title", snapshot.playerInfo.GetTitle()),
			attribute.String("track.artist", snapshot.playerInfo.GetArtist()),
			attribute.String("track.album", snapshot.playerInfo.GetAlbum()),
		)
		b.enqueueNowPlayingStarted(trackCtx, sessionSeq, snapshot)
	}

	// 异步单飞解析封面与收藏状态；完成后若仍在同一播放会话则 patch 最新快照并补推 now_playing
	b.dispatchArtworkResolve(trackCtx, playerInfo, trackKey, sessionSeq, trackChanged)
	b.dispatchFavoriteProbe(trackCtx, snapshot, sessionSeq)

	if snapshot.reachedScrobbleThreshold {
		b.enqueueTrackScrobble(trackCtx, snapshot)
	}

	b.previousTrack = snapshot.trackKey
	b.previousPosition = snapshot.position
}

func (b *BasePlayerChecker) prepareLocalPlayingSnapshot(
	playerInfo common.PlayerInfoHandler,
	trackKey string,
	trackChanged bool,
) (playingTrackSnapshot, uint64, *websocket.WsInfo) {
	if audirvanaInfo, ok := playerInfo.(*AudirvanaTrackInfoWrapper); ok {
		audirvanaInfo.LogResolvedPosition(context.Background())
	}

	b.trackChanged = trackChanged
	position := playerInfo.GetPosition()
	duration := playerInfo.GetDuration()
	metadata := b.buildTrackMetadata(playerInfo)

	b.stateMu.Lock()
	b.currentTrack = trackKey
	if trackChanged {
		b.sessionSeq++
		if b.currentArtTrackKey != trackKey {
			b.currentArtURL = ""
			b.currentArtMime = ""
			b.currentArtObjectKey = ""
			b.currentArtTrackKey = trackKey
			b.currentArtResolved = false
			b.currentAlbumID = 0
			b.artworkNextRetryAt = time.Time{}
		}
		b.currentFavorite = track.TrackFavoriteProjection{}
		b.currentFavoriteKey = ""
		b.favoriteKnown = false
		b.favoriteProbedSessionSeq = 0
		b.controllerFavoriteValue = false
		b.controllerFavoriteCheckedAt = time.Time{}
		b.controllerFavoriteTrackKey = ""
	}
	b.activePlaying = true
	b.pausedWsInfo = nil
	sessionSeq := b.sessionSeq

	coverArtURL := ""
	coverArtMime := ""
	coverArtObjectKey := ""
	var albumID int64
	if b.currentArtTrackKey == trackKey {
		coverArtURL = b.currentArtURL
		coverArtMime = b.currentArtMime
		coverArtObjectKey = b.currentArtObjectKey
		albumID = b.currentAlbumID
	}

	favoriteState := defaultFavoriteProjection()
	if b.favoriteKnown && b.currentFavoriteKey == trackKey {
		favoriteState = b.currentFavorite
	}

	metadata.CoverArtURL = coverArtURL
	metadata.CoverArtMime = coverArtMime
	metadata.CoverArtObjectKey = coverArtObjectKey

	displayAlbum, aliasAlbumID := resolveDisplayAlbumForPlayerInfo(playerInfo)
	if albumID == 0 && aliasAlbumID > 0 {
		albumID = aliasAlbumID
	}

	wsInfo := &websocket.WsInfo{
		Type:   "now_playing",
		Source: string(b.source),
		Data: websocket.WsTrackData{
			Title:             playerInfo.GetTitle(),
			Album:             displayAlbum,
			AlbumID:           albumID,
			AlbumSubtitle:     playerInfo.GetAlbumSubtitle(),
			Artist:            playerInfo.GetArtist(),
			AppleMusic:        favoriteState.AppleMusic,
			LastFM:            favoriteState.LastFM,
			ListenBrainz:      favoriteState.ListenBrainz,
			AppleMusicState:   favoriteState.AppleMusicState,
			LastFMState:       favoriteState.LastFMState,
			ListenBrainzState: favoriteState.ListenBrainzState,
			ProviderFavorites: favoriteState.ProviderFavorites,
			FavoriteState:     favoriteState.FavoriteState,
			Duration:          duration,
			Position:          int64(position),
			PositionMs:        int64(math.Round(position * 1000)),
			SampleRate:        playerInfo.GetSampleRate(),
			TrackNumber:       int8(playerInfo.GetTrackNumber()),
			DiscNumber:        int8(playerInfo.GetDiscNumber()),
			Genre:             playerInfo.GetGenre(),
			CoverArtURL:       coverArtURL,
			CoverArtMime:      coverArtMime,
			Confidence:        metadata.Confidence,
			PlayerInfoHandler: playerInfo,
		},
	}
	b.latestWsInfo = cloneWsInfo(wsInfo)
	b.stateMu.Unlock()

	snapshot := playingTrackSnapshot{
		playerInfo:        playerInfo,
		metadata:          metadata,
		trackKey:          trackKey,
		position:          position,
		duration:          duration,
		trackChanged:      trackChanged,
		coverArtURL:       coverArtURL,
		coverArtMime:      coverArtMime,
		coverArtObjectKey: coverArtObjectKey,
	}
	if duration > 0 {
		snapshot.reachedScrobbleThreshold = position/float64(duration) > b.percentScrobble &&
			!b.scrobbledTracks[trackKey]
	}
	snapshot.traceID, snapshot.rootSpanID, snapshot.traceSampled = b.currentTrackTraceContext()
	return snapshot, sessionSeq, wsInfo
}

func defaultFavoriteProjection() track.TrackFavoriteProjection {
	return track.TrackFavoriteProjection{
		AppleMusicState:   common.TrackFavoriteStateNotFavorited,
		LastFMState:       common.TrackFavoriteStateNotFavorited,
		ListenBrainzState: common.TrackFavoriteStateNotFavorited,
		FavoriteState:     common.TrackFavoriteStateNotFavorited,
	}
}

func cloneWsInfo(src *websocket.WsInfo) *websocket.WsInfo {
	if src == nil {
		return nil
	}
	cloned := *src
	return &cloned
}

func (b *BasePlayerChecker) ensureWorkersStarted() {
	b.workerOnce.Do(
		func() {
			if b.nowPlayingCh == nil {
				b.nowPlayingCh = make(chan nowPlayingTask, 1)
			}
			if b.scrobbleCh == nil {
				b.scrobbleCh = make(chan scrobbleTask, scrobbleQueueSize)
			}
			if b.workerStopCh == nil {
				b.workerStopCh = make(chan struct{})
			}
			b.stateMu.Lock()
			if b.healthChannels == nil {
				b.healthChannels = newInitialHealthChannels()
			}
			b.stateMu.Unlock()

			b.workersWG.Add(2)
			telemetry.GoOnlySafe(
				context.Background(), func(ctx context.Context) {
					defer b.workersWG.Done()
					b.runNowPlayingWorker(ctx)
				},
			)
			telemetry.GoOnlySafe(
				context.Background(), func(ctx context.Context) {
					defer b.workersWG.Done()
					b.runScrobbleWorker(ctx)
				},
			)
		},
	)
}

func (b *BasePlayerChecker) stopWorkers() {
	b.stopOnce.Do(
		func() {
			if b.workerStopCh != nil {
				close(b.workerStopCh)
			}
		},
	)
	done := make(chan struct{})
	telemetry.GoOnlySafe(
		context.Background(), func(context.Context) {
			b.workersWG.Wait()
			close(done)
		},
	)
	timer := time.NewTimer(workerShutdownDrainTimeout)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
		log.Warn(context.Background(), string(b.source)+" 等待异步 worker 排空超时")
	}
}

func (b *BasePlayerChecker) waitAsyncIdle(timeout time.Duration) bool {
	done := make(chan struct{})
	telemetry.GoOnlySafe(
		context.Background(), func(context.Context) {
			b.asyncWG.Wait()
			close(done)
		},
	)
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-done:
		return true
	case <-timer.C:
		return false
	}
}

func (b *BasePlayerChecker) runNowPlayingWorker(ctx context.Context) {
	for {
		select {
		case <-b.workerStopCh:
			return
		case task := <-b.nowPlayingCh:
			b.executeNowPlayingTask(ctx, task)
		}
	}
}

func (b *BasePlayerChecker) executeNowPlayingTask(fallbackCtx context.Context, task nowPlayingTask) {
	defer b.asyncWG.Done()

	taskCtx := fallbackCtx
	if task.ctx != nil {
		taskCtx = context.WithoutCancel(task.ctx)
	}
	b.trackService.HandleNowPlayingStarted(taskCtx, task.input)
	b.recordAsyncSuccess(asyncChannelNowPlaying)
}

func (b *BasePlayerChecker) runScrobbleWorker(ctx context.Context) {
	for {
		select {
		case task := <-b.scrobbleCh:
			b.executeScrobbleTask(ctx, task)
		case <-b.workerStopCh:
			// 停机前尽力排空已入队的待落库 scrobble 任务，避免丢失听歌记录
			for {
				select {
				case task := <-b.scrobbleCh:
					b.executeScrobbleTask(ctx, task)
				default:
					return
				}
			}
		}
	}
}

func (b *BasePlayerChecker) executeScrobbleTask(fallbackCtx context.Context, task scrobbleTask) {
	defer b.asyncWG.Done()

	baseCtx := fallbackCtx
	if task.ctx != nil {
		baseCtx = context.WithoutCancel(task.ctx)
	}
	thresholdCtx, thresholdSpan := startPlayerTrackStageSpan(baseCtx, b.source, "handle_playback_threshold")
	result := b.trackService.HandleTrackPlaybackThreshold(thresholdCtx, task.input)
	thresholdSpan.SetAttributes(
		attribute.Float64("track.position_sec", task.position),
		attribute.Int64("track.duration_sec", task.duration),
		attribute.Bool("track.scrobbled", result.Scrobbled),
	)
	thresholdSpan.End()

	if b.pushCount != nil {
		b.pushCount.Add(1)
	}
	addTrackPlaybackEvent(
		task.trackSpan,
		"scrobble_threshold_reached",
		attribute.Bool("track.scrobbled", result.Scrobbled),
		attribute.Float64("track.position_sec", task.position),
		attribute.Int64("track.duration_sec", task.duration),
	)
	if result.Scrobbled || task.input.PlayerSource == common.PlayerFoobar2000 {
		b.recordAsyncSuccess(asyncChannelScrobble)
	} else {
		b.recordAsyncFailure(asyncChannelScrobble, "Last.fm scrobble 未完成（已保留至本地未同步列表）")
	}
	log.Info(
		thresholdCtx, string(b.source)+"标记听歌完成",
		zap.String("track", task.title),
		zap.Bool("scrobbled", result.Scrobbled),
	)
}

func (b *BasePlayerChecker) dispatchArtworkResolve(
	trackCtx context.Context,
	playerInfo common.PlayerInfoHandler,
	trackKey string,
	sessionSeq uint64,
	trackChanged bool,
) {
	now := time.Now()
	b.stateMu.Lock()
	skipArtworkResolve := b.currentArtTrackKey == trackKey && b.currentArtResolved
	skipAlbumIDResolve := b.currentArtTrackKey == trackKey && b.currentAlbumID > 0
	alreadyResolved := skipArtworkResolve && skipAlbumIDResolve
	inCooldown := !trackChanged && !b.artworkNextRetryAt.IsZero() && now.Before(b.artworkNextRetryAt)
	sameSessionInFlight := b.artworkInFlightCount > 0 && b.artworkInFlightSessionSeq == sessionSeq
	if alreadyResolved || inCooldown || b.artworkInFlightCount >= maxConcurrentArtworkResolves || sameSessionInFlight {
		b.stateMu.Unlock()
		return
	}
	b.artworkInFlightCount++
	b.artworkInFlightSessionSeq = sessionSeq
	b.stateMu.Unlock()

	b.asyncWG.Add(1)
	telemetry.GoOnlySafe(
		context.WithoutCancel(trackCtx), func(asyncCtx context.Context) {
			defer b.asyncWG.Done()
			defer func() {
				b.stateMu.Lock()
				if b.artworkInFlightCount > 0 {
					b.artworkInFlightCount--
				}
				b.stateMu.Unlock()
			}()

			resolveCtx := asyncCtx
			var resolveSpan trace.Span
			if trackChanged {
				resolveCtx, resolveSpan = startPlayerTrackStageSpan(asyncCtx, b.source, "resolve_now_playing")
			}

			var coverArtURL, coverArtMime, coverArtObjectKey string
			if !skipArtworkResolve {
				coverArtURL, coverArtMime, coverArtObjectKey = resolveArtworkFn(b, resolveCtx, playerInfo)
			}
			var albumID int64
			if !skipAlbumIDResolve {
				albumID = b.resolveNowPlayingAlbumID(resolveCtx, playerInfo)
			}

			if resolveSpan != nil {
				resolveSpan.SetAttributes(
					attribute.Bool("track.changed", trackChanged),
					attribute.Bool("track.cover_art_present", coverArtURL != ""),
					attribute.Float64("track.position_sec", playerInfo.GetPosition()),
				)
				resolveSpan.End()
			}

			var patchedWS *websocket.WsInfo
			b.stateMu.Lock()
			// 仅当会话世代、活跃状态与曲目键仍一致时才回写，防止旧歌覆盖新歌或停播后误唤醒
			if b.sessionSeq == sessionSeq && b.activePlaying && b.currentTrack == trackKey {
				b.currentArtTrackKey = trackKey
				wsUpdated := false
				if albumID > 0 {
					b.currentAlbumID = albumID
					if b.latestWsInfo != nil && b.latestWsInfo.Data.AlbumID != albumID {
						b.latestWsInfo.Data.AlbumID = albumID
						wsUpdated = true
					}
				}
				if !skipArtworkResolve {
					if coverArtURL != "" {
						b.currentArtResolved = true
						b.currentArtURL = coverArtURL
						b.currentArtMime = coverArtMime
						b.currentArtObjectKey = coverArtObjectKey
						if b.latestWsInfo != nil &&
							(b.latestWsInfo.Data.CoverArtURL != coverArtURL || b.latestWsInfo.Data.CoverArtMime != coverArtMime) {
							b.latestWsInfo.Data.CoverArtURL = coverArtURL
							b.latestWsInfo.Data.CoverArtMime = coverArtMime
							wsUpdated = true
						}
					} else {
						b.currentArtResolved = false
						b.currentArtURL = ""
						b.currentArtMime = ""
						b.currentArtObjectKey = ""
					}
				}
				if b.currentArtResolved && b.currentAlbumID > 0 {
					b.artworkNextRetryAt = time.Time{}
				} else {
					b.artworkNextRetryAt = time.Now().Add(artworkRetryCooldown)
				}
				if wsUpdated && b.latestWsInfo != nil {
					patchedWS = cloneWsInfo(b.latestWsInfo)
				}
			}
			b.stateMu.Unlock()

			if !skipArtworkResolve {
				if coverArtURL != "" {
					b.recordAsyncSuccess(asyncChannelArtwork)
				} else {
					b.recordAsyncFailure(asyncChannelArtwork, "封面解析返回空")
				}
			}

			if coverArtURL != "" && coverArtObjectKey != "" {
				displayAlbum, aliasAlbumID := resolveDisplayAlbumForPlayerInfo(playerInfo)
				ensureCtx, cancel := context.WithTimeout(asyncCtx, artworkCheckTimeout)
				if ensureErr := ensureAlbumCoverFn(
					ensureCtx,
					artworklogic.EnsureAlbumCoverInput{
						AlbumID:           aliasAlbumID,
						AlbumArtist:       playerInfo.GetAlbumArtist(),
						Artist:            playerInfo.GetArtist(),
						Album:             displayAlbum,
						AlbumSubtitle:     playerInfo.GetAlbumSubtitle(),
						CoverArtURL:       coverArtURL,
						CoverArtMime:      coverArtMime,
						CoverArtObjectKey: coverArtObjectKey,
					},
				); ensureErr != nil {
					log.Warn(
						asyncCtx, string(b.source)+" dispatchArtworkResolve ensure album cover err",
						zap.Error(ensureErr),
					)
				}
				cancel()
			}

			if patchedWS != nil {
				if b.currentPlayingCache != nil {
					b.currentPlayingCache.Store(b.source, patchedWS)
				}
				websocket.BroadcastMessage(asyncCtx, patchedWS)
			}
		},
	)
}

func (b *BasePlayerChecker) resolveNowPlayingAlbumID(
	ctx context.Context,
	playerInfo common.PlayerInfoHandler,
) int64 {
	if b.trackService == nil || playerInfo == nil || model.GetDB() == nil {
		return 0
	}
	artist := strings.TrimSpace(playerInfo.GetArtist())
	displayAlbum, aliasAlbumID := resolveDisplayAlbumForPlayerInfo(playerInfo)
	title := strings.TrimSpace(playerInfo.GetTitle())
	if artist == "" || displayAlbum == "" || title == "" {
		return aliasAlbumID
	}

	resolveCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	trackObj, err := b.trackService.GetTrackByIdentityWithSubtitle(
		resolveCtx,
		artist,
		displayAlbum,
		strings.TrimSpace(playerInfo.GetAlbumSubtitle()),
		title,
		int8(playerInfo.GetTrackNumber()),
		playerInfo.GetDiscNumber(),
	)
	if err != nil || trackObj == nil || trackObj.ID <= 0 {
		return aliasAlbumID
	}
	ta, err := b.trackService.GetTrackAlbumByTrackID(resolveCtx, trackObj.ID)
	if err != nil || ta == nil || ta.AlbumID <= 0 {
		return aliasAlbumID
	}
	return ta.AlbumID
}

func (b *BasePlayerChecker) dispatchFavoriteProbe(
	trackCtx context.Context,
	snapshot playingTrackSnapshot,
	sessionSeq uint64,
) {
	now := time.Now()
	b.stateMu.Lock()
	if b.favoriteInFlightCount >= maxConcurrentFavoriteProbes {
		b.stateMu.Unlock()
		return
	}
	if b.favoriteInFlightCount > 0 {
		// 同曲目严格单飞；切新曲目后若旧探测尚未超出宽限期，暂等一轮；若旧 Last.fm 疑挂起超 10s 则放行备用槽位
		if b.favoriteInFlightSessionSeq == sessionSeq || now.Sub(b.favoriteInFlightStartedAt) < favoriteInFlightGracePeriod {
			b.stateMu.Unlock()
			return
		}
	}
	b.favoriteInFlightCount++
	b.favoriteInFlightSessionSeq = sessionSeq
	b.favoriteInFlightStartedAt = now
	trackSpan := b.currentTrackSpan
	startedAt := b.now
	b.stateMu.Unlock()

	b.asyncWG.Add(1)
	telemetry.GoOnlySafe(
		context.WithoutCancel(trackCtx), func(asyncCtx context.Context) {
			defer b.asyncWG.Done()
			defer func() {
				b.stateMu.Lock()
				if b.favoriteInFlightCount > 0 {
					b.favoriteInFlightCount--
				}
				b.stateMu.Unlock()
			}()

			probeCtx, cancel := context.WithTimeout(asyncCtx, favoriteProbeTimeout)
			defer cancel()

			input := snapshot.toPlaybackEventInput(b.source, startedAt)
			if b.source == common.PlayerAppleMusic {
				input.ControllerFavoriteKnown = true
				input.ControllerFavorite = b.resolveControllerFavorite(
					probeCtx, snapshot.trackKey, snapshot.trackChanged,
				)
			}

			b.stateMu.Lock()
			isInitialProbeForSession := b.favoriteProbedSessionSeq != sessionSeq
			b.stateMu.Unlock()

			var favoriteResult track.TrackFavoriteProbeResult
			if isInitialProbeForSession {
				spanCtx, favoriteSpan := startPlayerTrackStageSpan(probeCtx, b.source, "sync_favorite_state")
				favoriteResult = b.trackService.ProbeAndSyncTrackFavorite(spanCtx, input)
				setFavoriteStateSpanAttributes(
					favoriteSpan,
					favoriteResult.FavoriteState,
					favoriteResult.AppleMusic,
					favoriteResult.LastFM,
				)
				favoriteSpan.End()
			} else {
				favoriteResult = b.trackService.ProbeAndSyncTrackFavorite(probeCtx, input)
			}

			var patchedWS *websocket.WsInfo
			var stateChanged bool

			b.stateMu.Lock()
			if b.sessionSeq == sessionSeq && b.activePlaying && b.currentTrack == snapshot.trackKey {
				if !isInitialProbeForSession && b.favoriteProjectionChangedLocked(
					snapshot.trackKey, favoriteResult.TrackFavoriteProjection,
				) {
					stateChanged = true
				}
				b.favoriteProbedSessionSeq = sessionSeq
				b.updateFavoriteProjectionLocked(snapshot.trackKey, favoriteResult.TrackFavoriteProjection)

				if b.latestWsInfo != nil && wsFavoriteDiffers(b.latestWsInfo.Data, favoriteResult) {
					b.latestWsInfo.Data.AppleMusic = favoriteResult.AppleMusic
					b.latestWsInfo.Data.LastFM = favoriteResult.LastFM
					b.latestWsInfo.Data.ListenBrainz = favoriteResult.ListenBrainz
					b.latestWsInfo.Data.AppleMusicState = favoriteResult.AppleMusicState
					b.latestWsInfo.Data.LastFMState = favoriteResult.LastFMState
					b.latestWsInfo.Data.ListenBrainzState = favoriteResult.ListenBrainzState
					b.latestWsInfo.Data.ProviderFavorites = favoriteResult.ProviderFavorites
					b.latestWsInfo.Data.FavoriteState = favoriteResult.FavoriteState
					if favoriteResult.Confidence > 0 {
						b.latestWsInfo.Data.Confidence = favoriteResult.Confidence
					}
					patchedWS = cloneWsInfo(b.latestWsInfo)
				}
			}
			b.stateMu.Unlock()

			if stateChanged {
				_, favoriteSpan := startPlayerTrackStageSpan(probeCtx, b.source, "sync_favorite_state")
				setFavoriteStateSpanAttributes(
					favoriteSpan,
					favoriteResult.FavoriteState,
					favoriteResult.AppleMusic,
					favoriteResult.LastFM,
				)
				favoriteSpan.End()
				addTrackPlaybackEvent(
					trackSpan,
					"favorite_state_changed",
					attribute.String("track.favorite_state", string(favoriteResult.FavoriteState)),
					attribute.Bool("track.favorite.apple_music", favoriteResult.AppleMusic),
					attribute.Bool("track.favorite.lastfm", favoriteResult.LastFM),
				)
			}

			b.recordAsyncSuccess(asyncChannelFavorite)

			if patchedWS != nil {
				if b.currentPlayingCache != nil {
					b.currentPlayingCache.Store(b.source, patchedWS)
				}
				websocket.BroadcastMessage(asyncCtx, patchedWS)
			}
		},
	)
}

func wsFavoriteDiffers(data websocket.WsTrackData, fav track.TrackFavoriteProbeResult) bool {
	return data.AppleMusic != fav.AppleMusic ||
		data.LastFM != fav.LastFM ||
		data.ListenBrainz != fav.ListenBrainz ||
		data.AppleMusicState != fav.AppleMusicState ||
		data.LastFMState != fav.LastFMState ||
		data.ListenBrainzState != fav.ListenBrainzState ||
		data.FavoriteState != fav.FavoriteState
}

func (b *BasePlayerChecker) enqueueNowPlayingStarted(
	trackCtx context.Context,
	sessionSeq uint64,
	snapshot playingTrackSnapshot,
) {
	task := nowPlayingTask{
		ctx:        trackCtx,
		sessionSeq: sessionSeq,
		input:      snapshot.toPlaybackEventInput(b.source, b.now),
	}

	// Latest-Wins：若上一条切歌通知尚未消费，先弹出丢弃，再压入最新曲目
	select {
	case <-b.nowPlayingCh:
		b.asyncWG.Done()
	default:
	}

	b.asyncWG.Add(1)
	select {
	case b.nowPlayingCh <- task:
	default:
		b.asyncWG.Done()
	}
}

func (b *BasePlayerChecker) enqueueTrackScrobble(trackCtx context.Context, snapshot playingTrackSnapshot) {
	if b.scrobbledTracks[snapshot.trackKey] {
		log.Warn(
			trackCtx, string(b.source)+"检测到当前曲目已上报，跳过重复听歌标记",
			zap.String("track", snapshot.playerInfo.GetTitle()),
		)
		return
	}
	// 立即先锁定防重标记，防止异步执行期间下一次轮询重复入队
	b.scrobbledTracks[snapshot.trackKey] = true

	task := scrobbleTask{
		ctx:       trackCtx,
		trackSpan: b.currentTrackSpan,
		input:     snapshot.toPlaybackEventInput(b.source, b.now),
		title:     snapshot.playerInfo.GetTitle(),
		position:  snapshot.position,
		duration:  snapshot.duration,
	}

	b.asyncWG.Add(1)
	select {
	case b.scrobbleCh <- task:
	default:
		// 队列极端满载时记录告警并降级独立协程执行，绝不丢弃达标听歌记录
		log.Error(
			trackCtx,
			string(b.source)+" scrobble 队列已满，降级独立异步协程兜底执行",
			zap.Int("queue_cap", cap(b.scrobbleCh)),
			zap.String("track", task.title),
		)
		telemetry.GoSafeDetached(
			trackCtx, "scrobbler.scrobble_overflow_fallback", func(fallbackCtx context.Context) {
				b.executeScrobbleTask(fallbackCtx, task)
			},
		)
	}
}

func (b *BasePlayerChecker) resolveArtwork(
	ctx context.Context,
	playerInfo common.PlayerInfoHandler,
) (coverURL, coverMime, objectKey string) {
	provider, ok := playerInfo.(common.ArtworkProvider)
	if !ok {
		return "", "", ""
	}
	displayAlbum, _ := resolveDisplayAlbumForPlayerInfo(playerInfo)
	albumSeed := artwork.BuildAlbumArtworkSeed(
		playerInfo.GetAlbumArtist(), playerInfo.GetArtist(), displayAlbum, playerInfo.GetAlbumSubtitle(),
	)

	obj := objectstorage.Get()
	if obj != nil {
		objectKey = obj.BuildOriginalObjectKey(common.ObjectBucketAlbum, albumSeed)
		checkCtx, cancel := context.WithTimeout(ctx, artworkCheckTimeout)
		exists, contentType, existsErr := obj.CheckObjectExists(checkCtx, objectKey)
		cancel()
		if existsErr != nil {
			log.Warn(ctx, string(b.source)+"resolveArtwork check object err", zap.Error(existsErr))
		} else if exists {
			return obj.GetObjectCDNURL(objectKey), contentType, objectKey
		}
	}

	art, err := provider.GetArtwork(ctx)
	if err != nil {
		log.Warn(ctx, string(b.source)+"resolveArtwork get artwork err", zap.Error(err))
		return "", "", ""
	}
	if art == nil || len(art.Data) == 0 {
		log.Warn(ctx, string(b.source)+"resolveArtwork art == nil")
		return "", "", ""
	}

	if obj != nil {
		if objectKey == "" {
			objectKey = obj.BuildOriginalObjectKey(common.ObjectBucketAlbum, albumSeed)
		}
		uploadCtx, cancel := context.WithTimeout(ctx, artworkUploadTimeout)
		uploadErr := obj.UploadBytesToObject(uploadCtx, objectKey, art.Data, art.MimeType)
		cancel()
		if uploadErr != nil {
			log.Warn(ctx, string(b.source)+"resolveArtwork upload object err", zap.Error(uploadErr))
		} else {
			return obj.GetObjectCDNURL(objectKey), art.MimeType, objectKey
		}
	}
	// 缓存兜底
	seed := artwork.DefaultStore.GetKeyForSeed(provider.GetArtworkKey(ctx))
	if e, ok := artwork.DefaultStore.Get(seed); ok {
		return artwork.URLForKey(seed), e.MimeType, ""
	}

	key := artwork.DefaultStore.Put(art.CacheKey, art.Data, art.MimeType)
	return artwork.URLForKey(key), art.MimeType, ""
}

func (b *BasePlayerChecker) buildCurrentTrackKey(playerInfo common.PlayerInfoHandler) string {
	trackKey := playerInfo.GetTitle()
	if b.source == common.PlayerAudirvana {
		if url := playerInfo.GetUrl(); url != "" {
			trackKey = url + playerInfo.GetTitle()
		}
	}
	return trackKey
}

func (b *BasePlayerChecker) didTrackRestart(
	playerInfo common.PlayerInfoHandler,
	trackKey string,
) bool {
	if trackKey == "" || trackKey != b.previousTrack {
		return false
	}

	duration := playerInfo.GetDuration()
	if duration <= 0 {
		return false
	}

	position := playerInfo.GetPosition()
	if position >= b.previousPosition {
		return false
	}

	previousProgress := b.previousPosition / float64(duration)
	currentProgress := position / float64(duration)

	return previousProgress >= b.percentScrobble && currentProgress <= 0.2
}

func (b *BasePlayerChecker) hasActiveTrackPlaybackSpan(trackKey string) bool {
	return b.currentTrackSpan != nil && b.currentTrackCtx != nil && b.currentTrackSpanKey == trackKey
}

func (b *BasePlayerChecker) ensureTrackPlaybackContext(
	ctx context.Context,
	trackKey string,
	trackChanged bool,
) context.Context {
	if trackChanged {
		b.endCurrentTrackPlaybackSpan()
		trackCtx, span := telemetry.StartSpanForTracerName(
			ctx, _TracerName, string(b.source)+"_TrackPlayback",
		)
		b.currentTrackCtx = trackCtx
		b.currentTrackSpan = span
		b.currentTrackSpanKey = trackKey
		return trackCtx
	}
	if b.currentTrackCtx != nil {
		return b.currentTrackCtx
	}
	return ctx
}

func (b *BasePlayerChecker) endCurrentTrackPlaybackSpan() {
	if b.currentTrackSpan != nil {
		b.currentTrackSpan.End()
	}
	b.currentTrackCtx = nil
	b.currentTrackSpan = nil
	b.currentTrackSpanKey = ""
	b.previousPosition = 0

	b.stateMu.Lock()
	b.currentFavorite = track.TrackFavoriteProjection{}
	b.currentFavoriteKey = ""
	b.favoriteKnown = false
	b.controllerFavoriteValue = false
	b.controllerFavoriteCheckedAt = time.Time{}
	b.controllerFavoriteTrackKey = ""
	b.stateMu.Unlock()
}

func (b *BasePlayerChecker) favoriteProjectionChangedLocked(
	trackKey string,
	projection track.TrackFavoriteProjection,
) bool {
	if !b.favoriteKnown || b.currentFavoriteKey != trackKey {
		return true
	}
	return !b.currentFavorite.Equal(projection)
}

func (b *BasePlayerChecker) updateFavoriteProjectionLocked(
	trackKey string,
	projection track.TrackFavoriteProjection,
) {
	b.currentFavorite = projection
	b.currentFavoriteKey = trackKey
	b.favoriteKnown = true
}

func (b *BasePlayerChecker) resolveControllerFavorite(
	ctx context.Context,
	trackKey string,
	trackChanged bool,
) bool {
	b.stateMu.Lock()
	needRefresh := trackChanged ||
		b.controllerFavoriteTrackKey != trackKey ||
		b.controllerFavoriteCheckedAt.IsZero() ||
		time.Since(b.controllerFavoriteCheckedAt) >= controllerFavoriteRefreshInterval
	cached := b.controllerFavoriteValue
	b.stateMu.Unlock()

	if !needRefresh {
		return cached
	}

	val := b.controller.IsFavorite(ctx)
	b.stateMu.Lock()
	b.controllerFavoriteValue = val
	b.controllerFavoriteCheckedAt = time.Now()
	b.controllerFavoriteTrackKey = trackKey
	b.stateMu.Unlock()
	return val
}

func (b *BasePlayerChecker) currentTrackTraceContext() (string, string, bool) {
	if b.currentTrackSpan == nil {
		return "", "", false
	}
	spanCtx := b.currentTrackSpan.SpanContext()
	if !spanCtx.IsValid() {
		return "", "", false
	}
	return spanCtx.TraceID().String(), spanCtx.SpanID().String(), spanCtx.IsSampled()
}

func (b *BasePlayerChecker) recordAsyncSuccess(channel string) {
	now := time.Now()
	b.stateMu.Lock()
	defer b.stateMu.Unlock()
	if b.healthChannels == nil {
		b.healthChannels = newInitialHealthChannels()
	}
	stat, ok := b.healthChannels[channel]
	if !ok {
		stat = &AsyncChannelHealth{Channel: channel}
		b.healthChannels[channel] = stat
	}
	stat.ConsecutiveFailures = 0
	stat.LastSuccessAt = &now
}

func (b *BasePlayerChecker) recordAsyncFailure(channel, errMsg string) {
	now := time.Now()
	b.stateMu.Lock()
	defer b.stateMu.Unlock()
	if b.healthChannels == nil {
		b.healthChannels = newInitialHealthChannels()
	}
	stat, ok := b.healthChannels[channel]
	if !ok {
		stat = &AsyncChannelHealth{Channel: channel}
		b.healthChannels[channel] = stat
	}
	stat.ConsecutiveFailures++
	stat.TotalFailures++
	stat.LastError = errMsg
	stat.LastErrorAt = &now
}

// GetAsyncHealthSnapshot 返回当前播放器异步副作用通道的只读健康状态快照。
func (b *BasePlayerChecker) GetAsyncHealthSnapshot() PlayerAsyncHealthSnapshot {
	b.stateMu.Lock()
	defer b.stateMu.Unlock()

	channels := make(map[string]AsyncChannelHealth, 4)
	for name, stat := range b.healthChannels {
		if stat != nil {
			channels[name] = *stat
		}
	}

	if art, ok := channels[asyncChannelArtwork]; ok {
		art.InFlight = b.artworkInFlightCount
		channels[asyncChannelArtwork] = art
	}
	if fav, ok := channels[asyncChannelFavorite]; ok {
		fav.InFlight = b.favoriteInFlightCount
		channels[asyncChannelFavorite] = fav
	}
	if np, ok := channels[asyncChannelNowPlaying]; ok {
		np.QueueLen = len(b.nowPlayingCh)
		channels[asyncChannelNowPlaying] = np
	}
	if sc, ok := channels[asyncChannelScrobble]; ok {
		sc.QueueLen = len(b.scrobbleCh)
		channels[asyncChannelScrobble] = sc
	}

	snapshot := PlayerAsyncHealthSnapshot{
		Source:        b.source,
		ActivePlaying: b.activePlaying,
		SessionSeq:    b.sessionSeq,
		Channels:      channels,
	}
	if hp, ok := b.controller.(collectorHealthProvider); ok {
		snapshot.Collector = hp.CollectorHealth()
	}
	return snapshot
}

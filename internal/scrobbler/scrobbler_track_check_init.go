package scrobbler

import (
	"cmp"
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/config"
	"github.com/vincentchyu/sonic-lens/core/lastfm"
	"github.com/vincentchyu/sonic-lens/core/listenbrainz"
	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/core/scrobbleprovider"
	"github.com/vincentchyu/sonic-lens/core/telemetry"
	"github.com/vincentchyu/sonic-lens/core/websocket"
	"github.com/vincentchyu/sonic-lens/internal/logic/track"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

var (
	newTrackService = track.NewTrackService()
	one             sync.Once

	// 共享状态变量
	pushCount           = atomic.Uint32{}                     // 多渠道上报
	atomicPlaying       = atomic.Bool{}                       // 并发播放状态
	currentPlayingCache = sync.Map{}                          // 本地缓存当前正在播放信息
	pausedPlayingCache  = sync.Map{}                          // 本地缓存当前暂停播放信息
	lastActiveSource    = atomic.Pointer[common.PlayerType]{} // 最近一次活跃播放源
	enabledSourcesMu    sync.RWMutex
	enabledPlayerTypes  []common.PlayerType

	// 播放器检查器实例
	audirvanaChecker  *BasePlayerChecker
	foobar2000Checker *BasePlayerChecker
	netEaseChecker    *BasePlayerChecker
	roonChecker       *BasePlayerChecker
	appleMusicChecker *BasePlayerChecker

	playerCheckers map[common.PlayerType]common.PlayerChecker // playerCheckers 存储所有支持的播放器检查器
)

func Init(
	ctx context.Context, apiKey, apiSecret, userLoginToken string, isMobile bool, userUsername, userPassword string,
	scrobblers []string, c <-chan struct{},
) {
	one.Do(
		func() {
			lastfm.InitLastfmApi(
				ctx,
				apiKey,
				apiSecret,
				userLoginToken,
				isMobile,
				userUsername,
				userPassword,
			)
			initScrobbleProviderDispatcher(
				ctx,
				lastfmInitParams{
					apiKey:         apiKey,
					apiSecret:      apiSecret,
					userLoginToken: userLoginToken,
					isMobile:       isMobile,
					userUsername:   userUsername,
					userPassword:   userPassword,
				},
			)
			track.StartScrobbleOutboxWorker(ctx, c)

			// 初始化播放器检查器
			audirvanaChecker = NewBasePlayerChecker(
				NewAudirvanaPlayerController(),
				common.PlayerAudirvana,
				&pushCount,
				&atomicPlaying,
				&currentPlayingCache,
				newTrackService,
			)

			foobar2000Checker = NewBasePlayerChecker(
				NewFoobar2000PlayerController(),
				common.PlayerFoobar2000,
				&pushCount,
				&atomicPlaying,
				&currentPlayingCache,
				newTrackService,
			)

			netEaseChecker = NewBasePlayerChecker(
				NewNetEasePlayerController(),
				common.PlayerNetEase,
				&pushCount,
				&atomicPlaying,
				&currentPlayingCache,
				newTrackService,
			)

			roonChecker = NewBasePlayerChecker(
				NewRoonPlayerController(),
				common.PlayerRoon,
				&pushCount,
				&atomicPlaying,
				&currentPlayingCache,
				newTrackService,
			)

			appleMusicChecker = NewBasePlayerChecker(
				NewAppleMusicPlayerController(),
				common.PlayerAppleMusic,
				&pushCount,
				&atomicPlaying,
				&currentPlayingCache,
				newTrackService,
			)
			playerCheckers = map[common.PlayerType]common.PlayerChecker{
				common.PlayerAudirvana:  audirvanaChecker,
				common.PlayerFoobar2000: foobar2000Checker,
				common.PlayerNetEase:    netEaseChecker,
				common.PlayerRoon:       roonChecker,
				common.PlayerAppleMusic: appleMusicChecker,
			}
			for _, checker := range []*BasePlayerChecker{
				audirvanaChecker,
				foobar2000Checker,
				netEaseChecker,
				roonChecker,
				appleMusicChecker,
			} {
				if checker != nil {
					checker.attachSharedPlaybackState(&pausedPlayingCache, &lastActiveSource)
				}
			}

			// 初始化检查器
			var playerTypes []common.PlayerType
			log.Info(ctx, "init player checker", zap.Any("scrobblers", scrobblers))
			for _, player := range scrobblers {
				playerTypes = append(playerTypes, common.PlayerType(player))
			}
			enabledSourcesMu.Lock()
			enabledPlayerTypes = append([]common.PlayerType(nil), playerTypes...)
			enabledSourcesMu.Unlock()
			_CheckPlayingTrack(ctx, playerTypes, c)
		},
	)
}

// _CheckPlayingTrack 统一的播放检查函数
func _CheckPlayingTrack(ctx context.Context, playerTypes []common.PlayerType, stop <-chan struct{}) {
	counts, err := model.GetTrackCounts(ctx)
	if err != nil {
		panic(err)
	}

	pushCount.Store(uint32(counts))

	// 为每个playerType启动一个goroutine
	for _, playerType := range playerTypes {
		if checker, exists := playerCheckers[playerType]; exists {
			if checker == nil {
				panic("player checker is nil")
			}
			telemetry.GoOnlySafe(
				ctx, func(asyncCtx context.Context) {
					checker.CheckPlayingTrack(asyncCtx, stop)
				},
			)
		}
	}
}

func GetCurrentPlayingTrack(source common.PlayerType) (*websocket.WsInfo, bool) {
	value, ok := currentPlayingCache.Load(source)
	if !ok {
		return nil, false
	}
	trackInfo, ok := value.(*websocket.WsInfo)
	if !ok || trackInfo == nil {
		return nil, false
	}
	return trackInfo, true
}

// GetCurrentPlaybackSnapshot 返回当前活跃或最近暂停的播放快照，用于 WebSocket 新建连接首帧同步。
func GetCurrentPlaybackSnapshot() *websocket.WsInfo {
	return resolvePlaybackSnapshot(&currentPlayingCache, &pausedPlayingCache, &lastActiveSource)
}

func resolvePlaybackSnapshot(
	playingCache *sync.Map,
	pausedCache *sync.Map,
	lastSource *atomic.Pointer[common.PlayerType],
) *websocket.WsInfo {
	var preferred common.PlayerType
	if lastSource != nil {
		if ptr := lastSource.Load(); ptr != nil {
			preferred = *ptr
		}
	}

	if playingCache != nil {
		if preferred != "" {
			if snap, ok := loadWsInfoFromCache(playingCache, preferred); ok {
				return snap
			}
		}
		for _, source := range allKnownPlayerTypes() {
			if snap, ok := loadWsInfoFromCache(playingCache, source); ok {
				return snap
			}
		}
	}

	if pausedCache != nil {
		if preferred != "" {
			if snap, ok := loadWsInfoFromCache(pausedCache, preferred); ok {
				return snap
			}
		}
		for _, source := range allKnownPlayerTypes() {
			if snap, ok := loadWsInfoFromCache(pausedCache, source); ok {
				return snap
			}
		}
	}

	return nil
}

func loadWsInfoFromCache(cache *sync.Map, source common.PlayerType) (*websocket.WsInfo, bool) {
	if cache == nil || source == "" {
		return nil, false
	}
	value, ok := cache.Load(source)
	if !ok {
		return nil, false
	}
	info, ok := value.(*websocket.WsInfo)
	if !ok || info == nil {
		return nil, false
	}
	return cloneWsInfo(info), true
}

// GetPausedPlayingTrack 返回指定播放器当前缓存的暂停曲目快照。
func GetPausedPlayingTrack(source common.PlayerType) (*websocket.WsInfo, bool) {
	return loadWsInfoFromCache(&pausedPlayingCache, source)
}

// GetLastActiveSource 返回最近一次记录到的活跃播放源。
func GetLastActiveSource() (common.PlayerType, bool) {
	ptr := lastActiveSource.Load()
	if ptr == nil || *ptr == "" {
		return "", false
	}
	return *ptr, true
}

func getEnabledPlayerTypesSnapshot() []common.PlayerType {
	enabledSourcesMu.RLock()
	defer enabledSourcesMu.RUnlock()
	return slices.Clone(enabledPlayerTypes)
}

func allKnownPlayerTypes() []common.PlayerType {
	if enabled := getEnabledPlayerTypesSnapshot(); len(enabled) > 0 {
		return enabled
	}
	return []common.PlayerType{
		common.PlayerAppleMusic,
		common.PlayerAudirvana,
		common.PlayerRoon,
		common.PlayerNetEase,
		common.PlayerFoobar2000,
	}
}

// GetAsyncHealthSnapshots 返回已注册播放器检查器的异步副作用通道健康快照。
func GetAsyncHealthSnapshots() map[common.PlayerType]PlayerAsyncHealthSnapshot {
	snapshots := make(map[common.PlayerType]PlayerAsyncHealthSnapshot, len(playerCheckers))
	for playerType, checker := range playerCheckers {
		if baseChecker, ok := checker.(*BasePlayerChecker); ok && baseChecker != nil {
			snapshots[playerType] = baseChecker.GetAsyncHealthSnapshot()
		}
	}
	return snapshots
}

type lastfmInitParams struct {
	apiKey         string
	apiSecret      string
	userLoginToken string
	isMobile       bool
	userUsername   string
	userPassword   string
}

func (p lastfmInitParams) configured() bool {
	return p.apiKey != "" && p.apiSecret != ""
}

func (p lastfmInitParams) canAutoRetryLogin() bool {
	return p.isMobile || len(p.userLoginToken) > 0
}

func initScrobbleProviderDispatcher(ctx context.Context, lastfmParams lastfmInitParams) {
	hasLastfmConfig := lastfmParams.configured()
	providers := make(map[scrobbleprovider.ProviderName]scrobbleprovider.Provider)
	var defaultTargets []scrobbleprovider.ProviderName
	type authStatus struct {
		ok      bool
		message string
	}
	authResults := make(map[scrobbleprovider.ProviderName]authStatus)

	if hasLastfmConfig {
		providers[scrobbleprovider.ProviderLastFM] = scrobbleprovider.NewLastfmAdapter()
		defaultTargets = append(defaultTargets, scrobbleprovider.ProviderLastFM)
		if lastfm.IsInitialized() {
			authResults[scrobbleprovider.ProviderLastFM] = authStatus{ok: true, message: "session_ready"}
		} else {
			authResults[scrobbleprovider.ProviderLastFM] = authStatus{
				ok:      false,
				message: cmp.Or(lastfm.LastInitError(), "not_initialized"),
			}
		}
	}

	lbzCfg := config.ConfigObj.ListenBrainz
	var lbzClient *listenbrainz.Client
	lbzValidateTimeout := 15 * time.Second
	if lbzCfg.Enabled && lbzCfg.UserToken != "" {
		timeout := time.Duration(lbzCfg.TimeoutSeconds) * time.Second
		if timeout > lbzValidateTimeout {
			lbzValidateTimeout = timeout
		}
		lbzClient = listenbrainz.NewClient(lbzCfg.BaseURL, lbzCfg.UserToken, lbzCfg.Username, timeout)
		validateCtx, cancel := context.WithTimeout(ctx, lbzValidateTimeout)
		resp, err := lbzClient.ValidateToken(validateCtx)
		cancel()
		if err != nil {
			log.Warn(ctx, "ListenBrainz 启动令牌校验失败，仍注册为可重试客户端", zap.Error(err))
			authResults[scrobbleprovider.ProviderListenBrainz] = authStatus{ok: false, message: err.Error()}
		} else if !resp.Valid {
			log.Warn(ctx, "ListenBrainz 令牌无效，请检查 userToken 配置", zap.String("message", resp.Message))
			authResults[scrobbleprovider.ProviderListenBrainz] = authStatus{ok: false, message: resp.Message}
		} else {
			log.Info(ctx, "ListenBrainz 令牌校验通过", zap.String("user_name", resp.UserName))
			authResults[scrobbleprovider.ProviderListenBrainz] = authStatus{ok: true, message: resp.UserName}
		}
		providers[scrobbleprovider.ProviderListenBrainz] = scrobbleprovider.NewListenBrainzAdapter(lbzClient)
		defaultTargets = append(defaultTargets, scrobbleprovider.ProviderListenBrainz)
	}

	routeCfg := config.ConfigObj.ScrobbleProviders
	nowPlayingTargets := parseProviderTargets(routeCfg.NowPlayingTargets, defaultTargets)
	scrobbleTargets := parseProviderTargets(routeCfg.ScrobbleTargets, defaultTargets)
	favoriteTargets := parseProviderTargets(routeCfg.FavoriteTargets, defaultTargets)

	dispatcher := scrobbleprovider.NewDispatcher(
		providers,
		scrobbleprovider.DispatcherConfig{
			NowPlayingTargets: nowPlayingTargets,
			ScrobbleTargets:   scrobbleTargets,
			FavoriteTargets:   favoriteTargets,
		},
	)
	if hasLastfmConfig {
		dispatcher.SetAuthProbeFunc(scrobbleprovider.ProviderLastFM, buildLastfmAuthProbe(lastfmParams))
	}
	if lbzClient != nil {
		dispatcher.SetAuthProbeFunc(scrobbleprovider.ProviderListenBrainz, func(probeCtx context.Context) (bool, string) {
			validateCtx, cancel := context.WithTimeout(probeCtx, lbzValidateTimeout)
			defer cancel()
			resp, err := lbzClient.ValidateToken(validateCtx)
			if err != nil {
				return false, err.Error()
			}
			if !resp.Valid {
				return false, resp.Message
			}
			return true, resp.UserName
		})
	}
	for name, status := range authResults {
		dispatcher.RecordAuthStatus(name, status.ok, status.message)
	}
	scrobbleprovider.SetDefaultDispatcher(dispatcher)
	log.Info(
		ctx,
		"已初始化 scrobble provider 调度中枢",
		zap.Any("now_playing_targets", nowPlayingTargets),
		zap.Any("scrobble_targets", scrobbleTargets),
		zap.Any("favorite_targets", favoriteTargets),
	)
}

func buildLastfmAuthProbe(params lastfmInitParams) scrobbleprovider.AuthProbeFunc {
	return func(probeCtx context.Context) (bool, string) {
		if lastfm.IsInitialized() {
			return true, "session_ready"
		}
		if !params.canAutoRetryLogin() {
			return false, cmp.Or(lastfm.LastInitError(), "not_initialized")
		}
		loginCtx, cancel := context.WithTimeout(probeCtx, 8*time.Second)
		defer cancel()
		if err := lastfm.InitLastfmApiWithError(
			loginCtx,
			params.apiKey,
			params.apiSecret,
			params.userLoginToken,
			params.isMobile,
			params.userUsername,
			params.userPassword,
		); err != nil {
			return false, err.Error()
		}
		if lastfm.IsInitialized() {
			return true, "session_ready"
		}
		return false, cmp.Or(lastfm.LastInitError(), "not_initialized")
	}
}

func parseProviderTargets(raw []string, fallback []scrobbleprovider.ProviderName) []scrobbleprovider.ProviderName {
	if len(raw) == 0 {
		return slices.Clone(fallback)
	}
	targets := make([]scrobbleprovider.ProviderName, 0, len(raw))
	for _, item := range raw {
		if parsed := scrobbleprovider.ParseProviderName(item); parsed != "" && !slices.Contains(targets, parsed) {
			targets = append(targets, parsed)
		}
	}
	if len(targets) == 0 {
		return slices.Clone(fallback)
	}
	return targets
}

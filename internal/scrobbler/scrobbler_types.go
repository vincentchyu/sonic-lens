package scrobbler

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/trace"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/applemusic"
	"github.com/vincentchyu/sonic-lens/core/websocket"
	"github.com/vincentchyu/sonic-lens/internal/logic/track"
)

const (
	percentScrobble                   = 0.55
	defaultSleep                      = 3
	longSleep                         = 60 // 休眠间隔六十秒
	checkCount                        = 100
	controllerFavoriteRefreshInterval = 15 * time.Second

	artworkCheckTimeout         = 3 * time.Second
	artworkUploadTimeout        = 8 * time.Second
	artworkRetryCooldown        = 5 * time.Second
	maxConcurrentArtworkResolves = 2
	favoriteProbeTimeout        = 8 * time.Second
	favoriteInFlightGracePeriod = 10 * time.Second
	maxConcurrentFavoriteProbes = 2
	scrobbleQueueSize           = 64
	workerShutdownDrainTimeout  = 5 * time.Second

	asyncChannelArtwork    = "artwork"
	asyncChannelFavorite   = "favorite"
	asyncChannelNowPlaying = "now_playing"
	asyncChannelScrobble   = "scrobble"
)

// AsyncChannelHealth 描述单个异步副作用通道的运行健康快照。
type AsyncChannelHealth struct {
	Channel             string     `json:"channel"`
	InFlight            int        `json:"in_flight"`
	QueueLen            int        `json:"queue_len"`
	ConsecutiveFailures uint64     `json:"consecutive_failures"`
	TotalFailures       uint64     `json:"total_failures"`
	LastError           string     `json:"last_error,omitempty"`
	LastErrorAt         *time.Time `json:"last_error_at,omitempty"`
	LastSuccessAt       *time.Time `json:"last_success_at,omitempty"`
}

// PlayerAsyncHealthSnapshot 描述单播放器检查器的异步解耦通道整体健康状态。
type PlayerAsyncHealthSnapshot struct {
	Source        common.PlayerType             `json:"source"`
	ActivePlaying bool                          `json:"active_playing"`
	SessionSeq    uint64                        `json:"session_seq"`
	Channels      map[string]AsyncChannelHealth `json:"channels"`
	Collector     *applemusic.HelperHealth      `json:"collector,omitempty"`
}

type snapshotPlayerController interface {
	Snapshot(ctx context.Context) (running bool, state string, info common.PlayerInfoHandler, err error)
}

type eventDrivenPlayerController interface {
	Start(ctx context.Context) (<-chan struct{}, func())
}

type collectorHealthProvider interface {
	CollectorHealth() *applemusic.HelperHealth
}

type nowPlayingTask struct {
	ctx        context.Context
	sessionSeq uint64
	input      track.PlaybackEventInput
}

type scrobbleTask struct {
	ctx       context.Context
	trackSpan trace.Span
	input     track.PlaybackEventInput
	title     string
	position  float64
	duration  int64
}

// BasePlayerChecker 基础播放器检查器结构
type BasePlayerChecker struct {
	controller      common.PlayerController
	source          common.PlayerType
	defaultSleep    time.Duration
	longSleep       time.Duration
	checkCount      int
	percentScrobble float64

	// 轮询热路径状态变量
	scrobbledTracks     map[string]bool
	isLongCheck         bool
	timer               *time.Ticker
	previousTrack       string
	previousPosition    float64
	currentTrack        string
	tmpCount            int
	now                 time.Time
	currentTrackCtx     context.Context
	currentTrackSpan    trace.Span
	currentTrackSpanKey string
	trackChanged        bool

	// 热路径与异步协程共享状态（统一由 stateMu 保护）
	stateMu                     sync.Mutex
	sessionSeq                  uint64
	activePlaying               bool
	latestWsInfo                *websocket.WsInfo
	pausedWsInfo                *websocket.WsInfo
	currentArtURL               string
	currentArtMime              string
	currentArtObjectKey         string
	currentArtTrackKey          string
	currentArtResolved          bool
	currentAlbumID              int64
	artworkInFlightCount        int
	artworkInFlightSessionSeq   uint64
	artworkNextRetryAt          time.Time
	currentFavorite             track.TrackFavoriteProjection
	currentFavoriteKey          string
	favoriteKnown               bool
	favoriteInFlightCount       int
	favoriteInFlightSessionSeq  uint64
	favoriteInFlightStartedAt   time.Time
	favoriteProbedSessionSeq    uint64
	controllerFavoriteValue     bool
	controllerFavoriteCheckedAt time.Time
	controllerFavoriteTrackKey  string
	healthChannels              map[string]*AsyncChannelHealth

	// 异步通道与 worker 生命周期控制
	nowPlayingCh chan nowPlayingTask
	scrobbleCh   chan scrobbleTask
	wakeCh       chan struct{}
	workerOnce   sync.Once
	stopOnce     sync.Once
	workerStopCh chan struct{}
	asyncWG      sync.WaitGroup
	workersWG    sync.WaitGroup

	// 共享状态
	pushCount           *atomic.Uint32
	atomicPlaying       *atomic.Bool
	currentPlayingCache *sync.Map
	pausedPlayingCache  *sync.Map
	lastActiveSource    *atomic.Pointer[common.PlayerType]
	trackService        track.TrackService
}

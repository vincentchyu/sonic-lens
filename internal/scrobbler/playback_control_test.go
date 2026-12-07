package scrobbler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	gorillaws "github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/common"
	corelog "github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/core/websocket"
)

type controllableStubPlayer struct {
	mu       sync.Mutex
	running  bool
	state    string
	info     common.PlayerInfoHandler
	playFn   func(context.Context) error
	pauseFn  func(context.Context) error
	toggleFn func(context.Context) error
	calls    []string
}

func (c *controllableStubPlayer) IsRunning(ctx context.Context) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.running
}

func (c *controllableStubPlayer) IsFavorite(ctx context.Context) bool { return false }

func (c *controllableStubPlayer) GetState(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state, nil
}

func (c *controllableStubPlayer) GetNowPlayingTrackInfo(ctx context.Context) common.PlayerInfoHandler {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.info
}

func (c *controllableStubPlayer) SetFavorite(ctx context.Context) error { return nil }

func (c *controllableStubPlayer) Play(ctx context.Context) error {
	c.mu.Lock()
	c.calls = append(c.calls, "play")
	fn := c.playFn
	if fn == nil {
		c.state = common.PlayerStatePlaying
	}
	c.mu.Unlock()
	if fn != nil {
		return fn(ctx)
	}
	return nil
}

func (c *controllableStubPlayer) Pause(ctx context.Context) error {
	c.mu.Lock()
	c.calls = append(c.calls, "pause")
	fn := c.pauseFn
	if fn == nil {
		c.state = common.PlayerStatePaused
	}
	c.mu.Unlock()
	if fn != nil {
		return fn(ctx)
	}
	return nil
}

func (c *controllableStubPlayer) TogglePlayPause(ctx context.Context) error {
	c.mu.Lock()
	c.calls = append(c.calls, "toggle")
	fn := c.toggleFn
	c.mu.Unlock()
	if fn != nil {
		return fn(ctx)
	}
	return nil
}

func (c *controllableStubPlayer) recordedCalls() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.calls...)
}

func (c *controllableStubPlayer) setState(running bool, state string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.running = running
	c.state = state
}

func connectTestWSClient(t *testing.T) chan websocket.WsInfo {
	t.Helper()
	ch := make(chan websocket.WsInfo, 16)
	var clientConn *gorillaws.Conn
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.UpgradeConnection(w, r)
		if err != nil {
			return
		}
		websocket.AddClient(conn)
	}))
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	conn, _, err := gorillaws.DefaultDialer.Dial(wsURL, nil)
	require.NoError(t, err)
	clientConn = conn

	go func() {
		defer close(ch)
		for {
			_, msg, readErr := conn.ReadMessage()
			if readErr != nil {
				return
			}
			var parsed websocket.WsInfo
			if err := json.Unmarshal(msg, &parsed); err == nil {
				ch <- parsed
			}
		}
	}()

	t.Cleanup(func() {
		if clientConn != nil {
			_ = clientConn.Close()
		}
		srv.Close()
	})
	return ch
}

func readWSMessageByType(t *testing.T, ch <-chan websocket.WsInfo, wantType string) websocket.WsInfo {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case msg, ok := <-ch:
			require.True(t, ok, "websocket channel closed before receiving %s", wantType)
			if msg.Type == wantType {
				return msg
			}
		case <-deadline:
			t.Fatalf("timed out waiting for ws message type %q", wantType)
		}
	}
}

func TestCheckerPauseAndStopStateTransitions(t *testing.T) {
	corelog.Logger = zap.NewNop()
	wsCh := connectTestWSClient(t)

	pushCount := atomic.Uint32{}
	playingFlag := atomic.Bool{}
	playingCache := &sync.Map{}
	pausedCache := &sync.Map{}
	lastActive := &atomic.Pointer[common.PlayerType]{}

	service := &stubTrackService{}
	ctrl := &controllableStubPlayer{
		running: true,
		state:   common.PlayerStatePlaying,
		info: &stubPlayerInfo{
			title:    "Echoes",
			album:    "Meddle",
			artist:   "Pink Floyd",
			position: 10,
			duration: 600,
		},
	}

	checker := NewBasePlayerChecker(ctrl, common.PlayerAppleMusic, &pushCount, &playingFlag, playingCache, service)
	checker.attachSharedPlaybackState(pausedCache, lastActive)
	defer checker.stopWorkers()

	// 1. 播放态 -> 缓存与 lastActiveSource 写入，推送 now_playing
	checker.checkCycle(t.Context())
	require.True(t, checker.waitAsyncIdle(2*time.Second))
	npMsg := readWSMessageByType(t, wsCh, "now_playing")
	require.Equal(t, "Echoes", npMsg.Data.Title)
	require.True(t, playingFlag.Load())
	_, okPlaying := playingCache.Load(common.PlayerAppleMusic)
	require.True(t, okPlaying)

	// 2. 切为暂停 -> 清空 playingCache，移入 pausedCache 并仅推送一次 paused
	ctrl.setState(true, common.PlayerStatePaused)
	checker.checkCycle(t.Context())
	pausedMsg := readWSMessageByType(t, wsCh, "paused")
	require.Equal(t, string(common.PlayerAppleMusic), pausedMsg.Source)
	require.Equal(t, "Echoes", pausedMsg.Data.Title)
	require.False(t, playingFlag.Load())
	_, okPlaying = playingCache.Load(common.PlayerAppleMusic)
	require.False(t, okPlaying)
	_, okPaused := pausedCache.Load(common.PlayerAppleMusic)
	require.True(t, okPaused)

	// 再次轮询仍在暂停，不应重复广播 paused
	checker.checkCycle(t.Context())
	select {
	case extra := <-wsCh:
		if extra.Type == "paused" {
			t.Fatalf("did not expect duplicate paused broadcast, got %+v", extra)
		}
	case <-time.After(120 * time.Millisecond):
	}

	// 3. 恢复播放 -> 清空 pausedCache，重新推送 now_playing
	ctrl.setState(true, common.PlayerStatePlaying)
	checker.checkCycle(t.Context())
	require.True(t, checker.waitAsyncIdle(2*time.Second))
	resumedMsg := readWSMessageByType(t, wsCh, "now_playing")
	require.Equal(t, "Echoes", resumedMsg.Data.Title)
	_, okPaused = pausedCache.Load(common.PlayerAppleMusic)
	require.False(t, okPaused)

	// 4. 切回暂停后直接停止 -> 清空 pausedCache 并推送 stop
	ctrl.setState(true, common.PlayerStatePaused)
	checker.checkCycle(t.Context())
	_ = readWSMessageByType(t, wsCh, "paused")

	ctrl.setState(true, common.PlayerStateStopped)
	checker.checkCycle(t.Context())
	stopMsg := readWSMessageByType(t, wsCh, "stop")
	require.Equal(t, string(common.PlayerAppleMusic), stopMsg.Source)
	_, okPaused = pausedCache.Load(common.PlayerAppleMusic)
	require.False(t, okPaused)
}

func TestCheckerDoesNotBroadcastPauseWhenAnotherSourcePlaying(t *testing.T) {
	corelog.Logger = zap.NewNop()
	wsCh := connectTestWSClient(t)

	pushCount := atomic.Uint32{}
	playingFlag := atomic.Bool{}
	playingCache := &sync.Map{}
	pausedCache := &sync.Map{}
	lastActive := &atomic.Pointer[common.PlayerType]{}

	// 模拟另一个源正在播放
	playingCache.Store(common.PlayerAudirvana, &websocket.WsInfo{
		Type:   "now_playing",
		Source: string(common.PlayerAudirvana),
	})
	playingFlag.Store(true)

	ctrl := &controllableStubPlayer{
		running: true,
		state:   common.PlayerStatePlaying,
		info: &stubPlayerInfo{
			title:    "Song A",
			album:    "Album A",
			artist:   "Artist A",
			duration: 200,
		},
	}
	checker := NewBasePlayerChecker(ctrl, common.PlayerAppleMusic, &pushCount, &playingFlag, playingCache, &stubTrackService{})
	checker.attachSharedPlaybackState(pausedCache, lastActive)
	defer checker.stopWorkers()

	checker.checkCycle(t.Context())
	require.True(t, checker.waitAsyncIdle(2*time.Second))
	_ = readWSMessageByType(t, wsCh, "now_playing")

	ctrl.setState(true, common.PlayerStatePaused)
	checker.checkCycle(t.Context())

	require.True(t, playingFlag.Load())
	select {
	case msg := <-wsCh:
		if msg.Type == "paused" {
			t.Fatalf("unexpected paused broadcast while another source is playing: %+v", msg)
		}
	case <-time.After(120 * time.Millisecond):
	}
}

func TestTriggerImmediateCheckWakesLongSleepLoop(t *testing.T) {
	corelog.Logger = zap.NewNop()

	pushCount := atomic.Uint32{}
	playingFlag := atomic.Bool{}
	playingCache := &sync.Map{}

	ctrl := &controllableStubPlayer{
		running: true,
		state:   common.PlayerStateStopped,
		info: &stubPlayerInfo{
			title:    "Woken Track",
			album:    "Woken Album",
			artist:   "Artist",
			duration: 180,
		},
	}

	checker := NewBasePlayerChecker(ctrl, common.PlayerAudirvana, &pushCount, &playingFlag, playingCache, &stubTrackService{})
	checker.defaultSleep = 50 * time.Millisecond
	checker.longSleep = 30 * time.Second
	checker.checkCount = 0 // 第一次轮询后立即进入长轮询

	stopCh := make(chan struct{})
	doneCh := make(chan struct{})
	go func() {
		defer close(doneCh)
		checker.CheckPlayingTrack(t.Context(), stopCh)
	}()

	// 等待首次轮询进入 30s longSleep
	require.Eventually(t, func() bool {
		return checker.isLongCheck
	}, 2*time.Second, 20*time.Millisecond)

	// 切为播放态并触发即时唤醒，应在百毫秒内完成采集而不必等 30s
	ctrl.setState(true, common.PlayerStatePlaying)
	checker.TriggerImmediateCheck()

	require.Eventually(t, func() bool {
		_, ok := playingCache.Load(common.PlayerAudirvana)
		return ok && !checker.isLongCheck
	}, 1*time.Second, 20*time.Millisecond)

	close(stopCh)
	<-doneCh
}

func TestControlPlaybackTargetResolutionAndDebounce(t *testing.T) {
	corelog.Logger = zap.NewNop()

	t.Run("多源裁决优先级与暂停恢复", func(t *testing.T) {
		playingCache := &sync.Map{}
		pausedCache := &sync.Map{}
		lastActive := &atomic.Pointer[common.PlayerType]{}

		appleCtrl := &controllableStubPlayer{running: true, state: common.PlayerStatePaused}
		audirvanaCtrl := &controllableStubPlayer{running: true, state: common.PlayerStatePlaying}

		playingCache.Store(common.PlayerAudirvana, &websocket.WsInfo{Type: "now_playing", Source: string(common.PlayerAudirvana)})
		pausedCache.Store(common.PlayerAppleMusic, &websocket.WsInfo{Type: "paused", Source: string(common.PlayerAppleMusic)})
		lastActive.Store(new(common.PlayerAppleMusic))

		rt := playbackControlRuntime{
			playingCache:   playingCache,
			pausedCache:    pausedCache,
			lastActive:     lastActive,
			enabledSources: []common.PlayerType{common.PlayerAppleMusic, common.PlayerAudirvana},
			controllers: map[common.PlayerType]common.PlayerController{
				common.PlayerAppleMusic: appleCtrl,
				common.PlayerAudirvana:  audirvanaCtrl,
			},
			checkers:       map[common.PlayerType]*BasePlayerChecker{},
			debounceWindow: 0,
		}

		// 正在播放源优先于暂停源，因此应暂停 Audirvana
		res, err := controlPlaybackWithRuntime(t.Context(), PlaybackControlRequest{Action: common.PlaybackControlActionTogglePlayPause}, rt, nil)
		require.NoError(t, err)
		require.True(t, res.Controlled)
		require.Equal(t, common.PlayerAudirvana, res.Source)
		require.Equal(t, common.PlaybackControlActionPause, res.Action)
		require.Equal(t, common.PlayerState(common.PlayerStatePaused), res.State)
		require.Equal(t, []string{"pause"}, audirvanaCtrl.recordedCalls())

		// 模拟 Audirvana 停止、仅剩 lastActiveSource AppleMusic 在暂停缓存，再次按空格应恢复 AppleMusic
		playingCache.Delete(common.PlayerAudirvana)
		audirvanaCtrl.setState(true, common.PlayerStateStopped)
		res, err = controlPlaybackWithRuntime(t.Context(), PlaybackControlRequest{Action: common.PlaybackControlActionTogglePlayPause}, rt, nil)
		require.NoError(t, err)
		require.True(t, res.Controlled)
		require.Equal(t, common.PlayerAppleMusic, res.Source)
		require.Equal(t, common.PlaybackControlActionPlay, res.Action)
		require.Equal(t, common.PlayerState(common.PlayerStatePlaying), res.State)
		require.Equal(t, []string{"play"}, appleCtrl.recordedCalls())
	})

	t.Run("无活跃或暂停播放器返回 NoActivePlayer", func(t *testing.T) {
		rt := playbackControlRuntime{
			playingCache:   &sync.Map{},
			pausedCache:    &sync.Map{},
			lastActive:     &atomic.Pointer[common.PlayerType]{},
			enabledSources: []common.PlayerType{common.PlayerAppleMusic},
			controllers: map[common.PlayerType]common.PlayerController{
				common.PlayerAppleMusic: &controllableStubPlayer{running: false, state: common.PlayerStateStopped},
			},
		}

		res, err := controlPlaybackWithRuntime(t.Context(), PlaybackControlRequest{}, rt, nil)
		require.Error(t, err)
		require.False(t, res.Controlled)
		require.Equal(t, common.PlaybackControlFailureNoActivePlayer, res.Reason)
	})

	t.Run("防抖窗口内忽略连击", func(t *testing.T) {
		playingCache := &sync.Map{}
		appleCtrl := &controllableStubPlayer{running: true, state: common.PlayerStatePlaying}
		playingCache.Store(common.PlayerAppleMusic, &websocket.WsInfo{Type: "now_playing", Source: string(common.PlayerAppleMusic)})

		now := time.Date(2026, 12, 5, 17, 0, 0, 0, time.UTC)
		var lastSuccess time.Time
		rt := playbackControlRuntime{
			playingCache:   playingCache,
			pausedCache:    &sync.Map{},
			lastActive:     &atomic.Pointer[common.PlayerType]{},
			enabledSources: []common.PlayerType{common.PlayerAppleMusic},
			controllers: map[common.PlayerType]common.PlayerController{
				common.PlayerAppleMusic: appleCtrl,
			},
			debounceWindow: 250 * time.Millisecond,
			nowFn:          func() time.Time { return now },
		}

		_, err := controlPlaybackWithRuntime(t.Context(), PlaybackControlRequest{}, rt, &lastSuccess)
		require.NoError(t, err)
		require.Equal(t, []string{"pause"}, appleCtrl.recordedCalls())

		// 100ms 内连击被忽略
		now = now.Add(100 * time.Millisecond)
		res, err := controlPlaybackWithRuntime(t.Context(), PlaybackControlRequest{}, rt, &lastSuccess)
		require.NoError(t, err)
		require.True(t, res.Controlled)
		require.Equal(t, []string{"pause"}, appleCtrl.recordedCalls())

		// 超过 250ms 后恢复正常执行
		now = now.Add(200 * time.Millisecond)
		_, err = controlPlaybackWithRuntime(t.Context(), PlaybackControlRequest{}, rt, &lastSuccess)
		require.NoError(t, err)
		require.Equal(t, []string{"pause", "play"}, appleCtrl.recordedCalls())
	})
}

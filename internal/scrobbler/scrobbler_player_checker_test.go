package scrobbler

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/applemusic"
	"github.com/vincentchyu/sonic-lens/core/audirvana"
	corelog "github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/core/websocket"
	artworklogic "github.com/vincentchyu/sonic-lens/internal/logic/artwork"
	tracklogic "github.com/vincentchyu/sonic-lens/internal/logic/track"
)

type stubTrackService struct {
	tracklogic.TrackService

	mu              sync.Mutex
	probeCalls      int
	nowPlayingCalls int
	thresholdCalls  int
	lastProbeInput  tracklogic.PlaybackEventInput
	lastNowPlaying  tracklogic.PlaybackEventInput
	lastThreshold   tracklogic.PlaybackEventInput
	nowPlayingList  []string
	thresholdList   []string
	probeResult     tracklogic.TrackFavoriteProbeResult
	thresholdResult tracklogic.PlaybackThresholdResult

	probeFn      func(context.Context, tracklogic.PlaybackEventInput) tracklogic.TrackFavoriteProbeResult
	nowPlayingFn func(context.Context, tracklogic.PlaybackEventInput)
	thresholdFn  func(context.Context, tracklogic.PlaybackEventInput) tracklogic.PlaybackThresholdResult
}

func (s *stubTrackService) ProbeAndSyncTrackFavorite(
	ctx context.Context,
	input tracklogic.PlaybackEventInput,
) tracklogic.TrackFavoriteProbeResult {
	s.mu.Lock()
	s.probeCalls++
	s.lastProbeInput = input
	fn := s.probeFn
	res := s.probeResult
	s.mu.Unlock()
	if fn != nil {
		return fn(ctx, input)
	}
	return res
}

func (s *stubTrackService) HandleNowPlayingStarted(ctx context.Context, input tracklogic.PlaybackEventInput) {
	s.mu.Lock()
	s.nowPlayingCalls++
	s.lastNowPlaying = input
	s.nowPlayingList = append(s.nowPlayingList, input.Track)
	fn := s.nowPlayingFn
	s.mu.Unlock()
	if fn != nil {
		fn(ctx, input)
	}
}

func (s *stubTrackService) HandleTrackPlaybackThreshold(
	ctx context.Context,
	input tracklogic.PlaybackEventInput,
) tracklogic.PlaybackThresholdResult {
	s.mu.Lock()
	s.thresholdCalls++
	s.lastThreshold = input
	s.thresholdList = append(s.thresholdList, input.Track)
	fn := s.thresholdFn
	res := s.thresholdResult
	s.mu.Unlock()
	if fn != nil {
		return fn(ctx, input)
	}
	return res
}

func (s *stubTrackService) setProbeResult(res tracklogic.TrackFavoriteProbeResult) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.probeResult = res
}

func (s *stubTrackService) counts() (probe, nowPlaying, threshold int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.probeCalls, s.nowPlayingCalls, s.thresholdCalls
}

func (s *stubTrackService) snapshotInputs() (
	probe tracklogic.PlaybackEventInput,
	nowPlaying tracklogic.PlaybackEventInput,
	threshold tracklogic.PlaybackEventInput,
	nowPlayingList []string,
	thresholdList []string,
) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastProbeInput, s.lastNowPlaying, s.lastThreshold, append([]string(nil), s.nowPlayingList...), append([]string(nil), s.thresholdList...)
}

type stubPlayerController struct {
	mu            sync.Mutex
	running       bool
	state         string
	favorite      bool
	favoriteCalls int
}

func (s *stubPlayerController) IsRunning(ctx context.Context) bool { return s.running }
func (s *stubPlayerController) IsFavorite(ctx context.Context) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.favoriteCalls++
	return s.favorite
}
func (s *stubPlayerController) getFavoriteCalls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.favoriteCalls
}
func (s *stubPlayerController) GetState(ctx context.Context) (string, error) { return s.state, nil }
func (s *stubPlayerController) GetNowPlayingTrackInfo(ctx context.Context) common.PlayerInfoHandler {
	return nil
}
func (s *stubPlayerController) SetFavorite(ctx context.Context) error { return nil }

type stubPlayerInfo struct {
	title         string
	album         string
	albumSubtitle string
	artist        string
	position      float64
	duration      int64
	sampleRate    int64
	trackNumber   int64
	discNumber    int8
}

func (s *stubPlayerInfo) GetTitle() string                                  { return s.title }
func (s *stubPlayerInfo) GetAlbum() string                                  { return s.album }
func (s *stubPlayerInfo) GetAlbumSubtitle() string                          { return s.albumSubtitle }
func (s *stubPlayerInfo) GetAlbumTitleMetadata() *common.AlbumTitleMetadata { return nil }
func (s *stubPlayerInfo) GetArtist() string                                 { return s.artist }
func (s *stubPlayerInfo) GetPosition() float64                              { return s.position }
func (s *stubPlayerInfo) GetDuration() int64                                { return s.duration }
func (s *stubPlayerInfo) GetSampleRate() int64                              { return s.sampleRate }
func (s *stubPlayerInfo) GetUrl() string                                    { return "" }
func (s *stubPlayerInfo) GetAlbumArtist() string                            { return s.artist }
func (s *stubPlayerInfo) GetTrackNumber() int64                             { return s.trackNumber }
func (s *stubPlayerInfo) GetGenre() string                                  { return "" }
func (s *stubPlayerInfo) GetComposer() string                               { return "" }
func (s *stubPlayerInfo) GetReleaseDate() string                            { return "" }
func (s *stubPlayerInfo) GetOriginalReleaseDate() string                    { return "" }
func (s *stubPlayerInfo) GetMusicBrainzID() string                          { return "mbid" }
func (s *stubPlayerInfo) GetSource() string                                 { return string(common.PlayerAppleMusic) }
func (s *stubPlayerInfo) GetBundleID() string                               { return "bundle" }
func (s *stubPlayerInfo) GetUniqueID() string                               { return "unique" }
func (s *stubPlayerInfo) GetDiscNumber() int8                               { return s.discNumber }

type foobarStubPlayerInfo struct {
	stubPlayerInfo
}

func (s *foobarStubPlayerInfo) GetSource() string   { return string(common.PlayerFoobar2000) }
func (s *foobarStubPlayerInfo) GetBundleID() string { return "com.foobar2000.mac" }

func TestProcessPlayingTrackDispatchesEvents(t *testing.T) {
	corelog.Logger = zap.NewNop()

	pushCount := atomic.Uint32{}
	playing := atomic.Bool{}
	cache := &sync.Map{}
	service := &stubTrackService{
		probeResult: tracklogic.TrackFavoriteProbeResult{
			TrackFavoriteProjection: tracklogic.TrackFavoriteProjection{
				AppleMusic:      true,
				LastFM:          true,
				AppleMusicState: common.TrackFavoriteStateFavorited,
				LastFMState:     common.TrackFavoriteStateFavorited,
				FavoriteState:   common.TrackFavoriteStateFavorited,
			},
			Confidence: common.TrackMetadataConfidenceHigh,
		},
		thresholdResult: tracklogic.PlaybackThresholdResult{Scrobbled: true},
	}
	controller := &stubPlayerController{running: true, state: common.PlayerStatePlaying, favorite: true}
	checker := NewBasePlayerChecker(controller, common.PlayerAppleMusic, &pushCount, &playing, cache, service)

	info := &stubPlayerInfo{
		title:       "Track",
		album:       "Album",
		artist:      "Artist",
		position:    70,
		duration:    100,
		sampleRate:  44100,
		trackNumber: 3,
		discNumber:  1,
	}

	checker.processPlayingTrack(context.Background(), info)
	require.True(t, checker.waitAsyncIdle(2*time.Second))
	defer checker.stopWorkers()

	probeCalls, nowPlayingCalls, thresholdCalls := service.counts()
	lastProbe, _, lastThreshold, _, _ := service.snapshotInputs()
	require.Equal(t, 1, probeCalls)
	require.Equal(t, 1, nowPlayingCalls)
	require.Equal(t, 1, thresholdCalls)
	require.True(t, playing.Load())
	require.Equal(t, uint32(1), pushCount.Load())
	require.Equal(t, "Track", checker.previousTrack)
	require.True(t, checker.scrobbledTracks["Track"])
	require.True(t, lastProbe.ControllerFavoriteKnown)
	require.True(t, lastProbe.ControllerFavorite)
	require.Equal(t, common.PlayerAppleMusic, lastThreshold.PlayerSource)

	cachedValue, ok := cache.Load(common.PlayerAppleMusic)
	require.True(t, ok)
	wsInfo := cachedValue.(*websocket.WsInfo)
	require.Equal(t, "Track", wsInfo.Data.Title)
	require.True(t, wsInfo.Data.AppleMusic)
	require.True(t, wsInfo.Data.LastFM)
	require.Equal(t, common.TrackFavoriteStateFavorited, wsInfo.Data.FavoriteState)
	require.Equal(t, int64(44100), wsInfo.Data.SampleRate)
}

func TestProcessPlayingTrackUsesFoobar2000Source(t *testing.T) {
	corelog.Logger = zap.NewNop()

	pushCount := atomic.Uint32{}
	playing := atomic.Bool{}
	cache := &sync.Map{}
	service := &stubTrackService{
		thresholdResult: tracklogic.PlaybackThresholdResult{Scrobbled: false},
	}
	controller := &stubPlayerController{running: true, state: common.PlayerStatePlaying}
	checker := NewBasePlayerChecker(controller, common.PlayerFoobar2000, &pushCount, &playing, cache, service)
	defer checker.stopWorkers()

	info := &foobarStubPlayerInfo{
		stubPlayerInfo: stubPlayerInfo{
			title:       "Track",
			album:       "Album",
			artist:      "Artist",
			position:    70,
			duration:    100,
			sampleRate:  44100,
			trackNumber: 3,
			discNumber:  1,
		},
	}

	checker.processPlayingTrack(context.Background(), info)
	require.True(t, checker.waitAsyncIdle(2*time.Second))

	_, lastNowPlaying, lastThreshold, _, _ := service.snapshotInputs()
	require.Equal(t, common.PlayerFoobar2000, lastNowPlaying.PlayerSource)
	require.Equal(t, common.PlayerFoobar2000, lastThreshold.PlayerSource)

	cachedValue, ok := cache.Load(common.PlayerFoobar2000)
	require.True(t, ok)
	wsInfo := cachedValue.(*websocket.WsInfo)
	require.Equal(t, "Foobar2000", wsInfo.Source)
}

func TestHandleStopEventSkipsBroadcastWhenFoobar2000StillPlaying(t *testing.T) {
	corelog.Logger = zap.NewNop()

	pushCount := atomic.Uint32{}
	playing := atomic.Bool{}
	cache := &sync.Map{}
	service := &stubTrackService{}
	controller := &stubPlayerController{}
	checker := NewBasePlayerChecker(controller, common.PlayerAppleMusic, &pushCount, &playing, cache, service)
	checker.currentTrackSpanKey = "Track"
	checker.currentTrack = "Track"
	cache.Store(common.PlayerAppleMusic, &websocket.WsInfo{Source: string(common.PlayerAppleMusic)})
	cache.Store(common.PlayerFoobar2000, &websocket.WsInfo{Source: string(common.PlayerFoobar2000)})
	playing.Store(true)

	checker.handleStopEvent(context.Background())

	require.True(t, playing.Load())
}

func TestProcessPlayingTrackReusesArtworkForSameTrack(t *testing.T) {
	corelog.Logger = zap.NewNop()

	originalResolveArtworkFn := resolveArtworkFn
	defer func() {
		resolveArtworkFn = originalResolveArtworkFn
	}()

	resolveCalls := 0
	resolveArtworkFn = func(
		_ *BasePlayerChecker,
		_ context.Context,
		_ common.PlayerInfoHandler,
	) (string, string, string) {
		resolveCalls++
		return "https://cdn.example.com/cover.jpg", "image/jpeg", "object-key-1"
	}

	pushCount := atomic.Uint32{}
	playing := atomic.Bool{}
	cache := &sync.Map{}
	service := &stubTrackService{
		probeResult: tracklogic.TrackFavoriteProbeResult{
			Confidence: common.TrackMetadataConfidenceHigh,
		},
	}
	controller := &stubPlayerController{running: true, state: common.PlayerStatePlaying}
	checker := NewBasePlayerChecker(controller, common.PlayerAppleMusic, &pushCount, &playing, cache, service)

	info := &stubPlayerInfo{
		title:       "Track",
		album:       "Album",
		artist:      "Artist",
		position:    10,
		duration:    100,
		sampleRate:  44100,
		trackNumber: 3,
		discNumber:  1,
	}

	checker.processPlayingTrack(context.Background(), info)
	require.True(t, checker.waitAsyncIdle(2*time.Second))
	checker.processPlayingTrack(context.Background(), info)
	require.True(t, checker.waitAsyncIdle(2*time.Second))
	defer checker.stopWorkers()

	require.Equal(t, 1, resolveCalls)
	require.Equal(t, "https://cdn.example.com/cover.jpg", checker.currentArtURL)
	require.Equal(t, "image/jpeg", checker.currentArtMime)
	require.Equal(t, "object-key-1", checker.currentArtObjectKey)
	require.Equal(t, "Track", checker.currentArtTrackKey)
}

func TestProcessPlayingTrackRetriesArtworkAfterFailure(t *testing.T) {
	corelog.Logger = zap.NewNop()

	originalResolveArtworkFn := resolveArtworkFn
	defer func() {
		resolveArtworkFn = originalResolveArtworkFn
	}()

	var resolveMu sync.Mutex
	resolveCalls := 0
	resolveArtworkFn = func(
		_ *BasePlayerChecker,
		_ context.Context,
		_ common.PlayerInfoHandler,
	) (string, string, string) {
		resolveMu.Lock()
		defer resolveMu.Unlock()
		resolveCalls++
		if resolveCalls == 1 {
			return "", "", ""
		}
		return "https://cdn.example.com/cover.jpg", "image/jpeg", "object-key-1"
	}

	pushCount := atomic.Uint32{}
	playing := atomic.Bool{}
	cache := &sync.Map{}
	service := &stubTrackService{
		probeResult: tracklogic.TrackFavoriteProbeResult{
			Confidence: common.TrackMetadataConfidenceHigh,
		},
	}
	controller := &stubPlayerController{running: true, state: common.PlayerStatePlaying}
	checker := NewBasePlayerChecker(controller, common.PlayerAppleMusic, &pushCount, &playing, cache, service)
	defer checker.stopWorkers()

	info := &stubPlayerInfo{
		title:       "Track",
		album:       "Album",
		artist:      "Artist",
		position:    10,
		duration:    100,
		trackNumber: 3,
		discNumber:  1,
	}

	checker.processPlayingTrack(context.Background(), info)
	require.True(t, checker.waitAsyncIdle(2*time.Second))

	// 跳过冷却期直接触发下一次重试
	checker.stateMu.Lock()
	checker.artworkNextRetryAt = time.Time{}
	checker.stateMu.Unlock()

	checker.processPlayingTrack(context.Background(), info)
	require.True(t, checker.waitAsyncIdle(2*time.Second))

	resolveMu.Lock()
	totalCalls := resolveCalls
	resolveMu.Unlock()
	require.Equal(t, 2, totalCalls)
	require.Equal(t, "https://cdn.example.com/cover.jpg", checker.currentArtURL)
	require.Equal(t, "image/jpeg", checker.currentArtMime)
	require.Equal(t, "object-key-1", checker.currentArtObjectKey)
	require.True(t, checker.currentArtResolved)
}

func TestProcessPlayingTrackCachesControllerFavoriteWithinTTL(t *testing.T) {
	corelog.Logger = zap.NewNop()

	pushCount := atomic.Uint32{}
	playing := atomic.Bool{}
	cache := &sync.Map{}
	service := &stubTrackService{}
	controller := &stubPlayerController{running: true, state: common.PlayerStatePlaying, favorite: true}
	checker := NewBasePlayerChecker(controller, common.PlayerAppleMusic, &pushCount, &playing, cache, service)
	defer checker.stopWorkers()

	info := &stubPlayerInfo{
		title:       "Track",
		album:       "Album",
		artist:      "Artist",
		position:    10,
		duration:    100,
		trackNumber: 1,
		discNumber:  1,
	}

	checker.processPlayingTrack(context.Background(), info)
	require.True(t, checker.waitAsyncIdle(2*time.Second))
	checker.processPlayingTrack(context.Background(), info)
	require.True(t, checker.waitAsyncIdle(2*time.Second))
	require.Equal(t, 1, controller.getFavoriteCalls())

	checker.stateMu.Lock()
	checker.controllerFavoriteCheckedAt = time.Now().Add(-controllerFavoriteRefreshInterval - time.Second)
	checker.stateMu.Unlock()
	checker.processPlayingTrack(context.Background(), info)
	require.True(t, checker.waitAsyncIdle(2*time.Second))
	require.Equal(t, 2, controller.getFavoriteCalls())
}

func TestProcessPlayingTrackPassesTrackTraceContextToThresholdInput(t *testing.T) {
	corelog.Logger = zap.NewNop()

	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	defer otel.SetTracerProvider(previous)

	pushCount := atomic.Uint32{}
	playing := atomic.Bool{}
	cache := &sync.Map{}
	service := &stubTrackService{
		thresholdResult: tracklogic.PlaybackThresholdResult{Scrobbled: true},
	}
	controller := &stubPlayerController{running: true, state: common.PlayerStatePlaying, favorite: true}
	checker := NewBasePlayerChecker(controller, common.PlayerAppleMusic, &pushCount, &playing, cache, service)

	info := &stubPlayerInfo{
		title:       "Track Trace",
		album:       "Album",
		artist:      "Artist",
		position:    70,
		duration:    100,
		trackNumber: 1,
		discNumber:  1,
	}

	checker.processPlayingTrack(context.Background(), info)
	require.True(t, checker.waitAsyncIdle(2*time.Second))
	defer checker.stopWorkers()

	_, _, lastThreshold, _, _ := service.snapshotInputs()
	require.NotEmpty(t, lastThreshold.TraceID)
	require.NotEmpty(t, lastThreshold.RootSpanID)
	require.Equal(t, checker.currentTrackSpan.SpanContext().TraceID().String(), lastThreshold.TraceID)
	require.Equal(t, checker.currentTrackSpan.SpanContext().SpanID().String(), lastThreshold.RootSpanID)
	require.Equal(t, checker.currentTrackSpan.SpanContext().IsSampled(), lastThreshold.TraceSampled)
}

func TestProcessPlayingTrackTreatsLoopedTrackAsNewPlaybackSession(t *testing.T) {
	corelog.Logger = zap.NewNop()

	pushCount := atomic.Uint32{}
	playing := atomic.Bool{}
	cache := &sync.Map{}
	service := &stubTrackService{
		thresholdResult: tracklogic.PlaybackThresholdResult{Scrobbled: true},
	}
	controller := &stubPlayerController{running: true, state: common.PlayerStatePlaying, favorite: true}
	checker := NewBasePlayerChecker(controller, common.PlayerAppleMusic, &pushCount, &playing, cache, service)
	defer checker.stopWorkers()

	nearEnd := &stubPlayerInfo{
		title:       "Loop Track",
		album:       "Album",
		artist:      "Artist",
		position:    70,
		duration:    100,
		trackNumber: 1,
		discNumber:  1,
	}
	restarted := &stubPlayerInfo{
		title:       "Loop Track",
		album:       "Album",
		artist:      "Artist",
		position:    2,
		duration:    100,
		trackNumber: 1,
		discNumber:  1,
	}

	checker.processPlayingTrack(context.Background(), nearEnd)
	require.True(t, checker.waitAsyncIdle(2*time.Second))
	_, nowPlayingCalls, thresholdCalls := service.counts()
	require.Equal(t, 1, nowPlayingCalls)
	require.Equal(t, 1, thresholdCalls)
	require.Equal(t, uint32(1), pushCount.Load())
	require.True(t, checker.scrobbledTracks["Loop Track"])

	checker.processPlayingTrack(context.Background(), restarted)
	require.True(t, checker.waitAsyncIdle(2*time.Second))
	_, nowPlayingCalls, thresholdCalls = service.counts()
	require.Equal(t, 2, nowPlayingCalls)
	require.Equal(t, 1, thresholdCalls)
	require.False(t, checker.scrobbledTracks["Loop Track"])

	checker.processPlayingTrack(context.Background(), nearEnd)
	require.True(t, checker.waitAsyncIdle(2*time.Second))
	_, _, thresholdCalls = service.counts()
	require.Equal(t, 2, thresholdCalls)
	require.Equal(t, uint32(2), pushCount.Load())
	require.True(t, checker.scrobbledTracks["Loop Track"])
}

func TestProcessPlayingTrackAudirvanaWithoutMetadataHandleDoesNotPanic(t *testing.T) {
	corelog.Logger = zap.NewNop()

	pushCount := atomic.Uint32{}
	playing := atomic.Bool{}
	cache := &sync.Map{}
	service := &stubTrackService{
		thresholdResult: tracklogic.PlaybackThresholdResult{Scrobbled: true},
	}
	controller := &stubPlayerController{running: true, state: common.PlayerStatePlaying}
	checker := NewBasePlayerChecker(controller, common.PlayerAudirvana, &pushCount, &playing, cache, service)
	defer checker.stopWorkers()

	info := &AudirvanaTrackInfoWrapper{
		TrackInfo: &audirvana.TrackInfo{
			TrackBase: audirvana.TrackBase{
				Title:    "Audirvana Track",
				Album:    "Audirvana Album",
				Artist:   "Audirvana Artist",
				Duration: 100,
				Position: 70,
				Url:      "file:///music/audirvana-track.flac",
			},
		},
		baseWrapper: BaseWrapper{},
	}

	require.NotPanics(t, func() {
		checker.processPlayingTrack(context.Background(), info)
		require.True(t, checker.waitAsyncIdle(2*time.Second))
	})
	_, nowPlayingCalls, thresholdCalls := service.counts()
	_, _, lastThreshold, _, _ := service.snapshotInputs()
	require.Equal(t, 1, nowPlayingCalls)
	require.Equal(t, 1, thresholdCalls)
	require.Equal(t, common.PlayerAudirvana, lastThreshold.PlayerSource)
	require.Equal(t, uint32(1), pushCount.Load())
}

func TestHandleStopEventClearsAtomicPlayingWhenNoOtherPlayer(t *testing.T) {
	corelog.Logger = zap.NewNop()

	pushCount := atomic.Uint32{}
	playing := atomic.Bool{}
	playing.Store(true)
	cache := &sync.Map{}
	service := &stubTrackService{}
	controller := &stubPlayerController{}
	checker := NewBasePlayerChecker(controller, common.PlayerAppleMusic, &pushCount, &playing, cache, service)

	checker.handleStopEvent(context.Background())

	require.False(t, playing.Load())
}

func TestProcessPlayingTrackAddsThresholdSpanAndEvent(t *testing.T) {
	corelog.Logger = zap.NewNop()

	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	defer otel.SetTracerProvider(previous)

	pushCount := atomic.Uint32{}
	playing := atomic.Bool{}
	cache := &sync.Map{}
	service := &stubTrackService{
		thresholdResult: tracklogic.PlaybackThresholdResult{Scrobbled: true},
	}
	controller := &stubPlayerController{running: true, state: common.PlayerStatePlaying}
	checker := NewBasePlayerChecker(controller, common.PlayerAppleMusic, &pushCount, &playing, cache, service)

	info := &stubPlayerInfo{
		title:       "Threshold Track",
		album:       "Album",
		artist:      "Artist",
		position:    70,
		duration:    100,
		trackNumber: 1,
		discNumber:  1,
	}

	checker.processPlayingTrack(context.Background(), info)
	require.True(t, checker.waitAsyncIdle(2*time.Second))
	checker.handleStopEvent(context.Background())
	defer checker.stopWorkers()

	spans := waitForCheckerEndedSpans(t, recorder, 4)
	require.Contains(t, spanNamesWithoutTrackPlayback(spans), "player.handle_playback_threshold")
	rootSpan := findSpanByNameAndTrackTitle(
		t, spans, string(common.PlayerAppleMusic)+"_TrackPlayback", "Threshold Track",
	)
	require.Contains(t, spanEventNames(rootSpan), "scrobble_threshold_reached")
}

func TestProcessPlayingTrackAddsFavoriteSpanOnlyWhenFavoriteChanges(t *testing.T) {
	corelog.Logger = zap.NewNop()

	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	defer otel.SetTracerProvider(previous)

	pushCount := atomic.Uint32{}
	playing := atomic.Bool{}
	cache := &sync.Map{}
	service := &stubTrackService{}
	controller := &stubPlayerController{running: true, state: common.PlayerStatePlaying}
	checker := NewBasePlayerChecker(controller, common.PlayerAppleMusic, &pushCount, &playing, cache, service)

	info := &stubPlayerInfo{
		title:       "Track Favorite",
		album:       "Album",
		artist:      "Artist",
		position:    10,
		duration:    100,
		trackNumber: 1,
		discNumber:  1,
	}

	checker.processPlayingTrack(context.Background(), info)
	require.True(t, checker.waitAsyncIdle(2*time.Second))
	checker.processPlayingTrack(context.Background(), info)
	require.True(t, checker.waitAsyncIdle(2*time.Second))

	service.setProbeResult(tracklogic.TrackFavoriteProbeResult{
		TrackFavoriteProjection: tracklogic.TrackFavoriteProjection{
			AppleMusic:      true,
			AppleMusicState: common.TrackFavoriteStateFavorited,
			FavoriteState:   common.TrackFavoriteStateFavorited,
		},
	})
	checker.processPlayingTrack(context.Background(), info)
	require.True(t, checker.waitAsyncIdle(2*time.Second))
	checker.handleStopEvent(context.Background())
	defer checker.stopWorkers()

	spans := waitForCheckerEndedSpans(t, recorder, 4)
	require.ElementsMatch(
		t,
		[]string{
			"player.resolve_now_playing",
			"player.sync_favorite_state",
			"player.sync_favorite_state",
		},
		spanNamesWithoutTrackPlayback(spans),
	)
	rootSpan := findSpanByNameAndTrackTitle(
		t, spans, string(common.PlayerAppleMusic)+"_TrackPlayback", "Track Favorite",
	)
	require.Equal(
		t,
		[]string{"track_started", "favorite_state_changed", "player_stopped"},
		spanEventNames(rootSpan),
	)
}

func TestProcessPlayingTrackCreatesTrackPlaybackSpanBySession(t *testing.T) {
	corelog.Logger = zap.NewNop()

	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	defer otel.SetTracerProvider(previous)

	pushCount := atomic.Uint32{}
	playing := atomic.Bool{}
	cache := &sync.Map{}
	service := &stubTrackService{}
	controller := &stubPlayerController{running: true, state: common.PlayerStatePlaying}
	checker := NewBasePlayerChecker(controller, common.PlayerAppleMusic, &pushCount, &playing, cache, service)

	firstTrack := &stubPlayerInfo{
		title:       "Track A",
		album:       "Album",
		artist:      "Artist",
		position:    10,
		duration:    100,
		trackNumber: 1,
		discNumber:  1,
	}
	secondTrack := &stubPlayerInfo{
		title:       "Track B",
		album:       "Album",
		artist:      "Artist",
		position:    12,
		duration:    100,
		trackNumber: 2,
		discNumber:  1,
	}

	checker.processPlayingTrack(context.Background(), firstTrack)
	require.True(t, checker.waitAsyncIdle(2*time.Second))
	firstSpan := checker.currentTrackSpan
	require.NotNil(t, firstSpan)

	checker.processPlayingTrack(context.Background(), firstTrack)
	require.True(t, checker.waitAsyncIdle(2*time.Second))
	require.Same(t, firstSpan, checker.currentTrackSpan)

	checker.processPlayingTrack(context.Background(), secondTrack)
	require.True(t, checker.waitAsyncIdle(2*time.Second))
	spans := waitForCheckerEndedSpans(t, recorder, 5)
	require.GreaterOrEqual(t, len(spans), 5)
	rootSpan := findSpanByNameAndTrackTitle(
		t, spans, string(common.PlayerAppleMusic)+"_TrackPlayback", "Track A",
	)
	require.NotNil(t, rootSpan)
	require.Equal(
		t, map[string]string{
			"player.source":             string(common.PlayerAppleMusic),
			"track.title":               "Track A",
			"track.artist":              "Artist",
			"track.album":               "Album",
			"track.album_artist":        "Artist",
			"track.metadata_confidence": "medium",
		}, spanStringAttributes(rootSpan),
	)
	require.Equal(
		t, map[string]int64{
			"track.track_number": 1,
			"track.disc_number":  1,
			"track.duration_sec": 100,
		}, spanInt64Attributes(rootSpan),
	)
	require.ElementsMatch(
		t,
		[]string{
			"player.resolve_now_playing",
			"player.sync_favorite_state",
			"player.resolve_now_playing",
			"player.sync_favorite_state",
		},
		spanNamesWithoutTrackPlayback(spans),
	)
	require.Equal(t, []string{"track_started"}, spanEventNames(rootSpan))
	require.Equal(t, "Track B", checker.previousTrack)
	require.NotSame(t, firstSpan, checker.currentTrackSpan)

	checker.handleStopEvent(context.Background())
	spans = waitForCheckerEndedSpans(t, recorder, 6)
	require.GreaterOrEqual(t, len(spans), 6)
	require.Nil(t, checker.currentTrackSpan)
	require.Nil(t, checker.currentTrackCtx)

	checker.processPlayingTrack(context.Background(), secondTrack)
	require.True(t, checker.waitAsyncIdle(2*time.Second))
	defer checker.stopWorkers()
	spans = waitForCheckerEndedSpans(t, recorder, 8)
	require.GreaterOrEqual(t, len(spans), 8)
	stoppedRootSpan := findSpanByNameAndTrackTitle(
		t, spans, string(common.PlayerAppleMusic)+"_TrackPlayback", "Track B",
	)
	require.NotNil(t, stoppedRootSpan)
	require.Contains(t, spanEventNames(stoppedRootSpan), "player_stopped")
	require.NotNil(t, checker.currentTrackSpan)
	require.Equal(t, "Track B", checker.currentTrackSpanKey)
	_, nowPlayingCalls, _ := service.counts()
	require.Equal(t, 3, nowPlayingCalls)
}

func waitForCheckerEndedSpans(
	t *testing.T,
	recorder *tracetest.SpanRecorder,
	want int,
) []sdktrace.ReadOnlySpan {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		spans := recorder.Ended()
		if len(spans) >= want {
			return spans
		}
		time.Sleep(10 * time.Millisecond)
	}

	t.Fatalf("timed out waiting for %d ended spans", want)
	return nil
}

func findSpanByNameAndTrackTitle(
	t *testing.T,
	spans []sdktrace.ReadOnlySpan,
	name string,
	trackTitle string,
) sdktrace.ReadOnlySpan {
	t.Helper()

	for _, span := range spans {
		if span.Name() != name {
			continue
		}
		if spanStringAttributes(span)["track.title"] == trackTitle {
			return span
		}
	}
	t.Fatalf("span %s with track.title=%s not found", name, trackTitle)
	return nil
}

func spanNamesWithoutTrackPlayback(spans []sdktrace.ReadOnlySpan) []string {
	names := make([]string, 0, len(spans))
	for _, span := range spans {
		if strings.HasSuffix(span.Name(), "_TrackPlayback") {
			continue
		}
		names = append(names, span.Name())
	}
	return names
}

func spanEventNames(span sdktrace.ReadOnlySpan) []string {
	events := span.Events()
	names := make([]string, 0, len(events))
	for _, event := range events {
		names = append(names, event.Name)
	}
	return names
}

func spanStringAttributes(span sdktrace.ReadOnlySpan) map[string]string {
	attrs := make(map[string]string)
	for _, attr := range span.Attributes() {
		switch string(attr.Key) {
		case "player.source", "track.title", "track.artist", "track.album", "track.album_artist",
			"track.metadata_confidence":
			attrs[string(attr.Key)] = attr.Value.AsString()
		}
	}
	return attrs
}

func spanInt64Attributes(span sdktrace.ReadOnlySpan) map[string]int64 {
	attrs := make(map[string]int64)
	for _, attr := range span.Attributes() {
		switch string(attr.Key) {
		case "track.track_number", "track.disc_number", "track.duration_sec":
			attrs[string(attr.Key)] = attr.Value.AsInt64()
		}
	}
	return attrs
}

func TestProcessPlayingTrackBroadcastsImmediatelyWhenAsyncSideEffectsBlock(t *testing.T) {
	corelog.Logger = zap.NewNop()

	originalResolveArtworkFn := resolveArtworkFn
	defer func() {
		resolveArtworkFn = originalResolveArtworkFn
	}()

	gate := make(chan struct{})
	var closeOnce sync.Once
	defer closeOnce.Do(func() { close(gate) })

	resolveArtworkFn = func(
		_ *BasePlayerChecker,
		_ context.Context,
		_ common.PlayerInfoHandler,
	) (string, string, string) {
		<-gate
		return "https://cdn.example.com/blocked-cover.jpg", "image/jpeg", "key-blocked"
	}

	pushCount := atomic.Uint32{}
	playing := atomic.Bool{}
	cache := &sync.Map{}
	service := &stubTrackService{
		probeFn: func(_ context.Context, _ tracklogic.PlaybackEventInput) tracklogic.TrackFavoriteProbeResult {
			<-gate
			return tracklogic.TrackFavoriteProbeResult{
				TrackFavoriteProjection: tracklogic.TrackFavoriteProjection{
					AppleMusic:      true,
					AppleMusicState: common.TrackFavoriteStateFavorited,
					FavoriteState:   common.TrackFavoriteStateFavorited,
				},
			}
		},
		nowPlayingFn: func(_ context.Context, _ tracklogic.PlaybackEventInput) {
			<-gate
		},
		thresholdFn: func(_ context.Context, _ tracklogic.PlaybackEventInput) tracklogic.PlaybackThresholdResult {
			<-gate
			return tracklogic.PlaybackThresholdResult{Scrobbled: true}
		},
	}
	controller := &stubPlayerController{running: true, state: common.PlayerStatePlaying, favorite: true}
	checker := NewBasePlayerChecker(controller, common.PlayerAppleMusic, &pushCount, &playing, cache, service)
	defer checker.stopWorkers()

	// 即使所有外部 IO 全部挂起阻塞，热路径连续 4 次调用（含进度更新）也必须瞬时完成并更新缓存
	for idx, pos := range []float64{5, 8, 11, 70} {
		start := time.Now()
		checker.processPlayingTrack(context.Background(), &stubPlayerInfo{
			title:       "Blocked IO Track",
			album:       "Album",
			artist:      "Artist",
			position:    pos,
			duration:    100,
			trackNumber: 1,
			discNumber:  1,
		})
		require.Less(t, time.Since(start), 50*time.Millisecond, "round %d should not block", idx)

		raw, ok := cache.Load(common.PlayerAppleMusic)
		require.True(t, ok)
		ws := raw.(*websocket.WsInfo)
		require.Equal(t, "Blocked IO Track", ws.Data.Title)
		require.Equal(t, int64(pos), ws.Data.Position)
	}

	// 验证异步健康快照正在反映在途与排队状态
	health := checker.GetAsyncHealthSnapshot()
	require.True(t, health.ActivePlaying)
	require.Equal(t, 1, health.Channels[asyncChannelArtwork].InFlight)
	require.Equal(t, 1, health.Channels[asyncChannelFavorite].InFlight)

	closeOnce.Do(func() { close(gate) })
	require.True(t, checker.waitAsyncIdle(2*time.Second))
	require.Equal(t, uint32(1), pushCount.Load())
}

func TestProcessPlayingTrackRebroadcastsPatchedArtworkAndFavoriteWithoutPositionRollback(t *testing.T) {
	corelog.Logger = zap.NewNop()

	originalResolveArtworkFn := resolveArtworkFn
	defer func() {
		resolveArtworkFn = originalResolveArtworkFn
	}()

	artworkGate := make(chan struct{})
	favoriteGate := make(chan struct{})
	var closeArtOnce, closeFavOnce sync.Once
	defer func() {
		closeArtOnce.Do(func() { close(artworkGate) })
		closeFavOnce.Do(func() { close(favoriteGate) })
	}()

	resolveArtworkFn = func(
		_ *BasePlayerChecker,
		_ context.Context,
		_ common.PlayerInfoHandler,
	) (string, string, string) {
		<-artworkGate
		return "https://cdn.example.com/async-cover.jpg", "image/png", "async-key"
	}

	pushCount := atomic.Uint32{}
	playing := atomic.Bool{}
	cache := &sync.Map{}
	service := &stubTrackService{
		probeFn: func(_ context.Context, _ tracklogic.PlaybackEventInput) tracklogic.TrackFavoriteProbeResult {
			<-favoriteGate
			return tracklogic.TrackFavoriteProbeResult{
				TrackFavoriteProjection: tracklogic.TrackFavoriteProjection{
					AppleMusic:      true,
					LastFM:          true,
					AppleMusicState: common.TrackFavoriteStateFavorited,
					LastFMState:     common.TrackFavoriteStateFavorited,
					FavoriteState:   common.TrackFavoriteStateFavorited,
				},
				Confidence: common.TrackMetadataConfidenceHigh,
			}
		},
	}
	controller := &stubPlayerController{running: true, state: common.PlayerStatePlaying, favorite: true}
	checker := NewBasePlayerChecker(controller, common.PlayerAppleMusic, &pushCount, &playing, cache, service)
	defer checker.stopWorkers()

	// 第 1 次回调发首帧（position=10，封面和收藏尚未就绪）
	checker.processPlayingTrack(context.Background(), &stubPlayerInfo{
		title:       "Patch Track",
		album:       "Album",
		artist:      "Artist",
		position:    10,
		duration:    100,
		trackNumber: 1,
		discNumber:  1,
	})
	raw1, _ := cache.Load(common.PlayerAppleMusic)
	ws1 := raw1.(*websocket.WsInfo)
	require.Empty(t, ws1.Data.CoverArtURL)
	require.False(t, ws1.Data.AppleMusic)

	// 第 2 次轮询进度推进到 position=16
	checker.processPlayingTrack(context.Background(), &stubPlayerInfo{
		title:       "Patch Track",
		album:       "Album",
		artist:      "Artist",
		position:    16,
		duration:    100,
		trackNumber: 1,
		discNumber:  1,
	})

	// 放行封面和收藏异步回调：补推后的快照必须保留最新 position=16（绝不回退到 10），且已拼齐封面与红心
	closeArtOnce.Do(func() { close(artworkGate) })
	closeFavOnce.Do(func() { close(favoriteGate) })
	require.True(t, checker.waitAsyncIdle(2*time.Second))

	raw2, ok := cache.Load(common.PlayerAppleMusic)
	require.True(t, ok)
	ws2 := raw2.(*websocket.WsInfo)
	require.Equal(t, int64(16), ws2.Data.Position)
	require.Equal(t, "https://cdn.example.com/async-cover.jpg", ws2.Data.CoverArtURL)
	require.Equal(t, "image/png", ws2.Data.CoverArtMime)
	require.True(t, ws2.Data.AppleMusic)
	require.True(t, ws2.Data.LastFM)
	require.Equal(t, common.TrackFavoriteStateFavorited, ws2.Data.FavoriteState)
}

func TestStaleAsyncCallbacksIgnoredAfterTrackChangeAndStop(t *testing.T) {
	corelog.Logger = zap.NewNop()

	originalResolveArtworkFn := resolveArtworkFn
	defer func() {
		resolveArtworkFn = originalResolveArtworkFn
	}()

	staleArtGate := make(chan struct{})
	staleFavGate := make(chan struct{})
	var closeArtOnce, closeFavOnce sync.Once
	defer func() {
		closeArtOnce.Do(func() { close(staleArtGate) })
		closeFavOnce.Do(func() { close(staleFavGate) })
	}()

	resolveArtworkFn = func(
		_ *BasePlayerChecker,
		_ context.Context,
		info common.PlayerInfoHandler,
	) (string, string, string) {
		if info.GetTitle() == "Old Track" {
			<-staleArtGate
			return "https://cdn.example.com/old-cover.jpg", "image/jpeg", "old-key"
		}
		return "https://cdn.example.com/new-cover.jpg", "image/jpeg", "new-key"
	}

	pushCount := atomic.Uint32{}
	playing := atomic.Bool{}
	cache := &sync.Map{}
	service := &stubTrackService{
		probeFn: func(_ context.Context, input tracklogic.PlaybackEventInput) tracklogic.TrackFavoriteProbeResult {
			if input.Track == "Old Track" {
				<-staleFavGate
				return tracklogic.TrackFavoriteProbeResult{
					TrackFavoriteProjection: tracklogic.TrackFavoriteProjection{
						AppleMusic:      true,
						AppleMusicState: common.TrackFavoriteStateFavorited,
						FavoriteState:   common.TrackFavoriteStateFavorited,
					},
				}
			}
			return tracklogic.TrackFavoriteProbeResult{
				TrackFavoriteProjection: tracklogic.TrackFavoriteProjection{
					AppleMusicState: common.TrackFavoriteStateNotFavorited,
					LastFMState:     common.TrackFavoriteStateNotFavorited,
					FavoriteState:   common.TrackFavoriteStateNotFavorited,
				},
			}
		},
	}
	controller := &stubPlayerController{running: true, state: common.PlayerStatePlaying}
	checker := NewBasePlayerChecker(controller, common.PlayerAppleMusic, &pushCount, &playing, cache, service)
	defer checker.stopWorkers()

	// 1. 播放 Old Track，使其封面和收藏异步回调挂起在 gate 上
	checker.processPlayingTrack(context.Background(), &stubPlayerInfo{
		title:       "Old Track",
		album:       "Old Album",
		artist:      "Artist",
		position:    10,
		duration:    100,
		trackNumber: 1,
		discNumber:  1,
	})

	// 2. 模拟 Old Track 的收藏回调超时未回，立即切到 New Track
	// 先将 favoriteInFlightStartedAt 回拨超过宽限期以测试备用槽位不被旧歌阻塞
	checker.stateMu.Lock()
	checker.favoriteInFlightStartedAt = time.Now().Add(-favoriteInFlightGracePeriod - time.Second)
	checker.stateMu.Unlock()

	checker.processPlayingTrack(context.Background(), &stubPlayerInfo{
		title:       "New Track",
		album:       "New Album",
		artist:      "Artist",
		position:    3,
		duration:    120,
		trackNumber: 2,
		discNumber:  1,
	})

	// 3. 放行 Old Track 迟到的封面与收藏回调，校验绝不污染 New Track
	closeArtOnce.Do(func() { close(staleArtGate) })
	closeFavOnce.Do(func() { close(staleFavGate) })
	require.True(t, checker.waitAsyncIdle(2*time.Second))

	raw, ok := cache.Load(common.PlayerAppleMusic)
	require.True(t, ok)
	ws := raw.(*websocket.WsInfo)
	require.Equal(t, "New Track", ws.Data.Title)
	require.Equal(t, "https://cdn.example.com/new-cover.jpg", ws.Data.CoverArtURL)
	require.False(t, ws.Data.AppleMusic)

	// 4. 再测试停止播放后旧回调不得重新写入缓存或拉起播放
	artStopGate := make(chan struct{})
	resolveArtworkFn = func(_ *BasePlayerChecker, _ context.Context, _ common.PlayerInfoHandler) (string, string, string) {
		<-artStopGate
		return "https://cdn.example.com/after-stop.jpg", "image/jpeg", "stop-key"
	}
	checker.processPlayingTrack(context.Background(), &stubPlayerInfo{
		title:       "Stopped Track",
		album:       "Album",
		artist:      "Artist",
		position:    5,
		duration:    100,
		trackNumber: 3,
		discNumber:  1,
	})
	cache.Delete(common.PlayerAppleMusic)
	checker.handleStopEvent(context.Background())
	close(artStopGate)
	require.True(t, checker.waitAsyncIdle(2*time.Second))

	_, existsAfterStop := cache.Load(common.PlayerAppleMusic)
	require.False(t, existsAfterStop)
	require.False(t, playing.Load())
}

func TestRapidTrackSwitchesCoalesceNowPlayingUpdates(t *testing.T) {
	corelog.Logger = zap.NewNop()

	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	var once sync.Once
	defer once.Do(func() { close(releaseFirst) })

	pushCount := atomic.Uint32{}
	playing := atomic.Bool{}
	cache := &sync.Map{}
	service := &stubTrackService{
		nowPlayingFn: func(_ context.Context, input tracklogic.PlaybackEventInput) {
			if input.Track == "Track A" {
				close(firstStarted)
				<-releaseFirst
			}
		},
	}
	controller := &stubPlayerController{running: true, state: common.PlayerStatePlaying}
	checker := NewBasePlayerChecker(controller, common.PlayerAppleMusic, &pushCount, &playing, cache, service)
	defer checker.stopWorkers()

	// 播放 Track A 并等待 worker 真正开始处理 A，随后在 A 阻塞期间快速连切 B -> C -> D
	checker.processPlayingTrack(context.Background(), &stubPlayerInfo{title: "Track A", album: "Al", artist: "Ar", position: 1, duration: 100})
	<-firstStarted

	checker.processPlayingTrack(context.Background(), &stubPlayerInfo{title: "Track B", album: "Al", artist: "Ar", position: 1, duration: 100})
	checker.processPlayingTrack(context.Background(), &stubPlayerInfo{title: "Track C", album: "Al", artist: "Ar", position: 1, duration: 100})
	checker.processPlayingTrack(context.Background(), &stubPlayerInfo{title: "Track D", album: "Al", artist: "Ar", position: 1, duration: 100})

	once.Do(func() { close(releaseFirst) })
	require.True(t, checker.waitAsyncIdle(2*time.Second))

	_, _, _, nowPlayingList, _ := service.snapshotInputs()
	require.Equal(t, []string{"Track A", "Track D"}, nowPlayingList)
}

func TestScrobbleQueuePreservesOrderWithoutBlockingPolling(t *testing.T) {
	corelog.Logger = zap.NewNop()

	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	var once sync.Once
	defer once.Do(func() { close(releaseFirst) })

	pushCount := atomic.Uint32{}
	playing := atomic.Bool{}
	cache := &sync.Map{}
	service := &stubTrackService{
		thresholdResult: tracklogic.PlaybackThresholdResult{Scrobbled: true},
		thresholdFn: func(_ context.Context, input tracklogic.PlaybackEventInput) tracklogic.PlaybackThresholdResult {
			if input.Track == "Scrobble 1" {
				close(firstStarted)
				<-releaseFirst
			}
			return tracklogic.PlaybackThresholdResult{Scrobbled: true}
		},
	}
	controller := &stubPlayerController{running: true, state: common.PlayerStatePlaying}
	checker := NewBasePlayerChecker(controller, common.PlayerAppleMusic, &pushCount, &playing, cache, service)
	defer checker.stopWorkers()

	checker.processPlayingTrack(context.Background(), &stubPlayerInfo{title: "Scrobble 1", album: "Al", artist: "Ar", position: 70, duration: 100})
	<-firstStarted

	// 第 1 条阻塞期间继续达标第 2、第 3 首曲目，轮询不得阻塞且必须全部保序入队
	start := time.Now()
	checker.processPlayingTrack(context.Background(), &stubPlayerInfo{title: "Scrobble 2", album: "Al", artist: "Ar", position: 70, duration: 100})
	checker.processPlayingTrack(context.Background(), &stubPlayerInfo{title: "Scrobble 3", album: "Al", artist: "Ar", position: 70, duration: 100})
	require.Less(t, time.Since(start), 50*time.Millisecond)

	once.Do(func() { close(releaseFirst) })
	require.True(t, checker.waitAsyncIdle(2*time.Second))

	_, _, _, _, thresholdList := service.snapshotInputs()
	require.Equal(t, []string{"Scrobble 1", "Scrobble 2", "Scrobble 3"}, thresholdList)
	require.Equal(t, uint32(3), pushCount.Load())
}

type stubEventDrivenController struct {
	mu            sync.Mutex
	snapshotCalls int
	legacyCalls   int
	running       bool
	state         string
	info          common.PlayerInfoHandler
	eventCh       chan struct{}
	stopped       atomic.Bool
}

func (s *stubEventDrivenController) Start(ctx context.Context) (<-chan struct{}, func()) {
	return s.eventCh, func() { s.stopped.Store(true) }
}

func (s *stubEventDrivenController) Snapshot(ctx context.Context) (bool, string, common.PlayerInfoHandler, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.snapshotCalls++
	return s.running, s.state, s.info, nil
}

func (s *stubEventDrivenController) CollectorHealth() *applemusic.HelperHealth {
	return &applemusic.HelperHealth{Mode: "helper", Connected: true, Running: s.running}
}

func (s *stubEventDrivenController) IsRunning(ctx context.Context) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.legacyCalls++
	return s.running
}

func (s *stubEventDrivenController) GetState(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.legacyCalls++
	return s.state, nil
}

func (s *stubEventDrivenController) GetNowPlayingTrackInfo(ctx context.Context) common.PlayerInfoHandler {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.legacyCalls++
	return s.info
}

func (s *stubEventDrivenController) SetFavorite(ctx context.Context) error { return nil }

func (s *stubEventDrivenController) IsFavorite(ctx context.Context) bool { return false }

func TestCheckPlayingTrackEventDrivenWakesImmediatelyAndUsesSnapshot(t *testing.T) {
	corelog.Logger = zap.NewNop()

	pushCount := atomic.Uint32{}
	playing := atomic.Bool{}
	cache := &sync.Map{}
	service := &stubTrackService{}
	ctrl := &stubEventDrivenController{
		running: true,
		state:   common.PlayerStatePlaying,
		info: &stubPlayerInfo{
			title:       "Event Driven Song",
			album:       "Event Album",
			artist:      "Event Artist",
			position:    12,
			duration:    240,
			trackNumber: 1,
			discNumber:  1,
		},
		eventCh: make(chan struct{}, 1),
	}
	checker := NewBasePlayerChecker(ctrl, common.PlayerAppleMusic, &pushCount, &playing, cache, service)
	checker.defaultSleep = 5 * time.Second
	checker.longSleep = 30 * time.Second

	stopCh := make(chan struct{})
	doneCh := make(chan struct{})
	go func() {
		defer close(doneCh)
		checker.CheckPlayingTrack(context.Background(), stopCh)
	}()

	// 立即推送事件，必须在远小于 5 秒 ticker 的几十毫秒内完成 Snapshot 采集与缓存写入
	ctrl.eventCh <- struct{}{}

	require.Eventually(t, func() bool {
		raw, ok := cache.Load(common.PlayerAppleMusic)
		if !ok {
			return false
		}
		ws, ok := raw.(*websocket.WsInfo)
		return ok && ws.Data.Title == "Event Driven Song"
	}, 2*time.Second, 10*time.Millisecond)

	health := checker.GetAsyncHealthSnapshot()
	require.NotNil(t, health.Collector)
	require.Equal(t, "helper", health.Collector.Mode)

	ctrl.mu.Lock()
	snapshotCalls := ctrl.snapshotCalls
	legacyCalls := ctrl.legacyCalls
	ctrl.mu.Unlock()
	require.GreaterOrEqual(t, snapshotCalls, 1)
	require.Equal(t, 0, legacyCalls)

	close(stopCh)
	<-doneCh
	require.True(t, ctrl.stopped.Load())
}

func TestAppleMusicPlayerControllerSnapshotFallsBackWhenHelperUnavailable(t *testing.T) {
	corelog.Logger = zap.NewNop()
	t.Setenv("SONIC_LENS_APPLEMUSIC_HELPER", "/nonexistent/sonic-applemusic-helper-missing")

	ctrl := NewAppleMusicPlayerController()
	_, stop := ctrl.Start(t.Context())
	defer stop()

	health := ctrl.CollectorHealth()
	require.NotNil(t, health)
	require.Equal(t, "fallback", health.Mode)

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	require.NotPanics(t, func() {
		_, _, _, _ = ctrl.Snapshot(ctx)
	})
}

func TestDispatchArtworkResolvePersistsObjectStorageCoverOnly(t *testing.T) {
	corelog.Logger = zap.NewNop()

	originalResolveArtworkFn := resolveArtworkFn
	originalEnsureAlbumCoverFn := ensureAlbumCoverFn
	t.Cleanup(func() {
		resolveArtworkFn = originalResolveArtworkFn
		ensureAlbumCoverFn = originalEnsureAlbumCoverFn
	})

	pushCount := atomic.Uint32{}
	playing := atomic.Bool{}
	cache := &sync.Map{}
	service := &stubTrackService{}
	controller := &stubPlayerController{running: true, state: common.PlayerStatePlaying}
	checker := NewBasePlayerChecker(controller, common.PlayerAppleMusic, &pushCount, &playing, cache, service)
	defer checker.stopWorkers()

	ensureCh := make(chan artworklogic.EnsureAlbumCoverInput, 2)
	ensureAlbumCoverFn = func(_ context.Context, input artworklogic.EnsureAlbumCoverInput) error {
		ensureCh <- input
		return nil
	}

	// 1. 返回对象存储封面时，应立即回调 EnsureAlbumCover 并透传 AlbumSubtitle
	resolveArtworkFn = func(_ *BasePlayerChecker, _ context.Context, _ common.PlayerInfoHandler) (string, string, string) {
		return "/album/v1/originals/fad8f0af", "image/jpeg", "v1/originals/fad8f0af"
	}
	checker.processPlayingTrack(t.Context(), &stubPlayerInfo{
		title:         "Untitled #1",
		album:         "( )",
		albumSubtitle: "2022 Remaster",
		artist:        "Sigur Rós",
		position:      10,
		duration:      395,
		trackNumber:   1,
		discNumber:    1,
	})
	require.True(t, checker.waitAsyncIdle(2*time.Second))
	got := <-ensureCh
	require.Equal(t, "Sigur Rós", got.Artist)
	require.Equal(t, "( )", got.Album)
	require.Equal(t, "2022 Remaster", got.AlbumSubtitle)
	require.Equal(t, "v1/originals/fad8f0af", got.CoverArtObjectKey)

	// 2. 返回纯内存临时封面（objectKey 为空）时，不应误写入 album 表
	resolveArtworkFn = func(_ *BasePlayerChecker, _ context.Context, _ common.PlayerInfoHandler) (string, string, string) {
		return "/api/artwork/mem-only-key", "image/jpeg", ""
	}
	checker.processPlayingTrack(t.Context(), &stubPlayerInfo{
		title:         "Untitled #2",
		album:         "( )",
		albumSubtitle: "2022 Remaster",
		artist:        "Sigur Rós",
		position:      10,
		duration:      454,
		trackNumber:   2,
		discNumber:    1,
	})
	require.True(t, checker.waitAsyncIdle(2*time.Second))
	require.Empty(t, ensureCh)
}

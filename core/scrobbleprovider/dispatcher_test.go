package scrobbleprovider

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type fakeProvider struct {
	name            ProviderName
	favAvailable    bool
	nowPlayingErr   error
	scrobbleErr     error
	isFavResult     bool
	isFavErr        error
	setFavErr       error
	scrobbleCalls   int
	nowPlayingCalls int
	isFavCalls      int
	setFavCalls     int
}

func (f *fakeProvider) Name() ProviderName        { return f.name }
func (f *fakeProvider) Capabilities() Capabilities { return Capabilities{NowPlaying: true, Scrobble: true, FavoriteRead: true, FavoriteWrite: true} }
func (f *fakeProvider) IsFavoriteAvailable() bool { return f.favAvailable }
func (f *fakeProvider) UpdateNowPlaying(context.Context, TrackPayload) error {
	f.nowPlayingCalls++
	return f.nowPlayingErr
}
func (f *fakeProvider) Scrobble(context.Context, TrackPayload) error {
	f.scrobbleCalls++
	return f.scrobbleErr
}
func (f *fakeProvider) ScrobbleBatch(context.Context, []TrackPayload) error {
	f.scrobbleCalls++
	return f.scrobbleErr
}
func (f *fakeProvider) IsFavorite(context.Context, TrackPayload) (bool, error) {
	f.isFavCalls++
	return f.isFavResult, f.isFavErr
}
func (f *fakeProvider) SetFavorite(context.Context, TrackPayload, bool) error {
	f.setFavCalls++
	return f.setFavErr
}

func TestDispatcherScrobbleFanOutTolerance(t *testing.T) {
	lfm := &fakeProvider{name: ProviderLastFM, favAvailable: true, scrobbleErr: errors.New("lastfm down")}
	lbz := &fakeProvider{name: ProviderListenBrainz, favAvailable: true}

	d := NewDispatcher(
		map[ProviderName]Provider{ProviderLastFM: lfm, ProviderListenBrainz: lbz},
		DispatcherConfig{
			ScrobbleTargets: []ProviderName{ProviderLastFM, ProviderListenBrainz},
		},
	)

	err := d.Scrobble(t.Context(), TrackPayload{Artist: "A", Track: "T"})
	require.Error(t, err, "任一端失败应返回错误以便保留未上报状态等待补推")
	require.Equal(t, 1, lfm.scrobbleCalls, "单端失败不应阻断其他端调用")
	require.Equal(t, 1, lbz.scrobbleCalls, "单端失败不应阻断其他端调用")

	lfm.scrobbleErr = nil
	err = d.Scrobble(t.Context(), TrackPayload{Artist: "A", Track: "T"})
	require.NoError(t, err, "所有目标端成功时应返回 nil")
}

func TestDispatcherDegradedDedupPerTrack(t *testing.T) {
	lbz := &fakeProvider{
		name:         ProviderListenBrainz,
		favAvailable: true,
		isFavErr:     ErrMissingRecordingMBID,
	}
	d := NewDispatcher(
		map[ProviderName]Provider{ProviderListenBrainz: lbz},
		DispatcherConfig{
			FavoriteTargets: []ProviderName{ProviderListenBrainz},
		},
	)

	track1 := TrackPayload{Artist: "Jeff Buckley", Album: "Grace", Track: "Grace"}
	d.ProbeFavorites(t.Context(), track1)
	d.ProbeFavorites(t.Context(), track1)
	d.ProbeFavorites(t.Context(), track1)

	snap := d.HealthSnapshots()[ProviderListenBrainz]
	require.Equal(t, uint64(1), snap.TotalDegraded, "同一首歌连续降级探测只应记 1 次")

	track2 := TrackPayload{Artist: "U2", Album: "All That You Can't Leave Behind", Track: "Beautiful Day"}
	d.ProbeFavorites(t.Context(), track2)
	snap = d.HealthSnapshots()[ProviderListenBrainz]
	require.Equal(t, uint64(2), snap.TotalDegraded, "切歌后新的降级探测应再次计数")
}

func TestDispatcherSetFavoritesMixedDegradation(t *testing.T) {
	lfm := &fakeProvider{
		name:         ProviderLastFM,
		favAvailable: true,
		setFavErr:    errors.Join(ErrFavoriteUnsupported, errors.New("pro required")),
	}
	lbz := &fakeProvider{
		name:         ProviderListenBrainz,
		favAvailable: true,
	}

	d := NewDispatcher(
		map[ProviderName]Provider{ProviderLastFM: lfm, ProviderListenBrainz: lbz},
		DispatcherConfig{
			FavoriteTargets: []ProviderName{ProviderLastFM, ProviderListenBrainz},
		},
	)

	results := d.SetFavorites(t.Context(), TrackPayload{Artist: "A", Track: "T", RecordingMBID: "mbid-1"}, true)
	require.True(t, results[ProviderLastFM].Degraded)
	require.False(t, results[ProviderLastFM].Succeeded)
	require.True(t, results[ProviderListenBrainz].Succeeded)
	require.False(t, results[ProviderListenBrainz].Degraded)

	d.RecordAuthStatus(ProviderListenBrainz, true, "vincentch1n")
	d.RecordAuthStatus(ProviderLastFM, true, "session_ready")
	snapshots := d.HealthSnapshots()
	require.True(t, snapshots[ProviderListenBrainz].AuthChecked)
	require.True(t, snapshots[ProviderListenBrainz].AuthOK)
	require.Equal(t, "vincentch1n", snapshots[ProviderListenBrainz].AuthMessage)
	require.Equal(t, uint64(1), snapshots[ProviderListenBrainz].TotalSuccesses)
	require.Equal(t, uint64(1), snapshots[ProviderLastFM].TotalDegraded)
}

func TestDispatcherCircuitBreakerOpensAndRecovers(t *testing.T) {
	lbz := &fakeProvider{
		name:         ProviderListenBrainz,
		favAvailable: true,
		scrobbleErr:  errors.New("500 internal error"),
	}
	d := NewDispatcher(
		map[ProviderName]Provider{ProviderListenBrainz: lbz},
		DispatcherConfig{ScrobbleTargets: []ProviderName{ProviderListenBrainz}},
	)
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	d.nowFunc = func() time.Time { return now }

	for range defaultCircuitFailureThreshold {
		_ = d.Scrobble(t.Context(), TrackPayload{Artist: "A", Track: "T"})
	}
	require.True(t, d.IsCircuitOpen(ProviderListenBrainz))
	require.Equal(t, CircuitOpen, d.HealthSnapshots()[ProviderListenBrainz].CircuitState)

	// 熔断开启期间应短路跳过实际请求。
	callsBefore := lbz.scrobbleCalls
	res := d.ScrobbleDetailed(t.Context(), TrackPayload{Artist: "A", Track: "T"})
	require.True(t, res[ProviderListenBrainz].CircuitOpen)
	require.Equal(t, callsBefore, lbz.scrobbleCalls)

	// 冷却期结束后半开探针成功即恢复闭合。
	now = now.Add(defaultCircuitCooldown + time.Second)
	lbz.scrobbleErr = nil
	res = d.ScrobbleDetailed(t.Context(), TrackPayload{Artist: "A", Track: "T"})
	require.True(t, res[ProviderListenBrainz].Succeeded)
	require.False(t, d.IsCircuitOpen(ProviderListenBrainz))
	require.Equal(t, CircuitClosed, d.HealthSnapshots()[ProviderListenBrainz].CircuitState)
}

func TestDispatcherCircuitOpenShortCircuitsNowPlayingAndProbeAndBatch(t *testing.T) {
	lbz := &fakeProvider{
		name:         ProviderListenBrainz,
		favAvailable: true,
		scrobbleErr:  errors.New("down"),
	}
	lfm := &fakeProvider{
		name:         ProviderLastFM,
		favAvailable: true,
	}
	d := NewDispatcher(
		map[ProviderName]Provider{ProviderListenBrainz: lbz, ProviderLastFM: lfm},
		DispatcherConfig{
			NowPlayingTargets: []ProviderName{ProviderListenBrainz, ProviderLastFM},
			ScrobbleTargets:   []ProviderName{ProviderListenBrainz, ProviderLastFM},
			FavoriteTargets:   []ProviderName{ProviderListenBrainz},
		},
	)
	now := time.Date(2026, 12, 23, 18, 0, 0, 0, time.UTC)
	d.nowFunc = func() time.Time { return now }

	// 触发 ListenBrainz 熔断。
	for range defaultCircuitFailureThreshold {
		_ = d.ScrobbleBatchToProvider(t.Context(), ProviderListenBrainz, []TrackPayload{{Artist: "A", Track: "T"}})
	}
	require.True(t, d.IsCircuitOpen(ProviderListenBrainz))

	// NowPlaying 应跳过熔断的 LB，但不阻塞 Last.fm 正常上报。
	require.NoError(t, d.UpdateNowPlaying(t.Context(), TrackPayload{Artist: "A", Track: "T"}))
	require.Equal(t, 0, lbz.nowPlayingCalls)
	require.Equal(t, 1, lfm.nowPlayingCalls)

	// ProbeFavorites 熔断期间直接返回 Degraded + ErrCircuitOpen。
	probes := d.ProbeFavorites(t.Context(), TrackPayload{Artist: "A", Track: "T"})
	require.True(t, probes[ProviderListenBrainz].Degraded)
	require.ErrorIs(t, probes[ProviderListenBrainz].Err, ErrCircuitOpen)

	// ScrobbleBatchToProvider 熔断期间直接返回 ErrCircuitOpen。
	err := d.ScrobbleBatchToProvider(t.Context(), ProviderListenBrainz, []TrackPayload{{Artist: "A", Track: "T"}})
	require.ErrorIs(t, err, ErrCircuitOpen)
}

func TestDispatcherProbeCircuitIsolatedFromCoreScrobble(t *testing.T) {
	lbz := &fakeProvider{
		name:         ProviderListenBrainz,
		favAvailable: true,
		isFavErr:     errors.New("invalid character '<' looking for beginning of value"),
	}
	d := NewDispatcher(
		map[ProviderName]Provider{ProviderListenBrainz: lbz},
		DispatcherConfig{
			NowPlayingTargets: []ProviderName{ProviderListenBrainz},
			ScrobbleTargets:   []ProviderName{ProviderListenBrainz},
			FavoriteTargets:   []ProviderName{ProviderListenBrainz},
		},
	)
	now := time.Date(2026, 12, 24, 15, 13, 48, 0, time.UTC)
	d.nowFunc = func() time.Time { return now }

	track := TrackPayload{Artist: "朴树", Album: "我去2000年", Track: "NEW BOY", RecordingMBID: "mbid-1"}
	for range defaultCircuitFailureThreshold {
		d.ProbeFavorites(t.Context(), track)
	}

	// 探测连续失败仅打开探测熔断器，不影响核心写通道。
	require.False(t, d.IsCircuitOpen(ProviderListenBrainz))
	snap := d.HealthSnapshots()[ProviderListenBrainz]
	require.Equal(t, CircuitClosed, snap.CircuitState)
	require.Equal(t, CircuitOpen, snap.ProbeCircuitState)

	// 再次探测应被探测熔断器短路，不再实际调用 IsFavorite。
	callsBefore := lbz.isFavCalls
	probes := d.ProbeFavorites(t.Context(), track)
	require.Equal(t, callsBefore, lbz.isFavCalls)
	require.True(t, probes[ProviderListenBrainz].Degraded)
	require.ErrorIs(t, probes[ProviderListenBrainz].Err, ErrCircuitOpen)

	// 同一时间核心写通道（NowPlaying / Scrobble / Batch / SetFavorite）均应正常执行。
	require.NoError(t, d.UpdateNowPlaying(t.Context(), track))
	require.Equal(t, 1, lbz.nowPlayingCalls)

	res := d.ScrobbleDetailed(t.Context(), track)
	require.True(t, res[ProviderListenBrainz].Succeeded)
	require.Equal(t, 1, lbz.scrobbleCalls)

	require.NoError(t, d.ScrobbleBatchToProvider(t.Context(), ProviderListenBrainz, []TrackPayload{track}))
	require.Equal(t, 2, lbz.scrobbleCalls)

	favOp := d.SetFavoriteToProvider(t.Context(), ProviderListenBrainz, track, true)
	require.True(t, favOp.Succeeded)
	require.Equal(t, 1, lbz.setFavCalls)

	// 冷却期结束后恢复成功，探测熔断器闭合。
	now = now.Add(defaultCircuitCooldown + time.Second)
	lbz.isFavErr = nil
	lbz.isFavResult = true
	probes = d.ProbeFavorites(t.Context(), track)
	require.True(t, probes[ProviderListenBrainz].Known)
	require.True(t, probes[ProviderListenBrainz].Favorited)
	require.Equal(t, CircuitClosed, d.HealthSnapshots()[ProviderListenBrainz].ProbeCircuitState)
}

func TestDispatcherProbeDoesNotStealCoreHalfOpenSlot(t *testing.T) {
	lbz := &fakeProvider{
		name:         ProviderListenBrainz,
		favAvailable: true,
		scrobbleErr:  errors.New("503 service unavailable"),
		isFavErr:     errors.New("context deadline exceeded"),
	}
	d := NewDispatcher(
		map[ProviderName]Provider{ProviderListenBrainz: lbz},
		DispatcherConfig{
			ScrobbleTargets: []ProviderName{ProviderListenBrainz},
			FavoriteTargets: []ProviderName{ProviderListenBrainz},
		},
	)
	now := time.Date(2026, 12, 24, 15, 17, 0, 0, time.UTC)
	d.nowFunc = func() time.Time { return now }

	track := TrackPayload{Artist: "朴树", Album: "我去2000年", Track: "妈妈,我...", RecordingMBID: "mbid-2"}
	for range defaultCircuitFailureThreshold {
		_ = d.Scrobble(t.Context(), track)
	}
	require.True(t, d.IsCircuitOpen(ProviderListenBrainz))

	// 推进超过冷却期，核心熔断器进入可半开试探窗口。
	now = now.Add(defaultCircuitCooldown + time.Second)

	// 此时先触发一次会失败的收藏探测，不应抢占核心 HalfOpen 名额或将核心打回 Open。
	probes := d.ProbeFavorites(t.Context(), track)
	require.False(t, probes[ProviderListenBrainz].Known)
	require.False(t, d.IsCircuitOpen(ProviderListenBrainz))
	require.Equal(t, CircuitHalfOpen, d.HealthSnapshots()[ProviderListenBrainz].CircuitState)

	// 紧接着核心写通道仍可使用半开试探并成功恢复闭合。
	lbz.scrobbleErr = nil
	res := d.ScrobbleDetailed(t.Context(), track)
	require.True(t, res[ProviderListenBrainz].Succeeded)
	require.Equal(t, CircuitClosed, d.HealthSnapshots()[ProviderListenBrainz].CircuitState)
}

func TestResetCircuitAndProbeProviderAuth(t *testing.T) {
	lbz := &fakeProvider{name: ProviderListenBrainz, scrobbleErr: errors.New("timeout")}
	d := NewDispatcher(
		map[ProviderName]Provider{ProviderListenBrainz: lbz},
		DispatcherConfig{ScrobbleTargets: []ProviderName{ProviderListenBrainz}},
	)
	track := TrackPayload{Artist: "A", Track: "T"}

	// 连续失败 3 次触发熔断
	for range 3 {
		_ = d.ScrobbleDetailed(t.Context(), track)
	}
	require.Equal(t, CircuitOpen, d.HealthSnapshots()[ProviderListenBrainz].CircuitState)

	// 手动重置熔断器后恢复 Closed 并清零连续失败
	snap, ok := d.ResetCircuit(ProviderListenBrainz)
	require.True(t, ok)
	require.Equal(t, CircuitClosed, snap.CircuitState)
	require.Equal(t, uint64(0), snap.ConsecutiveFailures)
	require.Empty(t, snap.LastError)

	// 不存在的端返回 false / ErrProviderNotFound
	_, ok = d.ResetCircuit(ProviderName("unknown"))
	require.False(t, ok)
	_, err := d.ProbeProviderAuth(t.Context(), ProviderName("unknown"))
	require.ErrorIs(t, err, ErrProviderNotFound)

	// 注册探测回调：先失败再成功，成功时自动复位熔断器
	d.SetAuthProbeFunc(ProviderListenBrainz, func(_ context.Context) (bool, string) {
		return false, "deadline exceeded"
	})
	snap, err = d.ProbeProviderAuth(t.Context(), ProviderListenBrainz)
	require.NoError(t, err)
	require.True(t, snap.AuthChecked)
	require.False(t, snap.AuthOK)
	require.Equal(t, "deadline exceeded", snap.AuthMessage)

	for range 3 {
		_ = d.ScrobbleDetailed(t.Context(), track)
	}
	require.Equal(t, CircuitOpen, d.HealthSnapshots()[ProviderListenBrainz].CircuitState)

	d.SetAuthProbeFunc(ProviderListenBrainz, func(_ context.Context) (bool, string) {
		return true, "vincentch1n"
	})
	snap, err = d.ProbeProviderAuth(t.Context(), ProviderListenBrainz)
	require.NoError(t, err)
	require.True(t, snap.AuthOK)
	require.Equal(t, "vincentch1n", snap.AuthMessage)
	require.Equal(t, CircuitClosed, snap.CircuitState)
}

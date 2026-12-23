package scrobbleprovider

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"time"

	"go.uber.org/zap"

	alog "github.com/vincentchyu/sonic-lens/core/log"
)

// ProviderHealthSnapshot 描述单个上报端当前的连接、路由与调用健康快照，供 /health 暴露。
type ProviderHealthSnapshot struct {
	Name                ProviderName `json:"name"`
	Registered          bool         `json:"registered"`
	FavoriteAvailable   bool         `json:"favorite_available"`
	NowPlayingEnabled   bool         `json:"now_playing_enabled"`
	ScrobbleEnabled     bool         `json:"scrobble_enabled"`
	FavoriteEnabled     bool         `json:"favorite_enabled"`
	AuthChecked         bool         `json:"auth_checked"`
	AuthOK              bool         `json:"auth_ok"`
	AuthMessage         string       `json:"auth_message,omitempty"`
	TotalSuccesses      uint64       `json:"total_successes"`
	TotalFailures       uint64       `json:"total_failures"`
	TotalDegraded       uint64       `json:"total_degraded"`
	ConsecutiveFailures uint64       `json:"consecutive_failures"`
	CircuitState          CircuitState `json:"circuit_state"`
	CircuitOpenUntil      *time.Time   `json:"circuit_open_until,omitempty"`
	ProbeCircuitState     CircuitState `json:"probe_circuit_state,omitempty"`
	ProbeCircuitOpenUntil *time.Time   `json:"probe_circuit_open_until,omitempty"`
	LastSuccessAt       *time.Time   `json:"last_success_at,omitempty"`
	LastError           string       `json:"last_error,omitempty"`
	LastErrorAt         *time.Time   `json:"last_error_at,omitempty"`
}

// ScrobbleProviderResult 表示单端 Scrobble 上报结果，供 Outbox 按端精确记账。
type ScrobbleProviderResult struct {
	Provider    ProviderName
	Succeeded   bool
	CircuitOpen bool
	Err         error
}

type providerHealthRecord struct {
	authChecked         bool
	authOK              bool
	authMessage         string
	totalSuccesses      uint64
	totalFailures       uint64
	totalDegraded       uint64
	consecutiveFailures uint64
	lastDegradedKey     string
	lastSuccessAt       *time.Time
	lastError           string
	lastErrorAt         *time.Time
}

// DispatcherConfig 定义多端上报与收藏路由配置。
type DispatcherConfig struct {
	NowPlayingTargets []ProviderName
	ScrobbleTargets   []ProviderName
	FavoriteTargets   []ProviderName
}

// Dispatcher 是全站唯一的外部听歌上报与收藏调度中枢，支持单端切换与多端并行扇出。
type Dispatcher struct {
	mu                sync.RWMutex
	providers         map[ProviderName]Provider
	nowPlayingTargets []ProviderName
	scrobbleTargets   []ProviderName
	favoriteTargets   []ProviderName
	health            map[ProviderName]*providerHealthRecord
	circuits          map[ProviderName]*providerCircuitBreaker
	probeCircuits     map[ProviderName]*providerCircuitBreaker
	authProbes        map[ProviderName]AuthProbeFunc
	nowFunc           func() time.Time
}

// AuthProbeFunc 定义单个上报端的运行时鉴权/连通性探测回调。
type AuthProbeFunc func(ctx context.Context) (ok bool, message string)

// ErrProviderNotFound 表示目标上报端未在调度中枢注册或未配置探测回调。
var ErrProviderNotFound = errors.New("未找到指定的上报端")

var (
	defaultDispatcherMu sync.RWMutex
	defaultDispatcher   *Dispatcher
)

func newFallbackDefaultDispatcher() *Dispatcher {
	lfm := NewLastfmAdapter()
	return NewDispatcher(
		map[ProviderName]Provider{
			ProviderLastFM: lfm,
		},
		DispatcherConfig{
			NowPlayingTargets: []ProviderName{ProviderLastFM},
			ScrobbleTargets:   []ProviderName{ProviderLastFM},
			FavoriteTargets:   []ProviderName{ProviderLastFM},
		},
	)
}

// DefaultDispatcher 返回全局默认调度中枢；未显式初始化时自动回退至仅 Last.fm 兼容模式。
func DefaultDispatcher() *Dispatcher {
	defaultDispatcherMu.RLock()
	d := defaultDispatcher
	defaultDispatcherMu.RUnlock()
	if d != nil {
		return d
	}

	defaultDispatcherMu.Lock()
	defer defaultDispatcherMu.Unlock()
	if defaultDispatcher == nil {
		defaultDispatcher = newFallbackDefaultDispatcher()
	}
	return defaultDispatcher
}

// SetDefaultDispatcher 替换全局默认调度中枢（用于启动初始化或测试注入）。
func SetDefaultDispatcher(d *Dispatcher) {
	defaultDispatcherMu.Lock()
	defer defaultDispatcherMu.Unlock()
	defaultDispatcher = d
}

// NewDispatcher 使用给定 Provider 实现集合和路由配置构建调度中枢。
func NewDispatcher(providers map[ProviderName]Provider, cfg DispatcherConfig) *Dispatcher {
	copiedProviders := make(map[ProviderName]Provider, len(providers))
	maps.Copy(copiedProviders, providers)

	return &Dispatcher{
		providers:         copiedProviders,
		nowPlayingTargets: normalizeTargets(cfg.NowPlayingTargets),
		scrobbleTargets:   normalizeTargets(cfg.ScrobbleTargets),
		favoriteTargets:   normalizeTargets(cfg.FavoriteTargets),
		health:            make(map[ProviderName]*providerHealthRecord, len(copiedProviders)),
		circuits:          make(map[ProviderName]*providerCircuitBreaker, len(copiedProviders)),
		probeCircuits:     make(map[ProviderName]*providerCircuitBreaker, len(copiedProviders)),
		nowFunc:           time.Now,
	}
}

func normalizeTargets(targets []ProviderName) []ProviderName {
	out := make([]ProviderName, 0, len(targets))
	for _, t := range targets {
		if t == "" || slices.Contains(out, t) {
			continue
		}
		out = append(out, t)
	}
	return out
}

// FavoriteTargets 返回当前启用的收藏同步目标端列表。
func (d *Dispatcher) FavoriteTargets() []ProviderName {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return slices.Clone(d.favoriteTargets)
}

// HasFavoriteTarget 判断指定平台是否处于收藏同步目标端列表中。
func (d *Dispatcher) HasFavoriteTarget(name ProviderName) bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return slices.Contains(d.favoriteTargets, name)
}

// ScrobbleTargets 返回当前启用的听歌上报目标端列表。
func (d *Dispatcher) ScrobbleTargets() []ProviderName {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return slices.Clone(d.scrobbleTargets)
}

// IsCircuitOpen 判断指定上报端当前是否处于熔断开启冷却期。
func (d *Dispatcher) IsCircuitOpen(name ProviderName) bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.circuits == nil {
		return false
	}
	return d.circuits[name].isOpen(d.now())
}

// UpdateNowPlaying 向所有配置的 nowPlayingTargets 扇出正在播放状态；单端失败或熔断不阻塞其他端。
func (d *Dispatcher) UpdateNowPlaying(ctx context.Context, req TrackPayload) error {
	targets, providers := d.snapshotTargetsAndProviders(func(d *Dispatcher) []ProviderName {
		return d.nowPlayingTargets
	})
	if len(targets) == 0 {
		return ErrNoScrobbleTargets
	}

	var errs []error
	succeeded := 0
	for _, name := range targets {
		provider, ok := providers[name]
		if !ok || provider == nil {
			alog.Warn(ctx, "NowPlaying 目标端未注册，已跳过", zap.String("provider", string(name)))
			errs = append(errs, ErrProviderNotConfigured)
			continue
		}
		if !d.allowCircuit(name) {
			errs = append(errs, ErrCircuitOpen)
			continue
		}
		if err := provider.UpdateNowPlaying(ctx, req); err != nil {
			d.recordFailure(name, err)
			alog.Warn(
				ctx,
				"NowPlaying 上报失败",
				zap.String("provider", string(name)),
				zap.String("artist", req.Artist),
				zap.String("album", req.Album),
				zap.String("track", req.Track),
				zap.String("recording_mbid", req.RecordingMBID),
				zap.String("release_mbid", req.ReleaseMBID),
				zap.Error(err),
			)
			errs = append(errs, err)
			continue
		}
		d.recordSuccess(name)
		succeeded++
	}
	if succeeded > 0 {
		return nil
	}
	return errors.Join(errs...)
}

// Scrobble 向所有配置的 scrobbleTargets 扇出听歌上报；只要存在失败即返回聚合错误以便保留补推。
func (d *Dispatcher) Scrobble(ctx context.Context, req TrackPayload) error {
	results := d.ScrobbleDetailed(ctx, req)
	if len(results) == 0 {
		return ErrNoScrobbleTargets
	}
	var errs []error
	for _, res := range results {
		if !res.Succeeded && res.Err != nil {
			errs = append(errs, res.Err)
		}
	}
	return errors.Join(errs...)
}

// ScrobbleDetailed 向所有配置的 scrobbleTargets 扇出听歌上报，并返回各端独立成功/熔断/失败明细。
func (d *Dispatcher) ScrobbleDetailed(ctx context.Context, req TrackPayload) map[ProviderName]ScrobbleProviderResult {
	targets, providers := d.snapshotTargetsAndProviders(func(d *Dispatcher) []ProviderName {
		return d.scrobbleTargets
	})
	results := make(map[ProviderName]ScrobbleProviderResult, len(targets))
	for _, name := range targets {
		provider, ok := providers[name]
		if !ok || provider == nil {
			alog.Warn(ctx, "Scrobble 目标端未注册，已跳过", zap.String("provider", string(name)))
			results[name] = ScrobbleProviderResult{Provider: name, Err: ErrProviderNotConfigured}
			continue
		}
		if !d.allowCircuit(name) {
			results[name] = ScrobbleProviderResult{Provider: name, CircuitOpen: true, Err: ErrCircuitOpen}
			continue
		}
		if err := provider.Scrobble(ctx, req); err != nil {
			d.recordFailure(name, err)
			alog.Warn(
				ctx,
				"Scrobble 上报失败",
				zap.String("provider", string(name)),
				zap.String("artist", req.Artist),
				zap.String("album", req.Album),
				zap.String("track", req.Track),
				zap.Int64("listened_at", req.PlayedAt.UTC().Unix()),
				zap.String("recording_mbid", req.RecordingMBID),
				zap.String("release_mbid", req.ReleaseMBID),
				zap.Error(err),
			)
			results[name] = ScrobbleProviderResult{Provider: name, Err: err}
			continue
		}
		d.recordSuccess(name)
		results[name] = ScrobbleProviderResult{Provider: name, Succeeded: true}
	}
	return results
}

// ScrobbleBatchToProvider 仅向指定单一上报端执行批量导入补推（用于 Outbox Worker 聚合补推）。
func (d *Dispatcher) ScrobbleBatchToProvider(ctx context.Context, name ProviderName, reqs []TrackPayload) error {
	if len(reqs) == 0 {
		return nil
	}
	_, providers := d.snapshotTargetsAndProviders(func(d *Dispatcher) []ProviderName {
		return nil
	})
	provider, ok := providers[name]
	if !ok || provider == nil {
		return ErrProviderNotConfigured
	}
	if !d.allowCircuit(name) {
		return ErrCircuitOpen
	}
	if err := provider.ScrobbleBatch(ctx, reqs); err != nil {
		d.recordFailure(name, err)
		alog.Warn(ctx, "单端批量 Scrobble 补推失败", zap.String("provider", string(name)), zap.Int("batch_size", len(reqs)), zap.Error(err))
		return err
	}
	d.recordSuccess(name)
	return nil
}

// ScrobbleBatch 向所有配置的 scrobbleTargets 批量扇出听歌上报；只要存在失败即返回聚合错误以便保留补推。
func (d *Dispatcher) ScrobbleBatch(ctx context.Context, reqs []TrackPayload) error {
	if len(reqs) == 0 {
		return nil
	}
	targets, _ := d.snapshotTargetsAndProviders(func(d *Dispatcher) []ProviderName {
		return d.scrobbleTargets
	})
	if len(targets) == 0 {
		return ErrNoScrobbleTargets
	}

	var errs []error
	for _, name := range targets {
		if err := d.ScrobbleBatchToProvider(ctx, name, reqs); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// ProbeFavorites 并行查询所有收藏目标端的远端收藏态；遇到降级错误自动标记 Degraded。
func (d *Dispatcher) ProbeFavorites(ctx context.Context, req TrackPayload) map[ProviderName]FavoriteProbeResult {
	targets, providers := d.snapshotTargetsAndProviders(func(d *Dispatcher) []ProviderName {
		return d.favoriteTargets
	})
	results := make(map[ProviderName]FavoriteProbeResult, len(targets))
	for _, name := range targets {
		provider, ok := providers[name]
		if !ok || provider == nil || !provider.IsFavoriteAvailable() {
			d.recordDegraded(name, degradedDedupKey(req, ErrFavoriteUnsupported), ErrFavoriteUnsupported)
			results[name] = FavoriteProbeResult{
				Provider: name,
				Degraded: true,
				Err:      ErrFavoriteUnsupported,
			}
			continue
		}
		if !d.allowProbeCircuit(name) {
			d.recordDegraded(name, degradedDedupKey(req, ErrCircuitOpen), ErrCircuitOpen)
			results[name] = FavoriteProbeResult{
				Provider: name,
				Degraded: true,
				Err:      ErrCircuitOpen,
			}
			continue
		}
		fav, err := provider.IsFavorite(ctx, req)
		if err != nil {
			degraded := isDegradedFavoriteError(err)
			if degraded {
				d.recordDegraded(name, degradedDedupKey(req, err), err)
			} else {
				d.recordProbeFailure(name, err)
			}
			results[name] = FavoriteProbeResult{
				Provider: name,
				Known:    false,
				Degraded: degraded,
				Err:      err,
			}
			continue
		}
		d.recordProbeSuccess(name)
		results[name] = FavoriteProbeResult{
			Provider:  name,
			Known:     true,
			Favorited: fav,
		}
	}
	return results
}

// SetFavoriteToProvider 仅向指定单一上报端执行收藏同步（供 Outbox Worker 异步补推）。
func (d *Dispatcher) SetFavoriteToProvider(
	ctx context.Context,
	name ProviderName,
	req TrackPayload,
	favorited bool,
) FavoriteOpResult {
	_, providers := d.snapshotTargetsAndProviders(func(d *Dispatcher) []ProviderName {
		return nil
	})
	provider, ok := providers[name]
	if !ok || provider == nil {
		return FavoriteOpResult{
			Provider: name,
			Degraded: true,
			Err:      ErrProviderNotConfigured,
		}
	}
	if !provider.IsFavoriteAvailable() {
		d.recordDegraded(name, degradedDedupKey(req, ErrFavoriteUnsupported), ErrFavoriteUnsupported)
		return FavoriteOpResult{
			Provider: name,
			Degraded: true,
			Err:      ErrFavoriteUnsupported,
		}
	}
	if !d.allowCircuit(name) {
		return FavoriteOpResult{
			Provider: name,
			Err:      ErrCircuitOpen,
		}
	}
	err := provider.SetFavorite(ctx, req, favorited)
	if err != nil {
		degraded := isDegradedFavoriteError(err)
		if degraded {
			d.recordDegraded(name, degradedDedupKey(req, err), err)
		} else {
			d.recordFailure(name, err)
		}
		return FavoriteOpResult{
			Provider:  name,
			Attempted: true,
			Degraded:  degraded,
			Err:       err,
		}
	}
	d.recordSuccess(name)
	return FavoriteOpResult{
		Provider:  name,
		Attempted: true,
		Succeeded: true,
	}
}

// SetFavorites 向所有收藏目标端写入收藏状态，并逐端返回精确的成功/降级/失败结果。
func (d *Dispatcher) SetFavorites(
	ctx context.Context,
	req TrackPayload,
	favorited bool,
) map[ProviderName]FavoriteOpResult {
	targets, _ := d.snapshotTargetsAndProviders(func(d *Dispatcher) []ProviderName {
		return d.favoriteTargets
	})
	results := make(map[ProviderName]FavoriteOpResult, len(targets))
	for _, name := range targets {
		results[name] = d.SetFavoriteToProvider(ctx, name, req, favorited)
	}
	return results
}

func (d *Dispatcher) snapshotTargetsAndProviders(
	pick func(*Dispatcher) []ProviderName,
) ([]ProviderName, map[ProviderName]Provider) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	targets := slices.Clone(pick(d))
	providers := maps.Clone(d.providers)
	return targets, providers
}

// RecordAuthStatus 记录指定上报端在启动或重检时的鉴权连接状态。
func (d *Dispatcher) RecordAuthStatus(name ProviderName, ok bool, message string) {
	if name == "" {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	rec := d.ensureHealthRecordLocked(name)
	rec.authChecked = true
	rec.authOK = ok
	rec.authMessage = message
}

// SetAuthProbeFunc 为指定上报端注册运行时鉴权探测回调，供后台一键重检复用。
func (d *Dispatcher) SetAuthProbeFunc(name ProviderName, fn AuthProbeFunc) {
	if d == nil || name == "" || fn == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.authProbes == nil {
		d.authProbes = make(map[ProviderName]AuthProbeFunc)
	}
	d.authProbes[name] = fn
}

// ResetCircuit 手动复位指定上报端的主熔断器与探测熔断器，并清零连续失败与最近报错。
func (d *Dispatcher) ResetCircuit(name ProviderName) (ProviderHealthSnapshot, bool) {
	if d == nil || name == "" {
		return ProviderHealthSnapshot{}, false
	}
	d.mu.Lock()
	_, hasProvider := d.providers[name]
	_, hasHealth := d.health[name]
	_, hasCircuit := d.circuits[name]
	_, hasProbe := d.probeCircuits[name]
	inTargets := slices.Contains(d.nowPlayingTargets, name) ||
		slices.Contains(d.scrobbleTargets, name) ||
		slices.Contains(d.favoriteTargets, name)
	if !hasProvider && !hasHealth && !hasCircuit && !hasProbe && !inTargets {
		d.mu.Unlock()
		return ProviderHealthSnapshot{}, false
	}
	if cb := d.circuits[name]; cb != nil {
		cb.reset()
	}
	if cb := d.probeCircuits[name]; cb != nil {
		cb.reset()
	}
	rec := d.ensureHealthRecordLocked(name)
	rec.consecutiveFailures = 0
	rec.lastError = ""
	d.mu.Unlock()

	snap := d.HealthSnapshots()[name]
	return snap, true
}

// ProbeProviderAuth 触发指定上报端的实时鉴权探测并更新健康快照；若探测通过则同步复位熔断器。
func (d *Dispatcher) ProbeProviderAuth(ctx context.Context, name ProviderName) (ProviderHealthSnapshot, error) {
	if d == nil || name == "" {
		return ProviderHealthSnapshot{}, ErrProviderNotFound
	}
	d.mu.RLock()
	probe := d.authProbes[name]
	d.mu.RUnlock()
	if probe == nil {
		return ProviderHealthSnapshot{}, ErrProviderNotFound
	}
	ok, message := probe(ctx)
	d.RecordAuthStatus(name, ok, message)
	if ok {
		d.ResetCircuit(name)
	}
	return d.HealthSnapshots()[name], nil
}

// HealthSnapshots 返回所有已注册或被路由引用的上报端健康快照，供 /health 接口查询。
func (d *Dispatcher) HealthSnapshots() map[ProviderName]ProviderHealthSnapshot {
	d.mu.RLock()
	defer d.mu.RUnlock()

	names := make(map[ProviderName]struct{}, len(d.providers)+len(d.nowPlayingTargets)+len(d.scrobbleTargets)+len(d.favoriteTargets))
	for name := range d.providers {
		names[name] = struct{}{}
	}
	for _, list := range [][]ProviderName{d.nowPlayingTargets, d.scrobbleTargets, d.favoriteTargets} {
		for _, name := range list {
			names[name] = struct{}{}
		}
	}

	snapshots := make(map[ProviderName]ProviderHealthSnapshot, len(names))
	for name := range names {
		provider, registered := d.providers[name]
		snap := ProviderHealthSnapshot{
			Name:              name,
			Registered:        registered && provider != nil,
			FavoriteAvailable: registered && provider != nil && provider.IsFavoriteAvailable(),
			NowPlayingEnabled: slices.Contains(d.nowPlayingTargets, name),
			ScrobbleEnabled:   slices.Contains(d.scrobbleTargets, name),
			FavoriteEnabled:   slices.Contains(d.favoriteTargets, name),
			CircuitState:      CircuitClosed,
			ProbeCircuitState: CircuitClosed,
		}
		now := d.now()
		if d.circuits != nil {
			if cb := d.circuits[name]; cb != nil {
				snap.CircuitState, snap.CircuitOpenUntil = cb.snapshot(now)
			}
		}
		if d.probeCircuits != nil {
			if cb := d.probeCircuits[name]; cb != nil {
				snap.ProbeCircuitState, snap.ProbeCircuitOpenUntil = cb.snapshot(now)
			}
		}
		if rec := d.health[name]; rec != nil {
			snap.AuthChecked = rec.authChecked
			snap.AuthOK = rec.authOK
			snap.AuthMessage = rec.authMessage
			snap.TotalSuccesses = rec.totalSuccesses
			snap.TotalFailures = rec.totalFailures
			snap.TotalDegraded = rec.totalDegraded
			snap.ConsecutiveFailures = rec.consecutiveFailures
			snap.LastError = rec.lastError
			if rec.lastSuccessAt != nil {
				t := *rec.lastSuccessAt
				snap.LastSuccessAt = &t
			}
			if rec.lastErrorAt != nil {
				t := *rec.lastErrorAt
				snap.LastErrorAt = &t
			}
		}
		snapshots[name] = snap
	}
	return snapshots
}

func (d *Dispatcher) ensureHealthRecordLocked(name ProviderName) *providerHealthRecord {
	if d.health == nil {
		d.health = make(map[ProviderName]*providerHealthRecord)
	}
	rec := d.health[name]
	if rec == nil {
		rec = &providerHealthRecord{}
		d.health[name] = rec
	}
	return rec
}

func (d *Dispatcher) now() time.Time {
	if d.nowFunc != nil {
		return d.nowFunc()
	}
	return time.Now()
}

func (d *Dispatcher) ensureCircuitLocked(name ProviderName) *providerCircuitBreaker {
	if d.circuits == nil {
		d.circuits = make(map[ProviderName]*providerCircuitBreaker)
	}
	cb := d.circuits[name]
	if cb == nil {
		cb = newProviderCircuitBreaker()
		d.circuits[name] = cb
	}
	return cb
}

// ensureProbeCircuitLocked 返回只读收藏探测专属的熔断器实例，避免与核心写通道互相连坐。
func (d *Dispatcher) ensureProbeCircuitLocked(name ProviderName) *providerCircuitBreaker {
	if d.probeCircuits == nil {
		d.probeCircuits = make(map[ProviderName]*providerCircuitBreaker)
	}
	cb := d.probeCircuits[name]
	if cb == nil {
		cb = newProviderCircuitBreaker()
		d.probeCircuits[name] = cb
	}
	return cb
}

func (d *Dispatcher) allowCircuit(name ProviderName) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.ensureCircuitLocked(name).allow(d.now())
}

// allowProbeCircuit 仅在核心写通道未处于 Open 冷却期时放行探测，且绝不触发核心熔断器的 HalfOpen 状态迁移。
func (d *Dispatcher) allowProbeCircuit(name ProviderName) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.now()
	if d.circuits != nil && d.circuits[name].isOpen(now) {
		return false
	}
	return d.ensureProbeCircuitLocked(name).allow(now)
}

func (d *Dispatcher) recordSuccess(name ProviderName) {
	now := d.now()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ensureCircuitLocked(name).recordSuccess()
	rec := d.ensureHealthRecordLocked(name)
	rec.totalSuccesses++
	rec.consecutiveFailures = 0
	rec.lastDegradedKey = ""
	rec.lastSuccessAt = new(now)
}

func (d *Dispatcher) recordProbeSuccess(name ProviderName) {
	now := d.now()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ensureProbeCircuitLocked(name).recordSuccess()
	rec := d.ensureHealthRecordLocked(name)
	rec.totalSuccesses++
	rec.lastDegradedKey = ""
	rec.lastSuccessAt = new(now)
}

func (d *Dispatcher) recordFailure(name ProviderName, err error) {
	now := d.now()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ensureCircuitLocked(name).recordFailure(now)
	rec := d.ensureHealthRecordLocked(name)
	rec.totalFailures++
	rec.consecutiveFailures++
	rec.lastErrorAt = new(now)
	if err != nil {
		rec.lastError = err.Error()
	}
}

func (d *Dispatcher) recordProbeFailure(name ProviderName, err error) {
	now := d.now()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ensureProbeCircuitLocked(name).recordFailure(now)
	rec := d.ensureHealthRecordLocked(name)
	rec.totalFailures++
	rec.lastErrorAt = new(now)
	if err != nil {
		rec.lastError = err.Error()
	}
}

func (d *Dispatcher) recordDegraded(name ProviderName, dedupKey string, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	rec := d.ensureHealthRecordLocked(name)
	if dedupKey != "" && rec.lastDegradedKey == dedupKey {
		return
	}
	rec.lastDegradedKey = dedupKey
	rec.totalDegraded++
	if err != nil && rec.lastError == "" {
		rec.lastError = err.Error()
	}
}

func degradedDedupKey(req TrackPayload, err error) string {
	reason := "degraded"
	if errors.Is(err, ErrMissingRecordingMBID) {
		reason = "missing_mbid"
	} else if errors.Is(err, ErrFavoriteUnsupported) {
		reason = "unsupported"
	}
	return req.Artist + "|" + req.Album + "|" + req.Track + "|" + reason
}

func isDegradedFavoriteError(err error) bool {
	return errors.Is(err, ErrFavoriteUnsupported) || errors.Is(err, ErrMissingRecordingMBID)
}

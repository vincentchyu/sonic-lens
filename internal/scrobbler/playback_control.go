package scrobbler

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/core/websocket"
)

const defaultPlaybackControlDebounce = 250 * time.Millisecond

// PlaybackControlRequest 定义统一播放控制请求参数。
type PlaybackControlRequest struct {
	Action common.PlaybackControlAction `json:"action"`
	Source common.PlayerType            `json:"source,omitempty"`
}

// PlaybackControlResult 描述一次播放控制的裁决结果与反馈信息。
type PlaybackControlResult struct {
	Controlled     bool                                `json:"controlled"`
	Source         common.PlayerType                   `json:"source,omitempty"`
	Action         common.PlaybackControlAction        `json:"action,omitempty"`
	State          common.PlayerState                  `json:"state,omitempty"`
	Reason         common.PlaybackControlFailureReason `json:"reason,omitempty"`
	ActiveBundleID string                              `json:"active_bundle_id,omitempty"`
	Message        string                              `json:"message,omitempty"`
}

type playbackControlRuntime struct {
	playingCache   *sync.Map
	pausedCache    *sync.Map
	lastActive     *atomic.Pointer[common.PlayerType]
	enabledSources []common.PlayerType
	controllers    map[common.PlayerType]common.PlayerController
	checkers       map[common.PlayerType]*BasePlayerChecker
	debounceWindow time.Duration
	nowFn          func() time.Time
}

var (
	playbackControlMu          sync.Mutex
	playbackControlLastSuccess time.Time
)

// ControlPlayback 根据请求与当前监听源状态裁决目标播放器并执行播放/暂停控制。
func ControlPlayback(ctx context.Context, req PlaybackControlRequest) (PlaybackControlResult, error) {
	rt := defaultPlaybackControlRuntime()
	playbackControlMu.Lock()
	defer playbackControlMu.Unlock()

	return controlPlaybackWithRuntime(ctx, req, rt, &playbackControlLastSuccess)
}

func defaultPlaybackControlRuntime() playbackControlRuntime {
	controllers := make(map[common.PlayerType]common.PlayerController, len(playerCheckers))
	checkers := make(map[common.PlayerType]*BasePlayerChecker, len(playerCheckers))
	for playerType, checker := range playerCheckers {
		if baseChecker, ok := checker.(*BasePlayerChecker); ok && baseChecker != nil {
			checkers[playerType] = baseChecker
			if baseChecker.controller != nil {
				controllers[playerType] = baseChecker.controller
			}
		}
	}

	return playbackControlRuntime{
		playingCache:   &currentPlayingCache,
		pausedCache:    &pausedPlayingCache,
		lastActive:     &lastActiveSource,
		enabledSources: getEnabledPlayerTypesSnapshot(),
		controllers:    controllers,
		checkers:       checkers,
		debounceWindow: defaultPlaybackControlDebounce,
		nowFn:          time.Now,
	}
}

func controlPlaybackWithRuntime(
	ctx context.Context,
	req PlaybackControlRequest,
	rt playbackControlRuntime,
	lastSuccessAt *time.Time,
) (PlaybackControlResult, error) {
	action, valid := common.ParsePlaybackControlAction(string(req.Action))
	if !valid {
		return PlaybackControlResult{}, fmt.Errorf("invalid playback control action: %s", req.Action)
	}

	nowFn := rt.nowFn
	if nowFn == nil {
		nowFn = time.Now
	}
	now := nowFn()
	if rt.debounceWindow > 0 && lastSuccessAt != nil && !lastSuccessAt.IsZero() && now.Sub(*lastSuccessAt) < rt.debounceWindow {
		source := cmp.Or(req.Source, currentOrLastActiveSource(rt))
		return PlaybackControlResult{
			Controlled: true,
			Source:     source,
			Action:     action,
			Message:    "操作过于频繁，已忽略重复触发",
		}, nil
	}

	targetSource, ctrl, running, state, err := resolvePlaybackControlTarget(ctx, req.Source, rt)
	if err != nil {
		return failureResultFromError(err), err
	}

	provider, ok := ctrl.(common.PlaybackControlProvider)
	if !ok || provider == nil {
		controlErr := &common.PlaybackControlError{
			Reason:  common.PlaybackControlFailureUnsupported,
			Source:  targetSource,
			Message: fmt.Sprintf("监听源 %s 暂不支持播放控制", targetSource),
		}
		return failureResultFromError(controlErr), controlErr
	}

	if !running {
		controlErr := &common.PlaybackControlError{
			Reason:  common.PlaybackControlFailureNotRunning,
			Source:  targetSource,
			Message: fmt.Sprintf("%s 未运行", targetSource),
		}
		return failureResultFromError(controlErr), controlErr
	}

	resolvedAction := resolveConcretePlaybackAction(action, state)
	nextState := expectedPlayerStateAfterAction(resolvedAction)

	// 若目标已在预期态（显式传 play/pause 时的幂等保护），直接唤醒刷新并返回当前态。
	if (resolvedAction == common.PlaybackControlActionPause && state == common.PlayerStatePaused) ||
		(resolvedAction == common.PlaybackControlActionPlay && state == common.PlayerStatePlaying) {
		if checker := rt.checkers[targetSource]; checker != nil {
			checker.TriggerImmediateCheck()
		}
		return PlaybackControlResult{
			Controlled: true,
			Source:     targetSource,
			Action:     resolvedAction,
			State:      nextState,
			Message:    formatPlaybackControlSuccessMessage(targetSource, resolvedAction),
		}, nil
	}

	var execErr error
	switch resolvedAction {
	case common.PlaybackControlActionPause:
		execErr = provider.Pause(ctx)
	case common.PlaybackControlActionPlay:
		execErr = provider.Play(ctx)
	default:
		execErr = provider.TogglePlayPause(ctx)
	}
	if execErr != nil {
		if controlErr, ok := errors.AsType[*common.PlaybackControlError](execErr); ok {
			return failureResultFromError(controlErr), controlErr
		}
		return PlaybackControlResult{}, execErr
	}

	if lastSuccessAt != nil {
		*lastSuccessAt = nowFn()
	}
	if checker := rt.checkers[targetSource]; checker != nil {
		checker.TriggerImmediateCheck()
	}

	log.Info(
		ctx,
		"执行监听源播放控制成功",
		zap.String("source", string(targetSource)),
		zap.String("action", string(resolvedAction)),
		zap.String("expected_state", string(nextState)),
	)

	return PlaybackControlResult{
		Controlled: true,
		Source:     targetSource,
		Action:     resolvedAction,
		State:      nextState,
		Message:    formatPlaybackControlSuccessMessage(targetSource, resolvedAction),
	}, nil
}

func resolvePlaybackControlTarget(
	ctx context.Context,
	explicitSource common.PlayerType,
	rt playbackControlRuntime,
) (common.PlayerType, common.PlayerController, bool, common.PlayerState, error) {
	if explicitSource != "" {
		ctrl, exists := rt.controllers[explicitSource]
		if !exists || ctrl == nil {
			return "", nil, false, "", &common.PlaybackControlError{
				Reason:  common.PlaybackControlFailureNoActivePlayer,
				Source:  explicitSource,
				Message: fmt.Sprintf("未找到监听源 %s", explicitSource),
			}
		}
		if len(rt.enabledSources) > 0 && !slices.Contains(rt.enabledSources, explicitSource) {
			return "", nil, false, "", &common.PlaybackControlError{
				Reason:  common.PlaybackControlFailureNoActivePlayer,
				Source:  explicitSource,
				Message: fmt.Sprintf("监听源 %s 当前未启用", explicitSource),
			}
		}
		running, state := inspectControllerState(ctx, ctrl)
		return explicitSource, ctrl, running, state, nil
	}

	order := controlCandidateOrder(rt)
	preferred := lastActivePlayerType(rt.lastActive)

	// 1. 优先控制正在播放缓存中的源（最近活跃源优先）
	if rt.playingCache != nil {
		if preferred != "" && isSourceControllableCandidate(preferred, rt) && cacheHasSource(rt.playingCache, preferred) {
			ctrl := rt.controllers[preferred]
			running, state := inspectControllerState(ctx, ctrl)
			if running {
				return preferred, ctrl, running, state, nil
			}
		}
		for _, src := range order {
			if src == preferred || !cacheHasSource(rt.playingCache, src) {
				continue
			}
			ctrl := rt.controllers[src]
			running, state := inspectControllerState(ctx, ctrl)
			if running {
				return src, ctrl, running, state, nil
			}
		}
	}

	// 2. 其次恢复最近活跃且仍在运行（或在暂停缓存中）的源
	if preferred != "" && isSourceControllableCandidate(preferred, rt) {
		if cacheHasSource(rt.pausedCache, preferred) {
			ctrl := rt.controllers[preferred]
			running, state := inspectControllerState(ctx, ctrl)
			if running {
				return preferred, ctrl, running, state, nil
			}
		}
	}

	// 3. 再次查找其余处于暂停缓存中且仍在运行的源
	if rt.pausedCache != nil {
		for _, src := range order {
			if src == preferred || !cacheHasSource(rt.pausedCache, src) {
				continue
			}
			ctrl := rt.controllers[src]
			running, state := inspectControllerState(ctx, ctrl)
			if running {
				return src, ctrl, running, state, nil
			}
		}
	}

	// 4. 兜底实时探测最近活跃源或已启用源中处于 Playing / Paused 状态的播放器
	if preferred != "" && isSourceControllableCandidate(preferred, rt) {
		ctrl := rt.controllers[preferred]
		running, state := inspectControllerState(ctx, ctrl)
		if running && (state == common.PlayerStatePlaying || state == common.PlayerStatePaused) {
			return preferred, ctrl, running, state, nil
		}
	}
	for _, src := range order {
		if src == preferred {
			continue
		}
		ctrl := rt.controllers[src]
		running, state := inspectControllerState(ctx, ctrl)
		if running && (state == common.PlayerStatePlaying || state == common.PlayerStatePaused) {
			return src, ctrl, running, state, nil
		}
	}

	return "", nil, false, "", &common.PlaybackControlError{
		Reason:  common.PlaybackControlFailureNoActivePlayer,
		Message: "当前没有可控制的播放器",
	}
}

func controlCandidateOrder(rt playbackControlRuntime) []common.PlayerType {
	if len(rt.enabledSources) > 0 {
		out := make([]common.PlayerType, 0, len(rt.enabledSources))
		for _, src := range rt.enabledSources {
			if ctrl := rt.controllers[src]; ctrl != nil && !slices.Contains(out, src) {
				out = append(out, src)
			}
		}
		return out
	}

	defaultOrder := []common.PlayerType{
		common.PlayerAppleMusic,
		common.PlayerAudirvana,
		common.PlayerRoon,
		common.PlayerNetEase,
		common.PlayerFoobar2000,
	}
	out := make([]common.PlayerType, 0, len(rt.controllers))
	for _, src := range defaultOrder {
		if ctrl := rt.controllers[src]; ctrl != nil {
			out = append(out, src)
		}
	}
	return out
}

func isSourceControllableCandidate(src common.PlayerType, rt playbackControlRuntime) bool {
	if src == "" || rt.controllers[src] == nil {
		return false
	}
	if len(rt.enabledSources) > 0 && !slices.Contains(rt.enabledSources, src) {
		return false
	}
	return true
}

func lastActivePlayerType(ptr *atomic.Pointer[common.PlayerType]) common.PlayerType {
	if ptr == nil {
		return ""
	}
	v := ptr.Load()
	if v == nil {
		return ""
	}
	return *v
}

func currentOrLastActiveSource(rt playbackControlRuntime) common.PlayerType {
	if preferred := lastActivePlayerType(rt.lastActive); preferred != "" {
		return preferred
	}
	for _, src := range controlCandidateOrder(rt) {
		if cacheHasSource(rt.playingCache, src) || cacheHasSource(rt.pausedCache, src) {
			return src
		}
	}
	return ""
}

func cacheHasSource(cache *sync.Map, source common.PlayerType) bool {
	if cache == nil || source == "" {
		return false
	}
	val, ok := cache.Load(source)
	if !ok || val == nil {
		return false
	}
	ws, ok := val.(*websocket.WsInfo)
	return ok && ws != nil
}

func inspectControllerState(ctx context.Context, ctrl common.PlayerController) (bool, common.PlayerState) {
	if ctrl == nil {
		return false, common.PlayerStateStopped
	}
	if snapCtrl, ok := ctrl.(snapshotPlayerController); ok {
		running, state, _, err := snapCtrl.Snapshot(ctx)
		if err != nil {
			return running, common.PlayerStateStopped
		}
		return running, common.PlayerState(state)
	}
	if !ctrl.IsRunning(ctx) {
		return false, common.PlayerStateStopped
	}
	state, err := ctrl.GetState(ctx)
	if err != nil {
		return true, common.PlayerStateStopped
	}
	return true, common.PlayerState(state)
}

func resolveConcretePlaybackAction(
	action common.PlaybackControlAction,
	currentState common.PlayerState,
) common.PlaybackControlAction {
	if action != common.PlaybackControlActionTogglePlayPause {
		return action
	}
	if currentState == common.PlayerStatePlaying {
		return common.PlaybackControlActionPause
	}
	return common.PlaybackControlActionPlay
}

func expectedPlayerStateAfterAction(action common.PlaybackControlAction) common.PlayerState {
	if action == common.PlaybackControlActionPause {
		return common.PlayerStatePaused
	}
	return common.PlayerStatePlaying
}

func formatPlaybackControlSuccessMessage(source common.PlayerType, action common.PlaybackControlAction) string {
	if action == common.PlaybackControlActionPause {
		return fmt.Sprintf("已暂停 %s", source)
	}
	return fmt.Sprintf("已恢复播放 %s", source)
}

func failureResultFromError(err error) PlaybackControlResult {
	if controlErr, ok := errors.AsType[*common.PlaybackControlError](err); ok && controlErr != nil {
		return PlaybackControlResult{
			Controlled:     false,
			Source:         controlErr.Source,
			Reason:         controlErr.Reason,
			ActiveBundleID: controlErr.ActiveBundleID,
			Message:        controlErr.Error(),
		}
	}
	return PlaybackControlResult{
		Controlled: false,
		Message:    err.Error(),
	}
}

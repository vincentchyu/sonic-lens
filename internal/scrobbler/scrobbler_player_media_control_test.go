package scrobbler

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/exec"
)

func TestFoobar2000PlayerControllerUsesBundleIdentifier(t *testing.T) {
	originalGetNowPlaying := getMediaControlNowPlayingFn
	t.Cleanup(func() {
		getMediaControlNowPlayingFn = originalGetNowPlaying
	})

	getMediaControlNowPlayingFn = func(ctx context.Context) (*exec.MediaControlNowPlayingInfo, error) {
		return &exec.MediaControlNowPlayingInfo{
			BundleIdentifier:      exec.MRMediaNowPlayingAppFoobar2000,
			Playing:               true,
			Title:                 "Black Dream",
			Artist:                "Dou Wei",
			Album:                 "黑梦",
			ContentItemIdentifier: "content-id",
		}, nil
	}

	controller := NewFoobar2000PlayerController()
	require.True(t, controller.IsRunning(context.Background()))

	state, err := controller.GetState(context.Background())
	require.NoError(t, err)
	require.Equal(t, common.PlayerStatePlaying, state)

	info := controller.GetNowPlayingTrackInfo(context.Background())
	require.NotNil(t, info)
	require.Equal(t, "Foobar2000", info.GetSource())
	require.Equal(t, exec.MRMediaNowPlayingAppFoobar2000, info.GetBundleID())
	require.Equal(t, "content-id", info.GetUniqueID())
}

func TestNetEasePlayerControllerUsesBundleIdentifier(t *testing.T) {
	originalGetNowPlaying := getMediaControlNowPlayingFn
	t.Cleanup(func() {
		getMediaControlNowPlayingFn = originalGetNowPlaying
	})

	getMediaControlNowPlayingFn = func(ctx context.Context) (*exec.MediaControlNowPlayingInfo, error) {
		return &exec.MediaControlNowPlayingInfo{
			BundleIdentifier:      exec.MRMediaNowPlaying163,
			Playing:               true,
			Title:                 "铸铁旅人",
			Artist:                "虎啸春",
			Album:                 "铸铁旅人",
			ContentItemIdentifier: "content-id-163",
		}, nil
	}

	controller := NewNetEasePlayerController()
	require.True(t, controller.IsRunning(context.Background()))

	state, err := controller.GetState(context.Background())
	require.NoError(t, err)
	require.Equal(t, common.PlayerStatePlaying, state)

	info := controller.GetNowPlayingTrackInfo(context.Background())
	require.NotNil(t, info)
	require.Equal(t, "NetEase Music", info.GetSource())
	require.Equal(t, exec.MRMediaNowPlaying163, info.GetBundleID())
	require.Equal(t, "content-id-163", info.GetUniqueID())
}

func TestMediaControlPlayerControllerSnapshot(t *testing.T) {
	originalGetNowPlaying := getMediaControlNowPlayingFn
	t.Cleanup(func() {
		getMediaControlNowPlayingFn = originalGetNowPlaying
	})

	t.Run("目标播放器播放态单次Snapshot返回完整曲目", func(t *testing.T) {
		calls := 0
		getMediaControlNowPlayingFn = func(ctx context.Context) (*exec.MediaControlNowPlayingInfo, error) {
			calls++
			return &exec.MediaControlNowPlayingInfo{
				BundleIdentifier:      exec.MRMediaNowPlaying163,
				Playing:               true,
				Title:                 "铸铁旅人",
				Artist:                "虎啸春",
				Album:                 "铸铁旅人",
				ContentItemIdentifier: "content-id-163",
			}, nil
		}

		controller := NewNetEasePlayerController()
		running, state, info, err := controller.Snapshot(t.Context())
		require.NoError(t, err)
		require.Equal(t, 1, calls)
		require.True(t, running)
		require.Equal(t, common.PlayerStatePlaying, state)
		require.NotNil(t, info)
		require.Equal(t, "铸铁旅人", info.GetTitle())
	})

	t.Run("目标播放器暂停态单次Snapshot识别为Paused", func(t *testing.T) {
		getMediaControlNowPlayingFn = func(ctx context.Context) (*exec.MediaControlNowPlayingInfo, error) {
			return &exec.MediaControlNowPlayingInfo{
				BundleIdentifier: exec.MRMediaNowPlayingAppRoon,
				Playing:          false,
				Title:            "Money",
			}, nil
		}

		controller := NewRoonPlayerController()
		running, state, info, err := controller.Snapshot(t.Context())
		require.NoError(t, err)
		require.True(t, running)
		require.Equal(t, common.PlayerStatePaused, state)
		require.Nil(t, info)
	})

	t.Run("非目标焦点返回未运行", func(t *testing.T) {
		getMediaControlNowPlayingFn = func(ctx context.Context) (*exec.MediaControlNowPlayingInfo, error) {
			return &exec.MediaControlNowPlayingInfo{
				BundleIdentifier: "com.google.Chrome",
				Playing:          true,
				Title:            "YouTube",
			}, nil
		}

		controller := NewFoobar2000PlayerController()
		running, state, info, err := controller.Snapshot(t.Context())
		require.NoError(t, err)
		require.False(t, running)
		require.Equal(t, common.PlayerStateStopped, state)
		require.Nil(t, info)
	})
}

func TestMediaControlPlayerControllerPauseStateAndFocusGuard(t *testing.T) {
	originalGetNowPlaying := getMediaControlNowPlayingFn
	originalGetNowPlayingFresh := getMediaControlNowPlayingFreshFn
	originalControlFn := controlMediaControlFn
	t.Cleanup(func() {
		getMediaControlNowPlayingFn = originalGetNowPlaying
		getMediaControlNowPlayingFreshFn = originalGetNowPlayingFresh
		controlMediaControlFn = originalControlFn
	})

	t.Run("同 BundleID 暂停态识别为 PlayerStatePaused 且放行控制", func(t *testing.T) {
		snap := &exec.MediaControlNowPlayingInfo{
			BundleIdentifier: exec.MRMediaNowPlayingAppRoon,
			Playing:          false,
			Title:            "Money",
		}
		getMediaControlNowPlayingFn = func(ctx context.Context) (*exec.MediaControlNowPlayingInfo, error) {
			return snap, nil
		}
		freshCalls := 0
		getMediaControlNowPlayingFreshFn = func(ctx context.Context) (*exec.MediaControlNowPlayingInfo, error) {
			freshCalls++
			return snap, nil
		}
		var executedCommand string
		controlMediaControlFn = func(ctx context.Context, command string) error {
			executedCommand = command
			return nil
		}

		controller := NewRoonPlayerController()
		state, err := controller.GetState(t.Context())
		require.NoError(t, err)
		require.Equal(t, common.PlayerStatePaused, state)

		require.NoError(t, controller.Play(t.Context()))
		require.Equal(t, 1, freshCalls)
		require.Equal(t, exec.MediaControlPlay, executedCommand)
	})

	t.Run("系统媒体焦点切到浏览器时拒绝控制并返回 FocusMismatch", func(t *testing.T) {
		getMediaControlNowPlayingFreshFn = func(ctx context.Context) (*exec.MediaControlNowPlayingInfo, error) {
			return &exec.MediaControlNowPlayingInfo{
				BundleIdentifier: "com.google.Chrome",
				Playing:          true,
				Title:            "YouTube Video",
			}, nil
		}
		called := false
		controlMediaControlFn = func(ctx context.Context, command string) error {
			called = true
			return nil
		}

		controller := NewRoonPlayerController()
		err := controller.Pause(t.Context())
		require.Error(t, err)
		require.False(t, called)

		controlErr, ok := errors.AsType[*common.PlaybackControlError](err)
		require.True(t, ok)
		require.Equal(t, common.PlaybackControlFailureFocusMismatch, controlErr.Reason)
		require.Equal(t, common.PlayerRoon, controlErr.Source)
		require.Equal(t, "com.google.Chrome", controlErr.ActiveBundleID)
	})
}

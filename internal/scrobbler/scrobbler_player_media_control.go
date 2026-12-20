package scrobbler

import (
	"context"
	"fmt"
	"strings"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/exec"
)

var (
	getMediaControlNowPlayingFn      = exec.GetMediaControlNowPlaying
	getMediaControlNowPlayingFreshFn = exec.GetMediaControlNowPlayingFresh
	getMediaControlNowPlayingImgFn   = exec.GetMediaControlNowPlayingImg
	controlMediaControlFn            = exec.ControlMediaControl
)

// MediaControlTrackInfoWrapper 包装 media-control 返回结果以实现 PlayerInfoHandler。
type MediaControlTrackInfoWrapper struct {
	*exec.MediaControlNowPlayingInfo
	baseWrapper BaseWrapper
	source      common.PlayerType
}

func (m *MediaControlTrackInfoWrapper) GetTitle() string {
	return m.baseWrapper.ConversionSimplified(common.UnityFixAll(common.TrackCustomFit(m.Title)))
}

func (m *MediaControlTrackInfoWrapper) GetAlbum() string {
	return m.baseWrapper.ConversionSimplified(m.Album)
}

func (m *MediaControlTrackInfoWrapper) GetAlbumSubtitle() string {
	return ""
}

func (m *MediaControlTrackInfoWrapper) GetAlbumTitleMetadata() *common.AlbumTitleMetadata {
	return nil
}

func (m *MediaControlTrackInfoWrapper) GetArtist() string {
	splits := strings.Split(m.Artist, ",")
	if len(splits) > 0 {
		return m.baseWrapper.ConversionSimplified(splits[0])
	}
	return m.baseWrapper.ConversionSimplified(m.Artist)
}

func (m *MediaControlTrackInfoWrapper) GetPosition() float64 {
	return m.ElapsedTimeNow
}

func (m *MediaControlTrackInfoWrapper) GetDuration() int64 {
	return int64(m.Duration)
}

func (m *MediaControlTrackInfoWrapper) GetSampleRate() int64 {
	return 0
}

func (m *MediaControlTrackInfoWrapper) GetUrl() string {
	return ""
}

func (m *MediaControlTrackInfoWrapper) GetAlbumArtist() string {
	return m.baseWrapper.ConversionSimplified(preferredAlbumArtist("", m.GetArtist()))
}

func (m *MediaControlTrackInfoWrapper) GetTrackNumber() int64 {
	return int64(m.TrackNumber)
}

func (m *MediaControlTrackInfoWrapper) GetGenre() string {
	return m.baseWrapper.GetGenre(m.Genre)
}

func (m *MediaControlTrackInfoWrapper) GetComposer() string {
	return ""
}

func (m *MediaControlTrackInfoWrapper) GetReleaseDate() string {
	return ""
}

func (m *MediaControlTrackInfoWrapper) GetOriginalReleaseDate() string {
	return ""
}

func (m *MediaControlTrackInfoWrapper) GetMusicBrainzID() string {
	return ""
}

func (m *MediaControlTrackInfoWrapper) GetSource() string {
	return string(m.source)
}

func (m *MediaControlTrackInfoWrapper) GetBundleID() string {
	return m.BundleIdentifier
}

func (m *MediaControlTrackInfoWrapper) GetUniqueID() string {
	return m.ContentItemIdentifier
}

func (m *MediaControlTrackInfoWrapper) GetDiscNumber() int8 {
	return 1
}

func (m *MediaControlTrackInfoWrapper) GetArtwork(ctx context.Context) (*common.ArtworkData, error) {
	cacheKey := m.GetArtworkKey(ctx)
	controlNowPlayingImg, err := getMediaControlNowPlayingImgFn(ctx)
	if err != nil {
		return nil, err
	}

	return &common.ArtworkData{
		Data:     controlNowPlayingImg.ArtworkData,
		MimeType: controlNowPlayingImg.ArtworkMimeType,
		CacheKey: cacheKey,
	}, nil
}

func (m *MediaControlTrackInfoWrapper) GetArtworkKey(ctx context.Context) string {
	return fmt.Sprintf("%s:%s:%s:%s", m.GetSource(), m.GetUniqueID(), m.Album, m.Artist)
}

// MediaControlPlayerController 通用 media-control 播放器控制器。
type MediaControlPlayerController struct {
	source   common.PlayerType
	bundleID string
}

// Snapshot 单次拉取 MediaRemote 播放快照并推导运行态、播放态与曲目信息，避免单周期重复拉起 media-control。
func (m *MediaControlPlayerController) Snapshot(ctx context.Context) (bool, string, common.PlayerInfoHandler, error) {
	spanCtx, span := startPlayerControllerSpan(ctx, m.source, "snapshot")
	defer span.End()

	playing, err := getMediaControlNowPlayingFn(spanCtx)
	if err != nil {
		markPlayerSpanError(span, err)
		return false, common.PlayerStateStopped, nil, err
	}
	if playing == nil || playing.BundleIdentifier != m.bundleID {
		return false, common.PlayerStateStopped, nil, nil
	}
	if playing.Playing {
		return true, common.PlayerStatePlaying, &MediaControlTrackInfoWrapper{
			MediaControlNowPlayingInfo: playing,
			baseWrapper:                BaseWrapper{},
			source:                     m.source,
		}, nil
	}
	if strings.TrimSpace(playing.Title) != "" {
		return true, common.PlayerStatePaused, nil, nil
	}
	return true, common.PlayerStateStopped, nil, nil
}

func (m *MediaControlPlayerController) IsRunning(ctx context.Context) bool {
	spanCtx, span := startPlayerControllerSpan(ctx, m.source, "is_running")
	defer span.End()

	playing, err := getMediaControlNowPlayingFn(spanCtx)
	if err != nil {
		markPlayerSpanError(span, err)
		return false
	}
	return playing.BundleIdentifier == m.bundleID
}

func (m *MediaControlPlayerController) GetState(ctx context.Context) (string, error) {
	spanCtx, span := startPlayerControllerSpan(ctx, m.source, "get_state")
	defer span.End()

	playing, err := getMediaControlNowPlayingFn(spanCtx)
	if err != nil {
		markPlayerSpanError(span, err)
		return "", err
	}
	if playing == nil || playing.BundleIdentifier != m.bundleID {
		return common.PlayerStateStopped, nil
	}
	if playing.Playing {
		return common.PlayerStatePlaying, nil
	}
	if strings.TrimSpace(playing.Title) != "" {
		return common.PlayerStatePaused, nil
	}
	return common.PlayerStateStopped, nil
}

func (m *MediaControlPlayerController) GetNowPlayingTrackInfo(ctx context.Context) common.PlayerInfoHandler {
	spanCtx, span := startPlayerControllerSpan(ctx, m.source, "get_now_playing")
	defer span.End()

	playing, err := getMediaControlNowPlayingFn(spanCtx)
	if err != nil {
		markPlayerSpanError(span, err)
		return nil
	}
	return &MediaControlTrackInfoWrapper{
		MediaControlNowPlayingInfo: playing,
		baseWrapper:                BaseWrapper{},
		source:                     m.source,
	}
}

func (m *MediaControlPlayerController) SetFavorite(ctx context.Context) error {
	return nil
}

func (m *MediaControlPlayerController) IsFavorite(ctx context.Context) bool {
	return false
}

// Play 恢复系统 MediaRemote 焦点下目标播放器的播放。
func (m *MediaControlPlayerController) Play(ctx context.Context) error {
	return m.controlWithFocusGuard(ctx, exec.MediaControlPlay)
}

// Pause 暂停系统 MediaRemote 焦点下目标播放器的播放。
func (m *MediaControlPlayerController) Pause(ctx context.Context) error {
	return m.controlWithFocusGuard(ctx, exec.MediaControlPause)
}

// TogglePlayPause 切换系统 MediaRemote 焦点下目标播放器的播放/暂停状态。
func (m *MediaControlPlayerController) TogglePlayPause(ctx context.Context) error {
	return m.controlWithFocusGuard(ctx, exec.MediaControlTogglePlayPause)
}

func (m *MediaControlPlayerController) controlWithFocusGuard(ctx context.Context, command string) error {
	spanCtx, span := startPlayerControllerSpan(ctx, m.source, "control_"+command)
	defer span.End()

	playing, err := getMediaControlNowPlayingFreshFn(spanCtx)
	if err != nil {
		markPlayerSpanError(span, err)
		return err
	}
	if playing == nil || playing.BundleIdentifier != m.bundleID {
		activeBundle := ""
		if playing != nil {
			activeBundle = strings.TrimSpace(playing.BundleIdentifier)
		}
		controlErr := &common.PlaybackControlError{
			Reason:         common.PlaybackControlFailureFocusMismatch,
			Source:         m.source,
			ActiveBundleID: activeBundle,
			Message:        fmt.Sprintf("当前系统媒体焦点已切换，无法远程控制 %s", m.source),
		}
		markPlayerSpanError(span, controlErr)
		return controlErr
	}

	if err := controlMediaControlFn(spanCtx, command); err != nil {
		markPlayerSpanError(span, err)
		return err
	}
	return nil
}

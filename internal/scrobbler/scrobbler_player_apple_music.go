package scrobbler

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/applemusic"
	"github.com/vincentchyu/sonic-lens/core/exec"
	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/internal/logic/track"
)

// AppleMusicTrackInfoWrapper 包装 AppleMusic TrackInfo 以实现 PlayerInfoHandler 接口
type AppleMusicTrackInfoWrapper struct {
	*applemusic.TrackInfo
	baseWrapper BaseWrapper
}

func (a *AppleMusicTrackInfoWrapper) GetTitle() string {
	return track.NormalizeAppleMusicTitle(a.Title)
}

func (a *AppleMusicTrackInfoWrapper) GetAlbum() string {
	cleanAlbum, _, _ := track.ParseAppleMusicAlbumMetadata(a.Album)
	return cleanAlbum
}

func (a *AppleMusicTrackInfoWrapper) GetAlbumSubtitle() string {
	_, subtitle, _ := track.ParseAppleMusicAlbumMetadata(a.Album)
	return subtitle
}

func (a *AppleMusicTrackInfoWrapper) GetAlbumTitleMetadata() *common.AlbumTitleMetadata {
	_, _, meta := track.ParseAppleMusicAlbumMetadata(a.Album)
	return &meta
}

func (a *AppleMusicTrackInfoWrapper) GetArtist() string {
	return track.NormalizeAppleMusicArtist(a.Artist)
}

func (a *AppleMusicTrackInfoWrapper) GetPosition() float64 {
	return a.Position
}

func (a *AppleMusicTrackInfoWrapper) GetDuration() int64 {
	return a.Duration
}

func (a *AppleMusicTrackInfoWrapper) GetSampleRate() int64 {
	return int64(a.SampleRate)
}

func (a *AppleMusicTrackInfoWrapper) GetUrl() string {
	return a.Url
}

// 新增方法实现
func (a *AppleMusicTrackInfoWrapper) GetAlbumArtist() string {
	return track.NormalizeAppleMusicAlbumArtist(a.AlbumArtist, a.Artist)
}

func (a *AppleMusicTrackInfoWrapper) GetTrackNumber() int64 {
	return int64(a.TrackNumber)
}

func (a *AppleMusicTrackInfoWrapper) GetGenre() string {
	return a.baseWrapper.GetGenre(a.Genre)
}

func (a *AppleMusicTrackInfoWrapper) GetComposer() string {
	return a.baseWrapper.ConversionSimplified(a.Composer)
}

func (a *AppleMusicTrackInfoWrapper) GetReleaseDate() string {
	if !a.ReleaseDate.IsZero() {
		return a.ReleaseDate.Format("2006-01-02")
	}
	return ""
}

func (a *AppleMusicTrackInfoWrapper) GetOriginalReleaseDate() string {
	return ""
}

func (a *AppleMusicTrackInfoWrapper) GetMusicBrainzID() string {
	// Apple Music没有直接提供MusicBrainz ID
	return ""
}

func (a *AppleMusicTrackInfoWrapper) GetSource() string {
	return string(common.PlayerAppleMusic)
}

func (a *AppleMusicTrackInfoWrapper) GetBundleID() string {
	return a.BundleIdentifier
}

func (a *AppleMusicTrackInfoWrapper) GetUniqueID() string {
	return fmt.Sprintf("%d", a.DatabaseID)
}

func (a *AppleMusicTrackInfoWrapper) GetDiscNumber() int8 {
	return int8(a.DiscNumber)
}

func (a *AppleMusicTrackInfoWrapper) GetArtwork(ctx context.Context) (*common.ArtworkData, error) {
	ctx, span := startPlayerControllerSpan(ctx, common.PlayerAppleMusic, "get_artwork")
	defer span.End()
	cacheKey := a.GetArtworkKey(ctx)
	controlNowPlayingImg, err := exec.GetMediaControlNowPlayingImg(ctx)
	if err != nil {
		return nil, err
	}

	return &common.ArtworkData{
		Data:     controlNowPlayingImg.ArtworkData,
		MimeType: controlNowPlayingImg.ArtworkMimeType,
		CacheKey: cacheKey,
	}, nil
}
func (a *AppleMusicTrackInfoWrapper) GetArtworkKey(ctx context.Context) string {
	cacheKey := fmt.Sprintf("%s:%s:%s:%s", a.GetSource(), a.GetUniqueID(), a.Album, a.Artist)
	return cacheKey
}

const (
	appleMusicSnapshotMaxAge         = 40 * time.Second
	appleMusicFavoriteSnapshotMaxAge = 15 * time.Second
)

// AppleMusicPlayerController Apple Music播放器控制器
type AppleMusicPlayerController struct {
	helper *applemusic.HelperClient
}

// NewAppleMusicPlayerController 创建接入原生事件 Helper 与 AppleScript 自动降级的 Apple Music 控制器。
func NewAppleMusicPlayerController() *AppleMusicPlayerController {
	return &AppleMusicPlayerController{
		helper: applemusic.NewHelperClient(""),
	}
}

func (a *AppleMusicPlayerController) Start(ctx context.Context) (<-chan struct{}, func()) {
	if a.helper == nil {
		return nil, func() {}
	}
	return a.helper.Start(ctx)
}

func (a *AppleMusicPlayerController) CollectorHealth() *applemusic.HelperHealth {
	if a.helper == nil {
		fallback := applemusic.HelperHealth{Mode: "fallback"}
		return &fallback
	}
	health := a.helper.Health()
	return &health
}

// Snapshot 单次获取 Apple Music 状态与曲目快照；Helper 健康时零阻塞读取内存，否则透明降级至 AppleScript。
func (a *AppleMusicPlayerController) Snapshot(ctx context.Context) (bool, string, common.PlayerInfoHandler, error) {
	if a.helper != nil {
		if snap, ok := a.helper.LatestSnapshot(appleMusicSnapshotMaxAge); ok {
			mappedState := mapHelperState(snap.State)
			if !snap.Running {
				return false, string(common.PlayerStateStopped), nil, nil
			}
			if mappedState != common.PlayerStatePlaying || snap.Track == nil {
				return true, mappedState, nil, nil
			}
			return true, mappedState, &AppleMusicTrackInfoWrapper{snap.ToTrackInfo(), BaseWrapper{}}, nil
		}
	}

	// 降级路径：Helper 未就绪或超时时自动回退至 AppleScript
	if !a.IsRunning(ctx) {
		return false, string(common.PlayerStateStopped), nil, nil
	}
	state, err := a.GetState(ctx)
	if err != nil {
		return true, "", nil, err
	}
	if state != common.PlayerStatePlaying {
		return true, state, nil, nil
	}
	return true, state, a.GetNowPlayingTrackInfo(ctx), nil
}

func mapHelperState(raw string) string {
	switch raw {
	case "playing":
		return common.PlayerStatePlaying
	case "paused":
		return common.PlayerStatePaused
	default:
		return common.PlayerStateStopped
	}
}

func (a *AppleMusicPlayerController) IsRunning(ctx context.Context) bool {
	if a.helper != nil {
		if snap, ok := a.helper.LatestSnapshot(appleMusicSnapshotMaxAge); ok {
			return snap.Running
		}
	}
	spanCtx, span := startPlayerControllerSpan(ctx, common.PlayerAppleMusic, "is_running")
	defer span.End()

	running := applemusic.IsRunning(spanCtx)
	return running
}

func (a *AppleMusicPlayerController) GetState(ctx context.Context) (string, error) {
	if a.helper != nil {
		if snap, ok := a.helper.LatestSnapshot(appleMusicSnapshotMaxAge); ok {
			return mapHelperState(snap.State), nil
		}
	}
	spanCtx, span := startPlayerControllerSpan(ctx, common.PlayerAppleMusic, "get_state")
	defer span.End()

	state, err := applemusic.GetState(spanCtx)
	markPlayerSpanError(span, err)
	return string(state), err
}

func (a *AppleMusicPlayerController) GetNowPlayingTrackInfo(ctx context.Context) common.PlayerInfoHandler {
	if a.helper != nil {
		if snap, ok := a.helper.LatestSnapshot(appleMusicSnapshotMaxAge); ok {
			if !snap.Running || mapHelperState(snap.State) != common.PlayerStatePlaying || snap.Track == nil {
				return nil
			}
			return &AppleMusicTrackInfoWrapper{snap.ToTrackInfo(), BaseWrapper{}}
		}
	}
	spanCtx, span := startPlayerControllerSpan(ctx, common.PlayerAppleMusic, "get_now_playing")
	defer span.End()

	info := applemusic.GetNowPlayingTrackInfoV2(spanCtx)
	if info == nil {
		return nil
	}
	return &AppleMusicTrackInfoWrapper{info, BaseWrapper{}}
}

func (a *AppleMusicPlayerController) SetFavorite(ctx context.Context) error {
	spanCtx, span := startPlayerControllerSpan(ctx, common.PlayerAppleMusic, "set_favorite")
	defer span.End()

	favorite := a.IsFavorite(spanCtx)
	if !favorite {
		err := applemusic.SetFavorite(spanCtx, true)
		if err != nil {
			log.Warn(spanCtx, "AppleMusicPlayerController SetFavorite", zap.Error(err))
			markPlayerSpanError(span, err)
			return err
		}
	}
	return nil
}
func (a *AppleMusicPlayerController) IsFavorite(ctx context.Context) bool {
	if a.helper != nil {
		if snap, ok := a.helper.LatestSnapshot(appleMusicFavoriteSnapshotMaxAge); ok && snap.Track != nil {
			return snap.Track.Favorited
		}
	}
	spanCtx, span := startPlayerControllerSpan(ctx, common.PlayerAppleMusic, "is_favorite")
	defer span.End()

	favorite, err := applemusic.IsFavorite(spanCtx)
	if err != nil {
		log.Warn(spanCtx, "AppleMusicPlayerController IsFavorite", zap.Error(err))
		markPlayerSpanError(span, err)
		return false
	}
	return favorite
}

// Play 恢复或开始 Apple Music 播放。
func (a *AppleMusicPlayerController) Play(ctx context.Context) error {
	return a.controlPlayback(ctx, "play", applemusic.Play)
}

// Pause 暂停 Apple Music 当前播放。
func (a *AppleMusicPlayerController) Pause(ctx context.Context) error {
	return a.controlPlayback(ctx, "pause", applemusic.Pause)
}

// TogglePlayPause 切换 Apple Music 播放/暂停状态。
func (a *AppleMusicPlayerController) TogglePlayPause(ctx context.Context) error {
	return a.controlPlayback(ctx, "toggle_play_pause", applemusic.PlayPause)
}

func (a *AppleMusicPlayerController) controlPlayback(
	ctx context.Context,
	operation string,
	action func(context.Context) error,
) error {
	spanCtx, span := startPlayerControllerSpan(ctx, common.PlayerAppleMusic, operation)
	defer span.End()

	if !a.IsRunning(spanCtx) {
		err := &common.PlaybackControlError{
			Reason:  common.PlaybackControlFailureNotRunning,
			Source:  common.PlayerAppleMusic,
			Message: "Apple Music 未运行",
		}
		markPlayerSpanError(span, err)
		return err
	}

	err := action(spanCtx)
	markPlayerSpanError(span, err)
	return err
}

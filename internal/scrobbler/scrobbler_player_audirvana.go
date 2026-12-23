package scrobbler

import (
	"context"
	"fmt"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/applemusic"
	"github.com/vincentchyu/sonic-lens/core/audirvana"
	"github.com/vincentchyu/sonic-lens/core/exec"
	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

// AudirvanaTrackInfoWrapper 包装 Audirvana TrackInfo 以实现 common.PlayerInfoHandler 接口
type AudirvanaTrackInfoWrapper struct {
	*audirvana.TrackInfo
	baseWrapper BaseWrapper
}

func (a *AudirvanaTrackInfoWrapper) metadataHandle() exec.MataDataHandle {
	if a == nil {
		return nil
	}
	return a.MataDataHandle
}

// populateAlbumMetadata 将音频文件中已有的专辑级结构化标签透传至 TrackMetadata。
func (a *AudirvanaTrackInfoWrapper) populateAlbumMetadata(metadata *model.TrackMetadata) {
	if a == nil || metadata == nil {
		return
	}
	albumMeta, ok := a.metadataHandle().(exec.AlbumMetaDataHandle)
	if !ok || albumMeta == nil {
		return
	}
	metadata.ReleaseCountry = albumMeta.GetReleaseCountry()
	metadata.ReleaseStatus = albumMeta.GetReleaseStatus()
	metadata.Barcode = albumMeta.GetBarcode()
	metadata.ReleaseType = albumMeta.GetReleaseType()
	metadata.TotalDiscs = albumMeta.GetTotalDiscs()
	// 仅在明确为单碟或未标注总碟数且总曲数有效时写入 disc_infos，避免多碟场景误写。
	if totalTracks := albumMeta.GetTotalTracks(); totalTracks > 0 && metadata.TotalDiscs <= 1 {
		metadata.DiscInfos = fmt.Sprintf(`{"1":%d}`, totalTracks)
	}
}

func (a *AudirvanaTrackInfoWrapper) GetTitle() string {
	return a.baseWrapper.ConversionSimplified(common.UnityFixAll(common.TrackCustomFit(a.Title)))
}

func (a *AudirvanaTrackInfoWrapper) GetAlbum() string {
	if metadata := a.metadataHandle(); metadata != nil {
		if album := metadata.GetAlbum(); strings.TrimSpace(album) != "" {
			return a.baseWrapper.ConversionSimplified(album)
		}
	}
	return a.baseWrapper.ConversionSimplified(a.Album)
}

func (a *AudirvanaTrackInfoWrapper) GetAlbumSubtitle() string {
	return ""
}

func (a *AudirvanaTrackInfoWrapper) GetAlbumTitleMetadata() *common.AlbumTitleMetadata {
	return &common.AlbumTitleMetadata{}
}

func (a *AudirvanaTrackInfoWrapper) GetArtist() string {
	if metadata := a.metadataHandle(); metadata != nil {
		if artist := metadata.GetArtist(); strings.TrimSpace(artist) != "" {
			return common.NormalizeArtist(artist)
		}
	}
	return common.NormalizeArtist(a.Artist)
}

func (a *AudirvanaTrackInfoWrapper) GetPosition() float64 {
	return a.Position
}

func (a *AudirvanaTrackInfoWrapper) GetDuration() int64 {
	return a.Duration
}

func (a *AudirvanaTrackInfoWrapper) GetSampleRate() int64 {
	if a == nil {
		return 0
	}
	if a.MataDataHandle != nil {
		return a.MataDataHandle.GetSampleRate()
	}
	return 0
}

func (a *AudirvanaTrackInfoWrapper) GetUrl() string {
	return a.Url
}

// 新增方法实现
func (a *AudirvanaTrackInfoWrapper) GetAlbumArtist() string {
	// Audirvana 文件元数据已可提供专辑艺术家，这里统一按“专辑艺术家优先，缺失时回退曲目艺术家”处理。
	if metadata := a.metadataHandle(); metadata != nil {
		if albumArtist := preferredAlbumArtist(metadata.GetAlbumArtist(), metadata.GetArtist()); albumArtist != "" {
			return albumArtist
		}
	}
	return a.GetArtist()
}

func (a *AudirvanaTrackInfoWrapper) GetTrackNumber() int64 {
	if metadata := a.metadataHandle(); metadata != nil {
		if trackNumber := metadata.GetTrackNumber(); trackNumber > 0 {
			return trackNumber
		}
	}
	trackNumber, _ := a.parseTrackPositionFromURL()
	return trackNumber
}

func (a *AudirvanaTrackInfoWrapper) GetGenre() string {
	// Audirvana没有直接提供流派信息
	if metadata := a.metadataHandle(); metadata != nil {
		return a.baseWrapper.GetGenre(metadata.GetGenre())
	}
	return ""
}

func (a *AudirvanaTrackInfoWrapper) GetComposer() string {
	// Audirvana没有直接提供作曲家信息
	if metadata := a.metadataHandle(); metadata != nil {
		return a.baseWrapper.ConversionSimplified(metadata.GetComposer())
	}
	return ""
}

func (a *AudirvanaTrackInfoWrapper) GetReleaseDate() string {
	// Audirvana没有直接提供发布日期
	if metadata := a.metadataHandle(); metadata != nil {
		return metadata.GetReleaseDate()
	}
	return ""
}

func (a *AudirvanaTrackInfoWrapper) GetOriginalReleaseDate() string {
	// 只有文件元数据明确提供原始发布日期时才保留，避免把当前发行日误写为首发日期。
	if a.metadataHandle() == nil {
		return ""
	}
	return a.metadataHandle().GetOriginalReleaseDate()
}

func (a *AudirvanaTrackInfoWrapper) GetMusicBrainzID() string {
	// Audirvana没有直接提供MusicBrainz ID
	if metadata := a.metadataHandle(); metadata != nil {
		return metadata.GetMusicBrainzTrackId()
	}
	return ""
}

func (a *AudirvanaTrackInfoWrapper) GetSource() string {
	if metadata := a.metadataHandle(); metadata != nil {
		if source := metadata.GetSource(); strings.TrimSpace(source) != "" {
			return source
		}
	}
	return string(common.PlayerAudirvana)
}

func (a *AudirvanaTrackInfoWrapper) GetBundleID() string {
	// Audirvana 默认未提供应用标识符时，优先使用文件元数据，缺失时按当前运行的 Audirvana 应用区分
	if metadata := a.metadataHandle(); metadata != nil {
		if bundleID := metadata.GetBundleID(); strings.TrimSpace(bundleID) != "" {
			return bundleID
		}
	}
	if a != nil && a.TrackInfo != nil {
		switch a.AppName {
		case common.AppAudirvanaStudio:
			return common.BundleIDAudirvanaStudio
		case common.AppAudirvanaOrigin:
			return common.BundleIDAudirvanaOrigin
		}
	}
	return ""
}

func (a *AudirvanaTrackInfoWrapper) GetUniqueID() string {
	// 使用URL作为唯一标识符
	if metadata := a.metadataHandle(); metadata != nil {
		if uniqueID := metadata.GetUniqueID(); strings.TrimSpace(uniqueID) != "" {
			return uniqueID
		}
	}
	return a.Url
}
func (a *AudirvanaTrackInfoWrapper) GetDiscNumber() int8 {
	if metadata := a.metadataHandle(); metadata != nil {
		if discNumber := metadata.GetDiscNumber(); discNumber > 0 {
			return discNumber
		}
	}
	_, discNumber := a.parseTrackPositionFromURL()
	if discNumber > 0 {
		return int8(discNumber)
	}
	return 1
}

func (a *AudirvanaTrackInfoWrapper) LogResolvedPosition(ctx context.Context) {
	if a == nil {
		return
	}

	metadataTrackNumber := int64(0)
	metadataDiscNumber := int8(0)
	if metadata := a.metadataHandle(); metadata != nil {
		metadataTrackNumber = metadata.GetTrackNumber()
		metadataDiscNumber = metadata.GetDiscNumber()
	}

	resolvedTrackNumber := a.GetTrackNumber()
	resolvedDiscNumber := a.GetDiscNumber()
	if metadataTrackNumber > 0 && metadataDiscNumber > 0 {
		return
	}

	log.Info(
		ctx, "Audirvana 曲目信息使用兜底解析",
		zap.String("title", a.Title),
		zap.String("album", a.Album),
		zap.String("url", a.Url),
		zap.Int64("metadata_track_number", metadataTrackNumber),
		zap.Int8("metadata_disc_number", metadataDiscNumber),
		zap.Int64("resolved_track_number", resolvedTrackNumber),
		zap.Int8("resolved_disc_number", resolvedDiscNumber),
	)
}

func (a *AudirvanaTrackInfoWrapper) parseTrackPositionFromURL() (int64, int64) {
	if a == nil || a.Url == "" {
		return 0, 0
	}

	rawPath := a.Url
	if parsedURL, err := url.Parse(a.Url); err == nil && parsedURL.Path != "" {
		if unescapedPath, err := url.PathUnescape(parsedURL.Path); err == nil {
			rawPath = unescapedPath
		} else {
			rawPath = parsedURL.Path
		}
	}

	fileName := filepath.Base(rawPath)
	fileName = strings.TrimSuffix(fileName, filepath.Ext(fileName))
	if fileName == "" {
		return 0, 0
	}

	parts := strings.Fields(fileName)
	if len(parts) == 0 {
		return 0, 0
	}

	prefix := strings.TrimSpace(parts[0])
	if prefix == "" {
		return 0, 0
	}

	if strings.Contains(prefix, "-") {
		segments := strings.SplitN(prefix, "-", 2)
		if len(segments) == 2 {
			discNumber, discErr := strconv.ParseInt(strings.TrimSpace(segments[0]), 10, 64)
			trackNumber, trackErr := strconv.ParseInt(strings.TrimSpace(segments[1]), 10, 64)
			if discErr == nil && trackErr == nil {
				return trackNumber, discNumber
			}
		}
	}

	trackNumber, err := strconv.ParseInt(prefix, 10, 64)
	if err == nil {
		return trackNumber, 1
	}

	return 0, 0
}

func (a *AudirvanaTrackInfoWrapper) GetArtwork(ctx context.Context) (*common.ArtworkData, error) {
	ctx, span := startPlayerControllerSpan(ctx, common.PlayerAudirvana, "get_artwork")
	defer span.End()
	// url 后缀是.m4a  应该是在这个 字段里 "CoverArt": "(Binary data 1907659 bytes, use -b option to extract)",
	// exiftool -json '/Users/vincent/Documents/个人/多媒体/音乐/CD/海朋森/成长小说/01 春风.m4a'

	cacheKey := a.GetArtworkKey(ctx)
	// 对于 m4a 文件，即使 HasPicture 返回 false，也尝试提取，因为 exiftool JSON 输出可能不包含该字段
	isM4A := strings.HasSuffix(strings.ToLower(a.Url), ".m4a")
	metadata := a.metadataHandle()
	if (metadata == nil || !metadata.HasPicture()) && !isM4A {
		return nil, nil
	}

	data, err := exec.ExtractEmbeddedArtwork(ctx, a.Url)
	if err != nil {
		if isM4A {
			log.Warn(ctx, "M4A 封面提取失败", zap.String("url", a.Url), zap.Error(err))
			return nil, nil // 兜底返回，不中断流程
		}
		return nil, err
	}

	return &common.ArtworkData{
		Data:     data,
		MimeType: mimeTypeFromMetadata(metadata),
		CacheKey: cacheKey,
	}, nil
}
func (a *AudirvanaTrackInfoWrapper) GetArtworkKey(ctx context.Context) string {
	cacheKey := fmt.Sprintf("%s:%s:%s", a.GetSource(), a.GetUniqueID(), a.Url)
	return cacheKey
}

func mimeTypeFromMetadata(metadata exec.MataDataHandle) string {
	if metadata == nil {
		return ""
	}
	return metadata.GetPictureMimeType()
}

const audirvanaSnapshotMaxAge = 40 * time.Second

// AudirvanaPlayerController Audirvana播放器控制器
type AudirvanaPlayerController struct {
	helper *audirvana.HelperClient
}

// NewAudirvanaPlayerController 创建接入常驻 Swift Helper 与降级保护的 Audirvana 控制器。
func NewAudirvanaPlayerController() *AudirvanaPlayerController {
	return &AudirvanaPlayerController{
		helper: audirvana.NewHelperClient(""),
	}
}

func (a *AudirvanaPlayerController) Start(ctx context.Context) (<-chan struct{}, func()) {
	if a.helper == nil {
		return nil, func() {}
	}
	return a.helper.Start(ctx)
}

func (a *AudirvanaPlayerController) CollectorHealth() *applemusic.HelperHealth {
	if a.helper == nil {
		return &applemusic.HelperHealth{Mode: "fallback"}
	}
	h := a.helper.Health()
	return &applemusic.HelperHealth{
		Mode:         h.Mode,
		BinaryPath:   h.BinaryPath,
		Connected:    h.Connected,
		Running:      h.Running,
		RestartCount: h.RestartCount,
		EventCount:   h.EventCount,
		LastEventAt:  h.LastEventAt,
		LastError:    h.LastError,
		LastErrorAt:  h.LastErrorAt,
	}
}

// Snapshot 单次获取 Audirvana 运行态、播放态与曲目快照；Helper 健康时零阻塞读取内存，避免周期性拉起 osascript。
func (a *AudirvanaPlayerController) Snapshot(ctx context.Context) (bool, string, common.PlayerInfoHandler, error) {
	if a.helper != nil {
		if snap, ok := a.helper.LatestSnapshot(audirvanaSnapshotMaxAge); ok {
			mappedState := mapHelperState(snap.State)
			if !snap.Running {
				return false, common.PlayerStateStopped, nil, nil
			}
			if mappedState != common.PlayerStatePlaying || snap.Track == nil {
				return true, mappedState, nil, nil
			}
			return true, mappedState, &AudirvanaTrackInfoWrapper{snap.ToTrackInfo(ctx), BaseWrapper{}}, nil
		}
	}

	spanCtx, span := startPlayerControllerSpan(ctx, common.PlayerAudirvana, "snapshot")
	defer span.End()

	running, state, info, err := audirvana.GetSnapshot(spanCtx)
	if err != nil {
		markPlayerSpanError(span, err)
		return running, string(state), nil, err
	}
	if !running || state != common.PlayerStatePlaying || info == nil {
		return running, string(state), nil, nil
	}
	return true, string(state), &AudirvanaTrackInfoWrapper{info, BaseWrapper{}}, nil
}

func (a *AudirvanaPlayerController) IsRunning(ctx context.Context) bool {
	spanCtx, span := startPlayerControllerSpan(ctx, common.PlayerAudirvana, "is_running")
	defer span.End()

	return audirvana.IsRunning(spanCtx)
}

func (a *AudirvanaPlayerController) GetState(ctx context.Context) (string, error) {
	spanCtx, span := startPlayerControllerSpan(ctx, common.PlayerAudirvana, "get_state")
	defer span.End()

	state, err := audirvana.GetState(spanCtx)
	markPlayerSpanError(span, err)
	return string(state), err
}

func (a *AudirvanaPlayerController) GetNowPlayingTrackInfo(ctx context.Context) common.PlayerInfoHandler {
	spanCtx, span := startPlayerControllerSpan(ctx, common.PlayerAudirvana, "get_now_playing")
	defer span.End()

	info := audirvana.GetNowPlayingTrackInfo(spanCtx)
	if info == nil {
		return nil
	}
	return &AudirvanaTrackInfoWrapper{info, BaseWrapper{}}
}
func (a *AudirvanaPlayerController) SetFavorite(ctx context.Context) error {
	return nil
}

func (a *AudirvanaPlayerController) IsFavorite(ctx context.Context) bool {
	return false
}

// Play 恢复 Audirvana 播放。
func (a *AudirvanaPlayerController) Play(ctx context.Context) error {
	spanCtx, span := startPlayerControllerSpan(ctx, common.PlayerAudirvana, "play")
	defer span.End()

	err := audirvana.Play(spanCtx)
	markPlayerSpanError(span, err)
	return err
}

// Pause 暂停 Audirvana 播放。
func (a *AudirvanaPlayerController) Pause(ctx context.Context) error {
	spanCtx, span := startPlayerControllerSpan(ctx, common.PlayerAudirvana, "pause")
	defer span.End()

	err := audirvana.Pause(spanCtx)
	markPlayerSpanError(span, err)
	return err
}

// TogglePlayPause 切换 Audirvana 播放/暂停状态。
func (a *AudirvanaPlayerController) TogglePlayPause(ctx context.Context) error {
	spanCtx, span := startPlayerControllerSpan(ctx, common.PlayerAudirvana, "toggle_play_pause")
	defer span.End()

	err := audirvana.PlayPause(spanCtx)
	markPlayerSpanError(span, err)
	return err
}

// 网易云
/* {
  "playbackRate" : 1,
  "album" : "铸铁旅人",
  "elapsedTimeNow" : 401.89587608909608,
  "elapsedTime" : 297.21600000000001,
  "timestamp" : "2025-09-13T02:53:11Z",
  "bundleIdentifier" : "com.netease.163music",
  "processIdentifier" : 41260,
  "title" : "铸铁旅人",
  "duration" : 520.12697916666662,
  "artist" : "虎啸春",
  "contentItemIdentifier" : "C4B45625-FB20-419B-BFA0-42CCEC333EA4",
  "playing" : true
} */

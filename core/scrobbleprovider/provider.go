package scrobbleprovider

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"time"
)

// ProviderName 表示外部听歌上报与收藏平台的唯一标识。
type ProviderName string

const (
	// ProviderLastFM 表示 Last.fm 上报端。
	ProviderLastFM ProviderName = "lastfm"
	// ProviderListenBrainz 表示 ListenBrainz 上报端。
	ProviderListenBrainz ProviderName = "listenbrainz"
)

var (
	// ErrProviderNotConfigured 表示目标上报端尚未初始化或未配置。
	ErrProviderNotConfigured = errors.New("scrobble provider 未配置")
	// ErrFavoriteUnsupported 表示目标上报端当前不支持收藏读写（如 Last.fm Pro 订阅限制冷却期）。
	ErrFavoriteUnsupported = errors.New("scrobble provider 当前不支持收藏接口")
	// ErrMissingRecordingMBID 表示缺失 recording_mbid，无法调用依赖 MBID 的收藏接口。
	ErrMissingRecordingMBID = errors.New("缺失 recording_mbid，跳过远端收藏同步")
	// ErrNoScrobbleTargets 表示当前未配置任何可用的上报目标端。
	ErrNoScrobbleTargets = errors.New("未配置任何 scrobble 上报目标端")
)

// ParseProviderName 将配置中的平台名称归一化为标准枚举值。
func ParseProviderName(raw string) ProviderName {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "lastfm", "last.fm":
		return ProviderLastFM
	case "listenbrainz", "listen_brainz", "lbz":
		return ProviderListenBrainz
	default:
		return ""
	}
}

// Capabilities 描述单个上报端支持的协议能力。
type Capabilities struct {
	NowPlaying              bool
	Scrobble                bool
	BatchImport             bool
	FavoriteRead            bool
	FavoriteWrite           bool
	RequiresMBIDForFavorite bool
}

// TrackPayload 表示跨平台统一的上报与收藏请求载荷。
type TrackPayload struct {
	Artist           string
	AlbumArtist      string
	Album            string
	Track            string
	TrackNumber      int64
	DiscNumber       int64
	DurationSec      int64
	PlayedAt         time.Time
	RecordingMBID    string
	ReleaseMBID      string
	ReleaseGroupMBID string
	ArtistMBIDs      []string
	MediaPlayer      string
}

// FallbackAlbumArtist 返回专辑艺术家；缺失时回退为曲目艺术家。
func (p TrackPayload) FallbackAlbumArtist() string {
	return cmp.Or(strings.TrimSpace(p.AlbumArtist), strings.TrimSpace(p.Artist))
}

// FavoriteOpResult 表示单端收藏写入的结果明细。
type FavoriteOpResult struct {
	Provider  ProviderName
	Attempted bool
	Succeeded bool
	Degraded  bool
	Err       error
}

// FavoriteProbeResult 表示单端收藏探测的结果明细。
type FavoriteProbeResult struct {
	Provider  ProviderName
	Known     bool
	Favorited bool
	Degraded  bool
	Err       error
}

// Provider 定义外部听歌上报与收藏平台的统一抽象契约。
type Provider interface {
	Name() ProviderName
	Capabilities() Capabilities
	IsFavoriteAvailable() bool
	UpdateNowPlaying(ctx context.Context, req TrackPayload) error
	Scrobble(ctx context.Context, req TrackPayload) error
	ScrobbleBatch(ctx context.Context, reqs []TrackPayload) error
	IsFavorite(ctx context.Context, req TrackPayload) (bool, error)
	SetFavorite(ctx context.Context, req TrackPayload, favorited bool) error
}

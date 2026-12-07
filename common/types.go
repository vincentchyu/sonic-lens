package common

import (
	"cmp"
	"context"
)

type ContextKey string

const (
	ContextKeyJobID                ContextKey = "insight_job_id"
	ContextKeyJobProgressReporter ContextKey = "insight_job_progress_reporter"
)

// ArtworkData 定义播放器专辑封面载荷。
type ArtworkData struct {
	Data     []byte
	MimeType string
	CacheKey string
}

type AlbumTitleVersionType string

const (
	AlbumTitleVersionTypeEdition    AlbumTitleVersionType = "edition"
	AlbumTitleVersionTypeRemaster   AlbumTitleVersionType = "remaster"
	AlbumTitleVersionTypeSoundtrack AlbumTitleVersionType = "soundtrack"
	AlbumTitleVersionTypeMix        AlbumTitleVersionType = "mix"
	AlbumTitleVersionTypeLive       AlbumTitleVersionType = "live"
	AlbumTitleVersionTypeVersion    AlbumTitleVersionType = "version"
	AlbumTitleVersionTypeOther      AlbumTitleVersionType = "other" // 兜底类型
)

type AlbumTitleVersion struct {
	Text          string                `json:"text"`
	Type          AlbumTitleVersionType `json:"type"`
	Bracketed     bool                  `json:"bracketed"`
	Parenthesized bool                  `json:"parenthesized"`
}

type AlbumTitleMetadata struct {
	SourceDisplayTitle     string              `json:"source_display_title"`
	OfficialTitle          string              `json:"official_title"`
	TitleVersions          []AlbumTitleVersion `json:"title_versions"`
	NormalizedDisplayTitle string              `json:"normalized_display_title"`
	// ReleaseType 承载从 Apple Music 连字符尾缀提取的发行类型枚举，
	// 例如 "ep"、"single"、"lp"；如果原标题不含连字符类型后缀则为空字符串。
	// 注意：该字段与 TitleVersions 所描述的"版本说明"（Remaster / Deluxe 等）语义完全独立，
	// 二者不会混用同一字段，以避免概念混淆。
	ReleaseType string `json:"release_type,omitempty"`
}

// PlayerInfoHandler 定义播放器信息接口
type PlayerInfoHandler interface {
	GetTitle() string
	GetAlbum() string
	GetAlbumSubtitle() string
	GetAlbumTitleMetadata() *AlbumTitleMetadata
	GetArtist() string
	GetPosition() float64
	GetDuration() int64
	GetSampleRate() int64
	GetUrl() string // Audirvana 特有

	// 新增的方法以支持Track模型的更多字段
	GetAlbumArtist() string         // 专辑艺术家
	GetTrackNumber() int64          // 曲目编号
	GetGenre() string               // 流派
	GetComposer() string            // 作曲家
	GetReleaseDate() string         // 发布日期
	GetOriginalReleaseDate() string // 原始发布日期
	GetMusicBrainzID() string       // MusicBrainz ID
	GetSource() string              // 数据来源
	GetBundleID() string            // 应用标识符
	GetUniqueID() string            // 唯一标识符
	GetDiscNumber() int8            // 盘位
}

// ArtworkProvider 定义可选的封面能力接口。
type ArtworkProvider interface {
	GetArtwork(ctx context.Context) (*ArtworkData, error)
	GetArtworkKey(ctx context.Context) string
}

// PlayerController 定义播放器控制接口
type PlayerController interface {
	IsRunning(ctx context.Context) bool
	IsFavorite(ctx context.Context) bool
	GetState(ctx context.Context) (string, error)
	GetNowPlayingTrackInfo(ctx context.Context) PlayerInfoHandler
	SetFavorite(ctx context.Context) error
}

// PlaybackControlProvider 定义播放器可选的播放/暂停控制能力。
type PlaybackControlProvider interface {
	Play(ctx context.Context) error
	Pause(ctx context.Context) error
	TogglePlayPause(ctx context.Context) error
}

// PlaybackControlError 描述播放控制失败的结构化业务异常，便于上层按原因码精确响应。
type PlaybackControlError struct {
	Reason         PlaybackControlFailureReason
	Source         PlayerType
	ActiveBundleID string
	Message        string
	Err            error
}

// Error 返回对用户与日志友好的错误描述。
func (e *PlaybackControlError) Error() string {
	if e == nil {
		return ""
	}
	if msg := cmp.Or(e.Message, string(e.Reason)); msg != "" {
		return msg
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return "playback control failed"
}

// Unwrap 返回被包装的底层错误，保留错误链。
func (e *PlaybackControlError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// PlayerChecker 定义播放器检查器接口
type PlayerChecker interface {
	CheckPlayingTrack(ctx context.Context, stop <-chan struct{})
}

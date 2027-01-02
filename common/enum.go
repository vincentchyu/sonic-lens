package common

import (
	"strings"
)

var (
	AppSystemEvents    = "System Events"
	AppAudirvanaOrigin = "Audirvana Origin"
	AppAudirvanaStudio = "Audirvana Studio"
	FileExtWav1        = ".wav"
	FileExtWav2        = strings.ToUpper(FileExtWav1)
)

const (
	BundleIDAudirvanaOrigin = "com.audirvana.Audirvana-Origin"
	BundleIDAudirvanaStudio = "com.audirvana.Audirvana-Studio"
)

type PlayerState string

const (
	PlayerStateDefault = ""
	PlayerStateStopped = "Stopped"
	PlayerStatePlaying = "Playing"
	PlayerStatePaused  = "Paused"
)

// AnalysisTargetType 定义音眸分析对象类型。
type AnalysisTargetType string

const (
	AnalysisTargetTypeTrack AnalysisTargetType = "track"
	AnalysisTargetTypeAlbum AnalysisTargetType = "album"
)

// AIModelPlatform 定义 AI 模型平台类型。
type AIModelPlatform string

const (
	AIModelPlatformGemini AIModelPlatform = "gemini"
	AIModelPlatformOllama AIModelPlatform = "ollama"
	AIModelPlatformDoubao AIModelPlatform = "doubao"
	AIModelPlatformOMLX   AIModelPlatform = "omlx"
)

// ParseAnalysisTargetType 将外部输入归一到已知分析对象类型。
func ParseAnalysisTargetType(value string) AnalysisTargetType {
	switch AnalysisTargetType(strings.ToLower(strings.TrimSpace(value))) {
	case AnalysisTargetTypeAlbum:
		return AnalysisTargetTypeAlbum
	default:
		return AnalysisTargetTypeTrack
	}
}

// IsTrack 判断是否为曲目分析类型。
func (t AnalysisTargetType) IsTrack() bool {
	return t == AnalysisTargetTypeTrack
}

// IsAlbum 判断是否为专辑分析类型。
func (t AnalysisTargetType) IsAlbum() bool {
	return t == AnalysisTargetTypeAlbum
}

func ParseAIModelPlatform(value string) AIModelPlatform {
	switch AIModelPlatform(strings.ToLower(strings.TrimSpace(value))) {
	case AIModelPlatformGemini:
		return AIModelPlatformGemini
	case AIModelPlatformOllama:
		return AIModelPlatformOllama
	case AIModelPlatformDoubao:
		return AIModelPlatformDoubao
	case AIModelPlatformOMLX:
		return AIModelPlatformOMLX
	default:
		return ""
	}
}

func (p AIModelPlatform) IsValid() bool {
	switch p {
	case AIModelPlatformGemini, AIModelPlatformOllama, AIModelPlatformDoubao, AIModelPlatformOMLX:
		return true
	default:
		return false
	}
}

// TrackMetadataConfidence 定义曲目元数据置信度。
type TrackMetadataConfidence int8

const (
	TrackMetadataConfidenceLow           TrackMetadataConfidence = 1
	TrackMetadataConfidenceMedium        TrackMetadataConfidence = 2
	TrackMetadataConfidenceHigh          TrackMetadataConfidence = 3
	TrackMetadataConfidenceAuthoritative TrackMetadataConfidence = 4
)

// TrackFavoriteState 定义收藏态投影视图的统一枚举。
type TrackFavoriteState string

const (
	TrackFavoriteStateNotFavorited      TrackFavoriteState = "not_favorited"
	TrackFavoriteStateFavorited         TrackFavoriteState = "favorited"
	TrackFavoriteStateFavoritePending   TrackFavoriteState = "favorite_pending"
	TrackFavoriteStateUnfavoritePending TrackFavoriteState = "unfavorite_pending"
)

// IsFavoritedEffective 判断该状态在 UI 上是否应视为“已收藏”。
func (s TrackFavoriteState) IsFavoritedEffective() bool {
	switch s {
	case TrackFavoriteStateFavorited, TrackFavoriteStateFavoritePending:
		return true
	default:
		return false
	}
}

// PlayerType 定义播放器类型
type PlayerType string

const (
	PlayerAudirvana  PlayerType = "Audirvana"
	PlayerFoobar2000 PlayerType = "Foobar2000"
	PlayerNetEase    PlayerType = "NetEase Music"
	PlayerRoon       PlayerType = "Roon"
	PlayerAppleMusic PlayerType = "Apple Music"
)

// DatabaseType 定义数据库类型
type DatabaseType string

const (
	DatabaseTypeSQLite DatabaseType = "sqlite"
	DatabaseTypeMySQL  DatabaseType = "mysql"
)

// TrackLyricsFetchStatus 定义曲目歌词获取状态。
type TrackLyricsFetchStatus string

const (
	TrackLyricsStatusReady    TrackLyricsFetchStatus = "ready"
	TrackLyricsStatusPending  TrackLyricsFetchStatus = "pending"
	TrackLyricsStatusNotFound TrackLyricsFetchStatus = "not_found"
	TrackLyricsStatusFailed   TrackLyricsFetchStatus = "failed"
)

// PlaybackControlAction 定义播放器控制动作。
type PlaybackControlAction string

const (
	PlaybackControlActionPlay            PlaybackControlAction = "play"
	PlaybackControlActionPause           PlaybackControlAction = "pause"
	PlaybackControlActionTogglePlayPause PlaybackControlAction = "toggle_play_pause"
)

// ParsePlaybackControlAction 解析并验证外部传入的播放控制动作，空值默认映射为 toggle_play_pause。
func ParsePlaybackControlAction(value string) (PlaybackControlAction, bool) {
	normalized := PlaybackControlAction(strings.ToLower(strings.TrimSpace(value)))
	if normalized == "" {
		return PlaybackControlActionTogglePlayPause, true
	}
	switch normalized {
	case PlaybackControlActionPlay, PlaybackControlActionPause, PlaybackControlActionTogglePlayPause:
		return normalized, true
	default:
		return "", false
	}
}

// PlaybackControlFailureReason 定义播放控制失败的结构化原因码。
type PlaybackControlFailureReason string

const (
	PlaybackControlFailureNoActivePlayer PlaybackControlFailureReason = "no_active_player"
	PlaybackControlFailureNotRunning     PlaybackControlFailureReason = "not_running"
	PlaybackControlFailureFocusMismatch  PlaybackControlFailureReason = "focus_mismatch"
	PlaybackControlFailureUnsupported    PlaybackControlFailureReason = "unsupported"
	PlaybackControlFailureExecution      PlaybackControlFailureReason = "execution_failed"
)

// PendingAlbumGroupFilter 定义待归因专辑分组过滤条件。
type PendingAlbumGroupFilter string

const (
	PendingAlbumGroupFilterAll       PendingAlbumGroupFilter = "all"
	PendingAlbumGroupFilterUncreated PendingAlbumGroupFilter = "uncreated"
	PendingAlbumGroupFilterCreated   PendingAlbumGroupFilter = "created"
)

// ParsePendingAlbumGroupFilter 将外部过滤参数归一化为合法过滤枚举，未知值回退为 all。
func ParsePendingAlbumGroupFilter(value string) PendingAlbumGroupFilter {
	switch PendingAlbumGroupFilter(strings.ToLower(strings.TrimSpace(value))) {
	case PendingAlbumGroupFilterUncreated:
		return PendingAlbumGroupFilterUncreated
	case PendingAlbumGroupFilterCreated:
		return PendingAlbumGroupFilterCreated
	default:
		return PendingAlbumGroupFilterAll
	}
}

// PendingAlbumGroupSort 定义待归因专辑分组排序方式。
type PendingAlbumGroupSort string

const (
	PendingAlbumGroupSortPriority   PendingAlbumGroupSort = "priority"
	PendingAlbumGroupSortLatestPlay PendingAlbumGroupSort = "latest_play"
	PendingAlbumGroupSortPlayCount  PendingAlbumGroupSort = "play_count"
	PendingAlbumGroupSortTrackCount PendingAlbumGroupSort = "track_count"
)

// ParsePendingAlbumGroupSort 将外部排序参数归一化为合法排序枚举，未知值回退为 priority。
func ParsePendingAlbumGroupSort(value string) PendingAlbumGroupSort {
	switch PendingAlbumGroupSort(strings.ToLower(strings.TrimSpace(value))) {
	case PendingAlbumGroupSortLatestPlay:
		return PendingAlbumGroupSortLatestPlay
	case PendingAlbumGroupSortPlayCount:
		return PendingAlbumGroupSortPlayCount
	case PendingAlbumGroupSortTrackCount:
		return PendingAlbumGroupSortTrackCount
	default:
		return PendingAlbumGroupSortPriority
	}
}

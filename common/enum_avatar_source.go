package common

import "strings"

// ArtistAvatarSource 表示艺术家头像来源枚举，统一用于配置路由、溯源记录与前端展示。
type ArtistAvatarSource string

const (
	ArtistAvatarSourceFanartTV ArtistAvatarSource = "fanarttv"
	ArtistAvatarSourceDeezer   ArtistAvatarSource = "deezer"
	ArtistAvatarSourceLastfm   ArtistAvatarSource = "lastfm"
	ArtistAvatarSourceManual   ArtistAvatarSource = "manual"
)

// ParseArtistAvatarSource 归一化解析头像来源字符串。
func ParseArtistAvatarSource(raw string) ArtistAvatarSource {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(ArtistAvatarSourceFanartTV), "fanart.tv", "fanart":
		return ArtistAvatarSourceFanartTV
	case string(ArtistAvatarSourceDeezer):
		return ArtistAvatarSourceDeezer
	case string(ArtistAvatarSourceLastfm), "last.fm":
		return ArtistAvatarSourceLastfm
	case string(ArtistAvatarSourceManual):
		return ArtistAvatarSourceManual
	default:
		return ArtistAvatarSource(strings.ToLower(strings.TrimSpace(raw)))
	}
}

// IsValid 判断来源是否为已支持的外部自动获取实现。
func (s ArtistAvatarSource) IsAutoProvider() bool {
	switch s {
	case ArtistAvatarSourceFanartTV, ArtistAvatarSourceDeezer, ArtistAvatarSourceLastfm:
		return true
	default:
		return false
	}
}

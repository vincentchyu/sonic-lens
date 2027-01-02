package common

import (
	"strings"
	"sync/atomic"
)

// AlbumAliasResolution 承载命中的专辑别名解析结果。
type AlbumAliasResolution struct {
	AlbumID        int64
	CanonicalTitle string
}

// AlbumAliasResolver 由上层缓存注入，用于零 DB 开销解析 (normalizedArtist, normalizedAliasTitle) -> 权威专辑。
type AlbumAliasResolver func(normalizedArtistKey, normalizedAliasTitle string) (AlbumAliasResolution, bool)

var albumAliasResolver atomic.Pointer[AlbumAliasResolver]

// RegisterAlbumAliasResolver 注册全局专辑别名缓存解析钩子；传入 nil 可清空（用于测试）。
func RegisterAlbumAliasResolver(fn AlbumAliasResolver) {
	if fn == nil {
		albumAliasResolver.Store(nil)
		return
	}
	albumAliasResolver.Store(&fn)
}

// NormalizeAlbumAliasTitleKey 生成专辑别名归一化键（剥离发行类型后缀、全半角括号与括号前空格规整、繁简归一并转小写）。
func NormalizeAlbumAliasTitleKey(raw string) string {
	meta := ParseAlbumTitleMetadata(strings.TrimSpace(raw))
	title := strings.TrimSpace(meta.NormalizedDisplayTitle)
	if title == "" {
		title = strings.TrimSpace(raw)
	}
	normalized := strings.ToLower(ConversionSimplifiedFx(title))
	normalized = strings.ReplaceAll(normalized, "（", "(")
	normalized = strings.ReplaceAll(normalized, "）", ")")
	normalized = strings.ReplaceAll(normalized, " (", "(")
	normalized = strings.Join(strings.Fields(normalized), " ")
	return normalized
}

// ResolveAlbumAlias 按已确认的专辑别名缓存解析目标权威专辑；未命中或未注入缓存时返回 false。
func ResolveAlbumAlias(artist, rawAlbum string) (AlbumAliasResolution, bool) {
	resolverPtr := albumAliasResolver.Load()
	if resolverPtr == nil || *resolverPtr == nil {
		return AlbumAliasResolution{}, false
	}
	artistKey := strings.ToLower(ConversionSimplifiedFx(strings.TrimSpace(artist)))
	titleKey := NormalizeAlbumAliasTitleKey(rawAlbum)
	if artistKey == "" || titleKey == "" {
		return AlbumAliasResolution{}, false
	}
	return (*resolverPtr)(artistKey, titleKey)
}

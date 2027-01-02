package common

import "strings"

// ArtistBioSource 表示艺术家简介来源枚举，统一用于多源拉取、溯源记录与多端展示。
type ArtistBioSource string

const (
	ArtistBioSourceWikipediaZH ArtistBioSource = "wikipedia_zh"
	ArtistBioSourceWikipediaEN ArtistBioSource = "wikipedia_en"
	ArtistBioSourceTheAudioDB  ArtistBioSource = "theaudiodb"
	ArtistBioSourceManual      ArtistBioSource = "manual"
)

// ParseArtistBioSource 归一化解析简介来源字符串。
func ParseArtistBioSource(raw string) ArtistBioSource {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(ArtistBioSourceWikipediaZH), "zh.wikipedia", "wiki_zh":
		return ArtistBioSourceWikipediaZH
	case string(ArtistBioSourceWikipediaEN), "en.wikipedia", "wiki_en":
		return ArtistBioSourceWikipediaEN
	case string(ArtistBioSourceTheAudioDB), "audiodb", "tadb":
		return ArtistBioSourceTheAudioDB
	case string(ArtistBioSourceManual):
		return ArtistBioSourceManual
	default:
		return ArtistBioSource(strings.ToLower(strings.TrimSpace(raw)))
	}
}

package common

import (
	"context"
	"errors"
	"strings"
	"unicode"

	"github.com/mitchellh/mapstructure"
)

func Decode(input any, output any) error {
	decoder, err := mapstructure.NewDecoder(
		&mapstructure.DecoderConfig{
			ZeroFields: true,
			TagName:    "json",
			Result:     output,
		},
	)
	if err != nil {
		return err
	}

	return decoder.Decode(input)
}

// ValidateTrackInfo validates the artist, album, and track names
// Returns an error if any of them are empty or contain only whitespace
func ValidateTrackInfo(ctx context.Context, artist, album, track string) error {
	// Trim whitespace from all fields
	artist = strings.TrimSpace(artist)
	album = strings.TrimSpace(album)
	track = strings.TrimSpace(track)

	// Check if any field is empty after trimming
	if artist == "" {
		return errors.New("艺术家名称不能为空")
	}
	if album == "" {
		return errors.New("专辑名称不能为空")
	}
	if track == "" {
		return errors.New("歌曲名称不能为空")
	}

	return nil
}

// 去掉末尾“乐”字
func NormalizeChineseGenre(genre string) string {
	if strings.HasSuffix(genre, "音乐") {
		return genre
	}
	if trimmed, ok := strings.CutSuffix(genre, "乐"); ok {
		return trimmed
	}
	return genre
}

// trackCustomFitMap 精确曲目名称自定义适配映射表（以 Apple Music 主力流水与库内权威命名对齐为基准）。
var trackCustomFitMap = map[string]string{
	// The Wall
	"Another Brick In the Wall, Pt. 1": "Another Brick in the Wall, Part 1",
	"Another Brick In the Wall, Pt. 2": "Another Brick in the Wall, Part 2",
	"Another Brick In the Wall, Pt. 3": "Another Brick in the Wall, Part 3",
	// Amused to Death
	"What God Wants, Pt. I":     "What God Wants, Part I",
	"What God Wants, Pt. II":    "What God Wants, Part II",
	"What God Wants, Pt. III":   "What God Wants, Part III",
	"Late Home Tonight, Pt. I":  "Late Home Tonight, Part I",
	"Late Home Tonight, Pt. II": "Late Home Tonight, Part II",
	"Perfect Sense, Pt. I":      "Perfect Sense, Part I",
	"Perfect Sense, Pt. II":     "Perfect Sense, Part II",
	// Diwan of Beauty and Odd
	"Al-Akhtal Rhapsody, Pt. I":   "Al-Akhtal Rhapsody, Part I",
	"Al-Akhtal Rhapsody, Pt. II":  "Al-Akhtal Rhapsody, Part II",
	"Al-Akhtal Rhapsody, Pt. III": "Al-Akhtal Rhapsody, Part III",
	// 孤独的人是可耻的
	"蚂蚁 蚂蚁": "蚂蚁蚂蚁",
	// 90125
	"Leave It (A Capella Version)": `Leave It ("a cappella" version)`,
	"Leave It (Single Remix)":      "Leave It (single remix)",
	// Wish You Were Here
	"Shine On You Crazy Diamond, Parts I–V":   "Shine On You Crazy Diamond, Pts. 1-5",
	"Shine On You Crazy Diamond, Parts VI–IX": "Shine On You Crazy Diamond, Pts. 6-9",
}

// genreCustomFitMap 流派自定义适配映射表。
var genreCustomFitMap = map[string]string{
	"Rock & Roll":        "Rock",
	"韩国流行乐":              "韩语流行乐",
	"中國搖滾":               "华语摇滚",
	"Singer/Songwriter":  "Singer-Songwriter",
	"R&B/Soul":           "R&B-Soul",
	"Folk-Rock":          "Folk Rock",
	"Rock Music":         "Rock",
	"Rock Musical":       "Rock",
	"R&B/骚灵乐":            "R&B-Soul",
	"Prog-Rock/Art Rock": "Progressive Rock-Art Rock",
	"迷幻":                 "迷幻音乐",
}

// artistCustomFitMap 艺术家自定义适配映射表。
var artistCustomFitMap = map[string]string{
	"Omnipotent Youth Society": "万能青年旅店",
	"萬能青年旅店":                   "万能青年旅店",
	"腰乐队":                      "腰",
	"腰樂隊":                      "腰",
	"诺拉·琼斯":                    "Norah Jones",
	"諾拉·瓊斯":                    "Norah Jones",
	"重塑雕像的权利":                  "Re-TROS",
}

// applyCustomFit 按给定映射表执行精确自定义适配，未命中时原样返回。
func applyCustomFit(value string, mapping map[string]string) string {
	if fitted, ok := mapping[value]; ok {
		return fitted
	}
	return value
}

// GenreCustomFit 自定义适配
func GenreCustomFit(genre string) string {
	return applyCustomFit(genre, genreCustomFitMap)
}

// ArtistCustomFit 艺术家自定义适配
func ArtistCustomFit(artist string) string {
	return applyCustomFit(artist, artistCustomFitMap)
}

// TrackCustomFit 歌曲自定义适配，仅针对已确认存在跨源命名差异的曲目做精确映射。
func TrackCustomFit(name string) string {
	return applyCustomFit(name, trackCustomFitMap)
}

// CompilationAlbumArtist 是跨播放器与 MusicBrainz 对齐的标准合辑专辑艺术家标识。
const CompilationAlbumArtist = "Various Artists"

// IsCompilationAlbumArtist 判断专辑艺术家字符串是否属于合辑/群星别名。
func IsCompilationAlbumArtist(value string) bool {
	normalized := strings.ToLower(ConversionSimplifiedFx(strings.TrimSpace(value)))
	switch normalized {
	case "various artists", "various", "群星", "群星 (various artists)", "群星(various artists)", "v.a.", "va":
		return true
	default:
		return false
	}
}

// NormalizeAlbumArtist 统一清洗专辑艺术家，并将常见合辑别名归一为 Various Artists。
func NormalizeAlbumArtist(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}
	if IsCompilationAlbumArtist(trimmed) {
		return CompilationAlbumArtist
	}
	return ConversionSimplifiedFx(ArtistCustomFit(trimmed))
}

func UnityFixAll(str string) string {
	// 1  符号统一
	str = UnityPunctuationMarksFix(str)
	// 2 feat统一
	str = UnityFeatFix(str)
	return str
}

var punctuationReplacer = strings.NewReplacer(
	"\\'", "'",
	"’", "'",
	"‘", "'",
	"“", "\"",
	"”", "\"",
	"，", ",",
	"（", "(",
	"）", ")",
)

// UnityPunctuationMarksFix 替换字符串函数
// ’ => '
// ，=> ,
// （=> (
// ）=> )
// 替换为英文引号
func UnityPunctuationMarksFix(target string) string {
	return punctuationReplacer.Replace(target)
}

// NormalizeForIdentity 提供一种极其松散的归一化结果，用于在身份比对时忽略大小写、空格、引号及常见干扰符。
func NormalizeForIdentity(str string) string {
	str = UnityFixAll(str)
	str = strings.ToLower(str)
	// 移除引号
	str = strings.ReplaceAll(str, "\"", "")
	str = strings.ReplaceAll(str, "'", "")
	// 移除常见干扰标点
	str = strings.NewReplacer(
		"(", " ", ")", " ",
		"[", " ", "]", " ",
		"{", " ", "}", " ",
		".", " ", ",", " ",
		"-", " ", "_", " ",
	).Replace(str)

	// 合并连续空格并 trim
	fields := strings.Fields(str)
	return strings.Join(fields, " ")
}

//	UnityFeatFix
//
// Hikky Burr (feat. Bill Cosby) => Hikky Burr (feat. Bill Cosby)
// 太阳 (feat. Jukka Ahonen) => 太阳 (feat. Jukka Ahonen)
// 太阳(feat.Jukka Ahonen) => 太阳 (feat. Jukka Ahonen)
func UnityFeatFix(title string) string {
	lower := strings.ToLower(title)

	featIdx := strings.Index(lower, "feat")
	if featIdx == -1 {
		return title
	}

	startIdx := strings.LastIndex(title[:featIdx], "(")
	if startIdx == -1 {
		return title
	}

	prefix := title[startIdx+1 : featIdx]
	if strings.TrimSpace(prefix) != "" {
		return title
	}

	endIdx := strings.Index(title[featIdx:], ")")
	if endIdx == -1 {
		return title
	}
	endIdx += featIdx

	content := title[featIdx+4 : endIdx]
	afterFeat := strings.TrimLeft(content, ". ")

	baseTitle := strings.TrimSpace(title[:startIdx])
	remainder := title[endIdx+1:]

	return baseTitle + " (feat. " + afterFeat + ")" + remainder
}

// CapitalizeWords 将字符串按空格分割，并将每个单词的首字母转为大写，其余部分转为小写。
// 例如: "indie pop" -> "Indie Pop", "ALTERNATIVE" -> "Alternative"
func CapitalizeWords(s string) string {
	if s == "" {
		return ""
	}
	words := strings.Fields(s)
	for i, word := range words {
		if len(word) > 0 {
			runes := []rune(strings.ToLower(word))
			runes[0] = unicode.ToUpper(runes[0])
			words[i] = string(runes)
		}
	}
	return strings.Join(words, " ")
}

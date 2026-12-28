package common

import (
	"context"
	"errors"
	"maps"
	"strings"
	"sync/atomic"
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

// trackCustomFitMap 精确曲目名称自定义适配映射表，仅保留无法通过语义归一化自动消化的非规则拼写特例。
var trackCustomFitMap = map[string]string{
	// 孤独的人是可耻的（字面空格差异）
	"蚂蚁 蚂蚁": "蚂蚁蚂蚁",
	// 90125（源端拼写少一个 p：Capella vs cappella）
	"Leave It (A Capella Version)": `Leave It ("a cappella" version)`,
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
	"Omnipotent Youth Society":          "万能青年旅店",
	"萬能青年旅店":                            "万能青年旅店",
	"腰乐队":                               "腰",
	"腰樂隊":                               "腰",
	"诺拉·琼斯":                             "Norah Jones",
	"諾拉·瓊斯":                             "Norah Jones",
	"重塑雕像的权利":                           "Re-TROS",
	"艾芙琳·布荷许":                           "Évelyne Brochu",
	"艾芙琳·布荷許":                           "Évelyne Brochu",
	"David Gilmour with Romany Gilmour": "David Gilmour & Romany Gilmour",
}

var albumArtistCustomFitMap = map[string]string{
	"David Gilmour with Romany Gilmour": "David Gilmour",
	"David Gilmour & Romany Gilmour":    "David Gilmour",
	"Omnipotent Youth Society":          "万能青年旅店",
	"萬能青年旅店":                            "万能青年旅店",
	"腰乐队":                               "腰",
	"腰樂隊":                               "腰",
	"诺拉·琼斯":                             "Norah Jones",
	"諾拉·瓊斯":                             "Norah Jones",
	"艾芙琳·布荷许":                           "Évelyne Brochu",
	"艾芙琳·布荷許":                           "Évelyne Brochu",
	"重塑雕像的权利":                           "Re-TROS",
}

// applyCustomFit 按给定映射表执行精确自定义适配，未命中时原样返回。
func applyCustomFit(value string, mapping map[string]string) string {
	if fitted, ok := mapping[value]; ok {
		return fitted
	}
	return value
}

// ArtistAliasResolver 定义外部注入的艺术家别名解析钩子，避免 common 反向依赖缓存层。
type ArtistAliasResolver func(normalizedKey string, isAlbumArtist bool) (string, bool)

var artistAliasResolver atomic.Pointer[ArtistAliasResolver]

// RegisterArtistAliasResolver 注册全局艺术家别名缓存解析钩子；传入 nil 可清空（用于测试）。
func RegisterArtistAliasResolver(fn ArtistAliasResolver) {
	if fn == nil {
		artistAliasResolver.Store(nil)
		return
	}
	artistAliasResolver.Store(&fn)
}

// ExportBuiltInArtistSeeds 返回内置艺术家与专辑艺术家映射表副本，供缓存初始化幂等落库种子。
func ExportBuiltInArtistSeeds() (map[string]string, map[string]string) {
	return maps.Clone(artistCustomFitMap), maps.Clone(albumArtistCustomFitMap)
}

// applySimplifiedAwareCustomFit 优先走外部注入的热更新别名缓存，未命中再回退内置静态映射表。
// 先按原文查表，未命中则执行简繁归一后二次查表，避免 Apple Music 等来源返回繁体中文时无法命中简体映射键；
// 一旦命中映射规则，直接返回目标规范名（不再二次转简体），以完整保留日文汉字/法语重音等权威写法（如 平井堅、坂本龍一）。
func applySimplifiedAwareCustomFit(trimmed string, mapping map[string]string, isAlbumArtist bool) string {
	simplified := ConversionSimplifiedFx(trimmed)
	if resolverPtr := artistAliasResolver.Load(); resolverPtr != nil && *resolverPtr != nil {
		if fitted, ok := (*resolverPtr)(strings.ToLower(simplified), isAlbumArtist); ok {
			return strings.TrimSpace(fitted)
		}
	}
	if fitted, ok := mapping[trimmed]; ok {
		return strings.TrimSpace(fitted)
	}
	if fitted, ok := mapping[simplified]; ok {
		return strings.TrimSpace(fitted)
	}
	return simplified
}

// GenreCustomFit 自定义适配
func GenreCustomFit(genre string) string {
	return applyCustomFit(genre, genreCustomFitMap)
}

// ArtistCustomFit 艺术家自定义适配
func ArtistCustomFit(artist string) string {
	return applyCustomFit(artist, artistCustomFitMap)
}

// AlbumArtistCustomFit 专辑艺术家自定义适配
func AlbumArtistCustomFit(artist string) string {
	return applyCustomFit(artist, albumArtistCustomFitMap)
}

// NormalizeArtist 统一清洗艺术家名称，兼容繁简异体命中自定义映射表。
func NormalizeArtist(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}
	return applySimplifiedAwareCustomFit(trimmed, artistCustomFitMap, false)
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
	return applySimplifiedAwareCustomFit(trimmed, albumArtistCustomFitMap, true)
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

var identityPunctuationReplacer = strings.NewReplacer(
	"(", " ", ")", " ",
	"[", " ", "]", " ",
	"{", " ", "}", " ",
	".", " ", "…", " ", ",", " ",
	"-", " ", "‐", " ", "‑", " ", "–", " ", "—", " ",
	"_", " ", ":", " ", "/", " ",
	"&", " and ",
)

var romanOrdinalMap = map[string]string{
	"i":     "1",
	"ii":    "2",
	"iii":   "3",
	"iv":    "4",
	"v":     "5",
	"vi":    "6",
	"vii":   "7",
	"viii":  "8",
	"ix":    "9",
	"x":     "10",
	"xi":    "11",
	"xii":   "12",
	"xiii":  "13",
	"xiv":   "14",
	"xv":    "15",
	"xvi":   "16",
	"xvii":  "17",
	"xviii": "18",
	"xix":   "19",
	"xx":    "20",
}

// romanToArabic 仅在编号上下文中将小写罗马数字（1~20）转为阿拉伯数字。
func romanToArabic(token string) (string, bool) {
	arabic, ok := romanOrdinalMap[token]
	return arabic, ok
}

// isDigits 判断字符串是否全部由 ASCII 数字组成。
func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// NormalizeForIdentity 提供用于身份比对的语义归一化结果。
// 除了忽略大小写、空格、引号与常见干扰标点外，还会归约分部词（Pt./Pts./Part/Parts）、
// 卷号词（Vol./Vols./Volume）及其紧随的罗马/阿拉伯数字编号，以及 "&"/"and"。
func NormalizeForIdentity(str string) string {
	str = UnityFixAll(str)
	str = strings.ToLower(str)
	// 移除引号
	str = strings.ReplaceAll(str, "\"", "")
	str = strings.ReplaceAll(str, "'", "")
	// 移除常见干扰标点并归一化连接符
	str = identityPunctuationReplacer.Replace(str)

	tokens := strings.Fields(str)
	expectOrdinal := false
	for i, token := range tokens {
		switch token {
		case "pt", "pts", "part", "parts":
			tokens[i] = "part"
			expectOrdinal = true
		case "vol", "vols", "volume":
			tokens[i] = "volume"
			expectOrdinal = true
		default:
			if !expectOrdinal {
				continue
			}
			if arabic, ok := romanToArabic(token); ok {
				tokens[i] = arabic
				continue
			}
			if isDigits(token) || token == "and" || token == "to" {
				continue
			}
			expectOrdinal = false
		}
	}

	return strings.Join(tokens, " ")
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

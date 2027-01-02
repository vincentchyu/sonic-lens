package common

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidateTrackInfo(t *testing.T) {
	ctx := context.Background()

	// 测试有效的参数
	err := ValidateTrackInfo(ctx, "Artist Name", "Album Title", "Track Name")
	assert.NoError(t, err)

	// 测试空的艺术家名称
	err = ValidateTrackInfo(ctx, "", "Album Title", "Track Name")
	assert.Error(t, err)
	assert.Equal(t, "艺术家名称不能为空", err.Error())

	// 测试空的专辑名称
	err = ValidateTrackInfo(ctx, "Artist Name", "", "Track Name")
	assert.Error(t, err)
	assert.Equal(t, "专辑名称不能为空", err.Error())

	// 测试空的曲目名称
	err = ValidateTrackInfo(ctx, "Artist Name", "Album Title", "")
	assert.Error(t, err)
	assert.Equal(t, "歌曲名称不能为空", err.Error())

	// 测试只包含空格的艺术家名称
	err = ValidateTrackInfo(ctx, "   ", "Album Title", "Track Name")
	assert.Error(t, err)
	assert.Equal(t, "艺术家名称不能为空", err.Error())

	// 测试只包含空格的专辑名称
	err = ValidateTrackInfo(ctx, "Artist Name", "   ", "Track Name")
	assert.Error(t, err)
	assert.Equal(t, "专辑名称不能为空", err.Error())

	// 测试只包含空格的曲目名称
	err = ValidateTrackInfo(ctx, "Artist Name", "Album Title", "   ")
	assert.Error(t, err)
	assert.Equal(t, "歌曲名称不能为空", err.Error())
}

func TestUnityFeatFix(t *testing.T) {
	testCases := []string{
		"Hikky Burr (feat. Bill Cosby)",
		"太阳 (feat. Jukka Ahonen)",
		"太阳(feat.Jukka Ahonen)",
		"Somethin' (Feat. Anyone)",
		"Let it be (defeating)",
		"No feat here",
		"Song (Original Mix) (feat. Artist)",
		"万能青年旅店",
	}

	for _, tc := range testCases {
		fmt.Printf("'%s' -> '%s'\n", tc, UnityFeatFix(tc))
	}
}

func TestUnityPunctuationMarksFix(t *testing.T) {
	assert.Equal(t, "我讲给你一个笑话(南京场)", UnityPunctuationMarksFix("我讲给你一个笑话（南京场）"))
	assert.Equal(t, "rock'n'roll", UnityPunctuationMarksFix("rock’n’roll"))
	assert.Equal(t, "a,b", UnityPunctuationMarksFix("a，b"))
}

func TestCapitalizeWords(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"indie pop", "Indie Pop"},
		{"ALTERNATIVE", "Alternative"},
		{"chinese rock", "Chinese Rock"},
		{"  extra  spaces  ", "Extra Spaces"},
		{"", ""},
		{"pop", "Pop"},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.expected, CapitalizeWords(tt.input))
	}
}

func TestNormalizeAlbumArtistAndCompilation(t *testing.T) {
	RegisterArtistAliasResolver(
		func(normalizedKey string, isAlbumArtist bool) (string, bool) {
			switch normalizedKey {
			case "万能青年旅店":
				return "万能青年旅店", true
			case "艾芙琳·布荷许":
				return "Évelyne Brochu", true
			}
			return "", false
		},
	)
	t.Cleanup(func() { RegisterArtistAliasResolver(nil) })

	assert.True(t, IsCompilationAlbumArtist("群星"))
	assert.True(t, IsCompilationAlbumArtist("Various Artists"))
	assert.True(t, IsCompilationAlbumArtist("  v.a. "))
	assert.True(t, IsCompilationAlbumArtist("VA"))
	assert.False(t, IsCompilationAlbumArtist("Low Roar"))

	assert.Equal(t, CompilationAlbumArtist, NormalizeAlbumArtist("群星"))
	assert.Equal(t, CompilationAlbumArtist, NormalizeAlbumArtist("various artists"))
	assert.Equal(t, CompilationAlbumArtist, NormalizeAlbumArtist("群星 (Various Artists)"))
	assert.Equal(t, "万能青年旅店", NormalizeAlbumArtist(" 萬能青年旅店 "))
	assert.Equal(t, "Évelyne Brochu", NormalizeAlbumArtist("艾芙琳·布荷許"))
	assert.Equal(t, "", NormalizeAlbumArtist("   "))
}

func TestNormalizeArtist(t *testing.T) {
	RegisterArtistAliasResolver(
		func(normalizedKey string, isAlbumArtist bool) (string, bool) {
			switch normalizedKey {
			case "艾芙琳·布荷许":
				return "Évelyne Brochu", true
			case "重塑雕像的权利":
				return "Re-TROS", true
			case "omnipotent youth society":
				return "万能青年旅店", true
			}
			return "", false
		},
	)
	t.Cleanup(func() { RegisterArtistAliasResolver(nil) })

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{name: "繁体输入命中简体键_艾芙琳", input: "艾芙琳·布荷許", expected: "Évelyne Brochu"},
		{name: "繁体输入命中简体键_重塑雕像的权利", input: "重塑雕像的權利", expected: "Re-TROS"},
		{name: "含空白繁体输入", input: " 艾芙琳·布荷許 ", expected: "Évelyne Brochu"},
		{name: "简体键直接命中", input: "艾芙琳·布荷许", expected: "Évelyne Brochu"},
		{name: "英文别名映射", input: "Omnipotent Youth Society", expected: "万能青年旅店"},
		{name: "普通艺术家与重音字符原样保留", input: "Évelyne Brochu", expected: "Évelyne Brochu"},
		{name: "空字符串", input: "   ", expected: ""},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				assert.Equal(t, tt.expected, NormalizeArtist(tt.input))
			},
		)
	}
}

func TestConversionSimplifiedFxPreservesJapaneseKanaStrings(t *testing.T) {
	// 含日文假名的标题严禁用中文 OpenCC t2s 篡改日文汉字
	assert.Equal(t, "君の鼓動は君にしか鳴らせない", ConversionSimplifiedFx("君の鼓動は君にしか鳴らせない"))
	assert.Equal(t, "驚異の凡才", ConversionSimplifiedFx("驚異の凡才"))
	assert.Equal(t, "グロテスク (feat. 安室奈美恵)", ConversionSimplifiedFx("グロテスク (feat. 安室奈美恵)"))

	// 纯中文繁体仍正常转简体
	assert.Equal(t, "万能青年旅店", ConversionSimplifiedFx("萬能青年旅店"))
	assert.Equal(t, "发如雪", ConversionSimplifiedFx("髮如雪"))
}

func TestTrackCustomFit(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		// 仅保留非规则拼写特例
		{name: "蚂蚁 蚂蚁对齐库内", input: "蚂蚁 蚂蚁", expected: "蚂蚁蚂蚁"},
		{name: "蚂蚁蚂蚁保持原样", input: "蚂蚁蚂蚁", expected: "蚂蚁蚂蚁"},
		{
			name: "Leave It A Capella", input: "Leave It (A Capella Version)",
			expected: `Leave It ("a cappella" version)`,
		},
		// 已交由 NormalizeForIdentity 消化的跨源差异不再改写展示名
		{
			name: "The Wall Pt. 1 原样保留", input: "Another Brick In the Wall, Pt. 1",
			expected: "Another Brick In the Wall, Pt. 1",
		},
		{
			name: "Late Home Tonight Pt. I 原样保留", input: "Late Home Tonight, Pt. I",
			expected: "Late Home Tonight, Pt. I",
		},
		{
			name: "Shine On I-V 原样保留", input: "Shine On You Crazy Diamond, Parts I–V",
			expected: "Shine On You Crazy Diamond, Parts I–V",
		},
		{name: "Leave It Single Remix 原样保留", input: "Leave It (Single Remix)", expected: "Leave It (Single Remix)"},
		// 原生就是 Pt. 的曲目保持原样
		{name: "BALTHVS Pt. 1", input: "Sun Colored Eyes, Pt. 1", expected: "Sun Colored Eyes, Pt. 1"},
		{name: "L'Eclair Pt. 2", input: "Taishi Koto, Pt. 2", expected: "Taishi Koto, Pt. 2"},
		{name: "Squarepusher Pt. 13", input: "Male Pill, Pt. 13", expected: "Male Pill, Pt. 13"},
		{name: "普通曲目", input: "Time", expected: "Time"},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				assert.Equal(t, tt.expected, TrackCustomFit(tt.input))
			},
		)
	}
}

func TestNormalizeForIdentity(t *testing.T) {
	equalPairs := []struct {
		name string
		a    string
		b    string
	}{
		{
			name: "Late Home Tonight Pt. I vs Part I",
			a:    "Late Home Tonight, Pt. I",
			b:    "Late Home Tonight, Part I",
		},
		{
			name: "Late Home Tonight Pt. I vs Part 1",
			a:    "Late Home Tonight, Pt. I",
			b:    "Late Home Tonight, Part 1",
		},
		{
			name: "Another Brick Pt. 1 vs Part 1 大小写",
			a:    "Another Brick In the Wall, Pt. 1",
			b:    "Another Brick in the Wall, Part 1",
		},
		{
			name: "What God Wants Pt. III vs Part III",
			a:    "What God Wants, Pt. III",
			b:    "What God Wants, Part III",
		},
		{
			name: "Al-Akhtal Rhapsody Pt. II vs Part II",
			a:    "Al-Akhtal Rhapsody, Pt. II",
			b:    "Al-Akhtal Rhapsody, Part II",
		},
		{
			name: "Shine On Parts I–V vs Pts. 1-5",
			a:    "Shine On You Crazy Diamond, Parts I–V",
			b:    "Shine On You Crazy Diamond, Pts. 1-5",
		},
		{
			name: "Shine On Parts I–V vs (Pts. 1-5)",
			a:    "Shine On You Crazy Diamond, Parts I–V",
			b:    "Shine On You Crazy Diamond (Pts. 1-5)",
		},
		{
			name: "Shine On Parts VI–IX vs Pts. 6-9",
			a:    "Shine On You Crazy Diamond, Parts VI–IX",
			b:    "Shine On You Crazy Diamond, Pts. 6-9",
		},
		{
			name: "Leave It Single Remix 大小写",
			a:    "Leave It (Single Remix)",
			b:    "Leave It (single remix)",
		},
		{
			name: "Funky Skull Pt. 1 & 2 vs Part I and II",
			a:    "Funky Skull (Pt. 1 & 2)",
			b:    "Funky Skull (Part I and II)",
		},
		{
			name: "Symphony Vol. II vs Volume 2",
			a:    "Symphony, Vol. II",
			b:    "Symphony Volume 2",
		},
		{
			name: "ASCII ellipsis vs Unicode ellipsis",
			a:    "Once in a Long, Long While...",
			b:    "Once in a Long, Long While…",
		},
	}

	for _, tc := range equalPairs {
		t.Run(
			tc.name, func(t *testing.T) {
				assert.Equal(t, NormalizeForIdentity(tc.a), NormalizeForIdentity(tc.b))
			},
		)
	}

	// 防误伤校验
	assert.Equal(t, "i want you", NormalizeForIdentity("I Want You"))
	assert.NotEqual(
		t, NormalizeForIdentity("Late Home Tonight, Part I"), NormalizeForIdentity("Late Home Tonight, Part II"),
	)
}

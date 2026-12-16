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
	assert.True(t, IsCompilationAlbumArtist("群星"))
	assert.True(t, IsCompilationAlbumArtist("Various Artists"))
	assert.True(t, IsCompilationAlbumArtist("  v.a. "))
	assert.True(t, IsCompilationAlbumArtist("VA"))
	assert.False(t, IsCompilationAlbumArtist("Low Roar"))

	assert.Equal(t, CompilationAlbumArtist, NormalizeAlbumArtist("群星"))
	assert.Equal(t, CompilationAlbumArtist, NormalizeAlbumArtist("various artists"))
	assert.Equal(t, CompilationAlbumArtist, NormalizeAlbumArtist("群星 (Various Artists)"))
	assert.Equal(t, "万能青年旅店", NormalizeAlbumArtist(" 萬能青年旅店 "))
	assert.Equal(t, "", NormalizeAlbumArtist("   "))
}

func TestTrackCustomFit(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		// 精确映射（含修复前会因先替换 Pt. 1 而漏掉小写的 In -> in）
		{name: "The Wall Pt. 1", input: "Another Brick In the Wall, Pt. 1", expected: "Another Brick in the Wall, Part 1"},
		{name: "The Wall Pt. 2", input: "Another Brick In the Wall, Pt. 2", expected: "Another Brick in the Wall, Part 2"},
		{name: "The Wall Pt. 3", input: "Another Brick In the Wall, Pt. 3", expected: "Another Brick in the Wall, Part 3"},
		{name: "What God Wants Pt. I", input: "What God Wants, Pt. I", expected: "What God Wants, Part I"},
		{name: "What God Wants Pt. II", input: "What God Wants, Pt. II", expected: "What God Wants, Part II"},
		{name: "What God Wants Pt. III", input: "What God Wants, Pt. III", expected: "What God Wants, Part III"},
		{name: "Late Home Tonight Pt. I", input: "Late Home Tonight, Pt. I", expected: "Late Home Tonight, Part I"},
		{name: "Late Home Tonight Pt. II", input: "Late Home Tonight, Pt. II", expected: "Late Home Tonight, Part II"},
		{name: "Perfect Sense Pt. I", input: "Perfect Sense, Pt. I", expected: "Perfect Sense, Part I"},
		{name: "Perfect Sense Pt. II", input: "Perfect Sense, Pt. II", expected: "Perfect Sense, Part II"},
		{name: "Al-Akhtal Rhapsody Pt. I", input: "Al-Akhtal Rhapsody, Pt. I", expected: "Al-Akhtal Rhapsody, Part I"},
		{name: "Al-Akhtal Rhapsody Pt. II", input: "Al-Akhtal Rhapsody, Pt. II", expected: "Al-Akhtal Rhapsody, Part II"},
		{name: "Al-Akhtal Rhapsody Pt. III", input: "Al-Akhtal Rhapsody, Pt. III", expected: "Al-Akhtal Rhapsody, Part III"},
		{name: "蚂蚁 蚂蚁对齐库内", input: "蚂蚁 蚂蚁", expected: "蚂蚁蚂蚁"},
		{name: "蚂蚁蚂蚁保持原样", input: "蚂蚁蚂蚁", expected: "蚂蚁蚂蚁"},
		{name: "Leave It A Capella", input: "Leave It (A Capella Version)", expected: `Leave It ("a cappella" version)`},
		{name: "Leave It Single Remix", input: "Leave It (Single Remix)", expected: "Leave It (single remix)"},
		{name: "Shine On I-V", input: "Shine On You Crazy Diamond, Parts I–V", expected: "Shine On You Crazy Diamond, Pts. 1-5"},
		{name: "Shine On VI-IX", input: "Shine On You Crazy Diamond, Parts VI–IX", expected: "Shine On You Crazy Diamond, Pts. 6-9"},
		// 原生就是 Pt. 的曲目保持原样，不误伤 Apple Music 主力流水
		{name: "BALTHVS Pt. 1", input: "Sun Colored Eyes, Pt. 1", expected: "Sun Colored Eyes, Pt. 1"},
		{name: "L'Eclair Pt. 2", input: "Taishi Koto, Pt. 2", expected: "Taishi Koto, Pt. 2"},
		{name: "Squarepusher Pt. 13", input: "Male Pill, Pt. 13", expected: "Male Pill, Pt. 13"},
		{name: "普通曲目", input: "Time", expected: "Time"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, TrackCustomFit(tt.input))
		})
	}
}

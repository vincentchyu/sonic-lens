package ai

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGetTrackInsightSchema(t *testing.T) {
	t.Parallel()

	schema := GetTrackInsightSchema()
	require.Equal(t, "object", schema["type"])

	properties, ok := schema["properties"].(map[string]any)
	require.True(t, ok)
	require.Contains(t, properties, "lyrics_translation")
	require.Contains(t, properties, "analysis_summary")
	require.Contains(t, properties, "analysis_by_section")
}

func TestGetAlbumInsightSchema(t *testing.T) {
	t.Parallel()

	schema := GetAlbumInsightSchema()
	require.Equal(t, "object", schema["type"])

	properties, ok := schema["properties"].(map[string]any)
	require.True(t, ok)
	require.Contains(t, properties, "analysis_summary")
	require.Contains(t, properties, "analysis_by_section")
	require.Contains(t, properties, "background_info")
	require.Contains(t, properties, "era_context")
}

func TestPrintTrackAndAlbumPrompts(t *testing.T) {
	// 1. 模拟单曲数据
	trackReq := TrackAnalysisRequest{
		Title:           "Hotel California",
		Artist:          "Eagles",
		Album:           "Hotel California",
		Lyrics:          "On a dark desert highway, cool wind in my hair...",
		LangSource:      "English",
		LangTarget:      "Chinese",
		FeedbackContext: "之前翻译的修辞不够优雅，请注意信雅达的表现。",
	}

	trackSystemPrompt := buildTrackInsightSystemPromptWithSchema(trackReq)
	trackUserPrompt := buildTrackInsightUserPrompt(trackReq)

	t.Log("==================== MOCK SINGLE TRACK SYSTEM PROMPT ====================")
	t.Log(trackSystemPrompt)
	t.Log("==================== MOCK SINGLE TRACK USER PROMPT ====================")
	t.Log(trackUserPrompt)

	// 2. 模拟专辑数据
	albumReq := AlbumAnalysisRequest{
		AlbumID:        12345,
		Artist:         "Eagles",
		Album:          "Hotel California",
		ReleaseDate:    "1976-12-08",
		Genre:          "Classic Rock",
		TrackCount:     9,
		AnalyzedTracks: 3,
		TrackContexts: []AlbumTrackContext{
			{
				TrackNumber:     1,
				Title:           "Hotel California",
				AnalysisSummary: "分析了意象与吉他独奏",
			},
			{
				TrackNumber:     2,
				Title:           "New Kid in Town",
				AnalysisSummary: "分析了名声带来的压力",
			},
			{
				TrackNumber:     3,
				Title:           "Life in the Fast Lane",
				AnalysisSummary: "分析了堕落与极速生活",
			},
		},
		FeedbackContext: "请在此次分析中特别突出 70 年代中产阶级美国梦的破灭这一哲学命题。",
	}

	albumSystemPrompt := buildAlbumInsightSystemPromptWithSchema(albumReq)
	albumUserPrompt := buildAlbumInsightUserPrompt(albumReq)

	t.Log("==================== MOCK ALBUM SYSTEM PROMPT ====================")
	t.Log(albumSystemPrompt)
	t.Log("==================== MOCK ALBUM USER PROMPT ====================")
	t.Log(albumUserPrompt)
}

func TestPrintMultiStepTrackPrompts(t *testing.T) {
	trackReq := TrackAnalysisRequest{
		Title:           "Hotel California",
		Artist:          "Eagles",
		Album:           "Hotel California",
		Lyrics:          "On a dark desert highway, cool wind in my hair...",
		LangSource:      "English",
		LangTarget:      "Chinese",
		FeedbackContext: "之前翻译的修辞不够优雅，请注意信雅达的表现。",
	}

	// Step 1
	sys1 := buildTrackInsightStep1SystemPrompt(trackReq)
	t.Log("==================== MOCK STEP 1 (Translation) SYSTEM PROMPT ====================")
	t.Log(sys1)

	// Step 2
	mockTranslation := "<original>On a dark desert highway</original>\n<translation>在黑暗的沙漠公路上</translation>"
	sys2 := buildTrackInsightStep2SystemPrompt(trackReq, mockTranslation)
	t.Log("==================== MOCK STEP 2 (Appreciate) SYSTEM PROMPT ====================")
	t.Log(sys2)

	// Step 3
	mockAppreciate := "<original>On a dark desert highway</original>\n<translation>在黑暗的沙漠公路上</translation>\n<explain>以公路隐喻人生旅途，奠定神秘冷冽的基调</explain>"
	sys3 := buildTrackInsightStep3SystemPrompt(trackReq, mockTranslation, mockAppreciate)
	t.Log("==================== MOCK STEP 3 (Summary/Deep) SYSTEM PROMPT ====================")
	t.Log(sys3)
}

func TestIsInstrumentalOrEmptyLyrics(t *testing.T) {
	tests := []struct {
		name     string
		lyrics   string
		expected bool
	}{
		{"空歌词", "", true},
		{"全空格歌词", "   \n\t  ", true},
		{"纯音乐标记1", "[Instrumental]", true},
		{"纯音乐标记2", "纯音乐，请欣赏", true},
		{"无歌词标记", "音乐暂无歌词", true},
		{"正常非中文歌词", "On a dark desert highway", false},
		{"正常中文歌词", "草莓 就在一瞬间 划过天际", false},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				req := TrackAnalysisRequest{Lyrics: tt.lyrics}
				got := IsInstrumentalOrEmptyLyrics(req)
				if got != tt.expected {
					t.Errorf("IsInstrumentalOrEmptyLyrics() = %v, expected %v", got, tt.expected)
				}
			},
		)
	}
}

func TestIsChineseLyricsBridge(t *testing.T) {
	t.Parallel()

	chineseLyrics := "[00:12.34]故事的小黄花\n[00:15.67]从出生那年就飘着"
	require.True(t, IsChineseLyrics(chineseLyrics))

	fmtResult := FormatChineseLyricsTranslation(chineseLyrics)
	require.Contains(t, fmtResult, "<original>故事的小黄花</original>")
	require.Contains(t, fmtResult, "<translation></translation>")

	englishLyrics := "On a dark desert highway"
	require.False(t, IsChineseLyrics(englishLyrics))
}

func TestTrackInsightPromptAlbumContextInjection(t *testing.T) {
	t.Parallel()

	baseReq := TrackAnalysisRequest{
		Title:      "Die in 1977",
		Artist:     "Re-TROS",
		Album:      "Cut Off!",
		Lyrics:     "Some english lyrics",
		LangSource: "en",
		LangTarget: "zh-CN",
	}

	require.NotContains(t, buildTrackInsightSystemPromptWithSchema(baseReq), "【所属专辑客观背景参考】")
	require.NotContains(
		t, buildTrackInsightStep3SystemPrompt(baseReq, "translated", "appreciate"), "【所属专辑客观背景参考】",
	)

	withCtxReq := baseReq
	withCtxReq.AlbumContext = &TrackAlbumContext{
		Source:      "neodb",
		AlbumID:     273,
		NeoDBUUID:   "5mPJQuIs9SO8eTMoerVX9q",
		AlbumTitle:  "CUT OFF！",
		ReleaseDate: "2005-11-25",
		Company:     "摩登天空",
		Tags:        []string{"后朋克", "中国摇滚"},
		Description: "重塑雕像的权利成立于2003年3月，2005年签约摩登天空BADHEAD并发行首张EP。",
	}

	// Step 1 与 Step 2 严禁注入专辑背景，避免干扰逐行直译与文本细读
	require.NotContains(t, buildTrackInsightStep1SystemPrompt(withCtxReq), "【所属专辑客观背景参考】")
	require.NotContains(t, buildTrackInsightStep2SystemPrompt(withCtxReq, "translated"), "【所属专辑客观背景参考】")

	// Step 3 与单步模式应正确注入所属专辑背景与防同质化约束
	step3Sys := buildTrackInsightStep3SystemPrompt(withCtxReq, "translated", "appreciate")
	singleNoSchema := buildTrackInsightSystemPromptWithoutSchema(withCtxReq)
	singleWithSchema := buildTrackInsightSystemPromptWithSchema(withCtxReq)

	for _, prompt := range []string{step3Sys, singleNoSchema, singleWithSchema} {
		require.Contains(t, prompt, "【所属专辑客观背景参考】")
		require.Contains(t, prompt, "2005-11-25")
		require.Contains(t, prompt, "摩登天空")
		require.Contains(t, prompt, "切勿写成整张专辑的综述")
	}
}

func TestFilterTrackFeedbackContextForStep(t *testing.T) {
	t.Parallel()

	distilled := `以下是由历史正负向评价提纯后的修订指令：
应保留的优点：
- 保持冷静克制的分析气质
需规避的问题与禁忌：
- 严禁混入无关外语词
分区定向修订：
- [musical_analysis] 仅写可确证的风格质感
- [background_info] 统一主唱姓名
- [literary_analysis] 聚焦宏观结构
- [summary] 仅作整体判断收束
- [translation_notes] 从汉语语域落差切入
- [appreciate_analysis] 避免硬凑精确句数`

	step1Filtered := filterTrackFeedbackContextForStep(distilled, []string{"lyrics_translation", "translation_notes"})
	require.Contains(t, step1Filtered, "应保留的优点：")
	require.Contains(t, step1Filtered, "分区定向修订：")
	require.Contains(t, step1Filtered, "[translation_notes]")
	require.NotContains(t, step1Filtered, "[musical_analysis]")
	require.NotContains(t, step1Filtered, "[background_info]")
	require.NotContains(t, step1Filtered, "[literary_analysis]")
	require.NotContains(t, step1Filtered, "[summary]")
	require.NotContains(t, step1Filtered, "[appreciate_analysis]")

	step2Filtered := filterTrackFeedbackContextForStep(distilled, []string{"appreciate_analysis"})
	require.Contains(t, step2Filtered, "分区定向修订：")
	require.Contains(t, step2Filtered, "[appreciate_analysis]")
	require.NotContains(t, step2Filtered, "[musical_analysis]")
	require.NotContains(t, step2Filtered, "[background_info]")
	require.NotContains(t, step2Filtered, "[literary_analysis]")
	require.NotContains(t, step2Filtered, "[summary]")
	require.NotContains(t, step2Filtered, "[translation_notes]")

	noAppSection := `应保留的优点：
- 保持冷静克制
分区定向修订：
- [musical_analysis] 仅写可确证的风格质感
- [background_info] 统一主唱姓名`
	step2NoHeader := filterTrackFeedbackContextForStep(noAppSection, []string{"appreciate_analysis"})
	require.Contains(t, step2NoHeader, "应保留的优点：")
	require.NotContains(t, step2NoHeader, "分区定向修订：")
	require.NotContains(t, step2NoHeader, "[musical_analysis]")

	directComment := "用户之前对历史分析提出过以下反馈：\n[负向反馈] 1：不要混入无关外语词"
	require.Equal(t, directComment, filterTrackFeedbackContextForStep(directComment, []string{"appreciate_analysis"}))
}

func TestTrackInsightPromptGuardrails(t *testing.T) {
	t.Parallel()

	req := TrackAnalysisRequest{
		Title:           "我爱你",
		Artist:          "腰",
		Album:           "相见恨晚",
		Lyrics:          "作词 : 刘涛\n昔有爱人今已去",
		LangSource:      "zh",
		LangTarget:      "zh-CN",
		FeedbackContext: "应保留的优点：\n- 保持锐利判断\n分区定向修订：\n- [musical_analysis] 仅写可确证信息",
	}

	step1Sys := buildTrackInsightStep1SystemPrompt(req)
	step2Sys := buildTrackInsightStep2SystemPrompt(
		req, "<original>昔有爱人今已去</original>\n<translation></translation>",
	)
	step3Sys := buildTrackInsightStep3SystemPrompt(req, "translated", "appreciate")
	singleSys := buildTrackInsightSystemPromptWithSchema(req)

	require.NotContains(t, step1Sys, "[musical_analysis]")
	require.Contains(t, step1Sys, "本步仅负责歌词原文整理与双语翻译")

	require.NotContains(t, step2Sys, "[musical_analysis]")
	require.Contains(t, step2Sys, "严守歌词细读边界")
	require.Contains(t, step2Sys, "跳过纯制作署名行")
	require.Contains(t, step2Sys, "禁止凭空精确计数")
	require.Contains(t, step2Sys, "隔空反驳")

	require.Contains(t, step3Sys, "[musical_analysis]")
	require.Contains(t, step3Sys, "无音频事实边界")
	require.Contains(t, step3Sys, "禁止跨节复读")
	require.Contains(t, step3Sys, "禁止凭空精确计数")
	require.Contains(t, step3Sys, "隔空反驳")
	require.NotContains(t, step3Sys, "不少于300字")

	require.Contains(t, singleSys, "无音频事实边界")
	require.Contains(t, singleSys, "禁止凭空精确计数")
	require.Contains(t, singleSys, "隔空反驳")
	require.NotContains(t, singleSys, "不少于300字")
	require.NotContains(t, singleSys, "表用户的的惆怅")
	require.NotContains(t, singleSys, "and 解读")

	step3Props := GetTrackInsightStep3Schema()["properties"].(map[string]any)["analysis_by_section"].(map[string]any)["properties"].(map[string]any)
	require.NotContains(t, step3Props["literary_analysis"].(map[string]any)["description"], "不少于300字")

	singleProps := GetTrackInsightSchema()["properties"].(map[string]any)["analysis_by_section"].(map[string]any)["properties"].(map[string]any)
	require.NotContains(t, singleProps["literary_analysis"].(map[string]any)["description"], "不少于300字")
}

package ai

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAlbumInsightPromptWithExternalContext(t *testing.T) {
	t.Parallel()

	baseReq := AlbumAnalysisRequest{
		AlbumID:        1,
		Artist:         "白象",
		Album:          "如意里",
		ReleaseDate:    "2020-01-13",
		Genre:          "rock",
		TrackCount:     7,
		AnalyzedTracks: 7,
		TrackContexts: []AlbumTrackContext{
			{TrackID: 10, TrackNumber: 1, DiscNumber: 1, Title: "路口左拐就是如意里", AnalysisSummary: "开篇确立空间坐标"},
		},
	}

	sysWithout := buildAlbumInsightSystemPromptWithSchema(baseReq)
	userWithout := buildAlbumInsightUserPrompt(baseReq)
	require.NotContains(t, sysWithout, "【外部中文资料与社区参考上下文说明】")
	require.NotContains(t, userWithout, `"external_context"`)

	withCtxReq := baseReq
	withCtxReq.ExternalContext = &AlbumExternalContext{
		Source:      "neodb",
		SourceUUID:  "7VVMknuzuiYJnk9bunjO4A",
		SourceURL:   "https://neodb.social/album/7VVMknuzuiYJnk9bunjO4A",
		Title:       "如意里",
		Company:     "兵马司唱片 Maybe Mars",
		ReleaseDate: "2020-01-13",
		Rating:      8.0,
		RatingCount: 23,
		Description: "南京白象乐队配乐朗诵专辑",
		Comments: []AlbumExternalComment{
			{Kind: "comment", Author: "earth", Rating: 10, FavouritesCount: 3, Content: "器乐极好，念白讲的故事也很好"},
		},
	}

	sysWith := buildAlbumInsightSystemPromptWithSchema(withCtxReq)
	sysNoSchemaWith := buildAlbumInsightSystemPromptWithoutSchema(withCtxReq)
	userWith := buildAlbumInsightUserPrompt(withCtxReq)

	require.Contains(t, sysWith, "【外部中文资料与社区参考上下文说明】")
	require.Contains(t, sysNoSchemaWith, "【外部中文资料与社区参考上下文说明】")
	require.Contains(t, userWith, `"external_context"`)

	withFeedbackReq := baseReq
	withFeedbackReq.FeedbackContext = "请保留对曲序推进的分析。"
	require.Contains(t, buildAlbumInsightSystemPromptWithSchema(withFeedbackReq), "隔空反驳")
	require.Contains(t, buildAlbumInsightSystemPromptWithoutSchema(withFeedbackReq), "隔空反驳")

	jsonStart := strings.Index(userWith, "{")
	require.NotEqual(t, -1, jsonStart)
	jsonEnd := strings.LastIndex(userWith, "}")
	require.Greater(t, jsonEnd, jsonStart)

	var decoded map[string]any
	require.NoError(t, json.Unmarshal([]byte(userWith[jsonStart:jsonEnd+1]), &decoded))
	_, hasExt := decoded["external_context"]
	require.True(t, hasExt)
}

func TestParseAlbumResultNormalizesAndValidates(t *testing.T) {
	t.Parallel()

	raw := `{
		"analysis_summary": "整专以冷静克制的叙事构建出时代截面。",
		"analysis_by_section": {
			"album_positioning": ["独立摇滚里程碑", "乐队首专"],
			"background_info": "内嵌背景",
			"era_context": "内嵌时代",
			"metadata": {"analyzed_tracks": 9}
		},
		"theme_and_narrative": "城市变迁与青年困境",
		"literary_analysis": "工业意象与日常并置",
		"musical_analysis": "小号与长线吉他推进",
		"author_motivation": "排练室长期打磨",
		"philosophical_reflection": "关于个体与时代的张力",
		"key_tracks": "杀死那个石家庄人",
		"listening_guide": "建议按原曲序聆听"
	}`

	res, _, err := ParseAlbumResult(raw)
	require.NoError(t, err)
	require.NoError(t, res.Validate())
	require.Equal(t, "独立摇滚里程碑 / 乐队首专", res.AnalysisBySection["album_positioning"])
	require.Equal(t, "城市变迁与青年困境", res.AnalysisBySection["theme_and_narrative"])
	require.Equal(t, "工业意象与日常并置", res.AnalysisBySection["literary_analysis"])
	require.Equal(t, "小号与长线吉他推进", res.AnalysisBySection["musical_analysis"])
	require.Equal(t, "排练室长期打磨", res.AnalysisBySection["author_motivation"])
	require.Equal(t, "关于个体与时代的张力", res.AnalysisBySection["philosophical_reflection"])
	require.Equal(t, "杀死那个石家庄人", res.AnalysisBySection["key_tracks"])
	require.Equal(t, "建议按原曲序聆听", res.AnalysisBySection["listening_guide"])
	require.Equal(t, "内嵌背景", res.BackgroundInfo)
	require.Equal(t, "内嵌时代", res.EraContext)
	require.Equal(t, float64(9), res.Metadata["analyzed_tracks"])
	require.NotContains(t, res.AnalysisBySection, "metadata")
	require.NotContains(t, res.AnalysisBySection, "background_info")
	require.NotContains(t, res.AnalysisBySection, "era_context")

	var emptyRes AlbumAnalysisResult
	require.Error(t, emptyRes.Validate())

	placeholderRes := AlbumAnalysisResult{
		AnalysisSummary: "...",
		AnalysisBySection: map[string]string{
			"theme_and_narrative": "N/A",
		},
	}
	require.Error(t, placeholderRes.Validate())
}

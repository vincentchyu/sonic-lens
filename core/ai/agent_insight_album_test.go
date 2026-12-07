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

	jsonStart := strings.Index(userWith, "{")
	require.NotEqual(t, -1, jsonStart)
	jsonEnd := strings.LastIndex(userWith, "}")
	require.Greater(t, jsonEnd, jsonStart)

	var decoded map[string]any
	require.NoError(t, json.Unmarshal([]byte(userWith[jsonStart:jsonEnd+1]), &decoded))
	_, hasExt := decoded["external_context"]
	require.True(t, hasExt)
}

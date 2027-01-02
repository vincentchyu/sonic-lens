package ai

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/common"
)

func TestGetFactCheckSchemaAndPrompts(t *testing.T) {
	t.Parallel()

	schema := GetFactCheckSchema()
	require.Equal(t, "object", schema["type"])
	props, ok := schema["properties"].(map[string]any)
	require.True(t, ok)
	require.Contains(t, props, "verdict")
	require.Contains(t, props, "summary")
	require.Contains(t, props, "issues")

	req := FactCheckRequest{
		TargetType:  common.AnalysisTargetTypeAlbum,
		InsightID:   52,
		TargetTitle: "Radiohead - OK Computer",
		Artist:      "Radiohead",
		Album:       "OK Computer",
		Sections: map[string]string{
			"musical_analysis": "Karma Police 结尾反复吟唱“我不在这儿”。",
		},
		GroundTruth: FactCheckGroundTruth{
			ReleaseDate: "1997-05-21",
			Tracklist: []FactCheckTrackItem{
				{DiscNumber: 1, TrackNumber: 6, Title: "Karma Police"},
				{DiscNumber: 1, TrackNumber: 7, Title: "Fitter Happier"},
			},
			Lyrics: []FactCheckTrackLyrics{
				{TrackNumber: 6, Title: "Karma Police", Lyrics: "For a minute there, I lost myself"},
			},
		},
	}

	sysPrompt := buildFactCheckSystemPromptWithSchema(req)
	require.Contains(t, sysPrompt, "只查客观事实，严禁改文风")
	require.Contains(t, sysPrompt, "quoted_text")
	require.Contains(t, sysPrompt, "local_lyrics")

	userPrompt := buildFactCheckUserPrompt(req)
	start := strings.Index(userPrompt, "{")
	end := strings.LastIndex(userPrompt, "}")
	require.NotEqual(t, -1, start)
	require.Greater(t, end, start)

	var decoded map[string]any
	require.NoError(t, json.Unmarshal([]byte(userPrompt[start:end+1]), &decoded))
	require.Equal(t, "album", decoded["target_type"])
	require.Equal(t, "Radiohead", decoded["artist"])
}

func TestParseFactCheckResultAndValidate(t *testing.T) {
	t.Parallel()

	rawIssues := "```json\n" + `{
		"verdict": "pass",
		"summary": "发现 1 处严重歌词串台错误",
		"issues": [
			{
				"section_key": "musical_analysis",
				"severity": "critical",
				"category": "lyric_misquote",
				"quoted_text": "我不在这儿",
				"reason": "I'm not here 出自《Kid A》的 How to Disappear Completely",
				"suggested_fix": "那一分钟里，我迷失了自己",
				"evidence_source": "local_lyrics"
			},
			{
				"section_key": " ",
				"quoted_text": "ignored",
				"reason": "missing section_key"
			}
		]
	}` + "\n```"

	res, _, err := ParseFactCheckResult(rawIssues)
	require.NoError(t, err)
	require.NoError(t, res.Validate())
	require.Equal(t, "has_issues", res.Verdict) // 含 critical 自动升级
	require.Len(t, res.Issues, 1)
	require.Equal(t, "local_lyrics", res.Issues[0].EvidenceSource)

	rawPass := `{"verdict":"","summary":"未发现事实错误","issues":[]}`
	passRes, _, err := ParseFactCheckResult(rawPass)
	require.NoError(t, err)
	require.NoError(t, passRes.Validate())
	require.Equal(t, "pass", passRes.Verdict)
	require.Empty(t, passRes.Issues)
}

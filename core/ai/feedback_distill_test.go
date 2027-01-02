package ai

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/common"
)

func TestParseFeedbackDistillResultAndRender(t *testing.T) {
	t.Parallel()

	raw := "```json\n" + `{
		"keep": ["保持对曲序呼吸感与管乐叙事功能的结合分析", " "],
		"avoid": ["禁用堆砌式学术大词（如本体论承诺）", "严禁混入非中文乱码词"],
		"adjust": ["增强具体听感与判断锋芒"],
		"section_notes": {
			"philosophical_reflection": "避免提前叠甲式防御论证",
			"empty_key": "..."
		}
	}` + "\n```"

	res, _, err := ParseFeedbackDistillResult(raw)
	require.NoError(t, err)
	require.NoError(t, res.Validate())
	require.Equal(t, []string{"保持对曲序呼吸感与管乐叙事功能的结合分析"}, res.Keep)
	require.Len(t, res.Avoid, 2)
	require.Equal(t, []string{"增强具体听感与判断锋芒"}, res.Adjust)
	require.Equal(t, map[string]string{"philosophical_reflection": "避免提前叠甲式防御论证"}, res.SectionNotes)

	rendered := res.Render()
	require.Contains(t, rendered, "应保留的优点：")
	require.Contains(t, rendered, "需规避的问题与禁忌：")
	require.Contains(t, rendered, "重点调整与补充：")
	require.Contains(t, rendered, "分区定向修订：")
	require.Contains(t, rendered, "[philosophical_reflection] 避免提前叠甲式防御论证")

	var empty FeedbackDistillResult
	require.Error(t, empty.Validate())

	placeholder := FeedbackDistillResult{Keep: []string{"..."}, Avoid: []string{"N/A"}}
	require.Error(t, placeholder.Validate())
}

func TestBuildFeedbackDistillUserPromptContainsSourceExcerpt(t *testing.T) {
	t.Parallel()

	req := FeedbackDistillRequest{
		TargetType:  common.AnalysisTargetTypeAlbum,
		TargetKey:   "47",
		TargetTitle: "万能青年旅店 - 万能青年旅店",
		Items: []FeedbackDistillItem{
			{
				InsightID:     42,
				Score:         -1,
				Comment:       "这一段学术大词太多了",
				ReasonCodes:   []string{"太空泛"},
				SectionKey:    "philosophical_reflection",
				SourceExcerpt: "被评分区[philosophical_reflection]：本体论承诺与临床诗学。",
			},
		},
	}

	prompt := buildFeedbackDistillUserPrompt(req)
	jsonStart := strings.Index(prompt, "{")
	jsonEnd := strings.LastIndex(prompt, "}")
	require.NotEqual(t, -1, jsonStart)
	require.Greater(t, jsonEnd, jsonStart)

	var decoded map[string]any
	require.NoError(t, json.Unmarshal([]byte(prompt[jsonStart:jsonEnd+1]), &decoded))
	require.Equal(t, "album", decoded["target_type"])
	items, ok := decoded["items"].([]any)
	require.True(t, ok)
	require.Len(t, items, 1)
	first := items[0].(map[string]any)
	require.Contains(t, first["source_excerpt"], "本体论承诺")
}

func TestBuildFeedbackDistillSystemPromptAvoidsRewriteTone(t *testing.T) {
	t.Parallel()

	prompt := buildFeedbackDistillSystemPromptWithSchema(FeedbackDistillRequest{})
	require.Contains(t, prompt, "禁止使用“删除XX”“改写为YY”等面向旧稿的改稿口吻")
	require.Contains(t, prompt, "不要把旧稿中的具体错误标签或误判词")
	require.Contains(t, prompt, "隔空反驳")
}

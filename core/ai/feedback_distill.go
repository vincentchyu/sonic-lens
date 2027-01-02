package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/vincentchyu/sonic-lens/common"
)

// FeedbackDistiller 定义独立的长文反馈提纯接口，避免改动既有 LLMProvider 契约影响无关实现与测试 mock。
type FeedbackDistiller interface {
	DistillFeedback(ctx context.Context, req FeedbackDistillRequest) (*FeedbackDistillResult, error)
}

// FeedbackDistillItem 表示待提纯的单条用户评价及其对应的被评音眸原文切片。
type FeedbackDistillItem struct {
	InsightID     int64    `json:"insight_id"`
	Score         int      `json:"score"`
	Comment       string   `json:"comment"`
	ReasonCodes   []string `json:"reason_codes,omitempty"`
	SectionKey    string   `json:"section_key,omitempty"`
	CreatedAt     string   `json:"created_at,omitempty"`
	SourceExcerpt string   `json:"source_excerpt,omitempty"`
}

// FeedbackDistillRequest 表示送入 AI 提纯器的统一请求（曲目与专辑共用）。
type FeedbackDistillRequest struct {
	TargetType        common.AnalysisTargetType `json:"target_type"`
	TargetKey         string                    `json:"target_key"`
	TargetTitle       string                    `json:"target_title"`
	Artist            string                    `json:"artist"`
	Album             string                    `json:"album"`
	Track             string                    `json:"track,omitempty"`
	Items             []FeedbackDistillItem     `json:"items"`
	RequestedProvider string                    `json:"-"`
	RequestedModel    string                    `json:"-"`
}

// FeedbackDistillResult 表示提纯后的自包含修订指令，主生成模型无需回看旧稿即可执行。
type FeedbackDistillResult struct {
	Keep         []string          `json:"keep"`
	Avoid        []string          `json:"avoid"`
	Adjust       []string          `json:"adjust"`
	SectionNotes map[string]string `json:"section_notes,omitempty"`
}

func filterNonEmptyDistillLines(items []string) []string {
	cleaned := make([]string, 0, len(items))
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" || isPlaceholderInsightText(trimmed) {
			continue
		}
		cleaned = append(cleaned, trimmed)
	}
	return cleaned
}

func (r *FeedbackDistillResult) normalize() {
	if r == nil {
		return
	}
	r.Keep = filterNonEmptyDistillLines(r.Keep)
	r.Avoid = filterNonEmptyDistillLines(r.Avoid)
	r.Adjust = filterNonEmptyDistillLines(r.Adjust)
	if len(r.SectionNotes) > 0 {
		cleaned := make(map[string]string, len(r.SectionNotes))
		for key, val := range r.SectionNotes {
			k := strings.TrimSpace(key)
			v := strings.TrimSpace(val)
			if k == "" || v == "" || isPlaceholderInsightText(v) {
				continue
			}
			cleaned[k] = v
		}
		r.SectionNotes = cleaned
	}
}

// Validate 确保提纯结果至少包含一项有效的可执行指令。
func (r *FeedbackDistillResult) Validate() error {
	if r == nil {
		return errors.New("反馈提纯结果为空")
	}
	r.normalize()
	if len(r.Keep) == 0 && len(r.Avoid) == 0 && len(r.Adjust) == 0 && len(r.SectionNotes) == 0 {
		return errors.New("反馈提纯结果为空或仅包含占位符")
	}
	return nil
}

// Render 将结构化提纯结果渲染为精炼、自包含的反馈约束文本，供主分析 System Prompt 注入。
func (r *FeedbackDistillResult) Render() string {
	if r == nil {
		return ""
	}
	r.normalize()

	var lines []string
	if len(r.Keep) > 0 {
		lines = append(lines, "应保留的优点：")
		for _, item := range r.Keep {
			lines = append(lines, "- "+item)
		}
	}
	if len(r.Avoid) > 0 {
		lines = append(lines, "需规避的问题与禁忌：")
		for _, item := range r.Avoid {
			lines = append(lines, "- "+item)
		}
	}
	if len(r.Adjust) > 0 {
		lines = append(lines, "重点调整与补充：")
		for _, item := range r.Adjust {
			lines = append(lines, "- "+item)
		}
	}
	if len(r.SectionNotes) > 0 {
		lines = append(lines, "分区定向修订：")
		for _, key := range slices.Sorted(maps.Keys(r.SectionNotes)) {
			lines = append(lines, fmt.Sprintf("- [%s] %s", key, r.SectionNotes[key]))
		}
	}
	return strings.Join(lines, "\n")
}

// GetFeedbackDistillSchema 返回反馈提纯结果的严格 JSON Schema。
func GetFeedbackDistillSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"keep": map[string]any{
				"type":        "array",
				"items":       map[string]any{"type": "string"},
				"description": "用户明确肯定、新版本应继续保持的优点与写作亮点（简短要点，最多4条）",
			},
			"avoid": map[string]any{
				"type":        "array",
				"items":       map[string]any{"type": "string"},
				"description": "用户批评、新版本必须规避的问题、文风禁忌或硬伤（简短要点，最多5条）",
			},
			"adjust": map[string]any{
				"type":        "array",
				"items":       map[string]any{"type": "string"},
				"description": "希望新版本强化或补充的角度、质感与事实方向（简短要点，最多4条）",
			},
			"section_notes": map[string]any{
				"type":                 "object",
				"additionalProperties": map[string]any{"type": "string"},
				"description":          "针对特定分区（section_key）的定点修订要求，无则留空对象",
			},
		},
		"required":             []string{"keep", "avoid", "adjust"},
		"additionalProperties": false,
	}
}

const feedbackDistillSystemPromptBase = `你是一位严谨的乐评编辑与指令提纯专家。请将用户对历史音眸分析的正/负向评价（含长文评价），提纯为给下一轮重新生成使用的**自包含、高密度修订指令**。

═══════════════════════════════════════════
【提纯规则】
═══════════════════════════════════════════
1. 输入 items 按时间倒序排列（越靠前越新）。若多条反馈存在重复或冲突，请自动去重合并，并以最新意见为准。
2. 每条 item 中的 source_excerpt 是被评旧版本的结构化原文切片，仅用于帮助你消解“这一段”“前面提到的”“那个词”等代词指代。
3. **严禁照抄旧稿长段落**，也不要输出“见上文”“参照旧版”之类的指代词；每条输出指令必须是独立、自包含、无需回看旧稿就能直接执行的写作要求。
4. 区分先扬后抑结构：用户明确肯定的内容放进 keep，明确批评或指出的硬伤（如学术大词堆砌、提前叠甲、错别字/外语乱码等）放进 avoid，期望强化或补充的方向放进 adjust。
5. avoid 与 section_notes 用清晰的正向写作原则表达禁忌，禁止使用“删除XX”“改写为YY”等面向旧稿的改稿口吻，也不要把旧稿中的具体错误标签或误判词（如具体错误流派名）原样写进指令，避免主模型在新稿正文里做隔空反驳；同时避免矫枉过正（例如要求“去掉防御性叠甲”不等于抹平作品的真实争议或变成单向吹捧）。
6. 若评价明确指向某个分区（section_key），请把对应定点要求同时精炼写入 section_notes。
7. 保持极度克制精炼：总字数尽量控制在 350 字以内，只输出最终 JSON，不要 Markdown 代码块，不要思考过程。`

func buildFeedbackDistillSystemPromptWithoutSchema(_ FeedbackDistillRequest) string {
	return "系统提示：\n" + feedbackDistillSystemPromptBase + "\n"
}

func buildFeedbackDistillSystemPromptWithSchema(_ FeedbackDistillRequest) string {
	schemaBytes, _ := json.Marshal(GetFeedbackDistillSchema())
	return "系统提示：\n" + feedbackDistillSystemPromptBase + "\n【JSON Schema】\n" + string(schemaBytes) + "\n"
}

func buildFeedbackDistillUserPrompt(req FeedbackDistillRequest) string {
	payload := map[string]any{
		"target_type":  req.TargetType,
		"target_title": req.TargetTitle,
		"items":        req.Items,
	}
	payloadBytes, _ := json.Marshal(payload)
	return fmt.Sprintf("待提纯的用户评价数据（JSON）：\n%s\n请严格按照【提纯规则】输出最终 JSON。\n", payloadBytes)
}

// ParseFeedbackDistillResult 容错解析大模型返回的反馈提纯 JSON。
func ParseFeedbackDistillResult(raw string) (*FeedbackDistillResult, string, error) {
	trimmed := TrimCodeFence(raw)
	normalized := repairPrematureTopLevelObjectClosure(trimmed)

	result := new(FeedbackDistillResult)
	if err := json.Unmarshal([]byte(normalized), result); err != nil {
		if extracted := extractJSON(normalized); extracted != "" {
			if err2 := json.Unmarshal([]byte(extracted), result); err2 == nil {
				result.normalize()
				return result, normalized, nil
			}
		}
		return nil, normalized, err
	}

	result.normalize()
	return result, normalized, nil
}

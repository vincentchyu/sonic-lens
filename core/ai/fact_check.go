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

// FactChecker 定义独立的事实核查接口，与 FeedbackDistiller 平行，避免改动既有 LLMProvider 契约。
type FactChecker interface {
	FactCheck(ctx context.Context, req FactCheckRequest) (*FactCheckResult, error)
}

// FactCheckTrackItem 表示本地数据库中的精确曲序事实条目。
type FactCheckTrackItem struct {
	DiscNumber  int8   `json:"disc_number"`
	TrackNumber int8   `json:"track_number"`
	Title       string `json:"title"`
	Duration    int64  `json:"duration,omitempty"`
}

// FactCheckTrackLyrics 表示本地数据库中的去时间戳原歌词事实条目。
type FactCheckTrackLyrics struct {
	TrackNumber int8   `json:"track_number,omitempty"`
	Title       string `json:"title"`
	Lyrics      string `json:"lyrics"`
}

// FactCheckGroundTruth 表示由 Go 后端确定性拼装的本地一手事实包，用于锁死轨序、歌词与基础元数据。
type FactCheckGroundTruth struct {
	ReleaseDate      string                 `json:"release_date,omitempty"`
	Company          string                 `json:"company,omitempty"`
	Genre            string                 `json:"genre,omitempty"`
	AlbumDescription string                 `json:"album_description,omitempty"`
	Tracklist        []FactCheckTrackItem   `json:"tracklist,omitempty"`
	Lyrics           []FactCheckTrackLyrics `json:"lyrics,omitempty"`
}

// FactCheckRequest 表示送入云端事实核查器的统一请求（曲目与专辑共用）。
type FactCheckRequest struct {
	TargetType         common.AnalysisTargetType `json:"target_type"`
	InsightID          int64                     `json:"insight_id"`
	TargetKey          string                    `json:"target_key"`
	TargetTitle        string                    `json:"target_title"`
	Artist             string                    `json:"artist"`
	Album              string                    `json:"album"`
	Track              string                    `json:"track,omitempty"`
	InsightLLMProvider string                    `json:"insight_llm_provider,omitempty"`
	Sections           map[string]string         `json:"sections"`
	GroundTruth        FactCheckGroundTruth      `json:"ground_truth"`
	RequestedProvider  string                    `json:"-"`
	RequestedModel     string                    `json:"-"`
}

// FactCheckIssue 表示单条可精确替换的客观事实问题。
type FactCheckIssue struct {
	SectionKey     string `json:"section_key"`
	Severity       string `json:"severity"`
	Category       string `json:"category"`
	QuotedText     string `json:"quoted_text"`
	Reason         string `json:"reason"`
	SuggestedFix   string `json:"suggested_fix"`
	EvidenceSource string `json:"evidence_source"`
}

// FactCheckResult 表示单次结构化事实核查的最终报告。
type FactCheckResult struct {
	Verdict         string           `json:"verdict"`
	Summary         string           `json:"summary"`
	Issues          []FactCheckIssue `json:"issues"`
	CheckerProvider string           `json:"checker_provider,omitempty"`
}

var (
	validFactCheckVerdicts = []string{"pass", "minor_issues", "has_issues"}
	validFactCheckSeverity = []string{"critical", "warning"}
	validFactCheckCategory = []string{
		"lyric_misquote",
		"track_order",
		"cover_art",
		"trivia_reference",
		"sampling_audio",
		"credit_name",
		"other",
	}
	validFactCheckEvidence = []string{
		"local_lyrics",
		"local_tracklist",
		"local_metadata",
		"model_knowledge",
	}
)

func (r *FactCheckResult) normalize() {
	if r == nil {
		return
	}
	r.Summary = strings.TrimSpace(r.Summary)
	r.Verdict = strings.ToLower(strings.TrimSpace(r.Verdict))
	r.CheckerProvider = strings.TrimSpace(r.CheckerProvider)

	cleaned := make([]FactCheckIssue, 0, len(r.Issues))
	hasCritical := false
	for _, item := range r.Issues {
		sectionKey := strings.TrimSpace(item.SectionKey)
		quoted := strings.TrimSpace(item.QuotedText)
		reason := strings.TrimSpace(item.Reason)
		if sectionKey == "" || quoted == "" || reason == "" {
			continue
		}
		severity := strings.ToLower(strings.TrimSpace(item.Severity))
		if !slices.Contains(validFactCheckSeverity, severity) {
			severity = "warning"
		}
		if severity == "critical" {
			hasCritical = true
		}
		category := strings.ToLower(strings.TrimSpace(item.Category))
		if !slices.Contains(validFactCheckCategory, category) {
			category = "other"
		}
		evidence := strings.ToLower(strings.TrimSpace(item.EvidenceSource))
		if !slices.Contains(validFactCheckEvidence, evidence) {
			evidence = "model_knowledge"
		}
		cleaned = append(
			cleaned, FactCheckIssue{
				SectionKey:     sectionKey,
				Severity:       severity,
				Category:       category,
				QuotedText:     quoted,
				Reason:         reason,
				SuggestedFix:   strings.TrimSpace(item.SuggestedFix),
				EvidenceSource: evidence,
			},
		)
	}
	r.Issues = cleaned

	if len(r.Issues) == 0 {
		r.Verdict = "pass"
		return
	}
	if hasCritical {
		r.Verdict = "has_issues"
		return
	}
	if !slices.Contains(validFactCheckVerdicts, r.Verdict) || r.Verdict == "pass" {
		r.Verdict = "minor_issues"
	}
}

// Validate 确保核查结果结构合法。
func (r *FactCheckResult) Validate() error {
	if r == nil {
		return errors.New("事实核查结果为空")
	}
	r.normalize()
	if !slices.Contains(validFactCheckVerdicts, r.Verdict) {
		return fmt.Errorf("非法的核查结论: %s", r.Verdict)
	}
	return nil
}

// GetFactCheckSchema 返回事实核查结果的严格 JSON Schema。
func GetFactCheckSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"verdict": map[string]any{
				"type":        "string",
				"enum":        validFactCheckVerdicts,
				"description": "核查结论：pass（无明确事实错误）、minor_issues（仅有轻微瑕疵或存疑）、has_issues（存在严重事实错误或跨专辑串台）",
			},
			"summary": map[string]any{
				"type":        "string",
				"description": "1-2 句简明客观的中文核查总结",
			},
			"issues": map[string]any{
				"type":        "array",
				"description": "逐条列出的客观事实错误或明显存疑点；无问题则返回空数组",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"section_key": map[string]any{
							"type":        "string",
							"description": "问题所在分区键名，必须与输入 sections 的键完全一致",
						},
						"severity": map[string]any{
							"type":        "string",
							"enum":        validFactCheckSeverity,
							"description": "critical（硬伤/串台/凭空编造）或 warning（轻微偏差/错别字/待核实）",
						},
						"category": map[string]any{
							"type":        "string",
							"enum":        validFactCheckCategory,
							"description": "问题分类",
						},
						"quoted_text": map[string]any{
							"type":        "string",
							"description": "必须逐字摘自对应 section 原文的最小准确片段，便于前端精确字符串替换",
						},
						"reason": map[string]any{
							"type":        "string",
							"description": "简洁指出错在哪里以及真实事实是什么",
						},
						"suggested_fix": map[string]any{
							"type":        "string",
							"description": "保留原文语气的最小局部修正文本；若建议直接删除该片段则填空字符串 \"\"",
						},
						"evidence_source": map[string]any{
							"type":        "string",
							"enum":        validFactCheckEvidence,
							"description": "判定依据来源：优先采信 local_lyrics / local_tracklist / local_metadata",
						},
					},
					"required": []string{
						"section_key", "severity", "category", "quoted_text", "reason", "suggested_fix",
						"evidence_source",
					},
					"additionalProperties": false,
				},
			},
		},
		"required":             []string{"verdict", "summary", "issues"},
		"additionalProperties": false,
	}
}

const factCheckSystemPromptBase = `你是一位严谨冷峻的音乐编辑与事实核查员。你的唯一职责是：对照输入的【本地事实包 ground_truth】以及你确信无疑的公开音乐常识，核查待审音眸正文中的**可验证客观事实错误**。

═══════════════════════════════════════════
【核查范围与红线】
═══════════════════════════════════════════
1. **只查客观事实，严禁改文风**：重点核查以下 6 类高危错误：
   - lyric_misquote：歌词引用错误、译文扭曲或跨专辑/跨曲目歌词串台；
   - track_order：曲序、轨号、专辑总曲数或相邻曲目位置错误；
   - cover_art：专辑封面画面主体或设计元素描述错误；
   - trivia_reference：歌曲标题典故、致敬对象、文学/电影出处张冠李戴；
   - sampling_audio：凭空捏造不存在的开场电台播报、对白采样或明显错误的编曲/乐器事实；
   - credit_name：音乐人/制作人/乐队成员姓名错别字、发行年份、厂牌或奖项错误。
2. **严禁对主观审美观点挑刺**：作者对曲风的感受、情绪比喻、社会学解读、褒贬立场一律视为个人评论，绝不算事实错误；若文中已诚实声明“缺少音频/资料有限无法确证”，不得判错。
3. **证据优先级**：优先采信输入中的 ground_truth（local_lyrics、local_tracklist、local_metadata）。没有把握的事不要强行判错；只有确信无疑的客观错误才标记为 critical。
4. **精确局部替换契约**：
   - quoted_text **必须逐字、原样摘自**输入 sections[section_key] 的原文（含标点），以便程序精确查找替换；
   - suggested_fix 必须保持原文的冷峻语气和句子衔接，只做最小必要的局部修正；如果建议删除整句/整段错误描述，suggested_fix 填 ""。
5. 若未发现明确事实错误，请返回 verdict: "pass" 与 issues: []。
6. 只输出最终 JSON，不要 Markdown 代码块，不要思考过程。`

func buildFactCheckSystemPromptWithoutSchema(_ FactCheckRequest) string {
	return "系统提示：\n" + factCheckSystemPromptBase + "\n"
}

func buildFactCheckSystemPromptWithSchema(_ FactCheckRequest) string {
	schemaBytes, _ := json.Marshal(GetFactCheckSchema())
	return "系统提示：\n" + factCheckSystemPromptBase + "\n【JSON Schema】\n" + string(schemaBytes) + "\n"
}

func buildFactCheckUserPrompt(req FactCheckRequest) string {
	orderedSections := make(map[string]string, len(req.Sections))
	for _, key := range slices.Sorted(maps.Keys(req.Sections)) {
		if val := strings.TrimSpace(req.Sections[key]); val != "" {
			orderedSections[key] = val
		}
	}
	payload := map[string]any{
		"target_type":          req.TargetType,
		"target_title":         req.TargetTitle,
		"artist":               req.Artist,
		"album":                req.Album,
		"track":                req.Track,
		"insight_llm_provider": req.InsightLLMProvider,
		"ground_truth":         req.GroundTruth,
		"sections":             orderedSections,
	}
	payloadBytes, _ := json.Marshal(payload)
	return fmt.Sprintf("待核查数据（JSON）：\n%s\n请严格按照【核查范围与红线】输出最终 JSON。\n", payloadBytes)
}

// ParseFactCheckResult 容错解析大模型返回的事实核查 JSON。
func ParseFactCheckResult(raw string) (*FactCheckResult, string, error) {
	trimmed := TrimCodeFence(raw)
	normalized := repairPrematureTopLevelObjectClosure(trimmed)

	result := new(FactCheckResult)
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

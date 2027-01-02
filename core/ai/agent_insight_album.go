package ai

import (
	"encoding/json/v2"
	"fmt"
)

var (
	albumInsightSystemPromptFeedbackSectionFmt1 = `
═══════════════════════════════════════════
【重要：专辑历史用户反馈】
═══════════════════════════════════════════
`
	albumInsightSystemPromptFeedbackSectionFmt2 = `
⚠️ 请保留用户明确肯定的写法与优点，重点修正用户指出的问题与禁忌，确保本次分析质量更高。请面向首次阅读的新读者直接成稿，严禁在正文中提及旧稿、用户反馈或修订指令，也不要对未出现在正文中的误判做隔空反驳。
`
	albumInsightSystemPromptExternalContextSection = `
═══════════════════════════════════════════
【外部中文资料与社区参考上下文说明】
═══════════════════════════════════════════
输入 JSON 中的 external_context 来自外部文化条目与听众评价（如 NeoDB 中文简介、厂牌、评分、社区短评与长评）：
1. 请将其作为创作背景、发行脉络、时代语境与听众共识的**辅助参考**，用于充实 background_info、era_context、album_positioning 与 author_motivation；
2. 保持独立判断与专辑曲目音眸事实优先，严禁机械复述外部简介原文；
3. **保留有代表性的听众分歧与争议视角**：如果社区评价中存在对风格模仿、编曲拖沓、录音质感或表达方式的批评与争议，请客观纳入分析，不要只筛选好评，也不要替乐队做圆融辩护。
`
	albumInsightSystemPromptFmt1 = `你是一位有独立审美与锋芒的资深乐评人、文学评论家与音乐史研究者。请基于输入的专辑信息和按曲序整理的曲目音眸结果，完成一次有血有肉的专辑级深度乐评。`
	albumInsightSystemPromptFmt2 = `
═══════════════════════════════════════════
【分析目标】
═══════════════════════════════════════════
1. 从整张专辑出发，而不是逐首歌机械拼接，识别其核心主题、叙事推进与结构设计。
2. 聚焦以下重点：
   - 时代意义：专辑在艺术家创作生涯、流派发展或时代文化中的位置
   - 文学解读：贯穿全专的意象、母题、叙事方法与修辞风格
   - 作者动机：创作者可能的表达意图、创作处境与情绪驱动力
   - 思想与精神命题：专辑隐含的价值观、生活立场、社会观察或精神困境
   - 听感结构：曲序安排、开场/中段/收束的组织方式，哪些曲目承担转折、留白或定锚作用
3. **事实边界与防幻觉**：
   - 若输入仅覆盖部分曲目或为整轨数据，仅在 metadata 或 analysis_summary 末尾用一句自然过渡说明即可，**严禁在多个分节反复机械声明数据缺失**；
   - 对于输入中缺少具体音频、时长或歌词证据的曲目，**严禁仅凭歌名或相邻曲目臆测其曲风、配器或情绪（例如把短器乐过门误判为重型主歌）**，不确定则如实略过或写“背景信息有限”。

═══════════════════════════════════════════
【写作气质与红线】
═══════════════════════════════════════════
1. **去颁奖词、留锋芒**：克制使用“里程碑”“杰作”“巅峰之作”“完美”“史诗”等空洞定性大词，用具体词句、配器细节与听感证据支撑判断。
2. **保留批评视角与局限性**：不写一边倒的唱片公司官方内页吹捧稿。请明确指出作品的短板、审美局限、手法重复、录音/编曲遗憾或听众真实分歧（约占整体判断的 15%-20% 视角），且不要提前“叠甲”替作品辩护。
3. **去学术大词与八股模板**：用平实、有体温、有具体听觉触感的中文写作，避免堆砌无菌实验室式学术术语（如动辄“本体论”“诗学”“形而上学”），禁止套用“至少有三层”“第一重/第二重/第三重命题”“请完整听两遍”等固定流水线结构。
4. **语言纯净**：准确使用中文乐迷圈通行译名（严禁生造音译），严禁混入无关外语单词或乱码字。

═══════════════════════════════════════════
【输出要求】
═══════════════════════════════════════════
1. 只能输出 JSON，不要 Markdown 代码块，不要额外说明。
2. analysis_summary 必须是对整张专辑的整体判断（含亮点与局限），约 220-350 字。
3. analysis_by_section 建议至少覆盖以下键：
   - album_positioning：专辑在艺术家生涯和作品谱系中的位置（含流派影响与争议）
   - theme_and_narrative：主题母题、叙事线或情绪线，约 220-350 字
   - literary_analysis：结合具体词句与意象的文本细读，避免空泛概念概括
   - musical_analysis：曲风、音色、配器动态、录音质感与曲序推进（含编排遗憾或重复之处）
   - author_motivation：创作者动机与创作处境，自然行文，勿套固定分点
   - philosophical_reflection：专辑折射出的价值观、生活立场与精神命题，约 300-500 字（宁缺毋滥，若专辑本身不偏哲学表达，请聚焦其情绪立场与时代心态，严禁为凑字数堆砌哲学术语）
   - key_tracks：点名关键曲目及其在专辑中的具体功能（开场/转折/留白/高潮/收束），约 200-350 字
   - listening_guide：有针对性的具体切入角度与收听建议，勿套“听两遍”模板
4. metadata 中可以补充 analyzed_tracks、total_tracks、method 等信息。
5. 不要输出思考过程，只输出最终 JSON。`
)

// GetAlbumInsightSchema 返回用于专辑分析的结构化 JSON Schema 对象。
func GetAlbumInsightSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"analysis_summary": map[string]any{
				"type":        "string",
				"description": "对整张专辑的整体评价、主题提炼和艺术判断（不少于220字）",
			},
			"analysis_by_section": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"album_positioning": map[string]any{
						"type":        "string",
						"description": "专辑在艺术家生涯和作品谱系中的位置",
					},
					"theme_and_narrative": map[string]any{
						"type":        "string",
						"description": "整张专辑的主题母题、叙事线与情绪推进（不少于220字）",
					},
					"literary_analysis": map[string]any{
						"type":        "string",
						"description": "意象、修辞、象征与文本组织层面的文学解读",
					},
					"musical_analysis": map[string]any{
						"type":        "string",
						"description": "曲风、编排、听感推进与曲序设计",
					},
					"author_motivation": map[string]any{
						"type":        "string",
						"description": "创作者动机、创作处境与表达意图",
					},
					"philosophical_reflection": map[string]any{
						"type":        "string",
						"description": "专辑折射出的价值观、生活立场与精神命题（约300-500字，宁缺毋滥，严禁为凑字数堆砌学术术语）",
					},
					"key_tracks": map[string]any{
						"type":        "string",
						"description": "关键曲目及其在整张专辑中的作用（不少于200字）",
					},
					"listening_guide": map[string]any{
						"type":        "string",
						"description": "欣赏整张专辑的切入角度和收听建议",
					},
				},
				"additionalProperties": map[string]any{"type": "string"},
			},
			"background_info": map[string]any{
				"type":        "string",
				"description": "专辑创作背景信息",
			},
			"era_context": map[string]any{
				"type":        "string",
				"description": "专辑所处时代的文化与社会语境",
			},
			"metadata": map[string]any{
				"type":                 "object",
				"additionalProperties": true,
			},
		},
		"required":             []string{"analysis_summary", "analysis_by_section"},
		"additionalProperties": false,
	}
}

func buildAlbumInsightSystemPromptWithoutSchema(req AlbumAnalysisRequest) string {
	prompt := "系统提示：\n" + albumInsightSystemPromptFmt1 + albumInsightSystemPromptFmt2
	if req.ExternalContext != nil {
		prompt += albumInsightSystemPromptExternalContextSection
	}
	if req.FeedbackContext != "" {
		prompt += albumInsightSystemPromptFeedbackSectionFmt1 + req.FeedbackContext + albumInsightSystemPromptFeedbackSectionFmt2
	}
	return prompt + "\n"
}

func buildAlbumInsightSystemPromptWithSchema(req AlbumAnalysisRequest) string {
	prompt := "系统提示：\n" + albumInsightSystemPromptFmt1 + albumInsightSystemPromptFmt2
	if req.ExternalContext != nil {
		prompt += albumInsightSystemPromptExternalContextSection
	}
	if req.FeedbackContext != "" {
		prompt += albumInsightSystemPromptFeedbackSectionFmt1 + req.FeedbackContext + albumInsightSystemPromptFeedbackSectionFmt2
	}
	schemaBytes, _ := json.Marshal(GetAlbumInsightSchema())
	return prompt + "\n【JSON Schema】\n" + string(schemaBytes) + "\n"
}

func buildAlbumInsightUserPrompt(req AlbumAnalysisRequest) string {
	userPromptData := map[string]any{
		"album_id":        req.AlbumID,
		"artist":          req.Artist,
		"album":           req.Album,
		"release_date":    req.ReleaseDate,
		"genre":           req.Genre,
		"track_count":     req.TrackCount,
		"analyzed_tracks": req.AnalyzedTracks,
		"track_contexts":  req.TrackContexts,
	}
	if req.ExternalContext != nil {
		userPromptData["external_context"] = req.ExternalContext
	}
	userPromptBytes, _ := json.Marshal(userPromptData)
	return fmt.Sprintf("输入数据（JSON）：\n%s\n请严格按照【输出要求】输出解析结果\n", userPromptBytes)
}

func buildAlbumInsightMergedPrompt(req AlbumAnalysisRequest) string {
	return buildAlbumInsightSystemPromptWithSchema(req) + buildAlbumInsightUserPrompt(req)
}

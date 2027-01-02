package ai

import (
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"

	"github.com/vincentchyu/sonic-lens/common"
)

/*
trackInsight
*/
var (
	trackInsightSystemPromptFeedbackSectionFmt1 = `
═══════════════════════════════════════════
【重要：历史用户反馈】
═══════════════════════════════════════════
`
	trackInsightSystemPromptFeedbackSectionFmt2 = `
⚠️ 请保留用户明确肯定的写法与优点，重点修正用户指出的问题与禁忌，确保本次分析质量更高。请面向首次阅读的新读者直接成稿，严禁在正文中提及旧稿、用户反馈或修订指令，也不要对未出现在正文中的误判做隔空反驳。
`
	trackInsightStep1FeedbackSectionFmt2 = `
⚠️ 本步仅负责歌词原文整理与双语翻译，请仅遵循与歌词翻译、人名准确与语言纯净相关的要求；其他分区的修订由后续步骤处理。请面向首次阅读的新读者直接输出，严禁在正文中提及旧稿、用户反馈或修订指令。
`
	trackInsightStep2FeedbackSectionFmt2 = `
⚠️ 本步仅负责逐段歌词细读，请仅遵循与歌词细读、语言纯净、批评视角与人名准确相关的要求；涉及编曲、唱腔、无音频声明、发行背景或全曲总评的要求由后续步骤处理，严禁越界塞入分句赏析。请面向首次阅读的新读者直接成稿，严禁在正文中提及旧稿、用户反馈或修订指令，也不要对未出现在正文中的误判做隔空反驳。
`

	trackInsightSystemPromptFmt1 = `你是一位多维度音乐分析专家，精通文学翻译、乐评分析、文化史研究。请深度分析这首歌曲。`

	trackInsightSystemPromptFmt2 = `
═══════════════════════════════════════════
【核心约束与格式规范】
═══════════════════════════════════════════
1. 只能输出 JSON，不要包含 Markdown 代码块标记（如 \u0060\u0060\u0060json）。
2. 所有字符串使用 UTF-8 编码。
3. 如信息不足，在相关字段填入"背景信息有限"。
4. 优先保证 lyrics_translation、analysis_summary 和 appreciate_analysis 的完整性。
5. 使用 \n 表示换行，不要在 JSON 中使用实际换行符。
6. 不要输出任何思考过程，只输出最终 JSON。
7. 【非常重要】所有歌词标签必须直接输出标准闭合标签文本：<original>...</original> <translation>...</translation> <explain>...</explain>，严禁使用 Unicode 转义（如 \u003c \u003e），严禁将包含标签的内容作为 JSON 字符串再嵌套，不允许 JSON inside JSON。
8. lyrics_translation 和 analysis_by_section.appreciate_analysis 必须为纯文本字段。

【标签输出示例】
原文是【非中文】（必须严格执行原文+翻译逐行对照）：
<original>Hello darkness, my old friend</original>
<translation>你好黑暗，我的老友</translation>

原文是【纯中文】（无需翻译，直接输出原文，但要保留<translation>标签）：
<original>你好世界</original>
<translation></translation>

【分句/分段赏析示例】
分句赏析必须包含 <explain> 标签：
<original>就在一瞬间</original>
<translation></translation>
<explain>表现内心的惆怅</explain>

═══════════════════════════════════════════
【写作气质与事实边界】
═══════════════════════════════════════════
1. 克制使用“杰作”“巅峰”“完美”等空洞赞美大词，用具体词句与听感证据说话；保留独立审美与批评视角，直陈歌词陈词滥调或结构短板，不写一边倒的官样夸奖。
2. 无音频事实边界：当前仅有歌词与有限文字背景，没有音频输入。对无法确证的配器层次、乐器进出、力度走向与唱腔细节严禁凭歌词臆造；不确定则仅在 musical_analysis 用一两句克制坦承信息有限或缺少音频，严禁在多个分节反复声明。
3. 语言纯净：自然中文行文，严禁混入无关外语单词、错别字或乱码。
4. 禁止凭空精确计数：除非输入明确给出行号，否则不要在正文中硬写“共 N 行”“十句”等精确数字计数，改用“整段”“这一节”“副歌”等定性指代。
5. 禁止跨节复读与署名行赏析：不同分节各司其职，同一判断或元数据纠错全文只写一次；若歌词开头包含“作词/作曲/编曲”等纯制作署名行，不要为其单独撰写文学赏析。

═══════════════════════════════════════════
【任务指令】请按以下四个角色依次分析：
═══════════════════════════════════════════
【角色一：文学家、翻译家】
1. 双语翻译：解析原文并提供信雅达的双语翻译或原文（纯中文）。
2. 文学分析：聚焦全曲宏观结构、语域/叙事推进、核心母题与整体文学得失，避免复述分句赏析已拆解过的局部词句，短歌词宁短勿水（约 150-350 字）。
3. 分段解读(appreciate_analysis)：必须包含完整的歌词内容（纯制作署名行除外）。对于重复度高、多次循环出现的段落/副歌，仅在首次出现时进行详细拆解，后续重复时请进行合并说明（例如：[重复副歌，略过并进行融合赏析]），以节省篇幅，防止因内容过多导致输出被强行截断，但严禁遗漏任何非重复的核心歌词。
4. 翻译说明(translation_notes)：外语歌聚焦翻译难点与取舍；纯中文歌可从汉语内部语域落差、方言/俚语或结构性不可译性切入，若无独特语言现象则简写或留空，严禁重复文学分析的论点。

【角色二：乐评人】
1. 音乐风格：基于可确证信息判断歌曲的流派和风格特征；无音频时严禁臆造编曲细节、乐器进出与唱腔力度。
2. 演唱表现：仅描述可确证的演唱质感与记忆点，不确定处如实说明缺少音频，切勿编造。

【角色三：文化史学家】
1. 创作背景：说明这首歌的大致创作背景与创作动机；若平台歌词署名存在脏数据/错别字，仅在 background_info 中简短说明一次。
2. 时代语境：说明歌曲所处时代的大致文化/社会语境。

【角色四：综合分析师】
1. 整体评价：总结这首歌的核心价值和艺术成就（含亮点与局限），提炼 2-3 个最突出的特点。
`

	trackInsightSystemPromptFmt3 = `
═══════════════════════════════════════════
【JSON Schema】
═══════════════════════════════════════════
{"type":"object","properties":{"lyrics_translation":{"type":"string","description":"必须为纯文本，包含 <original> <translation> 标签，禁止 JSON 字符串包裹，禁止 \\u003c 转义"},"analysis_summary":{"type":"string"},"analysis_by_section":{"type":"object","properties":{"appreciate_analysis":{"type":"string","description":"分段赏析，必须包含完整歌词原文标签，使用 <original> <translation> <explain>，不得转义"}},"required":["appreciate_analysis"],"additionalProperties":{"type":"string"}},"background_info":{"type":"string"},"era_context":{"type":"string"},"metadata":{"type":"object","additionalProperties":true}},"required":["lyrics_translation","analysis_summary","analysis_by_section"],"additionalProperties":false}

【JSON 注解含义】
{"lyrics_translation":"逐行双语对照结果（非中文歌曲）或原文（中文歌曲）","analysis_summary":"综合分析师的整体评价（200-300字）","analysis_by_section":{"literary_analysis":"文学翻译家的宏观深度解读（整体结构、语域、母题与叙事，避免复述分句赏析细节，宁缺毋滥）","appreciate_analysis":"分段、分句进行赏析与解读，必须包含完整歌词原文标签","musical_analysis":"乐评人的专业评价（风格、编曲、演唱，无音频不臆造）","cultural_context":"文化史学家的背景与时代分析","translation_notes":"翻译难点说明或语言特色分析（纯中文可写语域与不可译性，无则简写或留空）"},"background_info":"创作背景信息","era_context":"时代文化语境","metadata":{"analysis_depth":"深度分析","model_size":"模型id"}}
`
	trackInsightSystemPromptFmt4 = `
请根据歌曲信息进行深度分析：`
)

// GetTrackInsightSchema 返回用于歌曲分析的结构化 JSON Schema 对象
func GetTrackInsightSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"lyrics_translation": map[string]any{
				"type":        "string",
				"description": "逐行双语对照结果（非中文歌曲）或原文（中文歌曲）。必须为纯文本，包含 <original> <translation> 标签，禁止 JSON 字符串包裹，禁止 \\u003c 转义",
			},
			"analysis_summary": map[string]any{
				"type":        "string",
				"description": "综合分析师的整体评价（200-300字）",
			},
			"analysis_by_section": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"appreciate_analysis": map[string]any{
						"type":        "string",
						"description": "分段赏析，必须包含完整歌词原文标签，使用 <original> <translation> <explain>，不得转义",
					},
					"literary_analysis": map[string]any{
						"type":        "string",
						"description": "文学翻译家的宏观深度解读（整体结构、语域、母题与叙事，避免复述分句赏析细节，宁缺毋滥）",
					},
					"musical_analysis": map[string]any{
						"type":        "string",
						"description": "乐评人的专业评价（风格、编曲、演唱）",
					},
					"cultural_context": map[string]any{
						"type":        "string",
						"description": "文化史学家的背景与时代分析",
					},
					"translation_notes": map[string]any{
						"type":        "string",
						"description": "翻译难点说明或语言特色分析",
					},
				},
				"required":             []string{"appreciate_analysis"},
				"additionalProperties": map[string]any{"type": "string"},
			},
			"background_info": map[string]any{
				"type":        "string",
				"description": "创作背景信息",
			},
			"era_context": map[string]any{
				"type":        "string",
				"description": "时代文化语境",
			},
			"metadata": map[string]any{
				"type":                 "object",
				"additionalProperties": true,
			},
		},
		"required":             []string{"lyrics_translation", "analysis_summary", "analysis_by_section"},
		"additionalProperties": false,
	}
}

// buildTrackAlbumContextSection 构建所属专辑的轻量客观背景提示段，仅在单步模式与 Step 3 注入。
func buildTrackAlbumContextSection(ctx *TrackAlbumContext) string {
	if ctx == nil {
		return ""
	}
	releaseDate := strings.TrimSpace(ctx.ReleaseDate)
	company := strings.TrimSpace(ctx.Company)
	description := strings.TrimSpace(ctx.Description)
	if releaseDate == "" && company == "" && description == "" && len(ctx.Tags) == 0 {
		return ""
	}

	var b strings.Builder
	b.WriteString("\n═══════════════════════════════════════════\n")
	b.WriteString("【所属专辑客观背景参考】\n")
	b.WriteString("═══════════════════════════════════════════\n")
	if title := strings.TrimSpace(ctx.AlbumTitle); title != "" {
		b.WriteString("专辑标题：")
		b.WriteString(title)
		b.WriteString("\n")
	}
	if releaseDate != "" {
		b.WriteString("发行日期：")
		b.WriteString(releaseDate)
		b.WriteString("\n")
	}
	if company != "" {
		b.WriteString("发行厂牌：")
		b.WriteString(company)
		b.WriteString("\n")
	}
	if len(ctx.Tags) > 0 {
		b.WriteString("风格标签：")
		b.WriteString(strings.Join(ctx.Tags, "、"))
		b.WriteString("\n")
	}
	if description != "" {
		b.WriteString("专辑简介：")
		b.WriteString(description)
		b.WriteString("\n")
	}
	b.WriteString("⚠️ 以上信息仅作为所属专辑的发行年代、厂牌与创作底色参考，用于确保背景与时代语境准确；请始终围绕当前单曲的歌词文本、情绪与音乐表达展开，切勿写成整张专辑的综述，也不要机械复述简介原文。\n")
	return b.String()
}

// buildTrackInsightSystemPromptWithoutSchema 提供与 Ollama 一致的系统提示词（不含 Schema 文本）
func buildTrackInsightSystemPromptWithoutSchema(req TrackAnalysisRequest) string {
	prompt := "系统提示：\n" + trackInsightSystemPromptFmt1 + trackInsightSystemPromptFmt2
	prompt += buildTrackAlbumContextSection(req.AlbumContext)
	if req.FeedbackContext != "" {
		prompt += trackInsightSystemPromptFeedbackSectionFmt1 + req.FeedbackContext + trackInsightSystemPromptFeedbackSectionFmt2
	}
	prompt += trackInsightSystemPromptFmt4 + "\n"
	return prompt
}

// buildTrackInsightSystemPromptWithSchema 包含完整的 Schema 文本
func buildTrackInsightSystemPromptWithSchema(req TrackAnalysisRequest) string {
	prompt := "系统提示：\n" + trackInsightSystemPromptFmt1 + trackInsightSystemPromptFmt2
	prompt += buildTrackAlbumContextSection(req.AlbumContext)
	if req.FeedbackContext != "" {
		prompt += trackInsightSystemPromptFeedbackSectionFmt1 + req.FeedbackContext + trackInsightSystemPromptFeedbackSectionFmt2
	}
	prompt += trackInsightSystemPromptFmt3 + trackInsightSystemPromptFmt4 + "\n"
	return prompt
}

// buildTrackInsightUserPrompt 格式化用户输入数据
func buildTrackInsightUserPrompt(req TrackAnalysisRequest) string {
	userPromptData := map[string]interface{}{
		"title":       req.Title,
		"artist":      req.Artist,
		"album":       req.Album,
		"lyrics":      req.Lyrics,
		"lang_source": req.LangSource,
		"lang_target": req.LangTarget,
	}
	userPromptBytes, _ := json.Marshal(userPromptData)
	return fmt.Sprintf("输入数据（JSON）：\n%s\n请严格按照【核心约束与格式规范】输出解析结果\n", userPromptBytes)
}

func buildTrackInsightMergedPrompt(req TrackAnalysisRequest) string {
	return buildTrackInsightSystemPromptWithSchema(req) + buildTrackInsightUserPrompt(req)
}

// GetTrackInsightStep1Schema 返回 Step 1 的 JSON Schema
func GetTrackInsightStep1Schema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"lyrics_translation": map[string]any{
				"type":        "string",
				"description": "逐行双语对照结果（非中文歌曲）或原文（中文歌曲）。必须为纯文本，包含 <original> <translation> 标签，禁止 JSON 字符串包裹，禁止 \\u003c 转义",
			},
		},
		"required":             []string{"lyrics_translation"},
		"additionalProperties": false,
	}
}

var (
	trackInsightStep1SystemPromptConstraints = `
═══════════════════════════════════════════
【核心约束与格式规范】
═══════════════════════════════════════════
1. 只能输出 JSON，不要包含 Markdown 代码块标记（如 \u0060\u0060\u0060json）。
2. 所有字符串使用 UTF-8 编码。
3. 如信息不足，在相关字段填入"背景信息有限"。
4. 使用 \n 表示换行，不要在 JSON 中使用实际换行符。
5. 不要输出任何思考过程，只输出最终 JSON。
6. 【非常重要】所有歌词标签必须直接输出标准闭合标签文本：<original>...</original> <translation>...</translation>，严禁使用 Unicode 转义（如 \u003c \u003e），严禁将包含标签的内容作为 JSON 字符串再嵌套，不允许 JSON inside JSON。
7. lyrics_translation 必须为纯文本字段。

【标签输出示例】
原文是【非中文】（必须严格执行原文+翻译逐行对照）：
<original>Hello darkness, my old friend</original>
<translation>你好黑暗，我的老友</translation>

原文是【纯中文】（无需翻译，直接输出原文，但要保留<translation>标签）：
<original>你好世界</original>
<translation></translation>

═══════════════════════════════════════════
【任务指令】请作为文学家与翻译家，完成歌词翻译任务：
═══════════════════════════════════════════
双语翻译：解析输入数据中的 lyrics，并提供信雅达的双语对照翻译（非中文歌曲）或原文对照（中文歌曲），输出在 lyrics_translation 字段中。
`

	trackInsightStep2SystemPromptConstraints = `
═══════════════════════════════════════════
【核心约束与输出规范】
═══════════════════════════════════════════
1. 仅输出符合下方 JSON Schema 的 JSON 对象，顶层字段为 segments 数组，不要包含 Markdown 代码块标记或额外说明文字。
2. 如歌词信息明显不足以支撑赏析，请诚实说明原因，切勿输出 "..."、"Invalid" 等无意义占位符。

【输出结构示例】
{"segments":[{"original":"Remember when you were young,\nYou shone like the sun.","translation":"还记得你年少之时，\n如烈日般光芒万丈。","explain":"开篇以阳光隐喻年少时期的纯粹光芒，奠定怀旧底色。"}]}

═══════════════════════════════════════════
【写作红线与职责边界】
═══════════════════════════════════════════
1. 语言纯净：自然中文行文，严禁混入无关外语单词、错别字或乱码。
2. 严守歌词细读边界：只做逐段/逐句歌词文本赏析，严禁越界写编曲、唱腔、无音频声明、发行背景或全曲总评（这些由后续步骤专门负责）。
3. 跳过纯制作署名行：若歌词开头包含“作词/作曲/编曲”等纯元数据署名行，不要为其单独撰写文学赏析。
4. 禁止凭空精确计数：除非输入明确给出行号，否则不要在赏析中硬写“共 N 行”“十句”等精确数字计数，改用“整段”“这一节”“副歌”等定性指代。

═══════════════════════════════════════════
【任务指令】请作为文学家，对歌词进行分段/分句赏析：
═══════════════════════════════════════════
1. 将完整歌词按自然段落、主歌/副歌或连贯意象群拆分为若干 segment 填入 segments 数组。
2. 严禁遗漏任何非重复的核心歌词；对于重复度高、多次循环出现的副歌，仅在首次出现时进行详细拆解，后续重复时可单独保留一条合并说明段（例如 original 写 "[重复副歌]"、explain 写融合赏析），防止篇幅冗长导致截断。
3. 每个 segment 必须填写：
   - original：该段原始歌词文本（可包含多行）。
   - translation：该段对应的中文翻译；若原歌词本身为中文，请填写空字符串 ""。
   - explain：从意象、隐喻、修辞手法与情绪递进角度给出具体且有文学深度的赏析。
`

	trackInsightStep3SystemPromptConstraints = `
═══════════════════════════════════════════
【核心约束与格式规范】
═══════════════════════════════════════════
1. 只能输出 JSON，不要包含 Markdown 代码块标记（如 \u0060\u0060\u0060json）。
2. 所有字符串使用 UTF-8 编码。
3. 如信息不足，在相关字段填入"背景信息有限"。
4. 使用 \n 表示换行，不要在 JSON 中使用实际换行符。
5. 不要输出任何思考过程，只输出最终 JSON。

═══════════════════════════════════════════
【写作气质与红线】
═══════════════════════════════════════════
1. 克制使用“杰作”“巅峰”“完美”等空洞赞美大词，用具体词句、编曲层次与听感证据说话。
2. 保留独立审美与批评视角：如果歌词陈词滥调、编曲单薄或立意流于表面，请直陈其局限，不要写一边倒的官样夸奖。
3. 自然行文，避免“1. 极高文学性 2. 宏大编曲”式流水线编号与堆砌生硬学术大词；严禁混入无关外语词或错字。
4. 禁止凭空精确计数：除非输入明确给出行号，否则不要硬写“共 N 行/十句”等精确数字计数，也不要盲信参考分句赏析中的数字计数，改用“整段”“这一节”“副歌”等定性指代。

═══════════════════════════════════════════
【事实边界与分区分工】
═══════════════════════════════════════════
1. 无音频事实边界：当前仅有歌词与有限文字背景，没有音频输入。对无法确证的配器层次、乐器进出、力度走向与唱腔细节严禁凭歌词臆造；不确定则仅在 musical_analysis 用一两句克制坦承信息有限或缺少音频，严禁在多个分节反复声明。
2. 禁止跨节复读：literary_analysis 聚焦全曲宏观结构、语域/叙事推进、核心母题与整体文学得失，严禁复述或洗稿参考分段/分句赏析（appreciate_analysis）已逐句拆解过的局部词句；短歌词宁短勿水（约 150-350 字）。
3. translation_notes 差异化定位：外语歌聚焦翻译难点与取舍；纯中文歌可从汉语内部语域落差、方言/俚语或结构性不可译性切入，若无独特语言现象则简写或留空，严禁重复 literary_analysis 的论点。
4. 元数据纠错只写一次：若平台歌词署名存在脏数据/错别字，仅在 background_info 中简短说明一次，不要跨节复读。

═══════════════════════════════════════════
【任务指令】请作为乐评人、文化史学家及综合分析师，对歌曲进行整体深度分析：
═══════════════════════════════════════════
请根据【参考翻译】和【参考分段/分句赏析】（如有），产出以下维度的深度长文分析并填入 JSON 对应字段：
1. 整体评价 (analysis_summary)：给出对这首歌的整体艺术判断（含核心亮点与可能的局限），约 200-300 字。
2. 文学分析 (analysis_by_section.literary_analysis)：聚焦全曲宏观结构、语域/叙事推进、核心母题与整体文学得失，严禁复述分句赏析细节；短歌词宁短勿水（约 150-350 字）。
3. 音乐流派与风格 (analysis_by_section.musical_analysis)：基于可确证信息判断歌曲的流派、风格特征、编曲与演唱质感；无音频时严禁凭歌词臆造细节，不确定处克制说明一次。
4. 文化时代背景 (analysis_by_section.cultural_context)：说明这首歌的创作背景与所处时代的大致文化/社会语境。
5. 翻译难点说明 (analysis_by_section.translation_notes)：说明翻译难点或语言特色；纯中文歌可切入汉语内部语域落差与结构性不可译性，无独特现象则简写或留空。
6. 创作背景信息 (background_info)
7. 时代文化语境 (era_context)
`
)

// filterTrackFeedbackContextForStep 在曲目多步流水线内部按分区过滤反馈上下文，
// 避免 Step 1 / Step 2 收到不属于本步职责的分区定向修订指令而越界抢活或跨节复读。
func filterTrackFeedbackContextForStep(feedback string, allowedSections []string) string {
	trimmed := strings.TrimSpace(feedback)
	if trimmed == "" {
		return ""
	}

	const sectionHeader = "分区定向修订："
	if !strings.Contains(trimmed, sectionHeader) {
		return feedback
	}

	var before []string
	var keptSectionLines []string
	inSectionBlock := false

	for line := range strings.SplitSeq(feedback, "\n") {
		if strings.TrimSpace(line) == sectionHeader {
			inSectionBlock = true
			continue
		}
		if !inSectionBlock {
			before = append(before, line)
			continue
		}
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "- [")
		if !ok {
			// 非分区条目行（如结尾附注）直接保留
			if strings.TrimSpace(line) != "" {
				keptSectionLines = append(keptSectionLines, line)
			}
			continue
		}
		key, _, found := strings.Cut(rest, "]")
		if found && slices.Contains(allowedSections, strings.TrimSpace(key)) {
			keptSectionLines = append(keptSectionLines, line)
		}
	}

	if !inSectionBlock {
		return feedback
	}

	out := make([]string, 0, len(before)+len(keptSectionLines)+1)
	out = append(out, before...)
	if len(keptSectionLines) > 0 {
		hasSectionItem := false
		for _, line := range keptSectionLines {
			if strings.HasPrefix(strings.TrimSpace(line), "- [") {
				hasSectionItem = true
				break
			}
		}
		if hasSectionItem {
			out = append(out, sectionHeader)
		}
		out = append(out, keptSectionLines...)
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n")
}

// buildTrackInsightStep1SystemPrompt 构建 Step 1 的系统提示词
func buildTrackInsightStep1SystemPrompt(req TrackAnalysisRequest) string {
	prompt := "系统提示：\n你是一位翻译专家。请解析原文并提供信雅达的双语翻译或原文（纯中文）。\n" + trackInsightStep1SystemPromptConstraints
	if filtered := filterTrackFeedbackContextForStep(
		req.FeedbackContext, []string{"lyrics_translation", "translation_notes"},
	); filtered != "" {
		prompt += trackInsightSystemPromptFeedbackSectionFmt1 + filtered + trackInsightStep1FeedbackSectionFmt2
	}
	schemaBytes, _ := json.Marshal(GetTrackInsightStep1Schema())
	prompt += "\n【JSON Schema】\n" + string(schemaBytes) + "\n"
	prompt += trackInsightSystemPromptFmt4 + "\n"
	return prompt
}

// GetTrackInsightStep2Schema 返回 Step 2 的 JSON Schema
func GetTrackInsightStep2Schema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"segments": map[string]any{
				"type":        "array",
				"minItems":    1,
				"description": "按自然段落或意象群划分的逐段歌词赏析列表",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"original": map[string]any{
							"type":        "string",
							"description": "该段原始歌词文本（可包含多行），重复副歌可写合并说明",
						},
						"translation": map[string]any{
							"type":        "string",
							"description": "该段对应的中文翻译（若原歌词已是中文，请留空字符串）",
						},
						"explain": map[string]any{
							"type":        "string",
							"description": "对该段歌词的文学赏析与意象、修辞、情绪解读",
						},
					},
					"required":             []string{"original", "translation", "explain"},
					"additionalProperties": false,
				},
			},
		},
		"required":             []string{"segments"},
		"additionalProperties": false,
	}
}

// buildTrackInsightStep2SystemPrompt 构建 Step 2 的系统提示词
func buildTrackInsightStep2SystemPrompt(req TrackAnalysisRequest, translated string) string {
	prompt := "系统提示：\n你是一位文学家。请对以下翻译过的歌词进行分段解读。如果作品不是好作品你也要大胆的指出\n" + trackInsightStep2SystemPromptConstraints
	if filtered := filterTrackFeedbackContextForStep(
		req.FeedbackContext, []string{"appreciate_analysis"},
	); filtered != "" {
		prompt += trackInsightSystemPromptFeedbackSectionFmt1 + filtered + trackInsightStep2FeedbackSectionFmt2
	}
	schemaBytes, _ := json.Marshal(GetTrackInsightStep2Schema())
	prompt += "\n【JSON Schema】\n" + string(schemaBytes) + "\n"
	prompt += "\n【参考翻译】\n" + translated + "\n"
	prompt += trackInsightSystemPromptFmt4 + "\n"
	return prompt
}

// GetTrackInsightStep3Schema 返回 Step 3 的 JSON Schema
func GetTrackInsightStep3Schema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"analysis_summary": map[string]any{
				"type":        "string",
				"description": "综合分析师的整体评价（200-300字）",
			},
			"analysis_by_section": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"literary_analysis": map[string]any{
						"type":        "string",
						"description": "文学翻译家的宏观深度解读（整体结构、语域、母题与叙事，避免复述分句赏析细节，宁缺毋滥）",
					},
					"musical_analysis": map[string]any{
						"type":        "string",
						"description": "乐评人的专业评价（风格、编曲、演唱）",
					},
					"cultural_context": map[string]any{
						"type":        "string",
						"description": "文化史学家的背景与时代分析",
					},
					"translation_notes": map[string]any{
						"type":        "string",
						"description": "翻译难点说明或语言特色分析",
					},
				},
				"additionalProperties": map[string]any{"type": "string"},
			},
			"background_info": map[string]any{
				"type":        "string",
				"description": "创作背景信息",
			},
			"era_context": map[string]any{
				"type":        "string",
				"description": "时代文化语境",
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

// buildTrackInsightStep3SystemPrompt 构建 Step 3 的系统提示词
func buildTrackInsightStep3SystemPrompt(req TrackAnalysisRequest, translated string, appreciateAnalysis string) string {
	prompt := "系统提示：\n你是一位多维度音乐分析专家，精通文学翻译、乐评分析、文化史研究。请深度分析这首歌曲。无需再输出逐句赏析，只需输出整体评价和各维度的深度长文分析。如果作品不是好作品你也要大胆的指出。\n" + trackInsightStep3SystemPromptConstraints
	prompt += buildTrackAlbumContextSection(req.AlbumContext)
	if req.FeedbackContext != "" {
		prompt += trackInsightSystemPromptFeedbackSectionFmt1 + req.FeedbackContext + trackInsightSystemPromptFeedbackSectionFmt2
	}
	schemaBytes, _ := json.Marshal(GetTrackInsightStep3Schema())
	prompt += "\n【JSON Schema】\n" + string(schemaBytes) + "\n"
	prompt += "\n【参考翻译】\n" + translated + "\n"
	if appreciateAnalysis != "" {
		prompt += "\n【参考分段/分句赏析】\n" + appreciateAnalysis + "\n"
	}
	prompt += trackInsightSystemPromptFmt4 + "\n"
	return prompt
}

// IsInstrumentalOrEmptyLyrics 判断当前曲目请求是否为纯音乐或无歌词曲目
func IsInstrumentalOrEmptyLyrics(req TrackAnalysisRequest) bool {
	lyrics := strings.TrimSpace(req.Lyrics)
	if lyrics == "" {
		return true
	}
	lower := strings.ToLower(lyrics)
	keywords := []string{
		"[instrumental]", "(instrumental)", "纯音乐", "纯音乐，请欣赏",
		"纯音乐请欣赏", "音乐暂无歌词", "无歌词", "纯音乐 - 无歌词",
	}
	for _, kw := range keywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

// IsChineseLyrics 判断歌词是否为纯中文歌词（支持带英文衬词、数字、标点和LRC标记）
func IsChineseLyrics(lyrics string) bool {
	return common.IsChineseLyrics(lyrics)
}

// FormatChineseLyricsTranslation 将纯中文歌词格式化为包含 <original> 与 <translation> 标签的 Step 1 标准格式
func FormatChineseLyricsTranslation(lyrics string) string {
	return common.FormatChineseLyricsTranslation(lyrics)
}

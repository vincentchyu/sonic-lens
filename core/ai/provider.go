package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"go.uber.org/zap"

	"github.com/google/uuid"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/config"
	"github.com/vincentchyu/sonic-lens/core/log"
)

// TrackAlbumContext 表示单曲分析时复用的所属专辑轻量客观背景（仅源自本地持久化快照）。
type TrackAlbumContext struct {
	Source      string   `json:"source,omitempty"`
	AlbumID     int64    `json:"album_id,omitzero"`
	NeoDBUUID   string   `json:"neodb_uuid,omitempty"`
	AlbumTitle  string   `json:"album_title,omitempty"`
	ReleaseDate string   `json:"release_date,omitempty"`
	Company     string   `json:"company,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Description string   `json:"description,omitempty"`
}

// TrackAnalysisRequest 表示发送给大模型的歌曲分析请求
type TrackAnalysisRequest struct {
	Title             string             `json:"title"`
	Artist            string             `json:"artist"`
	Album             string             `json:"album"`
	Lyrics            string             `json:"lyrics"`
	LangSource        string             `json:"lang_source"`
	LangTarget        string             `json:"lang_target"`
	AlbumContext      *TrackAlbumContext `json:"album_context,omitempty"`
	FeedbackContext   string             `json:"feedback_context"`
	RequestedProvider string             `json:"-"`
	RequestedModel    string             `json:"-"`
}

// AlbumTrackContext 表示专辑分析时每首曲目的聚合上下文。
type AlbumTrackContext struct {
	TrackID          int64             `json:"track_id"`
	DiscNumber       int8              `json:"disc_number"`
	TrackNumber      int8              `json:"track_number"`
	Title            string            `json:"title"`
	InsightID        int64             `json:"insight_id"`
	InsightScore     int               `json:"insight_score"`
	AnalysisSummary  string            `json:"analysis_summary"`
	BackgroundInfo   string            `json:"background_info"`
	EraContext       string            `json:"era_context"`
	AnalysisSections map[string]string `json:"analysis_sections"`
}

// AlbumExternalComment 表示来自外部社区（如 NeoDB）的精选短评或长评摘录。
type AlbumExternalComment struct {
	Kind            string `json:"kind"`
	Author          string `json:"author,omitempty"`
	Rating          int    `json:"rating,omitzero"`
	FavouritesCount int    `json:"favourites_count,omitzero"`
	Content         string `json:"content"`
}

// AlbumExternalContext 表示发送给大模型的专辑外部中文资料与社区共识参考上下文。
type AlbumExternalContext struct {
	Source             string                 `json:"source"`
	SourceUUID         string                 `json:"source_uuid,omitempty"`
	SourceURL          string                 `json:"source_url,omitempty"`
	Title              string                 `json:"title,omitempty"`
	Company            string                 `json:"company,omitempty"`
	ReleaseDate        string                 `json:"release_date,omitempty"`
	Rating             float64                `json:"rating,omitzero"`
	RatingCount        int                    `json:"rating_count,omitzero"`
	RatingDistribution []int                  `json:"rating_distribution,omitempty"`
	Tags               []string               `json:"tags,omitempty"`
	Description        string                 `json:"description,omitempty"`
	Comments           []AlbumExternalComment `json:"comments,omitempty"`
	Reviews            []AlbumExternalComment `json:"reviews,omitempty"`
}

// AlbumAnalysisRequest 表示发送给大模型的专辑分析请求。
type AlbumAnalysisRequest struct {
	AlbumID           int64                 `json:"album_id"`
	Artist            string                `json:"artist"`
	Album             string                `json:"album"`
	ReleaseDate       string                `json:"release_date"`
	Genre             string                `json:"genre"`
	TrackCount        int                   `json:"track_count"`
	AnalyzedTracks    int                   `json:"analyzed_tracks"`
	TrackContexts     []AlbumTrackContext   `json:"track_contexts"`
	ExternalContext   *AlbumExternalContext `json:"external_context,omitempty"`
	FeedbackContext   string                `json:"feedback_context"`
	RequestedProvider string                `json:"-"`
	RequestedModel    string                `json:"-"`
}

// TrackAnalysisResult 表示大模型返回的结构化分析结果
type TrackAnalysisResult struct {
	LyricsTranslation string            `json:"lyrics_translation"`
	AnalysisSummary   string            `json:"analysis_summary"`
	AnalysisBySection map[string]string `json:"analysis_by_section"`
	BackgroundInfo    string            `json:"background_info"`
	EraContext        string            `json:"era_context"`
	Metadata          map[string]any    `json:"metadata"`
	LLMProvider       string            `json:"llm_provider"`
}

// UnmarshalJSON 兼容大模型偶发将 metadata 对象或数组误放入 analysis_by_section 内，或提前闭合 analysis_by_section 导致分节字段逸出到顶层的场景。
func (r *TrackAnalysisResult) UnmarshalJSON(data []byte) error {
	type trackAnalysisResultAlias struct {
		LyricsTranslation string                     `json:"lyrics_translation"`
		AnalysisSummary   string                     `json:"analysis_summary"`
		AnalysisBySection map[string]json.RawMessage `json:"analysis_by_section"`
		LiteraryAnalysis  string                     `json:"literary_analysis"`
		MusicalAnalysis   string                     `json:"musical_analysis"`
		CulturalContext   string                     `json:"cultural_context"`
		TranslationNotes  string                     `json:"translation_notes"`
		BackgroundInfo    string                     `json:"background_info"`
		EraContext        string                     `json:"era_context"`
		Metadata          map[string]any             `json:"metadata"`
		LLMProvider       string                     `json:"llm_provider"`
	}

	var aux trackAnalysisResultAlias
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}

	r.LyricsTranslation = aux.LyricsTranslation
	r.AnalysisSummary = aux.AnalysisSummary
	r.BackgroundInfo = aux.BackgroundInfo
	r.EraContext = aux.EraContext
	r.Metadata = aux.Metadata
	r.LLMProvider = aux.LLMProvider

	sections, liftedMeta := normalizeAnalysisSectionRawMap(aux.AnalysisBySection)
	for key, topVal := range map[string]string{
		"literary_analysis": aux.LiteraryAnalysis,
		"musical_analysis":  aux.MusicalAnalysis,
		"cultural_context":  aux.CulturalContext,
		"translation_notes": aux.TranslationNotes,
	} {
		if strings.TrimSpace(sections[key]) == "" && strings.TrimSpace(topVal) != "" {
			sections[key] = topVal
		}
	}
	if strings.TrimSpace(r.BackgroundInfo) == "" && strings.TrimSpace(sections["background_info"]) != "" {
		r.BackgroundInfo = sections["background_info"]
		delete(sections, "background_info")
	}
	if strings.TrimSpace(r.EraContext) == "" && strings.TrimSpace(sections["era_context"]) != "" {
		r.EraContext = sections["era_context"]
		delete(sections, "era_context")
	}
	r.AnalysisBySection = sections
	if len(r.Metadata) == 0 && len(liftedMeta) > 0 {
		r.Metadata = liftedMeta
	}
	return nil
}

// Validate 确保 Step 3 深度解析包含有效总结或分节内容。
func (r *TrackAnalysisResult) Validate() error {
	if !isPlaceholderInsightText(r.AnalysisSummary) {
		return nil
	}
	for _, value := range r.AnalysisBySection {
		if !isPlaceholderInsightText(value) {
			return nil
		}
	}
	return errors.New("Step 3 分析结果为空或仅包含占位符")
}

func normalizeAnalysisSectionRawMap(rawMap map[string]json.RawMessage) (map[string]string, map[string]any) {
	if len(rawMap) == 0 {
		return map[string]string{}, nil
	}

	sections := make(map[string]string, len(rawMap))
	var liftedMeta map[string]any

	for key, rawVal := range rawMap {
		trimmed := strings.TrimSpace(string(rawVal))
		if trimmed == "" || trimmed == "null" {
			continue
		}

		var strVal string
		if err := json.Unmarshal(rawVal, &strVal); err == nil {
			sections[key] = strVal
			continue
		}

		if key == "metadata" {
			var metaObj map[string]any
			if err := json.Unmarshal(rawVal, &metaObj); err == nil {
				liftedMeta = metaObj
				continue
			}
		}

		var strSlice []string
		if err := json.Unmarshal(rawVal, &strSlice); err == nil {
			sections[key] = strings.Join(strSlice, " / ")
			continue
		}

		sections[key] = trimmed
	}

	return sections, liftedMeta
}

// AlbumAnalysisResult 表示大模型返回的专辑结构化分析结果。
type AlbumAnalysisResult struct {
	AnalysisSummary   string            `json:"analysis_summary"`
	AnalysisBySection map[string]string `json:"analysis_by_section"`
	BackgroundInfo    string            `json:"background_info"`
	EraContext        string            `json:"era_context"`
	Metadata          map[string]any    `json:"metadata"`
	LLMProvider       string            `json:"llm_provider"`
}

// UnmarshalJSON 兼容大模型偶发将 metadata 误放入 analysis_by_section 内，或提前闭合对象导致专辑分节字段逸出到顶层的场景。
func (r *AlbumAnalysisResult) UnmarshalJSON(data []byte) error {
	type albumAnalysisResultAlias struct {
		AnalysisSummary         string                     `json:"analysis_summary"`
		AnalysisBySection       map[string]json.RawMessage `json:"analysis_by_section"`
		AlbumPositioning        string                     `json:"album_positioning"`
		ThemeAndNarrative       string                     `json:"theme_and_narrative"`
		LiteraryAnalysis        string                     `json:"literary_analysis"`
		MusicalAnalysis         string                     `json:"musical_analysis"`
		AuthorMotivation        string                     `json:"author_motivation"`
		PhilosophicalReflection string                     `json:"philosophical_reflection"`
		KeyTracks               string                     `json:"key_tracks"`
		ListeningGuide          string                     `json:"listening_guide"`
		BackgroundInfo          string                     `json:"background_info"`
		EraContext              string                     `json:"era_context"`
		Metadata                map[string]any             `json:"metadata"`
		LLMProvider             string                     `json:"llm_provider"`
	}

	var aux albumAnalysisResultAlias
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}

	r.AnalysisSummary = aux.AnalysisSummary
	r.BackgroundInfo = aux.BackgroundInfo
	r.EraContext = aux.EraContext
	r.Metadata = aux.Metadata
	r.LLMProvider = aux.LLMProvider

	sections, liftedMeta := normalizeAnalysisSectionRawMap(aux.AnalysisBySection)
	for key, topVal := range map[string]string{
		"album_positioning":        aux.AlbumPositioning,
		"theme_and_narrative":      aux.ThemeAndNarrative,
		"literary_analysis":        aux.LiteraryAnalysis,
		"musical_analysis":         aux.MusicalAnalysis,
		"author_motivation":        aux.AuthorMotivation,
		"philosophical_reflection": aux.PhilosophicalReflection,
		"key_tracks":               aux.KeyTracks,
		"listening_guide":          aux.ListeningGuide,
	} {
		if strings.TrimSpace(sections[key]) == "" && strings.TrimSpace(topVal) != "" {
			sections[key] = topVal
		}
	}
	if strings.TrimSpace(r.BackgroundInfo) == "" && strings.TrimSpace(sections["background_info"]) != "" {
		r.BackgroundInfo = sections["background_info"]
		delete(sections, "background_info")
	}
	if strings.TrimSpace(r.EraContext) == "" && strings.TrimSpace(sections["era_context"]) != "" {
		r.EraContext = sections["era_context"]
		delete(sections, "era_context")
	}
	r.AnalysisBySection = sections
	if len(r.Metadata) == 0 && len(liftedMeta) > 0 {
		r.Metadata = liftedMeta
	}
	return nil
}

// Validate 确保专辑深度解析包含有效总结或分节内容，拦截空结果与纯占位符输出。
func (r *AlbumAnalysisResult) Validate() error {
	if r == nil {
		return errors.New("专辑分析结果为空")
	}
	if !isPlaceholderInsightText(r.AnalysisSummary) {
		return nil
	}
	for _, value := range r.AnalysisBySection {
		if !isPlaceholderInsightText(value) {
			return nil
		}
	}
	return errors.New("专辑分析结果为空或仅包含占位符")
}

// LLMProvider 抽象大模型提供方
// 通过该接口，可以为 Gemini、Ollama、Doubao 等不同大模型实现各自的适配器。
type LLMProvider interface {
	AnalyzeTrack(ctx context.Context, req TrackAnalysisRequest) (*TrackAnalysisResult, error)
	AnalyzeAlbum(ctx context.Context, req AlbumAnalysisRequest) (*AlbumAnalysisResult, error)
	// AnalyzeTrackStream 返回流式分析结果
	// Deprecated: 流式接口已废弃，后续不再维护与优化
	AnalyzeTrackStream(ctx context.Context, req TrackAnalysisRequest) (<-chan string, error)
}

// RawChatClient 定义底层的通用 Chat 接口，用于支持多步分析流程
type RawChatClient interface {
	SendChatRequest(
		ctx context.Context, req TrackAnalysisRequest, systemPrompt, userPrompt string, schema map[string]any,
		step string,
	) (string, error)
	SaveCallLog(
		ctx context.Context, req TrackAnalysisRequest, requestJSON string, respJSON string, callErr error,
		startTime time.Time, callType string,
	)
	GetProviderName() string
	GetModelName() string
}

// mapRawStepToProgressCode 将底层步骤名映射为结构化任务步骤代码。
func mapRawStepToProgressCode(step string) common.InsightJobStepCode {
	switch step {
	case "sync_step1":
		return common.InsightJobStepTranslateLyrics
	case "sync_step2":
		return common.InsightJobStepAppreciateLyrics
	case "sync_step3":
		return common.InsightJobStepDeepAnalysis
	default:
		return ""
	}
}

type stepValidator interface {
	Validate() error
}

type trackInsightAppreciateSegment struct {
	Original    string `json:"original"`
	Translation string `json:"translation"`
	Explain     string `json:"explain"`
}

type trackInsightStep2Response struct {
	Segments           []trackInsightAppreciateSegment `json:"segments"`
	AppreciateAnalysis string                          `json:"appreciate_analysis"`
}

func (r trackInsightStep2Response) Render() (string, error) {
	if len(r.Segments) > 0 {
		return formatTrackInsightAppreciateSegments(r.Segments)
	}

	fallback := strings.TrimSpace(r.AppreciateAnalysis)
	if fallback == "" || isPlaceholderInsightText(fallback) {
		return "", errors.New("Step 2 未返回有效的 segments 或分段赏析内容")
	}
	if !strings.Contains(fallback, "<explain>") || utf8.RuneCountInString(fallback) < 20 {
		return "", errors.New("Step 2 回退分段赏析缺少有效 <explain> 解读内容")
	}
	return fallback, nil
}

func (r trackInsightStep2Response) Validate() error {
	_, err := r.Render()
	return err
}

func isPlaceholderInsightText(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return true
	}
	lower := strings.ToLower(trimmed)
	switch lower {
	case "...", "…", "invalid", "n/a", "na", "null", "none", "tbd", "todo":
		return true
	}
	return strings.Trim(trimmed, ".…。·-—_") == ""
}

func formatTrackInsightAppreciateSegments(segments []trackInsightAppreciateSegment) (string, error) {
	if len(segments) == 0 {
		return "", errors.New("Step 2 segments 为空")
	}

	rendered := make([]string, 0, len(segments))
	totalExplainRunes := 0

	for _, seg := range segments {
		orig := strings.TrimSpace(seg.Original)
		trans := strings.TrimSpace(seg.Translation)
		explain := strings.TrimSpace(seg.Explain)

		if orig == "" && trans == "" && explain == "" {
			continue
		}
		if isPlaceholderInsightText(explain) {
			return "", errors.New("Step 2 segment 包含空或占位符 explain")
		}
		if isPlaceholderInsightText(orig) {
			return "", errors.New("Step 2 segment 包含空或占位符 original")
		}

		totalExplainRunes += utf8.RuneCountInString(explain)
		block := fmt.Sprintf(
			"<original>%s</original>\n<translation>%s</translation>\n<explain>%s</explain>",
			orig,
			trans,
			explain,
		)
		rendered = append(rendered, block)
	}

	if len(rendered) == 0 || totalExplainRunes < 12 {
		return "", errors.New("Step 2 有效分段赏析内容过短")
	}
	return strings.Join(rendered, "\n\n"), nil
}

// executeStepWithRetry 封装单步 LLM 请求与 JSON 解析，带有退避重试机制（最多重试 maxRetries 次）
func executeStepWithRetry(
	ctx context.Context, client RawChatClient, req TrackAnalysisRequest,
	systemPrompt, userPrompt string, schema map[string]any, step string, v any,
) error {
	const maxRetries = 2
	var lastErr error
	stepCode := mapRawStepToProgressCode(step)

	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			if stepCode != "" {
				common.ReportInsightJobProgress(
					ctx, common.InsightJobProgressEvent{
						StepCode: stepCode,
						Status:   common.InsightJobStepStatusRunning,
						Attempt:  attempt,
						Note:     fmt.Sprintf("第 %d 次重试中", attempt),
					},
				)
			}
			time.Sleep(time.Duration(attempt*500) * time.Millisecond)
			log.Warn(
				ctx, "AI 单步分析请求失败，触发自动重试",
				zap.Int("attempt", attempt),
				zap.String("step", step),
				zap.Error(lastErr),
			)
		}

		respStr, err := client.SendChatRequest(ctx, req, systemPrompt, userPrompt, schema, step)
		if err != nil {
			lastErr = err
			continue
		}

		if err := parseJSONStep(ctx, respStr, v); err != nil {
			lastErr = err
			continue
		}

		if validator, ok := v.(stepValidator); ok {
			if err := validator.Validate(); err != nil {
				lastErr = err
				continue
			}
		}

		return nil
	}

	return lastErr
}

// albumAnalysisRetrySleep 可在单元测试中替换，避免等待真实退避时间。
var albumAnalysisRetrySleep = sleepWithContext

func sleepWithContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// executeAlbumAnalysisWithRetry 统一收口专辑分析的退避重试、结果有效性校验与重试进度上报，
// 避免各 Provider 各自重复实现或因单次网络瞬断（如 unexpected EOF）导致整任务直接失败。
func executeAlbumAnalysisWithRetry(
	ctx context.Context,
	providerName string,
	attemptFn func(context.Context) (*AlbumAnalysisResult, error),
) (*AlbumAnalysisResult, error) {
	const maxRetries = 2
	var lastErr error

	for attempt := range maxRetries + 1 {
		if attempt > 0 {
			if ctx.Err() != nil {
				if lastErr != nil {
					return nil, lastErr
				}
				return nil, ctx.Err()
			}
			common.ReportInsightJobProgress(
				ctx, common.InsightJobProgressEvent{
					StepCode: common.InsightJobStepAlbumSynthesis,
					Status:   common.InsightJobStepStatusRunning,
					Attempt:  attempt,
					Note:     fmt.Sprintf("第 %d 次重试中", attempt),
				},
			)
			if err := albumAnalysisRetrySleep(ctx, time.Duration(attempt)*500*time.Millisecond); err != nil {
				return nil, err
			}
			log.Warn(
				ctx, "AI 专辑分析请求失败，触发自动重试",
				zap.String("provider", providerName),
				zap.Int("attempt", attempt),
				zap.Error(lastErr),
			)
		}

		res, err := attemptFn(ctx)
		if err != nil {
			lastErr = err
			if errors.Is(err, context.Canceled) {
				return nil, err
			}
			continue
		}
		if res == nil {
			lastErr = errors.New("专辑分析结果为空")
			continue
		}
		if err := res.Validate(); err != nil {
			lastErr = err
			continue
		}
		return res, nil
	}

	return nil, lastErr
}

// multiStepAnalyzeTrack 执行多步曲目分析调用流程，包含容错重试、优雅降级与纯音乐检测跳过
func multiStepAnalyzeTrack(ctx context.Context, client RawChatClient, req TrackAnalysisRequest) (
	*TrackAnalysisResult, error,
) {
	// 如果 context 中没有 JobID，我们生成一个临时的 UUID 用于串联多轮对话流水
	if ctx.Value(common.ContextKeyJobID) == nil {
		ctx = context.WithValue(ctx, common.ContextKeyJobID, "multi-step-"+uuid.NewString())
	}

	var lyricsTranslation string
	var appreciateAnalysis string
	isInstrumental := IsInstrumentalOrEmptyLyrics(req)
	isChinese := IsChineseLyrics(req.Lyrics)

	// Step 1: Lyrics Translation
	if isInstrumental {
		log.Info(ctx, "检测到纯音乐/无歌词曲目，自动跳过 Step 1 翻译 LLM 调用", zap.String("track", req.Title))
		lyricsTranslation = "[纯音乐 / 无歌词曲目]"
		common.ReportInsightJobProgress(
			ctx, common.InsightJobProgressEvent{
				StepCode: common.InsightJobStepTranslateLyrics,
				Status:   common.InsightJobStepStatusSkipped,
				Note:     "纯音乐/无歌词，已跳过",
			},
		)
	} else if isChinese {
		log.Info(
			ctx, "检测到纯中文歌词，自动跳过 Step 1 翻译 LLM 调用，使用本地格式化结果", zap.String("track", req.Title),
		)
		lyricsTranslation = FormatChineseLyricsTranslation(req.Lyrics)
		common.ReportInsightJobProgress(
			ctx, common.InsightJobProgressEvent{
				StepCode: common.InsightJobStepTranslateLyrics,
				Status:   common.InsightJobStepStatusSkipped,
				Note:     "纯中文歌词，本地格式化完成",
			},
		)
	} else {
		common.ReportInsightJobProgress(
			ctx, common.InsightJobProgressEvent{
				StepCode: common.InsightJobStepTranslateLyrics,
				Status:   common.InsightJobStepStatusRunning,
			},
		)
		sys1 := buildTrackInsightStep1SystemPrompt(req)
		schema1 := GetTrackInsightStep1Schema()
		usr1 := buildTrackInsightUserPrompt(req)
		var res1 struct {
			LyricsTranslation string `json:"lyrics_translation"`
		}
		if err := executeStepWithRetry(ctx, client, req, sys1, usr1, schema1, "sync_step1", &res1); err != nil {
			log.Warn(ctx, "Step 1 歌词翻译多次重试后仍失败，触发优雅降级", zap.Error(err))
			lyricsTranslation = "[歌词翻译暂时缺失]"
			common.ReportInsightJobProgress(
				ctx, common.InsightJobProgressEvent{
					StepCode: common.InsightJobStepTranslateLyrics,
					Status:   common.InsightJobStepStatusDegraded,
					Note:     "重试后降级继续",
				},
			)
		} else {
			lyricsTranslation = res1.LyricsTranslation
			common.ReportInsightJobProgress(
				ctx, common.InsightJobProgressEvent{
					StepCode: common.InsightJobStepTranslateLyrics,
					Status:   common.InsightJobStepStatusCompleted,
				},
			)
		}
	}

	// Step 2: Appreciate Analysis
	if isInstrumental {
		log.Info(ctx, "检测到纯音乐/无歌词曲目，自动跳过 Step 2 分段赏析 LLM 调用", zap.String("track", req.Title))
		appreciateAnalysis = "[纯音乐曲目，无需逐句歌词赏析，详见下文风格与编曲分析]"
		common.ReportInsightJobProgress(
			ctx, common.InsightJobProgressEvent{
				StepCode: common.InsightJobStepAppreciateLyrics,
				Status:   common.InsightJobStepStatusSkipped,
				Note:     "纯音乐曲目，已跳过",
			},
		)
	} else {
		common.ReportInsightJobProgress(
			ctx, common.InsightJobProgressEvent{
				StepCode: common.InsightJobStepAppreciateLyrics,
				Status:   common.InsightJobStepStatusRunning,
			},
		)
		sys2 := buildTrackInsightStep2SystemPrompt(req, lyricsTranslation)
		schema2 := GetTrackInsightStep2Schema()
		usr2 := buildTrackInsightUserPrompt(req)
		var res2 trackInsightStep2Response
		if err := executeStepWithRetry(ctx, client, req, sys2, usr2, schema2, "sync_step2", &res2); err != nil {
			log.Warn(ctx, "Step 2 分段解读多次重试后仍失败，触发优雅降级", zap.Error(err))
			appreciateAnalysis = "[分段解读暂时缺失]"
			common.ReportInsightJobProgress(
				ctx, common.InsightJobProgressEvent{
					StepCode: common.InsightJobStepAppreciateLyrics,
					Status:   common.InsightJobStepStatusDegraded,
					Note:     "重试后降级继续",
				},
			)
		} else {
			rendered, renderErr := res2.Render()
			if renderErr != nil {
				appreciateAnalysis = "[分段解读暂时缺失]"
			} else {
				appreciateAnalysis = rendered
			}
			common.ReportInsightJobProgress(
				ctx, common.InsightJobProgressEvent{
					StepCode: common.InsightJobStepAppreciateLyrics,
					Status:   common.InsightJobStepStatusCompleted,
				},
			)
		}
	}

	// Step 3: Deep Analysis & Metadata
	common.ReportInsightJobProgress(
		ctx, common.InsightJobProgressEvent{
			StepCode: common.InsightJobStepDeepAnalysis,
			Status:   common.InsightJobStepStatusRunning,
		},
	)
	sys3 := buildTrackInsightStep3SystemPrompt(req, lyricsTranslation, appreciateAnalysis)
	schema3 := GetTrackInsightStep3Schema()
	usr3 := buildTrackInsightUserPrompt(req)
	var res3 TrackAnalysisResult
	if err := executeStepWithRetry(ctx, client, req, sys3, usr3, schema3, "sync_step3", &res3); err != nil {
		log.Warn(ctx, "Step 3 综合评价多次重试后仍失败，尝试降级合成结果", zap.Error(err))
		if lyricsTranslation != "" || appreciateAnalysis != "" {
			res3 = TrackAnalysisResult{
				AnalysisSummary: "已完成歌词与分段解析，综合评价生成超时。",
				AnalysisBySection: map[string]string{
					"literary_analysis": "综合文学分析生成失败或超时。",
				},
			}
			common.ReportInsightJobProgress(
				ctx, common.InsightJobProgressEvent{
					StepCode: common.InsightJobStepDeepAnalysis,
					Status:   common.InsightJobStepStatusDegraded,
					Note:     "超时降级合成",
				},
			)
		} else {
			common.ReportInsightJobProgress(
				ctx, common.InsightJobProgressEvent{
					StepCode: common.InsightJobStepDeepAnalysis,
					Status:   common.InsightJobStepStatusFailed,
					Note:     err.Error(),
				},
			)
			return nil, fmt.Errorf("多步分析全部步骤均失败: %w", err)
		}
	} else {
		common.ReportInsightJobProgress(
			ctx, common.InsightJobProgressEvent{
				StepCode: common.InsightJobStepDeepAnalysis,
				Status:   common.InsightJobStepStatusCompleted,
			},
		)
	}

	// Merge all steps
	finalResult := &res3
	finalResult.LyricsTranslation = lyricsTranslation
	if finalResult.AnalysisBySection == nil {
		finalResult.AnalysisBySection = make(map[string]string)
	}
	finalResult.AnalysisBySection["appreciate_analysis"] = appreciateAnalysis

	// Add Provider Name
	finalResult.LLMProvider = client.GetProviderName() + ":" + client.GetModelName()

	return finalResult, nil
}

// parseJSONStep 解析单步返回的 JSON，并在失败时尝试提取与修复顶层提前闭合
func parseJSONStep(ctx context.Context, raw string, v any) error {
	normalized := repairPrematureTopLevelObjectClosure(TrimCodeFence(raw))
	err := json.Unmarshal([]byte(normalized), v)
	if err == nil {
		return nil
	}
	if extracted := extractJSON(normalized); extracted != "" {
		repaired := repairPrematureTopLevelObjectClosure(extracted)
		if err2 := json.Unmarshal([]byte(repaired), v); err2 == nil {
			return nil
		}
	}
	log.Error(
		ctx, "JSON parsing failed in step", zap.Error(err), zap.Int("raw_len", len(normalized)),
		zap.String("raw_tail", tailString(normalized, 200)),
	)
	return err
}

func tailString(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

// 公共模型参数（适用于音眸分析的 JSON 结构化输出场景）
const (
	DefaultInsightTemperature = 0.2
	DefaultThinkingBudget     = 8192
)

// NewProviderFromConfig 根据全局配置选择并初始化默认的大模型 Provider。
func NewProviderFromConfig() (LLMProvider, error) {
	aiCfg := config.ConfigObj.AI
	selection, err := ResolveProviderSelection(ProviderSelectionInput{Provider: aiCfg.Provider})
	if err != nil {
		return nil, err
	}
	return NewProviderBySelection(selection.Platform, selection.Model)
}

// NewProviderByName 根据 Provider 名称从配置中初始化并返回对应的 Provider。
func NewProviderByName(name string) (LLMProvider, error) {
	platform := common.ParseAIModelPlatform(name)
	if !platform.IsValid() {
		return nil, errors.New("不支持的 AI provider: " + name)
	}
	factory, err := getProviderFactory(platform)
	if err != nil {
		return nil, err
	}
	return factory.Create("")
}

// NewProviderBySelection 根据平台和模型创建对应的 Provider。
func NewProviderBySelection(platform common.AIModelPlatform, model string) (LLMProvider, error) {
	factory, err := getProviderFactory(platform)
	if err != nil {
		return nil, err
	}
	return factory.Create(model)
}

// TrimCodeFence 去掉可能存在的 ```json ``` 包裹
func TrimCodeFence(s string) string {
	if len(s) == 0 {
		return s
	}
	s = strings.TrimSpace(s)
	// 粗略处理即可，避免引入额外依赖
	if trimmed, ok := strings.CutPrefix(s, "```json"); ok {
		s = trimmed
	} else if trimmed, ok := strings.CutPrefix(s, "```"); ok {
		s = trimmed
	}
	s = strings.TrimSuffix(s, "```")
	return strings.TrimSpace(s)
}

// extractJSON 尝试从杂乱文本中提取第一个 JSON 块
func extractJSON(s string) string {
	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")
	if start != -1 && end != -1 && end >= start {
		return s[start : end+1]
	}
	return ""
}

// repairPrematureTopLevelObjectClosure 修复模型偶发返回的“顶层对象提前闭合”问题。
// 典型场景是输出形如 `{"a":1},"b":2}`，这里会移除多余的那个 `}`。
func repairPrematureTopLevelObjectClosure(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}

	var builder strings.Builder
	builder.Grow(len(s))

	depth := 0
	inString := false
	escaped := false
	changed := false

	for i := 0; i < len(s); i++ {
		ch := s[i]
		if inString {
			builder.WriteByte(ch)
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' {
				inString = false
			}
			continue
		}

		switch ch {
		case '"':
			inString = true
			builder.WriteByte(ch)
		case '{':
			depth++
			builder.WriteByte(ch)
		case '}':
			if depth == 0 {
				changed = true
				continue
			}
			if depth == 1 && nextNonSpaceByte(s, i+1) == ',' {
				changed = true
				continue
			}
			depth--
			builder.WriteByte(ch)
		default:
			builder.WriteByte(ch)
		}
	}

	if !changed {
		return s
	}
	return builder.String()
}

func nextNonSpaceByte(s string, start int) byte {
	for i := start; i < len(s); i++ {
		switch s[i] {
		case ' ', '\n', '\r', '\t':
			continue
		default:
			return s[i]
		}
	}
	return 0
}

// CleanLyrics 清洗歌词，去除 LRC 时间戳和元数据（如 [ar: artist], [ti: title], [00:12.34]）
func CleanLyrics(lyrics string) string {
	// 匹配 LRC 时间戳，如 [00:12.34], [00:12.345], [01:02.03]
	reTimestamp := regexp.MustCompile(`\[\d{2}:\d{2}(?:\.\d{2,3})?\]`)
	// 匹配 LRC 元数据标签，如 [ar:artist], [ti:title], [al:album], [by:creator], [offset:0]
	reTag := regexp.MustCompile(`^\[[a-z]{1,10}:.*\]$`)
	// 匹配段落标记，如 [Verse], [Chorus], [Bridge]
	reSection := regexp.MustCompile(`^\[[A-Za-z\s]+\]$`)

	lines := strings.Split(lyrics, "\n")
	var cleanedLines []string

	for _, line := range lines {
		trimmedLine := strings.TrimSpace(line)
		if trimmedLine == "" {
			cleanedLines = append(cleanedLines, line)
			continue
		}

		// 如果整行是元数据标签或段落标记，记录但不包含在核心歌词中（或者根据需求保留空行）
		if reTag.MatchString(trimmedLine) || reSection.MatchString(trimmedLine) {
			continue
		}

		// 去除行内的所有时间戳
		cleanedLine := reTimestamp.ReplaceAllString(line, "")
		cleanedLine = strings.TrimSpace(cleanedLine)

		if cleanedLine != "" {
			cleanedLines = append(cleanedLines, cleanedLine)
		}
	}

	return strings.TrimSpace(strings.Join(cleanedLines, "\n"))
}

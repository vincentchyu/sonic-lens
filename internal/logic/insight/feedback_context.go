package insight

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	goredis "github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/ai"
	"github.com/vincentchyu/sonic-lens/core/log"
	coreredis "github.com/vincentchyu/sonic-lens/core/redis"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

const (
	feedbackDistillSingleCommentThreshold = 300
	feedbackDistillTotalCommentThreshold  = 500
	feedbackDistillCommentCountThreshold  = 3
	feedbackDistillMaxItems               = 10
	feedbackDistillMaxInputRunes          = 6000
	feedbackDistillTimeoutCloud           = 45 * time.Second
	feedbackDistillTimeoutLocal           = 120 * time.Second
	feedbackDistillCacheTTL               = 7 * 24 * time.Hour
	feedbackDistillRedisTimeout           = 2 * time.Second
	feedbackFallbackTotalBudget           = 2000
	feedbackFallbackLatestBudget          = 1200
	feedbackExcerptMaxTotalRunes          = 4000
)

var (
	readFeedbackDistillCacheFn  = defaultReadFeedbackDistillCache
	writeFeedbackDistillCacheFn = defaultWriteFeedbackDistillCache
)

type insightSourceSnapshot struct {
	Summary        string
	Sections       map[string]string
	BackgroundInfo string
	EraContext     string
}

type feedbackContextResolveInput struct {
	TargetType        common.AnalysisTargetType
	TargetKey         string
	TargetTitle       string
	Artist            string
	Album             string
	Track             string
	History           []*InsightFeedbackHistoryItem
	SourceSnapshots   map[int64]*insightSourceSnapshot
	RequestedProvider string
	RequestedModel    string
	ProgressStepCode  common.InsightJobStepCode
}

type feedbackDistillCacheEntry struct {
	Rendered string `json:"rendered"`
}

func defaultReadFeedbackDistillCache(ctx context.Context, key string) (string, bool) {
	client := coreredis.GetRedisClient()
	if client == nil {
		return "", false
	}
	readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), feedbackDistillRedisTimeout)
	defer cancel()

	raw, err := client.Get(readCtx, key).Result()
	if err != nil {
		if !errors.Is(err, goredis.Nil) {
			log.Warn(ctx, "读取反馈提纯缓存失败", zap.String("cache_key", key), zap.Error(err))
		}
		return "", false
	}
	var entry feedbackDistillCacheEntry
	if err := json.Unmarshal([]byte(raw), &entry); err != nil {
		return "", false
	}
	trimmed := strings.TrimSpace(entry.Rendered)
	return trimmed, trimmed != ""
}

func defaultWriteFeedbackDistillCache(ctx context.Context, key string, rendered string) {
	client := coreredis.GetRedisClient()
	if client == nil || strings.TrimSpace(rendered) == "" {
		return
	}
	payload, err := json.Marshal(feedbackDistillCacheEntry{Rendered: rendered})
	if err != nil {
		return
	}
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), feedbackDistillRedisTimeout)
	defer cancel()

	if err := client.Set(writeCtx, key, payload, feedbackDistillCacheTTL).Err(); err != nil {
		log.Warn(ctx, "写入反馈提纯缓存失败", zap.String("cache_key", key), zap.Error(err))
	}
}

func buildAlbumSourceSnapshots(insights []*model.AlbumInsight) map[int64]*insightSourceSnapshot {
	if len(insights) == 0 {
		return nil
	}
	snapshots := make(map[int64]*insightSourceSnapshot, len(insights))
	for _, item := range insights {
		if item == nil {
			continue
		}
		snapshots[item.ID] = &insightSourceSnapshot{
			Summary:        item.AnalysisSummary,
			Sections:       maps.Clone(item.AnalysisBySection),
			BackgroundInfo: item.BackgroundInfo,
			EraContext:     item.EraContext,
		}
	}
	return snapshots
}

func buildTrackSourceSnapshots(insights []*model.TrackInsight) map[int64]*insightSourceSnapshot {
	if len(insights) == 0 {
		return nil
	}
	snapshots := make(map[int64]*insightSourceSnapshot, len(insights))
	for _, item := range insights {
		if item == nil {
			continue
		}
		snapshots[item.ID] = &insightSourceSnapshot{
			Summary:        item.AnalysisSummary,
			Sections:       maps.Clone(item.AnalysisBySection),
			BackgroundInfo: item.BackgroundInfo,
			EraContext:     item.EraContext,
		}
	}
	return snapshots
}

func collectFeedbackInsightIDs(history []*InsightFeedbackHistoryItem) []int64 {
	seen := make(map[int64]struct{}, len(history))
	ids := make([]int64, 0, len(history))
	for _, item := range history {
		if item == nil || item.InsightID <= 0 {
			continue
		}
		if _, exists := seen[item.InsightID]; exists {
			continue
		}
		seen[item.InsightID] = struct{}{}
		ids = append(ids, item.InsightID)
	}
	return ids
}

// resolveFeedbackDistillTimeout 按模型部署形态动态分配提纯超时，避免本地推理模型被短超时误杀。
func resolveFeedbackDistillTimeout(llm ai.LLMProvider) time.Duration {
	if base, ok := llm.(interface{ GetProviderName() string }); ok {
		switch strings.ToLower(strings.TrimSpace(base.GetProviderName())) {
		case string(common.AIModelPlatformOMLX), string(common.AIModelPlatformOllama):
			return feedbackDistillTimeoutLocal
		}
	}
	return feedbackDistillTimeoutCloud
}

// buildInsightSourceExcerpt 在本地按结构化字段截取被评旧稿切片（0 LLM 成本），仅供提纯器消解指代。
// 无 section_key 时按所有非空分节均匀分配预算，避免字母序靠后的分节（如 philosophical_reflection）被挤掉。
func buildInsightSourceExcerpt(snap *insightSourceSnapshot, sectionKey string) string {
	if snap == nil {
		return ""
	}
	trimmedSection := strings.TrimSpace(sectionKey)
	var parts []string

	if trimmedSection != "" {
		if summary := truncateFeedbackTextAtBoundary(snap.Summary, 400); summary != "" {
			parts = append(parts, "总评摘要："+summary)
		}
		var sectionText string
		switch trimmedSection {
		case "analysis_summary":
			sectionText = snap.Summary
		case "background_info":
			sectionText = snap.BackgroundInfo
		case "era_context":
			sectionText = snap.EraContext
		default:
			sectionText = snap.Sections[trimmedSection]
		}
		if sec := truncateFeedbackTextAtBoundary(sectionText, 1200); sec != "" {
			parts = append(parts, fmt.Sprintf("被评分区[%s]：%s", trimmedSection, sec))
		}
		return truncateFeedbackTextAtBoundary(strings.Join(parts, "\n"), feedbackExcerptMaxTotalRunes)
	}

	type excerptField struct {
		label string
		text  string
	}
	fields := make([]excerptField, 0, len(snap.Sections)+3)
	if s := strings.TrimSpace(snap.Summary); s != "" {
		fields = append(fields, excerptField{label: "总评", text: s})
	}
	for _, key := range slices.Sorted(maps.Keys(snap.Sections)) {
		if s := strings.TrimSpace(snap.Sections[key]); s != "" {
			fields = append(fields, excerptField{label: fmt.Sprintf("[%s]", key), text: s})
		}
	}
	if s := strings.TrimSpace(snap.BackgroundInfo); s != "" {
		fields = append(fields, excerptField{label: "[background_info]", text: s})
	}
	if s := strings.TrimSpace(snap.EraContext); s != "" {
		fields = append(fields, excerptField{label: "[era_context]", text: s})
	}
	if len(fields) == 0 {
		return ""
	}

	// 计算总长度：未超预算则全文保留，超预算则按字段均分并保证每个字段至少能看到核心内容。
	totalRunes := 0
	for _, f := range fields {
		totalRunes += utf8.RuneCountInString(f.text)
	}
	perFieldBudget := feedbackExcerptMaxTotalRunes
	if totalRunes > feedbackExcerptMaxTotalRunes {
		perFieldBudget = max(120, feedbackExcerptMaxTotalRunes/len(fields))
	}

	for _, f := range fields {
		snippet := truncateFeedbackTextAtBoundary(f.text, perFieldBudget)
		if snippet == "" {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s %s", f.label, snippet))
	}
	return strings.Join(parts, "\n")
}

// truncateFeedbackTextAtBoundary 优先在自然段或句末标点处截断，避免长文在半句话处硬断。
func truncateFeedbackTextAtBoundary(raw string, maxRunes int) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || maxRunes <= 0 {
		return ""
	}
	runes := []rune(trimmed)
	if len(runes) <= maxRunes {
		return trimmed
	}

	minKeep := max(1, (maxRunes*6)/10)
	cutIdx := -1
	for i := maxRunes - 1; i >= minKeep; i-- {
		switch runes[i] {
		case '\n', '。', '！', '？', '；', ';', '!', '?':
			cutIdx = i + 1
		}
		if cutIdx > 0 {
			break
		}
	}
	if cutIdx > 0 {
		return strings.TrimSpace(string(runes[:cutIdx])) + "..."
	}
	return strings.TrimSpace(string(runes[:maxRunes])) + "..."
}

func filterEffectiveFeedbackHistory(history []*InsightFeedbackHistoryItem) []*InsightFeedbackHistoryItem {
	items := make([]*InsightFeedbackHistoryItem, 0, len(history))
	for _, item := range history {
		if item == nil {
			continue
		}
		if item.Score < 0 || (item.Score > 0 && strings.TrimSpace(item.Comment) != "") {
			items = append(items, item)
		}
	}
	return items
}

func collectFeedbackStats(items []*InsightFeedbackHistoryItem) (
	reasonCounts map[string]int, sectionCounts map[string]int,
) {
	reasonCounts = make(map[string]int)
	sectionCounts = make(map[string]int)
	for _, item := range items {
		if item.Score < 0 {
			for _, reason := range item.ReasonCodes {
				if trimmed := strings.TrimSpace(reason); trimmed != "" {
					reasonCounts[trimmed]++
				}
			}
		}
		if section := strings.TrimSpace(item.SectionKey); section != "" {
			sectionCounts[section]++
		}
	}
	return reasonCounts, sectionCounts
}

func shouldDistillFeedback(items []*InsightFeedbackHistoryItem) bool {
	if len(items) == 0 {
		return false
	}
	commentCount := 0
	totalRunes := 0
	for _, item := range items {
		comment := strings.TrimSpace(item.Comment)
		if comment == "" {
			continue
		}
		commentCount++
		rLen := utf8.RuneCountInString(comment)
		if rLen > feedbackDistillSingleCommentThreshold {
			return true
		}
		totalRunes += rLen
	}
	return totalRunes > feedbackDistillTotalCommentThreshold || commentCount > feedbackDistillCommentCountThreshold
}

func buildFeedbackDistillItems(
	items []*InsightFeedbackHistoryItem,
	snapshots map[int64]*insightSourceSnapshot,
) []ai.FeedbackDistillItem {
	distillItems := make([]ai.FeedbackDistillItem, 0, min(len(items), feedbackDistillMaxItems))
	usedRunes := 0
	for _, item := range items {
		if len(distillItems) >= feedbackDistillMaxItems || usedRunes >= feedbackDistillMaxInputRunes {
			break
		}
		comment := strings.TrimSpace(item.Comment)
		commentRunes := utf8.RuneCountInString(comment)
		if commentRunes > 0 {
			remaining := feedbackDistillMaxInputRunes - usedRunes
			if remaining < 40 {
				break
			}
			if commentRunes > remaining {
				comment = truncateFeedbackTextAtBoundary(comment, remaining)
				commentRunes = utf8.RuneCountInString(comment)
			}
			usedRunes += commentRunes
		}
		var createdAtText string
		if !item.CreatedAt.IsZero() {
			createdAtText = item.CreatedAt.Format(time.RFC3339)
		}
		var snap *insightSourceSnapshot
		if snapshots != nil {
			snap = snapshots[item.InsightID]
		}
		distillItems = append(
			distillItems, ai.FeedbackDistillItem{
				InsightID:     item.InsightID,
				Score:         item.Score,
				Comment:       comment,
				ReasonCodes:   slices.Clone(item.ReasonCodes),
				SectionKey:    strings.TrimSpace(item.SectionKey),
				CreatedAt:     createdAtText,
				SourceExcerpt: buildInsightSourceExcerpt(snap, item.SectionKey),
			},
		)
	}
	return distillItems
}

func buildFeedbackDistillCacheKey(targetType common.AnalysisTargetType, items []ai.FeedbackDistillItem) string {
	payloadBytes, _ := json.Marshal(items)
	sum := sha256.Sum256(append([]byte(string(targetType)+"|"), payloadBytes...))
	return fmt.Sprintf("insight:feedback_distill:%s:%s", targetType, hex.EncodeToString(sum[:]))
}

func buildFeedbackHeaderLines(reasonCounts, sectionCounts map[string]int, intro string) []string {
	lines := []string{intro}
	if topReasons := topCountKeys(reasonCounts, 4); len(topReasons) > 0 {
		lines = append(lines, "高频问题标签："+strings.Join(topReasons, "、"))
	}
	if sections := topCountKeys(sectionCounts, 3); len(sections) > 0 {
		lines = append(lines, "重点被指出的分区："+strings.Join(sections, "、"))
	}
	return lines
}

func formatFeedbackPolarityLabel(score int, sectionKey string) string {
	label := "负向反馈"
	if score > 0 {
		label = "正向反馈"
	}
	if trimmed := strings.TrimSpace(sectionKey); trimmed != "" {
		return fmt.Sprintf("[%s·%s]", label, trimmed)
	}
	return fmt.Sprintf("[%s]", label)
}

func renderFeedbackBudgetedFallback(
	items []*InsightFeedbackHistoryItem,
	reasonCounts map[string]int,
	sectionCounts map[string]int,
	directMode bool,
) string {
	commentItems := make([]*InsightFeedbackHistoryItem, 0, len(items))
	for _, item := range items {
		if strings.TrimSpace(item.Comment) != "" {
			commentItems = append(commentItems, item)
		}
	}
	if len(reasonCounts) == 0 && len(sectionCounts) == 0 && len(commentItems) == 0 {
		return ""
	}

	intro := "用户之前对历史分析提出过以下反馈（请保留肯定的优点，修正指出的问题）："
	if directMode {
		intro = "用户之前对历史分析提出过以下反馈（请保留肯定的优点，修正指出的问题）："
	}
	lines := buildFeedbackHeaderLines(reasonCounts, sectionCounts, intro)

	remaining := feedbackFallbackTotalBudget
	commentCount := len(commentItems)
	for i, item := range commentItems {
		if remaining <= 0 {
			break
		}
		var quota int
		switch {
		case directMode:
			quota = remaining
		case commentCount == 1:
			quota = feedbackFallbackTotalBudget
		case i == 0:
			quota = min(feedbackFallbackLatestBudget, remaining)
		default:
			quota = remaining
		}
		text := truncateFeedbackTextAtBoundary(item.Comment, quota)
		if text == "" {
			continue
		}
		lines = append(
			lines,
			fmt.Sprintf("%s %d：%s", formatFeedbackPolarityLabel(item.Score, item.SectionKey), i+1, text),
		)
		remaining -= utf8.RuneCountInString(text)
	}
	return strings.Join(lines, "\n")
}

func reportFeedbackDistillProgress(
	ctx context.Context,
	stepCode common.InsightJobStepCode,
	status common.InsightJobStepStatus,
	note string,
) {
	if stepCode == "" {
		return
	}
	common.ReportInsightJobProgress(
		ctx, common.InsightJobProgressEvent{
			StepCode: stepCode,
			Status:   status,
			Note:     note,
		},
	)
}

// resolveFeedbackContext 统一执行三档反馈上下文构建（短评直通 / 超阈值 AI 提纯 + 缓存 / 预算制句界降级），
// 供曲目与专辑分析全链路复用，且严禁将旧版全文直接塞入主生成上下文。
func resolveFeedbackContext(
	ctx context.Context,
	input feedbackContextResolveInput,
	llm ai.LLMProvider,
) string {
	effective := filterEffectiveFeedbackHistory(input.History)
	if len(effective) == 0 {
		reportFeedbackDistillProgress(
			ctx, input.ProgressStepCode, common.InsightJobStepStatusSkipped, "无历史评价，已跳过",
		)
		return ""
	}
	reasonCounts, sectionCounts := collectFeedbackStats(effective)

	if !shouldDistillFeedback(effective) {
		reportFeedbackDistillProgress(
			ctx, input.ProgressStepCode, common.InsightJobStepStatusCompleted,
			fmt.Sprintf("已直接注入 %d 条短评", len(effective)),
		)
		return renderFeedbackBudgetedFallback(effective, reasonCounts, sectionCounts, true)
	}

	distillItems := buildFeedbackDistillItems(effective, input.SourceSnapshots)
	if len(distillItems) == 0 {
		reportFeedbackDistillProgress(
			ctx, input.ProgressStepCode, common.InsightJobStepStatusDegraded, "提纯输入为空，已降级为预算制截断",
		)
		return renderFeedbackBudgetedFallback(effective, reasonCounts, sectionCounts, false)
	}

	reportFeedbackDistillProgress(
		ctx, input.ProgressStepCode, common.InsightJobStepStatusRunning,
		fmt.Sprintf("正在提纯 %d 条历史评价", len(distillItems)),
	)

	cacheKey := buildFeedbackDistillCacheKey(input.TargetType, distillItems)
	if cached, ok := readFeedbackDistillCacheFn(ctx, cacheKey); ok {
		log.Info(ctx, "命中反馈提纯缓存", zap.String("cache_key", cacheKey), zap.Int("item_count", len(distillItems)))
		reportFeedbackDistillProgress(
			ctx, input.ProgressStepCode, common.InsightJobStepStatusCompleted,
			fmt.Sprintf("命中提纯缓存（%d 条评价）", len(distillItems)),
		)
		return cached
	}

	distiller, ok := llm.(ai.FeedbackDistiller)
	if ok && distiller != nil {
		distillTimeout := resolveFeedbackDistillTimeout(llm)
		distillCtx, cancel := context.WithTimeout(ctx, distillTimeout)
		res, err := distiller.DistillFeedback(
			distillCtx, ai.FeedbackDistillRequest{
				TargetType:        input.TargetType,
				TargetKey:         input.TargetKey,
				TargetTitle:       input.TargetTitle,
				Artist:            input.Artist,
				Album:             input.Album,
				Track:             input.Track,
				Items:             distillItems,
				RequestedProvider: input.RequestedProvider,
				RequestedModel:    input.RequestedModel,
			},
		)
		cancel()
		if err == nil && res != nil {
			if validateErr := res.Validate(); validateErr == nil {
				lines := buildFeedbackHeaderLines(
					reasonCounts, sectionCounts,
					"以下是由历史正负向评价提纯后的修订指令（已结合被评版本消解指代）：",
				)
				lines = append(lines, res.Render())
				rendered := strings.Join(lines, "\n")
				writeFeedbackDistillCacheFn(ctx, cacheKey, rendered)
				log.Info(
					ctx, "完成长文反馈 AI 提纯",
					zap.String("target_type", string(input.TargetType)),
					zap.Int("item_count", len(distillItems)),
					zap.Int("rendered_runes", utf8.RuneCountInString(rendered)),
				)
				reportFeedbackDistillProgress(
					ctx, input.ProgressStepCode, common.InsightJobStepStatusCompleted,
					fmt.Sprintf("已提纯 %d 条评价", len(distillItems)),
				)
				return rendered
			}
		} else if err != nil {
			log.Warn(
				ctx, "长文反馈 AI 提纯失败，自动降级为预算制句界截断",
				zap.String("target_type", string(input.TargetType)),
				zap.Error(err),
			)
		}
	}

	reportFeedbackDistillProgress(
		ctx, input.ProgressStepCode, common.InsightJobStepStatusDegraded, "提纯失败，已降级为预算制截断",
	)
	return renderFeedbackBudgetedFallback(effective, reasonCounts, sectionCounts, false)
}

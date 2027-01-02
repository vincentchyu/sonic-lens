package insight

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/config"
	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/core/websocket"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

type insightStepTemplate struct {
	Code  common.InsightJobStepCode
	Label string
}

var (
	trackMultiStepTemplates = []insightStepTemplate{
		{Code: common.InsightJobStepPrepareTrack, Label: "准备曲目与歌词"},
		{Code: common.InsightJobStepDistillFeedback, Label: "提纯历史评价反馈"},
		{Code: common.InsightJobStepTranslateLyrics, Label: "歌词翻译与整理"},
		{Code: common.InsightJobStepAppreciateLyrics, Label: "分段赏析解读"},
		{Code: common.InsightJobStepDeepAnalysis, Label: "深度综合与元数据"},
		{Code: common.InsightJobStepPersistResult, Label: "保存解析结果"},
	}

	trackSingleStepTemplates = []insightStepTemplate{
		{Code: common.InsightJobStepPrepareTrack, Label: "准备曲目与歌词"},
		{Code: common.InsightJobStepDistillFeedback, Label: "提纯历史评价反馈"},
		{Code: common.InsightJobStepSingleStepTrack, Label: "AI 曲目深度解析"},
		{Code: common.InsightJobStepPersistResult, Label: "保存解析结果"},
	}

	albumStepTemplates = []insightStepTemplate{
		{Code: common.InsightJobStepAggregateAlbum, Label: "聚合曲目音眸上下文"},
		{Code: common.InsightJobStepDistillFeedback, Label: "提纯历史评价反馈"},
		{Code: common.InsightJobStepAlbumSynthesis, Label: "AI 整专脉络与美学综合"},
		{Code: common.InsightJobStepPersistResult, Label: "保存解析结果"},
	}
)

// usesMultiStepTrackAnalysis 统一判定指定 AI 平台当前是否启用曲目多步分析链路。
func usesMultiStepTrackAnalysis(platform common.AIModelPlatform) bool {
	return config.ConfigObj.AI.MultiStep && platform != common.AIModelPlatformOllama
}

func defaultInsightStepLabel(code common.InsightJobStepCode) string {
	for _, group := range [][]insightStepTemplate{trackMultiStepTemplates, trackSingleStepTemplates, albumStepTemplates} {
		for _, item := range group {
			if item.Code == code {
				return item.Label
			}
		}
	}
	return string(code)
}

func buildInitialInsightJobSteps(
	targetType common.AnalysisTargetType, platform common.AIModelPlatform,
) []common.InsightJobStep {
	var templates []insightStepTemplate
	switch targetType {
	case common.AnalysisTargetTypeAlbum:
		templates = albumStepTemplates
	default:
		if usesMultiStepTrackAnalysis(platform) {
			templates = trackMultiStepTemplates
		} else {
			templates = trackSingleStepTemplates
		}
	}

	steps := make([]common.InsightJobStep, 0, len(templates))
	for i, tpl := range templates {
		steps = append(
			steps, common.InsightJobStep{
				Index:  i + 1,
				Code:   tpl.Code,
				Label:  tpl.Label,
				Status: common.InsightJobStepStatusPending,
			},
		)
	}
	return steps
}

type insightJobProgressTracker struct {
	mu          sync.Mutex
	job         *model.InsightJob
	nowFn       func() time.Time
	persistFn   func(ctx context.Context, jobID string, fields map[string]any) error
	broadcastFn func(ctx context.Context, data *websocket.WsInsightJobData)
}

func newInsightJobProgressTracker(job *model.InsightJob) *insightJobProgressTracker {
	if job != nil {
		job.HydrateSteps()
		if len(job.Steps) == 0 {
			job.Steps = buildInitialInsightJobSteps(job.AnalysisTargetType, common.ParseAIModelPlatform(job.Provider))
			job.TotalSteps = len(job.Steps)
			job.StepsJSON = model.MarshalInsightJobSteps(job.Steps)
		}
	}
	return &insightJobProgressTracker{
		job:   job,
		nowFn: time.Now,
		persistFn: func(ctx context.Context, jobID string, fields map[string]any) error {
			return model.UpdateInsightJobFields(ctx, jobID, fields)
		},
		broadcastFn: websocket.BroadcastInsightJobUpdate,
	}
}

func (t *insightJobProgressTracker) HandleEvent(ctx context.Context, event common.InsightJobProgressEvent) {
	if t == nil || t.job == nil || event.StepCode == "" {
		return
	}

	var (
		fields    map[string]any
		wsPayload *websocket.WsInsightJobData
		jobID     string
	)

	t.mu.Lock()
	if t.job.Status.IsTerminal() {
		t.mu.Unlock()
		return
	}

	now := t.nowFn()
	nowText := now.Format(time.RFC3339Nano)
	t.job.HydrateSteps()

	idx := slices.IndexFunc(
		t.job.Steps, func(s common.InsightJobStep) bool {
			return s.Code == event.StepCode
		},
	)
	if idx < 0 {
		t.job.Steps = append(
			t.job.Steps, common.InsightJobStep{
				Index:  len(t.job.Steps) + 1,
				Code:   event.StepCode,
				Label:  defaultInsightStepLabel(event.StepCode),
				Status: common.InsightJobStepStatusPending,
			},
		)
		idx = len(t.job.Steps) - 1
	}

	step := &t.job.Steps[idx]
	step.Status = cmp.Or(event.Status, common.InsightJobStepStatusRunning)
	if note := strings.TrimSpace(event.Note); note != "" {
		step.Note = note
	} else if step.Status == common.InsightJobStepStatusCompleted {
		step.Note = ""
	}
	if event.Attempt > step.Attempt {
		step.Attempt = event.Attempt
	}

	switch step.Status {
	case common.InsightJobStepStatusRunning:
		if step.StartedAt == "" {
			step.StartedAt = nowText
		}
		step.FinishedAt = ""
		step.DurationMs = 0
	case common.InsightJobStepStatusCompleted,
		common.InsightJobStepStatusSkipped,
		common.InsightJobStepStatusDegraded,
		common.InsightJobStepStatusFailed:
		if step.StartedAt == "" {
			step.StartedAt = nowText
		}
		step.FinishedAt = nowText
		if startedAt, err := time.Parse(time.RFC3339Nano, step.StartedAt); err == nil {
			step.DurationMs = max(int64(0), now.Sub(startedAt).Milliseconds())
		}
	}

	totalSteps := len(t.job.Steps)
	doneCount := 0
	for _, s := range t.job.Steps {
		if s.Status.IsDone() {
			doneCount++
		}
	}

	var computedProgress int
	switch step.Status {
	case common.InsightJobStepStatusRunning:
		computedProgress = min(95, int(math.Round((float64(doneCount)+0.35)/float64(max(1, totalSteps))*100)))
	case common.InsightJobStepStatusFailed:
		computedProgress = t.job.Progress
	default:
		computedProgress = min(98, int(math.Round(float64(doneCount)/float64(max(1, totalSteps))*100)))
	}
	nextProgress := max(t.job.Progress, computedProgress)

	stepDesc := step.Label
	if step.Status == common.InsightJobStepStatusRunning && event.Attempt > 0 {
		stepDesc = fmt.Sprintf("%s（第 %d 次重试中）", step.Label, event.Attempt)
	} else if note := strings.TrimSpace(step.Note); note != "" && step.Status != common.InsightJobStepStatusRunning {
		stepDesc = fmt.Sprintf("%s · %s", step.Label, note)
	}

	stepsCopy := slices.Clone(t.job.Steps)
	stepsJSON := model.MarshalInsightJobSteps(stepsCopy)

	t.job.CurrentStepCode = step.Code
	t.job.CurrentStep = stepDesc
	t.job.CurrentStepIndex = step.Index
	t.job.TotalSteps = totalSteps
	t.job.Progress = nextProgress
	t.job.Steps = stepsCopy
	t.job.StepsJSON = stepsJSON
	t.job.UpdatedAt = now

	jobID = t.job.ID
	fields = map[string]any{
		"current_step_code":  t.job.CurrentStepCode,
		"current_step":       t.job.CurrentStep,
		"current_step_index": t.job.CurrentStepIndex,
		"total_steps":        t.job.TotalSteps,
		"progress":           t.job.Progress,
		"steps_json":         stepsJSON,
	}
	wsPayload = buildInsightJobWSData(t.job)
	t.mu.Unlock()

	if t.persistFn != nil {
		if err := t.persistFn(ctx, jobID, fields); err != nil {
			log.Warn(ctx, "持久化音眸任务步骤进度失败", zap.String("job_id", jobID), zap.Error(err))
		}
	}
	if t.broadcastFn != nil && wsPayload != nil {
		t.broadcastFn(ctx, wsPayload)
	}
}

func (t *insightJobProgressTracker) FinalizeFields(runErr error, now time.Time) map[string]any {
	if t == nil || t.job == nil {
		return nil
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	t.job.HydrateSteps()
	nowText := now.Format(time.RFC3339Nano)
	totalSteps := len(t.job.Steps)

	if runErr == nil {
		for i := range t.job.Steps {
			step := &t.job.Steps[i]
			if step.Status == common.InsightJobStepStatusRunning || step.Status == common.InsightJobStepStatusPending {
				step.Status = common.InsightJobStepStatusCompleted
				if step.StartedAt == "" {
					step.StartedAt = nowText
				}
				step.FinishedAt = nowText
				if startedAt, err := time.Parse(time.RFC3339Nano, step.StartedAt); err == nil {
					step.DurationMs = max(int64(0), now.Sub(startedAt).Milliseconds())
				}
			}
		}
		t.job.CurrentStepCode = ""
		t.job.CurrentStep = "解析完成"
		t.job.CurrentStepIndex = totalSteps
		t.job.TotalSteps = totalSteps
		t.job.Progress = 100
	} else {
		failedIdx := slices.IndexFunc(
			t.job.Steps, func(s common.InsightJobStep) bool {
				return s.Status == common.InsightJobStepStatusRunning
			},
		)
		if failedIdx < 0 {
			for i := len(t.job.Steps) - 1; i >= 0; i-- {
				if t.job.Steps[i].Status == common.InsightJobStepStatusFailed {
					failedIdx = i
					break
				}
			}
		}
		if failedIdx < 0 {
			failedIdx = slices.IndexFunc(
				t.job.Steps, func(s common.InsightJobStep) bool {
					return s.Status == common.InsightJobStepStatusPending
				},
			)
		}
		if failedIdx >= 0 {
			step := &t.job.Steps[failedIdx]
			alreadyFailed := step.Status == common.InsightJobStepStatusFailed
			step.Status = common.InsightJobStepStatusFailed
			if step.StartedAt == "" {
				step.StartedAt = nowText
			}
			if !alreadyFailed || step.FinishedAt == "" {
				step.FinishedAt = nowText
			}
			if !alreadyFailed || strings.TrimSpace(step.Note) == "" {
				step.Note = truncateProgressNote(runErr.Error(), 120)
			}
			if (!alreadyFailed || step.DurationMs == 0) && step.StartedAt != "" {
				if startedAt, err := time.Parse(time.RFC3339Nano, step.StartedAt); err == nil {
					step.DurationMs = max(int64(0), now.Sub(startedAt).Milliseconds())
				}
			}
			t.job.CurrentStepCode = step.Code
			t.job.CurrentStep = fmt.Sprintf("%s失败", step.Label)
			t.job.CurrentStepIndex = step.Index
		} else if t.job.CurrentStep == "" {
			t.job.CurrentStep = "任务执行失败"
		}
		t.job.TotalSteps = totalSteps
	}

	stepsCopy := slices.Clone(t.job.Steps)
	stepsJSON := model.MarshalInsightJobSteps(stepsCopy)
	t.job.Steps = stepsCopy
	t.job.StepsJSON = stepsJSON

	return map[string]any{
		"current_step_code":  t.job.CurrentStepCode,
		"current_step":       t.job.CurrentStep,
		"current_step_index": t.job.CurrentStepIndex,
		"total_steps":        t.job.TotalSteps,
		"progress":           t.job.Progress,
		"steps_json":         stepsJSON,
	}
}

func truncateProgressNote(raw string, maxRunes int) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || maxRunes <= 0 {
		return ""
	}
	runes := []rune(trimmed)
	if len(runes) <= maxRunes {
		return trimmed
	}
	return string(runes[:maxRunes]) + "..."
}

package common

import (
	"context"
	"strings"
)

// InsightJobPhase 定义音眸异步任务状态。
type InsightJobPhase string

const (
	InsightJobPhaseQueued    InsightJobPhase = "queued"
	InsightJobPhaseRunning   InsightJobPhase = "running"
	InsightJobPhaseCompleted InsightJobPhase = "completed"
	InsightJobPhaseFailed    InsightJobPhase = "failed"
	InsightJobPhaseCanceled  InsightJobPhase = "canceled"
)

// ParseInsightJobPhase 将外部输入归一为已知任务状态。
func ParseInsightJobPhase(value string) InsightJobPhase {
	switch InsightJobPhase(strings.ToLower(strings.TrimSpace(value))) {
	case InsightJobPhaseRunning:
		return InsightJobPhaseRunning
	case InsightJobPhaseCompleted:
		return InsightJobPhaseCompleted
	case InsightJobPhaseFailed:
		return InsightJobPhaseFailed
	case InsightJobPhaseCanceled:
		return InsightJobPhaseCanceled
	default:
		return InsightJobPhaseQueued
	}
}

// IsTerminal 判断任务是否已进入终态。
func (p InsightJobPhase) IsTerminal() bool {
	switch p {
	case InsightJobPhaseCompleted, InsightJobPhaseFailed, InsightJobPhaseCanceled:
		return true
	default:
		return false
	}
}

// InsightJobStepStatus 定义音眸任务单个子步骤的执行状态。
type InsightJobStepStatus string

const (
	InsightJobStepStatusPending   InsightJobStepStatus = "pending"
	InsightJobStepStatusRunning   InsightJobStepStatus = "running"
	InsightJobStepStatusCompleted InsightJobStepStatus = "completed"
	InsightJobStepStatusSkipped   InsightJobStepStatus = "skipped"
	InsightJobStepStatusDegraded  InsightJobStepStatus = "degraded"
	InsightJobStepStatusFailed    InsightJobStepStatus = "failed"
)

// IsDone 判断该子步骤是否已经走完（包含完成、跳过或降级继续）。
func (s InsightJobStepStatus) IsDone() bool {
	switch s {
	case InsightJobStepStatusCompleted, InsightJobStepStatusSkipped, InsightJobStepStatusDegraded:
		return true
	default:
		return false
	}
}

// InsightJobStepCode 定义音眸任务各阶段的稳定代码标识，避免前端解析文本猜测阶段。
type InsightJobStepCode string

const (
	InsightJobStepPrepareTrack     InsightJobStepCode = "prepare_track"
	InsightJobStepDistillFeedback  InsightJobStepCode = "distill_feedback"
	InsightJobStepTranslateLyrics  InsightJobStepCode = "step1_translation"
	InsightJobStepAppreciateLyrics InsightJobStepCode = "step2_appreciation"
	InsightJobStepDeepAnalysis     InsightJobStepCode = "step3_deep_analysis"
	InsightJobStepSingleStepTrack  InsightJobStepCode = "track_single_analysis"
	InsightJobStepAggregateAlbum   InsightJobStepCode = "aggregate_album"
	InsightJobStepAlbumSynthesis   InsightJobStepCode = "album_synthesis"
	InsightJobStepPersistResult    InsightJobStepCode = "persist_result"
)

// InsightJobStep 描述音眸任务单个步骤的结构化进度快照。
type InsightJobStep struct {
	Index      int                  `json:"index"`
	Code       InsightJobStepCode   `json:"code"`
	Label      string               `json:"label"`
	Status     InsightJobStepStatus `json:"status"`
	Note       string               `json:"note,omitempty"`
	Attempt    int                  `json:"attempt,omitempty"`
	StartedAt  string               `json:"started_at,omitempty"`
	FinishedAt string               `json:"finished_at,omitempty"`
	DurationMs int64                `json:"duration_ms,omitempty"`
}

// InsightJobProgressEvent 描述底层分析引擎向任务调度层上报的单次步骤变化事件。
type InsightJobProgressEvent struct {
	StepCode InsightJobStepCode
	Status   InsightJobStepStatus
	Note     string
	Attempt  int
}

// InsightJobProgressReporter 定义任务进度上报回调函数签名。
type InsightJobProgressReporter func(ctx context.Context, event InsightJobProgressEvent)

// WithInsightJobProgressReporter 将进度上报回调挂载到上下文，保持底层 AI 引擎与上层解耦。
func WithInsightJobProgressReporter(
	ctx context.Context, reporter InsightJobProgressReporter,
) context.Context {
	if ctx == nil || reporter == nil {
		return ctx
	}
	return context.WithValue(ctx, ContextKeyJobProgressReporter, reporter)
}

// ReportInsightJobProgress 向当前上下文挂载的进度上报器发送事件，未挂载时静默忽略。
func ReportInsightJobProgress(ctx context.Context, event InsightJobProgressEvent) {
	if ctx == nil {
		return
	}
	reporter, ok := ctx.Value(ContextKeyJobProgressReporter).(InsightJobProgressReporter)
	if !ok || reporter == nil {
		return
	}
	reporter(ctx, event)
}

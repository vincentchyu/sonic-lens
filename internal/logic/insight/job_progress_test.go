package insight

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/config"
	"github.com/vincentchyu/sonic-lens/core/websocket"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

func TestInsightJobProgressTrackerMultiStepAndMonotonic(t *testing.T) {
	oldMultiStep := config.ConfigObj.AI.MultiStep
	config.ConfigObj.AI.MultiStep = true
	t.Cleanup(func() {
		config.ConfigObj.AI.MultiStep = oldMultiStep
	})

	steps := buildInitialInsightJobSteps(common.AnalysisTargetTypeTrack, common.AIModelPlatformGemini)
	require.Len(t, steps, 5)

	job := &model.InsightJob{
		ID:                 "job-track-multi",
		AnalysisTargetType: common.AnalysisTargetTypeTrack,
		Status:             common.InsightJobPhaseRunning,
		Provider:           string(common.AIModelPlatformGemini),
		TotalSteps:         len(steps),
		Steps:              steps,
		StepsJSON:          model.MarshalInsightJobSteps(steps),
	}

	var persistedCount int
	var broadcasts []*websocket.WsInsightJobData
	now := time.Date(2026, 12, 6, 10, 30, 0, 0, time.UTC)

	tracker := newInsightJobProgressTracker(job)
	tracker.nowFn = func() time.Time {
		now = now.Add(250 * time.Millisecond)
		return now
	}
	tracker.persistFn = func(_ context.Context, _ string, _ map[string]any) error {
		persistedCount++
		return nil
	}
	tracker.broadcastFn = func(_ context.Context, data *websocket.WsInsightJobData) {
		broadcasts = append(broadcasts, data)
	}

	ctx := t.Context()

	// Step 1: 准备曲目与歌词
	tracker.HandleEvent(ctx, common.InsightJobProgressEvent{
		StepCode: common.InsightJobStepPrepareTrack,
		Status:   common.InsightJobStepStatusRunning,
	})
	require.Greater(t, job.Progress, 0)
	require.Equal(t, 1, job.CurrentStepIndex)

	tracker.HandleEvent(ctx, common.InsightJobProgressEvent{
		StepCode: common.InsightJobStepPrepareTrack,
		Status:   common.InsightJobStepStatusCompleted,
	})
	p1 := job.Progress

	// Step 2: 歌词翻译（纯中文跳过）
	tracker.HandleEvent(ctx, common.InsightJobProgressEvent{
		StepCode: common.InsightJobStepTranslateLyrics,
		Status:   common.InsightJobStepStatusSkipped,
		Note:     "纯中文歌词，本地格式化完成",
	})
	require.Greater(t, job.Progress, p1)
	require.Equal(t, common.InsightJobStepStatusSkipped, job.Steps[1].Status)
	p2 := job.Progress

	// Step 3: 分段赏析重试 + 降级
	tracker.HandleEvent(ctx, common.InsightJobProgressEvent{
		StepCode: common.InsightJobStepAppreciateLyrics,
		Status:   common.InsightJobStepStatusRunning,
		Attempt:  1,
		Note:     "第 1 次重试中",
	})
	require.Contains(t, job.CurrentStep, "第 1 次重试中")
	require.GreaterOrEqual(t, job.Progress, p2)
	p3 := job.Progress

	tracker.HandleEvent(ctx, common.InsightJobProgressEvent{
		StepCode: common.InsightJobStepAppreciateLyrics,
		Status:   common.InsightJobStepStatusDegraded,
		Note:     "重试后降级继续",
	})
	require.GreaterOrEqual(t, job.Progress, p3)
	require.Equal(t, common.InsightJobStepStatusDegraded, job.Steps[2].Status)

	// Step 4 & 5 完成
	tracker.HandleEvent(ctx, common.InsightJobProgressEvent{
		StepCode: common.InsightJobStepDeepAnalysis,
		Status:   common.InsightJobStepStatusCompleted,
	})
	tracker.HandleEvent(ctx, common.InsightJobProgressEvent{
		StepCode: common.InsightJobStepPersistResult,
		Status:   common.InsightJobStepStatusCompleted,
	})

	finalFields := tracker.FinalizeFields(nil, now.Add(time.Second))
	require.Equal(t, 100, finalFields["progress"])
	require.Equal(t, 5, finalFields["current_step_index"])
	require.Equal(t, "解析完成", finalFields["current_step"])
	require.Equal(t, persistedCount, len(broadcasts))
	require.GreaterOrEqual(t, len(broadcasts), 6)

	// 终态后迟到的事件不应覆盖状态或回退进度
	job.Status = common.InsightJobPhaseCompleted
	beforeLateCount := len(broadcasts)
	tracker.HandleEvent(ctx, common.InsightJobProgressEvent{
		StepCode: common.InsightJobStepPrepareTrack,
		Status:   common.InsightJobStepStatusRunning,
	})
	require.Len(t, broadcasts, beforeLateCount)
	require.Equal(t, 100, job.Progress)
}

func TestInsightJobProgressTrackerFinalizeFailureKeepsFailedStep(t *testing.T) {
	steps := buildInitialInsightJobSteps(common.AnalysisTargetTypeAlbum, common.AIModelPlatformGemini)
	require.Len(t, steps, 3)

	job := &model.InsightJob{
		ID:                 "job-album-fail",
		AnalysisTargetType: common.AnalysisTargetTypeAlbum,
		Status:             common.InsightJobPhaseRunning,
		Provider:           string(common.AIModelPlatformGemini),
		TotalSteps:         len(steps),
		Steps:              steps,
	}
	tracker := newInsightJobProgressTracker(job)
	tracker.persistFn = nil
	tracker.broadcastFn = nil

	ctx := t.Context()
	tracker.HandleEvent(ctx, common.InsightJobProgressEvent{
		StepCode: common.InsightJobStepAggregateAlbum,
		Status:   common.InsightJobStepStatusCompleted,
	})
	tracker.HandleEvent(ctx, common.InsightJobProgressEvent{
		StepCode: common.InsightJobStepAlbumSynthesis,
		Status:   common.InsightJobStepStatusRunning,
	})
	progressBeforeFail := job.Progress

	finalFields := tracker.FinalizeFields(errors.New("model timeout"), time.Now())
	require.Equal(t, progressBeforeFail, finalFields["progress"])
	require.Equal(t, 2, finalFields["current_step_index"])
	require.Equal(t, "AI 整专脉络与美学综合失败", finalFields["current_step"])
	require.Equal(t, common.InsightJobStepStatusFailed, job.Steps[1].Status)
	require.Equal(t, "model timeout", job.Steps[1].Note)
}

func TestUsesMultiStepTrackAnalysisExcludesOllama(t *testing.T) {
	oldMultiStep := config.ConfigObj.AI.MultiStep
	config.ConfigObj.AI.MultiStep = true
	t.Cleanup(func() {
		config.ConfigObj.AI.MultiStep = oldMultiStep
	})

	require.True(t, usesMultiStepTrackAnalysis(common.AIModelPlatformGemini))
	require.True(t, usesMultiStepTrackAnalysis(common.AIModelPlatformDoubao))
	require.True(t, usesMultiStepTrackAnalysis(common.AIModelPlatformOMLX))
	require.False(t, usesMultiStepTrackAnalysis(common.AIModelPlatformOllama))

	ollamaSteps := buildInitialInsightJobSteps(common.AnalysisTargetTypeTrack, common.AIModelPlatformOllama)
	require.Len(t, ollamaSteps, 3)
	require.Equal(t, common.InsightJobStepSingleStepTrack, ollamaSteps[1].Code)
}

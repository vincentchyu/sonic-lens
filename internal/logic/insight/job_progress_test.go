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
	t.Cleanup(
		func() {
			config.ConfigObj.AI.MultiStep = oldMultiStep
		},
	)

	steps := buildInitialInsightJobSteps(common.AnalysisTargetTypeTrack, common.AIModelPlatformGemini)
	require.Len(t, steps, 6)
	require.Equal(t, common.InsightJobStepDistillFeedback, steps[1].Code)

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
	tracker.HandleEvent(
		ctx, common.InsightJobProgressEvent{
			StepCode: common.InsightJobStepPrepareTrack,
			Status:   common.InsightJobStepStatusRunning,
		},
	)
	require.Greater(t, job.Progress, 0)
	require.Equal(t, 1, job.CurrentStepIndex)

	tracker.HandleEvent(
		ctx, common.InsightJobProgressEvent{
			StepCode: common.InsightJobStepPrepareTrack,
			Status:   common.InsightJobStepStatusCompleted,
		},
	)
	p1 := job.Progress

	// Step 2: 提纯历史评价反馈（无反馈跳过）
	tracker.HandleEvent(
		ctx, common.InsightJobProgressEvent{
			StepCode: common.InsightJobStepDistillFeedback,
			Status:   common.InsightJobStepStatusSkipped,
			Note:     "无历史评价，已跳过",
		},
	)
	require.Equal(t, common.InsightJobStepStatusSkipped, job.Steps[1].Status)

	// Step 3: 歌词翻译（纯中文跳过）
	tracker.HandleEvent(
		ctx, common.InsightJobProgressEvent{
			StepCode: common.InsightJobStepTranslateLyrics,
			Status:   common.InsightJobStepStatusSkipped,
			Note:     "纯中文歌词，本地格式化完成",
		},
	)
	require.Greater(t, job.Progress, p1)
	require.Equal(t, common.InsightJobStepStatusSkipped, job.Steps[2].Status)
	p2 := job.Progress

	// Step 4: 分段赏析重试 + 降级
	tracker.HandleEvent(
		ctx, common.InsightJobProgressEvent{
			StepCode: common.InsightJobStepAppreciateLyrics,
			Status:   common.InsightJobStepStatusRunning,
			Attempt:  1,
			Note:     "第 1 次重试中",
		},
	)
	require.Contains(t, job.CurrentStep, "第 1 次重试中")
	require.GreaterOrEqual(t, job.Progress, p2)
	p3 := job.Progress

	tracker.HandleEvent(
		ctx, common.InsightJobProgressEvent{
			StepCode: common.InsightJobStepAppreciateLyrics,
			Status:   common.InsightJobStepStatusDegraded,
			Note:     "重试后降级继续",
		},
	)
	require.GreaterOrEqual(t, job.Progress, p3)
	require.Equal(t, common.InsightJobStepStatusDegraded, job.Steps[3].Status)

	// Step 5 & 6 完成
	tracker.HandleEvent(
		ctx, common.InsightJobProgressEvent{
			StepCode: common.InsightJobStepDeepAnalysis,
			Status:   common.InsightJobStepStatusCompleted,
		},
	)
	tracker.HandleEvent(
		ctx, common.InsightJobProgressEvent{
			StepCode: common.InsightJobStepPersistResult,
			Status:   common.InsightJobStepStatusCompleted,
		},
	)

	finalFields := tracker.FinalizeFields(nil, now.Add(time.Second))
	require.Equal(t, 100, finalFields["progress"])
	require.Equal(t, 6, finalFields["current_step_index"])
	require.Equal(t, "解析完成", finalFields["current_step"])
	require.Equal(t, persistedCount, len(broadcasts))
	require.GreaterOrEqual(t, len(broadcasts), 6)

	// 终态后迟到的事件不应覆盖状态或回退进度
	job.Status = common.InsightJobPhaseCompleted
	beforeLateCount := len(broadcasts)
	tracker.HandleEvent(
		ctx, common.InsightJobProgressEvent{
			StepCode: common.InsightJobStepPrepareTrack,
			Status:   common.InsightJobStepStatusRunning,
		},
	)
	require.Len(t, broadcasts, beforeLateCount)
	require.Equal(t, 100, job.Progress)
}

func TestInsightJobProgressTrackerFinalizeFailureKeepsFailedStep(t *testing.T) {
	steps := buildInitialInsightJobSteps(common.AnalysisTargetTypeAlbum, common.AIModelPlatformGemini)
	require.Len(t, steps, 4)
	require.Equal(t, common.InsightJobStepDistillFeedback, steps[1].Code)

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
	tracker.HandleEvent(
		ctx, common.InsightJobProgressEvent{
			StepCode: common.InsightJobStepAggregateAlbum,
			Status:   common.InsightJobStepStatusCompleted,
		},
	)
	tracker.HandleEvent(
		ctx, common.InsightJobProgressEvent{
			StepCode: common.InsightJobStepAlbumSynthesis,
			Status:   common.InsightJobStepStatusRunning,
		},
	)
	progressBeforeFail := job.Progress

	finalFields := tracker.FinalizeFields(errors.New("model timeout"), time.Now())
	require.Equal(t, progressBeforeFail, finalFields["progress"])
	require.Equal(t, 3, finalFields["current_step_index"])
	require.Equal(t, "AI 整专脉络与美学综合失败", finalFields["current_step"])
	require.Equal(t, common.InsightJobStepStatusFailed, job.Steps[2].Status)
	require.Equal(t, "model timeout", job.Steps[2].Note)
}

func TestInsightJobProgressTrackerFinalizeKeepsAlreadyFailedStep(t *testing.T) {
	job := &model.InsightJob{
		ID:                 "job-album-already-failed",
		AnalysisTargetType: common.AnalysisTargetTypeAlbum,
		Provider:           string(common.AIModelPlatformGemini),
		Status:             common.InsightJobPhaseRunning,
	}
	tracker := newInsightJobProgressTracker(job)
	tracker.persistFn = nil
	tracker.broadcastFn = nil

	ctx := t.Context()
	tracker.HandleEvent(
		ctx, common.InsightJobProgressEvent{
			StepCode: common.InsightJobStepAggregateAlbum,
			Status:   common.InsightJobStepStatusCompleted,
			Note:     "已聚合 9/9 首曲目音眸",
		},
	)
	tracker.HandleEvent(
		ctx, common.InsightJobProgressEvent{
			StepCode: common.InsightJobStepAlbumSynthesis,
			Status:   common.InsightJobStepStatusRunning,
		},
	)
	tracker.HandleEvent(
		ctx, common.InsightJobProgressEvent{
			StepCode: common.InsightJobStepAlbumSynthesis,
			Status:   common.InsightJobStepStatusFailed,
			Note:     "unexpected EOF",
		},
	)

	finalFields := tracker.FinalizeFields(errors.New("unexpected EOF"), time.Now())
	require.Equal(t, 3, finalFields["current_step_index"])
	require.Equal(t, common.InsightJobStepAlbumSynthesis, finalFields["current_step_code"])
	require.Equal(t, "AI 整专脉络与美学综合失败", finalFields["current_step"])
	require.Equal(t, common.InsightJobStepStatusFailed, job.Steps[2].Status)
	require.Equal(t, "unexpected EOF", job.Steps[2].Note)
	require.Equal(t, common.InsightJobStepStatusPending, job.Steps[3].Status)
}

func TestUsesMultiStepTrackAnalysisExcludesOllama(t *testing.T) {
	oldMultiStep := config.ConfigObj.AI.MultiStep
	config.ConfigObj.AI.MultiStep = true
	t.Cleanup(
		func() {
			config.ConfigObj.AI.MultiStep = oldMultiStep
		},
	)

	require.True(t, usesMultiStepTrackAnalysis(common.AIModelPlatformGemini))
	require.True(t, usesMultiStepTrackAnalysis(common.AIModelPlatformDoubao))
	require.True(t, usesMultiStepTrackAnalysis(common.AIModelPlatformOMLX))
	require.False(t, usesMultiStepTrackAnalysis(common.AIModelPlatformOllama))

	ollamaSteps := buildInitialInsightJobSteps(common.AnalysisTargetTypeTrack, common.AIModelPlatformOllama)
	require.Len(t, ollamaSteps, 4)
	require.Equal(t, common.InsightJobStepDistillFeedback, ollamaSteps[1].Code)
	require.Equal(t, common.InsightJobStepSingleStepTrack, ollamaSteps[2].Code)
}

func TestPickLatestInsightIDIgnoresScoreSorting(t *testing.T) {
	t0 := time.Date(2026, 12, 30, 20, 37, 0, 0, time.UTC)
	t1 := t0.Add(time.Hour)

	albumInsights := []*model.AlbumInsight{
		{ID: 44, CreatedAt: t0}, // 旧的高赞推荐版本排在第一位
		{ID: 46, CreatedAt: t1}, // 本次新建版本排在后面
	}
	albumID := pickLatestAlbumInsightID(albumInsights)
	require.NotNil(t, albumID)
	require.Equal(t, int64(46), *albumID)

	trackInsights := []*model.TrackInsight{
		{ID: 100, CreatedAt: t0},
		{ID: 105, CreatedAt: t0}, // 同时间按 ID 最大兜底
	}
	trackID := pickLatestTrackInsightID(trackInsights)
	require.NotNil(t, trackID)
	require.Equal(t, int64(105), *trackID)

	require.Nil(t, pickLatestAlbumInsightID(nil))
	require.Nil(t, pickLatestTrackInsightID(nil))
}

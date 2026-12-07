package model

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/vincentchyu/sonic-lens/common"
)

func newInsightJobTestDB(t *testing.T, name string) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", name)), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Exec(`
		CREATE TABLE insight_job (
			id TEXT PRIMARY KEY,
			analysis_target_type TEXT NOT NULL,
			status TEXT NOT NULL,
			target_key TEXT NOT NULL,
			album_id INTEGER DEFAULT 0,
			artist TEXT,
			album TEXT,
			track TEXT,
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 0,
			provider TEXT NOT NULL,
			model TEXT NOT NULL,
			provider_display_name TEXT,
			model_display_name TEXT,
			client_platform TEXT,
			live_activity_push_token TEXT,
			cover_art_url TEXT,
			result_insight_id INTEGER,
			result_available BOOLEAN NOT NULL DEFAULT 0,
			current_step_code TEXT NOT NULL DEFAULT '',
			current_step TEXT NOT NULL DEFAULT '',
			current_step_index INTEGER NOT NULL DEFAULT 0,
			total_steps INTEGER NOT NULL DEFAULT 0,
			progress INTEGER NOT NULL DEFAULT 0,
			steps_json TEXT,
			external_context_json TEXT,
			error_message TEXT,
			started_at DATETIME,
			finished_at DATETIME,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
	`).Error)

	oldDB := GlobalDBForMysql
	GlobalDBForMysql = db
	t.Cleanup(func() {
		GlobalDBForMysql = oldDB
		sqlDB, closeErr := db.DB()
		if closeErr == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func TestInsightJobStepsPersistenceAndCancel(t *testing.T) {
	newInsightJobTestDB(t, "insight_job_steps_and_cancel")
	ctx := t.Context()

	startedAt := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	steps := []common.InsightJobStep{
		{
			Index:      1,
			Code:       common.InsightJobStepPrepareTrack,
			Label:      "准备曲目与歌词",
			Status:     common.InsightJobStepStatusCompleted,
			DurationMs: 120,
		},
		{
			Index:     2,
			Code:      common.InsightJobStepTranslateLyrics,
			Label:     "歌词翻译与整理",
			Status:    common.InsightJobStepStatusRunning,
			StartedAt: startedAt.Format(time.RFC3339Nano),
		},
		{
			Index:  3,
			Code:   common.InsightJobStepDeepAnalysis,
			Label:  "深度综合与元数据",
			Status: common.InsightJobStepStatusPending,
		},
	}

	job := &InsightJob{
		ID:                 "job-progress-1",
		AnalysisTargetType: common.AnalysisTargetTypeTrack,
		Status:             common.InsightJobPhaseRunning,
		TargetKey:          "track::白象::如意里::洞::12::1",
		Artist:             "白象",
		Album:              "如意里",
		Track:              "洞",
		Provider:           "gemini",
		Model:              "gemini-3-flash-preview",
		CurrentStepCode:    common.InsightJobStepTranslateLyrics,
		CurrentStep:        "歌词翻译与整理",
		CurrentStepIndex:   2,
		TotalSteps:         3,
		Progress:           45,
		StepsJSON:          MarshalInsightJobSteps(steps),
	}
	require.NoError(t, CreateInsightJob(ctx, job))

	loaded, err := GetInsightJobByID(ctx, "job-progress-1")
	require.NoError(t, err)
	require.Equal(t, 45, loaded.Progress)
	require.Equal(t, 2, loaded.CurrentStepIndex)
	require.Equal(t, 3, loaded.TotalSteps)
	require.Equal(t, common.InsightJobStepTranslateLyrics, loaded.CurrentStepCode)
	require.Len(t, loaded.Steps, 3)
	require.Equal(t, common.InsightJobStepStatusRunning, loaded.Steps[1].Status)

	canceled, err := CancelInsightJob(ctx, "job-progress-1", "手动取消测试")
	require.NoError(t, err)
	require.Equal(t, common.InsightJobPhaseCanceled, canceled.Status)
	require.Equal(t, "任务已取消", canceled.CurrentStep)
	require.Len(t, canceled.Steps, 3)
	require.Equal(t, common.InsightJobStepStatusFailed, canceled.Steps[1].Status)
	require.Equal(t, "手动取消测试", canceled.Steps[1].Note)
}

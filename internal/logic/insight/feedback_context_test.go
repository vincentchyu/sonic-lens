package insight

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/ai"
)

type stubFeedbackDistillerLLM struct {
	distillFn func(ctx context.Context, req ai.FeedbackDistillRequest) (*ai.FeedbackDistillResult, error)
	calls     int
	lastReq   ai.FeedbackDistillRequest
}

func (s *stubFeedbackDistillerLLM) AnalyzeTrack(
	_ context.Context, _ ai.TrackAnalysisRequest,
) (*ai.TrackAnalysisResult, error) {
	return nil, errors.New("unused")
}

func (s *stubFeedbackDistillerLLM) AnalyzeAlbum(
	_ context.Context, _ ai.AlbumAnalysisRequest,
) (*ai.AlbumAnalysisResult, error) {
	return nil, errors.New("unused")
}

func (s *stubFeedbackDistillerLLM) AnalyzeTrackStream(
	_ context.Context, _ ai.TrackAnalysisRequest,
) (<-chan string, error) {
	return nil, errors.New("unused")
}

func (s *stubFeedbackDistillerLLM) DistillFeedback(
	ctx context.Context, req ai.FeedbackDistillRequest,
) (*ai.FeedbackDistillResult, error) {
	s.calls++
	s.lastReq = req
	if s.distillFn != nil {
		return s.distillFn(ctx, req)
	}
	return nil, errors.New("not configured")
}

func withMockFeedbackDistillCache(t *testing.T) map[string]string {
	t.Helper()
	store := make(map[string]string)
	oldRead := readFeedbackDistillCacheFn
	oldWrite := writeFeedbackDistillCacheFn
	readFeedbackDistillCacheFn = func(_ context.Context, key string) (string, bool) {
		val, ok := store[key]
		return val, ok
	}
	writeFeedbackDistillCacheFn = func(_ context.Context, key string, rendered string) {
		store[key] = rendered
	}
	t.Cleanup(
		func() {
			readFeedbackDistillCacheFn = oldRead
			writeFeedbackDistillCacheFn = oldWrite
		},
	)
	return store
}

func TestResolveFeedbackContextShortCommentsBypassDistill(t *testing.T) {
	withMockFeedbackDistillCache(t)
	llm := &stubFeedbackDistillerLLM{}

	history := []*InsightFeedbackHistoryItem{
		{InsightID: 10, Score: 1, Comment: "小号与曲序衔接分析很准。", CreatedAt: time.Now()},
		{
			InsightID: 11, Score: -1, Comment: "翻译略显生硬。", ReasonCodes: []string{"不够深入"},
			SectionKey: "translation_notes", CreatedAt: time.Now(),
		},
	}

	got := resolveFeedbackContext(
		t.Context(),
		feedbackContextResolveInput{
			TargetType:  common.AnalysisTargetTypeTrack,
			TargetKey:   "track-1",
			TargetTitle: "Artist - Track",
			History:     history,
		},
		llm,
	)
	require.Equal(t, 0, llm.calls)
	require.Contains(t, got, "[正向反馈]")
	require.Contains(t, got, "小号与曲序衔接分析很准。")
	require.Contains(t, got, "[负向反馈·translation_notes]")
	require.Contains(t, got, "翻译略显生硬。")
	require.Contains(t, got, "高频问题标签：不够深入")
}

func TestResolveFeedbackContextLongCommentDistillsWithExcerptAndCaches(t *testing.T) {
	cache := withMockFeedbackDistillCache(t)
	longComment := strings.Repeat("这篇乐评框架清晰但学术大词过多，缺乏具体听感与锋芒。", 20) + "请修正越南语乱码词。"
	require.Greater(t, utf8.RuneCountInString(longComment), feedbackDistillSingleCommentThreshold)

	llm := &stubFeedbackDistillerLLM{
		distillFn: func(_ context.Context, _ ai.FeedbackDistillRequest) (*ai.FeedbackDistillResult, error) {
			return &ai.FeedbackDistillResult{
				Keep:   []string{"保持框架清晰与听感结合"},
				Avoid:  []string{"避免学术大词堆砌与乱码词"},
				Adjust: []string{"增强具体听感与判断锋芒"},
			}, nil
		},
	}

	input := feedbackContextResolveInput{
		TargetType:  common.AnalysisTargetTypeAlbum,
		TargetKey:   "47",
		TargetTitle: "万能青年旅店 - 万能青年旅店",
		History: []*InsightFeedbackHistoryItem{
			{
				InsightID:   42,
				Score:       -1,
				Comment:     longComment,
				ReasonCodes: []string{"太空泛"},
				SectionKey:  "philosophical_reflection",
				CreatedAt:   time.Date(2026, 12, 30, 20, 36, 30, 0, time.UTC),
			},
		},
		SourceSnapshots: map[int64]*insightSourceSnapshot{
			42: {
				Summary: "记录体制变迁与个体精神失重的档案。",
				Sections: map[string]string{
					"philosophical_reflection": "这是旧版本原文中的本体论承诺与临床诗学段落。",
				},
			},
		},
	}

	first := resolveFeedbackContext(t.Context(), input, llm)
	require.Equal(t, 1, llm.calls)
	require.Len(t, llm.lastReq.Items, 1)
	require.Contains(t, llm.lastReq.Items[0].SourceExcerpt, "本体论承诺与临床诗学")
	require.Contains(t, first, "需规避的问题与禁忌：")
	require.Contains(t, first, "避免学术大词堆砌与乱码词")
	require.NotContains(t, first, "这是旧版本原文中的本体论承诺与临床诗学段落。")
	require.Len(t, cache, 1)

	// 第二次调用命中缓存，不重复调用 AI 提纯
	second := resolveFeedbackContext(t.Context(), input, llm)
	require.Equal(t, 1, llm.calls)
	require.Equal(t, first, second)
}

func TestResolveFeedbackContextDistillFailureFallsBackToFullBudget(t *testing.T) {
	withMockFeedbackDistillCache(t)
	longComment := "开篇先肯定框架清晰。" + strings.Repeat("核心批评在于学术腔大词过多。", 35) + "结尾请务必去掉乱码词。"
	require.Greater(t, utf8.RuneCountInString(longComment), 450)
	require.Less(t, utf8.RuneCountInString(longComment), feedbackFallbackTotalBudget)

	llm := &stubFeedbackDistillerLLM{
		distillFn: func(_ context.Context, _ ai.FeedbackDistillRequest) (*ai.FeedbackDistillResult, error) {
			return nil, errors.New("timeout")
		},
	}

	got := resolveFeedbackContext(
		t.Context(),
		feedbackContextResolveInput{
			TargetType:  common.AnalysisTargetTypeAlbum,
			TargetKey:   "47",
			TargetTitle: "万能青年旅店 - 万能青年旅店",
			History: []*InsightFeedbackHistoryItem{
				{InsightID: 42, Score: -1, Comment: longComment, ReasonCodes: []string{"太空泛"}},
			},
		},
		llm,
	)
	require.Equal(t, 1, llm.calls)
	require.Contains(t, got, "开篇先肯定框架清晰。")
	require.Contains(t, got, "结尾请务必去掉乱码词。")
}

func TestResolveFeedbackContextCountThresholdTriggersDistill(t *testing.T) {
	withMockFeedbackDistillCache(t)
	llm := &stubFeedbackDistillerLLM{
		distillFn: func(_ context.Context, _ ai.FeedbackDistillRequest) (*ai.FeedbackDistillResult, error) {
			return &ai.FeedbackDistillResult{
				Avoid: []string{"去重后的核心禁忌"},
			}, nil
		},
	}

	history := []*InsightFeedbackHistoryItem{
		{InsightID: 1, Score: -1, Comment: "第一条短评"},
		{InsightID: 2, Score: 1, Comment: "第二条好评"},
		{InsightID: 3, Score: -1, Comment: "第三条短评"},
		{InsightID: 4, Score: -1, Comment: "第四条短评"},
	}

	got := resolveFeedbackContext(
		t.Context(),
		feedbackContextResolveInput{
			TargetType: common.AnalysisTargetTypeTrack,
			TargetKey:  "track-2",
			History:    history,
		},
		llm,
	)
	require.Equal(t, 1, llm.calls)
	require.Contains(t, got, "去重后的核心禁忌")
}

func TestResolveFeedbackContextReportsDistillStepEvents(t *testing.T) {
	withMockFeedbackDistillCache(t)
	collect := func(input feedbackContextResolveInput, llm ai.LLMProvider) ([]common.InsightJobProgressEvent, string) {
		var events []common.InsightJobProgressEvent
		ctx := common.WithInsightJobProgressReporter(
			t.Context(),
			func(_ context.Context, event common.InsightJobProgressEvent) {
				events = append(events, event)
			},
		)
		input.ProgressStepCode = common.InsightJobStepDistillFeedback
		return events, resolveFeedbackContext(ctx, input, llm)
	}

	// 1. 无评价 -> skipped
	events, got := collect(
		feedbackContextResolveInput{TargetType: common.AnalysisTargetTypeAlbum}, &stubFeedbackDistillerLLM{},
	)
	require.Empty(t, got)
	require.Len(t, events, 1)
	require.Equal(t, common.InsightJobStepDistillFeedback, events[0].StepCode)
	require.Equal(t, common.InsightJobStepStatusSkipped, events[0].Status)

	// 2. 短评直通 -> completed
	events, _ = collect(
		feedbackContextResolveInput{
			TargetType: common.AnalysisTargetTypeTrack,
			History:    []*InsightFeedbackHistoryItem{{InsightID: 1, Score: 1, Comment: "分析准确"}},
		}, &stubFeedbackDistillerLLM{},
	)
	require.Len(t, events, 1)
	require.Equal(t, common.InsightJobStepStatusCompleted, events[0].Status)

	// 3. 长评提纯 -> running -> completed；再次命中缓存 -> running -> completed
	longInput := feedbackContextResolveInput{
		TargetType: common.AnalysisTargetTypeAlbum,
		History: []*InsightFeedbackHistoryItem{
			{
				InsightID: 42, Score: -1, Comment: strings.Repeat("学术大词太多。", 60),
			},
		},
	}
	okLLM := &stubFeedbackDistillerLLM{
		distillFn: func(_ context.Context, _ ai.FeedbackDistillRequest) (*ai.FeedbackDistillResult, error) {
			return &ai.FeedbackDistillResult{Avoid: []string{"禁用学术大词"}}, nil
		},
	}
	events, _ = collect(longInput, okLLM)
	require.Len(t, events, 2)
	require.Equal(t, common.InsightJobStepStatusRunning, events[0].Status)
	require.Equal(t, common.InsightJobStepStatusCompleted, events[1].Status)
	require.Contains(t, events[1].Note, "已提纯")

	events, _ = collect(longInput, okLLM)
	require.Len(t, events, 2)
	require.Equal(t, common.InsightJobStepStatusRunning, events[0].Status)
	require.Equal(t, common.InsightJobStepStatusCompleted, events[1].Status)
	require.Contains(t, events[1].Note, "命中提纯缓存")

	// 4. 提纯失败 -> running -> degraded
	failLLM := &stubFeedbackDistillerLLM{
		distillFn: func(_ context.Context, _ ai.FeedbackDistillRequest) (*ai.FeedbackDistillResult, error) {
			return nil, errors.New("timeout")
		},
	}
	events, _ = collect(
		feedbackContextResolveInput{
			TargetType: common.AnalysisTargetTypeAlbum,
			History: []*InsightFeedbackHistoryItem{
				{
					InsightID: 99, Score: -1, Comment: strings.Repeat("换一条长评。", 60),
				},
			},
		}, failLLM,
	)
	require.Len(t, events, 2)
	require.Equal(t, common.InsightJobStepStatusRunning, events[0].Status)
	require.Equal(t, common.InsightJobStepStatusDegraded, events[1].Status)
}

type stubNamedProvider struct {
	stubFeedbackDistillerLLM
	name string
}

func (s *stubNamedProvider) GetProviderName() string { return s.name }

func TestBuildInsightSourceExcerptCoversAllSectionsAndTimeouts(t *testing.T) {
	snap := &insightSourceSnapshot{
		Summary: strings.Repeat("总评内容。", 120),
		Sections: map[string]string{
			"album_positioning":        strings.Repeat("专辑定位。", 120),
			"author_motivation":        strings.Repeat("创作动机。", 120),
			"key_tracks":               strings.Repeat("关键曲目。", 120),
			"listening_guide":          strings.Repeat("听感指南。", 120),
			"literary_analysis":        strings.Repeat("文学分析。", 120),
			"musical_analysis":         strings.Repeat("音乐分析。", 120),
			"philosophical_reflection": "哲学反思关键句：在承认失败中 giành 一种主体性。",
			"theme_and_narrative":      "主题与叙事关键句：清醒的沉沦。",
		},
		BackgroundInfo: "排练室土法炼钢背景。",
		EraContext:     "九十年代末石家庄。",
	}

	excerpt := buildInsightSourceExcerpt(snap, "")
	for _, key := range []string{
		"总评",
		"[album_positioning]",
		"[author_motivation]",
		"[key_tracks]",
		"[listening_guide]",
		"[literary_analysis]",
		"[musical_analysis]",
		"[philosophical_reflection]",
		"[theme_and_narrative]",
		"[background_info]",
		"[era_context]",
	} {
		require.Contains(t, excerpt, key)
	}
	require.Contains(t, excerpt, "giành")
	require.Contains(t, excerpt, "清醒的沉沦")

	require.Equal(t, feedbackDistillTimeoutLocal, resolveFeedbackDistillTimeout(&stubNamedProvider{name: "omlx"}))
	require.Equal(t, feedbackDistillTimeoutLocal, resolveFeedbackDistillTimeout(&stubNamedProvider{name: "ollama"}))
	require.Equal(t, feedbackDistillTimeoutCloud, resolveFeedbackDistillTimeout(&stubNamedProvider{name: "gemini"}))
	require.Equal(t, feedbackDistillTimeoutCloud, resolveFeedbackDistillTimeout(&stubNamedProvider{name: "doubao"}))
}

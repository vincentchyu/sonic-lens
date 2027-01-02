package ai

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/common"
)

type stubRawChatClient struct {
	respond func(step string, attempt int) (string, error)
	calls   map[string]int
}

func (s *stubRawChatClient) SendChatRequest(
	_ context.Context, _ TrackAnalysisRequest, _, _ string, _ map[string]any, step string,
) (string, error) {
	if s.calls == nil {
		s.calls = make(map[string]int)
	}
	s.calls[step]++
	return s.respond(step, s.calls[step])
}

func (s *stubRawChatClient) SaveCallLog(
	_ context.Context, _ TrackAnalysisRequest, _, _ string, _ error, _ time.Time, _ string,
) {
}

func (s *stubRawChatClient) GetProviderName() string { return "MockProvider" }
func (s *stubRawChatClient) GetModelName() string    { return "mock-model" }

func TestMultiStepAnalyzeTrackReportsChineseSkipAndRetryEvents(t *testing.T) {
	client := &stubRawChatClient{
		respond: func(step string, attempt int) (string, error) {
			switch step {
			case "sync_step2":
				if attempt == 1 {
					return "", errors.New("temporary error")
				}
				return `{"segments":[{"original":"风吹过老街巷\n灯火微微亮","translation":"","explain":"开篇以风与微弱灯火勾勒出夜色下寂静沧桑的城市边缘图景。"}]}`, nil
			case "sync_step3":
				return `{"analysis_summary":"总结","analysis_by_section":{"literary_analysis":"文学"},"background_info":"背景","era_context":"时代"}`, nil
			default:
				return `{}`, nil
			}
		},
	}

	var events []common.InsightJobProgressEvent
	ctx := common.WithInsightJobProgressReporter(
		t.Context(),
		func(_ context.Context, event common.InsightJobProgressEvent) {
			events = append(events, event)
		},
	)

	res, err := multiStepAnalyzeTrack(
		ctx,
		client,
		TrackAnalysisRequest{
			Title:  "洞",
			Artist: "白象",
			Album:  "如意里",
			Lyrics: "风吹过老街巷\n灯火微微亮",
		},
	)
	require.NoError(t, err)
	require.NotNil(t, res)
	require.Equal(t, 0, client.calls["sync_step1"])
	require.Equal(t, 2, client.calls["sync_step2"])
	require.Equal(t, 1, client.calls["sync_step3"])

	require.Len(t, events, 6)
	require.Equal(t, common.InsightJobStepTranslateLyrics, events[0].StepCode)
	require.Equal(t, common.InsightJobStepStatusSkipped, events[0].Status)

	require.Equal(t, common.InsightJobStepAppreciateLyrics, events[1].StepCode)
	require.Equal(t, common.InsightJobStepStatusRunning, events[1].Status)
	require.Equal(t, 0, events[1].Attempt)

	require.Equal(t, common.InsightJobStepAppreciateLyrics, events[2].StepCode)
	require.Equal(t, common.InsightJobStepStatusRunning, events[2].Status)
	require.Equal(t, 1, events[2].Attempt)

	require.Equal(t, common.InsightJobStepAppreciateLyrics, events[3].StepCode)
	require.Equal(t, common.InsightJobStepStatusCompleted, events[3].Status)

	require.Equal(t, common.InsightJobStepDeepAnalysis, events[4].StepCode)
	require.Equal(t, common.InsightJobStepStatusRunning, events[4].Status)

	require.Equal(t, common.InsightJobStepDeepAnalysis, events[5].StepCode)
	require.Equal(t, common.InsightJobStepStatusCompleted, events[5].Status)
}

func TestMultiStepAnalyzeTrackReportsInstrumentalSkips(t *testing.T) {
	client := &stubRawChatClient{
		respond: func(_ string, _ int) (string, error) {
			return `{"analysis_summary":"纯音乐总结","analysis_by_section":{"musical_structure":"结构"},"background_info":"背景","era_context":"时代"}`, nil
		},
	}

	var events []common.InsightJobProgressEvent
	ctx := common.WithInsightJobProgressReporter(
		t.Context(),
		func(_ context.Context, event common.InsightJobProgressEvent) {
			events = append(events, event)
		},
	)

	res, err := multiStepAnalyzeTrack(
		ctx,
		client,
		TrackAnalysisRequest{
			Title:  "Instrumental Outro",
			Artist: "白象",
			Album:  "如意里",
			Lyrics: "",
		},
	)
	require.NoError(t, err)
	require.NotNil(t, res)
	require.Len(t, events, 4)
	require.Equal(t, common.InsightJobStepTranslateLyrics, events[0].StepCode)
	require.Equal(t, common.InsightJobStepStatusSkipped, events[0].Status)
	require.Equal(t, common.InsightJobStepAppreciateLyrics, events[1].StepCode)
	require.Equal(t, common.InsightJobStepStatusSkipped, events[1].Status)
	require.Equal(t, common.InsightJobStepDeepAnalysis, events[2].StepCode)
	require.Equal(t, common.InsightJobStepStatusRunning, events[2].Status)
	require.Equal(t, common.InsightJobStepDeepAnalysis, events[3].StepCode)
	require.Equal(t, common.InsightJobStepStatusCompleted, events[3].Status)
}

func TestMultiStepAnalyzeTrackStep2RejectsPlaceholderAndFormatsSegments(t *testing.T) {
	client := &stubRawChatClient{
		respond: func(step string, attempt int) (string, error) {
			switch step {
			case "sync_step1":
				return `{"lyrics_translation":"<original>Remember when you were young</original>\n<translation>还记得你年少时</translation>"}`, nil
			case "sync_step2":
				switch attempt {
				case 1:
					return `{"appreciate_analysis":"..."}`, nil
				case 2:
					return `{"segments":[{"original":"Remember when you were young","translation":"还记得你年少时","explain":"Invalid"}]}`, nil
				default:
					return `{"segments":[{"original":"Remember when you were young","translation":"还记得你年少时","explain":"以阳光般绚烂的回忆开篇，反衬后文命运骤变下的陨落感。"}]}`, nil
				}
			case "sync_step3":
				return `{"analysis_summary":"总结","analysis_by_section":{"literary_analysis":"文学分析"},"background_info":"背景","era_context":"时代"}`, nil
			default:
				return `{}`, nil
			}
		},
	}

	res, err := multiStepAnalyzeTrack(
		t.Context(),
		client,
		TrackAnalysisRequest{
			Title:  "Shine On You Crazy Diamond, Parts I–V",
			Artist: "Pink Floyd",
			Album:  "Wish You Were Here",
			Lyrics: "Remember when you were young",
		},
	)
	require.NoError(t, err)
	require.NotNil(t, res)
	require.Equal(t, 3, client.calls["sync_step2"])
	expected := "<original>Remember when you were young</original>\n" +
		"<translation>还记得你年少时</translation>\n" +
		"<explain>以阳光般绚烂的回忆开篇，反衬后文命运骤变下的陨落感。</explain>"
	require.Equal(t, expected, res.AnalysisBySection["appreciate_analysis"])
}

func TestParseJSONStepRepairsPrematureTopLevelClosure(t *testing.T) {
	raw := `{"analysis_summary":"整体评价","analysis_by_section":{"literary_analysis":"文学分析"}},"metadata":{"title":"Song"}}`
	var res TrackAnalysisResult
	err := parseJSONStep(t.Context(), raw, &res)
	require.NoError(t, err)
	require.Equal(t, "整体评价", res.AnalysisSummary)
	require.Equal(t, "文学分析", res.AnalysisBySection["literary_analysis"])
	require.Equal(t, "Song", res.Metadata["title"])
}

func TestParseJSONStepLiftsNestedMetadataInAnalysisBySection(t *testing.T) {
	raw := `{"analysis_summary":"整体评价","analysis_by_section":{"literary_analysis":"文学分析","metadata":{"title":"Song","genres":["Art Rock"]}},"background_info":"背景"}`
	var res TrackAnalysisResult
	err := parseJSONStep(t.Context(), raw, &res)
	require.NoError(t, err)
	require.NoError(t, res.Validate())
	require.Equal(t, "整体评价", res.AnalysisSummary)
	require.Equal(t, "文学分析", res.AnalysisBySection["literary_analysis"])
	require.NotContains(t, res.AnalysisBySection, "metadata")
	require.Equal(t, "Song", res.Metadata["title"])
}

func TestParseJSONStepRepairsTrailingExtraBrace(t *testing.T) {
	raw := `{"analysis_summary":"整体评价","analysis_by_section":{"literary_analysis":"文学分析"},"background_info":"背景","era_context":"时代"}}`
	var res TrackAnalysisResult
	err := parseJSONStep(t.Context(), raw, &res)
	require.NoError(t, err)
	require.NoError(t, res.Validate())
	require.Equal(t, "整体评价", res.AnalysisSummary)
	require.Equal(t, "文学分析", res.AnalysisBySection["literary_analysis"])
	require.Equal(t, "时代", res.EraContext)
}

func TestParseJSONStepReclaimsEscapedTopLevelSections(t *testing.T) {
	raw := `{"analysis_summary":"整体评价","analysis_by_section":{"literary_analysis":"文学分析","background_info":"内嵌背景","era_context":"内嵌时代"},"musical_analysis":"音乐风格","cultural_context":"文化背景","translation_notes":"翻译说明"}}`
	var res TrackAnalysisResult
	err := parseJSONStep(t.Context(), raw, &res)
	require.NoError(t, err)
	require.NoError(t, res.Validate())
	require.Equal(t, "文学分析", res.AnalysisBySection["literary_analysis"])
	require.Equal(t, "音乐风格", res.AnalysisBySection["musical_analysis"])
	require.Equal(t, "文化背景", res.AnalysisBySection["cultural_context"])
	require.Equal(t, "翻译说明", res.AnalysisBySection["translation_notes"])
	require.Equal(t, "内嵌背景", res.BackgroundInfo)
	require.Equal(t, "内嵌时代", res.EraContext)
	require.NotContains(t, res.AnalysisBySection, "background_info")
	require.NotContains(t, res.AnalysisBySection, "era_context")
}

func TestExecuteAlbumAnalysisWithRetryReportsRetryProgress(t *testing.T) {
	oldSleep := albumAnalysisRetrySleep
	albumAnalysisRetrySleep = func(_ context.Context, _ time.Duration) error {
		return nil
	}
	t.Cleanup(
		func() {
			albumAnalysisRetrySleep = oldSleep
		},
	)

	var events []common.InsightJobProgressEvent
	ctx := common.WithInsightJobProgressReporter(
		t.Context(),
		func(_ context.Context, event common.InsightJobProgressEvent) {
			events = append(events, event)
		},
	)

	attempts := 0
	res, err := executeAlbumAnalysisWithRetry(
		ctx, "gemini", func(_ context.Context) (*AlbumAnalysisResult, error) {
			attempts++
			switch attempts {
			case 1:
				return nil, errors.New("unexpected EOF")
			case 2:
				return &AlbumAnalysisResult{AnalysisSummary: "..."}, nil
			default:
				return &AlbumAnalysisResult{AnalysisSummary: "整专完成有效综合分析。"}, nil
			}
		},
	)
	require.NoError(t, err)
	require.NotNil(t, res)
	require.Equal(t, "整专完成有效综合分析。", res.AnalysisSummary)
	require.Equal(t, 3, attempts)
	require.Len(t, events, 2)
	require.Equal(t, common.InsightJobStepAlbumSynthesis, events[0].StepCode)
	require.Equal(t, common.InsightJobStepStatusRunning, events[0].Status)
	require.Equal(t, 1, events[0].Attempt)
	require.Equal(t, 2, events[1].Attempt)

	// 验证 context.Canceled 不会无意义重试
	canceledAttempts := 0
	_, cancelErr := executeAlbumAnalysisWithRetry(
		t.Context(), "gemini", func(_ context.Context) (*AlbumAnalysisResult, error) {
			canceledAttempts++
			return nil, context.Canceled
		},
	)
	require.ErrorIs(t, cancelErr, context.Canceled)
	require.Equal(t, 1, canceledAttempts)
}

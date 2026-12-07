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
				return `{"appreciate_analysis":"分段解读正文"}`, nil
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

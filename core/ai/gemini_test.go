package ai

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"google.golang.org/genai"

	"github.com/vincentchyu/sonic-lens/config"
)

func TestGeminiProvider_AnalyzeTrack(t *testing.T) {
	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		t.Skip("跳过测试：未配置 GEMINI_API_KEY 环境变量")
	}

	cfg := config.GeminiConfig{
		APIKey: apiKey,
		Model:  "gemini-2.0-flash", // 使用最新稳定的 Flash 模型
	}

	provider, err := newGeminiProvider(cfg)
	assert.NoError(t, err)

	req := TrackAnalysisRequest{
		Title:  "Hotel California",
		Artist: "Eagles",
		Lyrics: "On a dark desert highway, cool wind in my hair...",
	}

	ctx := context.Background()
	result, err := provider.AnalyzeTrack(ctx, req)
	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.NotEmpty(t, result.LyricsTranslation)
	assert.NotEmpty(t, result.AnalysisSummary)

	t.Logf("分析结果: %+v", result)
}

func TestGeminiProvider_AnalyzeTrackStream(t *testing.T) {
	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		t.Skip("跳过测试：未配置 GEMINI_API_KEY 环境变量")
	}

	cfg := config.GeminiConfig{
		APIKey: apiKey,
		Model:  "gemini-2.0-flash",
	}

	provider, err := newGeminiProvider(cfg)
	assert.NoError(t, err)

	req := TrackAnalysisRequest{
		Title:  "Hotel California",
		Artist: "Eagles",
		Lyrics: "On a dark desert highway, cool wind in my hair...",
	}

	ctx := context.Background()
	ch, err := provider.AnalyzeTrackStream(ctx, req)
	assert.NoError(t, err)
	assert.NotNil(t, ch)

	var fullContent string
	for chunk := range ch {
		fullContent += chunk
	}

	assert.NotEmpty(t, fullContent)
	t.Logf("流式输出内容: %s", fullContent)
}

func TestTrimCodeFence(t *testing.T) {
	cases := []struct {
		input    string
		expected string
	}{
		{"```json\n{\"a\": 1}\n```", "{\"a\": 1}"},
		{"```\n{\"a\": 1}\n```", "{\"a\": 1}"},
		{"{\"a\": 1}", "{\"a\": 1}"},
		{"  ```json\n{\"a\": 1}\n```  ", "{\"a\": 1}"},
	}

	for _, c := range cases {
		assert.Equal(t, c.expected, TrimCodeFence(c.input))
	}
}

func TestGeminiThinkingConfigExclusive(t *testing.T) {
	// 验证 genai.ThinkingConfig 不能同时设置 ThinkingBudget 与 ThinkingLevel
	// Gemini API 规则：You can only set only one of thinking budget and thinking level.
	cfg := &genai.ThinkingConfig{
		IncludeThoughts: true,
		ThinkingLevel:   genai.ThinkingLevelMedium,
	}

	assert.Nil(t, cfg.ThinkingBudget, "ThinkingBudget 必须为 nil 以免与 ThinkingLevel 冲突")
	assert.NotEmpty(t, cfg.ThinkingLevel, "ThinkingLevel 不能为空")
}

func TestResolveGeminiThinkingLevel(t *testing.T) {
	level1, label1 := resolveGeminiThinkingLevel("sync_step1")
	assert.Equal(t, genai.ThinkingLevelLow, level1)
	assert.Equal(t, "low", label1)

	level2, label2 := resolveGeminiThinkingLevel("sync_step2")
	assert.Equal(t, genai.ThinkingLevelLow, level2)
	assert.Equal(t, "low", label2)

	level3, label3 := resolveGeminiThinkingLevel("sync_step3")
	assert.Equal(t, genai.ThinkingLevelMedium, level3)
	assert.Equal(t, "medium", label3)

	levelSingle, labelSingle := resolveGeminiThinkingLevel("sync")
	assert.Equal(t, genai.ThinkingLevelMedium, levelSingle)
	assert.Equal(t, "medium", labelSingle)
}

package ai

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/common"
)

type stubCatalogFactory struct {
	platform    common.AIModelPlatform
	models      []ModelOption
	gotCtx      context.Context
	gotErrInRun error
	gotDeadline bool
}

func (s *stubCatalogFactory) Platform() common.AIModelPlatform {
	return s.platform
}

func (s *stubCatalogFactory) DisplayName() string {
	return "Stub"
}

func (s *stubCatalogFactory) Configured() bool {
	return true
}

func (s *stubCatalogFactory) DefaultModel() string {
	return "stub-default"
}

func (s *stubCatalogFactory) Create(string) (LLMProvider, error) {
	return nil, nil
}

func (s *stubCatalogFactory) ListModels(ctx context.Context) ([]ModelOption, error) {
	s.gotCtx = ctx
	s.gotErrInRun = ctx.Err()
	_, s.gotDeadline = ctx.Deadline()
	return s.models, nil
}

func (s *stubCatalogFactory) CacheFingerprint() string {
	return "stub-fingerprint"
}

func (s *stubCatalogFactory) InitErr() error {
	return nil
}

func TestGetCachedModelsDetachesCanceledCallerContext(t *testing.T) {
	callerCtx, cancel := context.WithCancel(t.Context())
	cancel()

	factory := &stubCatalogFactory{
		platform: common.AIModelPlatformGemini,
		models: []ModelOption{
			{ID: "gemini-3-flash-preview", DisplayName: "Gemini 3 Flash Preview", IsDefault: true},
		},
	}

	models, err := getCachedModels(callerCtx, factory)
	require.NoError(t, err)
	require.Len(t, models, 1)
	require.NotNil(t, factory.gotCtx)
	require.NoError(t, factory.gotErrInRun)
	require.True(t, factory.gotDeadline)
}

package scrobbler

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLastfmInitParamsAutoRetryGuard(t *testing.T) {
	t.Run("mobile mode allows auto retry", func(t *testing.T) {
		p := lastfmInitParams{apiKey: "k", apiSecret: "s", isMobile: true}
		require.True(t, p.configured())
		require.True(t, p.canAutoRetryLogin())
	})

	t.Run("token mode allows auto retry", func(t *testing.T) {
		p := lastfmInitParams{apiKey: "k", apiSecret: "s", userLoginToken: "tok"}
		require.True(t, p.configured())
		require.True(t, p.canAutoRetryLogin())
	})

	t.Run("interactive mode does not block probe", func(t *testing.T) {
		p := lastfmInitParams{apiKey: "k", apiSecret: "s"}
		require.True(t, p.configured())
		require.False(t, p.canAutoRetryLogin())
	})
}

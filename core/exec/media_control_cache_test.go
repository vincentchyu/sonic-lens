package exec

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetMediaControlNowPlayingCacheAndSingleflight(t *testing.T) {
	origRun := runMediaControlCommandFn
	origNow := mediaControlNowFn
	t.Cleanup(func() {
		runMediaControlCommandFn = origRun
		mediaControlNowFn = origNow
		resetMediaControlCache()
	})
	resetMediaControlCache()

	currentTime := time.Date(2026, 12, 17, 19, 30, 0, 0, time.UTC)
	var timeMu sync.Mutex
	mediaControlNowFn = func() time.Time {
		timeMu.Lock()
		defer timeMu.Unlock()
		return currentTime
	}

	var calls atomic.Int32
	gate := make(chan struct{})
	runMediaControlCommandFn = func(ctx context.Context, command string, args ...string) (string, error) {
		n := calls.Add(1)
		if n == 1 {
			<-gate
		}
		return `{"bundleIdentifier":"com.roon.Roon","playing":true,"title":"Time","artist":"Pink Floyd"}`, nil
	}

	// 并发 3 路调用应合并为 1 次底层 media-control 执行。
	var wg sync.WaitGroup
	results := make([]*MediaControlNowPlayingInfo, 3)
	errs := make([]error, 3)
	for i := range 3 {
		wg.Go(func() {
			results[i], errs[i] = GetMediaControlNowPlaying(t.Context())
		})
	}
	time.Sleep(20 * time.Millisecond)
	close(gate)
	wg.Wait()

	assert.Equal(t, int32(1), calls.Load())
	for i := range 3 {
		require.NoError(t, errs[i])
		require.NotNil(t, results[i])
		assert.Equal(t, "Time", results[i].Title)
	}

	// 修改返回值不应污染缓存。
	results[0].Title = "Mutated"
	cached, err := GetMediaControlNowPlaying(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "Time", cached.Title)
	assert.Equal(t, int32(1), calls.Load())

	// GetMediaControlNowPlayingFresh 应绕过缓存直接刷新。
	fresh, err := GetMediaControlNowPlayingFresh(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "Time", fresh.Title)
	assert.Equal(t, int32(2), calls.Load())

	// 超过 TTL 后应重新触发查询。
	timeMu.Lock()
	currentTime = currentTime.Add(mediaControlCacheTTL + time.Millisecond)
	timeMu.Unlock()

	refreshed, err := GetMediaControlNowPlaying(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "Time", refreshed.Title)
	assert.Equal(t, int32(3), calls.Load())
}

package audirvana

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/common"
)

func TestAudirvanaHelperSnapshotConversionAndFreshness(t *testing.T) {
	client := NewHelperClient("/non-existent/helper")
	now := time.Now()

	snap := &HelperSnapshot{
		Event:      "snapshot",
		Reason:     "poll",
		Running:    true,
		AppName:    common.AppAudirvanaStudio,
		State:      "playing",
		ReceivedAt: now,
		Track: &HelperTrackPayload{
			Title:    "目击你刚刚完成这一跳",
			Album:    "近人可读",
			Artist:   "寸铁",
			Duration: 313.2,
			Position: 52.5,
			URL:      "",
		},
	}

	wake := client.applySnapshot(snap)
	assert.True(t, wake)

	got, ok := client.LatestSnapshot(40 * time.Second)
	require.True(t, ok)
	assert.Equal(t, common.AppAudirvanaStudio, got.AppName)

	info := got.ToTrackInfo(t.Context())
	require.NotNil(t, info)
	assert.Equal(t, "目击你刚刚完成这一跳", info.Title)
	assert.Equal(t, int64(313), info.Duration)
	assert.Equal(t, 52.5, info.Position)
	assert.Equal(t, common.AppAudirvanaStudio, info.AppName)

	// 过期后自动失效供上层降级
	client.mu.Lock()
	client.latest.ReceivedAt = time.Now().Add(-50 * time.Second)
	client.mu.Unlock()
	_, ok = client.LatestSnapshot(40 * time.Second)
	assert.False(t, ok)
}

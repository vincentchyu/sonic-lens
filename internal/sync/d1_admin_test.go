package d1sync

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestD1AdminHelpers(t *testing.T) {
	require.Equal(t, d1DefaultChunkLimit, clampD1ChunkLimit(0))
	require.Equal(t, d1MinChunkLimit, clampD1ChunkLimit(10))
	require.Equal(t, d1MaxChunkLimit, clampD1ChunkLimit(9999))
	require.Equal(t, 800, clampD1ChunkLimit(800))

	now := time.Now()
	parsedDefault, err := parseD1WatermarkTarget("")
	require.NoError(t, err)
	require.WithinDuration(t, now, parsedDefault, 2*time.Second)

	parsedExact, err := parseD1WatermarkTarget("2026-12-24T12:00:00Z")
	require.NoError(t, err)
	require.Equal(t, 2026, parsedExact.Year())

	_, err = parseD1WatermarkTarget("not-a-time")
	require.Error(t, err)

	_, err = RunD1ManualSync(context.Background(), "unknown_table", "incremental", 500)
	require.ErrorContains(t, err, "不支持的 D1 同步表")

	_, err = RunD1ManualSync(context.Background(), "tracks", "bad_mode", 500)
	require.ErrorContains(t, err, "不支持的同步模式")

	_, err = RunD1ManualSync(context.Background(), "genres", "chunked", 500)
	require.ErrorContains(t, err, "分批同步仅支持")

	_, err = AdvanceD1Watermark(context.Background(), "bad_table", "")
	require.ErrorContains(t, err, "不支持的 D1 同步表")

	recordD1SchedulerStatus(parsedExact, errors.New("limit exceeded"))
	gotTime, gotErr := getD1SchedulerLastStatus()
	require.Equal(t, parsedExact, gotTime)
	require.Equal(t, "limit exceeded", gotErr)

	recordD1SchedulerStatus(parsedExact, nil)
	_, gotErr = getD1SchedulerLastStatus()
	require.Empty(t, gotErr)

	// 验证同秒复合游标
	clearD1ChunkCursor("play_records")
	require.Equal(t, int64(0), getD1ChunkAfterID("play_records", parsedExact))
	setD1ChunkCursor("play_records", parsedExact, 500)
	require.Equal(t, int64(500), getD1ChunkAfterID("play_records", parsedExact))
	require.Equal(t, int64(0), getD1ChunkAfterID("play_records", parsedExact.Add(time.Second)))
	clearD1ChunkCursor("play_records")
	require.Equal(t, int64(0), getD1ChunkAfterID("play_records", parsedExact))
}

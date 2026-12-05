package applemusic

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeHelperProcess struct {
	reader   *io.PipeReader
	writer   *io.PipeWriter
	waitCh   chan error
	killOnce sync.Once
	killed   atomic.Bool
}

func newFakeHelperProcess() *fakeHelperProcess {
	r, w := io.Pipe()
	return &fakeHelperProcess{
		reader: r,
		writer: w,
		waitCh: make(chan error, 1),
	}
}

func (f *fakeHelperProcess) Stdout() io.ReadCloser {
	return f.reader
}

func (f *fakeHelperProcess) Wait() error {
	err, ok := <-f.waitCh
	if !ok {
		return nil
	}
	return err
}

func (f *fakeHelperProcess) Kill() error {
	f.killOnce.Do(func() {
		f.killed.Store(true)
		_ = f.writer.Close()
		_ = f.reader.Close()
		select {
		case f.waitCh <- context.Canceled:
		default:
		}
	})
	return nil
}

func (f *fakeHelperProcess) CloseNormal() {
	f.killOnce.Do(func() {
		_ = f.writer.Close()
		select {
		case f.waitCh <- nil:
		default:
		}
	})
}

func (f *fakeHelperProcess) EmitLine(line string) error {
	_, err := io.WriteString(f.writer, line+"\n")
	return err
}

func createFakeExecutable(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "sonic-applemusic-helper")
	require.NoError(t, os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755))
	return bin
}

func TestHelperClientReceivesSnapshotsAndWakesOnStateChange(t *testing.T) {
	origStart := startHelperProcessFn
	defer func() { startHelperProcessFn = origStart }()

	proc := newFakeHelperProcess()
	startHelperProcessFn = func(ctx context.Context, binaryPath string) (helperProcess, error) {
		return proc, nil
	}

	client := NewHelperClient(createFakeExecutable(t))
	eventCh, stop := client.Start(t.Context())
	defer stop()

	// 1. startup 应唤醒并更新快照
	require.NoError(t, proc.EmitLine(`{"event":"snapshot","reason":"startup","timestamp_ms":1000,"running":true,"state":"playing","track":{"name":"十万毫升泪水","album":"天使与魔鬼的对话","artist":"蔡健雅","album_artist":"蔡健雅","duration":267.5,"player_position":12.3,"database_id":901,"composer":"蔡健雅","disc_count":1,"disc_number":1,"genre":"國語流行","kind":"Apple Music AAC 音频文件","favorited":true,"release_date":"2013-09-24T00:00:00Z","sample_rate":44100,"track_count":10,"track_number":5,"year":2013}}`))

	select {
	case <-eventCh:
	case <-time.After(2 * time.Second):
		t.Fatal("等待 startup 唤醒超时")
	}

	snap, ok := client.LatestSnapshot(10 * time.Second)
	require.True(t, ok)
	assert.True(t, snap.Running)
	assert.Equal(t, "playing", snap.State)

	info := snap.ToTrackInfo()
	require.NotNil(t, info)
	assert.Equal(t, "十万毫升泪水", info.Title)
	assert.Equal(t, "国语流行", info.Genre)
	assert.Equal(t, "Apple Music AAC 音频文件", info.Kind)
	assert.True(t, info.Favorited)
	assert.Equal(t, 44100, info.SampleRate)
	assert.Equal(t, 901, info.DatabaseID)
	assert.Equal(t, 2013, info.ReleaseDate.Year())

	// 2. 同曲目 poll 仅刷新内存进度，不应再次触发唤醒信号
	require.NoError(t, proc.EmitLine(`{"event":"snapshot","reason":"poll","timestamp_ms":3000,"running":true,"state":"playing","track":{"name":"十万毫升泪水","album":"天使与魔鬼的对话","artist":"蔡健雅","album_artist":"蔡健雅","duration":267.5,"player_position":14.3,"database_id":901,"composer":"蔡健雅","disc_count":1,"disc_number":1,"genre":"國語流行","kind":"Apple Music AAC 音频文件","favorited":true,"release_date":"2013-09-24T00:00:00Z","sample_rate":44100,"track_count":10,"track_number":5,"year":2013}}`))

	require.Eventually(t, func() bool {
		s, ok := client.LatestSnapshot(10 * time.Second)
		return ok && s.Track != nil && s.Track.PlayerPosition > 14.0
	}, 2*time.Second, 10*time.Millisecond)

	select {
	case <-eventCh:
		t.Fatal("稳态 poll 不应触发立即唤醒")
	case <-time.After(40 * time.Millisecond):
	}

	// 3. notification 切歌应立刻触发唤醒
	require.NoError(t, proc.EmitLine(`{"event":"snapshot","reason":"notification","timestamp_ms":5000,"running":true,"state":"playing","track":{"name":"红色高跟鞋","album":"若你碰到他","artist":"蔡健雅","album_artist":"蔡健雅","duration":206,"player_position":0.5,"database_id":902,"composer":"蔡健雅","disc_count":1,"disc_number":1,"genre":"國語流行","kind":"Apple Music AAC 音频文件","favorited":false,"release_date":"2009-08-19T00:00:00Z","sample_rate":44100,"track_count":10,"track_number":2,"year":2009}}`))

	select {
	case <-eventCh:
	case <-time.After(2 * time.Second):
		t.Fatal("切歌 notification 应立即唤醒")
	}

	// 4. terminated 停播应立刻触发唤醒
	require.NoError(t, proc.EmitLine(`{"event":"snapshot","reason":"terminated","timestamp_ms":7000,"running":false,"state":"stopped"}`))

	select {
	case <-eventCh:
	case <-time.After(2 * time.Second):
		t.Fatal("terminated 事件应立即唤醒")
	}

	health := client.Health()
	assert.Equal(t, "helper", health.Mode)
	assert.True(t, health.Connected)
	assert.False(t, health.Running)
	assert.Equal(t, uint64(4), health.EventCount)
}

func TestHelperClientSkipsInvalidJSONAndRecovers(t *testing.T) {
	origStart := startHelperProcessFn
	defer func() { startHelperProcessFn = origStart }()

	proc := newFakeHelperProcess()
	startHelperProcessFn = func(ctx context.Context, binaryPath string) (helperProcess, error) {
		return proc, nil
	}

	client := NewHelperClient(createFakeExecutable(t))
	eventCh, stop := client.Start(t.Context())
	defer stop()

	require.NoError(t, proc.EmitLine(`not-valid-json`))
	require.NoError(t, proc.EmitLine(`{"event":"snapshot","reason":"startup","timestamp_ms":1000,"running":true,"state":"paused"}`))

	select {
	case <-eventCh:
	case <-time.After(2 * time.Second):
		t.Fatal("跳过坏行后应能继续消费合法快照")
	}

	snap, ok := client.LatestSnapshot(10 * time.Second)
	require.True(t, ok)
	assert.Equal(t, "paused", snap.State)
}

func TestHelperClientReconnectsOnUnexpectedEOF(t *testing.T) {
	origStart := startHelperProcessFn
	origBackoffs := helperRestartBackoffs
	helperRestartBackoffs = []time.Duration{20 * time.Millisecond}
	defer func() {
		startHelperProcessFn = origStart
		helperRestartBackoffs = origBackoffs
	}()

	var starts atomic.Int32
	proc1 := newFakeHelperProcess()
	proc2 := newFakeHelperProcess()

	startHelperProcessFn = func(ctx context.Context, binaryPath string) (helperProcess, error) {
		if starts.Add(1) == 1 {
			return proc1, nil
		}
		return proc2, nil
	}

	client := NewHelperClient(createFakeExecutable(t))
	eventCh, stop := client.Start(t.Context())
	defer stop()

	require.NoError(t, proc1.EmitLine(`{"event":"snapshot","reason":"startup","timestamp_ms":1000,"running":false,"state":"stopped"}`))
	select {
	case <-eventCh:
	case <-time.After(2 * time.Second):
		t.Fatal("首条快照超时")
	}

	// 模拟子进程意外退出
	proc1.CloseNormal()

	require.Eventually(t, func() bool {
		return starts.Load() >= 2
	}, 2*time.Second, 10*time.Millisecond)

	require.NoError(t, proc2.EmitLine(`{"event":"snapshot","reason":"startup","timestamp_ms":2000,"running":true,"state":"playing","track":{"name":"新歌","album":"专辑","artist":"歌手","duration":180,"player_position":1,"database_id":123}}`))

	require.Eventually(t, func() bool {
		h := client.Health()
		return h.Connected && h.RestartCount >= 1 && h.Running
	}, 2*time.Second, 10*time.Millisecond)
}

func TestHelperClientFallbackWhenMissingBinaryOrStale(t *testing.T) {
	missingClient := NewHelperClient(filepath.Join(t.TempDir(), "not-exists-helper"))
	_, stopMissing := missingClient.Start(t.Context())
	defer stopMissing()

	_, ok := missingClient.LatestSnapshot(10 * time.Second)
	assert.False(t, ok)
	assert.Equal(t, "fallback", missingClient.Health().Mode)

	// 验证快照超期后也返回 false
	staleClient := NewHelperClient("")
	staleClient.applySnapshot(&HelperSnapshot{
		Event:      "snapshot",
		Reason:     "startup",
		Running:    true,
		State:      "playing",
		ReceivedAt: time.Now().Add(-1 * time.Minute),
	})
	_, staleOK := staleClient.LatestSnapshot(10 * time.Second)
	assert.False(t, staleOK)
}

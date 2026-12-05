package insight

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/ai"
	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/core/lyrics"
	"github.com/vincentchyu/sonic-lens/core/websocket"
	"github.com/vincentchyu/sonic-lens/internal/model"
	"github.com/vincentchyu/sonic-lens/internal/testutil"
)

type mockLyricsProvider struct {
	name string
	fn   func(ctx context.Context, artist, album, track string) (string, error)
}

func (m *mockLyricsProvider) GetName() string {
	return m.name
}

func (m *mockLyricsProvider) GetLyrics(ctx context.Context, artist, album, track string) (string, error) {
	return m.fn(ctx, artist, album, track)
}

func setupLyricsAsyncTestEnv(t *testing.T, providers ...lyrics.Provider) (*serviceImpl, chan websocket.WsTrackLyricsUpdateData) {
	t.Helper()

	prevLogger := log.Logger
	log.Logger = zap.NewNop()
	t.Cleanup(func() {
		log.Logger = prevLogger
	})

	db := testutil.NewMemoryDB(
		t,
		`CREATE TABLE IF NOT EXISTS tracks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL DEFAULT '',
			album TEXT NOT NULL DEFAULT '',
			album_subtitle TEXT NOT NULL DEFAULT '',
			track TEXT NOT NULL DEFAULT '',
			track_number INTEGER NOT NULL DEFAULT 0,
			disc_number INTEGER NOT NULL DEFAULT 1,
			duration INTEGER DEFAULT 0,
			genre TEXT DEFAULT '',
			play_count INTEGER DEFAULT 0,
			is_apple_music_fav INTEGER DEFAULT 0,
			is_last_fm_fav INTEGER DEFAULT 0,
			created_at DATETIME,
			updated_at DATETIME,
			version INTEGER NOT NULL DEFAULT 1
		);`,
		`CREATE TABLE IF NOT EXISTS track_lyrics (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER NOT NULL DEFAULT 0,
			artist TEXT NOT NULL DEFAULT '',
			album TEXT NOT NULL DEFAULT '',
			track TEXT NOT NULL DEFAULT '',
			lyrics_original TEXT,
			lyrics_source TEXT NOT NULL DEFAULT '',
			lang_code TEXT NOT NULL DEFAULT '',
			synced INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME,
			updated_at DATETIME
		);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_lyrics_artist_album_track ON track_lyrics(artist, album, track);`,
	)
	testutil.SetupTestGlobalMySQL(t, db)

	broadcastCh := make(chan websocket.WsTrackLyricsUpdateData, 16)
	origBroadcast := broadcastTrackLyricsUpdate
	broadcastTrackLyricsUpdate = func(ctx context.Context, data *websocket.WsTrackLyricsUpdateData) {
		if data != nil {
			broadcastCh <- *data
		}
	}
	t.Cleanup(func() {
		broadcastTrackLyricsUpdate = origBroadcast
	})

	svc := &serviceImpl{
		llmCache:          make(map[string]ai.LLMProvider),
		providers:         providers,
		lyricsCoordinator: newLyricsFetchCoordinator(),
	}
	return svc, broadcastCh
}

func TestGetLyricsAsyncReturnsReadyImmediatelyWhenDatabaseHit(t *testing.T) {
	var providerCalls atomic.Int32
	svc, broadcastCh := setupLyricsAsyncTestEnv(
		t,
		&mockLyricsProvider{
			name: "MockProvider",
			fn: func(ctx context.Context, artist, album, track string) (string, error) {
				providerCalls.Add(1)
				return "", nil
			},
		},
	)

	ctx := t.Context()
	require.NoError(
		t, model.CreateTrackLyrics(
			ctx, &model.TrackLyrics{
				Artist:         "Gracie Abrams",
				Album:          "Good Riddance",
				Track:          "Full machine",
				LyricsOriginal: "[00:05.00]I'm a shameless caller",
				Synced:         true,
			},
		),
	)

	res, err := svc.GetLyricsAsync(ctx, "Gracie Abrams", "Good Riddance", "Full machine", 3, 1, false)
	require.NoError(t, err)
	require.Equal(t, common.TrackLyricsStatusReady, res.Status)
	require.NotNil(t, res.Lyrics)
	require.Contains(t, res.Lyrics.LyricsOriginal, "shameless caller")
	require.Equal(t, int32(0), providerCalls.Load())
	require.Empty(t, broadcastCh)
}

func TestGetLyricsAsyncDeduplicatesInFlightAndBroadcastsReady(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var providerCalls atomic.Int32

	svc, broadcastCh := setupLyricsAsyncTestEnv(
		t,
		&mockLyricsProvider{
			name: "LrcAPI",
			fn: func(ctx context.Context, artist, album, track string) (string, error) {
				if providerCalls.Add(1) == 1 {
					close(started)
				}
				<-release
				return "[00:12.00]I almost lost it", nil
			},
		},
	)

	ctx := t.Context()
	const concurrent = 5
	var wg sync.WaitGroup
	results := make([]*GetLyricsResult, concurrent)
	errs := make([]error, concurrent)

	for i := range concurrent {
		wg.Go(func() {
			results[i], errs[i] = svc.GetLyricsAsync(ctx, "Gracie Abrams", "Good Riddance", "Full machine", 3, 1, false)
		})
	}
	wg.Wait()

	for i := range concurrent {
		require.NoError(t, errs[i])
		require.Equal(t, common.TrackLyricsStatusPending, results[i].Status)
	}

	<-started
	close(release)

	select {
	case msg := <-broadcastCh:
		require.Equal(t, common.TrackLyricsStatusReady, msg.Status)
		require.Equal(t, "Gracie Abrams", msg.Artist)
		require.Equal(t, "Good Riddance", msg.Album)
		require.Equal(t, "Full machine", msg.Track)
		require.Equal(t, int8(3), msg.TrackNumber)
		require.Equal(t, int8(1), msg.DiscNumber)
		require.True(t, msg.HasLRC)
		require.Equal(t, "[00:12.00]I almost lost it", msg.Lyrics)
		require.Equal(t, "LrcAPI", msg.Source)
	case <-time.After(2 * time.Second):
		t.Fatal("等待歌词异步广播超时")
	}

	require.Equal(t, int32(1), providerCalls.Load())

	// 广播后数据库应已入库，再次查询直接命中 ready
	res, err := svc.GetLyricsAsync(ctx, "Gracie Abrams", "Good Riddance", "Full machine", 3, 1, false)
	require.NoError(t, err)
	require.Equal(t, common.TrackLyricsStatusReady, res.Status)
	require.NotNil(t, res.Lyrics)
	require.Equal(t, "[00:12.00]I almost lost it", res.Lyrics.LyricsOriginal)
}

func TestGetLyricsAsyncNegativeCacheAndForceBypass(t *testing.T) {
	var providerCalls atomic.Int32
	svc, broadcastCh := setupLyricsAsyncTestEnv(
		t,
		&mockLyricsProvider{
			name: "LrcAPI",
			fn: func(ctx context.Context, artist, album, track string) (string, error) {
				call := providerCalls.Add(1)
				if call == 1 {
					return "", errors.New("upstream timeout")
				}
				return "[00:01.00]Recovered line", nil
			},
		},
	)

	ctx := t.Context()
	res1, err := svc.GetLyricsAsync(ctx, "Artist A", "Album A", "Track A", 1, 1, false)
	require.NoError(t, err)
	require.Equal(t, common.TrackLyricsStatusPending, res1.Status)

	select {
	case msg := <-broadcastCh:
		require.Equal(t, common.TrackLyricsStatusFailed, msg.Status)
		require.Contains(t, msg.Error, "upstream timeout")
	case <-time.After(2 * time.Second):
		t.Fatal("等待失败广播超时")
	}

	// 负缓存有效期内普通请求直接返回 failed，不再次触发外部调用
	res2, err := svc.GetLyricsAsync(ctx, "Artist A", "Album A", "Track A", 1, 1, false)
	require.NoError(t, err)
	require.Equal(t, common.TrackLyricsStatusFailed, res2.Status)
	require.Equal(t, int32(1), providerCalls.Load())

	// force=true 穿透负缓存重新抓取并广播 ready
	res3, err := svc.GetLyricsAsync(ctx, "Artist A", "Album A", "Track A", 1, 1, true)
	require.NoError(t, err)
	require.Equal(t, common.TrackLyricsStatusPending, res3.Status)

	select {
	case msg := <-broadcastCh:
		require.Equal(t, common.TrackLyricsStatusReady, msg.Status)
		require.Equal(t, "[00:01.00]Recovered line", msg.Lyrics)
		require.True(t, msg.HasLRC)
	case <-time.After(2 * time.Second):
		t.Fatal("等待 force 恢复广播超时")
	}

	require.Equal(t, int32(2), providerCalls.Load())
}

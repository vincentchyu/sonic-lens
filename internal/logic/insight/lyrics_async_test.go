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
			is_listenbrainz_fav INTEGER DEFAULT 0,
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

type fakeLyricsNegativeStore struct {
	mu          sync.Mutex
	entries     map[string]lyricsNegativeEntry
	lastTTL     map[string]time.Duration
	deleteCount int
}

func newFakeLyricsNegativeStore() *fakeLyricsNegativeStore {
	return &fakeLyricsNegativeStore{
		entries: make(map[string]lyricsNegativeEntry),
		lastTTL: make(map[string]time.Duration),
	}
}

func (f *fakeLyricsNegativeStore) Get(_ context.Context, key string) (lyricsNegativeEntry, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	entry, ok := f.entries[key]
	if !ok {
		return lyricsNegativeEntry{}, false, nil
	}
	return entry, true, nil
}

func (f *fakeLyricsNegativeStore) Set(_ context.Context, key string, entry lyricsNegativeEntry, ttl time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.entries[key] = entry
	f.lastTTL[key] = ttl
	return nil
}

func (f *fakeLyricsNegativeStore) Delete(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleteCount++
	delete(f.entries, key)
	return nil
}

func TestGetLyricsAsyncUsesTieredNegativeCacheTTLAndPersistsAcrossRestart(t *testing.T) {
	store := newFakeLyricsNegativeStore()
	var providerCalls atomic.Int32
	svc, broadcastCh := setupLyricsAsyncTestEnv(
		t,
		&mockLyricsProvider{
			name: "LrcAPI",
			fn: func(ctx context.Context, artist, album, track string) (string, error) {
				call := providerCalls.Add(1)
				if track == "FailTrack" {
					return "", errors.New("network timeout")
				}
				if call >= 3 {
					return "[00:02.00]Found after force", nil
				}
				return "", nil
			},
		},
	)
	svc.lyricsCoordinator.store = store

	ctx := t.Context()

	// 1. not_found 写入 7 天长 TTL
	res1, err := svc.GetLyricsAsync(ctx, "Artist B", "Album B", "Instrumental", 1, 1, false)
	require.NoError(t, err)
	require.Equal(t, common.TrackLyricsStatusPending, res1.Status)
	select {
	case msg := <-broadcastCh:
		require.Equal(t, common.TrackLyricsStatusNotFound, msg.Status)
	case <-time.After(2 * time.Second):
		t.Fatal("等待 not_found 广播超时")
	}
	notFoundKey := normalizedLyricsKey("Artist B", "Album B", "Instrumental")
	store.mu.Lock()
	require.Equal(t, lyricsNotFoundCacheTTL, store.lastTTL[notFoundKey])
	store.mu.Unlock()

	// 2. failed 写入 3 分钟短 TTL
	res2, err := svc.GetLyricsAsync(ctx, "Artist B", "Album B", "FailTrack", 2, 1, false)
	require.NoError(t, err)
	require.Equal(t, common.TrackLyricsStatusPending, res2.Status)
	select {
	case msg := <-broadcastCh:
		require.Equal(t, common.TrackLyricsStatusFailed, msg.Status)
	case <-time.After(2 * time.Second):
		t.Fatal("等待 failed 广播超时")
	}
	failedKey := normalizedLyricsKey("Artist B", "Album B", "FailTrack")
	store.mu.Lock()
	require.Equal(t, lyricsFailedCacheTTL, store.lastTTL[failedKey])
	store.mu.Unlock()

	// 3. 模拟服务重启：替换一个新的空白内存 coordinator，仅共享 store
	restartedCoordinator := newLyricsFetchCoordinator()
	restartedCoordinator.store = store
	svc.lyricsCoordinator = restartedCoordinator

	resAfterRestart, err := svc.GetLyricsAsync(ctx, "Artist B", "Album B", "Instrumental", 1, 1, false)
	require.NoError(t, err)
	require.Equal(t, common.TrackLyricsStatusNotFound, resAfterRestart.Status)
	require.Equal(t, int32(2), providerCalls.Load())

	// 4. force=true 同步清理外部负缓存并重新抓取成功
	resForced, err := svc.GetLyricsAsync(ctx, "Artist B", "Album B", "Instrumental", 1, 1, true)
	require.NoError(t, err)
	require.Equal(t, common.TrackLyricsStatusPending, resForced.Status)
	select {
	case msg := <-broadcastCh:
		require.Equal(t, common.TrackLyricsStatusReady, msg.Status)
		require.Equal(t, "[00:02.00]Found after force", msg.Lyrics)
	case <-time.After(2 * time.Second):
		t.Fatal("等待 force 抓取广播超时")
	}
	store.mu.Lock()
	require.GreaterOrEqual(t, store.deleteCount, 1)
	store.mu.Unlock()
}

func TestGetLyricsAsyncNormalizesReleaseTypeSuffixAcrossCacheAndKeys(t *testing.T) {
	var providerCalls atomic.Int32
	svc, broadcastCh := setupLyricsAsyncTestEnv(
		t,
		&mockLyricsProvider{
			name: "LrcAPI",
			fn: func(ctx context.Context, artist, album, track string) (string, error) {
				providerCalls.Add(1)
				require.Equal(t, "CUT OFF!", album)
				return "[00:01.00]A deathbed song", nil
			},
		},
	)

	ctx := t.Context()
	require.Equal(
		t,
		normalizedLyricsKey("Re-TROS", "CUT OFF! - EP", "A deathbed song"),
		normalizedLyricsKey("Re-TROS", "CUT OFF!", "A deathbed song"),
	)

	res, err := svc.GetLyricsAsync(ctx, "Re-TROS", "CUT OFF! - EP", "A deathbed song", 2, 1, false)
	require.NoError(t, err)
	require.Equal(t, common.TrackLyricsStatusPending, res.Status)

	select {
	case msg := <-broadcastCh:
		require.Equal(t, common.TrackLyricsStatusReady, msg.Status)
		require.Equal(t, "CUT OFF!", msg.Album)
	case <-time.After(2 * time.Second):
		t.Fatal("等待歌词异步抓取广播超时")
	}

	// 使用干净专辑名再次请求必须直接命中 DB 缓存，不重复请求外部 Provider
	hitRes, err := svc.GetLyricsAsync(ctx, "Re-TROS", "CUT OFF!", "A deathbed song", 2, 1, false)
	require.NoError(t, err)
	require.Equal(t, common.TrackLyricsStatusReady, hitRes.Status)
	require.NotNil(t, hitRes.Lyrics)
	require.Equal(t, "CUT OFF!", hitRes.Lyrics.Album)
	require.Equal(t, int32(1), providerCalls.Load())
}

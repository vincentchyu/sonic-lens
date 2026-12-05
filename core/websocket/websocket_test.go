package websocket

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
)

func TestLibraryUpdateBatcherFlushesLatestVersionOnce(t *testing.T) {
	var versions []int64
	batcher := newLibraryUpdateBatcher(
		time.Minute, func(ctx context.Context, version int64) {
			versions = append(versions, version)
		},
	)

	batcher.enqueue(context.Background(), libraryUpdateEvent{
		EntityType: "track",
		EntityID:   101,
		Operation:  "upsert",
		Version:    11,
	})
	batcher.enqueue(context.Background(), libraryUpdateEvent{
		EntityType: "track",
		EntityID:   101,
		Operation:  "upsert",
		Version:    12,
	})
	batcher.enqueue(context.Background(), libraryUpdateEvent{
		EntityType: "album",
		EntityID:   202,
		Operation:  "delete",
		Version:    15,
	})

	batcher.flush(context.Background())

	require.Equal(t, []int64{15}, versions)
	require.Empty(t, batcher.pending)
	require.Nil(t, batcher.timer)
}

func TestLibraryUpdateBatcherDeduplicatesByEntity(t *testing.T) {
	batcher := newLibraryUpdateBatcher(time.Minute, func(ctx context.Context, version int64) {})

	batcher.enqueue(context.Background(), libraryUpdateEvent{
		EntityType: "track",
		EntityID:   3022,
		Operation:  "upsert",
		Version:    21,
	})
	batcher.enqueue(context.Background(), libraryUpdateEvent{
		EntityType: "track",
		EntityID:   3022,
		Operation:  "delete",
		Version:    22,
	})
	batcher.enqueue(context.Background(), libraryUpdateEvent{
		EntityType: "track",
		EntityID:   3023,
		Operation:  "upsert",
		Version:    23,
	})

	require.Len(t, batcher.pending, 2)
	require.Equal(t, "delete", batcher.pending[batcher.pendingKey("track", 3022)].Operation)
	require.Equal(t, int64(22), batcher.pending[batcher.pendingKey("track", 3022)].Version)
	require.Equal(t, "upsert", batcher.pending[batcher.pendingKey("track", 3023)].Operation)

	if batcher.timer != nil {
		batcher.timer.Stop()
	}
}

func TestLibraryUpdateBatcherSkipsInvalidEvent(t *testing.T) {
	var versions []int64
	batcher := newLibraryUpdateBatcher(
		time.Minute, func(ctx context.Context, version int64) {
			versions = append(versions, version)
		},
	)

	batcher.enqueue(context.Background(), libraryUpdateEvent{
		EntityType: "track",
		EntityID:   0,
		Operation:  "upsert",
		Version:    1,
	})
	batcher.flush(context.Background())

	require.Empty(t, versions)
	require.Empty(t, batcher.pending)
	require.Nil(t, batcher.timer)
}

func resetWSClientsForTest(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		clientsMutex.Lock()
		conns := make([]*websocket.Conn, 0, len(clients))
		for conn := range clients {
			conns = append(conns, conn)
		}
		clientsMutex.Unlock()
		for _, conn := range conns {
			RemoveClient(conn)
		}
	})
}

func startTestWSServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := UpgradeConnection(w, r)
		if err != nil {
			return
		}
		AddClient(conn)
		go HandleWebSocketMessages(conn)
	}))
	t.Cleanup(srv.Close)
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	return srv, wsURL
}

func TestBroadcastConcurrentSafe(t *testing.T) {
	resetWSClientsForTest(t)
	_, wsURL := startTestWSServer(t)

	dialer := websocket.DefaultDialer
	clientConn, _, err := dialer.Dial(wsURL, nil)
	require.NoError(t, err)
	defer clientConn.Close()

	// 等待服务端 AddClient 完成登记
	require.Eventually(t, func() bool {
		clientsMutex.RLock()
		defer clientsMutex.RUnlock()
		return len(clients) == 1
	}, time.Second, 5*time.Millisecond)

	const goroutines = 4
	const perGoroutine = 12
	totalMessages := goroutines * perGoroutine

	var receivedMu sync.Mutex
	receivedCount := 0
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		_ = clientConn.SetReadDeadline(time.Now().Add(3 * time.Second))
		for receivedCount < totalMessages {
			_, _, readErr := clientConn.ReadMessage()
			if readErr != nil {
				return
			}
			receivedMu.Lock()
			receivedCount++
			receivedMu.Unlock()
		}
	}()

	var wg sync.WaitGroup
	ctx := t.Context()
	for workerID := range goroutines {
		wg.Go(func() {
			for seq := range perGoroutine {
				switch (workerID + seq) % 4 {
				case 0:
					BroadcastMessage(ctx, &WsInfo{
						Type:   "now_playing",
						Source: "Apple Music",
						Data:   WsTrackData{Title: "Song"},
					})
				case 1:
					BroadcastRecentPlaysUpdated(ctx)
				case 2:
					BroadcastInsightJobUpdate(ctx, &WsInsightJobData{ID: "job-1"})
				default:
					BroadcastTrackLyricsUpdate(ctx, &WsTrackLyricsUpdateData{
						Artist: "Artist",
						Track:  "Song",
						Status: "ready",
						Lyrics: "[00:01.00]Line",
						HasLRC: true,
					})
				}
			}
		})
	}
	wg.Wait()

	<-readDone
	receivedMu.Lock()
	defer receivedMu.Unlock()
	require.Equal(t, totalMessages, receivedCount)
}

func TestBroadcastEvictsSlowClientWithoutBlockingHealthyClient(t *testing.T) {
	resetWSClientsForTest(t)
	_, wsURL := startTestWSServer(t)

	healthyDialConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	require.NoError(t, err)
	defer healthyDialConn.Close()

	require.Eventually(t, func() bool {
		clientsMutex.RLock()
		defer clientsMutex.RUnlock()
		return len(clients) == 1
	}, time.Second, 5*time.Millisecond)

	// 另起一个仅升级不启动 writePump 的真实 WS 服务器端连接，模拟读端/写泵阻塞的慢客户端
	slowReady := make(chan *websocket.Conn, 1)
	slowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, upErr := UpgradeConnection(w, r)
		if upErr != nil {
			return
		}
		slowReady <- conn
	}))
	defer slowSrv.Close()
	slowURL := "ws" + strings.TrimPrefix(slowSrv.URL, "http")
	slowDialConn, _, err := websocket.DefaultDialer.Dial(slowURL, nil)
	require.NoError(t, err)
	defer slowDialConn.Close()

	slowServerConn := <-slowReady
	fullChan := make(chan []byte, 1)
	fullChan <- []byte(`{"type":"stale"}`)
	clientsMutex.Lock()
	clients[slowServerConn] = &wsClient{
		conn: slowServerConn,
		send: fullChan,
		done: make(chan struct{}),
	}
	clientsMutex.Unlock()

	start := time.Now()
	BroadcastMessage(t.Context(), &WsInfo{
		Type:   "now_playing",
		Source: "Audirvana",
		Data:   WsTrackData{Title: "Fast Track"},
	})
	elapsed := time.Since(start)
	require.Less(t, elapsed, 50*time.Millisecond)

	// 慢客户端应被自动剔除出连接池
	clientsMutex.RLock()
	_, slowStillExists := clients[slowServerConn]
	clientsMutex.RUnlock()
	require.False(t, slowStillExists)

	// 健康客户端不受慢客户端影响，正常收到消息
	_ = healthyDialConn.SetReadDeadline(time.Now().Add(time.Second))
	_, payload, readErr := healthyDialConn.ReadMessage()
	require.NoError(t, readErr)
	require.Contains(t, string(payload), "Fast Track")
}

func TestRemoveClientIdempotent(t *testing.T) {
	resetWSClientsForTest(t)
	_, wsURL := startTestWSServer(t)

	dialConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	require.NoError(t, err)
	defer dialConn.Close()

	require.Eventually(t, func() bool {
		clientsMutex.RLock()
		defer clientsMutex.RUnlock()
		return len(clients) == 1
	}, time.Second, 5*time.Millisecond)

	clientsMutex.RLock()
	var serverConn *websocket.Conn
	for c := range clients {
		serverConn = c
		break
	}
	clientsMutex.RUnlock()
	require.NotNil(t, serverConn)

	require.NotPanics(t, func() {
		RemoveClient(nil)
		RemoveClient(serverConn)
		RemoveClient(serverConn)
	})

	clientsMutex.RLock()
	remaining := len(clients)
	clientsMutex.RUnlock()
	require.Equal(t, 0, remaining)
}

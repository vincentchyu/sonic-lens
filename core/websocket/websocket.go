package websocket

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/core/telemetry"
)

const (
	wsWriteTimeout      = 5 * time.Second
	wsPingInterval      = 30 * time.Second
	wsClientSendBufSize = 64
)

type wsClient struct {
	conn      *websocket.Conn
	send      chan []byte
	done      chan struct{}
	closeOnce sync.Once
}

func (c *wsClient) close() {
	if c == nil {
		return
	}
	c.closeOnce.Do(func() {
		close(c.done)
		if c.conn != nil {
			_ = c.conn.Close()
		}
	})
}

func (c *wsClient) writePump(ctx context.Context) {
	ticker := time.NewTicker(wsPingInterval)
	defer ticker.Stop()
	defer RemoveClient(c.conn)

	for {
		select {
		case <-c.done:
			return
		case data := <-c.send:
			select {
			case <-c.done:
				return
			default:
			}
			_ = c.conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
			if err := c.conn.WriteMessage(websocket.TextMessage, data); err != nil {
				if log.Logger != nil {
					log.Warn(ctx, "WebSocket 写入文本消息失败，移除客户端", zap.Error(err))
				}
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				if log.Logger != nil {
					log.Debug(ctx, "WebSocket 发送心跳 Ping 失败，移除客户端", zap.Error(err))
				}
				return
			}
		}
	}
}

// WebSocket连接池
var (
	clients      = make(map[*websocket.Conn]*wsClient)
	clientsMutex = sync.RWMutex{}

	libraryUpdateBatch = newLibraryUpdateBatcher(2*time.Minute, broadcastLibraryUpdateNow)
)

// WebSocket升级器
var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // 允许所有来源
	},
}

// HandleWebSocketMessages  处理WebSocket消息
func HandleWebSocketMessages(conn *websocket.Conn) {
	defer func() {
		// 从连接池中移除连接
		RemoveClient(conn)
	}()

	for {
		// 读取消息
		_, _, err := conn.ReadMessage()
		if err != nil {
			// 连接已关闭
			break
		}
	}
}

type WsInfo struct {
	Type   string      `json:"type"`
	Source string      `json:"source"`
	Data   WsTrackData `json:"data"`
}

type WsLibraryUpdate struct {
	Type    string `json:"type"`
	Version int64  `json:"version"`
}

type WsRecentPlaysUpdated struct {
	Type string `json:"type"`
}

// WsTrackLyricsUpdate 描述曲目歌词异步抓取完成后的 WebSocket 推送包。
type WsTrackLyricsUpdate struct {
	Type string                  `json:"type"`
	Data WsTrackLyricsUpdateData `json:"data"`
}

// WsTrackLyricsUpdateData 描述曲目歌词异步状态更新负载。
type WsTrackLyricsUpdateData struct {
	Artist      string                        `json:"artist"`
	Album       string                        `json:"album"`
	Track       string                        `json:"track"`
	TrackNumber int8                          `json:"track_number"`
	DiscNumber  int8                          `json:"disc_number"`
	Status      common.TrackLyricsFetchStatus `json:"status"`
	Lyrics      string                        `json:"lyrics,omitempty"`
	HasLRC      bool                          `json:"has_lrc"`
	Source      string                        `json:"source,omitempty"`
	Error       string                        `json:"error,omitempty"`
}

type WsInsightJobUpdate struct {
	Type string           `json:"type"`
	Data WsInsightJobData `json:"data"`
}

type WsInsightJobData struct {
	ID                  string                    `json:"id"`
	AnalysisTargetType  common.AnalysisTargetType `json:"analysis_target_type"`
	Status              common.InsightJobPhase    `json:"status"`
	AlbumID             int64                     `json:"album_id"`
	Artist              string                    `json:"artist"`
	Album               string                    `json:"album"`
	Track               string                    `json:"track"`
	TrackNumber         int8                      `json:"track_number"`
	DiscNumber          int8                      `json:"disc_number"`
	Provider            string                    `json:"provider"`
	Model               string                    `json:"model"`
	ProviderDisplayName string                    `json:"provider_display_name"`
	ModelDisplayName    string                    `json:"model_display_name"`
	ClientPlatform      string                    `json:"client_platform"`
	ResultInsightID     *int64                    `json:"result_insight_id,omitempty"`
	ResultAvailable     bool                      `json:"result_available"`
	CurrentStepCode     common.InsightJobStepCode `json:"current_step_code,omitempty"`
	CurrentStep         string                    `json:"current_step,omitempty"`
	CurrentStepIndex    int                       `json:"current_step_index,omitempty"`
	TotalSteps          int                       `json:"total_steps,omitempty"`
	Progress            int                       `json:"progress"`
	Steps               []common.InsightJobStep   `json:"steps,omitempty"`
	ErrorMessage        string                    `json:"error_message"`
	StartedAt           string                    `json:"started_at,omitempty"`
	FinishedAt          string                    `json:"finished_at,omitempty"`
	UpdatedAt           string                    `json:"updated_at,omitempty"`
}

type libraryUpdateEvent struct {
	EntityType string
	EntityID   int64
	Operation  string
	Version    int64
}

type libraryUpdateBatcher struct {
	mu            sync.Mutex
	flushInterval time.Duration
	pending       map[string]libraryUpdateEvent
	timer         *time.Timer
	emit          func(ctx context.Context, version int64)
}

type WsTrackData struct {
	Title           string                    `json:"title"`
	Album           string                    `json:"album"`
	AlbumID         int64                     `json:"album_id,omitzero"`
	AlbumSubtitle   string                    `json:"album_subtitle"`
	Artist          string                    `json:"artist"`
	AppleMusic        bool                                 `json:"apple_music"`
	LastFM            bool                                 `json:"lastfm"`
	ListenBrainz      bool                                 `json:"listenbrainz"`
	AppleMusicState   common.TrackFavoriteState            `json:"apple_music_state"`
	LastFMState       common.TrackFavoriteState            `json:"lastfm_state"`
	ListenBrainzState common.TrackFavoriteState            `json:"listenbrainz_state"`
	ProviderFavorites map[string]common.TrackFavoriteState `json:"provider_favorites,omitempty"`
	FavoriteState     common.TrackFavoriteState            `json:"favorite_state"`
	Duration        int64                     `json:"duration"`     // 歌曲时长，单位秒
	Position        int64                     `json:"position"`     // 歌曲当前播放位置，单位秒
	PositionMs      int64                     `json:"position_ms"`  // 歌曲当前播放位置，单位毫秒
	SampleRate      int64                     `json:"sample_rate"`  // 采样率，单位 Hz
	TrackNumber     int8                      `json:"track_number"` // 曲目号
	DiscNumber      int8                      `json:"disc_number"`
	Genre           string                    `json:"genre"`
	CoverArtURL     string                    `json:"cover_art_url"` // 专辑封面访问地址
	CoverArtMime    string                    `json:"cover_art_mime"`

	Confidence        common.TrackMetadataConfidence `json:"confidence"`
	PlayerInfoHandler common.PlayerInfoHandler       `json:"-"`
}

// 向所有连接的客户端广播消息
func BroadcastMessage(ctx context.Context, message *WsInfo) {
	broadcastJSON(ctx, message)
}

// SendToClient 向指定 WebSocket 连接单播一条消息，用于新建连接时的状态首帧同步。
func SendToClient(ctx context.Context, conn *websocket.Conn, message any) {
	if conn == nil || message == nil {
		return
	}

	data, err := json.Marshal(message)
	if err != nil {
		if log.Logger != nil {
			log.Error(ctx, "WebSocket 序列化单播消息失败", zap.Error(err))
		}
		return
	}

	clientsMutex.RLock()
	client := clients[conn]
	clientsMutex.RUnlock()
	if client == nil {
		return
	}

	select {
	case <-client.done:
		return
	case client.send <- data:
	default:
		if log.Logger != nil {
			log.Warn(ctx, "WebSocket 单播发送缓冲已满，跳过首帧同步")
		}
	}
}

func BroadcastLibraryUpdate(ctx context.Context, entityType string, entityID int64, operation string, version int64) {
	libraryUpdateBatch.enqueue(
		ctx, libraryUpdateEvent{
			EntityType: entityType,
			EntityID:   entityID,
			Operation:  operation,
			Version:    version,
		},
	)
}

func BroadcastInsightJobUpdate(ctx context.Context, data *WsInsightJobData) {
	if data == nil {
		return
	}
	broadcastJSON(
		ctx, &WsInsightJobUpdate{
			Type: "insight_job_updated",
			Data: *data,
		},
	)
}

func BroadcastRecentPlaysUpdated(ctx context.Context) {
	broadcastJSON(
		ctx, &WsRecentPlaysUpdated{
			Type: "recent_plays_updated",
		},
	)
}

// BroadcastTrackLyricsUpdate 向所有在线客户端广播曲目歌词异步获取结果。
func BroadcastTrackLyricsUpdate(ctx context.Context, data *WsTrackLyricsUpdateData) {
	if data == nil {
		return
	}
	broadcastJSON(
		ctx, &WsTrackLyricsUpdate{
			Type: "track_lyrics_updated",
			Data: *data,
		},
	)
}

func broadcastLibraryUpdateNow(ctx context.Context, version int64) {
	broadcastJSON(
		ctx, &WsLibraryUpdate{
			Type:    "library_updated",
			Version: version,
		},
	)
}

func newLibraryUpdateBatcher(
	flushInterval time.Duration, emit func(ctx context.Context, version int64),
) *libraryUpdateBatcher {
	return &libraryUpdateBatcher{
		flushInterval: flushInterval,
		pending:       make(map[string]libraryUpdateEvent),
		emit:          emit,
	}
}

func (b *libraryUpdateBatcher) enqueue(ctx context.Context, event libraryUpdateEvent) {
	if b == nil || event.EntityID <= 0 || event.Version <= 0 {
		return
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	b.pending[b.pendingKey(event.EntityType, event.EntityID)] = event
	if b.timer != nil {
		return
	}

	b.timer = time.AfterFunc(
		b.flushInterval, func() {
			b.flush(context.Background())
		},
	)

	if log.Logger != nil {
		log.Info(
			ctx,
			"Schedule library update batch flush",
			zap.Duration("flush_interval", b.flushInterval),
			zap.Int("pending_count", len(b.pending)),
		)
	}
}

func (b *libraryUpdateBatcher) flush(ctx context.Context) {
	if b == nil {
		return
	}

	b.mu.Lock()
	if len(b.pending) == 0 {
		b.timer = nil
		b.mu.Unlock()
		return
	}

	maxVersion := int64(0)
	upsertCount := 0
	deleteCount := 0
	for _, event := range b.pending {
		if event.Version > maxVersion {
			maxVersion = event.Version
		}
		if event.Operation == "delete" {
			deleteCount++
		} else {
			upsertCount++
		}
	}

	pendingCount := len(b.pending)
	b.pending = make(map[string]libraryUpdateEvent)
	b.timer = nil
	b.mu.Unlock()

	if log.Logger != nil {
		log.Info(
			ctx,
			"Flush library update batch",
			zap.Int("pending_count", pendingCount),
			zap.Int("upsert_count", upsertCount),
			zap.Int("delete_count", deleteCount),
			zap.Int64("version", maxVersion),
		)
	}

	b.emit(ctx, maxVersion)
}

func (b *libraryUpdateBatcher) pendingKey(entityType string, entityID int64) string {
	return fmt.Sprintf("%s:%d", entityType, entityID)
}

func broadcastJSON(ctx context.Context, message any) {
	// 将消息在锁外序列化为JSON，避免持锁序列化
	data, err := json.Marshal(message)
	if err != nil {
		if log.Logger != nil {
			log.Error(ctx, "WebSocket 序列化广播消息失败", zap.Error(err))
		}
		return
	}

	var slowClients []*websocket.Conn

	clientsMutex.RLock()
	for conn, client := range clients {
		if client == nil {
			slowClients = append(slowClients, conn)
			continue
		}
		select {
		case <-client.done:
			slowClients = append(slowClients, conn)
		case client.send <- data:
		default:
			// 慢客户端或半开连接缓冲已满，记录后异步隔离剔除，绝不阻塞广播者与其他客户端
			slowClients = append(slowClients, conn)
		}
	}
	clientsMutex.RUnlock()

	if len(slowClients) > 0 {
		if log.Logger != nil {
			log.Warn(
				ctx,
				"检测到 WebSocket 慢客户端或已关闭连接，执行异步隔离剔除",
				zap.Int("evict_count", len(slowClients)),
			)
		}
		for _, conn := range slowClients {
			RemoveClient(conn)
		}
	}
}

// UpgradeConnection 升级HTTP连接到WebSocket连接
func UpgradeConnection(w http.ResponseWriter, r *http.Request) (*websocket.Conn, error) {
	return upgrader.Upgrade(w, r, nil)
}

// AddClient 添加客户端到连接池并启动专属写泵协程
func AddClient(conn *websocket.Conn) {
	if conn == nil {
		return
	}

	clientsMutex.Lock()
	if _, exists := clients[conn]; exists {
		clientsMutex.Unlock()
		return
	}
	client := &wsClient{
		conn: conn,
		send: make(chan []byte, wsClientSendBufSize),
		done: make(chan struct{}),
	}
	clients[conn] = client
	clientsMutex.Unlock()

	telemetry.GoOnlySafe(
		context.Background(), func(ctx context.Context) {
			client.writePump(ctx)
		},
	)
}

// RemoveClient 从连接池中移除客户端并幂等关闭底层连接与写泵
func RemoveClient(conn *websocket.Conn) {
	if conn == nil {
		return
	}

	clientsMutex.Lock()
	client, exists := clients[conn]
	if exists {
		delete(clients, conn)
	}
	clientsMutex.Unlock()

	if client != nil {
		client.close()
		return
	}
	_ = conn.Close()
}

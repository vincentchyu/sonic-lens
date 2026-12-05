# 特性清单：后端“正在播放” WebSocket 通知与业务副作用彻底解耦（第一阶段）

- **日期**：2026-11-22
- **状态**：第一阶段与第二阶段均已落地并完成全量 `-race` 验证

---

## 1. 问题背景

后端播放器检查器（`BasePlayerChecker`）此前在单 goroutine 3 秒轮询循环中串行执行：
- 广播前：对象存储封面检查/上传、`AppleScript` 收藏状态读取、Last.fm 收藏探测与双写；
- 广播后：Last.fm `track.updateNowPlaying`、达标后的 Last.fm `track.scrobble` 与 MySQL 落库归因；
- 同时 `core/websocket` 广播直接持 `RLock` 同步写 `conn.WriteMessage` 且未设 `WriteDeadline`，`core/objectstorage` 未显式设置 HTTP 超时。

当 Last.fm 或对象存储发生网络卡顿时，不仅延迟切歌首帧推送，还会锁死后续 3 秒进度轮询、暂停事件以及“先推 Last.fm 再写本地库”带来的重启丢记录风险。

---

## 2. 第一阶段核心变更

### 2.1 `BasePlayerChecker` 热路径与 4 条独立异步通道解耦
- 文件：[scrobbler_types.go](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/internal/scrobbler/scrobbler_types.go)、[scrobbler_player_checker.go](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/internal/scrobbler/scrobbler_player_checker.go)
- **纯本地秒级热路径**：`processPlayingTrack` 仅读取本地已缓存封面与收藏投影，第一时间更新 `currentPlayingCache`、`atomicPlaying` 并广播 `now_playing` WebSocket。
- **4 条互不阻塞的独立异步通道**：
  1. **通道 A（封面解析）**：`dispatchArtworkResolve` 采用按 `sessionSeq` 的单飞 + 跨切歌有界并发（上限 2）、失败 5s 冷却、S3 `CheckObjectExists(3s)`/`UploadBytesToObject(8s)` 超时自动降级本地 `artwork.DefaultStore`；
  2. **通道 B（收藏探测与同步）**：`dispatchFavoriteProbe` 将 Apple Music AppleScript `IsFavorite` 与 `ProbeAndSyncTrackFavorite(8s)` 迁出热路径，支持同曲单飞、跨曲超 10s 宽限期防死锁（上限 2 槽）；
  3. **通道 C（`UpdateNowPlaying`）**：容量 1 的 **Latest-Wins** 覆盖槽，快速连切自动合并丢弃过时中间曲目；
  4. **通道 D（达标 Scrobble 与落库）**：容量 64 的保序 FIFO 队列（极端满队列降级 `telemetry.GoSafeDetached` 绝不丢记录），停机时限时 5s 排空。
- **会话世代防陈旧与增量补推**：切歌或停止时递增 `sessionSeq`，异步封面/收藏回调完成时仅在 `sessionSeq`、活跃播放态和 `currentTrack` 一致时，只 patch 对应字段到最新 `latestWsInfo`（绝不覆写倒退播放进度）并补推一次 `now_playing`。

### 2.2 达标 Scrobble 兜底顺序反转（先落本地库、再推 Last.fm 回写）
- 文件：[playback.go](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/internal/logic/track/playback.go)、[service.go](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/internal/logic/track/service.go)
- `HandleTrackPlaybackThreshold` 调整为：
  1. 60 秒窗口防重；
  2. 先落本地 `track_play_records`（`scrobbled=false`，含 2 次瞬断退避重试）；
  3. 立即执行本地归因、流派计数、广播 `recent_plays_updated` 与封面/标题元数据补全；
  4. 最后推送 Last.fm，成功则通过 `model.BatchUpdateScrobbledStatus` 回写 `scrobbled=true`；失败静默保留 `scrobbled=false`，无缝进入现有 `unscrobbled` 补同步体系。

### 2.3 `core/websocket` Per-Client Write Pump 与慢客户端隔离
- 文件：[websocket.go](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/core/websocket/websocket.go)
- 为每个连接维护独立的 `wsClient`（`send chan []byte` 容量 64 + 专属 `writePump` 串行写协程 + 5s `SetWriteDeadline` + 30s `PingMessage` 保活），锁外 `json.Marshal`，`RLock` 非阻塞投递并在释放锁后自动剔除缓冲区满的慢/僵尸连接。

### 2.4 `core/objectstorage` HTTP 超时兜底与健康快照暴露
- 文件：[s3_provider.go](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/core/objectstorage/s3_provider.go)、[scrobbler_track_check_init.go](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/internal/scrobbler/scrobbler_track_check_init.go)、[server.go](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/api/server.go)
- S3 客户端注入显式超时（Dial 3s / TLS 3s / ResponseHeader 8s / Request 15s）及 `ensureBucket` 10s 超时；
- `/health` 接口扩展非破坏性字段 `scrobbler_async`，暴露各播放器 4 条异步通道的在途数、排队长度、连续/累计失败及最近错误摘要。

---

## 3. 第二阶段：自研可控超时 Last.fm v2.0 HTTP 客户端无感替换 `shkh/lastfm-go`
- 文件：[client.go](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/core/lastfm/client.go)、[lastfm.go](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/core/lastfm/lastfm.go)、[client_test.go](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/core/lastfm/client_test.go)
- **彻底解决旧库硬伤**：移除已停更的 `github.com/shkh/lastfm-go`（内部无超时 `&http.Client{}`、不支持 `context.Context` 取消、漏关闭 `res.Body`、5xx 状态码未检查），清理 `go.mod`/`go.sum`。
- **工程化能力增强**：
  1. **硬超时与连接复用**：接入 `telemetry.WrapHTTPClient`，配置 Dial 3s / TLS 3s / Header 5s / HTTP Client 10s / 读 5s / 写 8s 超时，全程透传 `ctx` 并严格 `defer resp.Body.Close()`；
  2. **结构化错误与智能重试**：`APIError` 兼容 `LastfmError[<code>]` 格式与 Error Code 6 负缓存；仅对幂等读与 Scrobble 遇到 8/11/16/29 或 HTTP 5xx 时退避重试 1 次，`UpdateNowPlaying` 绝不重试；
  3. **协议洁净与批量能力**：自动过滤零值可选参数、解析 `ignoredMessage` 打印告警日志，并原生支持单批最多 50 条的 `PushTrackScrobbles` 能力；
  4. **100% 无感兼容**：保留所有导出函数签名、Redis 缓存 Key（`cache:isFavorite:lastfm:%s:%s`）与 OTel `SpanKindClient` Span 命名。

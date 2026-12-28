# 2026-11-25 特性清单：歌词异步抓取单飞调度 + WebSocket 实时推送

## 1. 核心问题与解决目标
- **痛点**：`LrcAPIProvider` 等外部歌词源超时配置为 `20s`，而客户端 `/api/track-lyrics` 请求超时为 `15s`。首次播放未入库曲目时，前端往往先触发超时并展示「暂无歌词」，即便后端随后抓取入库，正在播放视图也已错过渲染窗口并停留在空状态。
- **目标**：全链路升级为“异步主链 + 查询对账”模式：数据库命中热路径秒返 `200 ready`，未命中则单飞投递后台任务并立刻返回 `202 pending`，抓取完成后通过 WebSocket `track_lyrics_updated` 实时推送给 Mac / iPad / iPhone / Web 端无缝渲染与同步高亮。

---

## 2. 后端改造清单
1. **统一状态枚举与 WS 协议**（`common/enum.go`、`core/websocket/websocket.go`）：
   - 新增 `TrackLyricsFetchStatus`（`ready` / `pending` / `not_found` / `failed`）。
   - 新增 `WsTrackLyricsUpdate` / `WsTrackLyricsUpdateData` 与 `BroadcastTrackLyricsUpdate`，推送事件名 `track_lyrics_updated`。
2. **修复 HTTP 缓存中间件非缓存态吞响应问题**（`api/cache_middleware.go`）：
   - 修复 `cacheResponseRecorder` 在 `shouldSkipCacheWrite(c)`、`!cacheable`（如 `202 Accepted`、`500`）或 `entry == nil` 时未将响应写出至 `originalWriter` 的隐患，新增 `flushRecordedResponse` 与 `markSkipRedisCacheWrite`。
   - 保证 `202 pending`、`not_found`、`failed` 与 `force=true` 永不写入 Redis 缓存，响应体 100% 透传。
3. **单飞异步抓取调度器**（`internal/logic/insight/lyrics_async.go`、`service.go`、`api/server.go`）：
   - 新增 `Service.GetLyricsAsync` 与 `lyricsFetchCoordinator`：按标准化 `(artist, album, track)` 实施 single-flight 去重、45s 后台抓取超时、`telemetry.GoSafeDetached` 异步执行、60s 失败/空结果负缓存及 `force=true` 穿透更新。
   - `/api/track-lyrics` 接入 `GetLyricsAsync`，命中 DB 返回 `200 ready`（沿用 Redis 5m 缓存），未命中立即返回 `202 pending`，异步完成后广播 `track_lyrics_updated`。

---

## 3. 客户端与 Web 端改造清单
1. **SoniclensCore**（`PlayerModels.swift`、`NowPlayingService.swift`、`AppStore.swift`、`NowPlayingPayloadStore.swift`）：
   - `TrackLyricsResponse` 向后兼容新增 `status: TrackLyricsStatus`；新增 `TrackLyricsUpdatePayload` 及曲目匹配方法 `matches(artist:album:track:)`。
   - `NowPlayingService` 解码 `track_lyrics_updated` 并经由 `AppStore` 写入 `NowPlayingPayloadStore` 预热缓存，同时广播 `.trackLyricsDidUpdate`。
   - `NowPlayingPayloadStore` 不再将 `.pending` 锁死为完整快照，新增 `pushedLyricsCache`（容量 64）供切歌/进入详情复用，并提供 `fetchLyricsOnly` 供兜底对账。
2. **三端 ViewModel 与视图**（`PlayerViewModel.swift`、`TrackDetailViewModel.swift`、`TrackDetailView.swift`、`PlayerView.swift`）：
   - `PlayerViewModel` 收到 `.pending` 时保持 `isLoadingLyrics = true`（正在播放面板继续展示「正在加载歌词…」），订阅 `.trackLyricsDidUpdate` 在后台解析 LRC 并立即调用 `applyPlaybackState` 高亮对齐当前播放行；同时内置 25s / 45s 兜底 GET 对账避免 WS 瞬断导致永久转圈。
   - `TrackDetailViewModel` 与 `TrackDetailView` 新增 `isLoadingLyrics` 加载提示态、WS 实时刷新与 `force=true` 重抓支持。
3. **Web 全屏歌词页**（`templates/pages/lyrics_live.html`）：
   - 识别 `status === "pending"` 时保持「正在加载歌词...」且不写入本地 `lyricsCache`，监听 WS `track_lyrics_updated` 实时渲染与高亮同步，并附带 25s 兜底重查。

---

## 4. 验证覆盖
- `api/cache_middleware_test.go`：覆盖非可缓存状态码透传与 `markSkipRedisCacheWrite` 跳过写入。
- `core/websocket/websocket_test.go`：并发广播覆盖 `BroadcastTrackLyricsUpdate`。
- `internal/logic/insight/lyrics_async_test.go`：内存 SQLite 验证 DB 命中、5 并发 single-flight 合并与 WS `ready` 广播、负缓存及 `force=true` 穿透。
- `soniclens-bridge/SoniclensBridgeMacTests/NowPlayingLyricsSnapshotTests.swift`：覆盖协议解码、曲目匹配、`NowPlayingPayloadStore` 推送预热与 `PlayerViewModel` 异步回填。

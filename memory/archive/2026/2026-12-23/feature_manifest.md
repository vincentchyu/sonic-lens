# Feature Manifest — 2026-12-23

## 特性概述
**ListenBrainz 接入、可插拔多端上报/收藏抽象中枢与 Outbox 熔断批量补推**

因 Last.fm 将 `track.love` / `track.unlove` / `track.getInfo` 等收藏接口限制为 Pro 付费用户，本次特性新增 ListenBrainz 官方 API 支持，建立统一的外部听歌平台调度中枢与可靠异步外发机制，实现 Last.fm / ListenBrainz 的无缝单切与双端并行。

## 关键提交
- `e131dd5` — `feat(scrobble): 接入 ListenBrainz、可插拔上报中枢与 Outbox 熔断补推`

## 核心变更清单
1. **ListenBrainz 轻量协议客户端 (`core/listenbrainz/`)**
   - `types.go` / `client.go` / `client_test.go`：与 `core/lastfm` 同构，支持 `validate-token`、`submit-listens`（`playing_now` 严格省略 `listened_at` 且 3s 超时 0 重试、`single`、`import` 按 100 条分片）、`recording-feedback`、`get-feedback-for-recordings` 与 `metadata/lookup/`（4s 超时 0 重试），内置 `X-RateLimit-Reset-In` 退避与 `telemetry.WrapHTTPClient` OTel 追踪。
2. **统一上报/收藏抽象与熔断调度中枢 (`core/scrobbleprovider/`)**
   - `provider.go` / `lastfm_adapter.go` / `listenbrainz_adapter.go` / `circuit_breaker.go` / `dispatcher.go`：
     - 支持 `nowPlayingTargets`、`scrobbleTargets`、`favoriteTargets` 独立配置与多端扇出；
     - 按 Provider 隔离熔断器（连续 3 次失败开启 3 分钟冷却，到期 `half_open` 单探针恢复）；
     - `ListenBrainzAdapter` 仅在 `Scrobble` 与 `SetFavorite` 中按需走 Redis 正(7d)/负(24h)缓存 + `metadata/lookup/` 兜底补齐 MBID，严禁在高频 `IsFavorite` 轮询中触发；
     - 连续降级探测按 `artist|album|track|reason` 去重，避免 `/health` `total_degraded` 噪声膨胀；
     - `Scrobble` / `ScrobbleBatch` 单端失败不阻断其他端，但存在任一失败即返回错误以便进入 Outbox 补推。
3. **通用异步外发表与批量补推 Worker**
   - `internal/model/scrobble_outbox.go`：按 `(provider, op_type, ref_id)` 复合唯一索引幂等记账，支持 `pending` / `done` / `dead` 与积压统计；
   - `internal/logic/track/outbox_worker.go`：每 60 秒扫描到期任务，支持指数退避（`1m -> 5m -> 15m -> 1h -> 6h` ±10% 抖动）、ListenBrainz `import` 批量聚合补推、收藏异步重试回写本地；
   - 修复熔断短路错误（`ErrCircuitOpen`）误触发退避重试的 Bug；
   - 将 `favoriteOutboxRefID` 掩码收紧为 `0x001fffffffffffff`（53 位 JS 安全正整数）。
4. **独立 + 通用收藏标识位与 MBID 自动补齐**
   - `internal/model/track.go`、`track_favorite_event.go`、`library_index.go`、`internal/sync/d1_sync.go`：新增 `is_listenbrainz_fav` 与通用 `SetTrackFavoriteBySource` / `TrackFavoriteEventSourceListenBrainz`；
   - `internal/logic/track/mbid_resolver.go`：自动从 `input.MusicBrainzID` / `track_album.mb_recording_id` / `track.music_brainz_id` 补齐 `recording_mbid`，从 `album_release_mb.mbid` 补齐 `release_mbid`；
   - `core/websocket/websocket.go`、`api/server.go`、`api/api.md`：透出 `listenbrainz`、`listenbrainz_state`、`provider_favorites`、`is_listenbrainz_fav`；`/health` 暴露 `scrobble_providers.*.circuit_state` 与 `scrobble_outbox`。

## 配置与生产 DDL
- 新增 `config.ListenBrainz`（`enabled` / `baseUrl` / `userToken` / `username` / `timeoutSeconds`）与 `config.ScrobbleProviders`（`scrobbleTargets` / `nowPlayingTargets` / `favoriteTargets`）。
- 生产 MySQL 需执行：
  - `ALTER TABLE track ADD COLUMN is_listenbrainz_fav TINYINT(1) DEFAULT 0 AFTER is_last_fm_fav;`
  - `CREATE TABLE IF NOT EXISTS scrobble_outbox (...)`（唯一索引 `uidx_so_provider_op_ref`，调度索引 `idx_so_status_retry`）。

## 验证记录
- `core/listenbrainz` 覆盖率 **87.6%**、`core/scrobbleprovider` 覆盖率 **79.0%**、`internal/logic/track` 覆盖率 **76.1%**。
- `go test -count=1 ./...` 与 `go build ./...` 全部通过。


---

## 补充特性：Admin Web 后台重构与 28 张 MySQL 库表全量数据治理控制台（SonicLens Data Console）

### 背景
随着 `soniclens-bridge` 三端客户端成熟，原 `/`、`/admin` 充斥悬浮播放/歌词窗、极光背景、海报分享与展示型大屏图表，且 28 张 MySQL 业务表中仅 `genre` 具备完整 CRUD，日常修数仍需直连数据库。

### 核心变更
1. **Model 层（`internal/model/`）**：
   - 新增 `admin_query.go`（28 表实时行数、异常待办计数、全库一致性体检、8 张 `*_stat` 白名单只读分页查询，兼容 MySQL 与 SQLite）；
   - 新增 `album_merge.go`、`track_merge.go`（事务级安全合并，支持 Dry-Run 预览，严禁物理 DELETE，源记录 `play_count = 0` 并迁移外键及写 `library_change_log`）；
   - 新增 `admin_catalog_dao.go`、`admin_playback_dao.go`、`admin_meta_content_dao.go`。
2. **Logic 层（`internal/logic/admin/`）**：
   - 新增 `service.go`、`overview_service.go`、`catalog_service.go`、`playback_service.go`、`metadata_service.go`、`content_service.go`、`governance_service.go`，统一白名单字段过滤、默认 `UnityFixAll + ConversionSimplifiedFx` 繁简归一及写后 Redis 缓存失效。
3. **API 层（`api/`）**：
   - 新增 `admin_{routes,overview,catalog,playback,metadata,content,governance}.go` 并统一注册至 `api/server.go`，移除原直调 `model.GetDB()` 的 reconcile status 闭包；同步更新 `api/api.md` 新增 2.10 全量接口文档。
4. **零构建前端（`templates/admin/` + `static/admin/`）**：
   - 重写为 Go 模板 + Native ES Modules（`app.js`、`css/console.css`、`core/*`、`components/*` 及 18 个 `pages/*.js` 覆盖全部 28 张表），保留顶栏极简「当前播放」状态条并支持一键穿透修数；删除旧 C 端模板与 15 个全局 JS/旧 `admin.css`。
5. **测试验证**：
   - 新增 `internal/model/admin_merge_and_query_test.go`、`api/admin_routes_test.go`（含 `TestAdminTemplateParseAndRender` 模板渲染断言、Tier 1 无 DELETE 路由断言、快照表白名单拦截断言）。

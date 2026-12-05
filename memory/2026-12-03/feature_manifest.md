# Feature Manifest: Cloudflare D1 每日写入限额根治与安全维护工具 (2026-12-03)

## 1. 背景与根因定位
2026-12-02 Cloudflare D1 免费版触发每日 `100,000 rows_written` 限额阻断，日志审计定位到 5 项叠加缺陷：
1. **水位查询吞错触发全量重推（P0）**：`internal/sync/d1_sync.go` 中 `getLastSyncTime` 在检查 `err != nil` 之前先判断 `lastSyncTimeStr == ""`，导致 D1 REST API 偶发 `unexpected EOF` / 网络抖动时把报错吞掉并返回 `(time.Time{}, nil)`，近 8 天已引发 4 次静默全量回退（12-02 10:43 一次性重推 10,745 条 `track_play_records`）。
2. **错误降级全量策略（P0）**：`SyncTracks` / `SyncPlayRecords` / `SyncGenres` / `SyncDashboardStats` 在水位查询失败时直接降级为 `full sync`（甚至触发 `resetDashboardStatTables` 全表 `DELETE`）。
3. **死索引 9× 写放大与 `INSERT OR REPLACE` 2× 放大（P0）**：`track_play_records` 建有 8 个二级索引（其中 7 个 Worker 完全未查询），`tracks` 建有 7 个二级索引且使用 `INSERT OR REPLACE`（冲突时先删后插）。
4. **缺少幂等主键导致流水翻倍（P0）**：`track_play_records` 同步未携带本地 `id` 且表无唯一键，10,745 条全量回放全部成为纯重复 `INSERT`。
5. **调度器启动即永久死亡与限额无长退避（P1）**：配额超限期间重启服务时 `NewD1Client` 引导写入报错即永久退出协程，且触发日限额后仍每小时重试。

---

## 2. 核心架构变更

### 2.1 增量同步水位与熔断防线 (`internal/sync/d1_sync.go`)
- **查询重试与先判错后判空**：新增 `queryRowStringWithRetry`，`getLastSyncTime` 严格先区分 `sql.ErrNoRows` 与查询异常，网络异常重试后仍失败直接返回 error，严禁返回零时间。
- **拒绝异常降级全量**：新增 `resolveSyncWatermark`，增量模式下查不到有效水位或查询报错直接中止本轮同步（返回 `ErrD1SyncWatermarkMissing` 或底层错误）。
- **单表增量熔断器**：新增 `checkIncrementalLimit` 与 `d1DefaultMaxIncrementalRowsPerTable = 2000`，增量同步拉取超过阈值立即熔断报错，不向 D1 发起任何写操作。
- **水位基准修正**：各同步任务在查询本地 DB 之前捕获 `syncStartedAt := time.Now()`，完成后用 `updateSyncMetadataAt` 推进至 `syncStartedAt`。

### 2.2 写入放大削减与幂等 Upsert (`internal/sync/d1_sync.go`, `cloudflare/d1_schema.sql`)
- **全量切换为 `ON CONFLICT(...) DO UPDATE SET ...`**：
  - `tracks` / `track_play_records` / `genres` 额外附带 `WHERE ... IS NOT ...` 守卫，重复数据实现 **0 写跳过**；
  - 7 张 Dashboard 统计表与 `sync_metadata` 全部切换为 `ON CONFLICT DO UPDATE`，消除先删后插双倍写放大；
  - `cleanupStaleDashboardStatRows` 仅清理本轮实际发生整批更新的表，避免空表被误清空。
- **`track_play_records` 引入本地主键 `id`**：字段数从 20 扩为 21，`ON CONFLICT(id) DO UPDATE` 实现 1:1 幂等同步。
- **批大小优化**：`d1MaxParamsPerStatement` 从 `31` 提升至 `84`（D1 上限 100），大幅减少 HTTP 往返。
- **死索引精简与零写启动**：
  - `tracks` 仅保留 `idx_tracks_play_count`、`idx_tracks_artist_track`（移除 5 个死索引）；
  - `track_play_records` 仅保留 `idx_play_records_play_time` 与局部索引 `idx_play_records_unscrobbled (WHERE scrobbled = 0)`（移除 7 个死索引）；
  - `seedSyncMetadataBootstrap` 与 `ensureIndexesIfMissing` 先通过聚合 SQL 查询已有状态，缺失才写，启动期实现 **0 写入**（使用 `GROUP_CONCAT` 聚合规避 `cfd1` 驱动空结果集 `result[0]` 越界 panic）。

### 2.3 调度器自愈与次日 UTC 0 点长退避 (`internal/sync/d1_scheduler.go`)
- `StartD1SyncScheduler` 直接启动后台同步循环，在循环内通过 `ensureD1Client` 懒初始化与自愈（加锁保护全局指针）。
- 新增 `isD1DailyLimitError` 与 `durationUntilNextD1Reset`：无论初始化还是同步期间触达 D1 日限额，直接长退避到次日 `00:05 UTC` 后自动恢复；非限额初始化失败按 `min(5m, syncInterval)` 退避重试。

### 2.4 安全维护 CLI 工具 (`internal/sync/d1_maintain.go`, `cmd/d1_maintain.go`, `internal/model/track_sync.go`, `main.go`)
- 将 `main.go` 中 `-c/--config` 升级为 `PersistentFlags()` 供全部子命令继承。
- 新增 `sonic-lens d1-maintain` 子命令（默认只读 `--dry-run`，通过 `NewD1ClientReadOnly` 保证 0 隐式 DDL 写入）：
  - 默认输出只读审计报告（死索引列表、D1/本地播放记录对比、去重与重建成本预估）；
  - `--prune-indexes --apply`：清理 `tracks` 与 `track_play_records` 冗余死索引；
  - `--dedup-play-records --apply`：前置清理死索引后分批删除重复流水；
  - `--rebuild-play-records --apply`（支持 `--after-id` 断点续传）：清理死索引、无索引重建导入后一次性补建核心索引，1:1 对齐本地主键 `id` 并更新水位。

---

## 3. 验证记录
- `internal/sync`、`cmd`、`internal/model` 与全仓 `go test -count=1 ./...` 全部通过（覆盖吞错不降级、增量熔断、真实 SQLite `ON CONFLICT DO UPDATE` 0 写跳过、死索引清理与分批去重等单测）。
- `go build ./...` 与 `go run . d1-maintain --help` 验证通过。

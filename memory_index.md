# 记忆索引

## 2026-12-26

- **聚合摘要**：修复 Apple Music 启停状态同步：客户端按消息类型处理 `stop`，不再因空收藏状态拒绝停止帧。
- **特性清单**：[feature_manifest.md](./memory/2026-12-26/feature_manifest.md)

## 2026-12-23

- **聚合摘要**：接入 ListenBrainz、可插拔多端上报/收藏抽象中枢（`core/scrobbleprovider`）与 `scrobble_outbox` 熔断批量补推链路：
    1. 新增 `core/listenbrainz/` 轻量客户端（`playing_now` 3s 快速失败、`single`/`import` 分片、`recording-feedback`、`metadata/lookup/`）；
    2. 新增 `core/scrobbleprovider/` 统一抽象、按端隔离熔断器与 `Dispatcher`，支持 Last.fm / ListenBrainz 单切或双端并行，全降级探测去重抑制噪声；
    3. 新增 `scrobble_outbox` 表与 60s 后台 Worker（指数退避、`import` 批量聚合补推、熔断短路不消耗重试、53 位安全 `favoriteOutboxRefID`）；
    4. `Track`/`TrackFavoriteEvent`/`LibraryIndex`/D1/WS/API 同步新增 `is_listenbrainz_fav`、`listenbrainz_state` 与通用 `provider_favorites`。
- **聚合摘要**：Admin Web 后台（SonicLens Data Console）零构建重构与 28 张 MySQL 库表全量数据治理闭环：
    1. 新增 `internal/model/admin_*.go`、`album_merge.go`、`track_merge.go`、`internal/logic/admin/*` 与 `api/admin_*.go`，统一收口 `/api/admin/*`（Tier 1 禁物理删 + Dry-Run 安全合并，Tier 4 白名单只读快照）；
    2. 重写 `templates/admin/` 与 `static/admin/` 为零构建 Go 模板 + Native ES Modules（18 个页面模块 100% 覆盖 28 张表），保留顶栏极简当前播放修数状态条，清除旧 C 端残留资产。
- **特性清单**：[feature_manifest.md](./memory/2026-12-23/feature_manifest.md)

## 2026-12-20

- **聚合摘要**：macOS Bridge 菜单栏展示本机后端 LaunchAgent 状态，支持启动、停止与手动刷新。
- **特性清单**：[feature_manifest.md](./memory/2026-12-20/feature_manifest.md)

## 2026-12-13

- **日期**: 2026-12-13
    - **聚合摘要**: SonicLens Bridge 个人声音志 UI 2.0 全端重塑与后端全维度 `7/30/90/365` 天统计闭环：
        1. 后端修复 `dashboard_stat` 窗口函数、`Album` 独立统计、`top_artist_stat`/`track_rank_stat` 90/365 天预计算及 `TrendDays >= 365` 下限兜底，为艺人/来源/流派接口开放可选 `?days=` 周期过滤；
        2. macOS 与 iPadOS 端落地「黑曜石/宣纸白 × 暖琥珀金」去框化双画布（`SONIC JOURNAL` 首页个人声音志 + `SONIC ARCHIVE` 音眸卷首专栏/全站档案/90 天生物钟/双视角创作者），并统一专辑/曲目详情与正在播放多版本音眸切换器 (`InsightWorkbenchHeaderBar`)；
        3. iPhone 端对齐极简编辑部视觉语言（全宽周期分段胶囊、横向大唱片画廊、28 格紧凑单行暖琥珀金脉冲条 `SonicJournalCompactPulseStrip`、右侧时间「近期足迹」、共享 `ImmersiveInsightVersionPanel` 与全局暖琥珀金 `TabView` 主色），并完成 `make ui-snapshots`、`ios-sim` 审图与 macOS/iOS/iPadOS 三端串行编译验收。
    - **特性清单**: [feature_manifest.md](./memory/2026-12-13/feature_manifest.md)

## 2026-12-07

- **日期**: 2026-12-07
    - **聚合摘要**: NeoDB 独立 Go SDK (`neodb-go@v0.1.0`) 抽离、专辑中文资料持久化与音眸上下文预审注入全链路落地：
        1. 新建零外部依赖 SDK `github.com/vincentchyu/neodb-go`（覆盖免 Token 公开查询/评论提纯与个人 Shelf 同步），并完成博客仓库 `vincentchyu.github.io` 迁移复用；
        2. SonicLens 新增 `core/neodb`、`album_neodb` 持久化表、`internal/logic/neodb`（双路消歧评分 + 自引用过滤）及 6 个 `/api/albums/:id/neodb*` 接口；
        3. 专辑音眸与 `POST /api/insight-jobs` 接入 `auto`/`custom`/`disabled` 三模式 NeoDB 上下文注入与 `metadata.external_context` 溯源，Web 后台新增「NeoDB 上下文」绑定与人工预审勾选面板。
    - **特性清单**: [feature_manifest.md](./memory/2026-12-07/feature_manifest.md)

## 2026-12-06

- **日期**: 2026-12-06
    - **聚合摘要**: 音眸异步任务多轮步骤进度全链路（后端 + Web + Apple 三端 + iPhone 灵动岛）落地：
        1. 后端在 `common`、`core/ai`、`internal/model/insight_job.go`、`core/websocket` 与 `internal/logic/insight` 实现结构化步骤事件上报、DB 持久化、单调防回退调度器 `insightJobProgressTracker` 与 `insight_job_updated` 实时推送；
        2. Web 前后台及 `api/api.md` 完成步骤进度解析、列表/详情渲染与实时同步；
        3. `SoniclensCore`、`SoniclensActivities` 与三端 SwiftUI 视图完成单调进度协调、灵动岛/锁屏进度条、正在播放页及曲目/专辑详情页统一进度卡片落地，并通过 `make ui-snapshots` 审图与 `make ios` / `make ipad` 串行编译验证。
    - **特性清单**: [feature_manifest.md](./memory/2026-12-06/feature_manifest.md)

## 2026-12-05

- **日期**: 2026-12-05
    - **聚合摘要**: 多监听源播放/暂停远程控制、全链路 `Paused` 状态与 macOS 空格快捷键落地：
        1. 后端在 `common` 抽象 `PlaybackControlProvider` 与 `PlaybackControlError`，为 Apple Music（防未运行冷拉起）、Audirvana（Studio/Origin 兼容）与 `media-control` 三源（Roon/网易云/Foobar2000，内置 `bundleIdentifier` 焦点守卫）打通控制通道；
        2. 彻底分离 `BasePlayerChecker` 的 `Paused` 与 `Stopped` 状态机（引入 `pausedPlayingCache`、`lastActiveSource`、慢轮询 `wakeCh` 即时唤醒与多源控制调度中枢 `ControlPlayback`），新增 `POST /api/player/control` 与 `/ws` 首帧同步；
        3. Web 端与 `SoniclensCore` 全面支持 `paused` 态冻结进度且免疫静默淘汰，macOS 端接入防误触空格快捷键并在底部播放条与全屏正在播放页新增播放/暂停控制按钮。
    - **特性清单**: [feature_manifest.md](./memory/2026-12-05/feature_manifest.md)

## 2026-12-03

- **日期**: 2026-12-03
    - **聚合摘要**: 彻底根治 Cloudflare D1 每日 `100,000 rows_written` 写入超限事故并落地安全维护 CLI：
        1. 修复 `getLastSyncTime` 吞错返回零时间及错误降级全量扫描的致命 Bug，新增 `resolveSyncWatermark` 强校验、查询退避重试与 `checkIncrementalLimit`（单表 2000 行）熔断器；
        2. 全量表改用 `INSERT ... ON CONFLICT(...) DO UPDATE`（附 `WHERE` 守卫实现 0 写跳过），为 `track_play_records` 引入本地 `id` 幂等主键，精简 12 个冗余死索引并引入局部索引 `idx_play_records_unscrobbled`，优化启动探测为 0 写入（规避 `cfd1` 空结果集 panic）；
        3. 加固 `d1_scheduler.go` 客户端自愈与日限额长退避（次日 `00:05 UTC` 自动恢复），并新增 `sonic-lens d1-maintain`（默认只读审计，支持清理死索引、分批去重与 1:1 主键重建）。
    - **特性清单**: [feature_manifest.md](./memory/2026-12-03/feature_manifest.md)

## 2026-11（已精简）

- **2026-11-30**: macOS「正在播放」流体剧场 (`NowPlayingStageLayout`) 宽屏伴读与静默隐退 · [feature_manifest.md](./memory/2026-11-30/feature_manifest.md)
- **2026-11-25**: 歌词异步单飞抓取、`202 Accepted` 透传、WS `track_lyrics_updated` 与 `sonic-applemusic-helper` 统一命名 · [feature_manifest.md](./memory/2026-11-25/feature_manifest.md)
- **2026-11-24**: Swift 原生常驻 Apple Music 事件驱动 Helper 与客户端判停/歌词超时治理 · [feature_manifest.md](./memory/2026-11-24/feature_manifest.md)
- **2026-11-22**: 播放 WS 热路径 4 通道异步解耦、Per-Client Write Pump 与自研 `core/lastfm` HTTP 客户端 · [feature_manifest.md](./memory/2026-11-22/feature_manifest.md)
- **2026-11-21**: macOS 主页滚动高 CPU/掉帧治理（`.behindWindow`、`PlaybackStore` 隔离、Nuke 下采样） · [home_scroll_performance_feature_manifest.md](./memory/2026-11-21/home_scroll_performance_feature_manifest.md)
- **2026-11-20**: Bridge 三层 UI 自检与快照/Simulator 验收流水线建设 + 趋势热力图坐标轴对齐 · [ui_verification_pipeline_feature_manifest.md](./memory/2026-11-20/ui_verification_pipeline_feature_manifest.md)
- **2026-11-16**: iOS 户外 Apple Music 离线捕获与 `POST /api/scrobbler/mobile/batch` 握手补录 · [ios_offline_apple_music_scrobble_sync_manifest.md](memory/2026-11-16/ios_offline_apple_music_scrobble_sync_manifest.md)

## 2026-08（已精简）

- **2026-08-30**: macOS 全局双栈导航与快捷键矩阵（`NavigationCoordinator`）[清单](memory/2026-08-30/macos_navigation_coordinator_and_shortcuts_manifest.md)；专辑封面多版本隔离与艺术家存储空间解耦 [清单](memory/2026-08-30/album_multiversion_artwork_and_artist_storage_isolation_manifest.md)
- **2026-08-15**: 曲目详情流水快照独立承载与轻量索引边界收敛 · [清单](memory/2026-08-15/client_logging_and_recent_play_detail_manifest.md)
- **2026-08-14**: `album_subtitle`/`release_type` 闭环、热门流派 Top 50、URL 防穿透与零外部依赖单测体系 · [聚合清单](memory/2026-08-14/daily_aggregation_manifest.md)
- **2026-08-13**: 播放事实源归一 (`track_play_records`)、4 层流水修补引擎、`*_stat` 复合主键与 60s 防重 · [聚合清单](memory/2026-08-13/daily_aggregation_manifest.md)
- **2026-08-12**: macOS 侧边栏折叠 Quick Switcher 与 `⌥1~⌥6` 导航 · [清单](memory/2026-08-12/collapsed_sidebar_quick_switcher_navigation_manifest.md)
- **2026-08-10**: ShareKit macOS 16:9 Bento Grid 双栏流式分页海报与专辑分享 · [清单](memory/2026-08-10/sharekit_mac_bento_grid_export_manifest.md)
- **2026-08-09**: macOS 正在播放主副卡槽栈式交互重构与阴影裁剪修复 · [清单](memory/2026-08-09/mac_now_playing_stack_layout_manifest.md)
- **2026-08-08**: AI 模型多步切分流式分析与 `job_id` 全链路追踪 · [清单](memory/2026-08-08/ai_multi_step_analysis_manifest.md)
- **2026-08-07**: 发行格式后缀（`- EP/Single/LP`）清洗 [清单](memory/2026-08-07/album_release_type_suffix_cleanup_manifest.md)；正式专辑与待归因工单 MB 预审草稿闭环 [清单](memory/2026-08-07/unified_album_mb_maintenance_and_draft_closure_manifest.md)

## 2026H1 & 2025（历史基线）

- **2026H1**: 视觉重构、专辑副标题五元组身份、待归因工作台与 OTLP 可观测性基础演进 · [2026H1 基础能力演进摘要](memory/archive/2026_h1/2026_h1_foundation_summary.md)
- **2025**: 播放数据主干、Track 模型统一、多播放源接入与基础设施治理 · [2025 基础能力演进摘要](memory/2025-12-31/2025_foundation_summary.md)

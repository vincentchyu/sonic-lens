# 记忆索引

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

## 2026-11-30

- **日期**: 2026-11-30
    - **聚合摘要**: macOS「正在播放」全屏与宽屏自适应流体剧场（Fluid Stage）重构落地：
        1. 新增纯值布局引擎 `NowPlayingStageLayout`（`compactDual` / `wideTheaterDual` / `wideTheaterTriple` / `wideInsightFocus`），打破 `1240pt` 宽度锁死并按阅读舒适宽度与分辨率弹性缩放；
        2. 统一视觉语言为纯净画框封面 + 单行元数据细条 `NowPlayingMetadataStrip` + 左舞台垂直光学居中与高频隔离内嵌进度条 `NowPlayingStageLiveProgressBar`，移除“沉浸模式”占位文案；
        3. 宽屏有音眸自动展开右侧伴读栏 `MacNowPlayingTheaterInsightColumn`（`Cmd + I` 自由开合、`.theaterCompanion` 专属排版），无歌词自动聚焦宽幅音眸，窄窗音眸态辅助歌词顶部保留迷你封面曲目头；原生全屏独享 `QuietChromeActivityObserver` 3.5s 静默隐退，保持 iPadOS / iOS 零回归。
    - **特性清单**: [feature_manifest.md](./memory/2026-11-30/feature_manifest.md)

## 2026-11-25

- **日期**: 2026-11-25
    - **聚合摘要**: 歌词加载全面升级为“异步单飞抓取 + WebSocket `track_lyrics_updated` 实时推送 + 兜底 GET 对账”全链路闭环：
        1. 后端新增 `TrackLyricsFetchStatus`、`core/websocket.BroadcastTrackLyricsUpdate` 与 `insight.GetLyricsAsync` 单飞调度器（45s 超时、60s 负缓存、`force=true` 穿透），并修复 `api/cache_middleware.go` 非可缓存状态码（如 `202 Accepted`）透传写出；
        2. 客户端 `SoniclensCore`、`PlayerViewModel`、`TrackDetailViewModel` 与 Web `lyrics_live.html` 全面消费 `pending` 态与 `track_lyrics_updated` 实时回填渲染，消除首次抓取超时卡死“暂无歌词”问题；
        3. `applemusic-helper` 全仓统一更名为 `sonic-applemusic-helper`。
    - **特性清单**: [feature_manifest.md](./memory/2026-11-25/feature_manifest.md)

## 2026-11-24

- **日期**: 2026-11-24
    - **聚合摘要**: Apple Music 采集架构升级为 Swift 原生常驻事件驱动 Helper（`NSDistributedNotificationCenter` + `ScriptingBridge` + NDJSON）与客户端播放态/歌词超时治理闭环：
        1. 新增 `tools/sonic-applemusic-helper/main.swift` 常驻 Helper 与 `core/applemusic/helper_client.go` 托管客户端，实现切歌/起播/暂停毫秒级推送、原生强类型 JSON/ISO8601 输出、45s 看门狗、指数退避重启及无感降级至超时可控的轻量 AppleScript 采集（补全 `kind` 字段），并在 `/health` 暴露 `collector` 状态；
        2. 修复客户端在拉歌词较慢或轮询抖动时的误判暂停与卡底色问题：放宽 `NowPlaying` 判停阈值（12s/25s）、隔离 `/api/track-lyrics`（15s 超时）与 `/api/track-insight`、修复 `.pausedStale` 恢复重锚、区分“正在加载歌词…”状态并三端并发提取封面氛围色。
    - **特性清单**: [feature_manifest.md](./memory/2026-11-24/feature_manifest.md)

## 2026-11-22

- **日期**: 2026-11-22
    - **聚合摘要**: 后端“正在播放” WebSocket 通知与业务副作用彻底解耦（第一、二阶段完整闭环）：`BasePlayerChecker` 热路径纯本地直推 + 4 条独立异步通道（封面/收藏/UpdateNowPlaying/Scrobble）+ `sessionSeq` 防陈旧补推；`HandleTrackPlaybackThreshold` 先落本地 `track_play_records` 再推 Last.fm 回写；`core/websocket` 升级 Per-Client Write Pump 与慢连接剔除；`core/objectstorage` 注入 HTTP 超时；`core/lastfm` 自研可控超时 HTTP 客户端无感替换 `shkh/lastfm-go`（支持 `ctx` 取消、连接复用、结构化错误与重试、批量 Scrobble 与 OTel 链路）；`/health` 暴露 `scrobbler_async` 健康快照。
    - **特性清单**: [feature_manifest.md](./memory/2026-11-22/feature_manifest.md)

## 2026-11-21

- **日期**: 2026-11-21
    - **聚合摘要**: macOS 主页滚动高 CPU / 掉帧治理：底部播放条毛玻璃改 `.behindWindow`、`GlassPanel` 按需裁剪、主页 `LazyVStack` 拆平与静态网格、热力图 5 色阶合并绘制与滚动期 Hover 门控、顶层隔离 `PlaybackStore`、封面 Nuke 下采样。
    - **特性清单**: [home_scroll_performance_feature_manifest.md](./memory/2026-11-21/home_scroll_performance_feature_manifest.md)

## 2026-11-20

- **日期**: 2026-11-20
    - **聚合摘要**: 构建 `soniclens-bridge` 三层 UI 自检与可视化验收闭环（`UIAccessibilityID`、`UIVerificationSupport` Mock 启动路由、macOS 离屏快照 + 几何断言、iOS Simulator Mock 截图脚本 `verify_ui.sh`、XCUITest、`XcodeBuildMCP` 及 `.agents/skills/soniclens-ui-verify/SKILL.md`），同步完成聆听趋势热力图 X/Y 轴对齐、后端趋势日期窗口半开区间修复、桌面端悬停 Tooltip 与侧边栏收折动画性能优化。
    - **特性清单**: [ui_verification_pipeline_feature_manifest.md](./memory/2026-11-20/ui_verification_pipeline_feature_manifest.md)

## 2026-11-16

- **日期**: 2026-11-16
    - **聚合摘要**: iOS 端户外/旅行 Apple Music 听歌离线捕获与握手批量补录闭环落地，并顺带修复历史跨平台导航编译回归。核心包括：
        1. iOS 端构建 MediaPlayer 双引擎采集（`MPMediaLibrary` 静默基线 + 差量对账、`MPMusicPlayerController.systemMusicPlayer` 实时播放阈值入队）与独立持久化队列 `MobileScrobbleStore`；
        2. 接入 `AppStore` 连接握手与前台健康检查自动触发同步，并在连接页与 iOS/iPadOS 首页提供轻量化授权引导、待同步数量胶囊与一键扫描同步卡片；
        3. 后端在 `internal/logic/track` 抽离统一的 Apple Music 清洗与 `BuildAppleMusicPlaybackEventInput` / `IngestAppleMusicPlaybackBatch` 调度逻辑，供桌面 `scrobbler` 与新路由 `POST /api/scrobbler/mobile/batch` 全链路复用（含 60s 时间窗防重、Last.fm 历史时间戳补推与 WS 广播）；
        4. 修复 `SidebarDestination` / `NavigationCoordinator` 在 `AlbumGridView`、`LibraryView` 的跨平台 `#if os(macOS)` 隔离与 iOS 详情跳转，实现三端（Phone/Pad/Mac）全绿编译通过。
    - **聚合链接**: [iOS 端户外/旅行 Apple Music 听歌离线捕获与握手补录特性清单](memory/2026-11-16/ios_offline_apple_music_scrobble_sync_manifest.md)

## 2026-08-30

- **日期**: 2026-08-30
    - **聚合摘要**: 【当日演进二】macOS 客户端全局多级双栈历史导航体系、原生快捷键矩阵（`Cmd + [` / `Cmd + ]` / `Cmd + J` /
      `Ctrl + 1...6`）与声明式无侵入拦截架构落地。核心包括：
        1. 构建 `NavigationCoordinator` 双栈快照模型（`backHistory` / `forwardHistory`），将侧边栏 Tab 切换与页面下钻统一串入全局时间线；
        2. 实现“声明式值路由 (`NavigationLink(value:)`) + 根栈自动捕获 + Binding 代理拦截”，子视图 0 侵入，彻底告别命令式手动埋点；
        3. 绑定标准快捷键：`Cmd + [`（后退）、`Cmd + ]`（前进）、`Cmd + J`（正在播放大画布开关/退出）；
        4. 细节打磨：正在播放与详情页全面支持触控板三指拖移划选复制，曲目列表行支持 macOS 原生右键上下文菜单一键拷贝曲目与歌手。
    -
    **聚合链接**: [macOS 全局多级双栈历史导航与原生快捷键体系特性清单](memory/2026-08-30/macos_navigation_coordinator_and_shortcuts_manifest.md)
- **日期**: 2026-08-30
    - **聚合摘要**: 【当日演进一】全站专辑封面多版本物理隔离、艺术家存储空间解耦、待归因版本 Tag 徽章化与全链路精准解析闭环。核心包括：
        1. 升级 `BuildAlbumArtworkSeed` 为三元组（`Artist, Album, AlbumSubtitle`），实现同名多版本专辑（如原版 vs 1996 重制版
           vs 40 周年版）封面物理隔离与向后完全兼容；
        2. 规范对象存储与缓存域隔离（`artwork/albums/...` vs `artwork/artists/...`），解耦艺术家头像与专辑封面；
        3. `/api/artwork/resolve` 接口支持 `albumSubtitle` 参数并在 Web 待归因、曲库卡片透传；
        4. 待归因列表全面渲染版本 Tag 徽章，并修复历史副标题遗漏脏数据。
    -
    **聚合链接**: [专辑封面多版本隔离与艺术家存储空间解耦特性清单](memory/2026-08-30/album_multiversion_artwork_and_artist_storage_isolation_manifest.md)

## 2026-08-15

- **日期**: 2026-08-15
    - **聚合摘要**: 【当日聚合】客户端曲目详情流派/播放数解耦、流水快照独立承载、轻量索引保持精炼与客户端日志/沙盒调试文档化。聚合了 4 项核心演进与治理：
        1. 补齐 `RecentPlayRecord` 流水字段解析与 `bridgeTrack`，实现未入库试听曲目进入详情时流派/时长/曲序 100% 完整展示；
        2. 彻底移除曲目详情页盲目请求 `GET /api/track` 导致的解码报错，引入本地 SQLite 毫秒级匹配并保底 1 次播放事实，消除 `播放次数 0`；
        3. 回退索引表及同步协议中的 `genre` 列，坚守 `track_index` 极简轻量边界，并将 UI 流派统一收口至顶部 Header 胶囊；
        4. 在客户端指南中补充 Apple `os.Logger` 统一日志系统、`log stream` 命令语法、`Console.app` 过滤及 macOS 沙盒 SQLite 路径文档。
    - **聚合链接**: [客户端曲目详情流派/播放数解耦、流水快照承载与客户端日志调试文档特性清单](memory/2026-08-15/client_logging_and_recent_play_detail_manifest.md)

## 2026-08-14

- **日期**: 2026-08-14
    - **聚合摘要**: 【当日聚合】待归因全链路版本说明/发行格式闭环、热门流派 Top 50 端到端扩容、网络/存储防穿透治理与单元测试工程化建设。聚合了 4 项核心演进与治理：
        1. 彻底打通 DTO/物料解析/模态交互/事务落库的全链路 `album_subtitle` 与 `release_type` 闭环并补齐原子播放量累加与对账；
        2. 实现热门流派预聚合保底 50、DAO 自适应降级与补齐、API 默认 limit=50 与 Bridge 客户端圆环图鲜明聚焦/50 项详情列表滚动的端到端打通；
        3. 根治客户端 URL 二次转义（`%2520`）、服务端未防御解码直接拼入 SQL 与本地 SQLite `genre` 漏存缺陷，实现防御性反转义与真实 HTTP 路由单测覆盖；
        4. 隔离宿主进程与公网依赖至 `//go:build integration` 标签，封装 `internal/testutil` 内存测试库（SQLite 内存库 + sqlmock）并沉淀专属单测 Skill，实现全项目默认 `go test -count=1 ./...` 100% 独立秒级通过。
    - **聚合链接**: [2026-08-14 每日架构演进与特性聚合清单](memory/2026-08-14/daily_aggregation_manifest.md)
        - [Web 后台流派全生命周期管理 (CRUD) 与缓存归因调试器特性清单](memory/2026-08-14/admin_genre_management_and_resolver_manifest.md)
        - [冗余 CMD 工具、无效补数据定时器、遗留配置与历史迁移代码清理特性清单](memory/2026-08-14/legacy_cmd_and_schedulers_cleanup_manifest.md)
        - [流派权威源收口至 GenreCache 与防污染重构特性清单](memory/2026-08-14/genre_cache_authority_refactor_manifest.md)
        - [热门流派关联专辑 0 匹配与 URL 编码穿透/SQLite 字段缺失修复特性清单](memory/2026-08-14/genre_url_escaping_and_sqlite_index_fix_manifest.md)
        - [待归因专辑与全链路 album_subtitle & release_type 闭环修复特性清单](memory/2026-08-14/pending_album_subtitle_release_type_closure_manifest.md)
        - [热门流派 Top 50 扩容与端到端闭环特性清单](memory/2026-08-14/top_genres_50_limit_closure_manifest.md)
        - [单元测试零外部依赖改造与项目单测专属 Skill 建设特性清单](memory/2026-08-14/unit_test_isolation_and_skill_manifest.md)

## 2026-08-13

- **日期**: 2026-08-13
    - **聚合摘要**: 【当日聚合】播放事实源归一 (SST)、统计与流派全链路闭环对账、数据自愈修补引擎与高并发/表结构稳定性治理。聚合了 6 项核心演进与治理：
        1. 确定 `track_play_records` 为全局唯一播放事实源，落地 `album.play_count` 物理列与 SQL 下推排序，并在 Web 后台暴露可视化对账卡片；
        2. 构建 4 层历史听歌流水自动修补引擎（`replay-track-play-records --repair --reconcile`），成功修补 7203 条残缺记录并精确复原全表专辑物理播放量；
        3. 补全流水归因与修补引擎中的 `release_type` 实体双向回填，历史 53 条残缺流水纠偏归零；
        4. 落地流派多标签解包、主体提取与精准词界 SQL 匹配器，实现热门流派统计与专辑检索 100% 精准对齐及 Bridge 查看全部流派导航；
        5. 彻底移除 8 个 `*_stat` 统计快照表的自增 `id` 并重构为自然复合主键，消除自增 ID 飙升（22971+）与写放大开销；
        6. 实施客户端入口即时锁定与服务端 60s 内窗防重拦截的双层防护，根除 Scrobbler 并发重复上报缺陷。
    - **聚合链接**: [2026-08-13 每日架构演进与特性聚合清单](memory/2026-08-13/daily_aggregation_manifest.md)
    - **细分清单**:
        - [播放统计闭环统一重构与 Web 可视化对账特性清单](memory/2026-08-13/playback_statistics_unified_reconcile_manifest.md)
        - [听歌流水历史残缺数据自动修补与全表播放量纠偏特性清单](memory/2026-08-13/track_play_records_repair_and_reconcile_manifest.md)
        - [听歌流水 release_type 字段丢失与修补归因对账特性清单](memory/2026-08-13/track_play_records_release_type_backfill_manifest.md)
        - [Top热门流派与流派专辑播放统计闭环对账重构特性清单](memory/2026-08-13/top_genre_stat_alignment_manifest.md)
        - [*_stat 统计表移除自增 ID 与复合主键重构清单](memory/2026-08-13/top_stat_tables_composite_pk_refactor_manifest.md)
        - [播放完成并发重复上报与双层防重拦截特性清单](memory/2026-08-13/concurrency_scrobble_duplication_prevention_manifest.md)

## 2026-08-12

- **日期**: 2026-08-12
    - **特性摘要**: 实现 macOS 侧边栏折叠状态下的顶部标题 Quick Switcher Menu 与 Option (`⌥1`~`⌥6`) 系统快捷键导航，解决侧边栏收起后模块切换阻尼大问题，保持大屏沉浸体验的同时实现一击与键盘秒级切页。
    - **链接**: [macOS 侧边栏折叠状态 Quick Switcher 导航与 ⌥1~⌥6 快捷键特性清单](memory/2026-08-12/collapsed_sidebar_quick_switcher_navigation_manifest.md)

## 2026-08-10

- **日期**: 2026-08-10
    - **特性摘要**: ShareKit 引擎全面覆盖 macOS 大屏 16:9 画幅与 Bento Grid 双栏流式分页 (Dual-Column)，解决切片窄框偏小与溢出截断问题；实现多页海报剪贴板批量写入、多图自动编号导出与横向画廊式滚动预览；完成 `AlbumDetailView` 专辑海报分享全覆盖，支持无音眸时优雅降级卡片提示；清理历史 `SnapshotExport.swift` 快照代码，并保持 iOS iPhone 端的长图导出与系统分享逻辑 100% 独立与验证通过。
    - **链接**: [ShareKit macOS 大屏 Bento Grid 双栏分页海报与专辑分享全覆盖特性清单](memory/2026-08-10/sharekit_mac_bento_grid_export_manifest.md)

## 2026-08-09

- **日期**: 2026-08-09
    - **特性摘要**: macOS 正在播放沉浸界面重构为主副卡槽栈式平滑平移动效 (`Secondary & Primary Stack Layout`)，音眸模式下左侧副屏保留 LRC 实时歌词同步，完美辅助外语歌曲对标赏析与翻译；同时移除外层硬 `clipped()`，解决封面 32px 弥散阴影在 380px 边界被裁切产生黑色折线的问题。
    - **链接**: [macOS 正在播放主副卡槽栈式交互重构与阴影裁剪修复特性清单](memory/2026-08-09/mac_now_playing_stack_layout_manifest.md)

## 2026-08-08

- **日期**: 2026-08-08
    - **特性摘要**: AI 模型多步切分流式分析（Multi-Step Analysis）与 JobID 全链路追踪，实现了 Translation (Step 1)、Appreciate (Step 2)、Deep Summary (Step 3) 的无状态多步编排与精简 Prompt 控制；引入单步退避重试 (`executeStepWithRetry`) 与保留早期已成功结果的优雅降级策略；落地纯音乐/无歌词曲目的 Step 1 & Step 2 双步骤智能跳过；引入 `llm_call_logs.job_id` 自动打标、跨协程 Context 传导、控制台按 JobID 聚合重排及步骤徽章与文本对比度修复。
    - **链接**: [AI 模型多步切分流式分析与 JobID 全链路追踪特性清单](memory/2026-08-08/ai_multi_step_analysis_manifest.md)

## 2026-08-07

- **日期**: 2026-08-07
    - **特性摘要**: 专辑发行格式后缀（- EP/Single/LP）在 scrobbler 上报、DAO 自动规一、MusicBrainz 统一两阶段搜索与待归因工作台中全面适配，完成一键 CLI 历史清洗及锁定绕过曲目合并闭环
    - **链接**: [专辑发行格式后缀（- EP/Single/LP）适配与清洗特性清单](memory/2026-08-07/album_release_type_suffix_cleanup_manifest.md)

- **日期**: 2026-08-07
    - **特性摘要**: 正式专辑与待归因工单实现 100% 公共预审、草稿微调与落库闭环，修复 `track_album.mb_recording_id` 遗漏与前端 POST 缺少 `Content-Type` 头/入口拦截，重构待归因模态框布局并将手动创建表单默认折叠
    - **链接**: [正式专辑与待归因工单 MB 精选维护、草稿闭环及 UI 布局重构特性清单](memory/2026-08-07/unified_album_mb_maintenance_and_draft_closure_manifest.md)

## 2026H1

- **日期**: 2026H1
    - **特性摘要**: 汇总 2026 年上半年基础能力演进，提炼视觉重构、专辑副标题与五元组身份、待归因工作台与草稿闭环、音眸 AI 异步反馈、Bridge 正在播放与 OTLP 可观测性治理等沉淀
    - **链接**: [2026H1 基础能力演进摘要](memory/archive/2026_h1/2026_h1_foundation_summary.md)

## 2025

- **日期**: 2025-12-31
    - **特性摘要**: 汇总 2025 年的基础能力演进，提炼播放数据主干、Track 模型统一、多播放源接入、收藏同步、分析展示、基础设施治理与已过时约束
    - **链接**: [2025 基础能力演进摘要](memory/2025-12-31/2025_foundation_summary.md)

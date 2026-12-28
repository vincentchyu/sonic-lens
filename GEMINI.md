# ⚡ SonicLens Quick Memory

SonicLens 核心架构蓝图、领域规则、开发规范与防坑记忆。AI Agent 在进行代码变更前必须阅读并遵循。

---

## 0. 长期记忆与抽象母规则

### 0.1 记忆管理协议 (Memory Protocol)
- **历史索引**：[memory_index.md](./memory_index.md) 是全站开发的特性历史索引。
- **目录结构**：日常新增清单落在 `memory/YYYY-MM-DD/`；年关整合时按年归档至 `memory/archive/<年份>/`，并在 `memory/` 根生成年度摘要（如 `memory/archive/2026/2026_foundation_summary.md`）。日常推理优先读年度摘要，按需下钻归档档案。
- **需求树索引**：[memory/REQUIREMENT_INDEX.md](./memory/REQUIREMENT_INDEX.md) 按需求域（播放事实源 SST / 外部平台同步 / 元数据身份 / 数据治理 / 音眸 AI / 客户端体验 / 架构基建 / 周边产出）组织全站特性清单的关联字典。理解某条需求的演变脉络（起点 → 演进 → 现状）时，先查该索引定位需求域与关联清单，再下钻原始档案；新增重大特性清单后应同步把链接挂到对应需求域下。
- **更新守则**：重大特性开发、架构重构或核心逻辑修复后，必须执行：
  1. 在 `memory/YYYY-MM-DD/` 下创建详细的 `feature_manifest.md` 特性清单；
  2. 将清单挂载到 `memory_index.md` 顶部；
  3. 同步更新本 `GEMINI.md` 核心业务契约。
- **公众号文章生成规约**：详见 [wechat_article_generation_constraint.md](./output/wechat_article_generation_constraint.md)。

### 0.2 四大约束母规则
1. **结构化事实优先**：专辑/曲目身份、版本说明 (`name_subtitle`)、发行格式 (`release_type`) 等统一消费结构化字段，严禁从标题字符串或页面状态二次猜测。
2. **高频状态专仓化**：高频播放态、收藏态收口至独立 Store/Projection/Coordinator，禁止在全局 `AppStore` 或密集列表中直接广播与订阅高频变化。
3. **异步主链 + 查询对账**：WebSocket/推送/异步任务为主通道，GET 查询为恢复和对账通道；禁止退回单次长阻塞请求。
4. **生成物目录化**：文章、分享物料等落入独立目录，根目录仅保留入口与约束。

---

## 1. 项目架构蓝图与模块索引

### 1.1 核心模块职责
- **`main.go` / `cmd/`**: 应用总入口与独立 CLI 工具。新增 CLI 必须通过 `cmd.RegisterCommands(rootCmd)` 统一挂载，严禁在 `cmd/` 中写裸 SQL。
- **`internal/model/`**: **唯一数据访问层 (DAO)**。所有 GORM CRUD、事务包装（`model.InTx`）必须收口于此。
- **`internal/logic/`**: 核心业务编排层。仅通过 DAO 访问数据库，严禁直接散落 GORM 查询。
- **`internal/scrobbler/` & `internal/sync/`**: 播放器状态接入与 D1/后台数据增量同步。
- **`api/`**: Gin 接口层、参数校验、中间件（Redis 缓存/负缓存）与 WebSocket 广播。修改/新增路由必须同步维护 `api/api.md`。
- **`core/`**: 底座基础设施（`telemetry` OTel/SigNoz、`ai` 平台抽象、`lyrics` 歌词解析、`websocket`、`redis`、`musicbrainz`、`objectstorage`）。
- **`soniclens-bridge/`**: SwiftUI 三端客户端（Mac/Pad/Phone）。共享逻辑收口于 `SoniclensCore`，端差异仅限容器交互。
- **`templates/` & `static/`**: Web UI。后台入口为 `templates/admin.html` (Shell) + `templates/admin/*.html` (Partial) + `static/admin/`。

### 1.2 模块调用拓扑
`Main/CLI` -> `API` -> `Internal/Logic` -> `Internal/Model` (DAO/Tx) -> `Core/DB`  
`Scrobbler` -> `Logic` -> `Model` | `Bridge App` -> `ViewModels` -> `SoniclensCore` -> `API/WebSocket`

---

## 2. 开发规范与最佳实践

### 2.1 后端编码与基础设施规范 (Go)
- **命名与风格**：严格遵循 Uber Go 风格。**所有注释与日志必须使用中文**；导出的函数和类型必须阐述“为什么”。
- **枚举规范**：对外可复用枚举统一收口在 `common/`（如 `common/enum.go`），使用类型化常量（`string`/`uint8`/`int8`），严禁散落裸常量。
- **并发与异步红线**：禁止使用裸 `go func`。必须使用 `core/telemetry` 提供的 `GoSafe`（带 span）、`GoSafeDetached`（脱离父 span）或 `GoOnlySafe`（仅 recover）。
- **可观测性红线**：链路追踪与指标全量收口至 `core/telemetry`（SigNoz OTLP gRPC）。HTTP 走 `otelgin`，Redis 走 `redisotel`，DB 走 GORM tracing 插件与 `otelsql` 连接池指标；禁止业务代码手写重复 span。
- **错误处理**：禁止忽略错误，统一使用 `%w` 进行错误包装以保留调用链。
- **测试边界规范**：默认 `go test -count=1 ./...` 必须 100% 独立、无实体库、无外部网络、秒级稳定运行；依赖真实外部资源/GUI 的测试用 `//go:build integration` 隔离；DAO/Service 单测统一使用 `internal/testutil` 内存库（SQLite 内存库/sqlmock），参考技能 `.agents/skills/soniclens-unit-test/`。
- **macOS `osascript` 与短命 CLI 红线**：日常在终端调试或极少数低频控制/降级兜底时可放心使用 `osascript`，但**严禁将 `/usr/bin/osascript` 等无 App Bundle 身份的短命 CLI 放入高频 `cron` / `launchd` / 循环轮询热路径**（会持续触发 `lsd -10811` 导致硬盘过度写入，详见 [macos_osascript_lsd_disk_write_incident_report.md](./docs/macos_osascript_lsd_disk_write_incident_report.md)）；进程探测统一走 `core/exec` 原生 `sysctl`，高频 AppleEvent 交互统一收敛至常驻 Swift Helper（`RunLoop.main`）。

### 2.2 数据库设计与 DAO 规范 (GORM / MySQL)
- **DAO 边界与事务**：所有 CRUD 必须在 `internal/model/`；跨表事务使用 `model.InTx(ctx, func(tx *gorm.DB) error)`，DAO 内部传递 `tx`。
- **乐观锁与上下文**：所有 DB 操作必须绑定 `.WithContext(ctx)`；计数更新等使用 `version` 乐观锁。
- **统计快照表无自增 ID**：`*_stat` 排行与统计派生表严禁使用自增 ID，统一使用业务复合主键（如 `(period_days, rank)`），杜绝自增锁与索引碎片。
- **字符清洗与统一规整**：曲目/专辑落库前统一执行 `UnityFixAll + ConversionSimplifiedFx` 繁简与标点归一；自动剥离 ` - EP/Single/LP` 等连字符发行格式后缀。
- **生产 DDL 走 `migrations/`**：线上表结构变更（加列、加索引等）以 `migrations/YYYYMMDD_<slug>.sql` 留档（如曲目软合并 `merged_into_track_id`、`album_neodb.listened_marked_at`），模型字段与迁移脚本必须同步；禁止只在代码里改 struct 不留迁移记录。

### 2.3 客户端规范 (SwiftUI / Bridge)
*详细 UI 布局、多碟规范与性能模式见 [soniclens-bridge/Docs/](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/soniclens-bridge/Docs/)*
- **工程管理**：Xcode 工程由 `project.yml` 驱动，任何 Target/配置修改必须改 `project.yml` 并执行 `xcodegen generate`，严禁手改 `.xcodeproj`。
- **统一构建与打包代理 (`Makefile`)**：根目录 [`Makefile`](./Makefile) 统一代理调度后端 `launchd` 服务（`make init`/`start`/`stop`/`restart`/`status`/`logs`，底层调用 `sonic-lens-run.sh`）、三端客户端打包（`make macos`/`dmg`/`install-macos`/`ios`/`ipad`）与测试清理（`make test`/`clean`），执行 `make help` 查看完整指令清单。
- **macOS 菜单栏后端管理**：`SoniclensMenuAgent` 作为独立应用嵌入主应用的 `Contents/Library/LoginItems`，主应用启动时打开菜单进程。登录启动由设置中的开关经 `SMAppService` 管理。菜单支持打开主应用。`MacBackendManager` 仅管理当前用户的 `com.vincent.sonic-lens.job`，停止保留配置与二进制，未安装时提示执行 `make init`。
- **平台隔离与材质**：macOS 专属代码与 AppKit 必须通过 `#if os(macOS)` 隔离；macOS 玻璃拟态效果必须由窗口级 `NSVisualEffectView` 长期承载，禁止在 SwiftUI 修饰链中裸用。
- **资料库架构与轻量索引**：
  - 坚持“本地 SQLite (schema 10，见 `LibraryIndexStore.syncSchemaVersion`) + FTS5 搜索 + `/api/library/sync` 增量同步 + WS 推送 + 详情页懒加载”；`LibraryViewModel` 单飞刷新，首页优先返回，禁止整页重载。
  - **轻量索引边界红线**：`track_index` / `LibraryIndexStore` 严格保持轻量（仅保留列表展示与 FTS5 搜索核心列：`artist`, `album`, `track`, `play_count`, `duration`, `track_number`, `disc_number`, 收藏态），严禁塞入非列表必需的重度字段（如歌词、深层归因元数据）。
  - **详情页异步装载**：曲目详情页直接消费传入的完整实体/快照，仅异步并发加载歌词 (`/api/track-lyrics`) 与音眸 (`/api/track-insight`)，避免盲目重查曲库曲目实体。
- **流水快照独立承载**：
  - **流水表 (`TrackPlayRecord`) vs 曲库实体 (`Track`) 严格解耦**：最近播放（`RecentPlayRecord`）属于时序播放事实，自带播放发生时的快照元数据（`genre`, `duration`, `track_number`, `disc_number` 等）。对于从未加入曲库的歌曲，点击详情时必须完整承载流水自带的元数据；杜绝因曲库无实体而导致流派与元数据空白。
- **状态与高频隔离**：`AppStore` 仅承载全局低频态（连接/配置）；高频播放态、收藏态收口到 `PlaybackStore` / `FavoriteStore`；密集列表/详情页禁止直接订阅高频广播。
- **全局历史导航与快捷键规范 (NavigationCoordinator)**：
    - macOS 统一采用“双栈快照模型 (`backHistory` / `forwardHistory`) + 根栈拦截 + 声明式值路由
      (`NavigationLink(value:)`)”；子组件 0 侵入，严禁到处散落命令式 push 埋点。
    - 标准快捷键绑定：`Cmd + [`（后退）、`Cmd + ]`（前进）、`Cmd + J`（正在播放开关/关闭）、`Ctrl + 1...6`（侧边栏直达）、`.`（当前曲目快捷收藏）、`Space`（无输入/控件焦点且无修饰键时播放/暂停）。
- **播放与网络契约**：
  - GET 请求 query 参数统一经由 `APIClient` 百分号编码（将 `+` 编码为 `%2B`），路径拼接严禁使用 `appendingPathComponent` 二次转义。
  - 正在播放消费 `WS now_playing` / `paused` / `stop` 结构化状态（`apple_music_state`、`lastfm_state`、`favorite_state`）；显式 `paused` 冻结本地进度并免疫静默超时淘汰；`stop` 仅依赖消息类型，不解码曲目数据，直接清空曲目与来源；远程播放/暂停控制统一经 `POST /api/player/control` 调度；WS 静默超时自动冻结本地进度。
- **iOS 户外 Apple Music 离线捕获与补录 (`AppleMusicScrobbleCoordinator` / `MobileScrobbleStore`)**：
  - 采用 `MPMediaLibrary` 静默水位基线差量扫描 + `systemMusicPlayer` 实时监听双引擎采集，待同步队列独立存储于 `soniclens-mobile-scrobble.sqlite`，严禁混入轻量曲库索引 `LibraryIndexStore`。
  - iOS/iPadOS 启动恢复失败时自动降级进入**离线浏览模式**（保留最近服务端目标，展示 `SnapshotCache` 首页缓存与本地 SQLite 曲库，提供 `OfflineModeBanner` 一键重连/切换服务端）；回前台或握手建连后自动恢复在线并调用 `POST /api/scrobbler/mobile/batch` 批量补录，服务端通过 `IngestAppleMusicPlaybackBatch` 统一走 60 秒窗幂等去重与 `HandleTrackPlaybackThreshold`（严格禁用宿主 macOS AppleScript 收藏探针）。
- **正在播放与音眸统一排版（UI 2.0 个人声音志）**：
  - 首页与全站详情页统一采用「黑曜石/宣纸白 × 暖琥珀金」去框化编辑部视觉体系（`1px` 细线分隔，禁用密集卡片边框）；首页支持 `7 / 30 / 90 / 365` 天全维度周期联动与双画布（`SONIC JOURNAL` + `SONIC ARCHIVE`），热力图与脉冲条统一“最新日期在左、向右回溯历史”；
  - 专辑详情、曲目详情与三端正在播放页统一复用 `InsightWorkbenchHeaderBar`（iOS/iPadOS 沉浸式共复用 `ImmersiveInsightVersionPanel`）实现多版本音眸切换与读者注记式反馈。
- **音眸与分享 (ShareKit)**：
  - 音眸契约以 `core/ai/agent_insight_*.go` JSON Schema 为准；任务统一走 `/api/insight-jobs` 异步主链 + WS 推送 + 深链回流；iOS 关联 Live Activity 进度。
  - 分享统一走 `ShareKit`（iPhone 390pt 长图 / macOS 16:9 Bento Grid 双栏流式分页），全面废弃直接 View 截图。
- **UI 自动化自检与可视化验收（`soniclens-ui-verify`）**：
  - 所有跨端关键交互组件与主要容器统一在 `Testing/UIAccessibilityID.swift` 收口定义稳定 `accessibilityIdentifier`；确定性预览与 Mock 路由收口于 `Testing/UIVerificationSupport.swift`（支持 `#if DEBUG` 下 `-ui-mock`、`-ui-fixture`、`-ui-tab`、`-ui-appearance`、`-ui-performance-mode` 启动参数，由 `AppStore` / `HomeViewModel` / `LibraryViewModel` 及三端入口统一消费）。
  - 修改或新增任意 macOS / iPadOS / iOS SwiftUI 视图、主题或交互后，必须先加载并执行 [`.agents/skills/soniclens-ui-verify/SKILL.md`](./.agents/skills/soniclens-ui-verify/SKILL.md)：先通过 `make ui-snapshots`（`SoniclensBridgeMacTests` + `SnapshotRenderer` 离屏多态渲染）生成 PNG，再按需通过 `make ui-verify-ios` / `verify_ui.sh`（或 `XcodeBuildMCP`）驱动模拟器交互并截图，**所有验收截图必须经 `read_file` 亲眼审图确认无截断、重叠、越界与换行异常后才允许宣称完成**。

### 2.4 Web 端规范
- **后台架构（SonicLens Data Console）**：采用零构建架构 `templates/admin.html` (Shell) + `templates/admin/{head,sidebar,topbar}.html` + `static/admin/app.js` (Native ES Modules，含 `core/`、`components/`、`pages/`、`css/console.css`)；保留顶栏极简「当前播放」状态条用于一键穿透修数，彻底移除悬浮窗、极光背景与海报分享等 C 端残留。
- **统一后台命名空间与 28 表 4 级安全策略**：所有后台接口统一收口于 `/api/admin/*`（`api/admin_*.go` -> `internal/logic/admin/` -> `internal/model/`），不走 Redis 读缓存并在写操作后主动失效关联缓存键。
  - **Tier 1 核心事实表（严禁物理 DELETE）**：`album`、`track`、`track_play_records`、`genre`、`track_favorite_event`，仅允许编辑、批量修正、重放/应用与事务级安全合并（Dry-Run 预览 + Execute，源记录 `play_count = 0`）。
  - **Tier 2/3 关系与内容日志表**：`track_album`、`artist_profile`、`pending_album_work_item`、`release_mb`、`album_release_mb`、`album_neodb`、`track_lyrics`、`track_insight`/`album_insight`、`*_feedbacks`、`insight_job`、`llm_call_logs`、`scrobble_outbox`、`library_change_log` 支持对应 CRUD/修订/重试/按天数清理。
  - **Tier 4 派生统计快照表**：8 张 `*_stat` 表仅提供白名单只读分页浏览器与一键全量对账/后缀清洗（Dry-Run/Apply）治理工具箱。
- **流水自检入库**：单条、批量与工单重放共用 `ReplayTrackPlayRecords`；先核验旧引用，按结构化专辑身份与有效曲目绑定寻找替代；曲名不同但专辑物理位置唯一且时长误差不超过
  3 秒时，复用 `FindTrackByFuzzyIdentityTx` 的权威绑定校验。无法唯一确认才清除失效引用并逐条诊断。未确认完整绑定不入库；换绑按流水对账曲目统计，不重推外部播放。
- **待处理专辑与流派维护**：必须支持实时 vs 冻结对账与 context stale 强制刷新；全链路保持 `album_subtitle` 与 `release_type` 闭环。

---

## 3. 核心领域模型与底座契约

### 3.1 核心领域模型契约表
| 领域模型 / 文件                                                                                                                     | 核心身份键 / 索引                                                | 业务规则与不变量                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
|:------------------------------------------------------------------------------------------------------------------------------------|:-----------------------------------------------------------------|:-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| **Track**<br>[`track.go`](./internal/model/track.go)                                                                                | `(Artist, Album, AlbumSubtitle, Track, DiscNumber, TrackNumber)` | 1. 六元组唯一身份，查询与落库自动剥离发行格式后缀；<br>2. 落库必须做繁简与标点归一（`UnityFixAll`）；<br>3. 低置信源仅累加播放数，不自动新建专辑；<br>4. 安全合并为软合并：来源行仅置 `merged_into_track_id` 隐藏（保留审计），所有查询默认过滤 `merged_into_track_id = 0`，严禁物理 DELETE。                                                                                                                                                                                                                                                                                                                                                                                                                       |
| **Album**<br>[`album.go`](./internal/model/album.go)                                                                                | `(Artist, Name, NameSubtitle, ReleaseDate)`                      | 1. 四元组唯一身份，`original_release_date` 仅作事实字段不参与身份匹配；<br>2. `name_subtitle` 为版本说明（Deluxe等）唯一正式字段，`release_type`（ep/single/lp）统一清洗入库；<br>3. GORM Hook 自动触发 `library_change_log`。                                                                                                                                                                                                                                                                                                                                           |
| **TrackAlbum**<br>[`track_album.go`](./internal/model/track_album.go)                                                               | `(AlbumID, DiscNumber, TrackNumber)`                             | 1. 物理位置优先于曲名匹配；<br>2. 深度维护（`sync_status=3`）补全曲目时创建真实曲目（`play_count=0`），不再写占位符；<br>3. 合并清洗时通过 `force=true` 覆盖保护。                                                                                                                                                                                                                                                                                                                                                                                                       |
| **TrackPlayRecord**<br>[`track_play_record.go`](./internal/model/track_play_record.go)                                              | 播放历史流水 (SST)                                               | 1. **全站唯一播放事实源**，承载归因状态、`release_type`、`album_subtitle` 与 Trace 上下文；<br>2. 提供 4 层自动数据修补引擎与 `/api/admin/stats/reconcile` 全表播放量纠偏对账。                                                                                                                                                                                                                                                                                                                                                                                          |
| **Favorite**<br>[`track_favorite_event.go`](./internal/model/track_favorite_event.go)                                               | 收藏意图事件                                                     | 1. 事件表仅记意图，对外读取统一由 Logic 层 Favorite Projection 合成稳定态与 pending 态；<br>2. 结构化输出 `apple_music_state`、`lastfm_state`、`listenbrainz_state`、`provider_favorites` 与 `favorite_state`。                                                                                                                                                                                                                                                                                                                                                          |
| **ScrobbleOutbox**<br>[`scrobble_outbox.go`](./internal/model/scrobble_outbox.go)                                                   | `(provider, op_type, ref_id)`                                    | 1. 按上报端独立记账的幂等外发表（`pending`/`done`/`dead`），吸收外部平台抖动；<br>2. 后台 60s Worker 聚合批量 `import` 补推，熔断短路错误（`ErrCircuitOpen`）不消耗重试次数；<br>3. `favoriteOutboxRefID` 限制为 53 位 JS 安全正整数。                                                                                                                                                                                                                                                                                                                                   |
| **PendingAlbum**<br>[`pending_album_work_item.go`](./internal/model/pending_album_work_item.go)                                     | 待归因工单 / 维护草稿                                            | 1. 维护冻结上下文与实时比对，支持 `context_stale` 刷新；<br>2. 待归因工单与正式专辑维护 100% 复用预审比对弹窗与 `staging_draft_json` 草稿机制。                                                                                                                                                                                                                                                                                                                                                                                                                          |
| **Genre**<br>[`genre.go`](./internal/model/genre.go)                                                                                | 流派权威源                                                       | 1. `internal/cache/genre_cache.go`（基于 DB 表）为全局唯一权威源，彻底废弃静态字典；<br>2. 对账时严禁自动创建未认证流派，未匹配项进 `unmatchedGenres` 供人工映射；<br>3. 热门流派支持 Top 50，专辑检索采用精确 Token 词界匹配。                                                                                                                                                                                                                                                                                                                                          |
| **Insight / Job**<br>[`insight_job.go`](./internal/model/insight_job.go)<br>[`track_insight.go`](./internal/model/track_insight.go) | 音眸异步任务与解析                                               | 1. JSON Schema 以 `core/ai/agent_insight_*.go` 为唯一契约；<br>2. 全链路通过 `/api/insight-jobs` 异步执行 + 多轮步骤进度持久化（`current_step_code`/`steps_json`，单调防回退）+ WS `insight_job_updated` 广播 + 降级轮询，统一驱动 Web、Apple 三端及灵动岛实时展示；<br>3. 专辑音眸基于已有最高分曲目音眸二次聚合，并支持注入 `album_neodb`（`auto`/`custom`/`disabled` 策略，自动过滤 `by：soniclens` 自引用）中文背景与社区评价，不重复逐曲请求 LLM；<br>4. 歌词 `/api/track-lyrics` 采用单飞异步抓取 + `202 pending` + WS `track_lyrics_updated` 实时推送与兜底对账。 |
| **ArtistAlias**<br>[`artist_alias.go`](./internal/model/artist_alias.go)                                                            | 归一化 alias key                                                 | 已确认且适用于曲目艺术家的映射在艺术家候选展示中归并到 canonical name，合并播放/曲目统计并按规范名判断 profile；pending、ignored 与仅专辑艺术家映射不参与。                                                                                                                                                                                                                                                                                                                                                                                                              |
| **LibrarySync**<br>[`library_change_log.go`](./internal/model/library_change_log.go)                                                | 增量版本日志                                                     | 记录增删改 Tombstone，驱动 Bridge 端的增量同步游标。                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |

### 3.2 核心底座与外部集成
- **AI 抽象 (`core/ai/`)**：平台工厂 + `LLMProvider` 架构，统一对齐 OMLX 规范。`MultiStepAnalyzeTrack` 按翻译 (Step 1) -> 解读 (Step 2) -> 深度总结 (Step 3) 流式多步推进，支持纯音乐自动跳过与单步指数退避重试；上下文透传 `ContextKeyJobID` 便于全链路排障。
- **播放热路径与 WS 解耦 (`internal/scrobbler/` & `core/websocket/`)**：`BasePlayerChecker` 热路径仅使用本地缓存立即推送 `now_playing`（零外部网络/AppleScript 阻塞），严格分离 `Paused`（移入 `pausedPlayingCache` 并单次推 `paused`）与 `Stopped` 状态，支持 `TriggerImmediateCheck()` 唤醒慢轮询及 `ControlPlayback` 多源裁决控制（`media-control` 内置 `bundleIdentifier` 焦点守卫）；封面、收藏、Last.fm `UpdateNowPlaying`（Latest-Wins）与达标 Scrobble（FIFO 队列先写本地流水再推 Last.fm 回写）分 4 通道异步执行并以 `sessionSeq` 防陈旧补推；`core/websocket` 采用 Per-Client Write Pump、首帧快照单播与慢客户端自动剔除。
- **Apple Music 事件驱动采集 (`tools/sonic-applemusic-helper/` & `core/applemusic/`)**：优先通过 Swift 原生常驻 Helper（`NSDistributedNotificationCenter` + `ScriptingBridge` + NDJSON，编译至 `./shell/bin/sonic-applemusic-helper`）毫秒级唤醒 `BasePlayerChecker` 并零阻塞读取内存快照与收藏态，未就绪或异常时透明降级至 3 秒超时的轻量 AppleScript 采集；`/health` 通过 `collector` 暴露实时运行模式（`helper` / `fallback`）。
- **Audirvana 常驻采集 (`tools/sonic-audirvana-helper/` & `core/audirvana/`)**：通过常驻 Swift Helper 在主线程 `RunLoop.main` 内执行预编译 `NSAppleScript` 采集快照并输出 NDJSON（编译至 `./shell/bin/sonic-audirvana-helper`），未运行时零脚本仅心跳保活，异常时降级至单次聚合脚本 `GetSnapshot`；严禁在 Go CLI 后台线程通过 CGO 直接调用 `NSAppleScript`（无 Cocoa 主 RunLoop 会导致 `AESendMessage` 死锁）。
- **Last.fm / ListenBrainz 与统一上报中枢 (`core/lastfm/`、`core/listenbrainz/`、`core/scrobbleprovider/`)**：自研可控超时 Last.fm v2.0 与 ListenBrainz REST 客户端（全程透传 `ctx`、接入 `telemetry.WrapHTTPClient`）；业务层严禁直连 `core/lastfm`，统一经 `scrobbleprovider.Dispatcher`（按端隔离熔断器、单端切换/双端并行、`NowPlaying` 3s 快速失败、`Scrobble`/`Favorite` 按需 Redis 正负缓存反查 `metadata/lookup/` 补齐 MBID 并配合 `scrobble_outbox` 批量补推）；`/health` 暴露 `scrobble_providers` 与 `scrobble_outbox`。
- **可观测性 (`core/telemetry/`)**：全局 SigNoz OTLP gRPC 接入；Scrobbler 坚持单曲长根 span + 阶段 event；HTTP Client 出站统一使用 `WrapHTTPClient` 注入追踪。
- **D1 增量同步 (`internal/sync/d1_sync.go`)**：基于运行锁与时间戳增量同步；直连 `database/sql` 必须挂载 `otelsql` 指标。
- **外部集成**：MusicBrainz 统一在包装层建 span（禁止反射）；NeoDB 通过独立 SDK `github.com/vincentchyu/neodb-go` + `core/neodb/`（注入 `telemetry.WrapHTTPClient`）与 `album_neodb` 持久化快照接入；Redis 走 `redisotel`；S3/MinIO/R2 走 smithy 原生 OTel adapter。
- **多 Bucket 对象存储与同源媒体代理**：`objectStorage.buckets` 声明独立物理桶（如 `album`、`artist`），对象键统一按 `<bucket>/<object_path>` 寻址；`api/media_proxy.go` 自动注册只读 `GET`/`HEAD /{bucket}/*filepath` 同源反代解决 `.local`/局域网裂图。`objectstorage.BuildPublicURL` / `BuildPublicURLWithBase` 必须与前端 `mediaURL()` 一致，对空值、`data:`、`blob:`、`/static/` 主服务静态资源（含演示种子 `/static/seed/*`）与非回环绝对 URL 原样放行。
- **多源艺人头像与艺术家详情/画廊**：艺人头像补齐统一由 `internal/logic/artistprofile` 编排，支持 Last.fm / Deezer / Fanart.tv 多源预览与溯源；对外提供 `GET /api/artist-profiles/detail`（支持已确认别名反查），驱动 Admin 艺术家详情页与 SwiftUI 客户端 `ArtistGridView` / `ArtistDetailView`。
- **NeoDB 已听标记**：管理后台对已绑定（存在 `album_neodb` 记录且 `neodb_uuid` 非空）的专辑开放标记操作，不再要求 confirmed；服务端按全部 `album_id` 播放流水的 `play_time` 算术平均值写入 NeoDB `complete`，执行时重新计算，且禁用联邦发布。`album_neodb.listened_marked_at` 记录 NeoDB 标记自身的时间：已存在 `complete` 时复制远端 `created_time`，本次新标记时保存提交的播放流水平均时间；非空时直接展示且不回查远端，历史空值仅在用户发起流程后按需查询。

---

*文档版本: v4.0 | 维护原则: 保持高密度架构事实与规约，细节下沉至专项文档或 Memory。*

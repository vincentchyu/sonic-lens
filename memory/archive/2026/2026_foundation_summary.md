# 2026 基础能力演进摘要

## 日期

2026-12-31（年关整合归档）

## 定位

本文件用于压缩 2026 年的全年历史记忆（涵盖 2026-02-19 至 2026-12-30），只保留对当前系统演进与分析仍有参考价值的底层设计和基础事实，不是逐条开发日志。

若需追溯逐字开发日志和具体实现细节，可回看本目录下各日期的原始清单；在新需求开发和日常设计推理中，应优先参考本摘要与仓库根 `GEMINI.md`，避免被中途演进的局部方案误导。

---

## 2026 年真正沉淀下来的基础能力

### 1. 播放事实源归一与数据一致性治理（SST）
- **多播放器监听采集演进（为什么变）**：早期 AppleScript 轮询采集存在三重痛点——每 3s fork `osascript` 短命 CLI 触发 `lsd -10811` 异常刷盘（2026-12-17 事故：37 小时写入约 9.8 GB）、单 goroutine 串行封面/收藏/Last.fm 副作用卡死切歌首帧推送、暂停视同 stop 导致不可恢复。治理路径：Apple Music / Audirvana 改常驻 Swift Helper 事件驱动（进程探测走 `sysctl` 零子进程）、热路径只读本地缓存秒推 + 4 通道异步解耦（`sessionSeq` 防陈旧）、`Paused`/`Stopped` 状态机分离 + `ControlPlayback` 多源裁决（Roon / 网易云 / Foobar2000 经 `media-control` + `bundleIdentifier` 焦点守卫）。详见需求树索引 A 域与 `docs/macos_osascript_lsd_disk_write_incident_report.md`。
- **`track_play_records` 成为全站唯一播放事实源**：接入即时加锁 + 服务端 60s 内窗防重；4 层流水修补引擎（继承原型 → Album → Track → 置空）自动补全 `release_type` / `genre` / `album_id`；`*_stat` 派生统计表复合主键重构、剥离自增 ID。
- **Cloudflare D1 同步治理**：根治每日 `100,000 rows_written` 超限——`resolveSyncWatermark` 强校验、单表 2000 行熔断、`INSERT ... ON CONFLICT DO UPDATE` 0 写跳过、本地 `id` 幂等主键、死索引清理与 `sonic-lens d1-maintain` 维护 CLI。
- **播放流水自检**：能发现失效专辑、曲目与错误绑定，按专辑物理位置、权威绑定及时长阈值匹配替代曲目，先寻替代、再决定置空。

### 2. 外部听歌平台接入与可靠外发链路
- **多端上报/收藏抽象中枢 `core/scrobbleprovider`**：Last.fm / ListenBrainz 单切或双端并行，按端隔离熔断器，全降级探测去重。
- **`scrobble_outbox` 幂等外发表 + 60s Worker**：指数退避、`import` 批量聚合补推、熔断短路不消耗重试、53 位安全 `favoriteOutboxRefID`；Admin 后台提供重试/忽略/清理治理页。
- **iOS 户外离线捕获**：`POST /api/scrobbler/mobile/batch` 握手补录，Apple Music 离线播放记录可补传。

### 3. NeoDB 生态与音眸（AI Insight）体系
- **`neodb-go` 独立 SDK**：零外部依赖，覆盖公开检索与个人 Shelf 同步，博客仓库无感迁移复用（初始 v0.1.0，当前已迭代至 v0.3.0）。
- **`album_neodb` 持久化与消歧服务**：双路检索消歧打分、自引用过滤、bind/refresh/unbind 生命周期；锁定专辑 (sync_status=4) 元数据冻结双重拦截。
- **音眸上下文注入**：`auto` / `custom` / `disabled` 三模式 NeoDB 上下文裁剪与 `metadata.external_context` 溯源；候选搜索置顶已标记已听条目；「按播放记录标记已听」回显 `listened_marked_at`。
- **多步切分流式分析**：曲目分析拆解为翻译 → 赏析 → 深度总结三步流水线，根治 JSON 截断；`job_id` 全链路追踪与多轮步骤进度实时推送（WS `insight_job_updated`、灵动岛/锁屏进度条）。
- **反馈闭环与推荐版本统一**：曲目/专辑反馈（`reason_codes` 结构化枚举白名单）落库汇总并注入再生成 prompt 实现负反馈纠偏；曲目/专辑/历史版本统一返回 `recommended_insight_id`，客户端按此字段显式选中默认版本，废除「第一条即推荐」隐式约定。

### 4. Admin Web 后台（SonicLens Data Console）
- **零构建架构**：Go template partials + Native ES Modules，无打包器；18+ 页面模块覆盖 28 张 MySQL 库表。
- **数据治理闭环**：`/api/admin/*` 统一收口，Tier 1 禁物理删 + Dry-Run 安全合并，Tier 4 白名单只读快照；流派权威库、播放流水、收藏事件、Scrobble 外发队列、音眸任务/反馈、LLM 日志、变更日志、外部元数据审计等全量治理页。
- **共享组件体系**：`renderDataTable` 统一置底分页布局（纯 CSS flex 链路 + 页码直达窗口）、批量操作按钮统一收口分页栏（播放流水模式）、编辑抽屉、确认弹窗与 toast。

### 5. SonicLens Bridge 三端体验（macOS / iPadOS / iOS）
- **UI 2.0「个人声音志」**：黑曜石/宣纸白 × 暖琥珀金编辑部视觉语言，`SONIC JOURNAL` + `SONIC ARCHIVE` 双画布，后端 `7/30/90/365` 天全维度统计闭环。
- **播放控制与状态机**：`Paused` / `Stopped` 彻底分离，Apple Music / Audirvana / media-control 三源远程控制，macOS 空格快捷键；Apple Music 流体剧场 (`NowPlayingStageLayout`) 宽屏伴读。
- **导航与性能**：macOS 全局双栈导航 `NavigationCoordinator` 与 `⌥1~⌥6` 快捷键矩阵；主页滚动高 CPU/掉帧治理（`.behindWindow`、`PlaybackStore` 隔离、Nuke 下采样）。
- **UI 自检流水线**：三层 UI 自检 + 无头快照/Simulator 验收（`make ui-snapshots`、`verify_ui.sh`），Swift 原生常驻 Apple Music 事件驱动 Helper。
- **菜单栏后端管理**：macOS `MenuBarExtra` + 独立 `SoniclensMenuAgent` 进程管理本机 LaunchAgent 后端的启动/停止/刷新，实例文件锁防双图标。
- **艺术家画廊与详情**：SwiftUI 客户端新增 `ArtistGridView` / `ArtistDetailView` 与 `.artists` 导航入口，消费 `/api/artist-profiles/detail`；修复 `MacPlaybackOverlayHostView` 缺少 `navigationCoordinator` 环境对象导致的点击专辑跳转崩溃。

### 6. 元数据与身份体系演进
- **曲目身份五元组**：主键升级为 `(Artist, Album, AlbumSubtitle, Track, DiscNumber, TrackNumber)` 复合索引，关联写入与已听对齐「碟号 + 轨道号优先」；身份判定必须以「主元数据 + Subtitle 副标题 + 发行日期」三者结合作为唯一事实源，严禁解析标题括号后缀。
- **专辑副标题贯通**：Deluxe/Remaster/Anniversary 等结构化版本说明贯通播放流水、待归因、排行榜、D1 同步与 Bridge，核心表全部 subtitle-aware；`album.original_release_date` 作为物理事实独立落库，不参与主身份匹配。
- **MusicBrainz 深度集成**：专辑精准补全与轨道校正；MB 深度维护写回统一繁简/标点/大小写归一，防止 `track` 表混入繁体。
- **发行格式后缀清洗**：`- EP/Single/LP` 后缀从标题剥离入结构化 `release_type`。
- **流派权威库**：`genre` 表全站唯一标准源，别名归一 + 解析缓存 + 安全合并（只改不删）；专辑副标题/格式在待归因工作台闭环。
- **艺术家治理**：MB 别名归并到规范名、多源头像自动补齐（Last.fm / Deezer / Fanart.tv 统一编排、预览与溯源）、公开详情接口 `GET /api/artist-profiles/detail`（支持已确认别名反查）、繁体译名/罗马字别名热映射。

### 7. 后端分层与数据治理收口（2026-03 中旬）
- **分层红线固化**：数据库 CRUD 与事务入口收口 `internal/model/`，业务编排集中 `internal/logic/`，API 层只做协议转换；涉及数据库写入、事务、MusicBrainz 编排、播放归因或 replay 的需求一律按 `api -> logic -> model` 分层思考。
- **播放归因置信度分层**：弱来源不再允许新建专辑结构，`track` / `album` 身份收紧为保守解析策略；重复专辑清洗、专辑关联迁移与曲目物理位置优先约束落地。
- **待归因工作台**：MusicBrainz 缺失时管理员可手动提交整专结构，复用 replay 与收藏回填逻辑；实时对比与显式上下文刷新。

### 8. Bridge 本地优先与三端共享边界（2026-03 中旬）
- **资料库主路径固化**：本地 SQLite 轻量索引 + `/api/library/sync` 增量同步 + WebSocket 推送 + 详情懒加载，禁止回退远端分页加本地数组筛选的混合模式。
- **三端产品线结构**：macOS / iPadOS / iPhone 共享 `SoniclensCore` / `ViewModels`，端私有容器后分叉；专辑库、专辑详情与音眸渲染三端闭环。
- **视觉与分享基建**：Dashboard/镜像视图玻璃拟态重构；iPhone ShareKit（`SharePosterShell` 公共外壳）收口卡片生成与长图导出；macOS mini 播放条窗口级 `NSVisualEffectView` 玻璃宿主。

### 9. 正在播放状态一致性与异步任务模型（2026H1）
- **收藏投影视图**：favorite projection 统一输出稳定收藏态与待归因/Pending 收藏态，消除播放条对 pending 收藏的感知延迟。
- **WS 播放存在性**：`WS now_playing` 为播放活动状态最高事实源；暂停静默冻结本地进度，快照 `receivedAt` 新鲜度守卫防旧快照误判。
- **异步长时任务模型**：AI 音眸分析统一走「`/api/insight-jobs` 异步提交 + WebSocket 进度反馈 + GET 状态对账」，配合 Live Activity 灵动岛，禁止单次长请求阻塞前台。
- **可观测性红线**：异步协程与后台循环统一 `core/telemetry` 安全包装（`GoSafe` / `GoSafeDetached` / `GoOnlySafe`），拒绝裸写 `go func`；OTLP 全链路监控（SigNoz）+ filelog 采集。
- **歌词毫秒级同步**：`position_ms` 广播与统一 LRC 判定规则，Web/Bridge 两端歌词解析与高亮时钟收口。
- **歌词异步主链 + 查询对账**：歌词抓取单飞调度，DB 命中秒返 `200 ready`、未命中 `202 pending` 后台抓取，完成后 WS `track_lyrics_updated` 全端推送；播放 WS 通知与业务副作用彻底解耦（Per-Client Write Pump），自研零依赖 `core/lastfm` 客户端。

### 10. 基础设施与云端同步（2026H1）
- **封面对象存储与同源媒体代理**：S3 兼容对象存储（MinIO/R2）升级为 `objectStorage.buckets` 多物理桶平权寻址（`album` / `artist` 等）；`api/media_proxy.go` 注册只读 `GET`/`HEAD /{bucket}/*filepath` 同源反代解决 `.local`/局域网裂图；`BuildPublicURL` / `BuildPublicURLWithBase` 与前端 `mediaURL()` 一致放行 `/static/` 主服务静态资源（含演示种子 `/static/seed/*`）。
- **D1 增量同步单飞保护**：single-flight 与启动串行化，防定时器重入与全量同步滚动耗尽额度。
- **MySQL DDL 审计**：运行时 `ensure*Schema` 自动建表 DDL 对照审计，制定稳定期自动建表退场顺序。
- **Redis 响应缓存 middleware**：`api/` 层面向读接口按路由注册，默认 TTL 5 分钟可单路由自定义。
- **专辑封面多版本隔离**：封面按专辑版本维度隔离存储，艺术家头像域解耦，避免多版本专辑互相覆盖封面。

---

## 历史背景（不要直接照搬的旧方案）

- **手动/裸 API 操作 D1**：早期缺乏单飞保护常有重入问题，现已统一到 single-flight 守护管理器。
- **DOM 内拼装分享卡片**：早期 Web 页解析 DOM 截屏的逻辑已被 iPhone ShareKit 取代。
- **裸 HTML Admin 页面**：早期巨型 `admin.html` 已拆分为 partial 与静态 JS/CSS，禁止继续向根后台模板堆积 HTML/JS。
- **dashboard-v2 前端工程**：2026-03 下旬的 Vite 模块化重构（musicbrainz / pending-albums / 工作台骨架）已被 2026-12 零构建 Admin Console（Go template + Native ES Modules）整体取代，不再演进。

---

## 归档说明

- 2026 年逐日原始清单：本目录下各日期文件夹（2026-02-19 至 2026-12-30，共 61 个日期目录）。
- 2025 年：`../2025/`，摘要见 [2025 基础能力演进摘要](../2025/2025-12-31/2025_foundation_summary.md)。
- 使用原则：先看年度摘要，再按需下钻到具体档案；涉及分层、DAO、事务、Bridge 同步、MusicBrainz / NeoDB 规则时，以本摘要与仓库根 `GEMINI.md` 的最新契约为准。

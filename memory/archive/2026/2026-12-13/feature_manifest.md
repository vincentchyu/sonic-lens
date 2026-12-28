# Feature Manifest (2026-12-13)

## 特性名称
**SonicLens Bridge 个人声音志 UI 2.0 全端重塑与后端全维度 7/30/90/365 天统计闭环**

## 演进总览
围绕“记录、解析并沉浸式重温个人声音资产”的核心软件使命，完成从 Go 后端多周期统计口径修复到 macOS / iPadOS / iOS 三端「黑曜石/宣纸白 × 暖琥珀金」编辑部视觉语言（UI 2.0）全面升级：
1. **后端全维度 `7 / 30 / 90 / 365` 天统计与口径一致性修复**：
   - `internal/model/dashboard_stat.go` 将 `defaultDashboardTrendDays` 升至 `365`，在 `GetDashboardStatRuntimeConfig()` 为 `TrendDays` / `HourlyTrendDays` 设 `>= 365` 下限兜底（防止旧 `config.yaml` 截断年数据）；新增统一自然日窗口函数 `dashboardPeriodStartTime(now, days)`。
   - 修复 `refreshDashboardOverview` 的 `totalAlbums` 改用 `Album` 表统计（避免不同艺人同名专辑被合并）；`refreshTopArtistStats` 与 `track_rank_stat` 新增 `90` 天（`quarter`）与 `365` 天（`year`）预计算。
   - `internal/model/{track.go,track_play_record.go,genre.go}` 新增 `GetTopArtistsByPlayCountWithDays`、`GetTopArtistsByTrackCountWithDays`、`GetPlayCountsBySourceWithDays`、`GetTopGenresWithDetailsByDays`；修复 `GetTopGenresWithDetails` 中 `len(statRows) >= limit` 缓存穿透问题。
   - `api/{server.go,api.md}` 放行 `/api/dashboard/trend?range=365`，并为艺人/来源/流派接口开放可选 `?days=` 参数（默认 `0` 兼容全历史）。
2. **macOS 与 iPad 端个人声音志（Sonic Journal）UI 2.0 重塑**：
   - `HomeViewModel.swift` & `HomeHotModulePresentation.swift` 实现 `7 / 30 / 90 / 365` 天全维度周期联动、精准周期累计、90 天聆听生物钟 `HomeListeningClockSummary`、`artistsByTracks` 双视角榜单及首页音眸封面异步解析 `scheduleFeaturedInsightArtworkWarmup`。
   - `HomeView.swift`、`PadHomeView.swift` & `HomeHotModulesView.swift` 重构为双画布编辑部排版（`SONIC JOURNAL` 第一画布 1:1 中轴 + `SONIC ARCHIVE` 第二画布音眸卷首专栏/全站档案刻度/90天聆听生物钟/常听创作者双视角条）；声景脉冲热力图统一“最新日期在左、向右回溯历史”X 轴方向，流派与播放渠道升级为暖琥珀金单色四阶双环，24h 详图弹窗改为动态周期 `TrendDetailModalSheet`。
   - 统一详情与正在播放页视觉：`AlbumDetailView.swift`、`TrackDetailView.swift`、`InsightDetailView.swift` 与 `InsightFeedbackViews.swift` 全部去框化为 `1px` 细线分隔与读者注记式反馈，并接入公共 `InsightWorkbenchHeaderBar`（多版本下拉切换）；`NowPlayingView.swift` 与 `PadNowPlayingView.swift` 统一顶栏暖琥珀金玻璃切换器与辅助歌词/伴读专栏去框化排版，支持窄窗播放控制条右下角悬浮收起。
3. **iPhone 端首页与移动端沉浸播放精修**：
   - `HomeHotModulesView.swift` 增强紧凑模式组件：全宽分段周期胶囊 `SonicJournalMasthead`、210/192pt 大圆角横向唱片舞台 `SonicJournalAlbumStage`（高优先级保住末尾次数不截断）、28 格紧凑单行暖琥珀金脉冲条 `SonicJournalCompactPulseStrip` 与暖琥珀金双环 `SonicJournalAmberProfileRingsSection`。
   - `PhoneHomeView.swift` 完整接入第一画布极简脉搏 + 右侧相对时间「近期足迹」（`RecentPlaysSection.compactTrailingTimestamp`）及第二画布 `SONIC ARCHIVE` 全部能力，`PhoneTrendDetailView` 支持动态 `rangeDays`。
   - `InsightDetailView.swift` 为 `.phoneImmersive` 开启 `useEditorialLayout: true` 并抽离共享 `ImmersiveInsightVersionPanel` 供 `PadNowPlayingView` 与 `PhoneNowPlayingView` 复用；`PhoneAppLayoutView.swift` 与 `MobileScrobbleStatusCard.swift` 统一全局 `SonicTheme.amberAccent` 主色调。

## 涉及关键文件
- **Go 后端**：
  - `internal/model/{dashboard_stat.go,dashboard_stat_test.go,track.go,track_play_record.go,genre.go}`
  - `internal/logic/track/service.go`
  - `internal/logic/genre/{service.go,service_mock.go}`
  - `api/{server.go,api.md}`
- **Apple 客户端（macOS / iPadOS / iOS）**：
  - `soniclens-bridge/SoniclensCore/{Models/LibraryModels.swift,Store/Snapshots.swift}`
  - `soniclens-bridge/SoniclensBridge/ViewModels/{HomeViewModel.swift,HomeHotModulePresentation.swift}`
  - `soniclens-bridge/SoniclensBridge/Views/{HomeView.swift,PadHomeView.swift,PhoneHomeView.swift,HomeHotModulesView.swift,Theme.swift,GlassStyles.swift,PlaybackBarView.swift,ToastView.swift}`
  - `soniclens-bridge/SoniclensBridge/Views/{AppLayoutView.swift,PadAppLayoutView.swift,PhoneAppLayoutView.swift,MobileScrobbleStatusCard.swift}`
  - `soniclens-bridge/SoniclensBridge/Views/{AlbumDetailView.swift,TrackDetailView.swift,InsightDetailView.swift,InsightFeedbackViews.swift,NowPlayingView.swift,PadNowPlayingView.swift,PhoneNowPlayingView.swift,Components/ImmersiveLyricsView.swift}`
  - `soniclens-bridge/SoniclensBridge/{SoniclensBridgeApp.swift,ShareKit/Render/SharePayloadPaginator.swift,Testing/UIVerificationSupport.swift}`
  - `soniclens-bridge/SoniclensBridgeMacTests/{AlbumNeoDBSectionSnapshotTests.swift,NowPlayingLyricsSnapshotTests.swift}`

## 验收与测试记录
- **Go 单测**：`/Users/vincent/.asdf/installs/golang/1.27.1/go/bin/go test -count=1 ./internal/model/... ./internal/logic/... ./api/...` 全部 PASS（含新增 `TestDashboardPeriodHelpersAndTrackMapping`、`TestDashboardAllDimensionsPeriodConsistency`）。
- **UI 快照与真机模拟器审图**：
  - `make ui-snapshots` 退出码 `0`，已通过 `read_file` 审阅 macOS 首页双画布、专辑/曲目详情、正在播放双栏与三栏快照；
  - `verify_ui.sh ios-sim --tab home --appearance light` / `dark` 退出码 `0`，已通过 `read_file` 审阅 iPhone 17 Pro 浅/深色首页截屏。
- **三端编译打包**：`make macos`、`make ios`、`make ipad` 均串行构建通过（退出码 `0`）。

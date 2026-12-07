# Feature Manifest: 音眸异步任务多轮步骤进度全链路（后端 + Web + Apple 三端 + 灵动岛）(2026-12-06)

## 1. 背景与目标
为 SonicLens 音眸异步分析任务（曲目多步分析、单步分析与专辑聚合分析）补全**结构化多轮步骤进度上报、单调防回退持久化、WebSocket 实时推送与全端可视化渲染**，让用户在漫长 LLM 推理期间可清晰看到当前所处步骤、模型来源、重试状态、总进度与剩余步数。

---

## 2. 核心架构变更

### 2.1 后端结构化进度事件、持久化与防回退双写 (`common/`, `core/`, `internal/`)
- **公共进度契约 (`common/types.go`, `common/enum_insight_job.go`)**：新增 `ContextKeyJobProgressReporter`、`InsightJobStepStatus`、`InsightJobStepCode`、`InsightJobStep`、`InsightJobProgressEvent`，提供 `WithInsightJobProgressReporter` 与 `ReportInsightJobProgress` 透传进度回调。
- **数据模型持久化 (`internal/model/insight_job.go`)**：扩展 `current_step_code`、`current_step`、`current_step_index`、`total_steps`、`progress` 与 `steps_json` 持久化列，并在 `AfterFind` 水合及 `CancelInsightJob` 时统一收口进度态。
- **WebSocket 广播 (`core/websocket/websocket.go`)**：扩展 `WsInsightJobData` 结构化进度字段，随 `insight_job_updated` 事件实时推送。
- **AI 引擎上报 (`core/ai/provider.go`)**：在 `multiStepAnalyzeTrack` 与 `executeStepWithRetry` 关键节点上报步骤运行、跳过、重试、降级与失败事件。
- **单调防回退调度器 (`internal/logic/insight/job_progress.go`, `service.go`, `jobs.go`)**：实现 `insightJobProgressTracker`（单调防回退 + DB/WS 双写），完整接入曲目多步/单步及专辑分析任务链路。

### 2.2 Web 前后台多轮步骤渲染 (`static/`, `templates/`, `api/`)
- 同步更新 [`api/api.md`](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/api/api.md) 接口文档，并在 [`static/admin/insight-jobs.js`](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/static/admin/insight-jobs.js)、[`static/admin/insights.js`](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/static/admin/insights.js)、[`static/admin/admin.css`](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/static/admin/admin.css)、[`templates/admin/head.html`](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/templates/admin/head.html) 与 [`templates/admin/scripts.html`](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/templates/admin/scripts.html) 接入步骤进度展示与实时刷新。

### 2.3 Apple 三端客户端与 iPhone 灵动岛 Live Activity (`soniclens-bridge/`)
- **公共模型与单调协调器 (`SoniclensCore`)**：
  - [`InsightJobModels.swift`](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/soniclens-bridge/SoniclensCore/Models/InsightJobModels.swift)：新增 `InsightJobStepStatus`、`InsightAnalysisJobStep`、`InsightJobProgressSummary`，扩展 `InsightAnalysisJob` 可选进度字段、`progressSyncToken`、`progressSummary` 及单调合并 `merged(withPrevious:)`；
  - [`InsightAnalysisCoordinator.swift`](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/soniclens-bridge/SoniclensCore/Store/InsightAnalysisCoordinator.swift)：在 `apply(...)` 消费 `job.merged(withPrevious: activeJob)`，并在 `reconcileIfNeeded` 对账分支修正 `self.activeJob ?? response.job` 引用后驱动 Live Activity 更新。
- **灵动岛与锁屏实时进度 (`SoniclensCore`, `SoniclensActivities`)**：
  - [`InsightLiveActivityAttributes.swift`](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/soniclens-bridge/SoniclensCore/Models/InsightLiveActivityAttributes.swift)、[`InsightLiveActivityManager.swift`](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/soniclens-bridge/SoniclensCore/Store/InsightLiveActivityManager.swift) 与 [`InsightJobLiveActivityWidget.swift`](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/soniclens-bridge/SoniclensActivities/InsightJobLiveActivityWidget.swift)：在 `ContentState` 透传 `currentStepLabel`、`currentStepIndex`、`totalSteps`、`progress`，并在灵动岛展开态与锁屏视图渲染步数徽标、当前步骤、百分比及进度条。
- **跨端进度视图与页面接入 (`SoniclensBridge`)**：
  - [`InsightJobProgressView.swift`](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/soniclens-bridge/SoniclensBridge/Views/Components/InsightJobProgressView.swift) 与 [`UIAccessibilityID.swift`](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/soniclens-bridge/SoniclensBridge/Testing/UIAccessibilityID.swift)：新增 `InsightJobProgressCardView` 与 `InsightJobCompactProgressStrip` 跨端复用组件并统一无障碍标识（`insightJobProgressCard` / `insightJobProgressBar` / `insightJobStepList`），并去重重试子行文案；
  - [`PlayerViewModel.swift`](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/soniclens-bridge/SoniclensBridge/ViewModels/PlayerViewModel.swift)、[`TrackDetailViewModel.swift`](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/soniclens-bridge/SoniclensBridge/ViewModels/TrackDetailViewModel.swift)、[`AlbumDetailViewModel.swift`](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/soniclens-bridge/SoniclensBridge/ViewModels/AlbumDetailViewModel.swift) 及 [`NowPlayingView.swift`](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/soniclens-bridge/SoniclensBridge/Views/NowPlayingView.swift)、[`TrackDetailView.swift`](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/soniclens-bridge/SoniclensBridge/Views/TrackDetailView.swift)、[`AlbumDetailView.swift`](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/soniclens-bridge/SoniclensBridge/Views/AlbumDetailView.swift)：暴露 `activeInsightJob` 并以 `progressSyncToken` 驱动，在正在播放页、曲目详情页、专辑详情页展示统一进度视图。

---

## 3. 验证记录
- **Go 后端与 Web**：`go test -count=1 ./common/... ./internal/model/... ./core/websocket/... ./core/ai/... ./internal/logic/insight/... ./api/...` 全部通过；Web JS `node --check` 退出码 `0`；真实音眸任务日志巡检无异常。
- **macOS 测试与离屏快照 (`soniclens-ui-verify`)**：`make ui-snapshots` 退出码 `0`；[`NowPlayingStageLayoutTests.swift`](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/soniclens-bridge/SoniclensBridgeMacTests/NowPlayingStageLayoutTests.swift) 与 [`InsightJobProgressSnapshotTests.swift`](file:///Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/sonic-lens/soniclens-bridge/SoniclensBridgeMacTests/InsightJobProgressSnapshotTests.swift) 产出的 4 张多态快照（`insight_progress_immersive_wide.png`、`insight_progress_immersive_inline.png`、`insight_progress_detail_dark.png`、`insight_progress_detail_light.png`）已通过 `read_file` 亲眼审图确认排版、截断与对比度正常。
- **iOS 与 iPadOS 跨平台构建**：串行执行 `make ios` 与 `make ipad` 均以退出码 `0` 通过。

# Feature Manifest (2026-12-07)

## 特性名称
**NeoDB 独立 Go SDK (`neodb-go`) 抽离与专辑音眸中文外部上下文及人工预审闭环**

## 演进总览
围绕专辑级深度分析缺少中文背景、厂牌脉络与真实社区共识的问题，分三阶段完成全链路基础设施建设：
1. **Phase 1（独立 SDK 抽离与博客复用）**：
   - 新建独立零外部依赖 Go SDK 仓库 `github.com/vincentchyu/neodb-go`（`v0.1.0`），提供免 Token 公开检索（`Search`、`GetAlbum`、`GetItemDetail`、`ListItemPosts`、`FetchByURL`、`ListItemCollections`、`GetSimilarItems`）与需 Token 的个人 Shelf 同步（`ListMyShelf`、`ListAllMyShelf`、`ListUserShelf`）。
   - 内置 `Item.LocalizedTitleZH()` / `LocalizedDescriptionZH()` 多语言优先提取与 `Post.ExtractComment()` / `ExtractReview()` / `ExtractRating()` 无 HTML 噪声结构化提纯。
   - 博客仓库 `vincentchyu.github.io` 的 `internal/neodb` 无感迁移复用 `neodb-go@v0.1.0`，保持静态 JSON 输出契约 100% 兼容。
2. **Phase 2（SonicLens 持久化基建、消歧服务与 REST API）**：
   - `config/config.go` 新增 `NeoDBConfig`（支持 `NEODB_BASE_URL` / `NEODB_API_TOKEN` / `NEODB_TIMEOUT_SECONDS` 与 `excludeHandles`）。
   - `core/neodb/client.go` 接入 `telemetry.WrapHTTPClient` 并提供 `ExtractAlbumUUID`。
   - `internal/model/album_neodb.go` 新增 `album_neodb` 持久化快照表与 DAO，独立于 `album` 主表与客户端轻量索引 `track_index`。
   - `internal/logic/neodb/service.go` 实现 `SearchCandidates`（`album.Name` + `artist album` 双路去重检索与多维消歧打分，降权致敬/翻唱条目）、`BindAlbum` / `RefreshAlbum` / `UnbindAlbum` 生命周期以及 `BuildContextPreview`（自动过滤含 `by：soniclens` / `by: soniclens` 及 `excludeHandles` 的自引用评价并统计 `filtered_self_count`）。
   - `api/album_neodb.go` & `api/api.md` 挂载并记录 6 个专辑级 NeoDB 管理与预审路由。
3. **Phase 3（专辑音眸上下文注入与 Web 后台预审交互）**：
   - `core/ai/provider.go` & `core/ai/agent_insight_album.go` 扩展 `AlbumAnalysisRequest.ExternalContext` 与专用系统提示段（定位为背景与共识辅助参考，避免复述或把主观短评当定论）。
   - `internal/model/insight_job.go` 新增 `external_context_json`，`internal/logic/insight/neodb_context.go` 实现 `auto` / `custom` / `disabled` 三模式上下文裁剪（简介 ≤ 1200 字、短评 ≤ 200 字、长评 ≤ 600 字）与静默降级策略，并写入 `album_insight.metadata["external_context"]` 溯源。
   - `api/server.go` (`POST /api/insight-jobs`) 支持可选 `external_context_options`。
   - `templates/admin/modals.html`、`static/admin/insights.js`、`static/admin/admin.css` 新增专辑详情「NeoDB 上下文」可折叠预审面板（搜索/链接直接绑定、自动/自定义勾选/禁用模式切换、短评/长评多选与溯源徽标展示）。
4. **单曲音眸轻量复用（本地只读）**：
   - `core/ai/provider.go` & `core/ai/agent_insight_track.go` 新增 `TrackAlbumContext`，仅在 Step 3（深度总结）与单步模式注入所属专辑发行日期、厂牌、前 8 个标签与截断简介（≤ 550 字），严格排除 Step 1/Step 2 与社区短评，防整专同质化；
   - `internal/logic/insight/neodb_context.go` 实现 `resolveTrackAlbumContext` 零网络仅读本地 `album_neodb` 快照并写入 `track_insight.metadata["album_context"]`。

## 涉及关键文件
- 独立仓库：`/Users/vincent/Developer/code/go_code/src/github.com/vincentchyu/neodb-go/` (`v0.1.0`)
- 博客仓库：`/Users/vincent/Sites/vincentchyu.github.io/internal/neodb/{client.go,models.go,normalize.go}`
- SonicLens 后端：
  - `config/config.go`
  - `core/neodb/{client.go,client_test.go}`
  - `core/ai/{provider.go,agent_insight_album.go,agent_insight_album_test.go}`
  - `internal/model/{init.go,album_neodb.go,album_neodb_test.go,insight_job.go,insight_job_test.go}`
  - `internal/logic/neodb/{service.go,service_test.go}`
  - `internal/logic/insight/{service.go,jobs.go,neodb_context.go,neodb_context_test.go}`
  - `api/{server.go,album_neodb.go,album_neodb_test.go,api.md}`
- SonicLens Web 后台：
  - `templates/admin/modals.html`（重构专辑详情为 `专辑详情` | `NeoDB 资料` | `音眸专辑` 3 Tab）
  - `static/admin/insights.js`
  - `static/admin/admin.css`
- Apple 三端客户端（`soniclens-bridge`）：
  - `SoniclensCore/Models/AlbumDetailModels.swift` & `SoniclensCore/Networking/Endpoints.swift`
  - `SoniclensBridge/ViewModels/AlbumDetailViewModel.swift`
  - `SoniclensBridge/Views/AlbumDetailView.swift`（语义融合至 Hero 元信息、可折叠专辑简介卡、精选乐迷短评卡与音眸溯源弱胶囊，未绑定时静默隐藏）
  - `SoniclensBridge/Testing/UIAccessibilityID.swift`
  - `SoniclensBridgeMacTests/AlbumNeoDBSectionSnapshotTests.swift`

# 多 Bucket 对象存储、同源媒体代理、多源艺人头像与艺术家画廊/详情闭环

- **日期**：2026-12-30
- **影响范围**：`config/`、`common/`、`core/objectstorage/`、`core/deezer/`、`core/fanarttv/`、`api/media_proxy.go`、`api/server.go`、`api/admin_catalog.go`、`internal/logic/artistprofile/`、`internal/logic/admin/`、`internal/model/admin_artist_detail_dao.go`、`static/admin/`、`soniclens-bridge/`

## 背景与目标

1. 历史单 Bucket 对象存储配置无法清晰隔离专辑封面与艺人头像物理桶，且浏览器/局域网 `.local` 客户端访问对象存储易受回环地址（`127.0.0.1:9000`）裂图影响。
2. 艺人头像来源此前仅接入 Last.fm，覆盖率有限；同时缺乏面向客户端的艺术家轻量公开详情接口与 SwiftUI 艺术家画廊/详情浏览体验。
3. 在补齐上述能力的同时，修复 `BuildPublicURLWithBase` 未放行 `/static/` 导致演示种子封面/头像裂图的问题，以及 `MacPlaybackOverlayHostView` 缺少 `navigationCoordinator` 环境对象引发的崩溃。

## 核心改动

### 1. 多 Bucket 对象存储与同源只读媒体反向代理
- **`config/config.go` & `config/config.yaml.example`**：`ObjectStorageConfig` 改为 `buckets`（`NormalizedBuckets()` 清洗保序去重），支持 `album` / `artist` 等独立物理 bucket 平权按 `<bucket>/<object_path>` 寻址；新增 `common/enum_object_bucket.go`。
- **`core/objectstorage/s3_provider.go`**：
  - `BuildOriginalObjectKey(bucket, seed)` 显式接收物理 bucket；
  - 新增 `ResolvePublicBaseURL`、`BuildPublicURL` 与 `BuildPublicURLWithBase`：空值、`data:`、`blob:`、**`/static/` 主服务静态资源**与非回环绝对 URL 原样返回；历史固化回环绝对 URL 仅在配置非回环公开 origin 时替换 origin。
- **`api/media_proxy.go` & `api/server.go`**：新增 `registerMediaProxyRoutes`，基于 `buckets` 自动注册只读 `GET`/`HEAD /{bucket}/*filepath` 反向代理，解决 `.local`/局域网访问裂图；保留 `r.Static("/static/seed", "./static/seed")` 托管演示种子资源。
- **单测**：`config/objectstorage_config_test.go`、`core/objectstorage/s3_provider_test.go`、`api/media_proxy_test.go`。

### 2. 多源艺人头像接入（Last.fm / Deezer / Fanart.tv）
- 新增 `core/deezer/`、`core/fanarttv/` 客户端与 `common/enum_avatar_source.go`。
- `internal/logic/artistprofile/avatar_providers.go` 统一多源头像预览、拉取与溯源封装；补齐 `avatar_sources_test.go` 与 `candidates_sort_test.go`。

### 3. 艺术家公开详情接口与 Admin 艺术家详情页
- **后端**：
  - 新增 `GET /api/artist-profiles/detail?name=...`（Redis 缓存 2 分钟），由 `internal/logic/artistprofile/public_detail.go` 返回统计、别名、关联专辑与热门曲目（支持已确认别名反查）。
  - `GET /api/artist-profiles` 支持 `missing_avatar` 筛选；新增 `internal/model/admin_artist_detail_dao.go`。
- **Web Admin**：新增 `static/admin/pages/artist_detail.js`、`static/admin/core/artist_nav.js` 与 `static/admin/core/album_nav.js`；[`static/admin/core/format.js`](../../static/admin/core/format.js) 增强回环地址归一化并保持 `/static/` 原样透传。

### 4. Bridge 客户端艺术家画廊/详情与崩溃修复
- 新增 `ArtistGridView`、`ArtistDetailView`、`ArtistDetailModels` 及对应快照测试（`ArtistGridSnapshotTests`、`ArtistDetailSnapshotTests`）；`SonicNavigationMeta.Destination` 新增 `.artists`。
- **崩溃修复（`SoniclensBridgeMac-2026-12-30-161945.ips`）**：[`AppLayoutView.swift`](../../soniclens-bridge/SoniclensBridge/Views/AppLayoutView.swift) 中 `.background(MacPlaybackOverlayHostView(...))` 原先挂在 `.environmentObject(navigationCoordinator)` 之后，导致在正在播放界面点击专辑名跳转时触发 `EnvironmentObject.error()` SIGTRAP；已为 `MacPlaybackOverlayHostView` 显式补注入 `.environmentObject(navigationCoordinator)`。

## 验证记录

- `go test -count=1 ./core/objectstorage/... ./internal/logic/artistprofile/... ./api -run 'TestBuildPublicURL|TestMediaProxy'` 通过（涵盖 `/static/seed/covers/album_4645.jpg` 与 `/static/seed/avatars/artist_1.jpg` 在配置 CDN 域名时原样返回）。
- 崩溃报告 `SoniclensBridgeMac-2026-12-30-161945.ips` 已通过调用栈定位并完成最小修复（`AppLayoutView.swift`）。

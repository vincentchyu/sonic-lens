# Last.fm 艺术家头像自动补齐

## 背景

后台「艺术家档案」页长期依赖人工上传头像，缺头像的热门艺术家需要逐个手动找图。Last.fm
`artist.getInfo` 支持直接传 `mbid` 精确拉取艺术家多尺寸头像，适合做半自动补齐。

## 改动

### Last.fm 客户端扩展（core/lastfm）
- `client.go` 新增 `ArtistGetInfo`（artist.getInfo，mbid 优先）与 `ArtistSearch`（artist.search），
  复用现有 `doRequest` 签名/重试/超时链路；新增 `ArtistGetInfoResult` / `ArtistSearchResult` XML 结构。
- `lastfm.go` 新增包级 `FetchArtistImages`（过滤空 URL，返回全部尺寸候选 + 原始结构）与
  `SearchArtistMBID`（取匹配度最高且有 MBID 的候选），沿用 `startClientSpan` 埋点与中文日志。

### 业务编排（internal/logic/artistprofile）
- `Service` 新增 `PreviewLastfmAvatars`（预览候选尺寸 + 溯源 JSON，不入库）、
  `FetchAvatarFromLastfm`（选尺寸 → 下载校验 image/* → 转存对象存储 → 写档案）、
  `BatchFetchAvatarFromLastfm`（串行批量，单条失败不中断）。
- MBID 策略：档案已有值优先；缺失时 artist.search 检索，档案存在则仅回写空值 MBID，
  档案不存在则先建档携带 MBID。
- 已有头像（avatar_object_key 非空）的档案返回 `skipped_existing`，绝不覆盖；换图仍走手动上传。
- Last.fm 与图片下载通过包级变量注入（`lastfmFetchArtistImages` 等），单测可 stub。

### 数据模型与迁移
- `artist_profile` 新增 `avatar_source_meta` TEXT 列，保存最近一次外部拉取的原始响应 JSON 供溯源；
  迁移脚本 `migrations/20261229_artist_profile_avatar_source_meta.sql`。
- `upsertArtistProfileTx` 的 `artist_mbid` 改为「传入非空才覆盖」，防止头像更新链路清空人工维护的 MBID。
- 新增 DAO：`GetArtistProfileByNormalizedKey`、`UpdateArtistProfileMBID`（仅空值回填）、
  `UpdateArtistProfileAvatar`。

### API 层（api/admin_catalog.go）
- `POST /api/admin/artist-profiles/lastfm-avatar/preview`：返回候选尺寸列表与溯源 JSON。
- `POST /api/admin/artist-profiles/lastfm-avatar/fetch`：按尺寸补齐单个艺术家头像。
- `POST /api/admin/artist-profiles/lastfm-avatar/fetch-batch`：串行批量，返回逐条
  `fetched` / `skipped_existing` / `failed` 结果。
- 写操作后失效 `api:/api/artist-profiles*` 与仪表盘热门艺术家缓存。

### 后台前端（static/admin/pages/artists.js）
- 资料表行操作新增「Last.fm 头像」按钮：弹窗预览全部尺寸候选（缩略图点选），展示溯源 JSON，
  选定后保存。
- 候选区新增「Last.fm 批量补齐」按钮：对缺头像候选串行补齐（自动选最大尺寸），toast 汇总
  成功/跳过/失败数。

## 影响范围
- `core/lastfm/client.go`、`core/lastfm/lastfm.go`、`core/lastfm/client_test.go`
- `internal/logic/artistprofile/service.go`、`internal/logic/artistprofile/lastfm_avatar_test.go`（新增）
- `internal/model/artist_profile.go`、`internal/logic/admin/catalog_service.go`、`internal/logic/admin/service.go`
- `api/admin_catalog.go`、`api/api.md`、`static/admin/pages/artists.js`
- `migrations/20261229_artist_profile_avatar_source_meta.sql`（新增）

## 验收关注
- 单测覆盖：多尺寸解析、空 URL 过滤、搜索未命中、已有头像跳过、MBID 回写与建档、批量不中断。
- 手工验收：后台对缺头像艺人预览选图保存，确认对象存储出现 `artist/v1/originals/...` 对象，
  首页热门艺术家头像渲染正常，`avatar_source_meta` 可查原始 JSON。

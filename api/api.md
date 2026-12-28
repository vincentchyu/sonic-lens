# SonicLens 前端重构基线 API 盘点（后端稳定版）

> 盘点来源：`api/server.go` 当前全部路由（含页面、API、WebSocket、健康检查）
> 
> 目标：为前端重构提供“功能域 -> 接口 -> 后端能力”的完整映射。

## 1. 接口总览

- HTTP 路由总数：`60`
- 其中 API 路由（`/api/*`）：`54`
- 页面路由：`4`（`/`、`/admin`、`/lyrics-live`、`/playCounts`）
- 实时路由：`1`（`/ws`）
- 健康检查：`1`（`/health`）
- 封面二进制路由：`1`（`/api/artwork/:key`）
- 静态资源路由（`r.StaticFile` / `r.Static`）：`11`（10 个显式文件 + admin 拆分资源目录）

## 2. 全量接口文档（按前端功能域）

## 2.1 页面与静态资源

| 功能 | 方法 | 路径 | 主要用途 | 主要后端链路 |
|---|---|---|---|---|
| 后台总入口 | GET | `/`、`/admin` | 渲染 `templates/admin.html`，并组合 `templates/admin/*.html` 局部模板；`/` 保留历史入口，`/admin` 作为语义化别名 | Gin + Go template |
| 全屏歌词页 | GET | `/lyrics-live` | 渲染 `templates/pages/lyrics_live.html` | Gin + Go template |
| 播放统计页 | GET | `/playCounts` | 渲染 `templates/pages/track_play_counts.html`，HTML/JSON 双态播放统计 | `trackService.GetTrackPlayCounts` |
| 静态资源 | GET | `/static/*`（10 个显式文件 + `/static/admin/*` + `/static/seed/*`） | 前端脚本、样式、Logo、Admin 入口拆分 CSS/JS、演示种子封面头像 | `r.StaticFile` / `r.Static` |

## 2.2 专辑封面（Artwork）

| 功能           | 方法 | 路径                   | 核心参数                                                                                           | 返回                                              | 缓存          | 后端关联                                                                                             |
|----------------|------|------------------------|----------------------------------------------------------------------------------------------------|---------------------------------------------------|---------------|------------------------------------------------------------------------------------------------------|
| 封面解析       | GET  | `/api/artwork/resolve` | `album_id/albumID`, `albumArtist`, `artist`, `album`, `albumSubtitle/album_subtitle`, `artworkKey` | `exists`, `cover_art_url`, `cover_art_object_key` | Redis 10m     | `artworklogic.Service.Resolve` -> `model.GetAlbum/GetAlbumByArtistNameAndSubtitle` + `objectstorage` |
| 封面二进制读取 | GET  | `/api/artwork/:key`    | `:key`                                                                                             | 图片流                                            | 浏览器缓存 1h | `core/artwork.DefaultStore.Get`                                                                      |

## 2.3 曲目与资料库核心

| 功能 | 方法 | 路径 | 核心参数 | 返回 | 缓存 | 后端关联 |
|---|---|---|---|---|---|---|
| 曲目播放统计列表 | GET | `/api/track-play-counts` | `limit`, `offset`, `keyword`, `format` | JSON 或 HTML | 无 | `trackService.GetTrackPlayCounts` -> `model.GetTracks` |
| 曲目身份查询 | GET | `/api/track` | `artist`, `album`, `trackName`, `trackNumber`, `discNumber` | 曲目详情 + `album_id` | Redis 1m | `trackService.GetTrackByIdentity` + `GetTrackAlbumByTrackID` |
| 最近播放记录 | GET | `/api/recent-plays` | `limit` | 播放流水列表，新增 `cover_art_path` 便于客户端直接渲染封面 | 无 | `trackService.GetRecentPlayRecords` |
| 周/月维度统计 | GET | `/api/track-play-counts/period` | `limit`, `offset`, `period`, `keyword` | 曲目统计列表 | 无 | `trackService.GetTrackPlayCountsByPeriod` |
| 专辑详情（含曲目） | GET | `/api/albums/:id` | `:id` | `AlbumDetail`（含 `tracks[].has_insight`） | Redis 2m | `trackService.GetAlbumDetail` -> `model.GetAlbumWithTracks` |
| 专辑聆听时间分析 | GET | `/api/albums/:id/listening-stats` | `:id` | `AlbumListeningStats`（首末次播放、12个月脉冲、24小时分桶、最近记录） | 无 | `trackService.GetAlbumListeningStats` -> `model.GetAlbumListeningStats` |
| 专辑列表 | GET | `/api/albums` | `limit`, `offset`, `keyword`, `genre` | `albums`, `total` | 无 | `trackService.GetAlbums` / `genreService.GetAlbumsByGenre` |
| 流派关联专辑 | GET | `/api/genres/:name/albums` | `:name` (英文流派名), `limit`, `offset`, `sort` | `genre`, `genre_zh`, `albums`, `total` | Redis 5m | `genreService.GetAlbumsByGenre` + `GetAlbumsByGenreCount` |
| 流派权威列表（分页/检索） | GET | `/api/genres` | `limit`, `offset`, `keyword`, `sort` | `genres[]`, `total`, `limit`, `offset` | 无 | `genreService.GetAllGenresWithFilter` |
| 新建流派 | POST | `/api/genres` | `name` (必填且非中文), `name_zh` | `status`, `message`, `genre` | 无 | `genreService.CreateGenre` + `GenreCache.RefreshFromDB` |
| 修改流派 | PUT | `/api/genres/:id` | `:id`, `name`, `name_zh` | `status`, `message`, `genre` | 无 | `genreService.UpdateGenre` + `GenreCache.RefreshFromDB` |
| 删除流派 | DELETE | `/api/genres/:id` | `:id` | `status`, `message` | 无 | `genreService.DeleteGenre` + `GenreCache.RefreshFromDB` |
| 全量流派对账与重算 | POST | `/api/genres/reconcile` | 无 | `status`, `message` | 无 | `model.ReconcileGenrePlayCounts` + `GenreCache.RefreshFromDB` |
| 流派归因沙盒测试 | POST | `/api/genres/resolve-test` | `raw_genre` | `segment`, `canonical_eng`, `canonical_zh`, `is_matched`, `normalized` | 无 | `genreService.ResolveGenreTest` |
| 资料库增量同步 | GET | `/api/library/sync` | `since_version` | `sync_version`, `albums[].has_insight`, `albums[].original_release_date`, `tracks[].has_insight`, `deleted_*_ids` | 无 | `trackService.GetLibrarySyncDelta` -> `model.GetLibrarySyncDelta` |
| 人工解除专辑关联 | POST | `/api/track-album/unlink` | `track_id`, `album_id` | `status` | 无 | `trackService.DeleteTrackAlbumLink` |

## 2.4 Dashboard 统计分析

| 功能               | 方法 | 路径                                   | 核心参数                                                      | 返回                                                                                                                  | 后端关联                                                                        |
|--------------------|------|----------------------------------------|---------------------------------------------------------------|-----------------------------------------------------------------------------------------------------------------------|---------------------------------------------------------------------------------|
| 核心统计卡片       | GET  | `/api/dashboard/stats`                 | 无                                                            | 总播放/曲目/艺人/专辑                                                                                                 | `trackService.GetTotalPlayCount/GetTrackCounts/GetArtistCounts/GetAlbumCounts`  |
| 趋势（日+小时）    | GET  | `/api/dashboard/trend`                 | `range`(7/30/90/365)                                          | `daily`, `hourly`                                                                                                     | `GetPlayTrendByDays`，失败回退 `GetRecentPlayRecordsByDays`                     |
| 热门艺人（播放）   | GET  | `/api/dashboard/top-artists/plays`     | `limit`, 可选 `days`(0=全历史/7/30/90/365)                    | 艺人榜（含 `rank`、`play_count`，可选 `avatar_url/avatar_object_key/avatar_mime`）                                    | `GetTopArtistsByPlayCountByDays`                                                |
| 热门艺人（曲目数） | GET  | `/api/dashboard/top-artists/tracks`    | `limit`, 可选 `days`(0=全历史/7/30/90/365)                    | 艺人榜（含 `rank`、`track_count`，可选 `avatar_url/avatar_object_key/avatar_mime`）                                   | `GetTopArtistsByTrackCountByDays`                                               |
| 艺术家资料列表     | GET  | `/api/artist-profiles`                 | `limit`, `offset`, `keyword`, 可选 `missing_avatar`(1/true)   | `items`, `total`                                                                                                      | `artistprofilelogic.Service.ListProfilesWithFilter`                             |
| 艺术家详情（客户端） | GET  | `/api/artist-profiles/detail`          | `name`（艺术家名或已确认别名）                                | 轻量详情：头像、MBID、`stats`、生效别名、关联专辑与 Top 20 曲目（未建档时自动从曲库聚合）                             | `artistprofilelogic.Service.GetPublicDetail`                                    |
| 热门艺术家候选     | GET  | `/api/artist-profiles/top-artists`     | `limit`(默认100，最大500)，可选 `keyword` 全库检索            | `items[]`（兼容名称数组）与 `candidates[]`（含建档/头像/MBID 状态及统计）；已确认且适用于曲目艺术家的别名折叠到规范名 | `artistprofilelogic.Service.ListTopArtistCandidates` / `SearchArtistCandidates` |
| 艺术家头像上传     | POST | `/api/artist-profiles/avatar`          | `artist_name`, `data`(data URL/base64)                        | `profile`                                                                                                             | `artistprofilelogic.Service.UploadAvatar` + `objectstorage`                     |
| 来源播放占比       | GET  | `/api/dashboard/play-counts-by-source` | 可选 `days`(0=全历史/7/30/90/365)                             | source->count                                                                                                         | `GetPlayCountsBySourceByDays`                                                   |
| 热门专辑           | GET  | `/api/dashboard/top-albums`            | `days`(7/30/90/365), `limit`                                  | 专辑榜（含 `album_id`、封面字段）                                                                                     | `GetTopAlbumsByPlayCount`                                                       |
| 热门曲目           | GET  | `/api/dashboard/top-tracks`            | `days`(0=all/7/30/90/365), `limit`                            | 曲目榜（基于 `track_rank_stat`，含 `track_id`、封面字段、`rank`）                                                     | `GetTopTracksByPlayCount`                                                       |
| 热门流派           | GET  | `/api/dashboard/top-genres`            | `limit`(默认 50，最大 100), 可选 `days`(0=全历史/7/30/90/365) | TopGenre 列表（含 `rank`）                                                                                            | `genreService.GetTopGenresWithDetailsByDays`                                    |

## 2.5 AI 解析、异步任务与歌词

| 功能 | 方法 | 路径 | 核心参数 | 返回 | 缓存 | 后端关联 |
|---|---|---|---|---|---|---|
| 可用平台列表 | GET | `/api/ai-models` | 无 | `platforms` | Redis 默认 5m | `insightService.GetAvailableAIPlatforms` |
| 平台模型列表 | GET | `/api/ai-models/:platform/models` | `:platform` | `models` | 无 | `insightService.GetPlatformModels` |
| 创建音眸异步任务 | POST | `/api/insight-jobs` | `target_type(track/album)`, 曲目身份或 `album_id`, `provider`, `model`, `client_platform`, 可选 `external_context_options`（`mode: auto\|custom\|disabled`, `include_description`, `include_meta`, `selected_comment_ids[]`, `selected_review_ids[]`） | `job`, `existing`；`job` 含 `progress`、`current_step`、`current_step_index`、`total_steps`、`steps[]` 等多轮进度字段，终态会携带 `result_insight_id` | 无 | `insightService.CreateInsightJob` -> `model.CreateInsightJob` + 后台 `GetOrCreateTrackInsight/GetOrCreateAlbumInsight` |
| 查询音眸任务列表 | GET | `/api/insight-jobs` | `limit`, `offset`, `keyword`, `status`, `analysis_target_type` | `jobs`（每项含 `progress`、`current_step`、`current_step_index`、`total_steps`、`steps[]`）, `total` | 无 | `insightService.ListInsightJobs` -> `model.ListInsightJobs` |
| 查询音眸任务状态 | GET | `/api/insight-jobs/:id` | `:id` | `job`（含结构化多轮步骤进度 `steps[]`）, `call_logs`；终态优先通过 `result_insight_id` 闭环读取正文，并返回关联调用流水 | 无 | `insightService.GetInsightJob` + `insightService.GetInsightJobCallLogs` |
| 取消音眸任务 | POST | `/api/insight-jobs/:id/cancel` | `:id` | `job` | 无 | `insightService.CancelInsightJob` -> `model.CancelInsightJob` |
| 删除音眸任务 | DELETE | `/api/insight-jobs/:id` | `:id` | `status` | 仅 `failed` / `canceled` | `insightService.DeleteInsightJob` -> `model.DeleteInsightJob`（同步清理关联 `llm_call_logs`） |
| 重试音眸任务 | POST | `/api/insight-jobs/:id/retry` | `:id` | `job`, `existing` | 无 | `insightService.RetryInsightJob` -> `insightService.CreateInsightJob` |
| 上报 Live Activity token | POST | `/api/insight-jobs/:id/live-activity-token` | `:id`, `token` | `job` | 无 | `insightService.UpdateInsightJobLiveActivityToken` -> `model.UpdateInsightJobLiveActivityToken` |
| 仅读取解析结果 | GET | `/api/track-insight` | `artist`, `album`, `track`, `trackNumber`, `discNumber` | `insights`, `recommended_insight_id` | Redis 1m | `insightService.GetInsightOnly` -> `model.GetTrackInsightsByLookup` |
| 生成/刷新解析（已废弃） | POST | `/api/track-insight` | 无 | `410 Gone`（统一收口至 `POST /api/insight-jobs`） | 无 | 返回 `DEPRECATED_USE_INSIGHT_JOBS` |
| 流式解析 SSE（已废弃） | GET | `/api/track-insight-stream` | 无 | `410 Gone`（统一升级为 `POST /api/insight-jobs` + WS） | 无 | 返回 `DEPRECATED_USE_INSIGHT_JOBS` |
| 仅读取专辑解析结果 | GET | `/api/album-insight` | `albumID` | `insights`, `recommended_insight_id` | Redis 1m | `insightService.GetAlbumInsightOnly` -> `model.GetAlbumInsightsByLookup` |
| 生成/刷新专辑解析（已废弃） | POST | `/api/album-insight` | 无 | `410 Gone`（统一收口至 `POST /api/insight-jobs`） | 无 | 返回 `DEPRECATED_USE_INSIGHT_JOBS` |
| 曲目解析反馈 | POST | `/api/track-insight/:id/feedback` | `:id`, `score`, `comment`, `reason_codes[]`（`不准确/太空泛/不贴合歌曲/专辑/缺少关键信息/结构混乱/其他`）, `section_key`, `source_platform` | `status` | 无 | `insightService.RecordFeedback` -> `track_insight_feedbacks` |
| 专辑解析反馈 | POST | `/api/album-insight/:id/feedback` | `:id`, `score`, `comment`, `reason_codes[]`（`不准确/太空泛/不贴合歌曲/专辑/缺少关键信息/结构混乱/其他`）, `section_key`, `source_platform` | `status` | 无 | `insightService.RecordAlbumFeedback` -> `album_insight_feedbacks` |
| 解析反馈摘要 | GET | `/api/insights/:id/feedback-summary` | `:id`, `analysis_target_type`(`track`/`album`) | `like_count`, `dislike_count`, `latest_feedback`, `latest_negative_feedback`, `top_reason_codes`, `has_feedback` | 无 | `insightService.GetInsightFeedbackSummary` |
| 解析反馈历史 | GET | `/api/insights/:id/feedback-history` | `:id`, `analysis_target_type`(`track`/`album`), `limit` | `feedbacks` | 无 | `insightService.GetInsightFeedbackHistory` |
| 解析历史版本清单 | GET | `/api/insights/:id/history` | `:id`, `analysis_target_type`(`track`/`album`), `limit` | `insights`, `total`, `limit`, `offset`, `analysis_target_type`, `recommended_insight_id` | 无 | `insightService.GetInsightHistory` |
| 解析列表后台 | GET | `/api/insights/all` | `limit`, `offset`, `keyword`, `analysis_target_type`(`track`/`album`) | `insights`, `total` | 无 | `insightService.GetAllInsights` |
| 切换解析状态 | POST | `/api/insights/:id/toggle-status` | `:id`, `analysis_target_type`(`track`/`album`) | `status` | 无 | `insightService.ToggleInsightStatus` |
| 解析详情 | GET | `/api/insights/:id` | `:id`, `analysis_target_type`(`track`/`album`) | 单条 insight | 无 | `insightService.GetInsightDetail` |
| 删除解析及流水 | DELETE | `/api/insights/:id` | `:id`, `analysis_target_type`(`track`/`album`) | `status` | 无 | `insightService.DeleteInsight`（同步清理关联 `llm_call_logs`） |
| 解析调用日志 | GET | `/api/insights/:id/logs` | `:id`, `analysis_target_type`(`track`/`album`) | `logs` | 无 | `insightService.GetInsightCallLogs` -> `llm_call_log` |
| 专辑调用日志（兼容旧入口） | GET | `/api/album-insights/:id/logs` | `:id` | `logs` | 无 | `insightService.GetAlbumCallLogs` -> `llm_call_log` |
| 解析反馈列表 | GET | `/api/insights/:id/feedbacks` | `:id`, `analysis_target_type`(`track`/`album`，默认 `track`) | `feedbacks` | 无 | `insightService.GetTrackInsightFeedbacks` / `GetAlbumInsightFeedbacks` |
| 专辑反馈列表（兼容旧入口） | GET | `/api/album-insights/:id/feedbacks` | `:id` | `feedbacks` | 无 | `insightService.GetAlbumInsightFeedbacks` |
| 歌词获取 | GET | `/api/track-lyrics` | `artist`, `album`, `track`, `trackNumber`, `discNumber`, `force` | `lyrics`, `has_lrc`, `status`（`ready` / `pending` / `not_found` / `failed`）；命中 DB 返回 `200 ready`，未命中立即单飞异步抓取并返回 `202 pending` | Redis 5m（仅 `ready` 且非 `force` 缓存） | `insightService.GetLyricsAsync` -> `track_lyrics` + 后台 provider 回源 + WS `track_lyrics_updated` |

## 2.6 Pending Albums（待归因专辑工作台）

| 功能 | 方法 | 路径 | 核心参数 | 返回 | 后端关联 |
|---|---|---|---|---|---|
| 待归因分组 | GET | `/api/pending-albums` | `limit`, `offset`, `filter` (`all`/`uncreated`/`created`), `keyword`, `sort` (`priority`/`latest_play`/`play_count`) | `groups`, `total`, `limit`, `offset` | `pendingAlbumService.GetPendingAlbumGroupsPageWithOptions` |
| 创建/获取工作项 | POST | `/api/pending-albums/work-items` | `identity_key` | work item | `CreateOrGetPendingAlbumWorkItem` |
| 工作项列表 | GET | `/api/pending-albums/work-items` | `limit`, `offset`, `keyword`, `status_group` | `items`, `total` | `ListWorkItems` |
| 工作项详情 | GET | `/api/pending-albums/work-items/:id` | `:id` | detail（含冻结上下文） | `GetPendingAlbumWorkItemDetail` |
| 刷新冻结上下文 | POST | `/api/pending-albums/work-items/:id/refresh-context` | `:id` | 最新 detail | `RefreshPendingAlbumWorkItemContext` + detail 读取 |
| MB 候选搜索 | GET | `/api/pending-albums/work-items/:id/musicbrainz/candidates` | `:id` | candidates | `SearchPendingAlbumMBReleases` -> `core/musicbrainz` |
| 绑定 MB 发行版 | POST | `/api/pending-albums/work-items/:id/musicbrainz/link` | `:id`, `release_mb_id`, `mbid` | `status` | `LinkPendingAlbumMBRelease` |
| 深度维护执行 | POST | `/api/pending-albums/work-items/:id/deep-maintenance` | `:id` | `status`, `report` | `DeepMaintainPendingAlbumWorkItem` -> 事务编排 + Replay + 收藏补写 |
| 手动维护执行 | POST | `/api/pending-albums/work-items/:id/manual-maintenance` | `:id`, `manual_album`（含 `album_subtitle`, `release_type`, `original_release_date`）, `manual_tracks[]` | `status`, `report` | `ManualMaintainPendingAlbumWorkItem` -> 统一维护骨架 + Replay + 收藏补写 |

## 2.7 MusicBrainz 维护（专辑级）

| 功能 | 方法 | 路径 | 核心参数 | 返回 | 缓存 | 后端关联 |
|---|---|---|---|---|---|---|
| 搜索并缓存候选 | GET | `/api/musicbrainz/search-releases/:album_id` | `:album_id` | `status` | 无 | `musicbrainzService.SearchAndCacheReleases` |
| 读取候选缓存 | GET | `/api/musicbrainz/candidates/:album_id` | `:album_id` | candidates | Redis 10m | `musicbrainzService.GetReleasesByAlbumID` |
| 绑定专辑与 MBID | POST | `/api/musicbrainz/link-album` | `album_id`, `release_mb_id`, `mbid` | `status` | 无 | `musicbrainzService.LinkAlbumToMBID` |
| 专辑深度维护 | POST | `/api/musicbrainz/deep-maintenance/:album_id` | `:album_id` | `status` | 无 | `musicbrainzService.DeepingMaintenance` |
| 正式专辑精选预审 | GET | `/api/albums/:id/musicbrainz/preview` | `:id`, `release_mb_id`, `mbid`, `force_refresh` | `preview`（含侧边栏对比） | 无 | `pendingAlbumService.PreviewAlbumMBMaintenance` |
| 正式专辑应用精选维护 | POST | `/api/albums/:id/musicbrainz/apply-maintenance` | `:id`, `manual_album`, `manual_tracks[]` | `status` | 无 | `pendingAlbumService.ApplyAlbumMBMaintenance` -> 同步更新 track 与 track_album（含 mb_recording_id 写回） |
| 正式专辑精选微调草稿保存 | POST | `/api/albums/:id/musicbrainz/draft` | `:id`, `draft_payload` | `status` | 无 | `pendingAlbumService.SaveAlbumStagingDraft` -> 持久化至 `pending_album_work_item.staging_draft_json` |

### 2.7.1 NeoDB 中文资料与社区上下文（专辑级）

| 功能 | 方法 | 路径 | 核心参数 | 返回 | 缓存 | 后端关联 |
|---|---|---|---|---|---|---|
| 读取已绑定 NeoDB 资料 | GET | `/api/albums/:id/neodb` | `:id` | `bound`, `data`（含中文简介、厂牌、评分、分布、标签、`listened_marked_at` 本地确认状态） | 无 | `neodbService.GetAlbumNeoDB` -> `model.GetAlbumNeoDBByAlbumID` |
| 搜索并消歧排序候选 | GET | `/api/albums/:id/neodb/candidates` | `:id`, `q`(可选) | `candidates[]`（含评分、匹配分 `score` 与理由）；配置 NeoDB Token 时附加 `marked_listened`/`my_mark_shelf_type`/`my_marked_at` 个人标记状态并将已标记「已完成」的候选置顶，未配置 Token 或查询失败时静默降级不置顶 | 无 | `neodbService.SearchCandidates` -> `neodb-go.Search` + `GetMyMarksByItems` |
| 绑定 NeoDB 专辑条目 | POST | `/api/albums/:id/neodb/bind` | `:id`, `neodb_uuid` 或 `neodb_url` | `bound`, `data`；专辑已锁定 (sync_status=4) 时返回 `ErrAlbumLocked` | 无 | `neodbService.BindAlbum` -> `neodb-go.GetAlbum` + `model.UpsertAlbumNeoDB` |
| 刷新 NeoDB 资料快照 | POST | `/api/albums/:id/neodb/refresh` | `:id` | `bound`, `data`；专辑已锁定时返回 `ErrAlbumLocked` | 无 | `neodbService.RefreshAlbum` -> `neodb-go.GetAlbum` + `model.UpsertAlbumNeoDB` |
| 解除 NeoDB 绑定 | DELETE | `/api/albums/:id/neodb` | `:id` | `status`；专辑已锁定时返回 `ErrAlbumLocked` | 无 | `neodbService.UnbindAlbum` -> `model.DeleteAlbumNeoDBByAlbumID` |
| 获取社区评价预审上下文 | GET | `/api/albums/:id/neodb/context-preview` | `:id`, `comment_limit`, `review_limit`, `auto_match`(可选 `1`/`true`) | `bound`, `album`, `comments[]`, `reviews[]`, `filtered_self_count` | Redis 6h(评论) / 24h(无高置信匹配负缓存) | `neodbService.BuildContextPreviewWithAutoMatch` -> `neodb-go.ListItemPosts` + 自引用过滤 |
| 预览按流水标记已听 | GET | `/api/albums/:id/neodb/listened-preview` | `:id` | `already_marked`, `listened_marked_at`；未完成时另含 `play_record_count`, `average_play_time`, `existing_shelf_type` | 无 | 本地标记存在时直接返回；否则调用 `neodb-go.GetMyMark`，远端已 `complete` 时补记本地状态 |
| 按流水标记已听 | POST | `/api/albums/:id/neodb/mark-listened` | `:id`；无请求体 | `already_marked`, `listened_marked_at`；新标记时含 `play_record_count`, `average_play_time`；标记已听属于播放事实记录，锁定专辑仍可执行 | 无 | `neodbService.MarkAlbumListened` -> 重新计算平均时间 + `neodb-go.MarkItem(complete)`；成功后更新本地状态；不联邦发布 |

## 2.8 Last.fm 同步与收藏

| 功能 | 方法 | 路径 | 核心参数 | 返回 | 后端关联 |
|---|---|---|---|---|---|
| 未 scrobble 列表 | GET | `/api/unscrobbled-records` | `limit`, `offset` | records | `trackService.GetUnscrobbledRecordsWithPagination` |
| 未 scrobble 数量 | GET | `/api/unscrobbled-records/count` | 无 | `count` | `trackService.GetUnscrobbledRecordsCount` |
| 批量补同步 | POST | `/api/unscrobbled-records/sync` | `ids` | `success_count`, `failed_*` | `trackService.SyncSelectedUnscrobbledRecords` -> `core/lastfm.PushTrackScrobble` + `model.BatchUpdateScrobbledStatus` |
| 移动端离线播放批量补录 | POST | `/api/scrobbler/mobile/batch` | `device_id`, `device_name`, `records[]`（`idempotency_key`, `title`, `artist`, `album_artist`, `album`, `genre`, `composer`, `track_number`, `disc_number`, `duration`, `played_at`, `unique_id`） | `status`, `accepted_count`, `duplicate_count`, `scrobbled_count`, `failed_count`, `accepted_keys`, `failed_keys` | `trackService.IngestAppleMusicPlaybackBatch` -> 60s 窗口去重 -> `HandleTrackPlaybackThreshold`（Last.fm 历史时间戳补推 + `track_play_records` 落库 + 归因 + WS 广播） |
| 收藏双写 | POST | `/api/favorite` | `artist`, `album`, `track`, `source`, `favorite`（可带曲目位置信息） | `apple_music`, `lastfm`, `listenbrainz`, `apple_music_state`, `lastfm_state`, `listenbrainz_state`, `provider_favorites`, `favorite_state` | `trackService.SetTrackFavorite` -> AppleMusic + `scrobbleprovider.Dispatcher`（ListenBrainz / Last.fm 并行）+ favorite projection（稳定态 + pending 事件态） |
| 播放器远程控制 | POST | `/api/player/control` | `action`（`play` / `pause` / `toggle_play_pause`，默认 `toggle_play_pause`），`source`（可选监听源名） | 200: `controlled`, `source`, `action`, `state`, `message`；409: `controlled=false`, `reason`（`no_active_player`/`not_running`/`focus_mismatch`/`unsupported`）, `active_bundle_id`, `error` | `scrobbler.ControlPlayback` -> 多源目标裁决 + Apple Music / Audirvana / `media-control`（带 `bundleIdentifier` 焦点守卫）+ 检查器即时唤醒 |

## 2.9 实时连接与运维

| 功能 | 方法 | 路径 | 核心参数 | 返回 | 后端关联 |
|---|---|---|---|---|---|
| WebSocket 实时通道 | GET | `/ws` | 无 | WS 连接升级后立即单播权威首帧快照：存在活跃/暂停状态时推送 `now_playing` 或 `paused`，服务端处于空闲态时推送 `{"type":"stop"}` 以完成重连/重启后状态对账；`now_playing` 携带播放曲目及收藏/采样率字段；`paused` 携带暂停瞬间曲目快照供前端冻结进度与保留恢复上下文；`stop` 表示所有监听源均已停止；`library_updated(version)` / `recent_plays_updated` / `insight_job_updated`（含多轮步骤进度 `progress`、`current_step_index`、`total_steps`、`steps[]`） / `track_lyrics_updated` | `core/websocket.UpgradeConnection/AddClient/SendToClient/HandleWebSocketMessages` |
| 健康检查 | GET | `/health` | 无 | `status=ok`, `scrobbler_async`（播放器异步通道健康快照；Apple Music 可附带 `collector` 采集器模式与健康统计：`mode=helper|fallback`, `connected`, `running`, `restart_count`, `event_count`, `last_event_at`） | 进程存活探针与异步状态观测 |

## 3. 功能接口调用的功能关联树

```mermaid
graph TD
    A[前端重构功能域] --> B[资料库与播放]
    A --> C[AI 解析与歌词]
    A --> D[待归因工作台]
    A --> E[MusicBrainz 专辑维护]
    A --> F[Last.fm 同步与收藏]
    A --> G[Dashboard 可视化]
    A --> H[封面与静态资源]
    A --> I[实时能力]

    B --> B1[GET /api/library/sync]
    B --> B2[GET /api/albums]
    B --> B3[GET /api/albums/:id]
    B --> B4[GET /api/tracks]
    B --> B5[GET /api/track]
    B --> B6[GET /api/recent-plays]
    B --> B7[GET /api/track-play-counts]
    B --> B8[GET /api/track-play-counts/period]
    B --> B9[POST /api/track-album/unlink]

    C --> C1[GET /api/ai-models]
    C --> C1a[GET /api/ai-models/:platform/models]
    C --> C1b[POST /api/insight-jobs]
    C --> C1c[GET /api/insight-jobs/:id]
    C --> C1d[DELETE /api/insight-jobs/:id]
    C --> C1e[POST /api/insight-jobs/:id/live-activity-token]
    C --> C2[GET /api/track-insight]
    C --> C3[POST /api/track-insight]
    C --> C4[GET /api/track-insight-stream]
    C --> C5[POST /api/track-insight/:id/feedback]
    C --> C5a[POST /api/album-insight/:id/feedback]
    C --> C6[GET/POST/DELETE /api/insights*]
    C --> C7[GET /api/track-lyrics]

    D --> D1[GET /api/pending-albums]
    D --> D2[POST /api/pending-albums/work-items]
    D --> D3[GET /api/pending-albums/work-items]
    D --> D4[GET /api/pending-albums/work-items/:id]
    D --> D5[POST /api/pending-albums/work-items/:id/refresh-context]
    D --> D6[GET /api/pending-albums/work-items/:id/musicbrainz/candidates]
    D --> D7[POST /api/pending-albums/work-items/:id/musicbrainz/link]
    D --> D8[POST /api/pending-albums/work-items/:id/deep-maintenance]

    E --> E1[GET /api/musicbrainz/search-releases/:album_id]
    E --> E2[GET /api/musicbrainz/candidates/:album_id]
    E --> E3[POST /api/musicbrainz/link-album]
    E --> E4[POST /api/musicbrainz/deep-maintenance/:album_id]

    F --> F1[GET /api/unscrobbled-records]
    F --> F2[GET /api/unscrobbled-records/count]
    F --> F3[POST /api/unscrobbled-records/sync]
    F --> F3a[POST /api/scrobbler/mobile/batch]
    F --> F4[POST /api/favorite]
    F --> F5[POST /api/player/control]

    G --> G1[GET /api/dashboard/stats]
    G --> G2[GET /api/dashboard/trend]
    G --> G3[GET /api/dashboard/top-artists/plays]
    G --> G4[GET /api/dashboard/top-artists/tracks]
    G --> G5[GET /api/dashboard/play-counts-by-source]
    G --> G6[GET /api/dashboard/top-albums]
    G --> G7[GET /api/dashboard/top-genres]

    H --> H1[GET /api/artwork/resolve]
    H --> H2[GET /api/artwork/:key]
    H --> H3[GET /]
    H --> H4[GET /lyrics-live]
    H --> H5[GET /playCounts]

    I --> I1[GET /ws]
    I --> I1a[WS insight_job_updated]
    I --> I1b[WS track_lyrics_updated]
    I --> I2[GET /health]
```

## 4. 关键调用链（接口 -> logic -> model/外部系统）

- AI 解析读取：`GET /api/track-insight` -> `insightService.GetInsightOnly` -> `model.GetTrackInsightsByLookup`；`GET /api/album-insight` -> `insightService.GetAlbumInsightOnly` -> `model.GetAlbumInsightsByLookup`。
- AI 异步任务创建：`POST /api/insight-jobs` -> `insightService.CreateInsightJob` -> `model.CreateInsightJob` -> `telemetry.GoSafeDetached(processInsightJob)` -> `GetOrCreateInsight/GetOrCreateAlbumInsight` -> 回写 `result_insight_id` -> `core/websocket.BroadcastInsightJobUpdate`（终态广播）。
- AI 任务管理：`GET /api/insight-jobs` -> `insightService.ListInsightJobs` -> `model.ListInsightJobs`；`POST /api/insight-jobs/:id/cancel` -> `insightService.CancelInsightJob` -> `model.CancelInsightJob`；`DELETE /api/insight-jobs/:id` -> `insightService.DeleteInsightJob` -> `model.DeleteInsightJob`；`POST /api/insight-jobs/:id/retry` -> `insightService.RetryInsightJob` -> `CreateInsightJob`。
- 旧接口废弃拦截：`POST /api/track-insight`、`POST /api/album-insight`、`GET /api/track-insight-stream` 统一返回 `410 Gone` (DEPRECATED_USE_INSIGHT_JOBS)。
- 解析反馈：`POST /api/track-insight/:id/feedback`、`POST /api/album-insight/:id/feedback` -> `insightService.RecordFeedback/RecordAlbumFeedback` -> 记录 `score/comment/reason_codes/section_key/source_platform` 并回写统计字段。
- 解析反馈摘要：`GET /api/insights/:id/feedback-summary?analysis_target_type=track|album` -> `insightService.GetInsightFeedbackSummary` -> 汇总点赞/点踩、最近反馈与高频问题标签。
- 解析反馈历史：`GET /api/insights/:id/feedback-history?analysis_target_type=track|album` -> `insightService.GetInsightFeedbackHistory` -> 返回最近若干条个人反馈历史。
- Live Activity token 上报：`POST /api/insight-jobs/:id/live-activity-token` -> `insightService.UpdateInsightJobLiveActivityToken` -> `model.UpdateInsightJobLiveActivityToken`。
- 解析列表后台：`GET /api/insights/all?analysis_target_type=track|album` -> `insightService.GetAllInsights` -> `model.GetAllInsightSummaries` -> 分别汇总 `track_insight` / `album_insight`。
- 解析反馈列表：`GET /api/insights/:id/feedbacks?analysis_target_type=track|album` -> `insightService.GetTrackInsightFeedbacks/GetAlbumInsightFeedbacks` -> 分别读取 `track_insight_feedbacks` / `album_insight_feedbacks`。
- 歌词异步回源与推送：`GET /api/track-lyrics` -> `insightService.GetLyricsAsync` -> `model.GetTrackLyricsByLookup`（未命中时 `lyricsFetchCoordinator` 单飞投递 `telemetry.GoSafeDetached` 并立即返回 `202 pending`）-> 后台抓取完成后落库并调用 `core/websocket.BroadcastTrackLyricsUpdate` 推送 `track_lyrics_updated`（含 60s 负缓存，支持 `force=true` 穿透）。
- 待归因深度维护：`POST /api/pending-albums/work-items/:id/deep-maintenance` -> `pendingalbum.DeepMaintainPendingAlbumWorkItem` -> `model.InTx` 事务中维护 `album/release_mb/track/track_album`，事务后 `ReplayTrackPlayRecords` + `ApplyTrackFavoriteEventsByIDs`。
- 待归因手动维护：`POST /api/pending-albums/work-items/:id/manual-maintenance` -> `pendingalbum.ManualMaintainPendingAlbumWorkItem` -> 统一草稿结构维护 `album/track/track_album`，事务后 `ReplayTrackPlayRecords` + `ApplyTrackFavoriteEventsByIDs`。
- MB 专辑维护：`POST /api/musicbrainz/deep-maintenance/:album_id` -> `musicbrainz.DeepingMaintenance` -> MB 拉取+本地 `album/track_album` 修正。
- 收藏多端同步：`POST /api/favorite` -> `trackService.SetTrackFavorite` -> AppleMusic + `scrobbleprovider.Dispatcher`（ListenBrainz / Last.fm 并行，Last.fm Pro 限制与 ListenBrainz 缺 MBID 均自动降级）+ `model.SetAppleMusicFavorite/SetLastFmFavorite/SetListenBrainzFavorite` -> `buildFavoriteProjection` 统一返回稳定收藏态、pending 收藏态及通用 `provider_favorites` 映射。
- 播放器远程控制：`POST /api/player/control` -> `scrobbler.ControlPlayback` -> 多源目标裁决 + Apple Music / Audirvana / `media-control`（带 `bundleIdentifier` 焦点守卫）+ `BasePlayerChecker.TriggerImmediateCheck`。
- 未上报补同步：`POST /api/unscrobbled-records/sync` -> `trackService.SyncSelectedUnscrobbledRecords` -> `lastfm.PushTrackScrobble` -> `model.BatchUpdateScrobbledStatus`。
- 移动端离线播放补录：`POST /api/scrobbler/mobile/batch` -> `trackService.IngestAppleMusicPlaybackBatch` -> `BuildAppleMusicPlaybackEventInput` -> 60 秒窗口去重 -> `HandleTrackPlaybackThreshold`（按原始播放时间戳推送 Last.fm + 写入 `track_play_records` + 归因 + 广播 `recent_plays_updated`）。
- 封面解析：`GET /api/artwork/resolve` -> `artworklogic.Resolve` -> `model` 专辑封面字段优先 + `objectstorage` 回源。

## 5. 前端重构拆分建议（基于接口边界）

- 模块A 资料库域：`/api/library/sync`, `/api/albums*`, `/api/tracks`, `/api/track`, `/api/track-album/unlink`。
- 模块B AI域：`/api/ai-models`, `/api/ai-models/:platform/models`, `/api/insight-jobs*`, `/api/track-insight*`, `/api/album-insight`, `/api/insights*`, `/api/track-lyrics`。
- 模块C Pending工作台：`/api/pending-albums*`（完整独立子系统，可单独路由分包）。
- 模块D MB维护：`/api/musicbrainz*`（与 Pending 有复用但可独立页面）。
- 模块E Dashboard域：`/api/dashboard/*` + `/api/track-play-counts*` + `/api/recent-plays`。
- 模块F 同步与收藏：`/api/unscrobbled-records*`, `/api/favorite`。
- 模块G 资源与连接：`/api/artwork*`, `/ws`, `/health`, 页面模板路由。

## 6. 收藏态协议补充

- `apple_music`、`lastfm`：面向兼容客户端的有效布尔态；`favorited` 与 `favorite_pending` 都会表现为 `true`。
- `apple_music_state`、`lastfm_state`、`listenbrainz_state`：按 source 暴露统一收藏枚举，取值为 `not_favorited`、`favorited`、`favorite_pending`、`unfavorite_pending`；同时通过 `provider_favorites`（`map[string]TrackFavoriteState`，键为 `apple_music` / `lastfm` / `listenbrainz`）提供通用扩展映射；曲目行返回同步透出 `is_listenbrainz_fav`。
- `favorite_state`：当前歌曲的聚合收藏态；优先级为 `unfavorite_pending` > `favorite_pending` > `favorited` > `not_favorited`。
- `track` 表只表示已归因后的稳定事实；`track_favorite_event` 只表示待归因意图；API 与 WS 都必须走同一套 projection 逻辑，禁止客户端再自行混合判断。


## 2.10 Admin 数据治理控制台（`/api/admin/*`）

> 面向运维与数据治理的专业后台控制台，**100% 覆盖全部 28 张 MySQL 业务表**；所有写操作均不走 Redis 读缓存并主动失效关联缓存键。
> - **Tier 1 核心事实表（严禁物理 DELETE）**：`album`、`track`、`track_play_records`、`genre`、`track_favorite_event`（仅提供编辑、批量修正、重放/应用与事务安全合并）。
> - **Tier 4 派生统计快照表（严格白名单只读）**：8 张 `*_stat` 表仅支持分页浏览与一键触发全量对账重算。

| 域         | 方法                | 路径                                                                                               | 用途                                                                                            |
|------------|---------------------|----------------------------------------------------------------------------------------------------|-------------------------------------------------------------------------------------------------|
| 总览与体检 | GET                 | `/api/admin/overview`                                                                              | 28 张表实时行数统计、异常待办计数与最新变更版本号                                               |
| 总览与体检 | GET                 | `/api/admin/health-check`                                                                          | 全库一致性体检（孤儿流水/孤儿曲目/专辑播放数偏差等）                                            |
| 曲库主数据 | GET/POST/PUT        | `/api/admin/albums`、`/api/admin/albums/:id`                                                       | 专辑多维检索、新建、全字段修订（禁 DELETE）；列表支持 `neodb=bound/unbound/marked/unmarked` 按绑定/已标记/已绑定未听状态筛选，响应附瞬态 `neodb_bound` / `neodb_listened_marked_at`（按页批量回填，不持久化） |
| 曲库主数据 | POST                | `/api/admin/albums/merge`                                                                          | 专辑事务安全合并（`dry_run: true\|false`，源专辑 `play_count=0` 不物理删）                      |
| 曲库主数据 | GET/POST/PUT        | `/api/admin/tracks`、`/api/admin/tracks/:id`                                                       | 曲目多维检索（含孤儿/缺流派/收藏）、新建、修订（禁 DELETE）                                     |
| 曲库主数据 | POST                | `/api/admin/tracks/batch-update`、`/api/admin/tracks/merge`                                        | 曲目批量修正、事务安全合并（`dry_run`）                                                         |
| 曲库主数据 | GET/POST/PUT/DELETE | `/api/admin/track-albums`、`/api/admin/track-albums/:id`                                           | 曲目-专辑关联增改解绑                                                                           |
| 曲库主数据 | POST                | `/api/admin/track-albums/order`                                                                    | 专辑状态小于 3 时，事务性保存专辑内曲目碟号与轨号顺序（必须提交完整关联列表）                   |
| 曲库主数据 | POST                | `/api/admin/genres/merge`                                                                          | 流派安全合并并刷新 `GenreCache`                                                                 |
| 曲库主数据 | GET/POST/PUT/DELETE | `/api/admin/artist-profiles`、`/api/admin/artist-profiles/:id`、`/by-name`、`/:id/detail`            | 艺术家资料全量 CRUD（含 `artist_mbid`）、按名/别名反查档案与全量关联详情（别名/专辑/曲目/流水/工单） |
| 曲库主数据 | GET/POST            | `/api/admin/artist-profiles/mb-search`、`/:id/mb-aliases`、`/:id/mb-aliases/import`                | 搜索 MusicBrainz 艺术家、拉取多语言 aliases 并批量导入热生效                                    |
| 曲库主数据 | POST                | `/api/admin/artist-profiles/avatar/preview`、`/fetch`、`/fetch-batch`                              | 艺术家头像多源自动补齐（可插拔 Provider，按 `artistAvatar.providers` 配置顺序级联 `fanarttv`/`deezer`/`lastfm`）：预览汇总候选（含溯源 JSON）→ 白名单下载转存对象存储；批量默认保守跳过仅按名检索候选（防同名错配） |
| 曲库主数据 | GET/POST/PUT/DELETE | `/api/admin/artist-aliases`、`/api/admin/artist-aliases/:id`                                       | 艺术家别名映射 CRUD 与 `pending` 候选审批（写操作即时热刷新缓存）                               |
| 曲库主数据 | POST                | `/api/admin/artist-aliases/backfill`                                                               | 艺术家历史数据纠偏/回填（Dry-Run 预览 + 事务安全改名/合并，可选写别名与异步重算统计）           |
| 流水与同步 | GET/PUT             | `/api/admin/play-records`、`/api/admin/play-records/:id`                                           | 全量播放流水 (SST) 多维检索与编辑（禁 DELETE）                                                  |
| 流水与同步 | POST                | `/api/admin/play-records/batch-update`、`/api/admin/play-records/replay`                           | 批量修正流水、复用 `ReplayTrackPlayRecords` 校验旧引用、重新归因并逐条返回诊断                  |
| 流水与同步 | GET/PUT/POST        | `/api/admin/favorite-events`、`/api/admin/favorite-events/:id`、`/api/admin/favorite-events/apply` | 收藏意图事件检索、修订与批量重放应用                                                            |
| 流水与同步 | GET/POST/DELETE     | `/api/admin/scrobble-outbox`、`/{retry,dismiss,drain}`、`/cleanup`                                 | 外发队列排查、死信重试、忽略、立即排空补推与清理已完成记录                                      |
| 运行健康   | POST                | `/api/admin/health/providers/:name/{probe,reset-circuit}`                                          | 外部上报端一键重检鉴权（通过自动复位熔断）与手动重置熔断器                                      |
| 流水与同步 | GET/POST            | `/api/admin/library-change-logs`、`/bump`                                                          | 增量变更日志审计与手动推送同步信号                                                              |
| 外部元数据 | PUT/POST            | `/api/admin/pending-work-items/:id`、`/reset`                                                      | 待归因工单底层字段/草稿修复与状态重置                                                           |
| 外部元数据 | GET/POST/DELETE     | `/api/admin/release-mbs`、`/:id`、`/:id/refresh`、`/lookup`                                        | MusicBrainz 发行缓存检索、JSON 查看、刷新、按 MBID 拉取完整曲目详情与删除                       |
| 外部元数据 | GET                 | `/api/admin/musicbrainz/release-groups`、`/:mbid/releases`                                         | 按作品组（Release Group）搜索并展开全部发行版结构化对比摘要（Format/Tracks/Country/Date/Label） |
| 外部元数据 | GET/POST/PUT/DELETE | `/api/admin/album-release-mbs`、`/:id`                                                             | 专辑与 MB 绑定关系全局管理                                                                      |
| 外部元数据 | GET/PUT             | `/api/admin/album-neodbs`、`/:id`                                                                  | NeoDB 绑定资料全局检索与编辑；PUT 在专辑已锁定 (sync_status=4) 时拒绝修改本地字段                     |
| 歌词与音眸 | GET/POST/PUT/DELETE | `/api/admin/lyrics`、`/:id`、`/:id/refetch`                                                        | 歌词全量检索、在线编辑 LRC、手工新建、强制重抓与删除                                            |
| 歌词与音眸 | PUT                 | `/api/admin/insights/:id`                                                                          | 曲目/专辑音眸正文在线修订（`analysis_target_type`）                                             |
| 歌词与音眸 | GET/DELETE          | `/api/admin/insight-feedbacks`、`/:id`                                                             | 全局音眸反馈收件箱查询与删除                                                                    |
| 歌词与音眸 | GET/POST            | `/api/admin/llm-call-logs`、`/:id`、`/cleanup`                                                     | 全局 LLM 调用日志检索、详情 JSON 与按天预演清理                                                 |
| 治理与快照 | GET                 | `/api/admin/stats-tables`、`/api/admin/stats-tables/:table`                                        | 白名单 8 张 `*_stat` 派生快照表只读分页查询                                                     |
| 治理与快照 | GET/POST            | `/api/admin/stats/reconcile/status`、`/api/admin/stats/reconcile`                                  | 收口至 `internal/logic/admin` 的全量播放/统计对账                                               |
| 治理与快照 | POST                | `/api/admin/governance/clean-album-suffix`                                                         | 专辑发行后缀清洗（复用 `CleanAlbumReleaseTypeSuffixes`，支持 `apply: false\|true`）             |

`POST /api/admin/play-records/replay` 先校验旧专辑、曲目和有效的专辑曲目绑定；曲名不同的历史记录可复用
`FindTrackByFuzzyIdentityTx`，要求专辑物理位置唯一、权威绑定有效且时长误差不超过 3 秒。可唯一确认时回填替代
ID，找不到时才清空失效引用；未确认绑定的流水不会标记入库。`results[].reason` 逐条说明旧 ID 失效、候选歧义、换绑或未入库原因，前后
ID 由 `before_album_id`、`before_track_id` 和 `after_album_id`、`resolved_track_id` 返回。`dry_run: true` 只读，未写入的 ID
和入库状态保持原值。接口不重推外部播放上报。

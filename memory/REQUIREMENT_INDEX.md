# 需求树 × 文档关联索引

> 按项目需求域组织的档案字典：每个需求域下列出关联的特性清单（相对本目录路径）。先按需求域定位，再下钻具体清单；年度全景见 [2026 摘要](archive/2026/2026_foundation_summary.md) 与 [2025 摘要](archive/2025/2025-12-31/2025_foundation_summary.md)。

## 需求树总览

```
SonicLens 个人音乐数据平台
├── A. 播放数据采集与事实源 (SST)
├── B. 外部平台同步（Scrobble / 收藏）
├── C. 元数据与身份体系（MusicBrainz / NeoDB / 流派 / 艺术家）
├── D. 待归因与数据治理（Admin Console / D1 / 统计）
├── E. 音眸 AI 分析体系
├── F. 客户端体验（Bridge 三端 / Web Dashboard）
├── G. 架构基建与可观测性
└── H. 周边产出（公众号文章等）
```

---

## A. 播放数据采集与事实源 (SST)

播放记录、播放统计、并发防重、流水修补与自检、播放控制状态机、**多播放器音乐监听采集**。

- 多播放器监听采集（`internal/scrobbler/`，`common.PlayerType` 五源）——演进脉络（为什么变、解决了什么）：
  - **起点（2025-09）**：AppleScript 轮询采集 Apple Music / Audirvana / Roon · [2025/2025-09-07/apple_music_support_feature_manifest.md](archive/2025/2025-09-07/apple_music_support_feature_manifest.md) · [2025/2025-09-06/websocket_realtime_playback_feature_manifest.md](archive/2025/2025-09-06/websocket_realtime_playback_feature_manifest.md)
  - **为什么变（2026-11/12 三次动因）**：
    1. osascript 轮询每 3s fork 子进程 + 手工拼 JSON + Locale 日期脆弱 + 切歌竞态，且高频拉起无 Bundle 身份的短命 CLI 触发 `lsd -10811` 异常刷盘（37 小时写入约 9.8 GB，2026-12-17 事故复盘：[../docs/macos_osascript_lsd_disk_write_incident_report.md](../docs/macos_osascript_lsd_disk_write_incident_report.md)）；
    2. 单 goroutine 串行执行封面/收藏/Last.fm 副作用，外部网络卡顿时锁死切歌首帧推送与进度轮询，且「先推 Last.fm 再写本地库」重启丢记录；
    3. 暂停被视同 stop 清空上下文，导致「二次按空格无法恢复」。
  - **Apple Music → 事件驱动 Helper（2026-11-24）**：Swift 常驻 Helper 订阅 `DistributedNotificationCenter` 毫秒级推送，45s 看门狗 + 指数退避重启，缺失/过期透明降级加固版 AppleScript · [2026/2026-11-24/feature_manifest.md](archive/2026/2026-11-24/feature_manifest.md) · 设计文档 [../docs/apple_music_event_driven_helper_design.md](../docs/apple_music_event_driven_helper_design.md)
  - **热路径解耦（2026-11-22）**：`BasePlayerChecker` 只读本地缓存秒推 `now_playing`，封面/收藏/`UpdateNowPlaying`(Latest-Wins)/Scrobble(FIFO 保序) 4 通道异步，`sessionSeq` 防陈旧补推；WS Per-Client Write Pump 隔离慢客户端 · [2026/2026-11-22/feature_manifest.md](archive/2026/2026-11-22/feature_manifest.md)
  - **lsd 刷盘根治（2026-12-17 事故）**：空闲探测改 `sysctl` 零子进程；Audirvana 改常驻 Helper 进程内 `NSAppleScript`；media-control 加 singleflight + 800ms 共享缓存 · 复盘报告 [../docs/macos_osascript_lsd_disk_write_incident_report.md](../docs/macos_osascript_lsd_disk_write_incident_report.md)
  - **多源控制与状态机（2026-12-05）**：Roon / 网易云 / Foobar2000 经 `media-control`（MediaRemote）监听 + `bundleIdentifier` 焦点守卫防误控浏览器；`Paused`/`Stopped` 分离（`pausedPlayingCache` + `lastActiveSource`）解决暂停不可恢复；`ControlPlayback` 统一裁决 + 空格快捷键 · [2026/2026-12-05/feature_manifest.md](archive/2026/2026-12-05/feature_manifest.md)
  - **stop 帧契约修复（2026-12-26）**：客户端按消息信封类型处理 `stop`，不再因空收藏状态拒绝停止帧 · [2026/2026-12-26/feature_manifest.md](archive/2026/2026-12-26/feature_manifest.md)

- 2025 播放记录与统计主干：[2025/2025-09-03/track_play_record_feature_manifest.md](archive/2025/2025-09-03/track_play_record_feature_manifest.md) · [playback_statistics_feature_manifest.md](archive/2025/2025-09-03/playback_statistics_feature_manifest.md) · [2025-09-10/track_play_record_sync_feature_manifest.md](archive/2025/2025-09-10/track_play_record_sync_feature_manifest.md)
- 2026-08 SST 归一与修补引擎：[2026/2026-08-13/daily_aggregation_manifest.md](archive/2026/2026-08-13/daily_aggregation_manifest.md) · [track_play_records_repair_and_reconcile_manifest.md](archive/2026/2026-08-13/track_play_records_repair_and_reconcile_manifest.md) · [concurrency_scrobble_duplication_prevention_manifest.md](archive/2026/2026-08-13/concurrency_scrobble_duplication_prevention_manifest.md) · [playback_statistics_unified_reconcile_manifest.md](archive/2026/2026-08-13/playback_statistics_unified_reconcile_manifest.md) · [track_play_records_release_type_backfill_manifest.md](archive/2026/2026-08-13/track_play_records_release_type_backfill_manifest.md)
- 播放流水自检与引用修复：[2026/2026-12-27/feature_manifest.md](archive/2026/2026-12-27/feature_manifest.md)
- 播放控制与状态机：[2026/2026-12-05/feature_manifest.md](archive/2026/2026-12-05/feature_manifest.md)（Paused/Stopped 分离、三源远程控制）· [2026/2026-12-26/feature_manifest.md](archive/2026/2026-12-26/feature_manifest.md)（Apple Music stop 帧修复）
- 播放 WS 热路径解耦与 Trace 关联：[2026/2026-11-22/feature_manifest.md](archive/2026/2026-11-22/feature_manifest.md) · [2026/2026-03-29/track_play_record_trace_link_closure_manifest.md](archive/2026/2026-03-29/track_play_record_trace_link_closure_manifest.md)

## B. 外部平台同步（Scrobble / 收藏）

Last.fm / ListenBrainz 上报与收藏、离线捕获、外发队列。

- 2025 收藏与同步起点：[2025/2025-09-07/apple_music_support_feature_manifest.md](archive/2025/2025-09-07/apple_music_support_feature_manifest.md) · [2025-09-10/lastfm_favorite_feature_manifest.md](archive/2025/2025-09-10/lastfm_favorite_feature_manifest.md) · [apple_music_favorited_feature_manifest.md](archive/2025/2025-09-10/apple_music_favorited_feature_manifest.md) · [track_model_refactor_and_favorite_feature_manifest.md](archive/2025/2025-09-10/track_model_refactor_and_favorite_feature_manifest.md) · [2025-09-11/track_favorite_feature_manifest.md](archive/2025/2025-09-11/track_favorite_feature_manifest.md)
- ListenBrainz 与外发中枢：[2026/2026-12-23/feature_manifest.md](archive/2026/2026-12-23/feature_manifest.md)（`scrobbleprovider` 抽象 + `scrobble_outbox` 熔断补推）
- iOS 离线捕获补录：[2026/2026-11-16/ios_offline_apple_music_scrobble_sync_manifest.md](archive/2026/2026-11-16/ios_offline_apple_music_scrobble_sync_manifest.md)
- 收藏探测降噪：[2026/2026-03-29/scrobbler_favorite_probe_trace_noise_reduction_manifest.md](archive/2026/2026-03-29/scrobbler_favorite_probe_trace_noise_reduction_manifest.md)
- Apple Music 事件驱动 Helper：[2026/2026-11-24/feature_manifest.md](archive/2026/2026-11-24/feature_manifest.md)

## C. 元数据与身份体系（MusicBrainz / NeoDB / 流派 / 艺术家）

曲目/专辑身份、副标题、发行格式、流派权威库、艺术家治理、NeoDB 生态。

- 身份五元组与多碟对齐：[2026/2026-03-14/track_identity_album_closure_feature_manifest.md](archive/2026/2026-03-14/track_identity_album_closure_feature_manifest.md) · [musicbrainz_multi_disc_heard_track_alignment_fix.md](archive/2026/2026-03-14/musicbrainz_multi_disc_heard_track_alignment_fix.md)
- MusicBrainz 集成与深度维护：[2026/2026-03-09/album_and_musicbrainz_integration_feature_manifest.md](archive/2026/2026-03-09/album_and_musicbrainz_integration_feature_manifest.md) · [2026/2026-08-07/unified_album_mb_maintenance_and_draft_closure_manifest.md](archive/2026/2026-08-07/unified_album_mb_maintenance_and_draft_closure_manifest.md) · [2026/2026-04-03/track_mb_simplified_storage_closure_manifest.md](archive/2026/2026-04-03/track_mb_simplified_storage_closure_manifest.md)（繁简归一）
- 副标题与身份索引：[2026/2026-04-09/album_subtitle_end_to_end_closure_manifest.md](archive/2026/2026-04-09/album_subtitle_end_to_end_closure_manifest.md) · [subtitle_identity_index_closure_manifest.md](archive/2026/2026-04-10/subtitle_identity_index_closure_manifest.md) · [original_release_date_lakehouse_manifest.md](archive/2026/2026-04-10/original_release_date_lakehouse_manifest.md)
- 发行格式与重复专辑：[2026/2026-08-07/album_release_type_suffix_cleanup_manifest.md](archive/2026/2026-08-07/album_release_type_suffix_cleanup_manifest.md) · [2026/2026-03-15/duplicate_album_cleanup_and_album_identity_fix.md](archive/2026/2026-03-15/duplicate_album_cleanup_and_album_identity_fix.md) · [play_resolution_confidence_guardrails.md](archive/2026/2026-03-15/play_resolution_confidence_guardrails.md)（归因置信度止血）
- 流派权威库：[2026/2026-08-14/genre_cache_authority_refactor_manifest.md](archive/2026/2026-08-14/genre_cache_authority_refactor_manifest.md) · [admin_genre_management_and_resolver_manifest.md](archive/2026/2026-08-14/admin_genre_management_and_resolver_manifest.md) · [top_genres_50_limit_closure_manifest.md](archive/2026/2026-08-14/top_genres_50_limit_closure_manifest.md) · [genre_url_escaping_and_sqlite_index_fix_manifest.md](archive/2026/2026-08-14/genre_url_escaping_and_sqlite_index_fix_manifest.md) · [2026/2026-08-13/top_genre_stat_alignment_manifest.md](archive/2026/2026-08-13/top_genre_stat_alignment_manifest.md)
- 艺术家治理：[2026/2026-12-28/feature_manifest.md](archive/2026/2026-12-28/feature_manifest.md)（别名归并）· [2026/2026-04-01/home_artist_avatar_profile_manifest.md](archive/2026/2026-04-01/home_artist_avatar_profile_manifest.md)（头像映射）· [2026/2026-08-30/album_multiversion_artwork_and_artist_storage_isolation_manifest.md](archive/2026/2026-08-30/album_multiversion_artwork_and_artist_storage_isolation_manifest.md)（存储解耦）· [2026/2026-12-29/lastfm_artist_avatar_manifest.md](archive/2026/2026-12-29/lastfm_artist_avatar_manifest.md)（Last.fm 头像）· [archive/2026/2026-12-30/feature_manifest.md](archive/2026/2026-12-30/feature_manifest.md)（多源头像 / 公开详情）
- NeoDB 生态：[2026/2026-12-07/feature_manifest.md](archive/2026/2026-12-07/feature_manifest.md)（`neodb-go` SDK + 上下文注入）· [2026-12-28/neodb_album_listened_mark_manifest.md](archive/2026/2026-12-28/neodb_album_listened_mark_manifest.md) · [2026-12-29/neodb_candidate_pin_marked_listened_manifest.md](archive/2026/2026-12-29/neodb_candidate_pin_marked_listened_manifest.md) · [neodb_locked_album_meta_freeze_manifest.md](archive/2026/2026-12-29/neodb_locked_album_meta_freeze_manifest.md) · [2026-12-29/feature_manifest.md](archive/2026/2026-12-29/feature_manifest.md)（顺序维护体验）

## D. 待归因与数据治理（Admin Console / D1 / 统计）

待归因工作台、Admin 后台、D1 云同步、派生统计表、SQL 治理。

- 待归因工作台：[2026/2026-03-22/pending_album_work_item_context_refresh_manifest.md](archive/2026/2026-03-22/pending_album_work_item_context_refresh_manifest.md) · [2026/2026-03-30/pending_album_manual_maintenance_fallback_manifest.md](archive/2026/2026-03-30/pending_album_manual_maintenance_fallback_manifest.md) · [2026/2026-08-14/pending_album_subtitle_release_type_closure_manifest.md](archive/2026/2026-08-14/pending_album_subtitle_release_type_closure_manifest.md)
- Admin 后台演进：[2026/2026-04-24/admin_lightweight_split_manifest.md](archive/2026/2026-04-24/admin_lightweight_split_manifest.md)（轻量拆分）→ [2026/2026-12-23/feature_manifest.md](archive/2026/2026-12-23/feature_manifest.md)（零构建 Console + 28 表治理）· [2026/2026-12-29/admin_pagination_sticky_unify_manifest.md](archive/2026/2026-12-29/admin_pagination_sticky_unify_manifest.md)（分页统一）· [archive/2026/2026-12-30/feature_manifest.md](archive/2026/2026-12-30/feature_manifest.md)（艺术家详情页 / `missing_avatar` 筛选）
- D1 云同步：[2025/2025-12-06/cloudflare_d1_web_feature_manifest.md](archive/2025/2025-12-06/cloudflare_d1_web_feature_manifest.md)（起点）· [2026/2026-03-23/d1_incremental_singleflight_sync_closure_manifest.md](archive/2026/2026-03-23/d1_incremental_singleflight_sync_closure_manifest.md)（单飞保护）· [2026/2026-12-03/feature_manifest.md](archive/2026/2026-12-03/feature_manifest.md)（写入限额根治）
- 统计表与 SQL 治理：[2026/2026-08-13/top_stat_tables_composite_pk_refactor_manifest.md](archive/2026/2026-08-13/top_stat_tables_composite_pk_refactor_manifest.md) · [2026/2026-03-15/sql_schema_sync_manifest.md](archive/2026/2026-03-15/sql_schema_sync_manifest.md) · [2026/2026-04-24/ensure_schema_retirement_audit.md](archive/2026/2026-04-24/ensure_schema_retirement_audit.md) · [2026/2026-03-15/play_replay_mysql_rollout_checklist.md](archive/2026/2026-03-15/play_replay_mysql_rollout_checklist.md)
- 遗留清理：[2026/2026-08-14/legacy_cmd_and_schedulers_cleanup_manifest.md](archive/2026/2026-08-14/legacy_cmd_and_schedulers_cleanup_manifest.md)

## E. 音眸 AI 分析体系

多步切分分析、异步任务、反馈闭环、模型目录、歌词链路。

- 分析架构：[2026/2026-08-08/ai_multi_step_analysis_manifest.md](archive/2026/2026-08-08/ai_multi_step_analysis_manifest.md)（多步切分 + JobID 追踪，附 [analysis_results.md](archive/2026/2026-08-08/analysis_results.md) 等审计文档）· [2026/2026-03-27/ai_model_platform_catalog_closure_manifest.md](archive/2026/2026-03-27/ai_model_platform_catalog_closure_manifest.md)（平台/模型目录）
- 异步任务与进度：[2026/2026-03-31/iphone_insight_dynamic_island_ws_job_manifest.md](archive/2026/2026-03-31/iphone_insight_dynamic_island_ws_job_manifest.md) · [2026/2026-04-02/bridge_live_activity_web_dashboard_manifest.md](archive/2026/2026-04-02/bridge_live_activity_web_dashboard_manifest.md) · [2026/2026-12-06/feature_manifest.md](archive/2026/2026-12-06/feature_manifest.md)（多轮步骤进度全链路）
- 反馈闭环：[2026/2026-04-05/album_insight_feedback_closure_manifest.md](archive/2026/2026-04-05/album_insight_feedback_closure_manifest.md) · [insight_feedback_single_user_history_manifest.md](archive/2026/2026-04-05/insight_feedback_single_user_history_manifest.md) · [2026/2026-04-07/insight_feedback_reason_enum_alignment_manifest.md](archive/2026/2026-04-07/insight_feedback_reason_enum_alignment_manifest.md) · [2026/2026-04-08/recommended_insight_id_unification_manifest.md](archive/2026/2026-04-08/recommended_insight_id_unification_manifest.md)
- 专辑音眸后端：[2026/2026-03-26/album_insight_backend_closure_manifest.md](archive/2026/2026-03-26/album_insight_backend_closure_manifest.md)
- 歌词链路：[2026/2026-03-19/lyrics_millisecond_sync_fix_manifest.md](archive/2026/2026-03-19/lyrics_millisecond_sync_fix_manifest.md)（毫秒同步）· [2026/2026-11-25/feature_manifest.md](archive/2026/2026-11-25/feature_manifest.md)（异步单飞 + WS 推送）· [2026/2026-02-20/track_details_lyrics_tab_feature_manifest.md](archive/2026/2026-02-20/track_details_lyrics_tab_feature_manifest.md)

## F. 客户端体验（Bridge 三端 / Web Dashboard）

资料库本地索引、正在播放、导航、分享、性能、UI 视觉。

- 资料库与三端结构：[2026/2026-03-15/library_index_sync_bridge_feature_manifest.md](archive/2026/2026-03-15/library_index_sync_bridge_feature_manifest.md) · [2026/2026-03-18/bridge_dual_platform_product_line_manifest.md](archive/2026/2026-03-18/bridge_dual_platform_product_line_manifest.md) · [2026/2026-03-20/bridge_album_library_three_platform_closure_manifest.md](archive/2026/2026-03-20/bridge_album_library_three_platform_closure_manifest.md) · [bridge_three_platform_insight_closure_manifest.md](archive/2026/2026-03-20/bridge_three_platform_insight_closure_manifest.md)
- 正在播放与状态一致性：[2026/2026-03-28/bridge_now_playing_favorite_projection_manifest.md](archive/2026/2026-03-28/bridge_now_playing_favorite_projection_manifest.md) · [favorite_projection_pending_state_manifest.md](archive/2026/2026-03-28/favorite_projection_pending_state_manifest.md) · [2026/2026-03-29/bridge_now_playing_progress_silence_freeze_manifest.md](archive/2026/2026-03-29/bridge_now_playing_progress_silence_freeze_manifest.md) · [2026/2026-04-11/bridge_pause_stale_now_playing_guard_manifest.md](archive/2026/2026-04-11/bridge_pause_stale_now_playing_guard_manifest.md) · [2026/2026-04-23/bridge_ws_authoritative_now_playing_manifest.md](archive/2026/2026-04-23/bridge_ws_authoritative_now_playing_manifest.md) · [2026/2026-11-30/feature_manifest.md](archive/2026/2026-11-30/feature_manifest.md)（流体剧场）
- 导航与连接：[2026/2026-08-12/collapsed_sidebar_quick_switcher_navigation_manifest.md](archive/2026/2026-08-12/collapsed_sidebar_quick_switcher_navigation_manifest.md) · [2026/2026-08-30/macos_navigation_coordinator_and_shortcuts_manifest.md](archive/2026/2026-08-30/macos_navigation_coordinator_and_shortcuts_manifest.md) · [2026/2026-04-02/bridge_connection_restore_silent_healthcheck_manifest.md](archive/2026/2026-04-02/bridge_connection_restore_silent_healthcheck_manifest.md) · [2026/2026-12-20/feature_manifest.md](archive/2026/2026-12-20/feature_manifest.md)（菜单栏后端管理）
- 分享导出：[2026/2026-03-24/iphone_sharekit_phase1_manifest.md](archive/2026/2026-03-24/iphone_sharekit_phase1_manifest.md) · [iphone_sharekit_public_shell_closure_manifest.md](archive/2026/2026-03-24/iphone_sharekit_public_shell_closure_manifest.md) · [2026/2026-08-10/sharekit_mac_bento_grid_export_manifest.md](archive/2026/2026-08-10/sharekit_mac_bento_grid_export_manifest.md) · [2026/2026-02-19/share_ai_insight_image_feature_manifest.md](archive/2026/2026-02-19/share_ai_insight_image_feature_manifest.md)
- 性能与视觉：[2026/2026-03-31/bridge_performance_governance_manifest.md](archive/2026/2026-03-31/bridge_performance_governance_manifest.md) · [2026/2026-11-21/home_scroll_performance_feature_manifest.md](archive/2026/2026-11-21/home_scroll_performance_feature_manifest.md) · [2026/2026-04-11/bridge_mac_mini_player_window_overlay_manifest.md](archive/2026/2026-04-11/bridge_mac_mini_player_window_overlay_manifest.md) · [2026/2026-02-21/visual_enhancement_and_ui_redesign_feature_manifest.md](archive/2026/2026-02-21/visual_enhancement_and_ui_redesign_feature_manifest.md) · [2026/2026-08-09/mac_now_playing_stack_layout_manifest.md](archive/2026/2026-08-09/mac_now_playing_stack_layout_manifest.md) · [2026/2026-12-13/feature_manifest.md](archive/2026/2026-12-13/feature_manifest.md)（UI 2.0 个人声音志）
- 首页与详情：[2026/2026-03-12/dashboard_placeholder_and_favorite_enhancement.md](archive/2026/2026-03-12/dashboard_placeholder_and_favorite_enhancement.md) · [2026/2026-04-03/recent_play_cover_path_home_alignment_manifest.md](archive/2026/2026-04-03/recent_play_cover_path_home_alignment_manifest.md) · [2026/2026-08-15/client_logging_and_recent_play_detail_manifest.md](archive/2026/2026-08-15/client_logging_and_recent_play_detail_manifest.md) · [2026/2026-03-21/album_artwork_object_storage_closure_manifest.md](archive/2026/2026-03-21/album_artwork_object_storage_closure_manifest.md)（封面存储）· [archive/2026/2026-12-30/feature_manifest.md](archive/2026/2026-12-30/feature_manifest.md)（艺术家画廊/详情 + 跳转崩溃修复）
- UI 自检流水线：[2026/2026-11-20/ui_verification_pipeline_feature_manifest.md](archive/2026/2026-11-20/ui_verification_pipeline_feature_manifest.md)
- Web Dashboard（历史，已被 Admin Console 取代）：[2026/2026-03-25/dashboard_v2_musicbrainz_module_manifest.md](archive/2026/2026-03-25/dashboard_v2_musicbrainz_module_manifest.md) · [2026/2026-03-26/dashboard_v2_pending_albums_module_manifest.md](archive/2026/2026-03-26/dashboard_v2_pending_albums_module_manifest.md) · [dashboard_v2_workbench_refactor_manifest.md](archive/2026/2026-03-26/dashboard_v2_workbench_refactor_manifest.md) · [2025/2025-09-15/dashboard_enhancement_and_genre_customization_feature_manifest.md](archive/2025/2025-09-15/dashboard_enhancement_and_genre_customization_feature_manifest.md)

## G. 架构基建与可观测性

分层规范、telemetry、缓存、测试工程、实时推送基建。

- 分层与规范：[2025/2025-09-10/golang_backend_development_rules.md](archive/2025/2025-09-10/golang_backend_development_rules.md) · [2026/2026-03-15/dao_boundary_musicbrainz_refactor_manifest.md](archive/2026/2026-03-15/dao_boundary_musicbrainz_refactor_manifest.md)
- 可观测性：[2025/2025-09-19/redis_tracing_and_logging_feature_manifest.md](archive/2025/2025-09-19/redis_tracing_and_logging_feature_manifest.md) · [2026/2026-03-27/goroutine_trace_panic_guard_manifest.md](archive/2026/2026-03-27/goroutine_trace_panic_guard_manifest.md) · [2026/2026-03-28/signoz_otlp_observability_closure_manifest.md](archive/2026/2026-03-28/signoz_otlp_observability_closure_manifest.md) · [signoz_filelog_log_collection_closure_manifest.md](archive/2026/2026-03-28/signoz_filelog_log_collection_closure_manifest.md)
- 缓存与中间件：[2026/2026-03-23/http_redis_cache_middleware_manifest.md](archive/2026/2026-03-23/http_redis_cache_middleware_manifest.md) · [archive/2026/2026-12-30/feature_manifest.md](archive/2026/2026-12-30/feature_manifest.md)（多 Bucket 对象存储与同源媒体代理）
- 实时推送起点：[2025/2025-09-06/websocket_realtime_playback_feature_manifest.md](archive/2025/2025-09-06/websocket_realtime_playback_feature_manifest.md)
- 测试与工程化：[2026/2026-08-14/unit_test_isolation_and_skill_manifest.md](archive/2026/2026-08-14/unit_test_isolation_and_skill_manifest.md) · [2025/2025-09-18/isDev_configuration_feature_manifest.md](archive/2025/2025-09-18/isDev_configuration_feature_manifest.md)
- 早期分析文档（历史参考）：[2025/2025-09-04/project_update_analysis.md](archive/2025/2025-09-04/project_update_analysis.md) · [2025/2025-09-06/project_update_analysis.md](archive/2025/2025-09-06/project_update_analysis.md) · [2025/2025-09-06/music_analysis_feature_manifest.md](archive/2025/2025-09-06/music_analysis_feature_manifest.md) · [2025/2025-09-07/applemusic_applescript_support.md](archive/2025/2025-09-07/applemusic_applescript_support.md) · [2025/2025-09-13/track_model_enhancement_and_parameter_optimization_feature_manifest.md](archive/2025/2025-09-13/track_model_enhancement_and_parameter_optimization_feature_manifest.md)

## H. 周边产出

- 公众号文章目录化：[2026/2026-04-22/wechat_article_output_closure_manifest.md](archive/2026/2026-04-22/wechat_article_output_closure_manifest.md)

# 记忆索引

> 年关整合（2026-12-31）：全部历史记忆已按年归档并合并为单一年度摘要。日常推理请优先阅读年度摘要与 [GEMINI.md](./GEMINI.md)，按需下钻到 `memory/archive/` 的逐日原始清单。
>
> 按需求域检索历史文档：[需求树 × 文档关联索引](memory/REQUIREMENT_INDEX.md)。

## 2026（年度）

- **年度摘要**：[2026 基础能力演进摘要](./memory/archive/2026/2026_foundation_summary.md) —— 2026 年 SonicLens 从「单机播放记录工具」演进为「本地优先的三端个人音乐数据平台」：以 `track_play_records` 为唯一播放事实源 (SST) 收口数据一致性与 D1 云端同步治理；建立 Last.fm / ListenBrainz 多端上报中枢与 `scrobble_outbox` 可靠外发链路；音眸 AI 体系完成多步切分分析、NeoDB 外部上下文注入与反馈纠偏闭环；Web 后台收口为零构建 Admin Console 全表治理；Bridge 形成 macOS / iPadOS / iPhone 三端本地 SQLite 优先产品线与 UI 2.0（含艺术家画廊/详情）；多 Bucket S3 对象存储 + 同源媒体代理与多源艺人头像补齐；元数据沉淀为五元组 + Subtitle 身份体系；固化 `api -> logic -> model` 分层、异步主链 + 查询对账与 telemetry 协程安全三条架构红线。
- **原始清单**：[memory/archive/2026/](./memory/archive/2026/)（2026-02-19 至 2026-12-30，共 61 个日期目录）。

## 2025（年度）

- **年度摘要**：[2025 基础能力演进摘要](./memory/archive/2025/2025-12-31/2025_foundation_summary.md) —— 播放数据主干（`track_play_record` + 乐观锁统计）、Track 模型统一、多播放源接入与基础设施治理。
- **原始清单**：[memory/archive/2025/](./memory/archive/2025/)（2025-09-03 至 2025-12-06 逐日档案，见该目录 [README](./memory/archive/2025/README.md)）。

## 使用原则

- 先看年度摘要，再按需下钻到具体日期档案。
- 不要把历史局部实现细节当作当前架构约束；分层、DAO、事务、Bridge 同步、MusicBrainz / NeoDB 规则以 `GEMINI.md` 与年度摘要的最新契约为准。

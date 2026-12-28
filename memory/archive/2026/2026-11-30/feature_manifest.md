# 2026-11-30 特性清单：macOS「正在播放」全屏流体剧场（Fluid Stage）重构

## 1. 核心问题与解决目标
- **痛点**：macOS「正在播放」进入全屏或大宽屏窗口后，受限于 `contentMaxWidth = 1240` 与固定 `340×340` 封面，屏幕两侧出现大面积无效留白；歌词与音眸互斥切换，切至音眸时丢失专辑封面身份、无音眸时右侧留空；封面四角悬浮标遮挡艺术画面；左栏顶对齐并残留“沉浸模式”占位文案，底部进度条远离主视觉重心。
- **目标**：遵循 Apple 极简美学与高频状态隔离原则，重构为**视觉语言统一 + 空间渐进升级 + 全屏静默独享**的自适应流体剧场（Fluid Stage）：以连续锚点形变与增量编排入场替代打散重排，覆盖窄窗双栏、宽屏/全屏黄金双栏、三栏剧场与无歌词音眸聚焦四种形态，并确保 iPadOS / iOS 编译与默认视觉零回归。

---

## 2. 架构与模块改造清单
1. **纯值自适应布局引擎**（`soniclens-bridge/SoniclensBridge/Views/Components/NowPlayingStageLayout.swift`、`Testing/UIAccessibilityID.swift`）：
   - 新增零 AppKit 依赖纯值类型 `MacNowPlayingStageMode`（`compactDual` / `wideTheaterDual` / `wideTheaterTriple` / `wideInsightFocus`）与 `MacNowPlayingLayoutMetrics.resolve(...)`。
   - 打破 `1240pt` 硬上限，按 `1380pt` 宽屏断点、`1480–2080pt` 画布净宽与文字最佳阅读限宽（`640–780pt`）动态分配左/中/右列宽、弹性封面尺寸（`250–440pt`）与间距，并保留 `allowsQuietChrome` 仅在原生全屏生效。
   - 在 `UIAccessibilityID` 补充 `nowPlayingStage`、`nowPlayingArtworkColumn`、`nowPlayingLyricsColumn`、`nowPlayingInsightColumn`、`nowPlayingInsightToggle`、`nowPlayingFollowButton`、`nowPlayingCloseButton`。
2. **剧场与伴读排版预设增量扩展**（`ImmersiveLyricsView.swift`、`InsightDetailView.swift`）：
   - `LyricsPresentationStyle` 新增 `.immersiveTheater`（`36pt` 高亮字号、`22pt` 行距、`focusAnchor y = 0.32`），用于宽屏双栏舒展读词。
   - `InsightRenderStyle` 新增 `.theaterCompanion`（纵向堆叠歌词对照 `stacksTaggedRows: true`、精致编辑字阶），专供三栏右侧伴读区。
3. **macOS「正在播放」主体重构**（`soniclens-bridge/SoniclensBridge/Views/NowPlayingView.swift`）：
   - **纯净画框封面**：`NowPlayingArtwork` 向后兼容扩展 `size` / `cornerRadius` / `showsOverlayTags`，macOS 移出封面四角角标，Pad/Phone 维持原样。
   - **舞台顶边齐平与整体光学居中**：通过 `preferredStageMaxHeight` 将宽屏/全屏三栏与双栏整体框定在 `660–920pt` 剧场高度内作为一个整体垂直居中，取消左栏单独下沉，确保封面顶边、歌词区顶边与音眸卡片顶边严格齐平；`NowPlayingLeftPanel` 移除「沉浸模式」占位文案，新增纯净极简元数据细条 `NowPlayingMetadataStrip`（仅保留采样率、流派与碟号/曲序，收藏态收口至顶栏黄星按钮）、独立订阅 `PlayerProgressState.currentTime` 的左舞台内嵌进度条 `NowPlayingStageLiveProgressBar`（仅窄窗音眸态回退底部 `nowPlayingProgressOverlay`）以及窄窗歌词态进度条下方的无框唱片内页导读 `NowPlayingEditorialInsightNote`。
   - **三栏伴读、窄窗锚点连续与主音眸全宽**：新增 `MacNowPlayingTheaterInsightColumn`（呼吸玻璃容器、精准边缘羽化、多版本切换、`Cmd + I` 开合、切歌自动跟随音眸有无展开或收起）；`NowPlayingSideLyricsPanel` 新增可选 `trackHeader` 保留 `38×38` 迷你封面与曲目头；`MacNowPlayingInsightPanel` 取消右侧竖排版本栏，改用顶部单行模型时间戳 + 液态玻璃胶囊 `[当前 | 历史 (N)]`，并通过 `insightMaxReadableWidth` 放宽音眸阅读区（非全屏 `820pt`、全屏聚焦 `860pt`）避免纵向留白带。
   - **极简静默 Chrome（Quiet Chrome）**：`NowPlayingTopBar` 在全屏/宽屏隐藏「正在播放」大字与无歌词时的「跟随播放」按钮；`#if os(macOS)` 隔离实现 `QuietChromeActivityObserver`（`NSEvent.addLocalMonitorForEvents` + 250ms 节流 + 3.5s 静置淡退至 `0.18`，悬停/Toast/性能模式下自动保持高亮与静态零唤醒）。
4. **切换性能与零卡顿治理**（`NowPlayingView.swift`、`ImmersiveLyricsView.swift`、`InsightDetailView.swift`、`LibraryModels.swift`）：
   - **按需懒挂载保活与隐藏态零唤醒**：窄窗 `[歌词 | 音眸]` 首次切换挂载后保持左右/主副视图存活，来回切换改为轻量 `opacity` + `allowsHitTesting` + `zIndex`（0.16s 淡切），消除全树销毁重建；`NowPlayingLyricsPanel` 新增 `isActiveVisibility` 在隐藏态自动卸载 15fps 扫光定时器与滚动监听，恢复可见时无动画精准对齐当前歌词行。
   - **音眸解析缓存与懒加载**：为 `InsightTaggedContentParser.parse` 引入 `NSCache` 缓存，并将 `InsightRichContentView` 与 `InsightTaggedRowsView` 切换为 `LazyVStack`。
   - **辅助歌词零离屏模糊与稳定高度**：`LyricsPresentationStyle.sideCompanion.maxBlurRadius` 归零取消 GPU 离屏模糊；固定 `adaptivePanelViewportHeight` 消除切换时底部进度条挂载引发的二次全树重排；移除双重弹簧冲突动画。

5. **macOS「正在播放」音眸即时生成交互闭环**（`InsightModelSelectionStore.swift`、`InsightAnalysisCoordinator.swift`、`NowPlayingPayloadStore.swift`、`PlayerViewModel.swift`、`NowPlayingView.swift`、`UIAccessibilityID.swift`）：
   - **共享模型选择与跨端平台识别**：新增 `InsightModelSelectionStore`（统一收口 AI 平台/模型缓存与按服务器隔离的 UserDefaults 默认偏好，与 `TrackDetailViewModel` 共用同一份记忆键名并同步迁出 `InsightGenerationState` 至 `SoniclensCore`）；`InsightAnalysisCoordinator` 修复跨端硬编码，按编译平台透传 `"macos"` / `"ipad"` / `"iphone"`。
   - **后台任务同步与缓存一致**：`NowPlayingPayloadStore` 新增 `fetchInsightsOnly` 与 `updateCachedInsights`，在生成完成后刷新全量音眸并回写本地缓存，消除再次打开仍命中“空音眸快照”的问题；`PlayerViewModel` 扩展 `beginInsightGeneration`、`confirmInsightGeneration`、`syncInsightJob` 与 10 秒轮询兜底对账，按 `job.matches(track:)` 与 `loadSequence` 双重校验杜绝切歌串台，且在 `resetPayload()` 彻底重置瞬态。
   - **空态生成 + 已有态低调重生成 UI**：`MacNowPlayingInsightPanel`（窄窗/聚焦）与 `MacNowPlayingTheaterInsightColumn`（宽屏三栏右翼）统一接入无框空态「生成音眸」液态玻璃按钮、原地「音眸生成中」状态及模型切换 `.sheet(isPresented:)` 选择确认；已有音眸态在顶栏新增低调 `sparkles` 重生成图标，支持换模型生成新版本保留全部历史版本，`NowPlayingTopBar` 宽屏收起胶囊亦实时显示 `· 生成中`。

---

## 3. 验证与审图结果
- **工程同步与单元测试**：`xcodegen generate --spec soniclens-bridge/project.yml` 退出码 `0`；`NowPlayingStageLayoutTests`（5 组多分辨率及状态边界测试 + 解析缓存单测 + `NowPlayingPayloadStore` 回写覆盖 / `PlayerViewModel` 防串台 / `InsightModelSelectionStore` 持久化 3 组新单测）全部通过。
- **离屏快照与亲眼审图**（`make ui-snapshots` 退出码 `0`）：逐张使用 `read_file` 核对 `now_playing_macos_compact_dual_1240x820.png`、`now_playing_macos_compact_insight_1240x820.png`、`now_playing_macos_compact_insight_empty_1240x820.png`、`now_playing_macos_compact_insight_generating_1240x820.png`、`now_playing_macos_fullscreen_dual_1728x1117.png`、`now_playing_macos_fullscreen_triple_1728x1117.png`、`now_playing_macos_fullscreen_triple_empty_1728x1117.png`、`now_playing_macos_fullscreen_insight_only_1728x1117.png`、`now_playing_macos_ultrawide_triple_2560x1440.png` 及回归快照；确认顶边齐平、无模型名重复、按钮尺寸克制、零截断重叠。
- **三端串行构建**：`make macos`、`make ipad`、`make ios` 依次执行均退出码 `0`。

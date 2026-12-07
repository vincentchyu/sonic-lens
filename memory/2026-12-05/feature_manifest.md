# Feature Manifest: 多监听源播放/暂停远程控制、全链路 Paused 状态与 macOS 空格快捷键 (2026-12-05)

## 1. 背景与目标
为 SonicLens macOS 客户端增加**空格键暂停/播放快捷键**及**底部播放条/全屏正在播放页播放暂停按钮**，并打通后端多监听源统一控制中枢。同时解决此前后端将暂停视同 `stop` 清空上下文导致“二次按空格无法恢复”的根本瓶颈。

---

## 2. 核心架构变更

### 2.1 公共控制契约与底层原子通道 (`common/`, `core/`)
- **枚举与接口 (`common/enum.go`, `common/types.go`)**：新增 `PlaybackControlAction`（`play` / `pause` / `toggle_play_pause`）、`PlaybackControlFailureReason`（`no_active_player` / `not_running` / `focus_mismatch` / `unsupported` / `execution_failed`）、可选接口 `PlaybackControlProvider` 与结构化异常 `PlaybackControlError`。
- **Apple Music (`core/applemusic/sciprt.go`, `internal/scrobbler/scrobbler_player_apple_music.go`)**：新增 `Play` / `Pause` / `PlayPause` AppleScript 指令包装，控制器侧先校验 `IsRunning` 防止冷启动拉起未运行进程。
- **Audirvana (`core/audirvana/sciprt.go`, `internal/scrobbler/scrobbler_player_audirvana.go`)**：复用 `CurrentOrResolveRunningApp` 兼容 Audirvana Studio 与 Origin，下发 `resume` / `pause` / `playpause`。
- **MediaRemote 三源（Roon / 网易云音乐 / Foobar2000）(`core/exec/exec.go`, `internal/scrobbler/scrobbler_player_media_control.go`)**：
  - 细化 `GetState`：同 `bundleIdentifier` 下 `Playing == false && Title != ""` 识别为 `PlayerStatePaused`；
  - 控制前严格校验系统 MediaRemote 活跃 `bundleIdentifier` 与目标匹配，焦点切至浏览器等应用时拦截返回 `focus_mismatch`，杜绝误操作网页媒体。

### 2.2 后端暂停态分离、慢轮询唤醒与控制中枢 (`internal/scrobbler/`)
- **状态机分离 (`scrobbler_player_checker.go`, `scrobbler_types.go`, `scrobbler_track_check_init.go`)**：
  - 新增 `pausedPlayingCache` 与 `lastActiveSource`；
  - 播放转暂停调用 `handlePauseEvent` 移出活跃播放缓存、存入暂停缓存并单次广播 `type: "paused"`（多源并存时若仍有其他源在播则不广播），保留封面、收藏缓存与 playback span 以便无缝恢复；
  - 仅在完全停止或退出且无其他活跃/暂停源时广播 `type: "stop"` 并收口 span；
  - 新增 `BasePlayerChecker.TriggerImmediateCheck()` 与 `wakeCh`，控制完成后立刻唤醒处于 60 秒慢轮询的检查器秒级对账；
  - 新增 `GetCurrentPlaybackSnapshot()` 供 WebSocket 新建连接首帧同步。
- **统一控制中枢 (`internal/scrobbler/playback_control.go`)**：
  - `ControlPlayback` 提供全局互斥与 250ms 防抖保护；
  - 多源目标裁决优先级：显式 `source` → `currentPlayingCache` 活跃源 → `pausedPlayingCache` 中 `lastActiveSource` → 其余在运行暂停源；
  - 根据实时状态把 `toggle_play_pause` 翻译为精确的 `play` / `pause` 执行。

### 2.3 API / WebSocket 与 Web 端兼容 (`core/websocket/`, `api/`, `static/`, `templates/`)
- `core/websocket/websocket.go` 新增 `SendToClient`；`/ws` 建立连接后立即推送当前 `now_playing` 或 `paused` 首帧快照。
- `api/player_control.go` & `api/server.go` 新增 `POST /api/player/control`（200 返回目标与状态，400 参数非法，409 返回结构化失败原因与 `active_bundle_id`），同步更新 `api/api.md`。
- `static/admin/realtime.js` 与 `templates/pages/lyrics_live.html` 兼容 `data.type === "paused"`，停止进度推进并保留当前歌曲信息。

### 2.4 客户端暂停态、空格快捷键与 UI 按钮 (`soniclens-bridge/`)
- **`SoniclensCore` (`Endpoints.swift`, `PlayerModels.swift`, `NowPlaying.swift`, `NowPlayingService.swift`, `AppStore.swift`)**：
  - `PlaybackActivityState` 新增显式 `.paused` 态（横幅显示 `"已暂停"`），显式 `isPaused == true` 免疫 25 秒静默淘汰；
  - `NowPlayingService` 消费 `paused` 消息并保留最近曲目上下文；
  - `AppStore` 新增可注入测试的 `controlPlayback(action:source:)`，内置单飞防重入与乐观状态更新。
- **macOS 空格快捷键 (`AppLayoutView.swift`)**：新增 `MacNowPlayingSpaceShortcut`，复用局部键盘监视器并增加 `NSSearchField`、`NSText`/`NSTextField`、输入法组字（`hasMarkedText`）、系统可激活控件（`NSButton` / `NSPopUpButton` / `NSSegmentedControl` / `NSSlider`）、Sheet/Modal 与修饰键防误触守卫。
- **播放/暂停 UI 控件 (`PlaybackBarView.swift`, `NowPlayingView.swift`, `PlayerViewModel.swift`, `UIAccessibilityID.swift`)**：
  - `PlaybackBarContentView` 与 `NowPlayingTopBar` 同步新增播放/暂停按钮（带无障碍 ID 与独立点击热区防止触发展开全屏页），并在 `NowPlayingPlaybackSyncBridge` 中保持对 iPad/iPhone 调用签名零破坏向后兼容。

---

## 3. 验证记录
- **Go 后端**：`go test -count=1 ./...` 全部包通过（新增 `core/applemusic`、`core/audirvana`、`core/exec`、`internal/scrobbler/playback_control_test.go`、`api/player_control_test.go` 单测）。
- **macOS 客户端与快照**：`make ui-snapshots` 退出码 `0`（全部 42 项 macOS 单测通过），已通过 `read_file` 审阅浅/深色播放条（含暂停态 `playback_bar_macos_paused_*`）与全屏正在播放页截图。
- **跨平台构建**：`make ios` 退出码 `0`；`make ipad` 串行验证中/已完成。

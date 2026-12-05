# 2026-11-24 特性清单：Apple Music 原生事件驱动 Helper + 客户端播放态与歌词超时治理

## 1. 核心问题与解决目标
1. **Apple Music 采集健壮度与实时性升级**：彻底消除每 3 秒 3 次 `osascript` 进程 fork、AppleScript 手工拼接 JSON 字符串、系统 Locale 日期脆弱性及切歌瞬态竞态，实现毫秒级事件驱动同步与无感降级兜底。
2. **客户端拉歌词误判暂停、空歌词与卡底色修复**：解决第三方歌词服务耗时较长（4–8s）叠加后端 `osascript` 偶发抖动时，Mac/Pad/Phone 客户端显示“已暂停/暂无歌词”且切歌氛围色卡顿的问题。

---

## 2. 后端改造清单（Apple Music 事件驱动 Helper + 降级脚本加固）

### 2.1 Swift 原生常驻 Helper (`tools/sonic-applemusic-helper/main.swift`)
- 零第三方依赖单文件 Swift CLI，通过 `swiftc -O -framework Foundation -framework AppKit -framework ScriptingBridge` 编译至 `./shell/bin/sonic-applemusic-helper`。
- **事件驱动**：订阅 `DistributedNotificationCenter` (`com.apple.Music.playerInfo`) 与 `NSWorkspace` (`didLaunch`/`didTerminate`)，切歌、播放、暂停、退出毫秒级推送 NDJSON 事件；播放中每 2s 仅刷新 `playerPosition`（元数据缓存 15s 刷新一次红心态）；空闲每 30s 发一次保活心跳。
- **绝不误拉起 Music.app**：先通过 `NSRunningApplication.runningApplications(withBundleIdentifier: "com.apple.Music")` 检查运行状态，未运行时绝不访问 `SBApplication` 属性。
- **标准 JSON & ISO8601**：使用原生 `JSONEncoder` 输出布尔/数值及 UTC ISO8601 日期，补全 `kind` 字段与 180ms 切歌竞态防抖补采，监控 `STDIN` 管道关闭与 `SIGTERM/SIGINT` 防止孤儿进程残留。

### 2.2 Go Helper 托管与透明降级 (`core/applemusic/helper_client.go`, `core/applemusic/sciprt.go`)
- **`HelperClient`**：自动探测可执行文件（`SONIC_LENS_APPLEMUSIC_HELPER` -> 同目录 -> `./shell/bin/sonic-applemusic-helper` -> PATH），使用 `telemetry.GoOnlySafe` 运行 supervisor：读取 NDJSON 流、在状态/曲目变更时通过 `eventCh` 唤醒主循环、45s 心跳看门狗与 `1s -> 2s -> 5s -> 15s` 指数退避重启。
- **无感降级**：Helper 二进制缺失或快照超过保鲜期（`40s`）时透明回退至 `core/applemusic/sciprt.go`（同步加固了 3s `osascript` 超时、18 个精简属性含 `kind` 字段、单次脚本采集与 `{"error":...}` 防护）。
- **Scrobbler 主循环集成**：在 `internal/scrobbler/scrobbler_types.go`、`scrobbler_player_checker.go`、`scrobbler_player_apple_music.go` 中引入包内可选接口 `snapshotPlayerController`、`eventDrivenPlayerController`、`collectorHealthProvider`；`IsFavorite` 在 15s 新鲜快照命中时直接复用内存收藏态；`/health` 通过 `scrobbler_async["Apple Music"].collector` 暴露采集模式（`helper` / `fallback`）与重启/事件统计。

---

## 3. 客户端改造清单（SoniclensCore + SoniclensBridge）

1. **放宽静默判停阈值**（`NowPlaying.swift`）：`pauseStaleTimeout` 由 `5s` 调整为 `12s`，`inactiveTimeout` 由 `10s` 调整为 `25s`。
2. **修复临时 Session 释放**（`APIClient.swift`）：带独立 `timeout` 创建的临时 `URLSession` 在请求结束时调用 `finishTasksAndInvalidate()`。
3. **隔离歌词与音眸请求**（`NowPlayingPayloadStore.swift`）：`/api/track-lyrics` 单独授予 `15s` 超时且与 `/api/track-insight` 独立 `do/catch`；歌词超时不吞掉已返回的音眸；仅完整快照才写入内存缓存避免空歌词锁死。
4. **加载态与重锚修复**（`PlayerViewModel.swift`、`PlaybackBarView.swift`、`ImmersiveLyricsView.swift`）：新增 `isLoadingLyrics` 区分「正在加载歌词…」与「暂无歌词」；修复 `.pausedStale` 冻结与恢复 `.active` 时的锚点重算消除进度跳变。
5. **三端缓存键对齐与氛围色并发**（`NowPlayingView.swift`、`PadNowPlayingView.swift`、`PhoneNowPlayingView.swift`）：补齐 macOS 端 `viewModel.load` 的 `trackNumber`/`discNumber` 命中预取缓存；三端背景氛围色提取与歌词加载并发启动。

---

## 4. 构建集成与测试覆盖
- `Makefile` 新增 `sonic-applemusic-helper` 目标；`shell/script/build_sonic-lens_launchctl.sh` 与 `stop_sonic-lens.sh` 联动编译与卸载清理。
- 单元测试覆盖：`core/applemusic/helper_client_test.go`、`core/applemusic/sciprt_unit_test.go`、`internal/scrobbler/scrobbler_player_checker_test.go`、`soniclens-bridge/SoniclensBridgeMacTests/NowPlayingLyricsSnapshotTests.swift`（含加载态离屏快照与 `read_file` 审图验收）。

## 5. 关联设计文档
- [Apple Music 原生事件驱动采集架构设计文档](../../docs/apple_music_event_driven_helper_design.md)

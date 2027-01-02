<p align="center">
  <img src="https://raw.githubusercontent.com/vincentchyu/sonic-lens/main/static/logo.svg" alt="SonicLens Logo" width="76" />
</p>

<h1 align="center">SonicLens</h1>

<p align="center">
  <strong>本地优先的个人音乐档案引擎、音眸解读工作台与 SwiftUI 原生三端客户端</strong>
</p>

<p align="center">
  活跃维护 · <code>Go 1.27+</code> · <code>macOS 14+</code> / <code>iOS 17+</code> / <code>iPadOS 17+</code>
</p>

<p align="center">
  <img src="https://raw.githubusercontent.com/vincentchyu/sonic-lens/main/static/img/promo/01_dashboard.gif" alt="SonicLens 声音志主页预览" width="90%" />
</p>

SonicLens 将分散在 Apple Music、Audirvana、Roon 等播放器中的听歌历史统一沉淀为本地数据资产，通过纯原生 SwiftUI 三端客户端（`soniclens-bridge`）和零构建 Web 数据控制台（Data Console），把零散的播放记录整理为可检索、可统计、可精读的「个人声音志」。

---

## 为什么选择 SonicLens

普通的 Scrobble 工具只负责把播放记录单向发往第三方平台；一旦平台停服或切换播放器，历史与上下文便随之割裂。SonicLens 将**播放流水**作为唯一事实源保留在本地，再围绕它组织曲库、评论与跨端体验：

| 维度 | 传统 Scrobble 脚本 | SonicLens |
| :--- | :--- | :--- |
| **数据主权** | 依赖第三方平台存储 | 本地数据库持久化全量播放流水与歌手/专辑/曲名/碟轨唯一身份，支持 Last.fm / ListenBrainz 同步 |
| **播放器接入** | 单一播放器或轮询脚本 | 统一接入 Apple Music（常驻 Swift 事件 Helper）、Audirvana、Roon 及 iOS 户外离线补录 |
| **深度内容** | 仅记录歌名与时间戳 | 音眸（多模型歌词翻译与深度乐评）、NeoDB 中文专辑简介与短评聚合 |
| **终端体验** | 无界面或简单网页 | 原生 SwiftUI 三端客户端，支持 SQLite + FTS5 检索、WebSocket 实时同步与长图分享 |

> [!NOTE]
> **边界说明**：SonicLens 专注于播放轨迹沉淀、曲库治理、AI 乐评与跨端浏览控制，**不替代**播放器本体的音频解码与流媒体播放；当前仓库尚未附带独立 `LICENSE` 文件，二次分发前请留意。

---

## 体验一览

以下动图均采集自真实运行的 `Soniclens Bridge`（macOS UI 2.0）与 `Data Console`（Admin Web 2.0），按使用动线精选展示，其余专题折叠按需展开。

### 专辑档案馆

高密度封面墙下钻至专辑详情，聚合 NeoDB 社区评分与短评、近 12 个月听歌轨迹、昼夜聆听生物钟，以及多版本 AI 专辑总评。

![SonicLens 专辑档案馆与下钻](https://raw.githubusercontent.com/vincentchyu/sonic-lens/main/static/img/promo/02_albums_flow.gif)

### 艺术家画廊与档案

浏览已建档艺人头像墙并关联 MusicBrainz 身份；下钻进入艺术家档案，聚合 Wikipedia 中文简介、多语别名、成员阵容、已收集唱片墙与热门曲目排行。

![SonicLens 艺术家画廊与档案](https://raw.githubusercontent.com/vincentchyu/sonic-lens/main/static/img/promo/06_artists_flow.gif)

### 正在播放舞台

`Cmd+J` 一键唤起沉浸式播放舞台，实时同步进度并高亮滚动歌词；切换顶部「音眸」胶囊即可边听边读。

![SonicLens 正在播放舞台](https://raw.githubusercontent.com/vincentchyu/sonic-lens/main/static/img/promo/04_now_playing.gif)

<details>
<summary>展开更多 macOS 客户端演示：曲目双栏精读 / 音眸工作台</summary>

#### 曲目全库与双栏精读

SQLite + FTS5 毫秒检索与收藏同步；曲目详情左栏排布结构化 LRC 歌词，右栏展示 AI 解读与英中对照。

![SonicLens 曲目全库与双栏精读](https://raw.githubusercontent.com/vincentchyu/sonic-lens/main/static/img/promo/03_tracks_flow.gif)

#### 音眸工作台与 Liner Notes 手记

汇总全部曲目与专辑级 AI 乐评，点击即可进入唱片内页手记长文阅读。

![SonicLens 音眸工作台](https://raw.githubusercontent.com/vincentchyu/sonic-lens/main/static/img/promo/05_insights_flow.gif)

</details>

### 数据控制台（Admin Web 2.0）

零构建 Native ES Modules 架构，完整覆盖全库 **28 张 MySQL 表**与 **4 级安全策略**（Tier 1 核心事实表禁用物理 `DELETE`，仅支持 `Dry-Run + Execute` 安全合并；Tier 4 派生统计快照表只读浏览与一键对账）：

#### 运维总览、双主题与运行健康

28 张业务表实时拓扑、深浅双主题切换、外部上报端熔断与播放器采集器实时健康监控。

![SonicLens Admin 运维总览与运行健康](https://raw.githubusercontent.com/vincentchyu/sonic-lens/main/static/img/promo/admin/01_overview_and_health.gif)

#### 专辑下钻工作台与外部元数据预审

一站式串联「基础信息 → 曲目与碟轨 → MusicBrainz 预审 Diff → NeoDB 中文资料 → 专辑音眸 → 播放流水」。

![SonicLens Admin 专辑工作台与 MB 预审](https://raw.githubusercontent.com/vincentchyu/sonic-lens/main/static/img/promo/admin/02_catalog_and_album_workbench.gif)

<details>
<summary>展开更多后台专题：曲目工作台 / 流水与同步 / 待归因工单 / 音眸与数据治理</summary>

#### 曲目工作台与歌词维护

![SonicLens Admin 曲目工作台](https://raw.githubusercontent.com/vincentchyu/sonic-lens/main/static/img/promo/admin/03_track_workbench.gif)

#### 播放流水、收藏事件与上报外发队列

![SonicLens Admin 流水与多端同步](https://raw.githubusercontent.com/vincentchyu/sonic-lens/main/static/img/promo/admin/04_playback_and_sync.gif)

#### 待归因工单与外部元数据缓存库

![SonicLens Admin 待归因工单与外部元数据](https://raw.githubusercontent.com/vincentchyu/sonic-lens/main/static/img/promo/admin/05_pending_and_external_meta.gif)

#### 音眸流水线与数据治理快照

![SonicLens Admin 音眸流水线与数据治理](https://raw.githubusercontent.com/vincentchyu/sonic-lens/main/static/img/promo/admin/06_ai_insights_and_governance.gif)

</details>

<details>
<summary>展开 iPhone 原生端截图（户外离线补录、灵动岛与分享长图）</summary>

出门使用 Apple Music 时在本地队列离线捕获播放记录，回家重连服务端后自动批量补录；同步支持灵动岛音眸任务进度与 390pt 分享长图。

| | | |
| :---: | :---: | :---: |
| ![iPhone 首页 1](https://raw.githubusercontent.com/vincentchyu/sonic-lens/main/static/img/apple/IPHONE/1-home1.PNG) | ![iPhone 首页 2](https://raw.githubusercontent.com/vincentchyu/sonic-lens/main/static/img/apple/IPHONE/1-home2.PNG) | ![iPhone 专辑页](https://raw.githubusercontent.com/vincentchyu/sonic-lens/main/static/img/apple/IPHONE/2-专辑1.PNG) |
| ![iPhone 曲目页](https://raw.githubusercontent.com/vincentchyu/sonic-lens/main/static/img/apple/IPHONE/3-曲目1.PNG) | ![iPhone 正在播放](https://raw.githubusercontent.com/vincentchyu/sonic-lens/main/static/img/apple/IPHONE/正在播放1.PNG) | ![iPhone 灵动岛](https://raw.githubusercontent.com/vincentchyu/sonic-lens/main/static/img/apple/IPHONE/4-灵动岛-1.PNG) |

</details>

---

## 快速开始

### 1. 安装 macOS 客户端

若你已部署服务端，可通过 Homebrew Cask 直接安装通用架构（Apple Silicon & Intel）桌面端：

```bash
brew install --cask vincentchyu/tap/soniclens-bridge
```

> [!TIP]
> 客户端当前为 Ad-hoc 自签名构建，首次打开若被 macOS Gatekeeper 拦截，可执行：
> ```bash
> xattr -dr com.apple.quarantine "/Applications/Soniclens Bridge.app"
> ```

### 2. 启动后端服务（Go 1.27+）

**唯一启动强依赖是 MySQL 8.0+**；Redis、Last.fm、ListenBrainz、AI 模型、NeoDB、歌词 API、对象存储与 Cloudflare D1 均为**可选依赖**（未配置会自动跳过或降级）。

1. 手动创建空库（仓库无独立 MySQL `.sql` 脚本，表结构由首次启动时开启 `isDev: true` 经 GORM `AutoMigrate` 自动创建）：
   ```sql
   CREATE DATABASE multimedia CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
   ```
2. 复制完整配置模板并修改 MySQL 密码（如需开箱即看「开发者 Top 10 唱片演示数据」，可将 `dev.seedDemoData` 设为 `true`，体验后用 `./sonic-lens seed clear` 一键清空；详见 [`SETUP.md`](SETUP.md)）：
   ```bash
   cp config/config.yaml.example config/config.yaml
   ```
3. 推荐按需安装 `brew install redis media-control`，然后用根目录 `Makefile` 一键编译并托管启动（默认监听 `8082` 端口）：

```bash
make init       # 编译 Go 后端并安装/重载 launchd 守护服务
make status     # 查看服务进程与 8082 端口状态
```

如需前台调试，也可直接构建运行：

```bash
go build -o sonic-lens && ./sonic-lens -c config/config.yaml
```

启动后访问 `http://127.0.0.1:8082/admin` 进入数据控制台（`GET /health` 返回 `status: ok` 即就绪），客户端在局域网内可通过 Bonjour 自动发现或手动填写地址连接。

---

## 架构与目录概览

| 目录 / 模块 | 职责说明 |
| :--- | :--- |
| `main.go` / `cmd/` | 服务总入口与统一挂载的 CLI 子命令 |
| `api/` | Gin REST 接口、缓存中间件与 WebSocket 实时广播（契约见 [`api/api.md`](api/api.md)） |
| `internal/model/` & `internal/logic/` | 数据访问层（GORM + 事务边界）与核心业务编排层 |
| `internal/scrobbler/` & `internal/sync/` | 播放器状态监听、Apple Music 事件采集、多端上报与 D1 增量同步 |
| `core/` | 基础设施底座（AI 多模型抽象、歌词解析、OTel 追踪、NeoDB、Redis、对象存储） |
| `templates/` & `static/` | Web 数据控制台模板与静态资源 |
| `soniclens-bridge/` | 原生 SwiftUI 三端客户端（共享 `SoniclensCore`，由 `project.yml` 经 XcodeGen 驱动） |

---

## 源码构建与常用指令

根目录 `Makefile` 统一代理后端服务、三端打包与单元测试（执行 `make help` 查看完整清单）：

```bash
make macos          # 编译 Release 版 Soniclens Bridge.app
make dmg            # 打包 macOS DMG + ZIP + SHA256 至 dist/
make install-macos  # 编译并覆盖安装到 /Applications 后重启客户端
make ios            # 编译验证 SoniclensBridgePhone (iOS)
make ipad           # 编译验证 SoniclensBridgePad (iPadOS)
make test           # 运行 Go 全量单元测试
make clean          # 清理 dist/ 与 .derivedData/ 构建缓存
```

修改客户端工程配置前，请先编辑 [`soniclens-bridge/project.yml`](soniclens-bridge/project.yml) 后生成 `.xcodeproj`（要求 `XcodeGen >= 2.45.3`）：

```bash
cd soniclens-bridge && xcodegen generate
```

---

## 延伸文档

- 完整部署、建库与外部账号配置：[`SETUP.md`](SETUP.md)
- 架构复杂度与技术难点：[docs/PROJECT_DIFFICULTY_ANALYSIS.md](docs/PROJECT_DIFFICULTY_ANALYSIS.md)
- 客户端架构与模块边界：[soniclens-bridge/Docs/ARCHITECTURE.md](soniclens-bridge/Docs/ARCHITECTURE.md) · [CLIENT_MODULE_BOUNDARY.md](soniclens-bridge/Docs/CLIENT_MODULE_BOUNDARY.md)
- 构建、打包与 API 映射：[BUILD_AND_VERIFY.md](soniclens-bridge/Docs/BUILD_AND_VERIFY.md) · [PACKAGING_AND_LAUNCH.md](soniclens-bridge/Docs/PACKAGING_AND_LAUNCH.md) · [API_MAPPING.md](soniclens-bridge/Docs/API_MAPPING.md)
- SigNoz 日志采集示例：[config/otelcol/filelog_signoz.yaml.example](config/otelcol/filelog_signoz.yaml.example)

<p align="center">
  <img src="static/logo.svg" alt="SonicLens Logo" width="76" />
</p>

<h1 align="center">SonicLens</h1>

<p align="center">
  <strong>本地优先的个人音乐资产引擎、AI 音眸解读工作台与 SwiftUI 原生三端客户端</strong>
</p>

<p align="center">
  状态：<strong>活跃开发中</strong>（个人主力自用与持续迭代） · 后端：<code>Go 1.27+</code> · 客户端：<code>macOS 14.0+</code> / <code>iOS 17.0+</code> / <code>iPadOS 17.0+</code>
</p>

SonicLens 将分散在 Apple Music、Audirvana、Roon 等播放器中的听歌历史统一沉淀为你自己的本地数据资产，并通过 Web 管理后台与纯原生 SwiftUI 三端客户端（`soniclens-bridge`）组织为可检索、可统计、可深度解读与分享的「个人声音志」。

---

## 为什么选择 SonicLens

普通的 Scrobble 工具只负责把播放记录单向发往第三方平台；一旦平台停服或切换播放器，历史与上下文便随之割裂。SonicLens 从底层将**播放事实流水（Single Source of Truth）**保留在本地，并围绕个人听歌资产构建完整闭环：

| 维度 | 传统 Scrobble 脚本 | SonicLens |
| :--- | :--- | :--- |
| **数据主权** | 依赖第三方平台存储 | 本地数据库持久化全量播放流水与曲库六元组身份，支持 Last.fm 双向同步 |
| **播放器接入** | 单一播放器或轮询脚本 | 统一接入 Apple Music（Swift 原生常驻事件 Helper）、Audirvana、Roon 及 iOS 户外离线补录 |
| **深度内容** | 仅记录歌名与时间戳 | 多模型流式 **AI 音眸（SonicLens）** 歌词翻译与深度乐评、NeoDB 中文专辑简介与短评聚合 |
| **终端体验** | 无界面或简单网页 | 纯原生 SwiftUI 三端客户端（macOS / iPadOS / iPhone），支持 FTS5 检索、WebSocket 秒级同步与分享长图 |

> [!NOTE]
> **边界说明**：SonicLens 专注于播放轨迹沉淀、曲库归因、AI 乐评与跨端浏览控制，**不替代**播放器本体的音频解码与流媒体播放；同时当前仓库尚未附带独立 `LICENSE` 文件，二次分发前请留意。

---

## 快速开始

### 1. 安装 macOS 客户端（仅需体验客户端）

若你已部署服务端，可通过 Homebrew Cask 直接安装通用架构（Apple Silicon & Intel）桌面端：

```bash
brew install --cask vincentchyu/tap/soniclens-bridge
```

> [!TIP]
> 客户端当前为开源 Ad-hoc 自签名构建，首次打开若被 macOS Gatekeeper 拦截，可执行放行命令：
> ```bash
> xattr -dr com.apple.quarantine "/Applications/Soniclens Bridge.app"
> ```

### 2. 启动后端服务（Go 1.27+）

准备配置文件并补齐你的 Last.fm 与数据库/AI 凭据：

```bash
cp config/config.yaml.example config/config.yaml
```

推荐依赖（按需安装）：`brew install redis media-control`。随后使用根目录 `Makefile` 一键编译并托管启动（默认监听 `8082` 端口）：

```bash
make init       # 编译 Go 后端并安装/重载 launchd 守护服务
make status     # 查看服务进程与 8082 端口状态
```

如需前台调试运行，也可直接构建启动：

```bash
go build -o sonic-lens && ./sonic-lens
```

启动后访问本地 Web 管理端（如 `http://127.0.0.1:8082`）查看看板或进行曲库/流派运维，客户端在局域网内可通过 Bonjour 自动发现或手动填写服务端地址连接。

---

## 功能专题演示（macOS 原生端）

以下动图均直接采集自真实运行的 `Soniclens Bridge`（macOS），按业务功能流独立演示：

### 1. Dashboard · 声音志主页全功能流

支持 `7 天 / 30 天 / 90 天 / 1 年` 全维度周期联动、声景脉冲热力图、流派分布，以及第二屏个人声音档案与常听创作者统计。

![SonicLens Dashboard 声音志主页演示](static/img/promo/01-dashboard.gif)

### 2. Albums · 专辑库到详情与 Tab 切换

高保真封面墙搭配音眸完成度金环标识；下钻专辑详情可查看 NeoDB 社区评分、多碟曲目清单、近 12 个月聆听生物钟，并切换「音眸」Tab 阅读专辑级深度总评。

![SonicLens 专辑库到详情与 Tab 切换演示](static/img/promo/02-albums-flow.gif)

### 3. Tracks · 曲目列表到详情（歌词 & 音眸）

曲目全库支持 FTS5 毫秒检索与收藏同步；进入曲目详情后采用双栏布局，左栏展示完整 LRC 歌词，右栏展示 AI 音眸深度解读与多模型版本切换。

![SonicLens 曲目列表到详情演示](static/img/promo/03-tracks-flow.gif)

### 4. Now Playing · 正在播放沉浸式舞台

黑胶质感沉浸式舞台，实时同步播放进度并高亮滚动歌词；支持一键切换顶部「音眸」胶囊实现边听边读与英中歌词对照。

![SonicLens 正在播放沉浸式舞台演示](static/img/promo/04-now-playing.gif)

### 5. SonicLens · 音眸工作台全流程

汇总全部曲目与专辑级 AI 乐评，支持按分析对象筛选并进入 Liner Notes 手记详情阅读逐行对照。

![SonicLens 音眸工作台演示](static/img/promo/05-insights-flow.gif)

<details>
<summary>查看更多静态截图：Web 后台管理 & iPhone 原生移动端</summary>

#### Web 后台管理端

| | |
| :---: | :---: |
| ![Web 后台主页 1](static/img/home2.png) | ![Web 后台主页 2](static/img/home1.png) |
| ![Web 后台统计](static/img/home3.png) | ![Web 后台音眸](static/img/lens1.png) |
| ![Web 歌词视图 1](static/img/lrc1.png) | ![Web 歌词视图 2](static/img/lrc2.png) |

#### iPhone 原生移动端（含灵动岛与长图分享）

| | | |
| :---: | :---: | :---: |
| ![iPhone 首页 1](static/img/apple/IPHONE/1-home1.PNG) | ![iPhone 首页 2](static/img/apple/IPHONE/1-home2.PNG) | ![iPhone 专辑页](static/img/apple/IPHONE/2-专辑1.PNG) |
| ![iPhone 曲目页](static/img/apple/IPHONE/3-曲目1.PNG) | ![iPhone 正在播放 1](static/img/apple/IPHONE/正在播放1.PNG) | ![iPhone 灵动岛](static/img/apple/IPHONE/4-灵动岛-1.PNG) |

</details>

---

## 架构与目录概览

| 目录 / 模块 | 职责说明 |
| :--- | :--- |
| `main.go` / `cmd/` | 服务总入口与统一挂载的 CLI 子命令 |
| `api/` | Gin REST 接口、缓存中间件与 WebSocket 实时广播（路由契约见 [`api/api.md`](api/api.md)） |
| `internal/model/` & `internal/logic/` | 数据访问层（GORM + 事务边界）与核心业务编排层 |
| `internal/scrobbler/` & `internal/sync/` | 播放器状态监听、Apple Music 事件采集、Last.fm 与 D1 增量同步 |
| `core/` | 基础设施底座（AI 多模型抽象、歌词解析、Telemetry OTel、NeoDB、Redis、对象存储） |
| `templates/` & `static/` | Web 后台页面模板与静态资源 |
| `soniclens-bridge/` | 纯原生 SwiftUI 三端客户端（共享 `SoniclensCore`，由 `project.yml` 经 XcodeGen 驱动） |

---

## 源码构建与常用指令

根目录 `Makefile` 统一代理后端服务、三端客户端打包与单元测试（执行 `make help` 查看完整清单）：

```bash
make macos          # 编译 Release 版 Soniclens Bridge.app
make dmg            # 完整打包 macOS DMG + ZIP + SHA256 至 dist/
make install-macos  # 编译并覆盖安装到 /Applications 后重启客户端
make ios            # 编译验证 SoniclensBridgePhone (iOS)
make ipad           # 编译验证 SoniclensBridgePad (iPadOS)
make test           # 运行 Go 全量单元测试
make clean          # 清理 dist/ 与 .derivedData/ 构建缓存
```

修改客户端工程配置前，请先编辑 [`soniclens-bridge/project.yml`](soniclens-bridge/project.yml) 后再生成 `.xcodeproj`（要求 `XcodeGen >= 2.45.3`）：

```bash
cd soniclens-bridge && xcodegen generate
```

---

## 延伸文档

- 架构复杂度与技术难点分析：[docs/PROJECT_DIFFICULTY_ANALYSIS.md](docs/PROJECT_DIFFICULTY_ANALYSIS.md)
- 客户端架构与模块边界：[soniclens-bridge/Docs/ARCHITECTURE.md](soniclens-bridge/Docs/ARCHITECTURE.md) · [CLIENT_MODULE_BOUNDARY.md](soniclens-bridge/Docs/CLIENT_MODULE_BOUNDARY.md)
- 客户端构建、打包与 API 映射：[BUILD_AND_VERIFY.md](soniclens-bridge/Docs/BUILD_AND_VERIFY.md) · [PACKAGING_AND_LAUNCH.md](soniclens-bridge/Docs/PACKAGING_AND_LAUNCH.md) · [API_MAPPING.md](soniclens-bridge/Docs/API_MAPPING.md)
- SigNoz 日志采集示例配置：[config/otelcol/filelog_signoz.yaml.example](config/otelcol/filelog_signoz.yaml.example)

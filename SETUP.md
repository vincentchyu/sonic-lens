# SonicLens 后端部署与配置指南

本文档补充 `README.md` 的「快速开始」，说明首次部署时**必须准备的前置条件**、**数据库构建与初始化方式**、**各项依赖的强弱级别**，以及**常见外部账号与可选服务的配置方法**。

> 所有敏感凭据只填写在本地 `config/config.yaml` 中（已在 `.gitignore` 中忽略），切勿提交到仓库。

---

## 一、依赖分级：哪些必需，哪些可选

| 组件 / 服务 | 是否启动必需 | 缺失或连不上时的行为 | 用途 |
| :--- | :---: | :--- | :--- |
| **MySQL 8.0+** | **必需** | 连接失败直接退出（`failed to initialize database`） | 全量播放流水、曲库实体、外部元数据与音眸结果的主存储 |
| **Go 1.27+** | **构建必需** | — | 编译服务端二进制与 CLI 子命令 |
| **Redis** | 可选 | 打印 `continuing without Redis` 警告后继续运行 | 接口读缓存、负缓存、ListenBrainz MBID 反查缓存 |
| **Last.fm** | 可选 | 未配置 `apiKey` / `sharedSecret` 时跳过初始化，`/health` 提示告警 | 听歌上报（Scrobble）、正在播放与收藏同步 |
| **ListenBrainz** | 可选 | 默认 `enabled: false` 关闭 | 第二上报端与收藏同步 |
| **AI 大模型** | 可选 | 启动时不强校验；仅发起「音眸分析」任务时按需调用 | 歌词翻译、曲目解读与专辑音眸生成 |
| **歌词服务**（LrcAPI / Musixmatch） | 可选 | 未配置时跳过或抓取失败，不影响播放记录 | 自动补全 LRC / 纯文本歌词 |
| **NeoDB** | 可选 | 默认走公开 API，`apiToken` 可留空 | 专辑中文简介、标签与社区短评聚合 |
| **对象存储**（MinIO / S3 / R2） | 可选 | 默认 `enabled: false`；开启但初始化失败时回退内存封面存储 | 专辑封面与艺术家头像持久化 |
| **Cloudflare D1** | 可选 | 默认 `syncEnabled: false` 关闭 | 定期将本地数据同步到 Cloudflare D1 |
| **OpenTelemetry / SigNoz** | 可选 | 默认 `disabled: true` 关闭 | 分布式链路追踪与排障可观测性 |
| **Bonjour** | 可选 | 未开启时客户端手动输入服务端地址即可 | 局域网内自动发现服务端 |

> **最小可启动前提**：只需准备好 **MySQL 8.0+** 并写好 `database.mysql`、`http.port`、`isDev: true`，其余外部账号和服务都可以先不配，等服务跑起来后再逐项按需开启。

---

## 二、数据库构建与初始化

### 1. 有没有 SQL 初始化脚本？

**目前仓库没有独立的 MySQL `.sql` 初始化脚本。**

- 仓库中唯一的 `.sql` 文件是 [`cloudflare/d1_schema.sql`](cloudflare/d1_schema.sql)，它**仅用于可选的 Cloudflare D1 同步**，不能直接导入 MySQL。
- MySQL 表结构由 Go 代码中的 GORM `AutoMigrate`（[`internal/model/init.go`](internal/model/init.go)）自动创建与补齐。

### 2. 首次建库步骤

1. **手动创建空数据库**（推荐使用 `utf8mb4` 字符集）：

   ```sql
   CREATE DATABASE multimedia
     CHARACTER SET utf8mb4
     COLLATE utf8mb4_unicode_ci;
   ```

   （若使用 Docker 运行本地 MySQL，可参考 `docker exec -i <容器名> mysql -uroot -p<密码> -e "CREATE DATABASE IF NOT EXISTS multimedia CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;"`）

2. **首次启动时开启 `isDev: true` 自动建表**：

   在 `config/config.yaml` 顶层设置 `isDev: true`，服务端启动执行 `model.InitDB` 时会自动对 `mysqlAutoMigrateModels` 中的全部 29 个模型（含 `track_lyrics`、专辑、曲目、播放流水、收藏事件、外发队列、待归因工单、外部元数据、音眸任务与 8 张 `*_stat` 统计表）执行 `AutoMigrate`。

3. **建表完成后**：可将 `isDev` / `dev.autoMigrate` 改回 `false`，避免每次重启都重复扫描表结构（后续版本新增字段时再临时开启即可）。

### 3. 一键体验「开发者 Top 10 唱片演示数据」（可选）

如果你想在启动后立刻看到完整的声音志、热力图、封面墙和 AI 音眸效果，只需在 `config/config.yaml` 中开启 `dev.seedDemoData`：

```yaml
isDev: true
dev:
  autoMigrate: true     # 自动建表
  seedDemoData: true    # 仅在空库时导入开发者 Top 10 珍藏唱片
```

- **严格空库守卫**：仅当 `album` 与 `track_play_records` 均为 `0` 行时才执行导入，已有个人数据时安全跳过。
- **离线封面与标识**：10 张专辑封面与 6 位艺人头像已内置于 `static/seed/`，零外网依赖；播放流水统一标记来源为 `Developer Top 10`，后台总览会展示欢迎提示。
- **正式使用前一键清空**：
  ```bash
  ./sonic-lens seed status    # 查看演示数据状态
  ./sonic-lens seed clear     # 一键清空演示数据（保留真实播放记录）
  ./sonic-lens seed import    # 空库手动导入演示数据
  ```

---

## 三、最小可启动配置模板（`config/config.yaml`）

可直接从仓库自带的完整模板复制并修改数据库密码：

```bash
cp config/config.yaml.example config/config.yaml
```

核心必需段与推荐默认值如下（其余外部账号段均已包含在 `config/config.yaml.example` 中且默认关闭/留空）：

```yaml
# 首次建表时设为 true，自动执行 GORM AutoMigrate；日常运行可改回 false
isDev: true

http:
  port: "8082"

log:
  path: "./.logs"
  level: "info" # debug / info / warn / error

# 唯一强依赖：MySQL 8.0+
database:
  mysql:
    host: "127.0.0.1"
    port: 3306
    user: "root"
    password: "your_mysql_password"
    database: "multimedia"
    maxOpenConns: 100
    maxIdleConns: 10
    connMaxLifetimeMinutes: 60
    connMaxIdleTimeMinutes: 10

# 可选：Redis（未安装或连不上会自动降级继续运行）
redis:
  host: "127.0.0.1"
  port: 6379
  username: ""
  password: ""
  db: 0

# 可选：局域网自动发现（供 macOS / iPadOS / iOS 客户端自动连接）
bonjour:
  enabled: true
  name: "SonicLens"
  serviceType: "_soniclens._tcp"

# 可选：要监听的播放器列表（按需保留）
# 可选值参考：Apple Music / Audirvana / Roon / Foobar2000 / NetEase Music
scrobblers:
  - "Apple Music"

# 可选：统计定时刷新
dashboard:
  statRefreshEnabled: true
  statRefreshIntervalMinutes: 10
  heavyStatRefreshIntervalMinutes: 60
  heavyStatOnlyOnNewPlay: true
  topN: 10
  trendDays: 180
  hourlyTrendDays: 0
```

---

## 四、可选外部服务与账号配置

按需把以下配置段追加到 `config/config.yaml` 中：

### 1. Last.fm（听歌上报 / 收藏同步）

1. 在 Last.fm 开发者后台申请 API Key 与 Shared Secret。
2. 填入 `config/config.yaml`：

```yaml
lastfm:
  applicationName: "sonic-lens"
  apiKey: "your_lastfm_api_key"
  sharedSecret: "your_lastfm_shared_secret"
  registeredTo: "your_lastfm_username"
  userLoginToken: ""      # 可留空；首次授权后可填入
  userUsername: "your_lastfm_username"
  userPassword: "your_lastfm_password"
```

> 建议首次调试时在前台运行 `./sonic-lens`，避免无会话缓存时出现交互式鉴权等待；不需要 Last.fm 时将 `apiKey` 和 `sharedSecret` 留空即可自动跳过。

### 2. ListenBrainz（第二上报端）

在 ListenBrainz 个人设置中获取 User Token：

```yaml
listenbrainz:
  enabled: true
  baseUrl: "https://api.listenbrainz.org"
  userToken: ""           # 推荐通过环境变量 LISTENBRAINZ_USER_TOKEN 注入
  username: "your_username"
  timeoutSeconds: 15

# 可选：控制多端路由目标；留空时自动并行启用已初始化的实现端
scrobbleProviders:
  scrobbleTargets: ["lastfm", "listenbrainz"]
  nowPlayingTargets: ["lastfm", "listenbrainz"]
  favoriteTargets: ["lastfm", "listenbrainz"]
```

### 3. AI 大模型（音眸分析功能）

仅在需要生成曲目/专辑音眸时配置。支持通过 `ai.provider` 选择默认平台（目前代码结构体支持 `omlx`、`gemini`、`ollama`、`doubao`）：

```yaml
ai:
  provider: "ollama"      # omlx / gemini / ollama / doubao
  multiStep: true
  ollama:
    host: "http://127.0.0.1:11434"
    model: "qwen:latest"
  omlx:
    apiKey: ""
    baseUrl: "http://127.0.0.1:8000/v1"
    model: ""
  gemini:
    apiKey: ""
    baseUrl: ""
    model: "gemini-3-flash-preview"
```

### 4. NeoDB（专辑中文简介与社区评分）

默认走公开 API，不填 `apiToken` 也可做基础检索：

```yaml
neodb:
  baseUrl: "https://neodb.social/api"
  apiToken: ""            # 可选，或通过环境变量 NEODB_API_TOKEN 注入
  timeoutSeconds: 8
  excludeHandles: []      # 填写要过滤掉的自引用账号，避免自引短评进入音眸上下文
```

### 5. 歌词服务（LrcAPI / Musixmatch）

```yaml
lyrics:
  lrcApi:
    baseUrl: "http://127.0.0.1:28883/api/v1/lyrics/single"
    token: ""

musixmatch:
  apiKey: ""
```

### 6. 对象存储（MinIO / S3 / Cloudflare R2）

不开启时封面会回退到内存存储；需要持久化封面与艺术家头像时开启：

```yaml
objectStorage:
  enabled: true
  provider: "s3"
  endpoint: "http://127.0.0.1:9000"
  bucket: "album"
  region: "auto"
  accessKeyId: "your_access_key"        # 也支持环境变量 OBJECT_STORAGE_ACCESS_KEY_ID
  secretAccessKey: "your_secret_key"    # 也支持环境变量 OBJECT_STORAGE_SECRET_ACCESS_KEY
  cdnUrl: ""
  basePrefix: "v1"
  originalPrefix: "originals/"
  thumbnailPrefix: "thumbnails/"
  forcePathStyle: true
  useSSL: false
```

### 7. Cloudflare D1 增量同步与 OpenTelemetry

- **Cloudflare D1**：默认关闭（`cloudflare.syncEnabled: false`）。若要开启，先用 Wrangler 创建 D1 数据库并执行初始化表结构：

  ```bash
  wrangler d1 execute <db_name> --file=./cloudflare/d1_schema.sql
  ```

  随后在 `config/config.yaml` 中使用驼峰字段名配置（对应 `config.go` 的 `yaml` tag：`accountId`、`apiToken`、`d1DatabaseId`、`syncEnabled`、`syncInterval`）。

- **OpenTelemetry / SigNoz**：默认 `telemetry.disabled: true` 关闭；需要链路追踪时改为 `false` 并配置 OTLP gRPC 地址 `telemetry.endpoint`。

---

## 五、启动与就绪验收

1. **托管启动（推荐）**：

   ```bash
   make init       # 编译 Go 后端并安装/重载 launchd 守护服务
   make status     # 检查进程与 8082 端口
   make logs       # 查看运行日志
   ```

   或前台调试运行：

   ```bash
   go build -o sonic-lens && ./sonic-lens -c config/config.yaml
   ```

2. **健康检查**：

   ```bash
   curl -sf http://127.0.0.1:8082/health
   ```

   返回 `"status":"ok"` 即表示服务就绪；若未配置 Last.fm / ListenBrainz 或常驻采集 Helper，接口会在 `scrobble_providers` / `collector` 字段中如实反映状态，不影响主库与后台使用。

3. **打开后台与连接客户端**：
   - Web 数据控制台：`http://127.0.0.1:8082/admin`
   - 运行健康监控：`http://127.0.0.1:8082/admin#/health`
   - macOS / iPadOS / iOS 客户端：局域网内通过 Bonjour 自动发现，或手动填写 `http://<本机局域网IP>:8082`。

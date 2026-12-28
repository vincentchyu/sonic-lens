# NeoDB 按播放流水标记专辑已听

## 目标

在管理后台专辑详情的 NeoDB 中文资料页增加“按播放记录标记已听”操作，减少专辑维护完成后手动查找流水、计算完成时间并切换到 NeoDB 标记的步骤。

## 实现

- `internal/model.GetAlbumPlayTimeSummary` 按结构化 `album_id` 查询所有非空 `play_time`，不按来源、入库状态或上报状态筛选，并计算算术平均时间及样本数。
- `internal/logic/neodb.Service` 提供预览与执行编排：要求专辑存在、NeoDB 绑定已确认且存在有效播放流水；读取当前个人 shelf 状态；执行时重新读取绑定与流水摘要，不采信客户端的时间值。
- 执行调用 NeoDB SDK `MarkItem`，写入 `complete` shelf 和平均时间，显式关闭联邦发布。
- `album_neodb.listened_marked_at` 保存 NeoDB 标记自身的时间：远端已有 `complete` 时取 shelf 响应的 `created_time`，本次新标记成功时保存提交的流水平均时间。绑定读取只消费本地字段；历史空值不会批量查询，用户发起流程后才按需检查远端。
- 刷新 NeoDB 元数据快照时，DAO 保留既有 `listened_marked_at`，避免快照 upsert 清除本地状态。
- `api/album_neodb.go` 增加预览及执行端点，并区分参数/资源错误、Token 未配置、NeoDB API 错误和内部错误。
- 管理后台先展示专辑、平均时间、流水数与既有状态，再由用户二次确认后发起写入；取消不会写入。已在本地确认的专辑刷新页面后显示“已标记已听”。

## API

- `GET /api/albums/:id/neodb/listened-preview`
- `POST /api/albums/:id/neodb/mark-listened`

## 验证

- 通过：`go test -count=1 ./api ./internal/logic/neodb ./internal/logic/insight ./internal/model`。
- 通过：`node --check static/admin/pages/album_detail.js`。
- 通过：`git diff --check`。
- 通过：`/Users/vincent/.asdf/installs/golang/1.27.1/go/bin/go test -count=1 ./api ./internal/logic/neodb ./internal/logic/insight ./internal/model`；为 `internal/logic/insight/neodb_context_test.go` fixture 补齐 `listened_marked_at` 后四个包全部通过。
- 通过：`node --check static/admin/pages/album_detail.js && git diff --check`。
- 全量 `go test -count=1 ./...` 此轮未重跑；此前失败原因是 `pendingalbum` 与 `track` 包多项 SQLite fixture 缺少 `track.merged_into_track_id` 列，与 NeoDB 改动无关。
- 未执行真实 NeoDB 账号写入。

# 锁定专辑 NeoDB 元数据冻结与提示合并

## 背景

已锁定专辑 (sync_status=4) 的 NeoDB 标签存在三处不一致：顶部横幅文案错误复用 MB 措辞；页面同时出现两条黄色锁定横幅；「刷新快照 / 解绑 / 编辑本地字段 / 搜索绑定」按钮在锁定态照常可点且后端无拦截，悄悄破坏「已锁定=只读冻结」语义。

## 决策（方案 B：区分事实与元数据）

- 「标记已听」属于播放事实记录，锁定态**仍然放行**（前后端均不拦截）。
- NeoDB 绑定/刷新快照/解绑/本地字段编辑/候选搜索绑定属于元数据维护，锁定态**前后端双重冻结**。
- 锁定提示统一由页面顶部一条 alert-banner 承载，各标签不再重复渲染横幅。

## 改动

### 后端
- `internal/logic/neodb/service.go`：新增 `ErrAlbumLocked`；`BindAlbum` / `RefreshAlbum` / `UnbindAlbum` 入口校验 `sync_status=4` 拒绝操作；`MarkAlbumListened` 不受限。
- `internal/model/admin_meta_content_dao.go`：`AdminUpdateAlbumNeoDB` 事务内校验所属专辑锁定态，锁定拒绝修改本地字段（与 `AdminUpdateAlbumFields` 口径一致）。
- 单测：新增 `TestLockedAlbumFreezesNeoDBMetaOps` 覆盖四个冻结操作与「标记已听」放行；既有绑定测试显式设为非锁定状态。

### 前端
- `static/admin/pages/album_detail.js`：NeoDB 标签锁定态禁用「刷新快照 / 解绑 / 编辑本地字段 / 搜索」按钮（带 title 提示），候选区显示冻结说明；「标记已听」保留可用；删除标签内重复横幅，顶部统一横幅文案扩展覆盖 NeoDB 冻结范围。

### 文档
- `api/api.md`：bind / refresh / delete / mark-listened / admin album-neodbs PUT 补充锁定态行为说明。

## 影响范围
- `internal/logic/neodb/service.go`、`internal/logic/neodb/service_test.go`
- `internal/model/admin_meta_content_dao.go`
- `static/admin/pages/album_detail.js`
- `api/api.md`

## 验收关注
- 锁定专辑 NeoDB 标签仅一条黄色横幅，冻结按钮置灰带提示，「标记已听」可正常执行。
- 直接调用 API（绕过前端）对锁定专辑 bind/refresh/unbind/admin PUT 均被拒绝；mark-listened 成功。
- 解锁后全部维护操作恢复可用。

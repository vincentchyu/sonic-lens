# NeoDB 候选置顶已标记已听条目

## 背景

在专辑 NeoDB 标签搜索候选时，用户可能已在 NeoDB 上把某些版本标记为「已完成/已听」。此时候选仍按消歧评分
排序，已标记条目混在中间，用户需逐个辨认，且误绑到当前专辑后还得重新标记已听时间。

## 改动

### 后端：候选附加个人标记状态并置顶已听候选
- `CandidateView` 新增 `marked_listened` / `my_mark_shelf_type` / `my_marked_at` 字段。
- `RemoteClient` 接口新增 `GetMyMarksByItems(ctx, uuids)`，`SearchCandidates` 评分排序后批量查询当前用户
  对全部候选的个人标记；`shelf_type == complete` 的候选 `MarkedListened=true`，并用稳定排序把已听候选置顶
  （组内维持原评分顺序）。
- 未配置 NeoDB Token（`ErrTokenRequired`）或任何查询失败时静默降级：候选照常返回，不置顶、不标注。

### 前端：置顶徽标 + 已标记候选二次确认
- 候选卡片对已标记「已完成」显示绿色「✓ 已标记听过 · 标记时间」徽标并高亮边框；其他个人标记类型显示
  「你的标记：想听/在读/已放弃」提示。
- 搜索命中已标记候选时 toast 提示「其中 N 个你已标记听过，已置顶」。
- 已标记候选的绑定按钮文案变为「绑定（你已标记听过）」，点击弹二次确认，避免误绑到当前专辑。

## 影响范围
- `internal/logic/neodb/service.go`、`internal/logic/neodb/service_test.go`
- `static/admin/pages/album_detail.js`
- `api/api.md`（`/api/albums/:id/neodb/candidates` 响应新增字段说明）

## 验收关注
- 配置 NeoDB Token 后，搜索结果中已标记「已完成」的候选置顶并显示徽标与标记时间。
- 未配置 Token 或 NeoDB 查询失败时，候选正常返回、不置顶、不误标。
- 已标记候选点绑定弹二次确认；确认后才绑定当前专辑。
- 单元测试 `TestSearchCandidatesPinsMarkedListened` 与 `TestSearchCandidatesDegradesWithoutToken` 覆盖置顶与降级。

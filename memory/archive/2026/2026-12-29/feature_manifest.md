# 专辑详情页 NeoDB 顺序维护体验优化

## 背景

批量维护 NeoDB 中文资料时，用户在专辑详情页标记「已听」后，需要返回上级列表、重新翻找下一张、再进入
NeoDB 标签，重复动作繁琐。同时标记成功提示与「已标记」状态未回显实际标记日期，用户无法一眼确认写入时间。

## 改动

### NeoDB 标记日期回显（纯前端提示优化）
- `mark-listened` 成功提示优先展示响应中的 `listened_marked_at`（实际持久化的标记时间，覆盖远端补记场景），
  缺失时回退到流水平均时间，并附流水条数。
- 预览阶段命中远端已有「已完成」标记（`already_marked`）时，提示补记的标记日期，而非仅显示「NeoDB 已标记为已听」。
- 后端无改动：`MarkAlbumListened` / `PreviewMarkAlbumListened` 响应本已回填 `listened_marked_at`。

### 专辑详情页「下一张专辑」按钮（纯前端，sessionStorage 顺序快照）
- 新增 `static/admin/core/album_nav.js`：列表页写入当前视图顺序快照，详情页读取后解析下一张，返回
  `null`（无快照或不在列表）/ `undefined`（已是最后一张）/ 下一张 id 三态。
- 列表页 `load()` 拿到数据后把当前页 id 顺序与排序/筛选上下文写入 `sessionStorage`（键 `sl_admin_album_nav`）。
- 详情页顶栏动作区新增「下一张专辑 →」按钮，按快照三态渲染（启用/置灰/禁用），点击
  `navigate('/albums/{nextId}', { tab: 'neodb' })`，跳转后自动停在「NeoDB 中文资料」标签，不自动标记。
- 到当前列表最后一张时按钮置灰并提示「已是当前列表最后一张」；不在快照中时禁用并提示从列表进入。

## 影响范围
- `static/admin/core/album_nav.js`（新增）
- `static/admin/pages/albums.js`
- `static/admin/pages/album_detail.js`
- 后端、数据库表、`api/api.md` 均未改动。

## 验收关注
- 从列表进入任意专辑，顶栏出现「下一张专辑 →」，点击按列表顺序跳到下一张并停在 NeoDB 标签。
- 顺序推进到当前页最后一张时按钮置灰；直接刷新详情页或从非列表入口进入时按钮禁用且无 JS 报错。
- 标记成功后提示含标记日期；远端已标记资源在预览阶段即回显标记日期。
- 已知取舍：`sessionStorage` 仅当前标签页有效，刷新详情页或新标签打开需回列表重新进入。

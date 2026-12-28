# 管理后台列表页分页组件统一置底布局

## 背景

此前 `static/admin/components/data_table.js` 中 `useStickyFooter = Boolean(selectable || footerActionsHtml)`，导致只有播放流水、收藏事件、Scrobble 待发表等传了 `selectable` / `footerActionsHtml` 的页面才有「数据区内部滚动 + 分页栏置底贴边」布局，其余列表页分页条跟在表格后面随页面滚动，全站不一致。

## 变更内容

- `static/admin/components/data_table.js`：
  - 新增 `stickyFooter = true` 默认参数，`useStickyFooter` 直接取该值——全站 21 处 `renderDataTable` 调用（albums / tracks / play_records / artists / genres / favorite_events / lyrics / insights / insight_feedbacks / insight_jobs / llm_logs / change_logs / scrobble_outbox / track_albums / pending_albums / governance / external_meta）默认统一为置底贴边布局；嵌入小面板的只读表格可显式传 `stickyFooter: false` 退回普通流式分页条。
  - 置底模式下 `table-wrap` 追加 `table-wrap-scroll` 类、分页栏追加 `pagination-bar-sticky` 类；布局改为纯 CSS flex 链路：`.console-content` 加 `console-content-fill`（纵向 flex、overflow hidden），表格宿主加 `table-host-fill`（flex:1、min-height:0），宿主嵌在标签页容器内时沿祖先链逐级下放 `table-host-fill`（遇 `.panel` 中断，面板内部保持自然文档流）；每次渲染先清除旧标记避免标签页切换类名残留。不再使用 JS 逐像素计算 max-height（初版实现依赖 JS 计算高度，实测在部分页面未真正置底，已重构）。
  - `static/admin/pages/artists.js`：`syncTabUI` 同步把 `table-host-fill` 挂到当前激活的标签面板（`#arProfilesPane` / `#arAliasesPane`），否则激活面板缺失标记会断掉 flex 置底链路。
  - `static/admin/pages/insight_jobs.js`：「执行监控」标签不走 `renderDataTable`，切入时清除宿主与容器上的置底标记，恢复自然文档流。
  - `static/admin/app.js`：`renderCurrentRoute` 在每次路由切换渲染前清除 `#pageRoot` 上遗留的 `console-content-fill` / `table-host-fill` 标记——否则从列表页跳转到概览/健康/详情等不用分页组件的页面时，残留的 `overflow:hidden` 会导致整页无法滚动。
  - 批量操作按钮统一对齐播放流水模式：`static/admin/pages/favorite_events.js` 的「批量应用选中事件」、`static/admin/pages/scrobble_outbox.js` 的「重试选中 / 忽略选中」从页头 `page-actions` 收进分页栏 `footerActionsHtml`（带 `data-footer-action` 与「已选 N 条」实时计数回显）；scrobble_outbox 的「清理7天前已完成」属全局操作不依赖勾选，保留页头。纯 CRUD 页面（专辑/曲目/流派等）的新建/合并按钮按设计保留页头，不迁移。
  - 分页控件新增页码直达窗口（最多 7 个页码，首尾省略号收拢，当前页高亮 `btn-primary` + `aria-current="page"`），点击页码按 `(page-1)*limit` 换算 offset 触发 `onPageChange`。
- `static/admin/css/console.css`：新增 `.console-content-fill`（纵向 flex、overflow hidden、`padding-bottom: 0`）与 `.table-host-fill`（flex:1、min-height:0、内部纵向 flex）规则；`.console-content-fill > :not(.table-host-fill)` 固定其余直接子元素不伸缩，宿主保留可收缩能力，避免头部较高时分页栏被挤出可视区。置底模式下收掉容器底部 48px 内边距，分页栏底边与视口底边完全贴合（CDP 实测 gap=0）。`.table-wrap-scroll`、`.pagination-bar-sticky`、`.pagination-ellipsis` 样式此前已存在。

## 验证

- `node --check static/admin/components/data_table.js` 通过。
- 无头 Chrome 渲染 `localhost:8082/admin`：`#/play-records`、`#/albums`、`#/artists`、`#/genres`、`#/governance`、`#/external-meta`、`#/pending-albums`、`#/tracks`、`#/insight-jobs?tab=list` 均正确挂载 `console-content-fill` + `table-host-fill`，且输出 `table-wrap table-wrap-scroll` + `pagination-bar pagination-bar-sticky`；`#/insight-jobs`（监控标签）无置底标记，保持自然文档流。
- 路由切换回归：`#/overview`、`#/health`、`#/album-detail` 等无分页组件页面 `#pageRoot` 不再残留 `console-content-fill`，页面可正常滚动。
- 无头 Chrome 转储 `#/favorite-events` 与 `#/scrobble-outbox`：分页栏 `pagination-bulk-actions` 内分别渲染 `data-footer-action="apply"` 与 `retry`/`dismiss` 按钮；收藏事件页已无 `page-actions`，Scrobble 页仅保留全局「清理」按钮。

## 影响范围

纯前端共享组件改动，后端与表结构不变；artists / pending_albums / external_meta 的多标签表格互斥渲染，不会同时出现多个置底容器。

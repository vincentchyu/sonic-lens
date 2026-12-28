import { api } from '../core/api.js';
import { esc, fmtTime, prettyJSON, outboxStatusMeta, filterChip } from '../core/format.js';
import { renderDataTable } from '../components/data_table.js';
import { openJSONDrawer } from '../components/edit_drawer.js';
import { showToast } from '../components/toast.js';

export async function renderScrobbleOutbox(root, ctx) {
    const state = { status: ctx.params.status || '', provider: '', op_type: '', limit: 50, offset: 0, selected: new Set() };

    root.innerHTML = `
        <div class="page-header">
            <div>
                <h1 class="page-title">上报外发队列 (scrobble_outbox)</h1>
                <p class="page-subtitle">按上报端独立记账的幂等外发表 · 支持死信重试、人工完结与历史清理</p>
            </div>
            <div class="page-actions">
                <button class="btn btn-danger" id="obCleanupBtn">清理7天前已完成</button>
            </div>
        </div>
        <div class="filter-bar">
            <select class="select" id="obStatus">
                <option value="">全部状态</option>
                <option value="pending" ${state.status === 'pending' ? 'selected' : ''}>待重试 (pending)</option>
                <option value="dead" ${state.status === 'dead' ? 'selected' : ''}>死信 (dead)</option>
                <option value="done" ${state.status === 'done' ? 'selected' : ''}>已完成 (done)</option>
            </select>
            <select class="select" id="obProvider">
                <option value="">全部平台</option>
                <option value="lastfm">Last.fm</option>
                <option value="listenbrainz">ListenBrainz</option>
            </select>
            <select class="select" id="obOpType">
                <option value="">全部类型</option>
                <option value="scrobble">scrobble · 上报</option>
                <option value="favorite">favorite · 收藏</option>
            </select>
            <button class="btn btn-primary" id="obSearchBtn">查询</button>
        </div>
        <div id="obTableHost"></div>
    `;

    let currentItems = [];
    const load = async () => {
        const res = await api.get('/api/admin/scrobble-outbox', {
            status: state.status, provider: state.provider, op_type: state.op_type, limit: state.limit, offset: state.offset,
        });
        currentItems = res.items || [];
        // 与播放流水页对齐：勾选相关的批量按钮收口到分页栏，勾选计数实时回显；
        // 「清理7天前已完成」是全局操作不依赖勾选，保留在页头。
        const buildFooterActionsHtml = () => {
            const selectedHint = state.selected.size > 0
                ? `<span class="pagination-selected-hint">已选 <strong>${state.selected.size}</strong> 条</span>`
                : '';
            return `
                ${selectedHint}
                <button class="btn btn-sm" data-footer-action="retry" title="将勾选的待重试/死信记录重置为待重试">重试选中</button>
                <button class="btn btn-sm" data-footer-action="dismiss" title="将勾选记录标记为人工忽略，不再自动重试">忽略选中</button>
            `;
        };
        renderDataTable({
            container: root.querySelector('#obTableHost'),
            rows: res.items || [], total: res.total || 0, limit: state.limit, offset: state.offset,
            selectable: true, selectedIds: state.selected,
            footerActionsHtml: buildFooterActionsHtml(),
            onFooterAction: (act) => {
                if (act === 'retry') retrySelected();
                else if (act === 'dismiss') dismissSelected();
            },
            onSelectionChange: () => { syncFooterSelectionHint(); },
            onPageChange: (n) => { state.offset = n; load(); },
            onChipFilter: (key, val) => {
                if (key === 'status') { state.status = val; root.querySelector('#obStatus').value = val; }
                else if (key === 'provider') { state.provider = val; root.querySelector('#obProvider').value = val; }
                else if (key === 'op_type') { state.op_type = val; root.querySelector('#obOpType').value = val; }
                state.offset = 0; load();
            },
            onRowAction: (act, row) => {
                if (act === 'view') openJSONDrawer({ title: `Outbox Payload #${row.id}`, data: prettyJSON(row.payload_json) });
            },
            columns: [
                { key: 'id', label: 'ID', cls: 'cell-mono' },
                { key: 'provider', label: '平台', render: (r) => filterChip(r.provider, 'info', 'provider', r.provider) },
                { key: 'op_type', label: '类型', render: (r) => filterChip(r.op_type === 'favorite' ? '收藏同步' : '播放上报', '', 'op_type', r.op_type, r.op_type === 'favorite' ? 'op_type=favorite：外部平台收藏/取消收藏异步补推任务（点击筛选）' : 'op_type=scrobble：外部平台播放记录异步补推任务（点击筛选）') },
                { key: 'ref_id', label: 'ref_id', cls: 'cell-mono', render: (r) => {
                    if (r.op_type === 'scrobble' && Number(r.ref_id) > 0) {
                        return `<a class="fk-link" href="#/play-records?id=${encodeURIComponent(r.ref_id)}" title="查看播放流水 #${esc(r.ref_id)}">#${esc(r.ref_id)}</a>`;
                    }
                    return `<span title="收藏同步去重哈希键">${esc(r.ref_id)}</span>`;
                }},
                { key: 'status', label: '状态', render: (r) => {
                    const m = outboxStatusMeta(r.status);
                    return filterChip(m.text, m.cls, 'status', r.status, `${m.desc}（点击筛选）`);
                }},
                { key: 'retry_count', label: '重试', cls: 'cell-mono' },
                { key: 'last_error', label: '最后错误', cls: 'cell-truncate' },
                { key: 'updated_at', label: '更新时间', render: (r) => fmtTime(r.updated_at) },
                { key: 'actions', label: '操作', render: () => `<button class="btn btn-sm" data-row-action="view">Payload</button>` },
            ],
        });
    };

    root.querySelector('#obSearchBtn').onclick = () => {
        state.status = root.querySelector('#obStatus').value;
        state.provider = root.querySelector('#obProvider').value;
        state.op_type = root.querySelector('#obOpType').value;
        state.offset = 0;
        load();
    };
    const getActionableIds = () => {
        const doneSet = new Set(currentItems.filter((x) => x.status === 'done').map((x) => x.id));
        return Array.from(state.selected).filter((id) => !doneSet.has(id));
    };

    const syncFooterSelectionHint = () => {
        const actionsEl = root.querySelector('#obTableHost .pagination-bulk-actions');
        if (!actionsEl) return;
        let hint = actionsEl.querySelector('.pagination-selected-hint');
        if (state.selected.size === 0) {
            hint?.remove();
            return;
        }
        if (!hint) {
            hint = document.createElement('span');
            hint.className = 'pagination-selected-hint';
            actionsEl.prepend(hint);
        }
        hint.innerHTML = `已选 <strong>${state.selected.size}</strong> 条`;
    };

    const retrySelected = async () => {
        if (!state.selected.size) { showToast('请先勾选记录', 'warn'); return; }
        const ids = getActionableIds();
        if (!ids.length) { showToast('所选记录均处于已完成终态，无需重试', 'warn'); return; }
        await api.post('/api/admin/scrobble-outbox/retry', { ids });
        showToast(`已将 ${ids.length} 条记录重置为待重试`, 'ok'); state.selected.clear(); load();
    };
    const dismissSelected = async () => {
        if (!state.selected.size) { showToast('请先勾选记录', 'warn'); return; }
        const ids = getActionableIds();
        if (!ids.length) { showToast('所选记录均处于已完成终态，无需忽略', 'warn'); return; }
        await api.post('/api/admin/scrobble-outbox/dismiss', { ids });
        showToast(`已标记忽略 ${ids.length} 条记录`, 'ok'); state.selected.clear(); load();
    };
    root.querySelector('#obCleanupBtn').onclick = async () => {
        const res = await api.del('/api/admin/scrobble-outbox/cleanup', { days: 7 });
        showToast(`已清理 ${res.deleted || 0} 条已完成记录`, 'ok'); load();
    };

    ctx.setPageRefresh(load);
    await load();
}

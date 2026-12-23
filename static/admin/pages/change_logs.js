import { api } from '../core/api.js';
import { esc, fmtTime, changeOpMeta, filterChip } from '../core/format.js';
import { renderDataTable } from '../components/data_table.js';
import { openEditDrawer } from '../components/edit_drawer.js';
import { showToast } from '../components/toast.js';
import { CHANGE_ENTITY_TYPE_OPTIONS, CHANGE_OP_OPTIONS } from '../core/enums.js';

export async function renderChangeLogs(root, ctx) {
    const rawEntityID = ctx.params.entity_id || (/^\d+$/.test(ctx.params.keyword || '') ? ctx.params.keyword : '');
    const state = { entity_type: ctx.params.entity_type || '', entity_id: rawEntityID, operation: ctx.params.operation || '', limit: 50, offset: 0 };

    root.innerHTML = `
        <div class="page-header">
            <div>
                <h1 class="page-title">增量变更日志 (library_change_log)</h1>
                <p class="page-subtitle">驱动 Bridge 客户端增量同步的权威游标日志</p>
            </div>
            <div class="page-actions"><button class="btn btn-primary" id="clBumpBtn">+ 手动推送变更信号</button></div>
        </div>
        <div class="filter-bar">
            <select class="select" id="clEntity">
                <option value="">全部实体</option>
                <option value="album">album</option>
                <option value="track">track</option>
            </select>
            <input class="input" id="clEntityId" type="number" placeholder="entity_id" value="${esc(state.entity_id)}" style="width:120px;" />
            <select class="select" id="clOp">
                <option value="">全部操作</option>
                <option value="upsert">upsert · 新增/更新</option>
                <option value="delete">delete · 删除</option>
            </select>
            <button class="btn btn-primary" id="clSearchBtn">查询</button>
        </div>
        <div id="clTableHost"></div>
    `;

    const load = async () => {
        const res = await api.get('/api/admin/library-change-logs', state);
        renderDataTable({
            container: root.querySelector('#clTableHost'),
            rows: res.items || [], total: res.total || 0, limit: state.limit, offset: state.offset,
            onPageChange: (n) => { state.offset = n; load(); },
            onChipFilter: (key, val) => {
                if (key === 'entity_type') { state.entity_type = val; root.querySelector('#clEntity').value = val; }
                else if (key === 'operation') { state.operation = val; root.querySelector('#clOp').value = val; }
                state.offset = 0; load();
            },
            columns: [
                { key: 'id', label: 'Version (ID)', cls: 'cell-mono' },
                { key: 'entity_type', label: '实体', render: (r) => filterChip(r.entity_type, 'info', 'entity_type', r.entity_type) },
                { key: 'entity_id', label: 'entity_id', render: (r) => `<a class="fk-link" href="#/${r.entity_type === 'album' ? 'albums' : 'tracks'}/${r.entity_id}">#${r.entity_id}</a>` },
                { key: 'operation', label: '操作', render: (r) => {
                    const m = changeOpMeta(r.operation);
                    return filterChip(m.text, m.cls, 'operation', r.operation, `${m.desc}（点击筛选）`);
                }},
                { key: 'created_at', label: '时间', render: (r) => fmtTime(r.created_at) },
            ],
        });
    };

    root.querySelector('#clSearchBtn').onclick = () => {
        state.entity_type = root.querySelector('#clEntity').value;
        state.entity_id = root.querySelector('#clEntityId').value.trim();
        state.operation = root.querySelector('#clOp').value;
        state.offset = 0;
        load();
    };
    root.querySelector('#clEntityId').addEventListener('keydown', (e) => {
        if (e.key === 'Enter') root.querySelector('#clSearchBtn').click();
    });
    root.querySelector('#clBumpBtn').onclick = () => openEditDrawer({
        title: '手动追加增量同步信号',
        fields: [
            { name: 'entity_type', label: '实体类型', type: 'select', options: CHANGE_ENTITY_TYPE_OPTIONS, default: 'album', onChange: (val, { pickers }) => {
                pickers.entity_id?.setRelation(val);
            }},
            { name: 'entity_id', label: '关联实体 (entity_id)', type: 'relation', relation: 'album' },
            { name: 'operation', label: '操作类型', type: 'select', options: CHANGE_OP_OPTIONS, default: 'upsert' },
        ],
        onSave: async (p) => { await api.post('/api/admin/library-change-logs/bump', p); showToast('变更信号已写入', 'ok'); load(); },
    });

    ctx.setPageRefresh(load);
    await load();
}

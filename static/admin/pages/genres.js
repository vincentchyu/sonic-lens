import { api } from '../core/api.js';
import { esc } from '../core/format.js';
import { renderDataTable } from '../components/data_table.js';
import { openEditDrawer } from '../components/edit_drawer.js';
import { openMergeModal } from '../components/merge_modal.js';
import { showToast } from '../components/toast.js';
import { withButtonBusy } from '../core/ui.js';

export async function renderGenres(root, ctx) {
    const state = { keyword: ctx.params.keyword || '', sort: 'play_count', limit: 50, offset: 0 };

    root.innerHTML = `
        <div class="page-header">
            <div>
                <h1 class="page-title">流派权威库 (genre)</h1>
                <p class="page-subtitle">全站唯一流派标准源 · 支持归因沙盒、未匹配映射、新建/编辑与安全合并（禁止物理删有播放量的流派）</p>
            </div>
            <div class="page-actions">
                <button class="btn" id="gnReconcileBtn">全量流派对账</button>
                <button class="btn" id="gnMergeBtn">合并流派</button>
                <button class="btn btn-primary" id="gnCreateBtn">+ 新增流派</button>
            </div>
        </div>
        <div class="panel">
            <div class="panel-header"><h3 class="panel-title">流派归因沙盒 (Resolver Sandbox)</h3></div>
            <div style="display:flex;gap:8px;">
                <input class="input" id="gnTestInput" placeholder="输入原始流派文本（如 中國流行樂; Pop）..." style="flex:1;" />
                <button class="btn btn-primary" id="gnTestBtn">解析测试</button>
            </div>
            <div id="gnTestOutput" style="margin-top:10px;"></div>
        </div>
        <div id="gnUnmatchedPanel"></div>
        <div class="filter-bar">
            <input class="input" id="gnKeyword" placeholder="搜索英文名或中文译名..." value="${esc(state.keyword)}" style="width:220px;" />
            <select class="select" id="gnSort">
                <option value="play_count">播放量降序</option>
                <option value="name_asc">英文名 A-Z</option>
                <option value="updated_at_desc">最近更新</option>
                <option value="created_at_desc">最近创建</option>
            </select>
            <button class="btn" id="gnSearchBtn">查询</button>
        </div>
        <div id="gnTableHost"></div>
    `;

    const load = async () => {
        const res = await api.get('/api/genres', {
            keyword: state.keyword, sort: state.sort, limit: state.limit, offset: state.offset,
        });
        renderDataTable({
            container: root.querySelector('#gnTableHost'),
            rows: res.genres || [],
            total: res.total || 0,
            limit: state.limit,
            offset: state.offset,
            onPageChange: (n) => { state.offset = n; load(); },
            onRowAction: (act, row) => {
                if (act === 'edit') {
                    openEditDrawer({
                        title: `编辑流派 #${row.id}`,
                        initial: row,
                        fields: [
                            { name: 'name', label: '英文标准名 (name)' },
                            { name: 'name_zh', label: '中文译名 (name_zh)' },
                        ],
                        onSave: async (p) => {
                            await api.put(`/api/genres/${row.id}`, p);
                            showToast('流派已更新并刷新缓存', 'ok');
                            load();
                        },
                    });
                } else if (act === 'merge') {
                    openMergeModal({ title: '安全合并流派', endpoint: '/api/admin/genres/merge', defaultSourceId: row.id, label: 'Genre ID', entityType: 'genre_id', onMerged: load });
                }
            },
            columns: [
                { key: 'id', label: 'ID', cls: 'cell-mono' },
                { key: 'name', label: '英文名 (name)', render: (r) => `<strong>${esc(r.name)}</strong>` },
                { key: 'name_zh', label: '中文译名', render: (r) => esc(r.name_zh || '-') },
                { key: 'play_count', label: '播放数', cls: 'cell-mono' },
                { key: 'actions', label: '操作', render: () => `<div class="cell-actions"><button class="btn btn-sm" data-row-action="edit">编辑</button><button class="btn btn-sm" data-row-action="merge">合并</button></div>` },
            ],
        });
    };

    const loadUnmatched = async () => {
        const panel = root.querySelector('#gnUnmatchedPanel');
        try {
            const res = await api.get('/api/genres/unmatched');
            const list = res.unmatched || [];
            if (!list.length) { panel.innerHTML = ''; return; }
            panel.innerHTML = `
                <section class="panel" style="border-color:rgba(245,158,11,0.35);">
                    <div class="panel-header">
                        <h3 class="panel-title" style="color:var(--warn);">待人工干预未归因流派 (${list.length})</h3>
                    </div>
                    <div style="display:flex;flex-wrap:wrap;gap:8px;">
                        ${list.map((raw) => `<button class="btn btn-sm" data-map-raw="${esc(typeof raw === 'string' ? raw : (raw.raw_genre || raw.name || ''))}">${esc(typeof raw === 'string' ? raw : (raw.raw_genre || raw.name || ''))} → 映射</button>`).join('')}
                    </div>
                </section>
            `;
            panel.onclick = (e) => {
                const raw = e.target.closest('[data-map-raw]')?.dataset.mapRaw;
                if (!raw) return;
                openEditDrawer({
                    title: `映射未归因流派: ${raw}`,
                    initial: { raw_genre: raw, target_genre: '', target_genre_zh: '' },
                    fields: [
                        { name: 'raw_genre', label: '原始流派', readOnly: true },
                        { name: 'target_genre', label: '目标标准英文流派 (必填)', type: 'relation', relation: 'genre', allowCustom: true, onSelect: (item, { form }) => {
                            const zhEl = form.elements.namedItem('target_genre_zh');
                            if (item && item.name_zh && zhEl && !zhEl.value.trim()) zhEl.value = item.name_zh;
                        }},
                        { name: 'target_genre_zh', label: '目标中文译名 (可选)' },
                    ],
                    onSave: async (p) => {
                        await api.post('/api/genres/map', { raw_genre: raw, target_genre: p.target_genre, target_genre_zh: p.target_genre_zh });
                        showToast(`已将 ${raw} 映射至 ${p.target_genre}`, 'ok');
                        loadUnmatched();
                        load();
                    },
                });
            };
        } catch {
            panel.innerHTML = '';
        }
    };

    root.querySelector('#gnTestBtn').onclick = async (e) => {
        const raw = root.querySelector('#gnTestInput').value.trim();
        if (!raw) return;
        await withButtonBusy(e.currentTarget, '解析中...', async () => {
            const res = await api.post('/api/genres/resolve-test', { raw_genre: raw });
            root.querySelector('#gnTestOutput').innerHTML = `<pre class="diff-preview">${esc(JSON.stringify(res, null, 2))}</pre>`;
            showToast('解析测试完成', 'ok');
        });
    };
    root.querySelector('#gnSearchBtn').onclick = () => {
        state.keyword = root.querySelector('#gnKeyword').value.trim();
        state.sort = root.querySelector('#gnSort').value;
        state.offset = 0;
        load();
    };
    root.querySelector('#gnKeyword').addEventListener('keydown', (e) => {
        if (e.key === 'Enter') root.querySelector('#gnSearchBtn').click();
    });
    root.querySelector('#gnReconcileBtn').onclick = async (e) => {
        await withButtonBusy(e.currentTarget, '对账中...', async () => {
            await api.post('/api/genres/reconcile');
            showToast('流派对账完成', 'ok');
            load();
        });
    };
    root.querySelector('#gnMergeBtn').onclick = () => openMergeModal({ title: '安全合并流派', endpoint: '/api/admin/genres/merge', label: 'Genre ID', entityType: 'genre_id', onMerged: load });
    root.querySelector('#gnCreateBtn').onclick = () => openEditDrawer({
        title: '新建流派',
        fields: [
            { name: 'name', label: '英文标准名 (name)' },
            { name: 'name_zh', label: '中文译名 (name_zh)' },
        ],
        onSave: async (p) => { await api.post('/api/genres', p); showToast('流派已创建', 'ok'); load(); },
    });

    ctx.setPageRefresh(() => { loadUnmatched(); load(); });
    await loadUnmatched();
    await load();
}

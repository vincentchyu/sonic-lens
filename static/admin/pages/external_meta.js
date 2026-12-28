import { api } from '../core/api.js';
import { artistLinkHTML } from '../core/artist_nav.js';
import { esc, fmtTime, prettyJSON } from '../core/format.js';
import { renderDataTable } from '../components/data_table.js';
import { openEditDrawer, openJSONDrawer } from '../components/edit_drawer.js';
import { confirmAction } from '../components/confirm_modal.js';
import { openUnlinkModal } from '../components/unlink_modal.js';
import { showToast } from '../components/toast.js';

export async function renderExternalMeta(root, ctx) {
    const state = { tab: ctx.params.tab || 'album_neodb', keyword: ctx.params.keyword || '', limit: 50, offset: 0 };

    root.innerHTML = `
        <div class="page-header">
            <div>
                <h1 class="page-title">外部元数据 (MusicBrainz / NeoDB)</h1>
                <p class="page-subtitle">全局审计与维修 release_mb、album_release_mb、album_neodb 三张表</p>
            </div>
        </div>
        <div class="tabs-bar">
            <button class="tab-btn ${state.tab === 'album_neodb' ? 'active' : ''}" data-tab="album_neodb">NeoDB 绑定 (album_neodb)</button>
            <button class="tab-btn ${state.tab === 'album_release_mb' ? 'active' : ''}" data-tab="album_release_mb">专辑 MB 绑定 (album_release_mb)</button>
            <button class="tab-btn ${state.tab === 'release_mb' ? 'active' : ''}" data-tab="release_mb">MB 发行缓存 (release_mb)</button>
        </div>
        <div class="filter-bar">
            <input class="input" id="emKeyword" placeholder="搜索专辑/艺人/UUID/MBID/ID..." value="${esc(state.keyword)}" style="width:240px;" />
            <button class="btn" id="emSearchBtn">查询</button>
        </div>
        <div id="emTableHost"></div>
    `;

    const load = async () => {
        const host = root.querySelector('#emTableHost');
        if (state.tab === 'album_neodb') {
            const res = await api.get('/api/admin/album-neodbs', { keyword: state.keyword, limit: state.limit, offset: state.offset });
            renderDataTable({
                container: host, rows: res.items || [], total: res.total || 0, limit: state.limit, offset: state.offset,
                onPageChange: (n) => { state.offset = n; load(); },
                onRowAction: async (act, row) => {
                    if (act === 'edit') {
                        openEditDrawer({
                            title: `编辑 NeoDB 绑定 #${row.id}`, initial: row, wide: true,
                            fields: [
                                { name: 'title', label: 'title' },
                                { name: 'company', label: '厂牌 (company)' },
                                { name: 'release_date', label: 'release_date' },
                                { name: 'neodb_uuid', label: 'neodb_uuid' },
                                { name: 'neodb_url', label: 'neodb_url', full: true },
                                { name: 'confirmed', label: '已确认绑定', type: 'checkbox' },
                                { name: 'description', label: '中文简介', type: 'textarea', rows: 6, full: true },
                            ],
                            onSave: async (p) => { await api.put(`/api/admin/album-neodbs/${row.id}`, p); showToast('已更新', 'ok'); load(); },
                        });
                    } else if (act === 'refresh') {
                        await api.post(`/api/albums/${row.album_id}/neodb/refresh`);
                        showToast('已从 NeoDB 刷新快照', 'ok');
                        load();
                    }
                },
                columns: [
                    { key: 'id', label: 'ID', cls: 'cell-mono' },
                    { key: 'album_id', label: '专辑', render: (r) => `<a class="fk-link" href="#/albums/${r.album_id}">#${r.album_id}</a> ${esc(r.album_name)}<div class="form-hint">${artistLinkHTML(r.album_artist, 0, { cls: 'form-hint' })}</div>` },
                    { key: 'title', label: 'NeoDB 标题', render: (r) => `<strong>${esc(r.title)}</strong><div class="form-hint">${esc(r.neodb_uuid)} ${r.neodb_url ? `<a class="fk-link" href="${esc(r.neodb_url)}" target="_blank" rel="noopener">↗ 原页</a>` : ''}</div>` },
                    { key: 'rating', label: '评分', render: (r) => r.rating ? `${r.rating} (${r.rating_count})` : '-' },
                    { key: 'confirmed', label: '状态', render: (r) => r.confirmed ? '<span class="chip ok">已确认</span>' : '<span class="chip warn">未确认</span>' },
                    { key: 'actions', label: '操作', render: () => `<div class="cell-actions"><button class="btn btn-sm" data-row-action="edit">编辑</button><button class="btn btn-sm" data-row-action="refresh">刷新</button></div>` },
                ],
            });
        } else if (state.tab === 'album_release_mb') {
            const res = await api.get('/api/admin/album-release-mbs', { keyword: state.keyword, limit: state.limit, offset: state.offset });
            renderDataTable({
                container: host, rows: res.items || [], total: res.total || 0, limit: state.limit, offset: state.offset,
                onPageChange: (n) => { state.offset = n; load(); },
                onRowAction: async (act, row) => {
                    if (act === 'edit') {
                        openEditDrawer({
                            title: `编辑专辑 MB 绑定 #${row.id}`, initial: row,
                            fields: [
                                { name: 'release_mb_id', label: 'MB 发行缓存 (release_mb_id)', type: 'relation', relation: 'release_mb', onSelect: (item, { form }) => {
                                    const mbidEl = form.elements.namedItem('mbid');
                                    if (item && mbidEl) mbidEl.value = item.mbid || '';
                                }},
                                { name: 'mbid', label: 'MBID', full: true },
                                { name: 'confirmed', label: '已确认', type: 'checkbox' },
                            ],
                            onSave: async (p) => { await api.put(`/api/admin/album-release-mbs/${row.id}`, p); showToast('已更新', 'ok'); load(); },
                        });
                    } else if (act === 'unlink') {
                        await openUnlinkModal({
                            kind: 'album_release_mb',
                            row,
                            onConfirm: async () => {
                                await api.del(`/api/admin/album-release-mbs/${row.id}`);
                                showToast('已解绑', 'ok');
                                load();
                            },
                        });
                    }
                },
                columns: [
                    { key: 'id', label: 'ID', cls: 'cell-mono' },
                    { key: 'album_id', label: '专辑', render: (r) => `<a class="fk-link" href="#/albums/${r.album_id}">#${r.album_id}</a> ${esc(r.album_name)}` },
                    { key: 'mbid', label: 'MBID', cls: 'cell-mono', render: (r) => `${esc(r.mbid)} ${r.mbid ? `<a class="fk-link" href="https://musicbrainz.org/release/${encodeURIComponent(r.mbid)}" target="_blank" rel="noopener">↗ MB</a>` : ''}` },
                    { key: 'release_name', label: 'MB 发行名' },
                    { key: 'confirmed', label: '确认态', render: (r) => r.confirmed ? '<span class="chip ok">已确认</span>' : '<span class="chip">候选</span>' },
                    { key: 'actions', label: '操作', render: () => `<div class="cell-actions"><button class="btn btn-sm" data-row-action="edit">编辑</button><button class="btn btn-sm btn-danger" data-row-action="unlink">解绑</button></div>` },
                ],
            });
        } else {
            const res = await api.get('/api/admin/release-mbs', { keyword: state.keyword, limit: state.limit, offset: state.offset });
            renderDataTable({
                container: host, rows: res.items || [], total: res.total || 0, limit: state.limit, offset: state.offset,
                onPageChange: (n) => { state.offset = n; load(); },
                onRowAction: async (act, row) => {
                    if (act === 'view') {
                        const full = await api.get(`/api/admin/release-mbs/${row.id}`);
                        openJSONDrawer({ title: `MB 发行缓存 #${row.id} (${row.mbid})`, data: prettyJSON(full.json_data) });
                    } else if (act === 'refresh') {
                        await api.post(`/api/admin/release-mbs/${row.id}/refresh`);
                        showToast('已刷新缓存', 'ok');
                        load();
                    } else if (act === 'delete') {
                        const ok = await confirmAction({ title: '删除 MB 缓存', message: `确认删除缓存记录 #${row.id}？`, confirmText: '删除', danger: true });
                        if (!ok) return;
                        await api.del(`/api/admin/release-mbs/${row.id}`);
                        showToast('已删除', 'ok');
                        load();
                    }
                },
                columns: [
                    { key: 'id', label: 'ID', cls: 'cell-mono' },
                    { key: 'album_id', label: 'album_id', render: (r) => r.album_id > 0 ? `<a class="fk-link" href="#/albums/${r.album_id}">#${r.album_id}</a>` : '-' },
                    { key: 'mbid', label: 'MBID', cls: 'cell-mono', render: (r) => `${esc(r.mbid)} ${r.mbid ? `<a class="fk-link" href="https://musicbrainz.org/release/${encodeURIComponent(r.mbid)}" target="_blank" rel="noopener">↗ MB</a>` : ''}` },
                    { key: 'name', label: '发行名' },
                    { key: 'updated_at', label: '更新时间', render: (r) => fmtTime(r.updated_at) },
                    { key: 'actions', label: '操作', render: () => `<div class="cell-actions"><button class="btn btn-sm" data-row-action="view">JSON</button><button class="btn btn-sm" data-row-action="refresh">刷新</button><button class="btn btn-sm btn-danger" data-row-action="delete">删除</button></div>` },
                ],
            });
        }
    };

    root.querySelectorAll('.tab-btn').forEach((btn) => {
        btn.onclick = () => {
            root.querySelectorAll('.tab-btn').forEach((b) => b.classList.remove('active'));
            btn.classList.add('active');
            state.tab = btn.dataset.tab;
            state.offset = 0;
            load();
        };
    });
    root.querySelector('#emSearchBtn').onclick = () => {
        state.keyword = root.querySelector('#emKeyword').value.trim();
        state.offset = 0;
        load();
    };
    root.querySelector('#emKeyword').addEventListener('keydown', (e) => {
        if (e.key === 'Enter') root.querySelector('#emSearchBtn').click();
    });

    ctx.setPageRefresh(load);
    await load();
}

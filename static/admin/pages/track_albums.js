import { api } from '../core/api.js';
import { artistLinkHTML } from '../core/artist_nav.js';
import { esc, fmtTime } from '../core/format.js';
import { renderDataTable } from '../components/data_table.js';
import { openEditDrawer } from '../components/edit_drawer.js';
import { openUnlinkModal } from '../components/unlink_modal.js';
import { showToast } from '../components/toast.js';

export async function renderTrackAlbums(root, ctx) {
    const state = {
        album_id: ctx.params.album_id || '',
        track_id: ctx.params.track_id || '',
        keyword: ctx.params.keyword || '',
        sort_by: 'album_id',
        sort_order: 'desc',
        limit: 50,
        offset: 0,
    };

    const fields = [
        { name: 'album_id', label: '关联专辑 (album_id)', type: 'relation', relation: 'album' },
        { name: 'track_id', label: '关联曲目 (track_id)', type: 'relation', relation: 'track', onSelect: (item, { form }) => {
            const trackEl = form.elements.namedItem('track');
            if (item && trackEl && !trackEl.value.trim()) trackEl.value = item.track || '';
        }},
        { name: 'disc_number', label: '碟号 (disc_number)', type: 'number', default: 1 },
        { name: 'track_number', label: '轨号 (track_number)', type: 'number' },
        { name: 'track', label: '冗余曲名 (track)' },
        { name: 'mb_recording_id', label: 'MB Recording ID' },
    ];

    root.innerHTML = `
        <div class="page-header">
            <div>
                <h1 class="page-title">曲目专辑关联 (track_album)</h1>
                <p class="page-subtitle">Tier 2 关系表 · 支持挂接孤儿曲目、修改碟号/轨号与安全解绑</p>
            </div>
            <div class="page-actions"><button class="btn btn-primary" id="taCreateBtn">+ 新增关联</button></div>
        </div>
        <div class="filter-bar">
            <input class="input" id="taAlbumId" type="number" placeholder="album_id" value="${esc(state.album_id)}" style="width:110px;" />
            <input class="input" id="taTrackId" type="number" placeholder="track_id" value="${esc(state.track_id)}" style="width:110px;" />
            <input class="input" id="taKeyword" placeholder="搜索曲目或专辑..." value="${esc(state.keyword)}" style="width:220px;" />
            <select class="select" id="taSort">
                <option value="album_id">按专辑/轨号</option>
                <option value="updated_at">按更新时间</option>
                <option value="created_at">按创建时间</option>
            </select>
            <button class="btn btn-primary" id="taSearchBtn">查询</button>
        </div>
        <div id="taTableHost"></div>
    `;

    const load = async () => {
        const res = await api.get('/api/admin/track-albums', {
            album_id: state.album_id, track_id: state.track_id, keyword: state.keyword,
            sort_by: state.sort_by, sort_order: state.sort_order,
            limit: state.limit, offset: state.offset,
        });
        renderDataTable({
            container: root.querySelector('#taTableHost'),
            rows: res.items || [],
            total: res.total || 0,
            limit: state.limit,
            offset: state.offset,
            sortBy: state.sort_by,
            sortOrder: state.sort_order,
            onPageChange: (n) => { state.offset = n; load(); },
            onSortChange: (col, ord) => { state.sort_by = col; state.sort_order = ord; state.offset = 0; load(); },
            onRowAction: async (act, row) => {
                if (act === 'edit') {
                    openEditDrawer({
                        title: `编辑关联 #${row.id}`, initial: row, fields,
                        onSave: async (p) => { await api.put(`/api/admin/track-albums/${row.id}`, p); showToast('关联已更新', 'ok'); load(); },
                    });
                } else if (act === 'unlink') {
                    await openUnlinkModal({
                        kind: 'track_album',
                        row,
                        onConfirm: async () => {
                            await api.del(`/api/admin/track-albums/${row.id}`);
                            showToast('已解除绑定', 'ok');
                            load();
                        },
                    });
                }
            },
            columns: [
                { key: 'id', label: 'ID', cls: 'cell-mono' },
                { key: 'album_id', label: '专辑', render: (r) => `<a class="fk-link" href="#/albums/${r.album_id}">#${r.album_id}</a> ${esc(r.album_name)}<div class="form-hint">${artistLinkHTML(r.album_artist, 0, { cls: 'form-hint' })}</div>` },
                { key: 'pos', label: '位置', render: (r) => `<span class="code-inline">D${r.disc_number}-${r.track_number}</span>` },
                { key: 'track_id', label: '曲目', render: (r) => `<a class="fk-link" href="#/tracks/${r.track_id}">#${r.track_id}</a> ${esc(r.track_title || r.track)}` },
                { key: 'mb_recording_id', label: 'MB Rec ID', cls: 'cell-mono' },
                { key: 'updated_at', label: '更新时间', sortable: true, cls: 'cell-time', width: '126px', render: (r) => fmtTime(r.updated_at) },
                { key: 'created_at', label: '创建时间', sortable: true, cls: 'cell-time', width: '126px', render: (r) => fmtTime(r.created_at) },
                { key: 'actions', label: '操作', cls: 'cell-nowrap', width: '116px', render: () => `<div class="cell-actions"><button class="btn btn-sm" data-row-action="edit">编辑</button><button class="btn btn-sm btn-danger" data-row-action="unlink">解绑</button></div>` },
            ],
        });
    };

    root.querySelector('#taSearchBtn').onclick = () => {
        state.album_id = root.querySelector('#taAlbumId').value.trim();
        state.track_id = root.querySelector('#taTrackId').value.trim();
        state.keyword = root.querySelector('#taKeyword').value.trim();
        state.sort_by = root.querySelector('#taSort').value;
        state.offset = 0;
        load();
    };
    root.querySelector('#taSort').onchange = () => { state.sort_by = root.querySelector('#taSort').value; state.sort_order = 'desc'; state.offset = 0; load(); };
    root.querySelector('#taCreateBtn').onclick = () => openEditDrawer({
        title: '新增曲目专辑关联', fields,
        onSave: async (p) => { await api.post('/api/admin/track-albums', p); showToast('关联已创建', 'ok'); load(); },
    });

    ctx.setPageRefresh(load);
    await load();
}

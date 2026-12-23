import { api } from '../core/api.js';
import { esc, fmtTime, filterChip } from '../core/format.js';
import { renderDataTable } from '../components/data_table.js';
import { openEditDrawer } from '../components/edit_drawer.js';
import { confirmAction } from '../components/confirm_modal.js';
import { showToast } from '../components/toast.js';
import { LYRICS_SOURCE_OPTIONS, LYRICS_LANG_OPTIONS } from '../core/enums.js';

export async function renderLyrics(root, ctx) {
    const state = {
        keyword: ctx.params.keyword || '',
        source: ctx.params.source || '',
        synced: ctx.params.synced ?? '',
        missing_track_id: ctx.params.missing_track_id === '1',
        empty_only: false,
        limit: 50,
        offset: 0,
    };

    const fields = [
        { name: 'track_id', label: '关联曲目 (track_id)', type: 'relation', relation: 'track', onSelect: (item, { form }) => {
            if (!item) return;
            const artistEl = form.elements.namedItem('artist');
            const albumEl = form.elements.namedItem('album');
            const trackEl = form.elements.namedItem('track');
            if (artistEl && !artistEl.value.trim()) artistEl.value = item.artist || '';
            if (albumEl && !albumEl.value.trim()) albumEl.value = item.album || '';
            if (trackEl && !trackEl.value.trim()) trackEl.value = item.track || '';
        }},
        { name: 'lyrics_source', label: '歌词来源', type: 'combobox', options: LYRICS_SOURCE_OPTIONS, default: 'admin_manual' },
        { name: 'artist', label: 'artist' },
        { name: 'album', label: 'album' },
        { name: 'track', label: 'track' },
        { name: 'lang_code', label: '语言代码', type: 'combobox', options: LYRICS_LANG_OPTIONS },
        { name: 'synced', label: '同步 LRC', type: 'checkbox' },
        { name: 'lyrics_original', label: '歌词正文（支持 LRC 时间轴）', type: 'textarea', rows: 16, full: true },
    ];

    root.innerHTML = `
        <div class="page-header">
            <div>
                <h1 class="page-title">曲目歌词 (track_lyrics)</h1>
                <p class="page-subtitle">在线编辑 LRC / 纯文本歌词、手工新增、一键强制回源重抓与删除错误歌词</p>
            </div>
            <div class="page-actions"><button class="btn btn-primary" id="lyCreateBtn">+ 手工新建歌词</button></div>
        </div>
        <div class="filter-bar">
            <input class="input" id="lyKeyword" placeholder="搜索曲名/艺人/专辑..." value="${esc(state.keyword)}" style="width:210px;" />
            <input class="input" id="lySource" placeholder="来源筛选..." value="${esc(state.source)}" style="width:130px;" />
            <select class="select" id="lySynced">
                <option value="">全部格式</option>
                <option value="1" ${state.synced === '1' ? 'selected' : ''}>LRC 同步</option>
                <option value="0" ${state.synced === '0' ? 'selected' : ''}>纯文本</option>
            </select>
            <label class="checkbox-inline"><input type="checkbox" id="lyMissTrack" ${state.missing_track_id ? 'checked' : ''} /> 未关联 track_id</label>
            <label class="checkbox-inline"><input type="checkbox" id="lyEmpty" /> 空歌词</label>
            <button class="btn btn-primary" id="lySearchBtn">查询</button>
            <button class="btn" id="lyResetBtn">重置</button>
        </div>
        <div id="lyTableHost"></div>
    `;

    const load = async () => {
        const res = await api.get('/api/admin/lyrics', {
            keyword: state.keyword, source: state.source, synced: state.synced,
            missing_track_id: state.missing_track_id ? '1' : '',
            empty_only: state.empty_only ? '1' : '',
            limit: state.limit, offset: state.offset,
        });
        renderDataTable({
            container: root.querySelector('#lyTableHost'),
            rows: res.items || [], total: res.total || 0, limit: state.limit, offset: state.offset,
            onPageChange: (n) => { state.offset = n; load(); },
            onChipFilter: (key, val) => {
                if (key === 'source') state.source = val;
                else if (key === 'synced') state.synced = String(val);
                state.offset = 0;
                root.querySelector('#lySource').value = state.source;
                root.querySelector('#lySynced').value = state.synced;
                load();
            },
            onRowAction: async (act, row) => {
                if (act === 'edit') {
                    const full = await api.get(`/api/admin/lyrics/${row.id}`);
                    openEditDrawer({
                        title: `编辑歌词 #${row.id} - ${full.track}`, initial: full, fields, wide: true,
                        onSave: async (p) => { await api.put(`/api/admin/lyrics/${row.id}`, p); showToast('歌词已保存', 'ok'); load(); },
                    });
                } else if (act === 'refetch') {
                    const r = await api.post(`/api/admin/lyrics/${row.id}/refetch`);
                    showToast(`已触发强制重抓 (状态: ${r.status})`, 'ok');
                } else if (act === 'delete') {
                    const ok = await confirmAction({ title: '删除歌词', message: `确认删除 <strong>${esc(row.track)}</strong> 的歌词记录？`, confirmText: '删除', danger: true });
                    if (!ok) return;
                    await api.del(`/api/admin/lyrics/${row.id}`);
                    showToast('已删除歌词', 'ok'); load();
                }
            },
            columns: [
                { key: 'id', label: 'ID', cls: 'cell-mono' },
                { key: 'track', label: '曲目 / 艺人', render: (r) => `<strong>${esc(r.track)}</strong><div class="form-hint">${esc(r.artist)} · ${esc(r.album)}</div>` },
                { key: 'track_id', label: 'track_id', render: (r) => r.track_id > 0 ? `<a class="fk-link" href="#/tracks/${r.track_id}">#${r.track_id}</a>` : '<span class="chip warn">0</span>' },
                { key: 'lyrics_source', label: '来源', render: (r) => r.lyrics_source ? filterChip(r.lyrics_source, '', 'source', r.lyrics_source) : '-' },
                { key: 'synced', label: '格式', render: (r) => filterChip(r.synced ? 'LRC 同步' : '纯文本', r.synced ? 'ok' : '', 'synced', r.synced ? '1' : '0') },
                { key: 'updated_at', label: '更新时间', render: (r) => fmtTime(r.updated_at) },
                { key: 'actions', label: '操作', render: () => `<div class="cell-actions"><button class="btn btn-sm" data-row-action="edit">编辑</button><button class="btn btn-sm" data-row-action="refetch">重抓</button><button class="btn btn-sm btn-danger" data-row-action="delete">删除</button></div>` },
            ],
        });
    };

    const runSearch = () => {
        state.keyword = root.querySelector('#lyKeyword').value.trim();
        state.source = root.querySelector('#lySource').value.trim();
        state.synced = root.querySelector('#lySynced').value;
        state.missing_track_id = root.querySelector('#lyMissTrack').checked;
        state.empty_only = root.querySelector('#lyEmpty').checked;
        state.offset = 0;
        load();
    };
    root.querySelector('#lySearchBtn').onclick = runSearch;
    root.querySelector('#lyResetBtn').onclick = () => {
        state.keyword = ''; state.source = ''; state.synced = '';
        state.missing_track_id = false; state.empty_only = false; state.offset = 0;
        root.querySelector('#lyKeyword').value = '';
        root.querySelector('#lySource').value = '';
        root.querySelector('#lySynced').value = '';
        root.querySelector('#lyMissTrack').checked = false;
        root.querySelector('#lyEmpty').checked = false;
        load();
    };
    root.querySelector('#lyKeyword').addEventListener('keydown', (e) => { if (e.key === 'Enter') runSearch(); });
    root.querySelector('#lyCreateBtn').onclick = () => openEditDrawer({
        title: '手工新建歌词', fields, wide: true,
        onSave: async (p) => { await api.post('/api/admin/lyrics', p); showToast('歌词已创建', 'ok'); load(); },
    });

    ctx.setPageRefresh(load);
    await load();
}

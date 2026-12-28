import { api } from '../core/api.js';
import { artistLinkHTML } from '../core/artist_nav.js';
import { esc, fmtTime, resolutionStatusMeta, filterChip } from '../core/format.js';
import { renderDataTable } from '../components/data_table.js';
import { openEditDrawer } from '../components/edit_drawer.js';
import { showToast } from '../components/toast.js';
import { RESOLUTION_STATUS_OPTIONS } from '../core/enums.js';

export async function renderFavoriteEvents(root, ctx) {
    const state = {
        keyword: ctx.params.keyword || '',
        applied: ctx.params.applied ?? '',
        source: ctx.params.source || '',
        resolution_status: ctx.params.resolution_status || '',
        provider_favorite: ctx.params.provider_favorite ?? '',
        limit: 50,
        offset: 0,
        selected: new Set(),
    };

    root.innerHTML = `
        <div class="page-header">
            <div>
                <h1 class="page-title">收藏意图事件 (track_favorite_event)</h1>
                <p class="page-subtitle">Tier 1 只改不删 · 点击意图、来源或状态胶囊可直接筛选</p>
            </div>
        </div>
        <div class="filter-bar">
            <input class="input" id="feKeyword" placeholder="搜索曲目/艺人/专辑..." value="${esc(state.keyword)}" style="width:200px;" />
            <select class="select" id="feSource">
                <option value="">全部平台</option>
                <option value="Apple Music" ${state.source === 'Apple Music' ? 'selected' : ''}>Apple Music</option>
                <option value="Last.fm" ${state.source === 'Last.fm' ? 'selected' : ''}>Last.fm</option>
                <option value="ListenBrainz" ${state.source === 'ListenBrainz' ? 'selected' : ''}>ListenBrainz</option>
            </select>
            <select class="select" id="feIntent">
                <option value="">全部意图</option>
                <option value="1" ${state.provider_favorite === '1' ? 'selected' : ''}>收藏</option>
                <option value="0" ${state.provider_favorite === '0' ? 'selected' : ''}>取消收藏</option>
            </select>
            <select class="select" id="feApplied">
                <option value="">全部应用态</option>
                <option value="0" ${state.applied === '0' ? 'selected' : ''}>未应用 (pending)</option>
                <option value="1" ${state.applied === '1' ? 'selected' : ''}>已应用</option>
            </select>
            <select class="select" id="feResStatus">
                <option value="">全部归因态</option>
                <option value="pending" ${state.resolution_status === 'pending' ? 'selected' : ''}>待归因</option>
                <option value="resolved" ${state.resolution_status === 'resolved' ? 'selected' : ''}>已归因</option>
                <option value="unresolved" ${state.resolution_status === 'unresolved' ? 'selected' : ''}>未匹配</option>
                <option value="ambiguous" ${state.resolution_status === 'ambiguous' ? 'selected' : ''}>有歧义</option>
            </select>
            <button class="btn btn-primary" id="feSearchBtn">查询</button>
            <button class="btn" id="feResetBtn">重置</button>
        </div>
        <div id="feTableHost"></div>
    `;

    const syncControlsFromState = () => {
        root.querySelector('#feKeyword').value = state.keyword;
        root.querySelector('#feSource').value = state.source;
        root.querySelector('#feIntent').value = state.provider_favorite;
        root.querySelector('#feApplied').value = state.applied;
        root.querySelector('#feResStatus').value = state.resolution_status;
    };

    const load = async () => {
        const res = await api.get('/api/admin/favorite-events', {
            keyword: state.keyword, applied: state.applied, source: state.source,
            resolution_status: state.resolution_status, provider_favorite: state.provider_favorite,
            limit: state.limit, offset: state.offset,
        });
        // 与播放流水页对齐：批量操作按钮收口到分页栏，勾选计数实时回显。
        const buildFooterActionsHtml = () => {
            const selectedHint = state.selected.size > 0
                ? `<span class="pagination-selected-hint">已选 <strong>${state.selected.size}</strong> 条</span>`
                : '';
            return `
                ${selectedHint}
                <button class="btn btn-sm btn-primary" data-footer-action="apply" title="将勾选的收藏意图事件回写至曲库 track 表">批量应用选中事件</button>
            `;
        };
        renderDataTable({
            container: root.querySelector('#feTableHost'),
            rows: res.items || [],
            total: res.total || 0,
            limit: state.limit,
            offset: state.offset,
            selectable: true,
            selectedIds: state.selected,
            footerActionsHtml: buildFooterActionsHtml(),
            onFooterAction: (act) => {
                if (act === 'apply') applySelected();
            },
            onSelectionChange: () => { syncFooterSelectionHint(); },
            onPageChange: (next) => { state.offset = next; load(); },
            onChipFilter: (key, val) => {
                if (key === 'source') state.source = val;
                else if (key === 'provider_favorite') state.provider_favorite = String(val);
                else if (key === 'applied') state.applied = String(val);
                else if (key === 'resolution_status') state.resolution_status = val;
                state.offset = 0;
                syncControlsFromState();
                load();
            },
            onRowAction: async (act, row) => {
                if (act === 'view') {
                    openEditDrawer({
                        title: `查看已归档收藏事件 #${row.id}（只读）`,
                        initial: row,
                        readOnly: true,
                        fields: [
                            { name: 'artist', label: '艺术家' },
                            { name: 'album', label: '专辑' },
                            { name: 'album_subtitle', label: '版本说明' },
                            { name: 'track', label: '曲目' },
                            { name: 'resolved_track_id', label: '归因曲目 (resolved_track_id)', type: 'relation', relation: 'track' },
                            { name: 'resolution_status', label: '归因状态', type: 'select', options: RESOLUTION_STATUS_OPTIONS },
                            { name: 'provider_favorite', label: '目标收藏态', type: 'checkbox', checkboxLabel: '收藏' },
                            { name: 'applied', label: '已应用', type: 'checkbox', checkboxLabel: '已应用' },
                        ],
                    });
                } else if (act === 'edit') {
                    openEditDrawer({
                        title: `编辑收藏事件 #${row.id}`,
                        initial: row,
                        showSkipNormalize: true,
                        fields: [
                            { name: 'artist', label: '艺术家' },
                            { name: 'album', label: '专辑' },
                            { name: 'album_subtitle', label: '版本说明' },
                            { name: 'track', label: '曲目' },
                            { name: 'resolved_track_id', label: '归因曲目 (resolved_track_id)', type: 'relation', relation: 'track' },
                            { name: 'resolution_status', label: '归因状态', type: 'select', options: RESOLUTION_STATUS_OPTIONS },
                            { name: 'provider_favorite', label: '目标收藏态', type: 'checkbox', checkboxLabel: '收藏' },
                            { name: 'applied', label: '已应用', type: 'checkbox', checkboxLabel: '已应用' },
                        ],
                        onSave: async (payload) => {
                            await api.put(`/api/admin/favorite-events/${row.id}`, payload);
                            showToast(`已更新收藏事件 #${row.id}`, 'ok');
                            load();
                        },
                    });
                } else if (act === 'apply') {
                    await api.post('/api/admin/favorite-events/apply', { event_ids: [row.id] });
                    showToast(`已触发应用事件 #${row.id}`, 'ok');
                    load();
                }
            },
            columns: [
                { key: 'id', label: 'ID', cls: 'cell-mono' },
                { key: 'source', label: '来源', render: (r) => filterChip(r.source, 'info', 'source', r.source) },
                { key: 'provider_favorite', label: '意图', render: (r) => filterChip(r.provider_favorite ? '收藏' : '取消收藏', r.provider_favorite ? 'accent' : '', 'provider_favorite', r.provider_favorite ? '1' : '0', r.provider_favorite ? 'provider_favorite=1：目标意图为收藏（点击筛选）' : 'provider_favorite=0：目标意图为取消收藏（点击筛选）') },
                { key: 'track', label: '曲目 / 艺人', render: (r) => `<strong>${esc(r.track)}</strong><div class="form-hint">${artistLinkHTML(r.artist, 0, { cls: 'form-hint' })} · ${esc(r.album)}</div>` },
                { key: 'resolved_track_id', label: 'track_id', render: (r) => r.resolved_track_id > 0 ? `<a class="fk-link" href="#/tracks/${r.resolved_track_id}">#${r.resolved_track_id}</a>` : '<span class="chip warn" title="resolved_track_id=0：尚未匹配归因到曲目实体">0 · 未归因</span>' },
                { key: 'applied', label: '状态', render: (r) => {
                    const rm = resolutionStatusMeta(r.resolution_status);
                    return r.applied
                        ? filterChip('已应用', 'ok', 'applied', '1', 'applied=1：该收藏意图已成功回写至曲库 track 表（点击筛选）')
                        : `${filterChip('待应用', 'warn', 'applied', '0', 'applied=0：该收藏意图尚未回写曲库（可能未归因或等待执行应用；点击筛选）')} ${filterChip(rm.text, rm.cls, 'resolution_status', r.resolution_status, `${rm.desc}（点击筛选）`)}`;
                }},
                { key: 'created_at', label: '创建时间', render: (r) => fmtTime(r.created_at) },
                { key: 'actions', label: '操作', render: (r) => {
                    if (r.applied) {
                        return `<div class="cell-actions"><button class="btn btn-sm" data-row-action="view">查看</button></div>`;
                    }
                    return `<div class="cell-actions"><button class="btn btn-sm" data-row-action="edit">编辑</button><button class="btn btn-sm" data-row-action="apply">应用</button></div>`;
                } },
            ],
        });
    };

    root.querySelector('#feSearchBtn').onclick = () => {
        state.keyword = root.querySelector('#feKeyword').value.trim();
        state.source = root.querySelector('#feSource').value;
        state.provider_favorite = root.querySelector('#feIntent').value;
        state.applied = root.querySelector('#feApplied').value;
        state.resolution_status = root.querySelector('#feResStatus').value;
        state.offset = 0;
        load();
    };
    root.querySelector('#feResetBtn').onclick = () => {
        state.keyword = ''; state.source = ''; state.provider_favorite = '';
        state.applied = ''; state.resolution_status = ''; state.offset = 0;
        syncControlsFromState(); load();
    };

    const syncFooterSelectionHint = () => {
        const actionsEl = root.querySelector('#feTableHost .pagination-bulk-actions');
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

    const applySelected = async () => {
        const ids = Array.from(state.selected);
        if (!ids.length) { showToast('请先勾选事件', 'warn'); return; }
        await api.post('/api/admin/favorite-events/apply', { event_ids: ids });
        showToast(`已触发应用 ${ids.length} 条收藏事件`, 'ok');
        state.selected.clear();
        load();
    };

    ctx.setPageRefresh(load);
    await load();

    if (ctx.params.id) {
        const matched = (root.querySelector(`tr[data-row-id="${ctx.params.id}"] button[data-row-action="view"]`)
            || root.querySelector(`tr[data-row-id="${ctx.params.id}"] button[data-row-action="edit"]`));
        if (matched) matched.click();
    }
}

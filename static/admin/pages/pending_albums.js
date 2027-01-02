import {api} from '../core/api.js';
import {navigate} from '../core/router.js';
import {artistLinkHTML} from '../core/artist_nav.js';
import {esc, fmtTime, pendingWorkStatusMeta} from '../core/format.js';
import {renderDataTable} from '../components/data_table.js';
import {openEditDrawer} from '../components/edit_drawer.js';
import {showToast} from '../components/toast.js';
import {PENDING_WORK_STATUS_OPTIONS} from '../core/enums.js';

const TABS = [
    { key: 'pending_groups', label: '待归因聚合' },
    { key: 'uncreated_groups', label: '尚未建单' },
    { key: 'working_items', label: '维护中' },
    { key: 'completed_items', label: '已深度维护' },
];

export async function renderPendingAlbums(root, ctx) {
    const state = {
        tab: ctx.params.tab || 'pending_groups',
        keyword: ctx.params.keyword || '',
        sort: ctx.params.sort || 'play_count',
        limit: 30,
        offset: 0,
    };

    const isGroupTab = () => state.tab === 'pending_groups' || state.tab === 'uncreated_groups';

    root.innerHTML = `
        <div class="page-header">
            <div>
                <h1 class="page-title">待归因专辑工作台 (pending_album_work_item)</h1>
                <p class="page-subtitle">完整保留旧版 4 态工作流：待归因聚合 → 建单 → 冻结上下文/MB 差异预审/草稿 → 手动/深度维护 → 落库专辑</p>
            </div>
            <div class="page-actions">
                <button class="btn" id="paRefreshBtn">刷新同步</button>
            </div>
        </div>
        <div class="segmented-tabs" id="paTabsBar">
            ${TABS.map((t) => `<button class="seg-btn ${state.tab === t.key ? 'active' : ''}" data-tab="${t.key}">${esc(t.label)}</button>`).join('')}
        </div>
        <div class="filter-bar">
            <input class="input" id="paKeyword" placeholder="搜索艺术家、专辑或曲目..." value="${esc(state.keyword)}" style="width:260px;" />
            <select class="select" id="paSortSelect" style="${isGroupTab() ? '' : 'display:none;'}">
                <option value="priority" ${state.sort === 'priority' ? 'selected' : ''}>按点赞优先</option>
                <option value="latest_play" ${state.sort === 'latest_play' ? 'selected' : ''}>按最近播放</option>
                <option value="play_count" ${state.sort === 'play_count' ? 'selected' : ''}>按播放次数</option>
                <option value="track_count" ${state.sort === 'track_count' ? 'selected' : ''}>按覆盖曲目数</option>
            </select>
            <button class="btn btn-primary" id="paSearchBtn">查询</button>
            <button class="btn" id="paResetBtn">重置</button>
        </div>
        <div id="paTableHost"></div>
    `;

    const load = async () => {
        root.querySelector('#paSortSelect').style.display = isGroupTab() ? '' : 'none';
        const host = root.querySelector('#paTableHost');

        if (isGroupTab()) {
            const filter = state.tab === 'uncreated_groups' ? 'uncreated' : 'all';
            const res = await api.get('/api/pending-albums', {
                keyword: state.keyword, filter, sort: state.sort,
                limit: state.limit, offset: state.offset,
            });
            const groups = res.groups || [];
            renderDataTable({
                container: host,
                rowKey: 'identity_key',
                rows: groups,
                total: res.total || 0,
                limit: state.limit,
                offset: state.offset,
                onPageChange: (n) => { state.offset = n; load(); },
                onRowAction: async (act, row) => {
                    if (act === 'open') {
                        if (row.open_work_item_id > 0) {
                            navigate(`/pending-albums/${row.open_work_item_id}`);
                            return;
                        }
                        const wi = await api.post('/api/pending-albums/work-items', { identity_key: row.identity_key });
                        const wiId = wi?.id || wi?.work_item?.id;
                        showToast(`已创建工单 #${wiId}`, 'ok');
                        if (wiId) navigate(`/pending-albums/${wiId}`);
                        else load();
                    }
                },
                columns: [
                    { key: 'album', label: '专辑 / 艺人 / 副标题', render: (r) => `
                        <div>
                            <strong>${esc(r.album)}</strong>
                            ${r.album_subtitle ? ` <span class="chip accent">${esc(r.album_subtitle)}</span>` : ''}
                        </div>
                        <div class="form-hint">${artistLinkHTML(r.album_artist || r.artist, 0, { cls: 'form-hint' })}${(r.track_names || []).length ? ` · 含曲目: ${esc(r.track_names.slice(0, 3).join(' / '))}` : ''}</div>
                    ` },
                    { key: 'sources', label: '来源', render: (r) => (r.sources || []).map((s) => `<span class="chip info">${esc(s)}</span>`).join(' ') || '-' },
                    {
                        key: 'metrics',
                        label: '曲目 / 播放 / 点赞',
                        cls: 'cell-mono',
                        render: (r) => `${(r.track_names || []).length} 首 · ${r.play_record_count || 0} 播 · <span style="color:var(--accent);">${r.favorite_event_count || 0} 赞</span>`
                    },
                    { key: 'latest', label: '最近活跃', render: (r) => fmtTime(r.latest_activity_time || r.latest_play_time) },
                    { key: 'status', label: '工单态', render: (r) => {
                        if (r.open_work_item_id > 0) {
                            const m = pendingWorkStatusMeta(r.open_work_item_status);
                            return `<a class="fk-link" href="#/pending-albums/${r.open_work_item_id}">#${r.open_work_item_id}</a> <span class="chip ${m.cls}">${esc(m.text)}</span>`;
                        }
                        return '<span class="chip warn">尚未建单</span>';
                    } },
                    { key: 'actions', label: '操作', render: (r) => r.open_work_item_id > 0
                        ? `<a class="btn btn-sm btn-primary" href="#/pending-albums/${r.open_work_item_id}">继续维护</a>`
                        : `<button class="btn btn-sm btn-primary" data-row-action="open">建单并维护</button>` },
                ],
            });
            return;
        }

        const statusGroup = state.tab === 'completed_items' ? 'completed' : 'working';
        const res = await api.get('/api/pending-albums/work-items', {
            keyword: state.keyword, status_group: statusGroup,
            limit: state.limit, offset: state.offset,
        });
        renderDataTable({
            container: host,
            rows: res.items || [],
            total: res.total || 0,
            limit: state.limit,
            offset: state.offset,
            onPageChange: (n) => { state.offset = n; load(); },
            onRowAction: async (act, row) => {
                if (act === 'edit') {
                    openEditDrawer({
                        title: `快修工单 #${row.id}`,
                        wide: true,
                        initial: row,
                        fields: [
                            { name: 'artist', label: 'artist' },
                            { name: 'album', label: 'album' },
                            { name: 'album_subtitle', label: 'album_subtitle' },
                            { name: 'status', label: 'status', type: 'select', options: PENDING_WORK_STATUS_OPTIONS },
                            { name: 'resolved_album_id', label: 'resolved_album_id', type: 'relation', relation: 'album' },
                            { name: 'selected_mbid', label: 'selected_mbid', full: true },
                            { name: 'last_error', label: 'last_error', type: 'textarea', rows: 2, full: true },
                        ],
                        onSave: async (p) => {
                            await api.put(`/api/admin/pending-work-items/${row.id}`, p);
                            showToast(`已更新工单 #${row.id}`, 'ok');
                            load();
                        },
                    });
                } else if (act === 'reset') {
                    await api.post(`/api/admin/pending-work-items/${row.id}/reset`);
                    showToast(`工单 #${row.id} 已重置为待处理`, 'ok');
                    load();
                }
            },
            columns: [
                { key: 'id', label: 'ID', cls: 'cell-mono' },
                { key: 'album', label: '专辑 / 艺人（点击进入工作台）', render: (r) => `<a class="entity-link" href="#/pending-albums/${r.id}">${esc(r.album)}</a>${r.album_subtitle ? ` <span class="chip accent">${esc(r.album_subtitle)}</span>` : ''}<div class="form-hint">${artistLinkHTML(r.album_artist || r.artist, 0, { cls: 'form-hint' })}</div>` },
                { key: 'status', label: '状态', render: (r) => {
                    const m = pendingWorkStatusMeta(r.status);
                    return `<span class="chip ${m.cls}" title="${esc(m.desc)}">${esc(m.text)}</span>`;
                }},
                { key: 'selected_mbid', label: 'MBID', cls: 'cell-mono', render: (r) => r.selected_mbid ? `<span class="code-inline">${esc(r.selected_mbid.slice(0, 8))}…</span>` : '-' },
                { key: 'resolved_album_id', label: '生成专辑', render: (r) => r.resolved_album_id > 0 ? `<a class="fk-link" href="#/albums/${r.resolved_album_id}">#${r.resolved_album_id}</a>` : '-' },
                { key: 'updated_at', label: '更新时间', render: (r) => fmtTime(r.updated_at) },
                { key: 'actions', label: '操作', render: (r) => {
                    const isTerminal = r.status === 'completed' || r.resolved_album_id > 0;
                    if (isTerminal) {
                        return `<div class="cell-actions"><a class="btn btn-sm" href="#/pending-albums/${r.id}">查看详情</a>${r.resolved_album_id > 0 ? `<a class="btn btn-sm btn-primary" href="#/albums/${r.resolved_album_id}">→ 专辑</a>` : ''}</div>`;
                    }
                    return `<div class="cell-actions"><a class="btn btn-sm btn-primary" href="#/pending-albums/${r.id}">工作台</a><button class="btn btn-sm" data-row-action="edit">快修</button><button class="btn btn-sm" data-row-action="reset">重置</button></div>`;
                } },
            ],
        });
    };

    root.querySelectorAll('#paTabsBar .seg-btn').forEach((btn) => {
        btn.onclick = () => {
            root.querySelectorAll('#paTabsBar .seg-btn').forEach((b) => b.classList.remove('active'));
            btn.classList.add('active');
            state.tab = btn.dataset.tab;
            state.offset = 0;
            load();
        };
    });
    const runSearch = () => {
        state.keyword = root.querySelector('#paKeyword').value.trim();
        state.sort = root.querySelector('#paSortSelect').value;
        state.offset = 0;
        load();
    };
    root.querySelector('#paSearchBtn').onclick = runSearch;
    root.querySelector('#paRefreshBtn').onclick = load;
    root.querySelector('#paSortSelect').onchange = runSearch;
    root.querySelector('#paResetBtn').onclick = () => {
        state.keyword = '';
        state.sort = 'play_count';
        state.offset = 0;
        root.querySelector('#paKeyword').value = '';
        root.querySelector('#paSortSelect').value = 'play_count';
        load();
    };

    ctx.setPageRefresh(load);
    await load();
}

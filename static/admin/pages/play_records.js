import {api} from '../core/api.js';
import {artistLinkHTML} from '../core/artist_nav.js';
import {esc, filterChip, fmtTime, resolutionConfidenceMeta, resolutionStatusMeta} from '../core/format.js';
import {renderDataTable} from '../components/data_table.js';
import {openEditDrawer} from '../components/edit_drawer.js';
import {showToast} from '../components/toast.js';
import {
    PLAYER_SOURCE_OPTIONS,
    RELEASE_TYPE_OPTIONS,
    RESOLUTION_CONFIDENCE_OPTIONS,
    RESOLUTION_STATUS_OPTIONS,
} from '../core/enums.js';

export async function renderPlayRecords(root, ctx) {
    const state = {
        keyword: ctx.params.keyword || '',
        source: ctx.params.source || '',
        genre: ctx.params.genre || '',
        resolution_status: ctx.params.resolution_status || '',
        scrobbled: ctx.params.scrobbled ?? '',
        library_applied: ctx.params.library_applied ?? '',
        unattributed: ctx.params.unattributed === '1' || ctx.params.unattributed === 'true',
        has_album_id: ctx.params.has_album_id === '1' || ctx.params.has_album_id === 'true',
        has_track_id: ctx.params.has_track_id === '1' || ctx.params.has_track_id === 'true',
        album_id: ctx.params.album_id || '',
        resolved_track_id: ctx.params.resolved_track_id || '',
        sort_by: 'play_time',
        sort_order: 'desc',
        limit: 50,
        offset: 0,
        selected: new Set(),
    };

    root.innerHTML = `
        <div class="page-header">
            <div>
                <h1 class="page-title">播放流水 (track_play_records)</h1>
                <p class="page-subtitle">全站唯一播放事实源 (SST) · 点击流派/状态胶囊可筛选 · 「自检入库」仅重新校验归因并入库资料库，不重推外部 Scrobble</p>
            </div>
        </div>
        <div class="filter-bar">
            <input class="input" id="prKeyword" placeholder="搜索曲目/艺人/专辑/流派..." value="${esc(state.keyword)}" style="width:190px;" />
            <input class="input" id="prGenre" placeholder="流派筛选..." value="${esc(state.genre)}" style="width:120px;" />
            <input class="input" id="prAlbumId" type="number" placeholder="album_id" value="${esc(state.album_id)}" style="width:108px;" />
            <input class="input" id="prTrackId" type="number" placeholder="track_id" value="${esc(state.resolved_track_id)}" style="width:108px;" />
            <select class="select" id="prSource">
                <option value="">全部来源</option>
                <option value="Apple Music" ${state.source === 'Apple Music' ? 'selected' : ''}>Apple Music</option>
                <option value="Audirvana" ${state.source === 'Audirvana' ? 'selected' : ''}>Audirvana</option>
                <option value="Spotify" ${state.source === 'Spotify' ? 'selected' : ''}>Spotify</option>
                <option value="Last.fm" ${state.source === 'Last.fm' ? 'selected' : ''}>Last.fm</option>
            </select>
            <select class="select" id="prResStatus">
                <option value="">全部归因态</option>
                <option value="pending" ${state.resolution_status === 'pending' ? 'selected' : ''}>待归因 (pending)</option>
                <option value="resolved" ${state.resolution_status === 'resolved' ? 'selected' : ''}>已归因 (resolved)</option>
                <option value="unresolved" ${state.resolution_status === 'unresolved' ? 'selected' : ''}>未匹配 (unresolved)</option>
                <option value="ambiguous" ${state.resolution_status === 'ambiguous' ? 'selected' : ''}>有歧义 (ambiguous)</option>
            </select>
            <select class="select" id="prScrobbled">
                <option value="">全部上报态</option>
                <option value="0" ${state.scrobbled === '0' ? 'selected' : ''}>未上报</option>
                <option value="1" ${state.scrobbled === '1' ? 'selected' : ''}>已上报</option>
            </select>
            <select class="select" id="prApplied">
                <option value="">全部入库态</option>
                <option value="0" ${state.library_applied === '0' ? 'selected' : ''}>未入库</option>
                <option value="1" ${state.library_applied === '1' ? 'selected' : ''}>已入库</option>
            </select>
            <label class="checkbox-inline" title="仅显示 album_id > 0 的流水"><input type="checkbox" id="prHasAlbumId" ${state.has_album_id ? 'checked' : ''} /> 有 album_id</label>
            <label class="checkbox-inline" title="仅显示 resolved_track_id > 0 的流水"><input type="checkbox" id="prHasTrackId" ${state.has_track_id ? 'checked' : ''} /> 有 track_id</label>
            <label class="checkbox-inline"><input type="checkbox" id="prUnattr" ${state.unattributed ? 'checked' : ''} /> 仅未归因</label>
            <button class="btn btn-primary" id="prSearchBtn">查询</button>
            <button class="btn" id="prResetBtn">重置</button>
        </div>
        <div id="prBulkBar"></div>
        <div id="prTableHost"></div>
    `;

    const syncControlsFromState = () => {
        root.querySelector('#prKeyword').value = state.keyword;
        root.querySelector('#prGenre').value = state.genre;
        root.querySelector('#prAlbumId').value = state.album_id;
        root.querySelector('#prTrackId').value = state.resolved_track_id;
        root.querySelector('#prSource').value = state.source;
        root.querySelector('#prResStatus').value = state.resolution_status;
        root.querySelector('#prScrobbled').value = state.scrobbled;
        root.querySelector('#prApplied').value = state.library_applied;
        root.querySelector('#prHasAlbumId').checked = state.has_album_id;
        root.querySelector('#prHasTrackId').checked = state.has_track_id;
        root.querySelector('#prUnattr').checked = state.unattributed;
    };

    const buildFooterActionsHtml = () => {
        const selectedHint = state.selected.size > 0
            ? `<span class="pagination-selected-hint">已选 <strong>${state.selected.size}</strong> 条</span>`
            : '';
        return `
            ${selectedHint}
            <button class="btn btn-sm" data-footer-action="sync-scrobble" title="将勾选的未上报流水补推至 Last.fm / ListenBrainz">补推选中 Scrobble</button>
            <button class="btn btn-sm" data-footer-action="replay" title="对勾选的未入库流水重新校验匹配专辑与曲目并补写资料库统计（不重新上报外部平台）；若目标专辑未建库请先建专辑再点「自检入库」">批量自检入库</button>
            <button class="btn btn-sm btn-primary" data-footer-action="batch-edit">批量修正字段</button>
        `;
    };

    const syncFooterSelectionHint = () => {
        const actionsEl = root.querySelector('#prTableHost .pagination-bulk-actions');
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

    const updateBulkBar = () => {
        const el = root.querySelector('#prBulkBar');
        if (state.selected.size === 0) {
            el.innerHTML = '';
            syncFooterSelectionHint();
            return;
        }
        el.innerHTML = `<div class="bulk-bar">已勾选 <strong>${state.selected.size}</strong> 条流水 <button class="btn btn-sm" id="prClearSel">清空勾选</button></div>`;
        el.querySelector('#prClearSel')?.addEventListener('click', () => { state.selected.clear(); load(); });
        syncFooterSelectionHint();
    };

    const openEdit = (row) => openEditDrawer({
        title: `编辑播放流水 #${row.id}`,
        initial: row,
        showSkipNormalize: true,
        fields: [
            {name: 'artist', label: '艺术家 (artist)', type: 'artist'},
            {name: 'album_artist', label: '专辑艺人 (album_artist)', type: 'artist'},
            { name: 'album', label: '专辑 (album)' },
            { name: 'album_subtitle', label: '版本说明 (album_subtitle)' },
            { name: 'track', label: '曲目 (track)' },
            { name: 'genre', label: '流派 (genre)', type: 'relation', relation: 'genre', allowCustom: true },
            { name: 'release_type', label: '发行格式 (release_type)', type: 'select', options: RELEASE_TYPE_OPTIONS },
            { name: 'source', label: '来源 (source)', type: 'combobox', options: PLAYER_SOURCE_OPTIONS },
            { name: 'album_id', label: '关联专辑 (album_id)', type: 'relation', relation: 'album' },
            { name: 'resolved_track_id', label: '归因曲目 (resolved_track_id)', type: 'relation', relation: 'track' },
            { name: 'disc_number', label: '碟号', type: 'number' },
            { name: 'track_number', label: '轨号', type: 'number' },
            { name: 'resolution_status', label: '归因状态', type: 'select', options: RESOLUTION_STATUS_OPTIONS },
            { name: 'resolution_confidence', label: '信任级别 (resolution_confidence)', type: 'select', valueType: 'number', options: RESOLUTION_CONFIDENCE_OPTIONS },
            { name: 'scrobbled', label: 'Scrobble 上报态', type: 'checkbox', checkboxLabel: '已上报' },
            { name: 'library_applied', label: '资料库应用态', type: 'checkbox', checkboxLabel: '已应用' },
        ],
        onSave: async (payload) => {
            await api.put(`/api/admin/play-records/${row.id}`, payload);
            showToast(`已更新流水 #${row.id}`, 'ok');
            load();
        },
    });

    const load = async () => {
        const res = await api.get('/api/admin/play-records', {
            keyword: state.keyword,
            genre: state.genre,
            source: state.source,
            resolution_status: state.resolution_status,
            scrobbled: state.scrobbled,
            library_applied: state.library_applied,
            unattributed: state.unattributed ? '1' : '',
            has_album_id: state.has_album_id ? '1' : '',
            has_track_id: state.has_track_id ? '1' : '',
            album_id: state.album_id,
            resolved_track_id: state.resolved_track_id,
            sort_by: state.sort_by,
            sort_order: state.sort_order,
            limit: state.limit,
            offset: state.offset,
        });
        updateBulkBar();
        renderDataTable({
            container: root.querySelector('#prTableHost'),
            rows: res.items || [],
            total: res.total || 0,
            limit: state.limit,
            offset: state.offset,
            sortBy: state.sort_by,
            sortOrder: state.sort_order,
            selectable: true,
            selectedIds: state.selected,
            footerActionsHtml: buildFooterActionsHtml(),
            onFooterAction: (act, btn) => {
                if (act === 'sync-scrobble') handleSyncScrobble(btn);
                else if (act === 'replay') handleBatchReplay(btn);
                else if (act === 'batch-edit') handleBatchEdit();
            },
            onSelectionChange: () => { updateBulkBar(); },
            onPageChange: (next) => { state.offset = next; load(); },
            onSortChange: (col, ord) => { state.sort_by = col; state.sort_order = ord; state.offset = 0; load(); },
            onChipFilter: (key, val) => {
                if (key === 'genre') state.genre = val;
                else if (key === 'source') state.source = val;
                else if (key === 'resolution_status') state.resolution_status = val;
                else if (key === 'scrobbled') state.scrobbled = String(val);
                else if (key === 'library_applied') state.library_applied = String(val);
                else if (key === 'unattributed') state.unattributed = true;
                state.offset = 0;
                syncControlsFromState();
                load();
            },
            onRowAction: async (act, row) => {
                if (act === 'edit') openEdit(row);
                else if (act === 'replay') {
                    const res = await api.post('/api/admin/play-records/replay', { record_ids: [row.id], dry_run: false });
                    const results = res?.results || [];
                    showReplayReportModal({ requestedIds: [row.id], results });
                    ctx.refreshBadges?.();
                    load();
                }
            },
            columns: [
                { key: 'id', label: 'ID', sortable: true, cls: 'cell-mono' },
                { key: 'play_time', label: '播放时间', sortable: true, cls: 'cell-nowrap', render: (r) => fmtTime(r.play_time) },
                { key: 'track', label: '曲目 / 艺人', cls: 'cell-main', render: (r) => {
                    const displayTrack = r.resolved_track || r.track;
                    const rawHint = r.resolved_track && r.resolved_track !== r.track
                        ? ` <span class="form-hint" title="播放器原始上报曲名：${esc(r.track)}">原报: ${esc(r.track)}</span>`
                        : '';
                    const displayArtist = r.resolved_artist || r.artist;
                    const trackTitleHTML = r.resolved_track_id > 0
                        ? `<a class="entity-link entity-ellipsis" href="#/tracks/${r.resolved_track_id}">${esc(displayTrack)}</a>`
                        : `<strong class="entity-ellipsis">${esc(displayTrack)}</strong>`;
                    return `<span class="entity-wrap" title="${esc(displayTrack)}">${trackTitleHTML}${rawHint}</span><div class="form-hint cell-truncate" title="${esc(displayArtist)}">${artistLinkHTML(displayArtist, 0, { cls: 'form-hint' })}</div>`;
                }},
                {
                    key: 'album', label: '专辑 / 版本', cls: 'cell-sub', render: (r) => {
                        const displayAlbum = r.resolved_album || r.album;
                        const rawAlbumHint = r.resolved_album && r.resolved_album !== r.album
                            ? ` <span class="form-hint" title="播放器原始上报专辑名：${esc(r.album)}">原报: ${esc(r.album)}</span>`
                            : '';
                        const albumTitleHTML = r.album_id > 0
                            ? `<a class="entity-link entity-ellipsis" href="#/albums/${r.album_id}">${esc(displayAlbum)}</a>`
                            : `<span class="entity-ellipsis">${esc(displayAlbum)}</span>`;
                        return `<span class="entity-wrap" title="${esc(displayAlbum)}">${albumTitleHTML}${rawAlbumHint}</span>${r.album_subtitle ? ` <span class="chip" title="${esc(r.album_subtitle)}">${esc(r.album_subtitle)}</span>` : ''}`;
                    }
                },
                { key: 'album_id', label: 'album_id', sortable: true, cls: 'cell-nowrap', render: (r) => r.album_id > 0 ? `<a class="fk-link" href="#/albums/${r.album_id}">#${r.album_id}</a>` : filterChip('未归因', 'warn', 'unattributed', '1', 'album_id=0：尚未匹配/绑定专辑实体（属于身份识别阶段，与“未入库”不同；点击筛选未归因）') },
                { key: 'resolved_track_id', label: 'track_id', sortable: true, cls: 'cell-nowrap', render: (r) => r.resolved_track_id > 0 ? `<a class="fk-link" href="#/tracks/${r.resolved_track_id}">#${r.resolved_track_id}</a>` : filterChip('0 · 未归因', 'warn', 'unattributed', '1', 'resolved_track_id=0：尚未匹配/绑定曲目实体（属于身份识别阶段，与“未入库”不同；点击筛选未归因）') },
                { key: 'genre', label: '流派', cls: 'cell-nowrap', render: (r) => r.genre ? filterChip(r.genre, '', 'genre', r.genre) : '-' },
                { key: 'source', label: '来源', sortable: true, cls: 'cell-nowrap', render: (r) => r.source ? filterChip(r.source, 'info', 'source', r.source) : '-' },
                { key: 'resolution_status', label: '归因/状态', cls: 'cell-nowrap', render: (r) => {
                    const rm = resolutionStatusMeta(r.resolution_status);
                    const cm = resolutionConfidenceMeta(r.resolution_confidence);
                    return [
                        filterChip(rm.text, rm.cls, 'resolution_status', r.resolution_status, `${rm.desc}（点击筛选）`),
                        `<span class="chip ${cm.cls}" title="${esc(cm.desc)}">${esc(cm.text)}</span>`,
                        filterChip(r.scrobbled ? '已上报' : '未上报', r.scrobbled ? 'ok' : 'warn', 'scrobbled', r.scrobbled ? '1' : '0', r.scrobbled ? 'scrobbled=1：已上报至 Last.fm / ListenBrainz 等外部平台（点击筛选）' : 'scrobbled=0：尚未上报外部平台，可勾选后点「补推选中 Scrobble」（点击筛选）'),
                        filterChip(r.library_applied ? '已入库' : '未入库', r.library_applied ? 'ok' : '', 'library_applied', r.library_applied ? '1' : '0', r.library_applied ? 'library_applied=1：已将该次播放累加到主资料库统计（点击筛选）' : 'library_applied=0：统计落账阶段尚未完成，未累加到主资料库播放数（与“未归因”不同；点击筛选）'),
                    ].join(' ');
                }},
                { key: 'actions', label: '操作', cls: 'cell-nowrap', render: (r) => {
                    const isDone = r.library_applied && r.resolution_status === 'resolved';
                    return `<div class="cell-actions"><button class="btn btn-sm" data-row-action="edit">编辑</button>${isDone ? '' : '<button class="btn btn-sm" data-row-action="replay" title="重新校验匹配专辑与曲目并补写资料库统计（不重新上报 Last.fm / ListenBrainz）；若目标专辑尚未建库请先建专辑">自检入库</button>'}</div>`;
                }},
            ],
        });
    };

    const runSearch = () => {
        state.keyword = root.querySelector('#prKeyword').value.trim();
        state.genre = root.querySelector('#prGenre').value.trim();
        state.album_id = root.querySelector('#prAlbumId').value.trim();
        state.resolved_track_id = root.querySelector('#prTrackId').value.trim();
        state.source = root.querySelector('#prSource').value;
        state.resolution_status = root.querySelector('#prResStatus').value;
        state.scrobbled = root.querySelector('#prScrobbled').value;
        state.library_applied = root.querySelector('#prApplied').value;
        state.has_album_id = root.querySelector('#prHasAlbumId').checked;
        state.has_track_id = root.querySelector('#prHasTrackId').checked;
        state.unattributed = root.querySelector('#prUnattr').checked;
        state.offset = 0;
        load();
    };
    root.querySelector('#prSearchBtn').onclick = runSearch;
    root.querySelector('#prResetBtn').onclick = () => {
        state.keyword = ''; state.genre = ''; state.album_id = ''; state.resolved_track_id = '';
        state.source = ''; state.resolution_status = ''; state.scrobbled = ''; state.library_applied = '';
        state.has_album_id = false; state.has_track_id = false;
        state.unattributed = false; state.offset = 0; syncControlsFromState(); load();
    };

    const handleSyncScrobble = async (btn) => {
        const ids = Array.from(state.selected);
        if (!ids.length) { showToast('请先勾选需要补推 Scrobble 的流水', 'warn'); return; }
        const origText = btn.textContent;
        btn.disabled = true;
        btn.textContent = `补推中 (${ids.length})...`;
        showToast(`正在补推 ${ids.length} 条流水至外部平台，请稍候…`, 'ok', 4000);
        try {
            const res = await api.post('/api/unscrobbled-records/sync', { ids });
            const okCnt = res.success_count ?? 0;
            const failCnt = res.failed_count ?? 0;
            if (okCnt === 0 && failCnt === 0) {
                showToast('所选记录均已处于已上报状态，无需补推', 'warn');
            } else if (failCnt > 0) {
                showToast(`补推完成：成功 ${okCnt} 条，失败 ${failCnt} 条`, 'warn');
            } else {
                showToast(`补推完成：成功 ${okCnt} 条，失败 ${failCnt} 条`, 'ok');
            }
            state.selected.clear();
            load();
        } finally {
            btn.disabled = false;
            btn.textContent = origText;
        }
    };

    const handleBatchReplay = async (btn) => {
        const ids = Array.from(state.selected);
        if (!ids.length) { showToast('请先勾选需要自检入库的流水', 'warn'); return; }
        const origText = btn.textContent;
        btn.disabled = true;
        btn.textContent = `自检入库中 (${ids.length})...`;
        showToast(`正在对 ${ids.length} 条流水执行自检入库，请稍候…`, 'ok', 4000);
        try {
            const res = await api.post('/api/admin/play-records/replay', { record_ids: ids, dry_run: false });
            const results = res?.results || [];
            showReplayReportModal({ requestedIds: ids, results });
            state.selected.clear();
            ctx.refreshBadges?.();
            load();
        } finally {
            btn.disabled = false;
            btn.textContent = origText;
        }
    };

    const handleBatchEdit = () => {
        const ids = Array.from(state.selected);
        if (!ids.length) { showToast('请先勾选需要批量修正的流水', 'warn'); return; }
        openEditDrawer({
            title: `批量修正 ${ids.length} 条播放流水（留空字段不修改）`,
            showSkipNormalize: true,
            fields: [
                { name: 'album', label: '统一专辑名' },
                { name: 'album_subtitle', label: '统一版本说明' },
                { name: 'genre', label: '统一流派', type: 'relation', relation: 'genre', allowCustom: true, placeholder: '搜索流派（留空不修改）' },
                { name: 'album_id', label: '统一 album_id', type: 'relation', relation: 'album', placeholder: '搜索专辑（留空不修改）' },
                { name: 'release_type', label: '统一发行格式', type: 'select', options: RELEASE_TYPE_OPTIONS, emptyLabel: '（不修改）' },
                {
                    name: 'library_applied',
                    label: '是否入库 (library_applied)',
                    type: 'select',
                    emptyLabel: '（不修改）',
                    options: [
                        { value: '1', label: '已入库 (1)' },
                        { value: '0', label: '未入库 / 重置入库 (0)' },
                    ],
                },
            ],
            onSave: async (payload) => {
                const fields = {};
                Object.entries(payload).forEach(([k, v]) => {
                    if (k === 'skip_normalize') return;
                    if (k === 'library_applied') {
                        if (v === '1' || v === '0') fields[k] = v === '1';
                        return;
                    }
                    if (v !== '' && v !== 0 && v !== undefined) fields[k] = v;
                });
                if (Object.keys(fields).length === 0) {
                    showToast('请至少选择一个要批量修改的字段', 'warn');
                    return;
                }
                await api.post('/api/admin/play-records/batch-update', { ids, fields, skip_normalize: Boolean(payload.skip_normalize) });
                showToast(`已批量修正 ${ids.length} 条流水`, 'ok');
                state.selected.clear();
                load();
            },
        });
    };

    const tableHost = root.querySelector('#prTableHost');
    let wsRefreshTimer = null;
    const isRouteActive = () =>
        Boolean(tableHost) &&
        document.body.contains(tableHost) &&
        window.location.hash.startsWith('#/play-records');
    const cleanupWS = () => {
        if (wsRefreshTimer) {
            clearTimeout(wsRefreshTimer);
            wsRefreshTimer = null;
        }
        window.removeEventListener('sl:recent-plays-updated', onRecentPlaysWS);
        window.removeEventListener('hashchange', onHashChange);
    };
    const onHashChange = () => {
        if (!window.location.hash.startsWith('#/play-records')) {
            cleanupWS();
        }
    };
    const onRecentPlaysWS = () => {
        if (!isRouteActive()) {
            cleanupWS();
            return;
        }
        if (wsRefreshTimer) clearTimeout(wsRefreshTimer);
        wsRefreshTimer = setTimeout(() => {
            wsRefreshTimer = null;
            if (!isRouteActive()) {
                cleanupWS();
                return;
            }
            const drawerOpen = Boolean(document.getElementById('drawerRoot')?.children.length);
            const modalOpen = Boolean(document.getElementById('modalRoot')?.children.length);
            if (state.selected.size > 0 || drawerOpen || modalOpen) {
                return;
            }
            load();
            ctx.refreshBadges?.();
        }, 300);
    };
    window.addEventListener('sl:recent-plays-updated', onRecentPlaysWS);
    window.addEventListener('hashchange', onHashChange);

    ctx.setPageRefresh(load);
    await load();

    if (ctx.params.id) {
        try {
            const row = await api.get(`/api/admin/play-records/${encodeURIComponent(ctx.params.id)}`);
            if (row?.id) openEdit(row);
        } catch { /* noop */ }
    }
}

const ALBUM_MATCH_MODE_LABEL = {
    mutation: '新建/直写归因',
    identity: '身份精确匹配',
    track_album_unique: '唯一关联兜底',
};

function fmtIDChange(before, after, linkPrefix) {
    const b = Number(before || 0);
    const a = Number(after || 0);
    const renderID = (val) => (val > 0 ? `<a class="fk-link" href="#/${linkPrefix}/${val}">#${val}</a>` : '<span class="form-hint">0</span>');
    if (b === a) return renderID(a);
    return `${renderID(b)} → <strong>${renderID(a)}</strong>`;
}

function showReplayReportModal({ requestedIds = [], results = [] }) {
    const root = document.getElementById('modalRoot');
    if (!root) return;

    const appliedCount = results.filter((r) => r.after_applied).length;
    const pendingCount = results.length - appliedCount;
    const processedSet = new Set(results.map((r) => Number(r.id)));
    const skippedIds = requestedIds.filter((id) => !processedSet.has(Number(id)));

    const rowsHTML = results.map((r) => {
        const beforeSt = resolutionStatusMeta(r.before_status).text;
        const afterSt = resolutionStatusMeta(r.after_status).text;
        const stText = beforeSt === afterSt ? afterSt : `${beforeSt} → ${afterSt}`;
        const appliedChip = r.after_applied
            ? `<span class="chip ok">${r.before_applied ? '已入库' : '未入库 → 已入库'}</span>`
            : '<span class="chip warn">仍未入库</span>';

        const effects = [];
        if (r.album_match_mode && ALBUM_MATCH_MODE_LABEL[r.album_match_mode]) {
            effects.push(`<span class="chip info">${esc(ALBUM_MATCH_MODE_LABEL[r.album_match_mode])}</span>`);
        }
        if (r.track_play_count_incremented) {
            effects.push('<span class="chip ok">曲目播放 +1</span>');
        }
        if (r.album_play_count_incremented) {
            effects.push('<span class="chip ok">专辑播放 +1</span>');
        }

        return `
            <tr>
                <td class="cell-mono">#${esc(r.id)}</td>
                <td>
                    <strong>${esc(r.track)}</strong>
                    <div class="form-hint">${artistLinkHTML(r.artist, 0, { cls: 'form-hint' })} · ${esc(r.album)}</div>
                </td>
                <td>
                    <div>${esc(stText)}</div>
                    <div style="margin-top:4px;">${appliedChip}</div>
                </td>
                <td class="cell-mono">${fmtIDChange(r.before_album_id, r.after_album_id, 'albums')}</td>
                <td class="cell-mono">${fmtIDChange(r.before_track_id, r.resolved_track_id, 'tracks')}</td>
                <td>
                    <div style="display:flex;flex-wrap:wrap;gap:4px;">${effects.join('') || '<span class="form-hint">无统计变更</span>'}</div>
                    ${r.reason ? `<div class="form-hint" style="margin-top:4px;">${esc(r.reason)}</div>` : ''}
                </td>
            </tr>
        `;
    }).join('');

    const backdrop = document.createElement('div');
    backdrop.className = 'modal-backdrop';
    backdrop.innerHTML = `
        <div class="modal-box" style="width:min(960px, 94vw);max-height:85vh;display:flex;flex-direction:column;">
            <div class="modal-header">
                <h3 class="drawer-title">自检入库维护结果</h3>
                <button class="icon-btn" data-act="close">×</button>
            </div>
            <div class="modal-body" style="overflow:auto;">
                <div style="display:flex;flex-wrap:wrap;gap:8px;margin-bottom:12px;">
                    <span class="chip">提交 ${requestedIds.length} 条</span>
                    <span class="chip ok">成功入库 ${appliedCount} 条</span>
                    <span class="chip ${pendingCount > 0 ? 'warn' : ''}">仍未入库 ${pendingCount} 条</span>
                    <span class="chip">跳过 ${skippedIds.length} 条</span>
                </div>
                ${skippedIds.length ? `<div class="form-hint" style="margin-bottom:10px;">以下记录已处于入库状态，未进入本次自检队列：${skippedIds.map((id) => `#${esc(id)}`).join('、')}</div>` : ''}
                ${results.length ? `
                    <table class="data-table">
                        <thead>
                            <tr>
                                <th>流水 ID</th>
                                <th>曲目 / 艺人 / 专辑</th>
                                <th>状态变化</th>
                                <th>album_id</th>
                                <th>track_id</th>
                                <th>影响与诊断</th>
                            </tr>
                        </thead>
                        <tbody>${rowsHTML}</tbody>
                    </table>
                ` : '<div class="form-hint">本次没有符合条件（未入库）的流水需要处理。</div>'}
            </div>
            <div class="modal-footer">
                <button class="btn btn-primary" data-act="close">知道了</button>
            </div>
        </div>
    `;
    const close = () => backdrop.remove();
    backdrop.addEventListener('click', (e) => {
        if (e.target.closest('[data-act="close"]') || e.target === backdrop) close();
    });
    root.appendChild(backdrop);
}

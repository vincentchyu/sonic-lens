import { api } from '../core/api.js';
import { esc, fmtDuration, fmtTime, filterChip } from '../core/format.js';
import { renderDataTable } from '../components/data_table.js';
import { openEditDrawer } from '../components/edit_drawer.js';
import { openMergeModal } from '../components/merge_modal.js';
import { showToast } from '../components/toast.js';
import { PLAYER_SOURCE_OPTIONS } from '../core/enums.js';

function formatSourceLabel(src) {
    const raw = String(src || '');
    if (raw.length <= 24) return raw;
    if (raw.startsWith('file://')) {
        const lastSlash = raw.lastIndexOf('/');
        const base = lastSlash >= 0 ? raw.slice(lastSlash + 1) : raw;
        if (base.length <= 22) return `…/${base}`;
        return `${raw.slice(0, 10)}…${base.slice(-12)}`;
    }
    return `${raw.slice(0, 12)}…${raw.slice(-10)}`;
}

export async function renderTracks(root, ctx) {
    const state = {
        keyword: ctx.params.keyword || '',
        source: ctx.params.source || '',
        genre: ctx.params.genre || '',
        orphan: ctx.params.orphan === '1' || ctx.params.orphan === 'true',
        missing_genre: ctx.params.missing_genre === '1',
        favorite: ctx.params.favorite === '1',
        sort_by: 'play_count',
        sort_order: 'desc',
        limit: 50,
        offset: 0,
    };

    root.innerHTML = `
        <div class="page-header">
            <div>
                <h1 class="page-title">曲目 (track)</h1>
                <p class="page-subtitle">Tier 1 严禁物理 DELETE · 点击流派或来源胶囊可直接按条件筛选</p>
            </div>
            <div class="page-actions">
                <button class="btn" id="tkMergeBtn">安全合并曲目</button>
                <button class="btn btn-primary" id="tkCreateBtn">+ 新建曲目</button>
            </div>
        </div>
        <div class="filter-bar">
            <input class="input" id="tkKeyword" placeholder="搜索曲名/艺人/专辑..." value="${esc(state.keyword)}" style="width:210px;" />
            <input class="input" id="tkGenre" placeholder="流派筛选..." value="${esc(state.genre)}" style="width:130px;" />
            <input class="input" id="tkSource" placeholder="来源标识/路径..." value="${esc(state.source)}" style="width:160px;" />
            <select class="select" id="tkSort">
                <option value="play_count" ${state.sort_by === 'play_count' ? 'selected' : ''}>按播放数</option>
                <option value="updated_at" ${state.sort_by === 'updated_at' ? 'selected' : ''}>按更新时间</option>
                <option value="created_at" ${state.sort_by === 'created_at' ? 'selected' : ''}>按创建时间</option>
            </select>
            <label class="checkbox-inline"><input type="checkbox" id="tkOrphan" ${state.orphan ? 'checked' : ''} /> 孤儿曲目</label>
            <label class="checkbox-inline"><input type="checkbox" id="tkMissingGenre" ${state.missing_genre ? 'checked' : ''} /> 缺流派</label>
            <label class="checkbox-inline"><input type="checkbox" id="tkFav" ${state.favorite ? 'checked' : ''} /> 已收藏</label>
            <button class="btn btn-primary" id="tkSearchBtn">查询</button>
            <button class="btn" id="tkResetBtn">重置</button>
        </div>
        <div id="tkTableHost"></div>
    `;

    const syncControlsFromState = () => {
        root.querySelector('#tkKeyword').value = state.keyword;
        root.querySelector('#tkGenre').value = state.genre;
        root.querySelector('#tkSource').value = state.source;
        root.querySelector('#tkSort').value = state.sort_by;
        root.querySelector('#tkOrphan').checked = state.orphan;
        root.querySelector('#tkMissingGenre').checked = state.missing_genre;
        root.querySelector('#tkFav').checked = state.favorite;
    };

    const trackFields = [
        { name: 'track', label: '曲名 (track)' },
        { name: 'artist', label: '艺术家 (artist)' },
        { name: 'album', label: '专辑 (album)' },
        { name: 'album_subtitle', label: '版本说明 (album_subtitle)' },
        { name: 'album_artist', label: '专辑艺人' },
        { name: 'genre', label: '流派 (genre)', type: 'relation', relation: 'genre', allowCustom: true },
        { name: 'disc_number', label: '碟号', type: 'number' },
        { name: 'track_number', label: '轨号', type: 'number' },
        { name: 'duration', label: '时长 (秒)', type: 'number' },
        { name: 'play_count', label: '播放数', type: 'number' },
        { name: 'composer', label: '作曲' },
        { name: 'source', label: '来源', type: 'combobox', options: PLAYER_SOURCE_OPTIONS },
        { name: 'music_brainz_id', label: 'MusicBrainz ID', full: true },
        { name: 'is_apple_music_fav', label: 'Apple Music 收藏（仅本地）', type: 'checkbox', hint: '仅修改本地 track 表，不同步外部平台' },
        { name: 'is_last_fm_fav', label: 'Last.fm 收藏（仅本地）', type: 'checkbox', hint: '如需同步外部，请进曲目工作台 → 播放流水与收藏' },
        { name: 'is_listenbrainz_fav', label: 'ListenBrainz 收藏（仅本地）', type: 'checkbox', hint: '如需同步外部，请进曲目工作台 → 播放流水与收藏' },
    ];

    const load = async () => {
        const res = await api.get('/api/admin/tracks', {
            keyword: state.keyword,
            source: state.source,
            genre: state.genre,
            orphan: state.orphan ? '1' : '',
            missing_genre: state.missing_genre ? '1' : '',
            favorite: state.favorite ? '1' : '',
            sort_by: state.sort_by,
            sort_order: state.sort_order,
            limit: state.limit,
            offset: state.offset,
        });
        renderDataTable({
            container: root.querySelector('#tkTableHost'),
            rows: res.items || [],
            total: res.total || 0,
            limit: state.limit,
            offset: state.offset,
            sortBy: state.sort_by,
            sortOrder: state.sort_order,
            onPageChange: (n) => { state.offset = n; load(); },
            onSortChange: (col, ord) => { state.sort_by = col; state.sort_order = ord; state.offset = 0; load(); },
            onChipFilter: (key, val) => {
                if (key === 'genre') { state.genre = val; state.missing_genre = false; }
                else if (key === 'missing_genre') { state.missing_genre = true; state.genre = ''; }
                else if (key === 'source') state.source = val;
                state.offset = 0;
                syncControlsFromState();
                load();
            },
            onRowAction: (act, row) => {
                if (act === 'edit') {
                    openEditDrawer({
                        title: `编辑曲目 #${row.id}`,
                        initial: row,
                        fields: trackFields,
                        showSkipNormalize: true,
                        onSave: async (payload) => {
                            await api.put(`/api/admin/tracks/${row.id}`, payload);
                            showToast(`已更新曲目 #${row.id}`, 'ok');
                            load();
                        },
                    });
                } else if (act === 'merge') {
                    openMergeModal({ title: '安全合并曲目', endpoint: '/api/admin/tracks/merge', defaultSourceId: row.id, label: 'Track ID', entityType: 'track', onMerged: load });
                }
            },
            columns: [
                { key: 'id', label: 'ID', sortable: true, cls: 'cell-mono cell-nowrap', width: '60px' },
                { key: 'track', label: '曲目 / 艺人', sortable: true, cls: 'cell-main', render: (r) => `<a class="entity-link" href="#/tracks/${r.id}">${esc(r.track)}</a><div class="form-hint cell-truncate">${esc(r.artist)}</div>` },
                { key: 'album', label: '专辑 / 位置', sortable: true, cls: 'cell-sub', render: (r) => `<span class="cell-truncate" style="display:inline-block;max-width:170px;vertical-align:middle;">${esc(r.album)}</span> <span class="code-inline">D${r.disc_number || 1}-${r.track_number || 0}</span>` },
                { key: 'genre', label: '流派', cls: 'cell-nowrap', render: (r) => r.genre ? filterChip(r.genre, '', 'genre', r.genre) : filterChip('缺失', 'warn', 'missing_genre', '1') },
                { key: 'source', label: '来源', cls: 'cell-nowrap', render: (r) => r.source ? filterChip(formatSourceLabel(r.source), 'info', 'source', r.source, r.source) : '-' },
                { key: 'duration', label: '时长', sortable: true, cls: 'cell-num', width: '64px', render: (r) => fmtDuration(r.duration) },
                { key: 'play_count', label: '播放', sortable: true, cls: 'cell-num', width: '64px' },
                { key: 'updated_at', label: '更新时间', sortable: true, cls: 'cell-time', width: '126px', render: (r) => fmtTime(r.updated_at) },
                { key: 'created_at', label: '创建时间', sortable: true, cls: 'cell-time', width: '126px', render: (r) => fmtTime(r.created_at) },
                { key: 'links', label: '直达', cls: 'cell-links', width: '132px', render: (r) => `<a class="fk-link" href="#/tracks/${r.id}?tab=lyrics">歌词</a><a class="fk-link" href="#/tracks/${r.id}?tab=insight">音眸</a><a class="fk-link" href="#/tracks/${r.id}?tab=activity">流水</a>` },
                { key: 'actions', label: '操作', cls: 'cell-nowrap', width: '148px', render: (r) => `<div class="cell-actions"><a class="btn btn-sm btn-primary" href="#/tracks/${r.id}">工作台</a><button class="btn btn-sm" data-row-action="edit">快编</button><button class="btn btn-sm" data-row-action="merge">合并</button></div>` },
            ],
        });
    };

    const runSearch = () => {
        state.keyword = root.querySelector('#tkKeyword').value.trim();
        state.genre = root.querySelector('#tkGenre').value.trim();
        state.source = root.querySelector('#tkSource').value.trim();
        state.sort_by = root.querySelector('#tkSort').value;
        state.orphan = root.querySelector('#tkOrphan').checked;
        state.missing_genre = root.querySelector('#tkMissingGenre').checked;
        state.favorite = root.querySelector('#tkFav').checked;
        state.offset = 0;
        load();
    };
    root.querySelector('#tkSearchBtn').onclick = runSearch;
    root.querySelector('#tkSort').onchange = () => { state.sort_by = root.querySelector('#tkSort').value; state.sort_order = 'desc'; state.offset = 0; load(); };
    root.querySelector('#tkResetBtn').onclick = () => {
        state.keyword = ''; state.genre = ''; state.source = '';
        state.orphan = false; state.missing_genre = false; state.favorite = false;
        state.offset = 0; syncControlsFromState(); load();
    };
    root.querySelector('#tkKeyword').addEventListener('keydown', (e) => { if (e.key === 'Enter') runSearch(); });
    root.querySelector('#tkGenre').addEventListener('keydown', (e) => { if (e.key === 'Enter') runSearch(); });
    root.querySelector('#tkSource').addEventListener('keydown', (e) => { if (e.key === 'Enter') runSearch(); });
    root.querySelector('#tkMergeBtn').onclick = () => openMergeModal({ title: '安全合并曲目', endpoint: '/api/admin/tracks/merge', label: 'Track ID', entityType: 'track', onMerged: load });
    root.querySelector('#tkCreateBtn').onclick = () => openEditDrawer({
        title: '新建曲目', fields: trackFields, showSkipNormalize: true,
        onSave: async (payload) => { await api.post('/api/admin/tracks', payload); showToast('曲目创建成功', 'ok'); load(); },
    });

    ctx.setPageRefresh(load);
    await load();
}

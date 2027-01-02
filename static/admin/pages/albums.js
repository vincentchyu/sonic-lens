import {api} from '../core/api.js';
import {albumSyncStatusMeta, esc, filterChip, fmtTime, releaseTypeMeta} from '../core/format.js';
import {saveAlbumNavSnapshot} from '../core/album_nav.js';
import {artistLinkHTML} from '../core/artist_nav.js';
import {renderDataTable} from '../components/data_table.js';
import {openEditDrawer} from '../components/edit_drawer.js';
import {openMergeModal} from '../components/merge_modal.js';
import {showToast} from '../components/toast.js';
import {ALBUM_SYNC_STATUS_OPTIONS, RELEASE_TYPE_OPTIONS,} from '../core/enums.js';

export async function renderAlbums(root, ctx) {
    const state = {
        keyword: ctx.params.keyword || '',
        release_type: ctx.params.release_type || '',
        genre: ctx.params.genre || '',
        missing_cover: ctx.params.missing_cover === '1',
        missing_genre: ctx.params.missing_genre === '1',
        sync_status: ctx.params.sync_status ?? '',
        neodb: ['bound', 'unbound', 'marked', 'unmarked'].includes(ctx.params.neodb) ? ctx.params.neodb : '',
        sort_by: 'play_count',
        sort_order: 'desc',
        limit: 50,
        offset: 0,
    };

    const albumFields = [
        { name: 'name', label: '专辑名 (name)' },
        { name: 'name_subtitle', label: '版本说明 (name_subtitle)' },
        {name: 'artist', label: '艺术家 (artist)', type: 'artist'},
        { name: 'release_type', label: '发行格式 (release_type)', type: 'select', options: RELEASE_TYPE_OPTIONS },
        { name: 'release_date', label: '发行日期' },
        { name: 'original_release_date', label: '原始发行日期' },
        { name: 'genre', label: '流派 (genre)', type: 'relation', relation: 'genre', allowCustom: true },
        { name: 'country', label: '国家/地区' },
        { name: 'total_discs', label: '总碟数', type: 'number' },
        { name: 'sync_status', label: '同步状态', type: 'select', valueType: 'number', options: ALBUM_SYNC_STATUS_OPTIONS },
        { name: 'play_count', label: '播放数', type: 'number' },
        { name: 'barcode', label: '条形码' },
        { name: 'cover_art_url', label: '封面 URL', full: true },
        { name: 'cover_art_object_key', label: '封面对象存储 Key', full: true },
    ];

    root.innerHTML = `
        <div class="page-header">
            <div>
                <h1 class="page-title">专辑 (album)</h1>
                <p class="page-subtitle">Tier 1 严禁物理 DELETE · 点击表格内格式、流派或同步态胶囊可直接按该条件筛选</p>
            </div>
            <div class="page-actions">
                <button class="btn" id="alMergeBtn">安全合并专辑</button>
                <button class="btn btn-primary" id="alCreateBtn">+ 新建专辑</button>
            </div>
        </div>
        <div class="filter-bar">
            <input class="input" id="alKeyword" placeholder="搜索专辑名/艺人/流派..." value="${esc(state.keyword)}" style="width:210px;" />
            <select class="select" id="alReleaseType">
                <option value="">全部格式</option>
                <option value="album" ${state.release_type === 'album' ? 'selected' : ''}>album · 专辑</option>
                <option value="lp" ${state.release_type === 'lp' ? 'selected' : ''}>lp · LP</option>
                <option value="ep" ${state.release_type === 'ep' ? 'selected' : ''}>ep · EP</option>
                <option value="single" ${state.release_type === 'single' ? 'selected' : ''}>single · 单曲</option>
                <option value="live" ${state.release_type === 'live' ? 'selected' : ''}>live · 现场</option>
                <option value="compilation" ${state.release_type === 'compilation' ? 'selected' : ''}>compilation · 精选</option>
            </select>
            <input class="input" id="alGenre" placeholder="流派筛选..." value="${esc(state.genre)}" style="width:140px;" />
            <select class="select" id="alSync">
                <option value="">全部同步状态</option>
                <option value="0" ${state.sync_status === '0' ? 'selected' : ''}>0 · 未同步</option>
                <option value="1" ${state.sync_status === '1' ? 'selected' : ''}>1 · 初选搜索</option>
                <option value="2" ${state.sync_status === '2' ? 'selected' : ''}>2 · 初选关联</option>
                <option value="3" ${state.sync_status === '3' ? 'selected' : ''}>3 · 精选维护</option>
                <option value="4" ${state.sync_status === '4' ? 'selected' : ''}>4 · 已锁定</option>
            </select>
            <select class="select" id="alSort">
                <option value="play_count" ${state.sort_by === 'play_count' ? 'selected' : ''}>按播放数</option>
                <option value="updated_at" ${state.sort_by === 'updated_at' ? 'selected' : ''}>按更新时间</option>
                <option value="created_at" ${state.sort_by === 'created_at' ? 'selected' : ''}>按创建时间</option>
                <option value="release_date" ${state.sort_by === 'release_date' ? 'selected' : ''}>按发行日</option>
            </select>
            <label class="checkbox-inline"><input type="checkbox" id="alMissCover" ${state.missing_cover ? 'checked' : ''} /> 缺封面</label>
            <label class="checkbox-inline"><input type="checkbox" id="alMissGenre" ${state.missing_genre ? 'checked' : ''} /> 缺流派</label>
            <select class="select" id="alNeoDB" title="按 NeoDB 绑定/已标记状态筛选">
                <option value="">NeoDB · 全部</option>
                <option value="bound" ${state.neodb === 'bound' ? 'selected' : ''}>已绑定 NeoDB</option>
                <option value="unbound" ${state.neodb === 'unbound' ? 'selected' : ''}>未绑定 NeoDB</option>
                <option value="marked" ${state.neodb === 'marked' ? 'selected' : ''}>已标记已听</option>
                <option value="unmarked" ${state.neodb === 'unmarked' ? 'selected' : ''}>已绑定未听</option>
            </select>
            <button class="btn btn-primary" id="alSearchBtn">查询</button>
            <button class="btn" id="alResetBtn">重置</button>
        </div>
        <div id="alTableHost"></div>
    `;

    const syncControlsFromState = () => {
        root.querySelector('#alKeyword').value = state.keyword;
        root.querySelector('#alReleaseType').value = state.release_type;
        root.querySelector('#alGenre').value = state.genre;
        root.querySelector('#alSync').value = state.sync_status;
        root.querySelector('#alNeoDB').value = state.neodb;
        root.querySelector('#alSort').value = state.sort_by;
        root.querySelector('#alMissCover').checked = state.missing_cover;
        root.querySelector('#alMissGenre').checked = state.missing_genre;
    };

    const load = async () => {
        const res = await api.get('/api/admin/albums', {
            keyword: state.keyword,
            release_type: state.release_type,
            genre: state.genre,
            sync_status: state.sync_status,
            neodb: state.neodb,
            missing_cover: state.missing_cover ? '1' : '',
            missing_genre: state.missing_genre ? '1' : '',
            sort_by: state.sort_by,
            sort_order: state.sort_order,
            limit: state.limit,
            offset: state.offset,
        });
        // 写入当前视图顺序快照，供详情页「下一张专辑」按当前排序/筛选顺序切换（跨分页需重新进入）。
        saveAlbumNavSnapshot(
            (res.items || []).map((r) => r.id),
            state.sort_by,
            state.sort_order,
            {
                keyword: state.keyword,
                release_type: state.release_type,
                genre: state.genre,
                sync_status: state.sync_status,
                neodb: state.neodb,
                missing_cover: state.missing_cover,
                missing_genre: state.missing_genre,
            },
        );
        renderDataTable({
            container: root.querySelector('#alTableHost'),
            rows: res.items || [],
            total: res.total || 0,
            limit: state.limit,
            offset: state.offset,
            sortBy: state.sort_by,
            sortOrder: state.sort_order,
            onPageChange: (n) => { state.offset = n; load(); },
            onSortChange: (col, ord) => { state.sort_by = col; state.sort_order = ord; state.offset = 0; load(); },
            onChipFilter: (key, val) => {
                if (key === 'release_type') state.release_type = val;
                else if (key === 'genre') { state.genre = val; state.missing_genre = false; }
                else if (key === 'missing_genre') { state.missing_genre = true; state.genre = ''; }
                else if (key === 'sync_status') state.sync_status = String(val);
                else if (key === 'neodb_bound') { state.neodb = 'bound'; }
                else if (key === 'neodb_unbound') { state.neodb = 'unbound'; }
                else if (key === 'neodb_unmarked') { state.neodb = 'unmarked'; }
                state.offset = 0;
                syncControlsFromState();
                load();
            },
            onRowAction: (act, row) => {
                if (act === 'edit') {
                    openEditDrawer({
                        title: `编辑专辑 #${row.id}`,
                        initial: row,
                        fields: albumFields,
                        showSkipNormalize: true,
                        wide: true,
                        onSave: async (p) => {
                            await api.put(`/api/admin/albums/${row.id}`, p);
                            showToast(`已更新专辑 #${row.id}`, 'ok');
                            load();
                        },
                    });
                } else if (act === 'merge') {
                    openMergeModal({ title: '安全合并专辑', endpoint: '/api/admin/albums/merge', defaultSourceId: row.id, label: 'Album ID', entityType: 'album', onMerged: load });
                }
            },
            columns: [
                { key: 'id', label: 'ID', sortable: true, cls: 'cell-mono cell-nowrap', width: '60px' },
                {
                    key: 'name', label: '专辑 / 艺人', sortable: true, cls: 'cell-main', render: (r) => {
                        const insightDot = r.has_insight
                            ? `<span class="insight-dot" title="已有 ${Number(r.insight_count || 1)} 个可用专辑音眸版本" aria-label="已有专辑音眸"></span>`
                            : '';
                        return `<div class="entity-title-row"><a class="entity-link" href="#/albums/${r.id}" title="${esc(r.name)}">${esc(r.name)}</a>${insightDot}</div>${r.name_subtitle ? `<span class="chip" title="${esc(r.name_subtitle)}">${esc(r.name_subtitle)}</span>` : ''}<div class="form-hint cell-truncate" title="${esc(r.artist)}">${artistLinkHTML(r.artist, 0, {cls: 'form-hint'})}</div>`;
                    }
                },
                { key: 'release_date', label: '发行日', sortable: true, cls: 'cell-nowrap', width: '96px' },
                { key: 'release_type', label: '格式', cls: 'cell-nowrap', render: (r) => {
                    const m = releaseTypeMeta(r.release_type);
                    return m ? filterChip(m.text, m.cls, 'release_type', r.release_type, `点击筛选格式: ${r.release_type}`) : '-';
                }},
                { key: 'genre', label: '流派', cls: 'cell-nowrap', render: (r) => r.genre
                    ? filterChip(r.genre, '', 'genre', r.genre, `点击筛选流派: ${r.genre}`)
                    : filterChip('缺失', 'warn', 'missing_genre', '1', '点击筛选所有缺失流派专辑') },
                { key: 'sync_status', label: '同步态', sortable: true, cls: 'cell-nowrap', render: (r) => {
                    const m = albumSyncStatusMeta(r.sync_status);
                    return filterChip(m.text, m.cls, 'sync_status', r.sync_status, `${m.desc}（点击筛选）`);
                }},
                { key: 'play_count', label: '播放', sortable: true, cls: 'cell-num', width: '64px' },
                { key: 'updated_at', label: '更新时间', sortable: true, cls: 'cell-time', width: '126px', render: (r) => fmtTime(r.updated_at) },
                { key: 'created_at', label: '创建时间', sortable: true, cls: 'cell-time', width: '126px', render: (r) => fmtTime(r.created_at) },
                { key: 'neodb', label: 'NeoDB', cls: 'cell-nowrap', width: '96px', render: (r) => {
                    if (!r.neodb_bound) return filterChip('未绑定', '', 'neodb_unbound', '1', '点击筛选未绑定 NeoDB 的专辑');
                    if (r.neodb_listened_marked_at) {
                        return filterChip(`✓ 已听 ${String(r.neodb_listened_marked_at).slice(0, 10)}`, 'ok', 'neodb_bound', 'bound', `已于 ${fmtTime(r.neodb_listened_marked_at)} 标记已听（点击筛选已绑定）`);
                    }
                    return filterChip('已绑定', 'warn', 'neodb_unmarked', 'unmarked', '已绑定但未标记已听（点击筛选已绑定未听）');
                } },
                { key: 'links', label: '直达', cls: 'cell-links', width: '132px', render: (r) => `<a class="fk-link" href="#/albums/${r.id}?tab=tracks">曲目</a><a class="fk-link" href="#/albums/${r.id}?tab=mb">MB</a><a class="fk-link" href="#/albums/${r.id}?tab=neodb">NeoDB</a>` },
                { key: 'actions', label: '操作', cls: 'cell-nowrap', width: '148px', render: (r) => {
                    const isLocked = Number(r.sync_status) === 4;
                    if (isLocked) {
                        return `<div class="cell-actions"><a class="btn btn-sm btn-primary" href="#/albums/${r.id}">工作台</a></div>`;
                    }
                    return `<div class="cell-actions"><a class="btn btn-sm btn-primary" href="#/albums/${r.id}">工作台</a><button class="btn btn-sm" data-row-action="edit">快编</button><button class="btn btn-sm" data-row-action="merge">合并</button></div>`;
                } },
            ],
        });
    };

    const runSearch = () => {
        state.keyword = root.querySelector('#alKeyword').value.trim();
        state.release_type = root.querySelector('#alReleaseType').value;
        state.genre = root.querySelector('#alGenre').value.trim();
        state.sync_status = root.querySelector('#alSync').value;
        state.neodb = root.querySelector('#alNeoDB').value;
        state.sort_by = root.querySelector('#alSort').value;
        state.missing_cover = root.querySelector('#alMissCover').checked;
        state.missing_genre = root.querySelector('#alMissGenre').checked;
        state.offset = 0;
        load();
    };
    root.querySelector('#alSearchBtn').onclick = runSearch;
    root.querySelector('#alSort').onchange = () => { state.sort_by = root.querySelector('#alSort').value; state.sort_order = 'desc'; state.offset = 0; load(); };
    root.querySelector('#alResetBtn').onclick = () => {
        state.keyword = ''; state.release_type = ''; state.genre = '';
        state.sync_status = ''; state.missing_cover = false; state.missing_genre = false;
        state.neodb = '';
        state.offset = 0; syncControlsFromState(); load();
    };
    root.querySelector('#alMergeBtn').onclick = () => openMergeModal({ title: '安全合并专辑', endpoint: '/api/admin/albums/merge', label: 'Album ID', entityType: 'album', onMerged: load });
    root.querySelector('#alCreateBtn').onclick = () => openEditDrawer({
        title: '新建专辑', fields: albumFields, showSkipNormalize: true, wide: true,
        onSave: async (p) => { await api.post('/api/admin/albums', p); showToast('创建专辑成功', 'ok'); load(); },
    });

    if (ctx.params.id) {
        try {
            const row = await api.get(`/api/admin/albums/${ctx.params.id}`);
            if (row?.id) openEditDrawer({
                title: `编辑专辑 #${row.id}`, initial: row, fields: albumFields, showSkipNormalize: true, wide: true,
                onSave: async (p) => { await api.put(`/api/admin/albums/${row.id}`, p); showToast('保存成功', 'ok'); load(); },
            });
        } catch { /* noop */ }
    }

    ctx.setPageRefresh(load);
    await load();
}

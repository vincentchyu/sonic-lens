import { api } from '../core/api.js';
import { navigate } from '../core/router.js';
import { esc, fmtTime, mediaURL, prettyJSON, albumSyncStatusMeta, releaseTypeMeta } from '../core/format.js';
import { openEditDrawer, openJSONDrawer } from '../components/edit_drawer.js';
import { openMBReleaseVisualDrawer } from '../components/mb_release_drawer.js';
import { extractMBID, mountMBPreviewEditor } from '../components/mb_preview_editor.js';
import { openInsightLauncher } from '../components/insight_launcher.js';
import { openInsightViewer } from '../components/insight_viewer.js';
import { openMergeModal } from '../components/merge_modal.js';
import { confirmAction } from '../components/confirm_modal.js';
import { openUnlinkModal } from '../components/unlink_modal.js';
import { showToast } from '../components/toast.js';
import { withButtonBusy } from '../core/ui.js';
import { mountRelationPicker } from '../components/relation_picker.js';
import {
    RELEASE_TYPE_OPTIONS,
    ALBUM_SYNC_STATUS_OPTIONS,
    ALBUM_MB_STATUS_OPTIONS,
    ALBUM_PACKAGING_OPTIONS,
    renderSelectOptionsHTML,
} from '../core/enums.js';

const TABS = [
    { key: 'info', label: '基础信息' },
    { key: 'tracks', label: '曲目与碟轨' },
    { key: 'mb', label: 'MusicBrainz 维护' },
    { key: 'neodb', label: 'NeoDB 中文资料' },
    { key: 'insight', label: '专辑音眸' },
    { key: 'plays', label: '播放流水' },
];

export async function renderAlbumDetail(root, ctx) {
    const albumId = Number(ctx.id);
    if (!albumId) {
        root.innerHTML = '<div class="empty-state">无效的专辑 ID</div>';
        return;
    }

    const state = {
        tab: ctx.params.tab || 'info',
        album: null,
        selectedMB: null,
        preview: null,
        tabPickers: [],
    };

    const cleanupTabPickers = () => {
        state.tabPickers.forEach((p) => p?.destroy?.());
        state.tabPickers = [];
    };

    const loadAlbum = async () => {
        cleanupTabPickers();
        const album = await api.get(`/api/admin/albums/${albumId}`);
        state.album = album;
        ctx.setBreadcrumb([
            { label: '专辑 (album)', href: '#/albums' },
            { label: `${album.artist} · ${album.name} (#${album.id})` },
        ]);
        renderShell();
        await renderActiveTab();
    };

    const renderShell = () => {
        const a = state.album;
        const coverHTML = a.cover_art_url
            ? `<img class="entity-cover" src="${esc(mediaURL(a.cover_art_url))}" alt="${esc(a.name)}" />`
            : `<div class="entity-cover">◎</div>`;
        const isLocked = Number(a.sync_status) === 4;

        const syncMeta = albumSyncStatusMeta(a.sync_status);
        const rtMeta = releaseTypeMeta(a.release_type);
        root.innerHTML = `
            <div class="entity-hero">
                <div class="entity-hero-left">
                    ${coverHTML}
                    <div class="entity-meta">
                        <h1 class="entity-title">
                            ${esc(a.name)}
                            ${a.name_subtitle ? `<span class="chip accent">${esc(a.name_subtitle)}</span>` : ''}
                            ${rtMeta ? `<span class="chip ${rtMeta.cls}">${esc(rtMeta.text)}</span>` : ''}
                        </h1>
                        <div class="entity-subtitle">
                            <a href="#/albums?keyword=${encodeURIComponent(a.artist)}">${esc(a.artist)}</a>
                            ${a.release_date ? ` · 发行 ${esc(a.release_date)}` : ''}
                            ${a.genre ? ` · <a href="#/albums?genre=${encodeURIComponent(a.genre)}">${esc(a.genre)}</a>` : ''}
                        </div>
                        <div class="entity-pills">
                            <span class="chip">ID #${a.id}</span>
                            <span class="chip ${syncMeta.cls}" title="${esc(syncMeta.desc)}">同步态: ${esc(syncMeta.text)}</span>
                            <span class="chip">播放数: ${a.play_count || 0}</span>
                            <span class="chip">碟数: ${a.total_discs || 1}</span>
                        </div>
                    </div>
                </div>
                <div class="entity-actions">
                    <button class="btn" id="adBackBtn">← 返回专辑库</button>
                    <button class="btn" id="adLockBtn">${isLocked ? '解锁维护' : '锁定专辑'}</button>
                    ${isLocked ? '' : '<button class="btn" id="adMergeBtn">安全合并</button>'}
                </div>
            </div>

            ${isLocked ? `<div class="alert-banner"><span>当前专辑已锁定 (4 · 已锁定)：基础信息、曲目编排、安全合并与 MusicBrainz 自动维护均已只读冻结；如需修改请先点击右上角「解锁维护」。</span></div>` : ''}

            <div class="segmented-tabs" id="adTabs">
                ${TABS.map((t) => `<button class="seg-btn ${state.tab === t.key ? 'active' : ''}" data-tab="${t.key}">${esc(t.label)}</button>`).join('')}
            </div>

            <div id="adTabBody"><div class="loading-state">加载中...</div></div>
        `;

        root.querySelector('#adBackBtn').onclick = () => navigate('/albums');
        root.querySelector('#adLockBtn').onclick = async () => {
            await api.post(`/api/albums/${albumId}/${isLocked ? 'unlock' : 'lock'}`);
            showToast(isLocked ? '已解锁专辑' : '已锁定专辑', 'ok');
            loadAlbum();
        };
        root.querySelector('#adMergeBtn')?.addEventListener('click', () => {
            openMergeModal({
                title: `安全合并专辑 #${albumId}`,
                endpoint: '/api/admin/albums/merge',
                defaultSourceId: albumId,
                label: 'Album ID',
                entityType: 'album',
                onMerged: (report) => {
                    showToast('合并完成，跳转到目标专辑', 'ok');
                    if (report?.target_id) navigate(`/albums/${report.target_id}`);
                    else loadAlbum();
                },
            });
        });
        root.querySelectorAll('#adTabs .seg-btn').forEach((btn) => {
            btn.onclick = () => {
                state.tab = btn.dataset.tab;
                root.querySelectorAll('#adTabs .seg-btn').forEach((b) => b.classList.toggle('active', b.dataset.tab === state.tab));
                renderActiveTab();
            };
        });
    };

    const renderActiveTab = async () => {
        cleanupTabPickers();
        const body = root.querySelector('#adTabBody');
        body.innerHTML = '<div class="loading-state">加载中...</div>';
        if (state.tab === 'info') await renderInfoTab(body);
        else if (state.tab === 'tracks') await renderTracksTab(body);
        else if (state.tab === 'mb') await renderMBTab(body);
        else if (state.tab === 'neodb') await renderNeoDBTab(body);
        else if (state.tab === 'insight') await renderInsightTab(body);
        else if (state.tab === 'plays') await renderPlaysTab(body);
    };

    const renderInfoTab = async (body) => {
        const a = state.album;
        const isLocked = Number(a.sync_status) === 4;
        const dis = isLocked ? 'disabled' : '';
        body.innerHTML = `
            <section class="panel">
                <div class="panel-header"><h3 class="panel-title">专辑基础字段${isLocked ? '（已锁定只读）' : '维护'}</h3></div>
                <form class="form-grid" id="adInfoForm">
                    <div class="form-field"><label>专辑名 (name)</label><input class="input" name="name" value="${esc(a.name)}" ${dis} /></div>
                    <div class="form-field"><label>版本说明 (name_subtitle)</label><input class="input" name="name_subtitle" value="${esc(a.name_subtitle)}" ${dis} /></div>
                    <div class="form-field"><label>艺术家 (artist)</label><input class="input" name="artist" value="${esc(a.artist)}" ${dis} /></div>
                    <div class="form-field"><label>发行格式 (release_type)</label>
                        <select class="select" name="release_type" ${dis}>
                            ${renderSelectOptionsHTML(RELEASE_TYPE_OPTIONS, a.release_type)}
                        </select>
                    </div>
                    <div class="form-field"><label>发行日期</label><input class="input" name="release_date" value="${esc(a.release_date)}" ${dis} /></div>
                    <div class="form-field"><label>原始发行日期</label><input class="input" name="original_release_date" value="${esc(a.original_release_date)}" ${dis} /></div>
                    <div class="form-field"><label>流派 (genre)</label><div class="picker-slot" id="adGenreSlot"></div></div>
                    <div class="form-field"><label>国家/地区</label><input class="input" name="country" value="${esc(a.country)}" ${dis} /></div>
                    <div class="form-field"><label>总碟数</label><input class="input" type="number" name="total_discs" value="${esc(a.total_discs || 1)}" ${dis} /></div>
                    <div class="form-field"><label>条形码</label><input class="input" name="barcode" value="${esc(a.barcode)}" ${dis} /></div>
                    <div class="form-field"><label>状态 (status)</label>
                        <select class="select" name="status" ${dis}>
                            ${renderSelectOptionsHTML(ALBUM_MB_STATUS_OPTIONS, a.status)}
                        </select>
                    </div>
                    <div class="form-field"><label>包装 (packaging)</label>
                        <select class="select" name="packaging" ${dis}>
                            ${renderSelectOptionsHTML(ALBUM_PACKAGING_OPTIONS, a.packaging)}
                        </select>
                    </div>
                    <div class="form-field"><label>同步状态 (sync_status)</label>
                        <select class="select" name="sync_status" ${dis}>
                            ${renderSelectOptionsHTML(ALBUM_SYNC_STATUS_OPTIONS, a.sync_status)}
                        </select>
                    </div>
                    <div class="form-field"><label>播放数 (play_count)</label><input class="input" type="number" name="play_count" value="${esc(a.play_count || 0)}" ${dis} /></div>
                    <div class="form-field full"><label>封面 URL (cover_art_url)</label><input class="input" name="cover_art_url" value="${esc(a.cover_art_url)}" ${dis} /></div>
                    <div class="form-field full"><label>封面对象存储 Key</label><input class="input" name="cover_art_object_key" value="${esc(a.cover_art_object_key)}" ${dis} /></div>
                    ${isLocked ? '' : `
                    <div class="form-field full" style="flex-direction:row;align-items:center;justify-content:space-between;margin-top:4px;">
                        <label class="checkbox-inline"><input type="checkbox" name="skip_normalize" /> 跳过自动繁简与标点归一</label>
                        <button type="submit" class="btn btn-primary">保存专辑修改</button>
                    </div>`}
                </form>
            </section>
        `;
        const genrePicker = mountRelationPicker(body.querySelector('#adGenreSlot'), {
            name: 'genre',
            relation: 'genre',
            value: a.genre || '',
            allowCustom: true,
            disabled: isLocked,
        });
        state.tabPickers.push(genrePicker);
        if (isLocked) return;
        body.querySelector('#adInfoForm').onsubmit = async (e) => {
            e.preventDefault();
            const fd = new FormData(e.currentTarget);
            const payload = {};
            for (const [k, v] of fd.entries()) {
                if (k === 'skip_normalize') payload.skip_normalize = true;
                else if (k === 'total_discs' || k === 'sync_status' || k === 'play_count') payload[k] = Number(v || 0);
                else payload[k] = v;
            }
            await api.put(`/api/admin/albums/${albumId}`, payload);
            showToast('专辑信息已保存', 'ok');
            loadAlbum();
        };
    };

    const renderTracksTab = async (body) => {
        const isLocked = Number(state.album.sync_status) === 4;
        const res = await api.get('/api/admin/track-albums', { album_id: albumId, limit: 200, offset: 0 });
        const rows = res.items || [];
        const discs = {};
        rows.forEach((r) => {
            const dn = r.disc_number || 1;
            if (!discs[dn]) discs[dn] = [];
            discs[dn].push(r);
        });
        const discNums = Object.keys(discs).map(Number).sort((a, b) => a - b);

        body.innerHTML = `
            <section class="panel">
                <div class="panel-header">
                    <h3 class="panel-title">关联曲目与碟轨编排（共 ${rows.length} 首）</h3>
                    ${isLocked ? '<span class="chip accent">已锁定只读</span>' : `
                    <div class="page-actions">
                        <button class="btn" id="adLinkExistingBtn">+ 挂接已有曲目</button>
                        <button class="btn btn-primary" id="adCreateAndLinkBtn">+ 新建曲目并绑定</button>
                    </div>`}
                </div>
                ${discNums.length === 0 ? '<div class="empty-state">暂未关联任何曲目</div>' : discNums.map((dn) => `
                    <div class="disc-group">
                        <div class="disc-header">Disc ${dn}（${discs[dn].length} 首）</div>
                        <div class="table-wrap">
                            <table class="data-table">
                                <thead><tr><th style="width:60px;">轨号</th><th>曲目（点击进入工作台）</th><th>冗余曲名 (track_album.track)</th><th>艺术家</th><th>MB Recording ID</th>${isLocked ? '' : '<th style="width:150px;">操作</th>'}</tr></thead>
                                <tbody>
                                    ${discs[dn].map((r) => {
                                        const redundantTitle = r.track || '';
                                        const hasDiff = redundantTitle && r.track_title && redundantTitle !== r.track_title;
                                        return `
                                        <tr data-link-id="${r.id}" data-track-id="${r.track_id}">
                                            <td class="cell-mono">${r.track_number || 0}</td>
                                            <td><a class="entity-link" href="#/tracks/${r.track_id}">${esc(r.track_title || r.track)}</a> <a class="fk-link" href="#/tracks/${r.track_id}">#${r.track_id}</a></td>
                                            <td>${redundantTitle ? `${esc(redundantTitle)}${hasDiff ? ' <span class="chip warn" title="与主表曲名不一致">差异</span>' : ''}` : '<span class="form-hint">-</span>'}</td>
                                            <td>${esc(r.track_artist || '-')}</td>
                                            <td class="cell-mono">${esc(r.mb_recording_id || '-')}</td>
                                            ${isLocked ? '' : `<td>
                                                <div class="cell-actions">
                                                    <button class="btn btn-sm" data-act="edit">碟轨</button>
                                                    <button class="btn btn-sm btn-danger" data-act="unlink">解绑</button>
                                                </div>
                                            </td>`}
                                        </tr>
                                    `; }).join('')}
                                </tbody>
                            </table>
                        </div>
                    </div>
                `).join('')}
            </section>
        `;

        if (isLocked) return;

        body.querySelector('#adLinkExistingBtn').onclick = () => openEditDrawer({
            title: `将已有曲目挂接至专辑 #${albumId}`,
            initial: { album_id: albumId, disc_number: 1, track_number: rows.length + 1 },
            fields: [
                { name: 'album_id', label: 'album_id', type: 'relation', relation: 'album', readOnly: true },
                { name: 'track_id', label: 'track_id（必填）', type: 'relation', relation: 'track', onSelect: (item, { form }) => {
                    const trackEl = form.elements.namedItem('track');
                    if (item && trackEl && !trackEl.value.trim()) trackEl.value = item.track || '';
                }},
                { name: 'disc_number', label: '碟号', type: 'number' },
                { name: 'track_number', label: '轨号', type: 'number' },
                { name: 'track', label: '冗余曲名（可选）' },
                { name: 'mb_recording_id', label: 'MB Recording ID（可选）' },
            ],
            onSave: async (p) => {
                await api.post('/api/admin/track-albums', { ...p, album_id: albumId });
                showToast('曲目挂接成功', 'ok');
                renderTracksTab(body);
            },
        });

        body.querySelector('#adCreateAndLinkBtn').onclick = () => openEditDrawer({
            title: `新建曲目并绑定至专辑 #${albumId}`,
            initial: { artist: state.album.artist, album: state.album.name, album_subtitle: state.album.name_subtitle, genre: state.album.genre, disc_number: 1, track_number: rows.length + 1 },
            showSkipNormalize: true,
            fields: [
                { name: 'track', label: '曲名 (track)' },
                { name: 'artist', label: '艺术家 (artist)' },
                { name: 'album', label: '专辑 (album)' },
                { name: 'album_subtitle', label: '版本说明' },
                { name: 'genre', label: '流派', type: 'relation', relation: 'genre', allowCustom: true },
                { name: 'disc_number', label: '碟号', type: 'number' },
                { name: 'track_number', label: '轨号', type: 'number' },
                { name: 'duration', label: '时长（秒）', type: 'number' },
            ],
            onSave: async (p) => {
                const created = await api.post('/api/admin/tracks', p);
                await api.post('/api/admin/track-albums', {
                    album_id: albumId, track_id: created.id,
                    disc_number: p.disc_number || 1, track_number: p.track_number || 0, track: created.track,
                });
                showToast(`已新建曲目 #${created.id} 并绑定`, 'ok');
                renderTracksTab(body);
            },
        });

        body.onclick = async (e) => {
            const btn = e.target.closest('button[data-act]');
            if (!btn) return;
            const tr = btn.closest('tr[data-link-id]');
            const linkId = Number(tr?.dataset.linkId);
            const row = rows.find((x) => x.id === linkId);
            if (!row) return;
            if (btn.dataset.act === 'edit') {
                openEditDrawer({
                    title: `编辑曲目关联 #${row.id}`,
                    initial: row,
                    fields: [
                        { name: 'disc_number', label: '碟号', type: 'number' },
                        { name: 'track_number', label: '轨号', type: 'number' },
                        { name: 'track', label: '冗余曲名' },
                        { name: 'mb_recording_id', label: 'MB Recording ID', full: true },
                    ],
                    onSave: async (p) => {
                        await api.put(`/api/admin/track-albums/${row.id}`, p);
                        showToast('关联已更新', 'ok');
                        renderTracksTab(body);
                    },
                });
            } else if (btn.dataset.act === 'unlink') {
                await openUnlinkModal({
                    kind: 'track_album',
                    row,
                    album: state.album,
                    onConfirm: async () => {
                        await api.del(`/api/admin/track-albums/${row.id}`);
                        showToast('已解绑', 'ok');
                        renderTracksTab(body);
                    },
                });
            }
        };
    };

    const renderMBTab = async (body) => {
        const [candRes, linkRes] = await Promise.all([
            api.get(`/api/musicbrainz/candidates/${albumId}`),
            api.get('/api/admin/album-release-mbs', { keyword: state.album.name, limit: 100, offset: 0 }).catch(() => ({ items: [] })),
        ]);
        const rawCandidates = Array.isArray(candRes) ? candRes : (candRes.candidates || candRes.releases || []);
        const boundLinks = (linkRes.items || []).filter((x) => Number(x.album_id) === albumId);
        const boundMBIDSet = new Set(boundLinks.map((x) => x.mbid).filter(Boolean));
        const primaryBound = boundLinks.find((x) => x.confirmed) || boundLinks[0] || null;
        const syncStatus = Number(state.album.sync_status || 0);
        const isLocked = syncStatus === 4;

        // 把当前已绑定的候选置顶
        const candidates = [...rawCandidates].sort((a, b) => {
            const aBound = boundMBIDSet.has(a.mbid) ? 1 : 0;
            const bBound = boundMBIDSet.has(b.mbid) ? 1 : 0;
            return bBound - aBound;
        });

        const lifecycleSteps = [
            { code: 0, label: '0 默认' },
            { code: 1, label: '1 已搜索候选' },
            { code: 2, label: '2 已绑定 MBID' },
            { code: 3, label: '3 已精选维护' },
            { code: 4, label: '4 已锁定' },
        ];
        const policyText = isLocked
            ? '当前专辑已锁定（sync_status = 4）：禁止重新搜索、改绑 MBID、一键深度维护及应用维护修改；如需变更请先点击顶部「解锁维护」。'
            : syncStatus === 3
                ? '已完成精选维护（sync_status = 3）：可重新预审微调、查看发行版详情，确认无误后点击顶部「锁定专辑」。'
                : syncStatus === 2
                    ? '已绑定 MBID（sync_status = 2）：下一步请点击「预审 Diff」核对差异并应用精选维护，或执行「一键深度维护」。'
                    : syncStatus === 1
                        ? '已拉取候选（sync_status = 1）：请从下方候选发行版中选择最匹配的一项点击「绑定 MBID」。'
                        : '尚未搜索 MB（sync_status = 0）：请先点击「重新搜索 MB」获取发行版候选。';

        body.innerHTML = `
            <div class="mb-lifecycle">
                <div class="mb-steps">
                    ${lifecycleSteps.map((st, idx) => {
                        let cls = '';
                        if (isLocked && st.code === 4) cls = 'locked';
                        else if (syncStatus === st.code) cls = 'current';
                        else if (syncStatus > st.code) cls = 'done';
                        const arrow = idx < lifecycleSteps.length - 1 ? '<span class="mb-step-arrow">→</span>' : '';
                        return `<span class="mb-step ${cls}">${st.code < syncStatus || (isLocked && st.code === 4) ? '✓ ' : ''}${esc(st.label)}</span>${arrow}`;
                    }).join('')}
                </div>
                <div class="mb-policy-note">
                    ${esc(policyText)}
                    ${primaryBound ? `<div style="margin-top:4px;">当前已绑定发行版：<span class="code-inline">${esc(primaryBound.mbid)}</span> ${primaryBound.confirmed ? '<span class="chip ok">confirmed</span>' : '<span class="chip warn">待确认</span>'}</div>` : ''}
                </div>
            </div>

            <section class="panel">
                <div class="panel-header">
                    <h3 class="panel-title">MusicBrainz 候选发行版 (${candidates.length})</h3>
                    <div class="cell-actions">
                        <button class="btn" id="mbDeepBtn" ${(isLocked || !primaryBound) ? 'disabled title="需处于已绑定且未锁定状态"' : ''}>一键深度维护 (按当前绑定)</button>
                        <a class="btn" href="#/external-meta?tab=release_mb">打开 MB 缓存表 →</a>
                        <button class="btn btn-primary btn-sm" id="mbSearchBtn" ${isLocked ? 'disabled title="专辑已锁定，请先解锁"' : ''}>重新搜索 MB</button>
                    </div>
                </div>
                ${isLocked ? '' : `
                <div style="margin-bottom:12px;padding:10px;border-radius:8px;background:var(--bg-surface-2);border:1px solid var(--border);display:flex;gap:8px;flex-wrap:wrap;align-items:center;">
                    <input class="input" id="mbManualInput" style="flex:1;min-width:240px;" placeholder="粘贴 MBID 或 https://musicbrainz.org/release/..." autocomplete="off" />
                    <button class="btn btn-sm btn-primary" id="mbManualPreviewBtn">拉取并预审差异</button>
                </div>`}
                <div id="mbCandList" class="mb-cand-scroll" style="max-height:320px;">
                    ${candidates.length === 0 ? '<div class="empty-state">暂无缓存候选，可粘贴 MBID 直接预审，或点击「重新搜索 MB」</div>' : candidates.map((c) => {
                        const isBound = boundMBIDSet.has(c.mbid);
                        const isSelected = state.selectedMB?.mbid === c.mbid;
                        return `
                            <div class="cand-card ${isBound ? 'bound' : ''} ${isSelected ? 'active' : ''}" data-mb-id="${c.id}" data-mbid="${esc(c.mbid)}">
                                <div class="cand-title" style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;">
                                    <span>${esc(c.name || c.title || c.mbid)}</span>
                                    ${isBound ? '<span class="chip ok">✓ 当前已绑定</span>' : ''}
                                </div>
                                <div class="cand-meta"><span class="code-inline">${esc(c.mbid)}</span><span>缓存 #${c.id}</span></div>
                                <div class="cell-actions">
                                    <button class="btn btn-sm" data-mb-act="link" ${(isLocked || isBound) ? 'disabled' : ''}>${isBound ? '已绑定' : '绑定 MBID'}</button>
                                    <button class="btn btn-sm ${isBound ? 'btn-primary' : ''}" data-mb-act="preview">预审 Diff & 编辑</button>
                                    <button class="btn btn-sm" data-mb-act="detail">查看详情</button>
                                    <a class="btn btn-sm" href="https://musicbrainz.org/release/${encodeURIComponent(c.mbid)}" target="_blank" rel="noopener">↗ MB 原页</a>
                                </div>
                            </div>
                        `;
                    }).join('')}
                </div>
            </section>
            <div id="mbPreviewArea"><section class="panel"><div class="empty-state">点击上方候选版本的「预审 Diff & 编辑」，即可自定义专辑元数据、曲目差异选用、保存草稿或落库维护${primaryBound ? '（已绑定版本已置顶）' : ''}</div></section></div>
        `;

        const loadAndMountPreview = async (releaseMBID, mbid, forceRefresh = false) => {
            state.selectedMB = { id: releaseMBID, mbid };
            const previewArea = body.querySelector('#mbPreviewArea');
            previewArea.innerHTML = '<section class="panel"><div class="loading-state">正在计算差异并加载草稿...</div></section>';
            const preview = await api.get(`/api/albums/${albumId}/musicbrainz/preview`, {
                release_mb_id: releaseMBID,
                mbid,
                ...(forceRefresh ? { force_refresh: '1' } : {}),
            });
            state.preview = preview;
            mountMBPreviewEditor(previewArea, {
                preview,
                evidenceLabel: '本地当前曲名',
                pickAllEvLabel: '全选本地曲名',
                applyLabel: '确认应用精选维护',
                readOnly: isLocked,
                initialCoverURL: state.album?.cover_art_url || '',
                registerPicker: (p) => state.tabPickers.push(p),
                onForceRefresh: async () => {
                    await loadAndMountPreview(releaseMBID, mbid, true);
                    showToast('已丢弃旧草稿并重新计算 MB 差异', 'ok');
                },
                onSaveDraft: async (_payload, updatedPreview) => {
                    await api.post(`/api/albums/${albumId}/musicbrainz/draft`, updatedPreview);
                    state.preview = updatedPreview;
                    showToast('精选维护草稿已保存', 'ok');
                },
                onApply: async (payload) => {
                    if (isLocked) return;
                    await api.post(`/api/albums/${albumId}/musicbrainz/apply-maintenance`, payload);
                    showToast('已应用自定义精选维护', 'ok');
                    loadAlbum();
                },
            });
        };

        const manualInput = body.querySelector('#mbManualInput');
        body.querySelector('#mbManualPreviewBtn')?.addEventListener('click', async (e) => {
            if (isLocked) return;
            const mbid = extractMBID(manualInput?.value);
            if (!mbid) {
                showToast('请输入有效的 MusicBrainz Release URL 或 UUID', 'warn');
                manualInput?.focus();
                return;
            }
            await withButtonBusy(e.currentTarget, '预审中...', async () => {
                await loadAndMountPreview(0, mbid, false);
                showToast(`已拉取 ${mbid} 预审差异`, 'ok');
            });
        });
        manualInput?.addEventListener('keydown', (e) => {
            if (e.key === 'Enter') {
                e.preventDefault();
                body.querySelector('#mbManualPreviewBtn')?.click();
            }
        });

        body.querySelector('#mbSearchBtn').onclick = async (e) => {
            if (isLocked) return;
            const listEl = body.querySelector('#mbCandList');
            const prevListHTML = listEl ? listEl.innerHTML : '';
            await withButtonBusy(e.currentTarget, '搜索中...', async () => {
                if (listEl) listEl.innerHTML = '<div class="loading-state">正在向 MusicBrainz 重新搜索并缓存候选，请稍候...</div>';
                try {
                    await api.get(`/api/musicbrainz/search-releases/${albumId}`);
                    showToast('已重新搜索并缓存 MB 候选', 'ok');
                    loadAlbum();
                } catch (err) {
                    if (listEl) listEl.innerHTML = prevListHTML;
                    throw err;
                }
            });
        };
        body.querySelector('#mbDeepBtn').onclick = async (e) => {
            if (isLocked) return;
            await withButtonBusy(e.currentTarget, '维护中...', async () => {
                await api.post(`/api/musicbrainz/deep-maintenance/${albumId}`);
                showToast('专辑深度维护已完成', 'ok');
                loadAlbum();
            });
        };
        body.querySelector('#mbCandList').onclick = async (e) => {
            const btn = e.target.closest('[data-mb-act]');
            if (!btn || btn.disabled) return;
            const card = btn.closest('.cand-card');
            const releaseMBID = Number(card.dataset.mbId);
            const mbid = card.dataset.mbid;
            const act = btn.dataset.mbAct;

            if (act === 'link') {
                if (isLocked) return;
                await withButtonBusy(btn, '绑定中...', async () => {
                    await api.post('/api/musicbrainz/link-album', { album_id: albumId, release_mb_id: releaseMBID, mbid });
                    showToast(`已绑定 MBID: ${mbid}`, 'ok');
                    loadAlbum();
                });
            } else if (act === 'detail') {
                await withButtonBusy(btn, '读取中...', async () => {
                    const full = await api.get(`/api/admin/release-mbs/${releaseMBID}`);
                    openMBReleaseVisualDrawer(full, {
                        isBound: boundMBIDSet.has(mbid),
                        readOnly: isLocked,
                        onFetchDetail: async (cur) => api.post('/api/admin/release-mbs/lookup', {
                            release_mb_id: Number(cur?.id || releaseMBID || 0),
                            mbid: cur?.mbid || mbid,
                        }),
                        onLink: async (cur) => {
                            const targetID = Number(cur?.id || releaseMBID || 0);
                            const targetMBID = cur?.mbid || mbid;
                            await api.post('/api/musicbrainz/link-album', { album_id: albumId, release_mb_id: targetID, mbid: targetMBID });
                            showToast(`已绑定 MBID: ${targetMBID}`, 'ok');
                            loadAlbum();
                        },
                        onLinkAndPreview: async (cur) => {
                            const targetID = Number(cur?.id || releaseMBID || 0);
                            const targetMBID = cur?.mbid || mbid;
                            if (!boundMBIDSet.has(targetMBID)) {
                                await api.post('/api/musicbrainz/link-album', { album_id: albumId, release_mb_id: targetID, mbid: targetMBID });
                            }
                            await loadAndMountPreview(targetID, targetMBID, false);
                        },
                    });
                });
            } else if (act === 'preview') {
                await withButtonBusy(btn, '计算中...', async () => {
                    await loadAndMountPreview(releaseMBID, mbid, false);
                });
            }
        };
    };

    const renderNeoDBTab = async (body) => {
        const res = await api.get(`/api/albums/${albumId}/neodb`);
        const bound = res.bound && res.data;
        const isLocked = Number(state.album?.sync_status) === 4;
        body.innerHTML = `
            ${isLocked ? `<div class="alert-banner"><span>当前专辑已锁定 (4 · 已锁定)，自动 MB 绑定与深度维护操作已禁用；如需修改请先点击右上角「解锁维护」。</span></div>` : ''}
            <div class="split-grid">
                <section class="panel">
                    <div class="panel-header">
                        <h3 class="panel-title">当前已绑定 NeoDB 资料</h3>
                        ${bound ? `<div class="cell-actions">${res.data.neodb_url ? `<a class="btn btn-sm" href="${esc(res.data.neodb_url)}" target="_blank" rel="noopener">↗ NeoDB 原页</a>` : ''}<button class="btn btn-sm" id="ndRefreshBtn">刷新快照</button><button class="btn btn-sm btn-danger" id="ndUnbindBtn">解绑</button></div>` : ''}
                    </div>
                    ${bound ? `
                        <div class="form-grid" id="ndBoundInfo">
                            <div class="form-field full"><label>标题</label><div><strong>${esc(res.data.title)}</strong> · <span class="code-inline">${esc(res.data.neodb_uuid)}</span></div></div>
                            <div class="form-field"><label>厂牌</label><div>${esc(res.data.company || '-')}</div></div>
                            <div class="form-field"><label>评分</label><div>${res.data.rating ? `${res.data.rating} (${res.data.rating_count} 人)` : '-'}</div></div>
                            <div class="form-field full"><label>简介</label><div style="font-size:12.5px;color:var(--text-muted);line-height:1.55;">${esc(res.data.description || '暂无简介')}</div></div>
                            <div class="form-field full" style="flex-direction:row;gap:8px;">
                                <button class="btn btn-sm" id="ndEditBtn">编辑本地字段</button>
                                <button class="btn btn-sm" id="ndCtxBtn">查看社区评价上下文</button>
                            </div>
                        </div>
                        <div id="ndCtxOutput" style="margin-top:12px;"></div>
                    ` : '<div class="empty-state">尚未绑定 NeoDB 条目，请在右侧搜索并绑定</div>'}
                </section>
                <section class="panel">
                    <div class="panel-header"><h3 class="panel-title">搜索与绑定 NeoDB 候选</h3></div>
                    <div style="display:flex;gap:8px;margin-bottom:10px;">
                        <input class="input" id="ndQuery" value="${esc(`${state.album.artist} ${state.album.name}`)}" style="flex:1;" />
                        <button class="btn btn-primary" id="ndSearchBtn">搜索</button>
                    </div>
                    <div id="ndCandList"><div class="empty-state">点击「搜索」检索 NeoDB 候选</div></div>
                </section>
            </div>
        `;

        if (bound) {
            body.querySelector('#ndRefreshBtn').onclick = async (e) => {
                await withButtonBusy(e.currentTarget, '刷新中...', async () => {
                    await api.post(`/api/albums/${albumId}/neodb/refresh`);
                    showToast('NeoDB 快照已刷新', 'ok');
                    renderNeoDBTab(body);
                });
            };
            body.querySelector('#ndUnbindBtn').onclick = async () => {
                await openUnlinkModal({
                    kind: 'album_neodb',
                    row: res.data,
                    album: state.album,
                    onConfirm: async () => {
                        await api.del(`/api/albums/${albumId}/neodb`);
                        showToast('已解绑', 'ok');
                        renderNeoDBTab(body);
                    },
                });
            };
            body.querySelector('#ndEditBtn').onclick = () => openEditDrawer({
                title: `编辑 NeoDB 快照 #${res.data.id}`, initial: res.data, wide: true,
                fields: [
                    { name: 'title', label: 'title' }, { name: 'company', label: '厂牌' },
                    { name: 'release_date', label: 'release_date' }, { name: 'confirmed', label: '已确认', type: 'checkbox' },
                    { name: 'description', label: '中文简介', type: 'textarea', rows: 7, full: true },
                ],
                onSave: async (p) => {
                    await api.put(`/api/admin/album-neodbs/${res.data.id}`, p);
                    showToast('已更新本地 NeoDB 字段', 'ok');
                    renderNeoDBTab(body);
                },
            });
            body.querySelector('#ndCtxBtn').onclick = async (e) => {
                await withButtonBusy(e.currentTarget, '读取中...', async () => {
                    const ctxPrev = await api.get(`/api/albums/${albumId}/neodb/context-preview`);
                    const out = body.querySelector('#ndCtxOutput');
                    const comments = Array.isArray(ctxPrev.comments) ? ctxPrev.comments : [];
                    const reviews = Array.isArray(ctxPrev.reviews) ? ctxPrev.reviews : [];
                    const filteredSelf = Number(ctxPrev.filtered_self_count || 0);
                    const renderPost = (p, isReview = false) => `
                        <div class="cand-card" style="gap:6px;margin-bottom:8px;">
                            <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap;">
                                <div style="display:flex;align-items:center;gap:6px;flex-wrap:wrap;">
                                    <strong>${esc(p.author || '匿名')}</strong>
                                    ${p.author_acct ? `<span class="form-hint">${esc(p.author_acct)}</span>` : ''}
                                    ${p.has_rating ? `<span class="chip accent">★ ${esc(p.rating)}</span>` : ''}
                                    <span class="chip ${isReview ? 'info' : ''}">${isReview ? '长评' : '短评'}</span>
                                </div>
                                <span class="form-hint">${fmtTime(p.created_at)}</span>
                            </div>
                            <div style="font-size:12.5px;line-height:1.6;color:var(--text-main);white-space:pre-wrap;word-break:break-word;">${esc(p.content || '')}</div>
                            <div class="form-hint" style="display:flex;gap:12px;">
                                <span>赞 ${p.favourites_count || 0}</span>
                                <span>转 ${p.reblogs_count || 0}</span>
                                <span>评 ${p.replies_count || 0}</span>
                            </div>
                        </div>
                    `;
                    out.innerHTML = `
                        <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;margin-bottom:10px;">
                            <span class="chip info">短评 ${comments.length} 条</span>
                            <span class="chip info">长评 ${reviews.length} 条</span>
                            ${filteredSelf > 0 ? `<span class="chip warn">已过滤自引用 ${filteredSelf} 条</span>` : ''}
                        </div>
                        ${comments.length === 0 && reviews.length === 0
                            ? '<div class="empty-state">暂无可用的 NeoDB 社区短评或长评</div>'
                            : `
                                ${reviews.length ? `<div style="margin-bottom:12px;"><div class="disc-header">长评 (Reviews)</div>${reviews.map((p) => renderPost(p, true)).join('')}</div>` : ''}
                                ${comments.length ? `<div style="margin-bottom:12px;"><div class="disc-header">短评 (Comments)</div>${comments.map((p) => renderPost(p, false)).join('')}</div>` : ''}
                            `}
                        <details style="margin-top:8px;">
                            <summary class="form-hint" style="cursor:pointer;">查看原始 JSON（排障用）</summary>
                            <pre class="diff-preview" style="margin-top:6px;">${esc(JSON.stringify(ctxPrev, null, 2))}</pre>
                        </details>
                    `;
                });
            };
        }

        body.querySelector('#ndSearchBtn').onclick = async (e) => {
            const q = body.querySelector('#ndQuery').value.trim();
            const list = body.querySelector('#ndCandList');
            await withButtonBusy(e.currentTarget, '搜索中...', async () => {
                list.innerHTML = '<div class="loading-state">正在向 NeoDB 检索候选条目，请稍候...</div>';
                try {
                    const candRes = await api.get(`/api/albums/${albumId}/neodb/candidates`, { q });
                    const cands = candRes.candidates || [];
                    if (!cands.length) {
                        list.innerHTML = '<div class="empty-state">无匹配候选</div>';
                        showToast('NeoDB 未找到匹配候选', 'warn');
                        return;
                    }
                    showToast(`NeoDB 已返回 ${cands.length} 个候选`, 'ok');
                    list.innerHTML = cands.map((c) => {
                        const uuid = c.uuid || c.neodb_uuid || '';
                        const targetURL = c.neodb_url || (uuid ? `https://neodb.social/album/${encodeURIComponent(uuid)}` : '');
                        const coverURL = c.cover_image_url ? mediaURL(c.cover_image_url) : '';
                        const brief = String(c.brief || '').trim();
                        const shortBrief = brief.length > 140 ? `${brief.slice(0, 140)}…` : brief;
                        const score = Number(c.score || 0);
                        const scoreCls = score >= 85 ? 'ok' : (score >= 60 ? 'warn' : '');
                        const reasons = Array.isArray(c.match_reasons) ? c.match_reasons.filter(Boolean) : [];
                        return `
                        <div class="cand-card">
                            <div style="display:flex;gap:12px;align-items:flex-start;">
                                ${coverURL
                                    ? `<img src="${esc(coverURL)}" alt="${esc(c.title || c.display_title || '')}" style="width:58px;height:58px;border-radius:6px;object-fit:cover;border:1px solid var(--border);flex-shrink:0;background:var(--bg-input);" onerror="this.style.display='none'" />`
                                    : `<div style="width:58px;height:58px;border-radius:6px;border:1px solid var(--border);display:flex;align-items:center;justify-content:center;color:var(--text-dim);font-size:12px;flex-shrink:0;background:var(--bg-input);">ND</div>`}
                                <div style="min-width:0;flex:1;display:flex;flex-direction:column;gap:4px;">
                                    <div class="cand-title" style="display:flex;align-items:center;gap:6px;flex-wrap:wrap;">
                                        <span>${esc(c.title || c.display_title || uuid)}</span>
                                        ${score > 0 ? `<span class="chip ${scoreCls}">匹配分 ${score.toFixed(0)}</span>` : ''}
                                        ${c.rating ? `<span class="chip accent">评分 ${esc(c.rating)}${c.rating_count ? ` (${c.rating_count}人)` : ''}</span>` : ''}
                                    </div>
                                    <div class="cand-meta"><span class="code-inline">${esc(uuid)}</span></div>
                                    ${shortBrief ? `<div style="font-size:12px;color:var(--text-muted);line-height:1.45;">${esc(shortBrief)}</div>` : ''}
                                    ${reasons.length ? `<div style="display:flex;gap:4px;flex-wrap:wrap;">${reasons.map((r) => `<span class="chip info">${esc(r)}</span>`).join('')}</div>` : ''}
                                    <div class="cell-actions" style="margin-top:4px;">
                                        <button class="btn btn-sm btn-primary" data-bind-uuid="${esc(uuid)}">确认绑定</button>
                                        ${targetURL ? `<a class="btn btn-sm" href="${esc(targetURL)}" target="_blank" rel="noopener">↗ NeoDB 原页</a>` : ''}
                                    </div>
                                </div>
                            </div>
                        </div>
                        `;
                    }).join('');
                    list.onclick = async (ev) => {
                        const bindBtn = ev.target.closest('[data-bind-uuid]');
                        if (!bindBtn) return;
                        const uuid = bindBtn.dataset.bindUuid;
                        await withButtonBusy(bindBtn, '绑定中...', async () => {
                            await api.post(`/api/albums/${albumId}/neodb/bind`, { neodb_uuid: uuid });
                            showToast('NeoDB 绑定成功', 'ok');
                            renderNeoDBTab(body);
                        });
                    };
                } catch (err) {
                    list.innerHTML = '<div class="empty-state">NeoDB 搜索失败，请重试</div>';
                    throw err;
                }
            });
        };
    };

    const renderInsightTab = async (body) => {
        const res = await api.get('/api/album-insight', { albumID: albumId });
        const insights = res.insights || [];
        body.innerHTML = `
            <section class="panel">
                <div class="panel-header">
                    <h3 class="panel-title">专辑音眸版本 (${insights.length})</h3>
                    <button class="btn btn-primary btn-sm" id="adNewInsightBtn">+ 发起新音眸任务</button>
                </div>
                ${insights.length === 0 ? '<div class="empty-state">暂无专辑音眸解析</div>' : insights.map((ins) => `
                    <div class="cand-card" data-ins-id="${ins.id}">
                        <div class="cand-title">#${ins.id} · ${esc(ins.llm_provider || 'AI')} ${ins.is_disabled ? '<span class="chip danger">已禁用</span>' : '<span class="chip ok">启用中</span>'}</div>
                        <div style="font-size:12.5px;color:var(--text-muted);">${esc((ins.analysis_summary || '').slice(0, 180))}...</div>
                        <div class="cell-actions">
                            <button class="btn btn-sm btn-primary" data-ins-act="view">阅读与审核</button>
                            <button class="btn btn-sm" data-ins-act="edit">在线修订</button>
                            <button class="btn btn-sm" data-ins-act="toggle">切换启停</button>
                            <button class="btn btn-sm btn-danger" data-ins-act="delete">删除</button>
                        </div>
                    </div>
                `).join('')}
            </section>
        `;
        body.querySelector('#adNewInsightBtn').onclick = () => {
            openInsightLauncher({
                targetType: 'album',
                albumId,
                artist: state.album.artist,
                album: state.album.name,
            });
        };
        body.onclick = async (e) => {
            const btn = e.target.closest('[data-ins-act]');
            if (!btn) return;
            const id = Number(btn.closest('[data-ins-id]').dataset.insId);
            const act = btn.dataset.insAct;
            if (act === 'view') {
                openInsightViewer({ id, targetType: 'album', onChanged: () => renderInsightTab(body) });
            } else if (act === 'edit') {
                const full = await api.get(`/api/insights/${id}`, { analysis_target_type: 'album' });
                openEditDrawer({
                    title: `修订专辑音眸 #${id}`, initial: full, wide: true,
                    fields: [
                        { name: 'analysis_summary', label: '核心总结', type: 'textarea', rows: 6, full: true },
                        { name: 'background_info', label: '背景信息', type: 'textarea', rows: 5, full: true },
                        { name: 'era_context', label: '时代语境', type: 'textarea', rows: 4, full: true },
                        { name: 'analysis_by_section', label: '分段解析', type: 'textarea', rows: 6, full: true },
                        { name: 'is_disabled', label: '已禁用', type: 'checkbox' },
                    ],
                    onSave: async (p) => {
                        await api.put(`/api/admin/insights/${id}?analysis_target_type=album`, p);
                        showToast('专辑音眸已更新', 'ok');
                        renderInsightTab(body);
                    },
                });
            } else if (act === 'toggle') {
                await api.post(`/api/insights/${id}/toggle-status?analysis_target_type=album`);
                renderInsightTab(body);
            } else if (act === 'delete') {
                const ok = await confirmAction({ title: '删除音眸', message: `确认删除专辑音眸 #${id}？`, confirmText: '删除', danger: true });
                if (!ok) return;
                await api.del(`/api/insights/${id}`, { analysis_target_type: 'album' });
                renderInsightTab(body);
            }
        };
    };

    const renderPlaysTab = async (body) => {
        const res = await api.get('/api/admin/play-records', { album_id: albumId, limit: 100, offset: 0 });
        const rows = res.items || [];
        const total = res.total || 0;
        const drift = Number(state.album.play_count || 0) !== Number(total);
        body.innerHTML = `
            ${drift ? `<div class="alert-banner"><span>播放数偏差提示：album.play_count = <strong>${state.album.play_count}</strong>，但物理关联流水共 <strong>${total}</strong> 条。</span><a class="btn btn-sm" href="#/governance">前往对账 →</a></div>` : ''}
            <section class="panel">
                <div class="panel-header"><h3 class="panel-title">所属播放流水（共 ${total} 条）</h3><a class="btn btn-sm" href="#/play-records?album_id=${albumId}">在流水表打开 →</a></div>
                <div class="table-wrap">
                    <table class="data-table">
                        <thead><tr><th>ID</th><th>播放时间</th><th>曲目</th><th>来源</th><th>状态</th></tr></thead>
                        <tbody>
                            ${rows.length === 0 ? '<tr><td colspan="5" class="empty-state">暂无播放流水</td></tr>' : rows.map((r) => `
                                <tr>
                                    <td class="cell-mono"><a class="fk-link" href="#/play-records?id=${r.id}">#${r.id}</a></td>
                                    <td class="cell-time">${fmtTime(r.play_time)}</td>
                                    <td>${r.resolved_track_id > 0 ? `<a class="entity-link" href="#/tracks/${r.resolved_track_id}">${esc(r.track)}</a>` : esc(r.track)}</td>
                                    <td>${esc(r.source)}</td>
                                    <td>${r.scrobbled ? '<span class="chip ok">已上报</span>' : '<span class="chip warn">未上报</span>'}</td>
                                </tr>
                            `).join('')}
                        </tbody>
                    </table>
                </div>
            </section>
        `;
    };

    ctx.setPageRefresh(loadAlbum);
    await loadAlbum();
}

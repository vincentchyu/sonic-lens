import {api} from '../core/api.js';
import {navigate} from '../core/router.js';
import {resolveNextAlbumId} from '../core/album_nav.js';
import {artistLinkHTML} from '../core/artist_nav.js';
import {albumSyncStatusMeta, esc, fmtTime, mediaURL, releaseTypeMeta} from '../core/format.js';
import {downloadInsightMarkdown} from '../core/insight_editorial.js';
import {openNeoDBReviewDrawer} from '../components/neodb_review_drawer.js';
import {openEditDrawer} from '../components/edit_drawer.js';
import {openMBReleaseVisualDrawer} from '../components/mb_release_drawer.js';
import {mountMBPreviewEditor} from '../components/mb_preview_editor.js';
import {mountMBCandidatePicker} from '../components/mb_candidate_picker.js';
import {openInsightLauncher} from '../components/insight_launcher.js';
import {openInsightViewer, renderInsightVersionHeader} from '../components/insight_viewer.js';
import {openMergeModal} from '../components/merge_modal.js';
import {confirmAction} from '../components/confirm_modal.js';
import {openUnlinkModal} from '../components/unlink_modal.js';
import {showToast} from '../components/toast.js';
import {withButtonBusy} from '../core/ui.js';
import {mountRelationPicker} from '../components/relation_picker.js';
import {mountArtistPicker} from '../components/artist_picker.js';
import {
    ALBUM_MB_STATUS_OPTIONS,
    ALBUM_PACKAGING_OPTIONS,
    ALBUM_SYNC_STATUS_OPTIONS,
    RELEASE_TYPE_OPTIONS,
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

// 外部资源链接的平台语义色与显示名；按域名后缀精确匹配，未命中时回退为通用灰色 chip。
const EXT_RESOURCE_META = [
    { suffix: 'music.douban.com', meta: { label: '豆瓣音乐', color: '#42bd56', bg: 'rgba(66, 189, 86, 0.12)' } },
    { suffix: 'musicbrainz.org', meta: { label: 'MusicBrainz', color: '#4477bb', bg: 'rgba(68, 119, 187, 0.12)' } },
    { suffix: 'music.apple.com', meta: { label: 'Apple Music', color: '#fa2d48', bg: 'rgba(250, 45, 72, 0.12)' } },
    { suffix: 'bandcamp.com', meta: { label: 'Bandcamp', color: '#629aa9', bg: 'rgba(98, 154, 169, 0.12)' } },
    { suffix: 'open.spotify.com', meta: { label: 'Spotify', color: '#1db954', bg: 'rgba(29, 185, 84, 0.12)' } },
    { suffix: 'discogs.com', meta: { label: 'Discogs', color: '#e8b339', bg: 'rgba(232, 179, 57, 0.14)' } },
    { suffix: 'eggplant.club', meta: { label: 'Eggplant', color: '#8b5cf6', bg: 'rgba(139, 92, 246, 0.12)' } },
    { suffix: 'neodb.social', meta: { label: 'NeoDB', color: '#e0a64b', bg: 'rgba(224, 166, 75, 0.14)' } },
];

function externalResourceMeta(url) {
    try {
        const host = new URL(url).hostname.toLowerCase();
        for (const { suffix, meta } of EXT_RESOURCE_META) {
            // 后缀精确匹配（主机名等于该域名或以 "." + 域名结尾），避免 includes 子串误判。
            if (host === suffix || host.endsWith('.' + suffix)) return meta;
        }
        return { label: host, color: 'var(--text-muted)', bg: 'var(--bg-hover)' };
    } catch {
        return { label: '链接', color: 'var(--text-muted)', bg: 'var(--bg-hover)' };
    }
}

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
        pickerState: {},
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

        // 依据列表顺序快照计算「下一张专辑」按钮状态：
        // null=无快照或当前专辑不在快照中（禁用并提示从列表进入）；undefined=已是最后一张（置灰）。
        const nextId = resolveNextAlbumId(a.id);
        let nextAlbumBtnHTML;
        if (nextId === null) {
            nextAlbumBtnHTML = `<button class="btn" id="adNextAlbumBtn" disabled title="从专辑列表进入可顺序切换">下一张专辑 →</button>`;
        } else if (nextId === undefined) {
            nextAlbumBtnHTML = `<button class="btn" id="adNextAlbumBtn" disabled title="已是当前列表最后一张">下一张专辑 →</button>`;
        } else {
            nextAlbumBtnHTML = `<button class="btn" id="adNextAlbumBtn" data-next-id="${nextId}" title="跳到列表中的下一张专辑并停留在 NeoDB 标签">下一张专辑 →</button>`;
        }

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
                            ${artistLinkHTML(a.artist, 0, { cls: '' })}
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
                    ${nextAlbumBtnHTML}
                    <button class="btn" id="adLockBtn">${isLocked ? '解锁维护' : '锁定专辑'}</button>
                    ${isLocked ? '' : '<button class="btn" id="adMergeBtn">安全合并</button>'}
                </div>
            </div>

            ${isLocked ? `<div class="alert-banner"><span>当前专辑已锁定 (4 · 已锁定)：基础信息、曲目编排、安全合并、MusicBrainz 自动维护与 NeoDB 绑定维护均已只读冻结（「标记已听」作为播放事实记录仍可用）；如需修改请先点击右上角「解锁维护」。</span></div>` : ''}

            <div class="segmented-tabs" id="adTabs">
                ${TABS.map((t) => `<button class="seg-btn ${state.tab === t.key ? 'active' : ''}" data-tab="${t.key}">${esc(t.label)}</button>`).join('')}
            </div>

            <div id="adTabBody"><div class="loading-state">加载中...</div></div>
        `;

        root.querySelector('#adBackBtn').onclick = () => navigate('/albums');
        const nextAlbumBtn = root.querySelector('#adNextAlbumBtn');
        if (nextAlbumBtn && !nextAlbumBtn.disabled) {
            nextAlbumBtn.onclick = () => {
                const nextId = Number(nextAlbumBtn.dataset.nextId);
                if (nextId) navigate(`/albums/${nextId}`, { tab: 'neodb' });
            };
        }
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
                    <div class="form-field"><label>艺术家 (artist)</label><div class="picker-slot" id="adArtistSlot"></div></div>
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
            <section class="panel" id="adAliasSection" style="margin-top:16px;">
                <div class="panel-header" style="display:flex;align-items:center;justify-content:space-between;gap:12px;">
                    <div>
                        <h3 class="panel-title">专辑别名（本地化译名映射）</h3>
                        <div class="form-hint">用于弹性消化 Apple Music 等播放器按地区翻译的专辑标题，命中后自动归并到当前专辑 #${a.id}。</div>
                    </div>
                </div>
                <form id="adAddAliasForm" style="display:flex;gap:8px;align-items:center;margin:12px 0;">
                    <input class="input" name="alias_title" placeholder="输入原始译名，如：他的歷史:昨日、今日、明日 第一輯 (套裝)" style="flex:1;" />
                    <button type="submit" class="btn btn-primary btn-sm">添加别名并生效</button>
                </form>
                <div id="adAliasList"><div class="loading-state">加载中...</div></div>
            </section>
        `;
        const renderAliases = async () => {
            const listEl = body.querySelector('#adAliasList');
            if (!listEl) return;
            try {
                const res = await api.get(`/api/admin/albums/${albumId}/aliases`);
                const items = res.items || [];
                if (!items.length) {
                    listEl.innerHTML = '<div class="empty-state" style="padding:12px 0;">暂无专辑别名规则</div>';
                    return;
                }
                listEl.innerHTML = `
                    <div class="table-wrap">
                        <table class="data-table">
                            <thead>
                                <tr>
                                    <th>别名标题</th>
                                    <th>归一化键</th>
                                    <th>来源</th>
                                    <th>状态</th>
                                    <th>操作</th>
                                </tr>
                            </thead>
                            <tbody>
                                ${items.map((it) => {
                    const confirmed = it.status === 'confirmed';
                    return `
                                    <tr data-alias-id="${it.id}">
                                        <td>${esc(it.alias_title)}</td>
                                        <td class="cell-mono">${esc(it.normalized_alias_title)}</td>
                                        <td><span class="chip">${esc(it.source || 'manual')}</span></td>
                                        <td><span class="chip ${confirmed ? 'ok' : 'muted'}">${confirmed ? '生效中' : esc(it.status)}</span></td>
                                        <td>
                                            <div class="cell-actions">
                                                <button class="btn btn-sm" data-act="toggle-alias" data-next="${confirmed ? 'ignored' : 'confirmed'}">
                                                    ${confirmed ? '停用' : '启用'}
                                                </button>
                                                <button class="btn btn-sm btn-danger" data-act="delete-alias">删除</button>
                                            </div>
                                        </td>
                                    </tr>`;
                }).join('')}
                            </tbody>
                        </table>
                    </div>
                `;
                listEl.querySelectorAll('button[data-act="toggle-alias"]').forEach((btn) => {
                    btn.onclick = async () => {
                        const row = btn.closest('tr[data-alias-id]');
                        const id = Number(row?.dataset.aliasId);
                        const next = btn.dataset.next;
                        if (!id) return;
                        await withButtonBusy(btn, '处理中...', async () => {
                            await api.put(`/api/admin/album-aliases/${id}/status`, {status: next});
                            showToast(next === 'confirmed' ? '别名已启用并刷新缓存' : '别名已停用并刷新缓存', 'ok');
                            await renderAliases();
                        });
                    };
                });
                listEl.querySelectorAll('button[data-act="delete-alias"]').forEach((btn) => {
                    btn.onclick = async () => {
                        const row = btn.closest('tr[data-alias-id]');
                        const id = Number(row?.dataset.aliasId);
                        if (!id) return;
                        const ok = await confirmAction({
                            title: '删除专辑别名',
                            message: `确定删除该别名规则 #${id}？删除后立即刷新缓存。`,
                            confirmText: '删除',
                            danger: true,
                        });
                        if (!ok) return;
                        await withButtonBusy(btn, '删除中...', async () => {
                            await api.del(`/api/admin/album-aliases/${id}`);
                            showToast('专辑别名已删除并刷新缓存', 'ok');
                            await renderAliases();
                        });
                    };
                });
            } catch (err) {
                listEl.innerHTML = `<div class="empty-state" style="padding:12px 0;">加载别名失败：${esc(err?.message || err)}</div>`;
            }
        };
        body.querySelector('#adAddAliasForm').onsubmit = async (e) => {
            e.preventDefault();
            const input = e.currentTarget.elements.namedItem('alias_title');
            const aliasTitle = (input?.value || '').trim();
            if (!aliasTitle) {
                showToast('请输入别名标题', 'warn');
                return;
            }
            const btn = e.currentTarget.querySelector('button[type="submit"]');
            await withButtonBusy(btn, '保存中...', async () => {
                await api.post(`/api/admin/albums/${albumId}/aliases`, {alias_title: aliasTitle, status: 'confirmed'});
                if (input) input.value = '';
                showToast('专辑别名已添加并即时生效', 'ok');
                await renderAliases();
            });
        };
        void renderAliases();
        const artistPicker = mountArtistPicker(body.querySelector('#adArtistSlot'), {
            name: 'artist', value: a.artist || '', readOnly: isLocked,
        });
        const genrePicker = mountRelationPicker(body.querySelector('#adGenreSlot'), {
            name: 'genre',
            relation: 'genre',
            value: a.genre || '',
            allowCustom: true,
            disabled: isLocked,
        });
        state.tabPickers.push(artistPicker, genrePicker);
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
        const syncStatus = Number(state.album.sync_status);
        const isLocked = syncStatus === 4;
        const canReorder = syncStatus < 3;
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
                        ${canReorder ? '<button class="btn btn-primary" id="adSaveOrderBtn" disabled>保存顺序</button>' : ''}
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
                                <tbody data-disc-number="${dn}">
                                    ${discs[dn].map((r) => {
                                        const redundantTitle = r.track || '';
                                        const hasDiff = redundantTitle && r.track_title && redundantTitle !== r.track_title;
            const insightCount = Number(r.insight_count || 0);
            const insightDot = r.has_insight
                ? `<span class="insight-dot" title="已有 ${insightCount || 1} 个可用音眸版本" aria-label="已有音眸"></span>`
                : '';
                                        return `
                                        <tr data-link-id="${r.id}" data-track-id="${r.track_id}" ${canReorder && !isLocked ? 'draggable="true" style="cursor:grab;"' : ''}>
                                            <td class="cell-mono"><span>${r.track_number || 0}</span>${canReorder && !isLocked ? ' <span class="form-hint" aria-hidden="true" title="拖动调整顺序">↕</span>' : ''}</td>
                                            <td><a class="entity-link" href="#/tracks/${r.track_id}">${esc(r.track_title || r.track)}</a>${insightDot} <a class="fk-link" href="#/tracks/${r.track_id}">#${r.track_id}</a></td>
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

        const saveOrderBtn = body.querySelector('#adSaveOrderBtn');
        if (canReorder && saveOrderBtn) {
            let draggedRow = null;
            body.querySelectorAll('tbody[data-disc-number]').forEach((tbody) => {
                tbody.addEventListener('dragstart', (event) => {
                    draggedRow = event.target.closest('tr[data-link-id]');
                    if (!draggedRow) return;
                    event.dataTransfer.effectAllowed = 'move';
                    event.dataTransfer.setData('text/plain', draggedRow.dataset.linkId);
                    draggedRow.style.opacity = '0.45';
                });
                tbody.addEventListener('dragend', () => {
                    if (draggedRow) {
                        draggedRow.style.opacity = '';
                        draggedRow.style.cursor = 'grab';
                    }
                    draggedRow = null;
                });
                tbody.addEventListener('dragover', (event) => {
                    event.preventDefault();
                    const target = event.target.closest('tr[data-link-id]');
                    if (!draggedRow || !target || draggedRow === target || draggedRow.parentElement !== tbody) return;
                    const rect = target.getBoundingClientRect();
                    tbody.insertBefore(draggedRow, event.clientY < rect.top + rect.height / 2 ? target : target.nextSibling);
                    saveOrderBtn.disabled = false;
                });
            });
            saveOrderBtn.onclick = async () => {
                const orders = [...body.querySelectorAll('tbody[data-disc-number]')].flatMap((tbody) =>
                    [...tbody.querySelectorAll('tr[data-link-id]')].map((row, index) => ({
                        id: Number(row.dataset.linkId),
                        disc_number: Number(tbody.dataset.discNumber),
                        track_number: index + 1,
                    })),
                );
                await withButtonBusy(saveOrderBtn, '保存中...', async () => {
                    await api.post('/api/admin/track-albums/order', {album_id: albumId, orders});
                    showToast('曲目顺序已保存', 'ok');
                    await renderTracksTab(body);
                });
            };
        }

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
                {name: 'artist', label: '艺术家 (artist)', type: 'artist'},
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
                <div id="mbCandPickerHost"></div>
            </section>
            <div id="mbPreviewArea"><section class="panel"><div class="empty-state">点击上方候选版本的「预审」，即可自定义专辑元数据、曲目差异选用、保存草稿或落库维护${primaryBound ? '（已绑定版本已置顶）' : ''}</div></section></div>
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

        const runLegacySearch = async (btn) => {
            if (isLocked) return;
            await withButtonBusy(btn, '搜索中...', async () => {
                await api.get(`/api/musicbrainz/search-releases/${albumId}`);
                showToast('已重新搜索并缓存 MB 候选', 'ok');
                loadAlbum();
            });
        };

        body.querySelector('#mbSearchBtn').onclick = (e) => runLegacySearch(e.currentTarget);
        body.querySelector('#mbDeepBtn').onclick = async (e) => {
            if (isLocked) return;
            await withButtonBusy(e.currentTarget, '维护中...', async () => {
                await api.post(`/api/musicbrainz/deep-maintenance/${albumId}`);
                showToast('专辑深度维护已完成', 'ok');
                loadAlbum();
            });
        };

        mountMBCandidatePicker(body.querySelector('#mbCandPickerHost'), {
            artist: state.album?.artist || '',
            album: state.album?.name || '',
            initialCandidates: candidates,
            boundMBIDs: Array.from(boundMBIDSet),
            selectedMBID: state.selectedMB?.mbid || '',
            preferDigital: true,
            expectedTrackCount: (state.detail?.tracks || []).length,
            readOnly: isLocked,
            showLinkButton: true,
            showManualLink: false,
            persistedState: state.pickerState,
            onManualPreview: async (mbid, btn) => {
                await withButtonBusy(btn, '预审中...', async () => {
                    await loadAndMountPreview(0, mbid, false);
                    showToast(`已拉取 ${mbid} 预审差异`, 'ok');
                });
            },
            onLegacySearch: runLegacySearch,
            onLink: async (row, btn) => {
                if (isLocked) return;
                await withButtonBusy(btn, '绑定中...', async () => {
                    await api.post('/api/musicbrainz/link-album', { album_id: albumId, release_mb_id: row.id || 0, mbid: row.mbid });
                    showToast(`已绑定 MBID: ${row.mbid}`, 'ok');
                    loadAlbum();
                });
            },
            onPreview: async (row, btn) => {
                await withButtonBusy(btn, '计算中...', async () => {
                    await loadAndMountPreview(row.id || 0, row.mbid, false);
                });
            },
            onDetail: async (row, btn) => {
                await withButtonBusy(btn, '读取中...', async () => {
                    const target = row.id > 0
                        ? await api.get(`/api/admin/release-mbs/${row.id}`)
                        : (row.raw || row);
                    openMBReleaseVisualDrawer(target, {
                        isBound: boundMBIDSet.has(row.mbid),
                        readOnly: isLocked,
                        onLoadCached: async (cur) => {
                            const cached = await api.post('/api/admin/release-mbs/lookup', {
                                release_mb_id: Number(cur?.id || row.id || 0),
                                mbid: cur?.mbid || row.mbid,
                                cache_only: true,
                            });
                            return (cached && cached.json_data) ? cached : null;
                        },
                        onFetchDetail: async (cur, forceRefresh = false) => api.post('/api/admin/release-mbs/lookup', {
                            release_mb_id: Number(cur?.id || row.id || 0),
                            mbid: cur?.mbid || row.mbid,
                            force_refresh: forceRefresh,
                        }),
                        onLink: async (cur) => {
                            const targetID = Number(cur?.id || row.id || 0);
                            const targetMBID = cur?.mbid || row.mbid;
                            await api.post('/api/musicbrainz/link-album', { album_id: albumId, release_mb_id: targetID, mbid: targetMBID });
                            showToast(`已绑定 MBID: ${targetMBID}`, 'ok');
                            loadAlbum();
                        },
                        onLinkAndPreview: async (cur) => {
                            const targetID = Number(cur?.id || row.id || 0);
                            const targetMBID = cur?.mbid || row.mbid;
                            if (!boundMBIDSet.has(targetMBID)) {
                                await api.post('/api/musicbrainz/link-album', { album_id: albumId, release_mb_id: targetID, mbid: targetMBID });
                            }
                            await loadAndMountPreview(targetID, targetMBID, false);
                        },
                    });
                });
            },
        });
    };

    const renderNeoDBTab = async (body) => {
        const res = await api.get(`/api/albums/${albumId}/neodb`);
        const bound = res.bound && res.data;
        const isLocked = Number(state.album?.sync_status) === 4;
        const hasReview = Boolean(bound && (res.data.review_synced_at || res.data.review_title || res.data.review_url));
        const hasListened = Boolean(bound && res.data.listened_marked_at);
        const neodbTabBtn = root.querySelector('.tab-btn[data-tab="neodb"]');
        if (neodbTabBtn) {
            const existingDot = neodbTabBtn.querySelector('.tab-dot');
            if (hasReview && !existingDot) {
                const dot = document.createElement('span');
                dot.className = 'tab-dot';
                dot.title = res.data.review_title ? `已发布长评：${res.data.review_title}` : '已发布个人长评';
                neodbTabBtn.appendChild(dot);
            } else if (!hasReview && existingDot) {
                existingDot.remove();
            }
        }
        const listenedDate = hasListened ? fmtTime(res.data.listened_marked_at).split(' ')[0] : '';
        const reviewDate = res.data?.review_synced_at ? fmtTime(res.data.review_synced_at).split(' ')[0] : '';
        const myRecordHTML = (hasListened || hasReview) ? `
            <div class="form-field full">
                <label>我的 NeoDB 记录</label>
                <div class="neodb-my-record">
                    <div class="neodb-my-record-lines">
                        ${hasListened ? `<div class="neodb-my-record-item is-listened"><span class="neodb-status-icon">✓</span><span>已听</span><span class="neodb-my-record-meta">${esc(listenedDate)}</span></div>` : ''}
                        ${hasReview ? `<div class="neodb-my-record-item is-reviewed"><span class="neodb-status-icon">✦</span><span>已评</span><span class="neodb-my-record-title" title="${esc(res.data.review_title || '')}">${esc(res.data.review_title ? `「${res.data.review_title}」` : '已存在个人长评')}</span>${reviewDate ? `<span class="neodb-my-record-meta">· ${esc(reviewDate)}</span>` : ''}</div>` : ''}
                    </div>
                    ${hasReview ? `<div class="cell-actions">
                        <button type="button" class="btn btn-sm" id="ndOpenReviewBtn">离线阅读 / 编辑</button>
                        ${res.data.review_url ? `<a class="btn btn-sm" href="${esc(res.data.review_url)}" target="_blank" rel="noopener">↗ 查看长评</a>` : ''}
                    </div>` : ''}
                </div>
            </div>
        ` : '';
        // 锁定态仅冻结 NeoDB 元数据维护（绑定/刷新/解绑/编辑本地字段）；「标记已听」属于播放事实记录，保持可用。
        // 锁定提示由页面顶部的统一 alert-banner 承载，本标签不再重复渲染横幅。
        const metaDis = isLocked ? 'disabled title="专辑已锁定，请先点击右上角「解锁维护」"' : '';
        body.innerHTML = `
            <div class="split-grid">
                <section class="panel">
                    <div class="panel-header">
                        <h3 class="panel-title">当前已绑定 NeoDB 资料</h3>
                        ${bound ? `<div class="cell-actions">${res.data.neodb_url ? `<a class="btn btn-sm" href="${esc(res.data.neodb_url)}" target="_blank" rel="noopener">↗ NeoDB 原页</a>` : ''}${!hasListened ? '<button class="btn btn-sm" id="ndMarkListenedBtn">按播放记录标记已听</button>' : ''}<button class="btn btn-sm" id="ndRefreshBtn" ${metaDis}>刷新快照</button><button class="btn btn-sm btn-danger" id="ndUnbindBtn" ${metaDis}>解绑</button></div>` : ''}
                    </div>
                    ${bound ? `
                        <div class="form-grid" id="ndBoundInfo">
                            <div class="form-field full"><label>标题</label><div><strong>${esc(res.data.title)}</strong> · <span class="code-inline">${esc(res.data.neodb_uuid)}</span></div></div>
                            <div class="form-field"><label>厂牌</label><div>${esc(res.data.company || '-')}</div></div>
                            <div class="form-field"><label>评分</label><div style="display:flex;align-items:center;gap:8px;">${res.data.rating ? `<span class="rating-highlight" title="NeoDB 社区评分">★ ${esc(res.data.rating)}</span>${res.data.rating_count ? `<span style="font-size:11.5px;color:var(--text-muted);">${esc(res.data.rating_count)} 人评分</span>` : ''}` : '-'}</div></div>
                            ${myRecordHTML}
                            <div class="form-field full"><label>简介</label><div style="font-size:12.5px;color:var(--text-muted);line-height:1.55;">${esc(res.data.description || '暂无简介')}</div></div>
                            <div class="form-field full" style="flex-direction:row;gap:8px;flex-wrap:wrap;">
                                <button class="btn btn-sm" id="ndEditBtn" ${metaDis}>编辑本地字段</button>
                                <button class="btn btn-sm" id="ndCtxBtn">查看社区评价上下文</button>
                                ${(!state.album.cover_art_url && !state.album.cover_art_object_key && res.data.cover_image_url) ? `<button class="btn btn-sm btn-primary" id="ndBackfillCoverBtn" ${metaDis}>用 NeoDB 封面补全</button>` : ''}
                            </div>
                            ${res.data.external_resources && res.data.external_resources.length ? `
                            <div class="form-field full">
                                <label>外部资源</label>
                                <div style="display:flex;flex-wrap:wrap;gap:6px;">
                                    ${res.data.external_resources.map(url => {
                                        const meta = externalResourceMeta(url);
                                        return `<a class="chip ext-link" href="${esc(url)}" target="_blank" rel="noopener" title="${esc(url)}" style="background:${meta.bg};color:${meta.color};text-decoration:none;">${esc(meta.label)}</a>`;
                                    }).join('')}
                                </div>
                            </div>` : ''}
                        </div>
                        <div id="ndCtxOutput" style="margin-top:12px;"></div>
                    ` : '<div class="empty-state">尚未绑定 NeoDB 条目，请在右侧搜索并绑定</div>'}
                </section>
                <section class="panel">
                    <div class="panel-header"><h3 class="panel-title">搜索与绑定 NeoDB 候选</h3></div>
                    <div style="display:flex;gap:8px;margin-bottom:10px;">
                        <input class="input" id="ndQuery" value="${esc(`${state.album.artist} ${state.album.name}`)}" style="flex:1;" />
                        <button class="btn btn-primary" id="ndSearchBtn" ${metaDis}>搜索</button>
                    </div>
                    <div id="ndCandList"><div class="empty-state">${isLocked ? '专辑已锁定，候选搜索与绑定已冻结' : '点击「搜索」检索 NeoDB 候选'}</div></div>
                </section>
            </div>
        `;

        if (bound) {
            const openReviewBtn = body.querySelector('#ndOpenReviewBtn');
            if (openReviewBtn) openReviewBtn.onclick = () => {
                openNeoDBReviewDrawer({
                    albumId,
                    targetType: 'album',
                    onPublished: () => renderNeoDBTab(body),
                });
            };
            const markListenedBtn = body.querySelector('#ndMarkListenedBtn');
            if (markListenedBtn) markListenedBtn.onclick = async (e) => {
                // 「标记已听」是播放事实记录，锁定专辑也允许操作。
                await withButtonBusy(e.currentTarget, '读取流水...', async () => {
                    const preview = await api.get(`/api/albums/${albumId}/neodb/listened-preview`);
                    if (preview.already_marked) {
                        // 远端已有「已完成」标记时回显标记日期（预览接口返回补记后的 listened_marked_at）
                        const existingText = preview.listened_marked_at ? `，标记日期：${fmtTime(preview.listened_marked_at)}` : '';
                        showToast(`NeoDB 已标记为已听${existingText}`, 'ok');
                        await renderNeoDBTab(body);
                        return;
                    }
                    const priorState = preview.existing_shelf_type
                        ? `当前 NeoDB 状态为「${esc(preview.existing_shelf_type)}」，确认后会改为「已完成」。`
                        : '当前 NeoDB 尚无个人标记，确认后会新增「已完成」标记。';
                    const confirmed = await confirmAction({
                        title: '按播放记录标记为已听',
                        confirmText: '标记已听',
                        message: `<p>专辑：<strong>${esc(preview.album_title)}</strong></p>
                            <p>完成时间：<strong>${fmtTime(preview.average_play_time)}</strong></p>
                            <p>参与流水：${esc(preview.play_record_count)} 条</p>
                            <p>${priorState}</p>
                            <p class="form-hint">将该时间写入 NeoDB 标记，不会发布联邦动态。</p>`,
                    });
                    if (!confirmed) return;
                    const result = await api.post(`/api/albums/${albumId}/neodb/mark-listened`);
                    // 优先展示实际持久化的标记时间（覆盖远端补记等场景），缺失时回退到流水平均时间
                    const markedText = result.listened_marked_at ? fmtTime(result.listened_marked_at) : (result.average_play_time ? fmtTime(result.average_play_time) : '-');
                    const countText = result.play_record_count ? `（${result.play_record_count} 条流水）` : '';
                    showToast(`已标记 NeoDB 完成，标记日期：${markedText}${countText}`, 'ok');
                    await renderNeoDBTab(body);
                });
            };
            const backfillCoverBtn = body.querySelector('#ndBackfillCoverBtn');
            if (backfillCoverBtn) backfillCoverBtn.onclick = async (e) => {
                await withButtonBusy(e.currentTarget, '补全中...', async () => {
                    const bf = await api.post(`/api/albums/${albumId}/neodb/backfill-cover`);
                    if (bf?.cover_backfilled) {
                        showToast('已使用 NeoDB 封面补全专辑封面', 'ok');
                        await loadAlbum();
                    } else {
                        showToast('未补全封面（可能已有封面或下载失败）', 'warn');
                    }
                    await renderNeoDBTab(body);
                });
            };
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
                    const markedCount = cands.filter((c) => c.marked_listened).length;
                    if (markedCount > 0) {
                        showToast(`其中 ${markedCount} 个你已标记听过，已置顶`, 'ok');
                    }
                    list.innerHTML = cands.map((c) => {
                        const uuid = c.uuid || c.neodb_uuid || '';
                        const targetURL = c.neodb_url || (uuid ? `https://neodb.social/album/${encodeURIComponent(uuid)}` : '');
                        const coverURL = c.cover_image_url ? mediaURL(c.cover_image_url) : '';
                        const brief = String(c.brief || '').trim();
                        const shortBrief = brief.length > 140 ? `${brief.slice(0, 140)}…` : brief;
                        const score = Number(c.score || 0);
                        const scoreCls = score >= 85 ? 'ok' : (score >= 60 ? 'warn' : '');
                        const reasons = Array.isArray(c.match_reasons) ? c.match_reasons.filter(Boolean) : [];
                        const markedListened = !!c.marked_listened;
                        const MARK_SHELF_LABELS = { complete: '已标记听过', wishlist: '想听', progress: '在读', dropped: '已放弃' };
                        const markShelfLabel = MARK_SHELF_LABELS[c.my_mark_shelf_type] || '';
                        const markedAtText = c.my_marked_at ? fmtTime(c.my_marked_at) : '';
                        const markChip = markedListened
                            ? `<span class="chip ok" title="你已在 NeoDB 将此专辑标记为「已完成」${markedAtText ? `，时间 ${esc(markedAtText)}` : ''}">✓ ${esc(markShelfLabel || '已标记听过')}${markedAtText ? ` · ${esc(markedAtText)}` : ''}</span>`
                            : (markShelfLabel ? `<span class="chip info" title="你的 NeoDB 个人标记">你的标记：${esc(markShelfLabel)}</span>` : '');
                        return `
                        <div class="cand-card"${markedListened ? ' style="border-color:var(--ok);"' : ''}>
                            <div style="display:flex;gap:12px;align-items:flex-start;">
                                ${coverURL
                                    ? `<img src="${esc(coverURL)}" alt="${esc(c.title || c.display_title || '')}" style="width:58px;height:58px;border-radius:6px;object-fit:cover;border:1px solid var(--border);flex-shrink:0;background:var(--bg-input);" onerror="this.style.display='none'" />`
                                    : `<div style="width:58px;height:58px;border-radius:6px;border:1px solid var(--border);display:flex;align-items:center;justify-content:center;color:var(--text-dim);font-size:12px;flex-shrink:0;background:var(--bg-input);">ND</div>`}
                                <div style="min-width:0;flex:1;display:flex;flex-direction:column;gap:4px;">
                                    <div class="cand-title" style="display:flex;align-items:center;gap:6px;flex-wrap:wrap;">
                                        <span>${esc(c.title || c.display_title || uuid)}</span>
                                        ${markChip}
                                        ${score > 0 ? `<span class="chip ${scoreCls}">匹配分 ${score.toFixed(0)}</span>` : ''}
                                        ${c.rating ? `<span class="chip accent" title="NeoDB 社区评分">★ ${esc(c.rating)}</span>${c.rating_count ? `<span style="font-size:11px;color:var(--text-muted);">${esc(c.rating_count)} 人评分</span>` : ''}` : ''}
                                    </div>
                                    <div class="cand-meta"><span class="code-inline">${esc(uuid)}</span></div>
                                    ${shortBrief ? `<div style="font-size:12px;color:var(--text-muted);line-height:1.45;">${esc(shortBrief)}</div>` : ''}
                                    ${reasons.length ? `<div style="display:flex;gap:4px;flex-wrap:wrap;">${reasons.map((r) => `<span class="chip info">${esc(r)}</span>`).join('')}</div>` : ''}
                                    <div class="cell-actions" style="margin-top:4px;">
                                        <button class="btn btn-sm btn-primary" data-bind-uuid="${esc(uuid)}" data-marked="${markedListened ? '1' : ''}" data-title="${esc(c.title || c.display_title || uuid)}">${markedListened ? '绑定（你已标记听过）' : '确认绑定'}</button>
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
                        // 对已标记「已完成」的候选做二次确认，避免误绑到当前专辑。
                        if (bindBtn.dataset.marked === '1') {
                            const bindTitle = bindBtn.dataset.title || '';
                            const confirmed = await confirmAction({
                                title: '该候选你已在 NeoDB 标记听过',
                                confirmText: '仍要绑定',
                                message: `<p>候选：<strong>${esc(bindTitle)}</strong></p>
                                    <p>你已在 NeoDB 将某个版本标记为「已完成」。确认将<strong>当前专辑</strong>绑定到该候选？</p>
                                    <p class="form-hint">绑定后该专辑即使用此 NeoDB 条目的中文资料；如需重新标记已听时间，可在绑定后操作。</p>`,
                            });
                            if (!confirmed) return;
                        }
                        await withButtonBusy(bindBtn, '绑定中...', async () => {
                            const bindRes = await api.post(`/api/albums/${albumId}/neodb/bind`, {neodb_uuid: uuid});
                            if (bindRes?.cover_backfilled) {
                                showToast('NeoDB 绑定成功，已自动补全专辑封面', 'ok');
                                await loadAlbum();
                            } else {
                                showToast('NeoDB 绑定成功', 'ok');
                            }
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
        const recommendedId = res.recommended_insight_id || 0;
        body.innerHTML = `
            <section class="panel">
                <div class="panel-header">
                    <h3 class="panel-title">专辑音眸版本 (${insights.length})</h3>
                    <span style="font-size:12px;color:var(--text-dim);margin-right:auto;margin-left:10px;">按反馈评分降序，同分最新优先</span>
                    <button class="btn btn-primary btn-sm" id="adNewInsightBtn">+ 发起新音眸任务</button>
                </div>
                ${insights.length === 0 ? '<div class="empty-state">暂无专辑音眸解析</div>' : insights.map((ins) => `
                    <div class="cand-card" data-ins-id="${ins.id}">
                        ${renderInsightVersionHeader(ins, recommendedId)}
                        <div style="font-size:12.5px;color:var(--text-muted);">${esc((ins.analysis_summary || '').slice(0, 180))}...</div>
                        <div class="cell-actions">
                            <button class="btn btn-sm btn-primary" data-ins-act="view">阅读与审核</button>
                            <button class="btn btn-sm" data-ins-act="edit">在线修订</button>
                            <button class="btn btn-sm" data-ins-act="export-md">导出 Markdown</button>
                            <button class="btn btn-sm" data-ins-act="publish-neodb">发布到 NeoDB</button>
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
            } else if (act === 'export-md') {
                const full = await api.get(`/api/insights/${id}`, {analysis_target_type: 'album'});
                const filename = downloadInsightMarkdown(full, 'album');
                showToast(`已导出 ${filename}`, 'ok');
            } else if (act === 'publish-neodb') {
                const full = await api.get(`/api/insights/${id}`, {analysis_target_type: 'album'});
                openNeoDBReviewDrawer({albumId, insightData: full, targetType: 'album'});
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
                            ${rows.length === 0 ? '<tr><td colspan="5" class="empty-state">暂无播放流水</td></tr>' : rows.map((r) => {
            const displayTrack = r.resolved_track || r.track;
            const rawTrackHint = r.resolved_track && r.resolved_track !== r.track
                ? ` <span class="form-hint" title="播放器原始上报曲名：${esc(r.track)}">原报曲目: ${esc(r.track)}</span>`
                : '';
            const rawAlbumHint = r.album && r.album !== state.album.name
                ? ` <span class="form-hint" title="播放器原始上报专辑名：${esc(r.album)}">原报专辑: ${esc(r.album)}</span>`
                : '';
            return `
                                <tr>
                                    <td class="cell-mono"><a class="fk-link" href="#/play-records?id=${r.id}">#${r.id}</a></td>
                                    <td class="cell-time">${fmtTime(r.play_time)}</td>
                                    <td>${r.resolved_track_id > 0 ? `<a class="entity-link" href="#/tracks/${r.resolved_track_id}">${esc(displayTrack)}</a>` : esc(displayTrack)}${rawTrackHint}${rawAlbumHint}</td>
                                    <td>${esc(r.source)}</td>
                                    <td>${r.scrobbled ? '<span class="chip ok">已上报</span>' : '<span class="chip warn">未上报</span>'}</td>
                                </tr>
                            `;
        }).join('')}
                        </tbody>
                    </table>
                </div>
            </section>
        `;
    };

    ctx.setPageRefresh(loadAlbum);
    await loadAlbum();
}

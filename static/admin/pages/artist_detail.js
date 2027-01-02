import {api} from '../core/api.js';
import {navigate} from '../core/router.js';
import {
    albumSyncStatusMeta,
    esc,
    fmtDuration,
    fmtNum,
    fmtTime,
    mediaURL,
    pendingWorkStatusMeta,
    releaseTypeMeta,
} from '../core/format.js';
import {openEditDrawer} from '../components/edit_drawer.js';
import {
    bioSourceLabel,
    openArtistBioModal,
    parseBioMeta,
    renderArtistInfoboxHTML
} from '../components/artist_bio_modal.js';
import {mountJSONViewer} from '../components/json_viewer.js';
import {showToast} from '../components/toast.js';

function formatSourceLabel(src) {
    const raw = String(src || '');
    if (!raw) return '-';
    if (raw.length <= 24) return raw;
    if (raw.startsWith('file://')) return raw.split('/').pop() || raw;
    return `${raw.slice(0, 22)}…`;
}

const TABS = [
    { key: 'profile', label: '基础资料 & 溯源' },
    { key: 'aliases', label: '别名映射' },
    { key: 'albums', label: '关联专辑' },
    { key: 'tracks', label: '关联曲目' },
    { key: 'plays', label: '播放流水' },
    { key: 'pending', label: '待归因工单' },
];

const ALIAS_STATUS_META = {
    confirmed: { label: '已生效', cls: 'ok' },
    pending: { label: '待确认', cls: 'warn' },
    ignored: { label: '已忽略', cls: '' },
};

const ALIAS_SCOPE_LABELS = {
    both: '全部',
    artist: '仅曲目艺人',
    album_artist: '仅专辑艺人',
};

export async function renderArtistDetail(root, ctx) {
    const artistId = Number(ctx.id);
    if (!artistId) {
        root.innerHTML = `<div class="empty-state">无效的艺术家 ID</div>`;
        return;
    }
    const validTab = TABS.some((t) => t.key === ctx.params?.tab) ? ctx.params.tab : 'profile';
    const state = { tab: validTab, detail: null };

    const load = async () => {
        const detail = await api.get(`/api/admin/artist-profiles/${artistId}/detail`);
        state.detail = detail;
        renderShell();
        renderTabContent();
    };

    const renderShell = () => {
        const p = state.detail?.profile || {};
        const s = state.detail?.stats || {};
        const avatarHTML = p.avatar_url
            ? `<img class="entity-cover" src="${esc(mediaURL(p.avatar_url))}" alt="${esc(p.artist_name)}" style="border-radius:50%;object-fit:cover;" />`
            : `<div class="entity-cover" style="border-radius:50%;">◎</div>`;
        const mbLink = p.artist_mbid
            ? `<a class="chip info" href="https://musicbrainz.org/artist/${encodeURIComponent(p.artist_mbid)}" target="_blank" rel="noopener" title="在 MusicBrainz 查看">MB: ${esc(p.artist_mbid.slice(0, 8))}… ↗</a>`
            : `<span class="chip">未绑定 MBID</span>`;

        root.innerHTML = `
            <div class="entity-hero">
                <div class="entity-hero-left">
                    ${avatarHTML}
                    <div class="entity-meta">
                        <h1 class="entity-title">${esc(p.artist_name || `艺术家 #${artistId}`)}</h1>
                        <div class="entity-subtitle">
                            归一化 Key：<span class="code-inline">${esc(p.normalized_artist_key || '-')}</span>
                            · ID <span class="cell-mono">#${p.id}</span>
                            · ${mbLink}
                        </div>
                        <div class="entity-pills">
                            <span class="chip">专辑 ${fmtNum(s.album_count || 0)}</span>
                            <span class="chip">曲目 ${fmtNum(s.track_count || 0)}</span>
                            <span class="chip accent">曲库播放 ${fmtNum(s.play_count || 0)}</span>
                            <span class="chip">流水 ${fmtNum(s.play_record_count || 0)}</span>
                            <span class="chip ok">收藏曲目 ${fmtNum(s.favorite_track_count || 0)}</span>
                            <span class="chip ${s.alias_count ? 'info' : ''}">别名 ${fmtNum(s.alias_count || 0)}（生效 ${fmtNum(s.confirmed_aliases || 0)}）</span>
                            ${s.pending_work_count ? `<span class="chip warn">待归因 ${fmtNum(s.pending_work_count)}</span>` : ''}
                        </div>
                    </div>
                </div>
                <div class="entity-actions">
                    <button class="btn" id="arDetailBackBtn">← 返回艺术家库</button>
                    <button class="btn btn-primary" id="arDetailBioBtn">编辑简介</button>
                    <button class="btn" id="arDetailEditBtn">编辑资料</button>
                    <a class="btn" href="#/albums?keyword=${encodeURIComponent(p.artist_name || '')}">筛选专辑</a>
                </div>
            </div>

            <div class="segmented-tabs" id="arDetailTabs">
                ${TABS.map((t) => {
                    const countMap = {
                        aliases: s.alias_count,
                        albums: s.album_count,
                        tracks: s.track_count,
                        plays: s.play_record_count,
                        pending: s.pending_work_count,
                    };
                    const badge = countMap[t.key] > 0 ? ` <span class="cell-mono" style="opacity:.75;">(${fmtNum(countMap[t.key])})</span>` : '';
                    return `<button class="seg-btn ${state.tab === t.key ? 'active' : ''}" data-tab="${t.key}">${esc(t.label)}${badge}</button>`;
                }).join('')}
            </div>

            <div id="arDetailTabBody"></div>
        `;

        root.querySelector('#arDetailBackBtn').onclick = () => navigate('/artists');
        root.querySelector('#arDetailBioBtn').onclick = () => {
            openArtistBioModal({
                profile: p,
                onSaved: () => load(),
            });
        };
        root.querySelector('#arDetailEditBtn').onclick = () => {
            openEditDrawer({
                title: `编辑艺术家资料 · #${p.id}`,
                initial: p,
                wide: true,
                fields: [
                    { name: 'artist_name', label: '艺术家名称 (artist_name)' },
                    { name: 'normalized_artist_key', label: '归一化 Key (normalized_artist_key)' },
                    { name: 'artist_mbid', label: 'MusicBrainz Artist MBID (artist_mbid)' },
                    { name: 'avatar_url', label: '头像 URL (avatar_url)' },
                    { name: 'avatar_mime', label: '头像 MIME (avatar_mime)' },
                    { name: 'avatar_object_key', label: '头像对象存储 Key (avatar_object_key)' },
                    {name: 'bio_source', label: '简介来源 (bio_source)'},
                    {name: 'bio_source_url', label: '简介来源链接 (bio_source_url)'},
                    {name: 'bio', label: '艺术家简介 (bio)', type: 'textarea', rows: 6, full: true},
                    {
                        name: 'avatar_source_meta',
                        label: '头像溯源 JSON (avatar_source_meta)',
                        type: 'textarea',
                        rows: 8,
                        full: true
                    },
                ],
                onSave: async (data) => {
                    await api.put(`/api/admin/artist-profiles/${p.id}`, data);
                    showToast('已保存艺术家资料', 'ok');
                    await load();
                },
            });
        };
        root.querySelectorAll('#arDetailTabs .seg-btn').forEach((btn) => {
            btn.onclick = () => {
                state.tab = btn.dataset.tab;
                root.querySelectorAll('#arDetailTabs .seg-btn').forEach((b) => b.classList.toggle('active', b === btn));
                renderTabContent();
            };
        });
    };

    const renderTabContent = () => {
        const body = root.querySelector('#arDetailTabBody');
        const d = state.detail || {};
        switch (state.tab) {
            case 'profile':
                renderProfileTab(body, d.profile || {}, d.stats || {});
                break;
            case 'aliases':
                renderAliasesTab(body, d.aliases || []);
                break;
            case 'albums':
                renderAlbumsTab(body, d.albums || []);
                break;
            case 'tracks':
                renderTracksTab(body, d.tracks || []);
                break;
            case 'plays':
                renderPlaysTab(body, d.play_records || [], d.stats?.play_record_count || 0, d.profile?.artist_name || '');
                break;
            case 'pending':
                renderPendingTab(body, d.pending_work_items || []);
                break;
        }
    };

    await load();
}

function renderProfileTab(body, p) {
    const hasMeta = p.avatar_source_meta !== null && p.avatar_source_meta !== undefined && String(p.avatar_source_meta).trim() !== '';
    const hasBio = Boolean(p.bio && String(p.bio).trim());
    const bioMeta = parseBioMeta(p.bio_meta);
    const infoboxSubtitle = p.bio_source ? bioSourceLabel(p.bio_source) : '';
    const infoboxHTML = bioMeta ? renderArtistInfoboxHTML(bioMeta, {subtitle: infoboxSubtitle}) : '';
    const avatarLink = p.avatar_url ? mediaURL(p.avatar_url) : '';
    const bioSourceChip = p.bio_source ? `<span class="chip ok">${esc(bioSourceLabel(p.bio_source))}</span>` : '';
    const bioSourceLink = p.bio_source_url
        ? `<a class="form-hint" href="${esc(p.bio_source_url)}" target="_blank" rel="noopener">查看原文 ↗</a>`
        : '';

    const bioPanelHTML = `
        <section class="panel">
            <div class="panel-header" style="display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap;">
                <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;">
                    <h3 class="panel-title">艺术家简介</h3>
                    ${bioSourceChip}
                    ${bioSourceLink}
                </div>
                ${p.bio_updated_at ? `<span class="form-hint">更新于 ${fmtTime(p.bio_updated_at)}</span>` : ''}
            </div>
            <div style="padding:14px 16px;">
                ${hasBio
        ? `<div style="font-size:14px;line-height:1.75;white-space:pre-wrap;color:var(--text-1);">${esc(p.bio)}</div>`
        : `<div class="empty-state" style="padding:20px 0;">暂无艺术家简介，可点击右上角「编辑简介」从 Wikipedia / TheAudioDB 获取或手动填写。</div>`}
            </div>
        </section>
    `;

    const primaryFieldsPanelHTML = `
        <section class="panel">
            <div class="panel-header"><h3 class="panel-title">主表字段 (artist_profile)</h3></div>
            <div class="table-wrap">
                <table class="data-table">
                    <tbody>
                        <tr><th style="width:180px;">ID</th><td class="cell-mono">${esc(p.id)}</td></tr>
                        <tr><th>名称 (artist_name)</th><td><strong>${esc(p.artist_name || '-')}</strong></td></tr>
                        <tr><th>归一化 Key</th><td><span class="code-inline">${esc(p.normalized_artist_key || '-')}</span></td></tr>
                        <tr><th>Artist MBID</th><td class="cell-mono">${p.artist_mbid ? `<a href="https://musicbrainz.org/artist/${encodeURIComponent(p.artist_mbid)}" target="_blank" rel="noopener">${esc(p.artist_mbid)} ↗</a>` : '-'}</td></tr>
                        <tr><th>头像 URL</th><td class="cell-mono" style="word-break:break-all;">${avatarLink ? `<a href="${esc(avatarLink)}" target="_blank" rel="noopener">${esc(p.avatar_url)}</a>` : '-'}</td></tr>
                        <tr><th>头像 MIME</th><td class="cell-mono">${esc(p.avatar_mime || '-')}</td></tr>
                        <tr><th>对象存储 Key</th><td><span class="code-inline" style="word-break:break-all;">${esc(p.avatar_object_key || '-')}</span></td></tr>
                        <tr><th>创建时间</th><td>${fmtTime(p.created_at)}</td></tr>
                        <tr><th>更新时间</th><td>${fmtTime(p.updated_at)}</td></tr>
                    </tbody>
                </table>
            </div>
        </section>
    `;

    const metaPanelHTML = `
        <section class="panel">
            <div class="panel-header"><h3 class="panel-title">头像溯源元数据 (avatar_source_meta)</h3></div>
            <div style="padding:12px;max-height:520px;overflow:auto;" id="adAvatarMetaHost">
                ${hasMeta ? '' : '<div class="empty-state" style="padding:28px 0;">暂无外部头像溯源记录</div>'}
            </div>
        </section>
    `;

    if (infoboxHTML) {
        // 右侧存在 Infobox 时，将主表字段收拢到左栏简介下方，避免左栏留白失衡并让首屏完整呈献核心档案。
        body.innerHTML = `
            <div style="display:grid;grid-template-columns:minmax(0,1fr) 360px;gap:14px;align-items:start;margin-bottom:14px;">
                <div style="display:flex;flex-direction:column;gap:14px;min-width:0;">
                    ${bioPanelHTML}
                    ${primaryFieldsPanelHTML}
                </div>
                <div style="min-width:0;">
                    ${infoboxHTML}
                </div>
            </div>
            ${metaPanelHTML}
        `;
    } else {
        body.innerHTML = `
            <div style="margin-bottom:14px;">
                ${bioPanelHTML}
            </div>
            <div class="split-grid">
                ${primaryFieldsPanelHTML}
                ${metaPanelHTML}
            </div>
        `;
    }
    if (hasMeta) {
        const host = body.querySelector('#adAvatarMetaHost');
        mountJSONViewer(host, p.avatar_source_meta, {expandDepth: 2});
    }
}

function renderAliasesTab(body, aliases) {
    if (!aliases.length) {
        body.innerHTML = `<section class="panel"><div class="empty-state">暂无关联的艺术家别名记录 (artist_alias)</div></section>`;
        return;
    }
    body.innerHTML = `
        <section class="panel">
            <div class="panel-header"><h3 class="panel-title">关联别名映射 (artist_alias · 共 ${aliases.length} 条)</h3></div>
            <div class="table-wrap">
                <table class="data-table">
                    <thead>
                        <tr>
                            <th>ID</th>
                            <th>别名</th>
                            <th title="normalized_alias_key：alias_name 经繁简与小写归一后的唯一匹配键，用于匹配外部播放器上报的别名">别名匹配 Key</th>
                            <th>作用域</th>
                            <th>MBID</th>
                            <th>来源</th>
                            <th>状态</th>
                            <th>示例专辑</th>
                            <th>更新时间</th>
                        </tr>
                    </thead>
                    <tbody>
                        ${aliases.map((a) => {
                            const st = ALIAS_STATUS_META[a.status] || { label: a.status || '-', cls: '' };
                            return `
                                <tr>
                                    <td class="cell-mono">${esc(a.id)}</td>
                                    <td><strong>${esc(a.alias_name)}</strong></td>
                                    <td><span class="code-inline">${esc(a.normalized_alias_key || '-')}</span></td>
                                    <td><span class="chip">${esc(ALIAS_SCOPE_LABELS[a.scope] || a.scope || '-')}</span></td>
                                    <td class="cell-mono">${a.artist_mbid ? `${esc(a.artist_mbid.slice(0, 8))}…` : '-'}</td>
                                    <td><span class="chip info">${esc(a.source || '-')}</span></td>
                                    <td><span class="chip ${st.cls}">${esc(st.label)}</span></td>
                                    <td>${esc(a.sample_album || '-')}</td>
                                    <td class="cell-nowrap">${fmtTime(a.updated_at)}</td>
                                </tr>
                            `;
                        }).join('')}
                    </tbody>
                </table>
            </div>
        </section>
    `;
}

function renderAlbumsTab(body, albums) {
    if (!albums.length) {
        body.innerHTML = `<section class="panel"><div class="empty-state">暂无关联专辑 (album)</div></section>`;
        return;
    }
    body.innerHTML = `
        <section class="panel">
            <div class="panel-header"><h3 class="panel-title">关联专辑 (album · 共 ${albums.length} 张)</h3></div>
            <div class="table-wrap">
                <table class="data-table">
                    <thead>
                        <tr>
                            <th>ID</th>
                            <th>封面</th>
                            <th>专辑 / 副标题</th>
                            <th>艺人字段</th>
                            <th>格式</th>
                            <th>发行日期</th>
                            <th>流派</th>
                            <th>播放数</th>
                            <th>同步状态</th>
                            <th>NeoDB</th>
                        </tr>
                    </thead>
                    <tbody>
                        ${albums.map((a) => {
                            const rt = releaseTypeMeta(a.release_type);
                            const sy = albumSyncStatusMeta(a.sync_status);
                            const cover = a.cover_art_url
                                ? `<img src="${esc(mediaURL(a.cover_art_url))}" style="width:32px;height:32px;border-radius:6px;object-fit:cover;display:block;" />`
                                : '<span class="chip">无</span>';
                            const nd = a.neodb_listened_marked_at
                                ? `<span class="chip ok" title="${esc(fmtTime(a.neodb_listened_marked_at))}">✓ 已听</span>`
                                : (a.neodb_bound ? '<span class="chip info">已绑定</span>' : '<span class="form-hint">-</span>');
                            return `
                                <tr>
                                    <td class="cell-mono">${esc(a.id)}</td>
                                    <td>${cover}</td>
                                    <td><a class="entity-link" href="#/albums/${a.id}">${esc(a.name)}</a>${a.name_subtitle ? ` <span class="chip">${esc(a.name_subtitle)}</span>` : ''}</td>
                                    <td class="form-hint">${esc(a.artist)}</td>
                                    <td><span class="chip">${esc(rt.short || rt.text || '-')}</span></td>
                                    <td class="cell-mono cell-nowrap">${esc(a.release_date || a.original_release_date || '-')}</td>
                                    <td>${esc(a.genre || '-')}</td>
                                    <td class="cell-mono">${fmtNum(a.play_count || 0)}</td>
                                    <td><span class="chip ${sy.cls}">${esc(sy.short || sy.text)}</span></td>
                                    <td>${nd}</td>
                                </tr>
                            `;
                        }).join('')}
                    </tbody>
                </table>
            </div>
        </section>
    `;
}

function renderTracksTab(body, tracks) {
    if (!tracks.length) {
        body.innerHTML = `<section class="panel"><div class="empty-state">暂无关联曲目 (track)</div></section>`;
        return;
    }
    body.innerHTML = `
        <section class="panel">
            <div class="panel-header"><h3 class="panel-title">关联曲目 (track · 共 ${tracks.length} 首)</h3></div>
            <div class="table-wrap">
                <table class="data-table">
                    <thead>
                        <tr>
                            <th>ID</th>
                            <th>曲目</th>
                            <th>专辑 / 位置</th>
                            <th>流派</th>
                            <th>时长</th>
                            <th>播放数</th>
                            <th>收藏</th>
                            <th>来源</th>
                        </tr>
                    </thead>
                    <tbody>
                        ${tracks.map((t) => {
                            const favs = [];
                            if (t.is_apple_music_fav) favs.push('AM');
                            if (t.is_last_fm_fav) favs.push('LFM');
                            if (t.is_listenbrainz_fav) favs.push('LB');
                            return `
                                <tr>
                                    <td class="cell-mono">${esc(t.id)}</td>
                                    <td><a class="entity-link" href="#/tracks/${t.id}">${esc(t.track)}</a><div class="form-hint">${esc(t.artist)}</div></td>
                                    <td>${esc(t.album || '-')} <span class="code-inline">D${t.disc_number || 1}-${t.track_number || 0}</span></td>
                                    <td>${esc(t.genre || '-')}</td>
                                    <td class="cell-mono">${fmtDuration(t.duration)}</td>
                                    <td class="cell-mono">${fmtNum(t.play_count || 0)}</td>
                                    <td>${favs.length ? favs.map((f) => `<span class="chip ok">${f}</span>`).join(' ') : '-'}</td>
                                    <td>${t.source ? `<span class="chip info">${esc(formatSourceLabel(t.source))}</span>` : '-'}</td>
                                </tr>
                            `;
                        }).join('')}
                    </tbody>
                </table>
            </div>
        </section>
    `;
}

function renderPlaysTab(body, records, totalCount, artistName) {
    if (!records.length) {
        body.innerHTML = `<section class="panel"><div class="empty-state">暂无关联播放流水 (track_play_records)</div></section>`;
        return;
    }
    const hint = totalCount > records.length ? `（展示最新 ${records.length} 条，共 ${fmtNum(totalCount)} 条）` : `（共 ${fmtNum(totalCount)} 条）`;
    body.innerHTML = `
        <section class="panel">
            <div class="panel-header">
                <h3 class="panel-title">播放流水 (track_play_records) ${hint}</h3>
                <a class="btn btn-sm" href="#/play-records?keyword=${encodeURIComponent(artistName)}">查看全部流水 →</a>
            </div>
            <div class="table-wrap">
                <table class="data-table">
                    <thead>
                        <tr>
                            <th>ID</th>
                            <th>播放时间</th>
                            <th>曲目</th>
                            <th>专辑</th>
                            <th>来源</th>
                            <th>归因</th>
                            <th>入库</th>
                        </tr>
                    </thead>
                    <tbody>
                        ${records.map((r) => `
                            <tr>
                                <td class="cell-mono">${esc(r.id)}</td>
                                <td class="cell-nowrap">${fmtTime(r.play_time)}</td>
                                <td>${r.track_id ? `<a class="entity-link" href="#/tracks/${r.track_id}">${esc(r.track)}</a>` : esc(r.track)}</td>
                                <td>${r.album_id ? `<a class="entity-link" href="#/albums/${r.album_id}">${esc(r.album)}</a>` : esc(r.album || '-')}</td>
                                <td>${r.source ? `<span class="chip info">${esc(formatSourceLabel(r.source))}</span>` : '-'}</td>
                                <td><span class="chip ${r.resolution_status === 'resolved' ? 'ok' : 'warn'}">${esc(r.resolution_status || '-')}</span></td>
                                <td>${r.library_applied ? '<span class="chip ok">已入库</span>' : '<span class="chip warn">待入库</span>'}</td>
                            </tr>
                        `).join('')}
                    </tbody>
                </table>
            </div>
        </section>
    `;
}

function renderPendingTab(body, items) {
    if (!items.length) {
        body.innerHTML = `<section class="panel"><div class="empty-state">暂无关联的待归因工单 (pending_album_work_item)</div></section>`;
        return;
    }
    body.innerHTML = `
        <section class="panel">
            <div class="panel-header"><h3 class="panel-title">待归因工单 (pending_album_work_item · 共 ${items.length} 条)</h3></div>
            <div class="table-wrap">
                <table class="data-table">
                    <thead>
                        <tr>
                            <th>ID</th>
                            <th>专辑 / 副标题</th>
                            <th>艺人</th>
                            <th>状态</th>
                            <th>更新时间</th>
                        </tr>
                    </thead>
                    <tbody>
                        ${items.map((w) => {
                            const meta = pendingWorkStatusMeta(w.status);
                            return `
                                <tr>
                                    <td class="cell-mono">${esc(w.id)}</td>
                                    <td><a class="entity-link" href="#/pending-albums/${w.id}">${esc(w.album)}</a>${w.album_subtitle ? ` <span class="chip">${esc(w.album_subtitle)}</span>` : ''}</td>
                                    <td>${esc(w.album_artist || w.artist || '-')}</td>
                                    <td><span class="chip ${meta.cls}">${esc(meta.text || w.status)}</span></td>
                                    <td class="cell-nowrap">${fmtTime(w.updated_at)}</td>
                                </tr>
                            `;
                        }).join('')}
                    </tbody>
                </table>
            </div>
        </section>
    `;
}

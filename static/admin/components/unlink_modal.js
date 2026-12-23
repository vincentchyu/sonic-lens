/**
 * 统一解绑详情确认弹窗组件
 * 在执行 DELETE 解除关联前，实时拉取关联双方的完整快照并展示解绑影响提示
 * （例如：是否导致孤儿曲目、专辑是否已锁定、是否保留主实体等），避免裸 ID 误删。
 */

import { api } from '../core/api.js';
import {
    esc,
    fmtDuration,
    fmtNum,
    fmtTime,
    mediaURL,
    albumSyncStatusMeta,
    releaseTypeMeta,
} from '../core/format.js';

function renderKV(label, valHTML) {
    return `<div class="unlink-kv"><span class="unlink-kv-label">${esc(label)}</span><span class="unlink-kv-val">${valHTML}</span></div>`;
}

function renderAlbumCard(album, fallback = {}) {
    const id = album?.id || fallback.album_id || 0;
    const name = album?.name || fallback.album_name || `专辑 #${id}`;
    const artist = album?.artist || fallback.album_artist || '-';
    const subtitle = album?.name_subtitle || '';
    const cover = album?.cover_art_url
        ? `<img class="unlink-cover" src="${esc(mediaURL(album.cover_art_url))}" alt="${esc(name)}" />`
        : `<div class="unlink-cover unlink-cover-placeholder">◎</div>`;
    const syncMeta = album ? albumSyncStatusMeta(album.sync_status) : null;
    const rtMeta = album ? releaseTypeMeta(album.release_type) : null;

    return `
        <div class="unlink-entity-card">
            <div class="unlink-card-head">
                <span class="unlink-role">专辑 (album)</span>
                ${id > 0 ? `<a class="fk-link" href="#/albums/${id}" target="_blank" rel="noopener">工作台 #${id} ↗</a>` : ''}
            </div>
            <div class="unlink-card-main">
                ${cover}
                <div class="unlink-card-info">
                    <div class="unlink-card-title">${esc(name)} ${subtitle ? `<span class="chip accent">${esc(subtitle)}</span>` : ''}</div>
                    <div class="unlink-card-sub">${esc(artist)}</div>
                    <div class="unlink-card-chips">
                        ${rtMeta ? `<span class="chip ${rtMeta.cls}">${esc(rtMeta.text)}</span>` : ''}
                        ${syncMeta ? `<span class="chip ${syncMeta.cls}" title="${esc(syncMeta.desc)}">${esc(syncMeta.text)}</span>` : ''}
                    </div>
                </div>
            </div>
            <div class="unlink-kv-list">
                ${renderKV('发行日期', esc(album?.release_date || '-'))}
                ${renderKV('流派', esc(album?.genre || '-'))}
                ${renderKV('总播放数', album ? fmtNum(album.play_count) : '-')}
                ${renderKV('总碟数', album?.total_discs ? String(album.total_discs) : '-')}
            </div>
        </div>
    `;
}

function renderTrackCard(track, fallback = {}) {
    const id = track?.id || fallback.track_id || 0;
    const title = track?.track || fallback.track_title || fallback.track || `曲目 #${id}`;
    const artist = track?.artist || fallback.track_artist || '-';
    const albumName = track?.album || fallback.album_name || '-';
    const favChips = [];
    if (track?.is_apple_music_fav) favChips.push('<span class="chip accent">AM 收藏</span>');
    if (track?.is_last_fm_fav) favChips.push('<span class="chip accent">Last.fm 收藏</span>');
    if (track?.is_listenbrainz_fav) favChips.push('<span class="chip accent">LB 收藏</span>');

    return `
        <div class="unlink-entity-card">
            <div class="unlink-card-head">
                <span class="unlink-role">曲目 (track)</span>
                ${id > 0 ? `<a class="fk-link" href="#/tracks/${id}" target="_blank" rel="noopener">工作台 #${id} ↗</a>` : ''}
            </div>
            <div class="unlink-card-main">
                <div class="unlink-cover unlink-cover-placeholder">♪</div>
                <div class="unlink-card-info">
                    <div class="unlink-card-title">${esc(title)}</div>
                    <div class="unlink-card-sub">${esc(artist)}</div>
                    <div class="unlink-card-chips">${favChips.join('') || '<span class="chip">未收藏</span>'}</div>
                </div>
            </div>
            <div class="unlink-kv-list">
                ${renderKV('曲库专辑字段', esc(albumName))}
                ${renderKV('流派 / 时长', `${esc(track?.genre || '-')} / ${track ? fmtDuration(track.duration) : '-'}`)}
                ${renderKV('总播放数', track ? fmtNum(track.play_count) : '-')}
                ${renderKV('来源', esc(track?.source || '-'))}
            </div>
        </div>
    `;
}

function renderReleaseMBCard(releaseMB, fallback = {}) {
    const id = releaseMB?.id || fallback.release_mb_id || 0;
    const mbid = releaseMB?.mbid || fallback.mbid || '-';
    const name = releaseMB?.name || fallback.release_name || '-';
    const confirmed = Boolean(fallback.confirmed);

    return `
        <div class="unlink-entity-card">
            <div class="unlink-card-head">
                <span class="unlink-role">MusicBrainz 发行缓存 (release_mb)</span>
                ${id > 0 ? `<span class="code-inline">#${id}</span>` : ''}
            </div>
            <div class="unlink-card-main">
                <div class="unlink-cover unlink-cover-placeholder">MB</div>
                <div class="unlink-card-info">
                    <div class="unlink-card-title">${esc(name)}</div>
                    <div class="unlink-card-sub code-inline">${esc(mbid)}</div>
                    <div class="unlink-card-chips">
                        ${confirmed ? '<span class="chip ok">已确认绑定</span>' : '<span class="chip">候选绑定</span>'}
                    </div>
                </div>
            </div>
            <div class="unlink-kv-list">
                ${renderKV('绑定记录 ID', fallback.id ? `#${fallback.id}` : '-')}
                ${renderKV('缓存 album_id', releaseMB?.album_id > 0 ? `<a class="fk-link" href="#/albums/${releaseMB.album_id}" target="_blank" rel="noopener">#${releaseMB.album_id}</a>` : '-')}
                ${renderKV('缓存更新时间', releaseMB?.updated_at ? fmtTime(releaseMB.updated_at) : '-')}
            </div>
        </div>
    `;
}

function renderNeoDBCard(neodb) {
    const uuid = neodb?.neodb_uuid || '-';
    const title = neodb?.title || '-';
    const desc = String(neodb?.description || '').trim();
    const shortDesc = desc.length > 140 ? `${desc.slice(0, 140)}…` : (desc || '暂无简介');

    return `
        <div class="unlink-entity-card">
            <div class="unlink-card-head">
                <span class="unlink-role">NeoDB 中文资料 (album_neodb)</span>
                ${neodb?.id ? `<span class="code-inline">#${neodb.id}</span>` : ''}
            </div>
            <div class="unlink-card-main">
                <div class="unlink-cover unlink-cover-placeholder">ND</div>
                <div class="unlink-card-info">
                    <div class="unlink-card-title">${esc(title)}</div>
                    <div class="unlink-card-sub code-inline">${esc(uuid)}</div>
                    <div class="unlink-card-chips">
                        ${neodb?.confirmed ? '<span class="chip ok">已确认绑定</span>' : '<span class="chip warn">未确认</span>'}
                        ${neodb?.rating ? `<span class="chip accent">评分 ${esc(neodb.rating)} (${fmtNum(neodb.rating_count)} 人)</span>` : ''}
                    </div>
                </div>
            </div>
            <div class="unlink-kv-list">
                ${renderKV('厂牌', esc(neodb?.company || '-'))}
                ${renderKV('发行日期', esc(neodb?.release_date || '-'))}
                ${renderKV('简介摘要', esc(shortDesc))}
            </div>
        </div>
    `;
}

function renderImpacts(items = []) {
    if (!items.length) return '';
    return `
        <div class="unlink-impacts">
            ${items.map((it) => `
                <div class="unlink-impact-box ${esc(it.level || 'info')}">
                    <strong>${esc(it.title)}</strong>
                    <span>${esc(it.detail)}</span>
                </div>
            `).join('')}
        </div>
    `;
}

/**
 * 打开统一的解绑详情确认弹窗。
 * @param {Object} opts
 * @param {'track_album'|'album_release_mb'|'album_neodb'} opts.kind 关联类型
 * @param {Object} opts.row 当前关联行/对象数据
 * @param {Object} [opts.album] 可选，已加载的专辑实体
 * @param {Object} [opts.track] 可选，已加载的曲目实体
 * @param {Function} opts.onConfirm 确认解绑时执行的异步回调
 * @returns {Promise<boolean>} 是否已确认并完成解绑
 */
export function openUnlinkModal({ kind, row = {}, album: initialAlbum = null, track: initialTrack = null, onConfirm }) {
    const titleMap = {
        track_album: `确认解除曲目与专辑关联${row.id ? ` (#${row.id})` : ''}`,
        album_release_mb: `确认解除 MusicBrainz 绑定${row.id ? ` (#${row.id})` : ''}`,
        album_neodb: `确认解除 NeoDB 中文资料绑定${row.id ? ` (#${row.id})` : ''}`,
    };

    const root = document.getElementById('modalRoot');
    const backdrop = document.createElement('div');
    backdrop.className = 'modal-backdrop';
    backdrop.innerHTML = `
        <div class="modal-box unlink-modal-box">
            <div class="modal-header">
                <h3 class="drawer-title">${esc(titleMap[kind] || '确认解除关联')}</h3>
                <button class="icon-btn" data-act="cancel" title="关闭">×</button>
            </div>
            <div class="modal-body" id="unlinkModalBody">
                <div class="loading-state">正在加载关联双方详情与影响范围...</div>
            </div>
            <div class="modal-footer">
                <button class="btn" data-act="cancel">取消</button>
                <button class="btn btn-danger" data-act="confirm" disabled>确认解绑</button>
            </div>
        </div>
    `;
    root.appendChild(backdrop);

    const bodyEl = backdrop.querySelector('#unlinkModalBody');
    const confirmBtn = backdrop.querySelector('[data-act="confirm"]');
    let destroyed = false;

    const close = () => {
        destroyed = true;
        backdrop.remove();
    };

    const paintTrackAlbum = ({ album, track, otherAlbums, loadWarning }) => {
        const impacts = [];
        if (album && Number(album.sync_status) === 4) {
            impacts.push({
                level: 'danger',
                title: '专辑已锁定 (4 · 已锁定)',
                detail: '目标专辑处于锁定保护状态，解绑将破坏已核验的曲目编排，请确认是否有意修改。',
            });
        }
        if (Array.isArray(otherAlbums)) {
            if (otherAlbums.length === 0) {
                impacts.push({
                    level: 'warn',
                    title: '解绑后将变成孤儿曲目',
                    detail: `曲目 #${row.track_id} 目前仅关联本专辑 #${row.album_id}，解除后将不挂属任何专辑（可在「曲目 → 孤儿曲目」筛选找回并重新挂接）。`,
                });
            } else {
                const othersText = otherAlbums
                    .slice(0, 3)
                    .map((x) => `#${x.album_id} ${x.album_name || ''}`.trim())
                    .join('、');
                impacts.push({
                    level: 'info',
                    title: `该曲目仍关联其他 ${otherAlbums.length} 张专辑`,
                    detail: `解绑后仍保留关联：${othersText}${otherAlbums.length > 3 ? ' 等' : ''}。`,
                });
            }
        }
        impacts.push({
            level: 'info',
            title: '仅删除关联关系，不删除主数据',
            detail: '本操作只会移除 track_album 中的这一条关系记录，track / album 主记录与历史播放流水均完整保留。',
        });
        if (loadWarning) {
            impacts.push({ level: 'warn', title: '部分详情未能实时加载', detail: loadWarning });
        }

        const relMeta = `
            <div class="unlink-rel-bar">
                <span>关系记录 <strong>#${esc(row.id || '-')}</strong></span>
                <span>物理位置 <span class="code-inline">D${row.disc_number || 1}-${row.track_number || 0}</span></span>
                <span>MB Recording ID <span class="code-inline">${esc(row.mb_recording_id || '-')}</span></span>
            </div>
        `;

        bodyEl.innerHTML = `
            ${relMeta}
            <div class="unlink-compare-grid">
                ${renderAlbumCard(album, row)}
                <div class="unlink-divider" title="解除绑定">⇄</div>
                ${renderTrackCard(track, row)}
            </div>
            ${renderImpacts(impacts)}
        `;
    };

    const paintAlbumMB = ({ album, releaseMB, loadWarning }) => {
        const impacts = [];
        if (album && Number(album.sync_status) === 4) {
            impacts.push({
                level: 'danger',
                title: '专辑已锁定 (4 · 已锁定)',
                detail: '该专辑当前处于锁定保护状态，解除 MB 绑定可能影响已固化的发行元数据参考。',
            });
        }
        impacts.push({
            level: row.confirmed ? 'warn' : 'info',
            title: row.confirmed ? '解除的是「已确认」MB 绑定' : '解除的是候选 MB 绑定',
            detail: '仅删除 album_release_mb 关联记录；专辑主记录与 release_mb 发行缓存均保留，后续可重新绑定。',
        });
        if (loadWarning) {
            impacts.push({ level: 'warn', title: '部分详情未能实时加载', detail: loadWarning });
        }

        bodyEl.innerHTML = `
            <div class="unlink-compare-grid">
                ${renderAlbumCard(album, row)}
                <div class="unlink-divider" title="解除绑定">⇄</div>
                ${renderReleaseMBCard(releaseMB, row)}
            </div>
            ${renderImpacts(impacts)}
        `;
    };

    const paintAlbumNeoDB = ({ album, loadWarning }) => {
        const impacts = [
            {
                level: 'warn',
                title: '将移除本地 NeoDB 中文资料快照关联',
                detail: '解绑后专辑详情不再展示该条 NeoDB 资料，后续生成专辑音眸时也不会再注入其背景与社区评价；专辑主记录不受影响。',
            },
        ];
        if (loadWarning) {
            impacts.push({ level: 'warn', title: '部分详情未能实时加载', detail: loadWarning });
        }

        bodyEl.innerHTML = `
            <div class="unlink-compare-grid">
                ${renderAlbumCard(album, { album_id: album?.id || row.album_id })}
                <div class="unlink-divider" title="解除绑定">⇄</div>
                ${renderNeoDBCard(row)}
            </div>
            ${renderImpacts(impacts)}
        `;
    };

    const loadDetails = async () => {
        const warnings = [];
        try {
            if (kind === 'track_album') {
                const albumPromise = initialAlbum
                    ? Promise.resolve(initialAlbum)
                    : (row.album_id > 0 ? api.get(`/api/admin/albums/${row.album_id}`).catch(() => { warnings.push(`专辑 #${row.album_id} 详情加载失败`); return null; }) : Promise.resolve(null));
                const trackPromise = initialTrack
                    ? Promise.resolve(initialTrack)
                    : (row.track_id > 0 ? api.get(`/api/admin/tracks/${row.track_id}`).catch(() => { warnings.push(`曲目 #${row.track_id} 详情加载失败`); return null; }) : Promise.resolve(null));
                const linksPromise = row.track_id > 0
                    ? api.get('/api/admin/track-albums', { track_id: row.track_id, limit: 50 }).catch(() => { warnings.push('曲目其他关联检测失败'); return null; })
                    : Promise.resolve(null);

                const [album, track, linksRes] = await Promise.all([albumPromise, trackPromise, linksPromise]);
                if (destroyed) return;
                const otherAlbums = linksRes && Array.isArray(linksRes.items)
                    ? linksRes.items.filter((x) => Number(x.id) !== Number(row.id))
                    : null;
                paintTrackAlbum({ album, track, otherAlbums, loadWarning: warnings.join('；') });
            } else if (kind === 'album_release_mb') {
                const albumPromise = initialAlbum
                    ? Promise.resolve(initialAlbum)
                    : (row.album_id > 0 ? api.get(`/api/admin/albums/${row.album_id}`).catch(() => { warnings.push(`专辑 #${row.album_id} 详情加载失败`); return null; }) : Promise.resolve(null));
                const mbPromise = row.release_mb_id > 0
                    ? api.get(`/api/admin/release-mbs/${row.release_mb_id}`).catch(() => { warnings.push(`MB 缓存 #${row.release_mb_id} 详情加载失败`); return null; })
                    : Promise.resolve(null);
                const [album, releaseMB] = await Promise.all([albumPromise, mbPromise]);
                if (destroyed) return;
                paintAlbumMB({ album, releaseMB, loadWarning: warnings.join('；') });
            } else if (kind === 'album_neodb') {
                const album = initialAlbum
                    ? initialAlbum
                    : (row.album_id > 0 ? await api.get(`/api/admin/albums/${row.album_id}`).catch(() => { warnings.push(`专辑 #${row.album_id} 详情加载失败`); return null; }) : null);
                if (destroyed) return;
                paintAlbumNeoDB({ album, loadWarning: warnings.join('；') });
            }
        } finally {
            if (!destroyed) confirmBtn.disabled = false;
        }
    };

    return new Promise((resolve) => {
        backdrop.addEventListener('click', async (e) => {
            if (e.target === backdrop) {
                close();
                resolve(false);
                return;
            }
            const act = e.target.closest('[data-act]')?.dataset.act;
            if (!act) return;
            if (act === 'cancel') {
                close();
                resolve(false);
                return;
            }
            if (act === 'confirm') {
                confirmBtn.disabled = true;
                try {
                    if (onConfirm) await onConfirm();
                    close();
                    resolve(true);
                } catch {
                    if (!destroyed) confirmBtn.disabled = false;
                }
            }
        });

        loadDetails();
    });
}

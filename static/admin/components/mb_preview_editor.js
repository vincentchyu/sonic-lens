import { esc, mediaURL } from '../core/format.js';
import { mountRelationPicker } from './relation_picker.js';
import { RELEASE_TYPE_OPTIONS, renderSelectOptionsHTML } from '../core/enums.js';
import { withButtonBusy } from '../core/ui.js';

const RELEASE_TYPE_QUICK = ['album', 'ep', 'single', 'live', 'compilation', 'soundtrack'];

/**
 * 从完整的 MusicBrainz Release URL 或裸 UUID 中提取规范小写 UUID。
 */
export function extractMBID(raw) {
    const m = String(raw || '').trim().match(/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i);
    return m ? m[0].toLowerCase() : '';
}

/**
 * 统一的 MusicBrainz 精选预审、差异比对、草稿保存与自定义落库编辑器。
 * 供「待归因工单 (#/pending-albums/:id)」与「正式专辑工作台 (#/albums/:id?tab=mb)」共用。
 */
export function mountMBPreviewEditor(container, {
    preview,
    evidenceLabel = '监听源上报标题',
    pickAllEvLabel = '全选听歌记录曲名',
    applyLabel = '确认审核并落库数据',
    readOnly = false,
    initialCoverURL = '',
    onCoverChange = null,
    onSaveDraft = null,
    onApply = null,
    onForceRefresh = null,
    registerPicker = null,
} = {}) {
    if (!container) return;
    if (!preview) {
        container.innerHTML = '<section class="panel"><div class="empty-state">尚未生成差异预审快照，请先选择 MB 候选并点击「预审差异」。</div></section>';
        return;
    }

    const ap = preview.album_preview || {};
    const tp = preview.track_previews || [];
    const dis = readOnly ? 'disabled' : '';
    const diffCnt = tp.filter((t) => {
        const mb = String(t.mb_title || '').trim();
        const ev = String(t.evidence_title || '').trim();
        return Boolean(t.has_diff || (mb && ev && mb !== ev));
    }).length;
    const uid = `mbe_${Math.random().toString(36).slice(2, 8)}`;

    container.innerHTML = `
        <section class="panel">
            <div class="panel-header">
                <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;">
                    <h3 class="panel-title">专辑级元数据审核</h3>
                    <span class="chip ${diffCnt > 0 ? 'warn' : 'ok'}">${diffCnt > 0 ? `${diffCnt} 处曲目差异` : '曲目全部一致'}</span>
                    ${preview.mbid ? `<span class="code-inline">${esc(preview.mbid)}</span>` : ''}
                    ${readOnly ? '<span class="chip warn">只读（专辑已锁定）</span>' : ''}
                </div>
                ${onForceRefresh ? `<button type="button" class="btn btn-sm" id="${uid}_forceRefreshBtn" ${dis}>丢弃草稿并重算</button>` : ''}
            </div>
            <div class="form-grid" id="${uid}_albumForm">
                <div class="form-field"><label>专辑名</label><input class="input" id="${uid}_name" value="${esc(ap.name || '')}" ${dis} /></div>
                <div class="form-field"><label>版本说明 (album_subtitle)</label><input class="input" id="${uid}_subtitle" value="${esc(ap.album_subtitle || '')}" ${dis} /></div>
                <div class="form-field full">
                    <label>发行格式 (release_type)</label>
                    <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap;">
                        <select class="select" id="${uid}_releaseType" style="width:180px;" ${dis}>
                            ${renderSelectOptionsHTML(RELEASE_TYPE_OPTIONS, ap.release_type || '')}
                        </select>
                        ${RELEASE_TYPE_QUICK.map((rt) => `<button type="button" class="btn btn-sm" data-rt="${rt}" ${dis}>${rt}</button>`).join('')}
                        ${ap.evidence_release_type ? `<span class="form-hint">本地/来源: ${esc(ap.evidence_release_type)}</span>` : ''}
                        ${ap.mb_release_type ? `<span class="form-hint">MB: ${esc(ap.mb_release_type)}</span>` : ''}
                    </div>
                </div>
                <div class="form-field"><label>艺术家 (display_artist)</label><input class="input" id="${uid}_artist" value="${esc(ap.display_artist || ap.album_artist || '')}" ${dis} /></div>
                <div class="form-field"><label>流派 (genre)</label><div class="picker-slot" id="${uid}_genreSlot"></div>${ap.evidence_genre ? `<span class="form-hint">参考: ${esc(ap.evidence_genre)}</span>` : ''}</div>
                <div class="form-field"><label>发行日期</label><input class="input" id="${uid}_releaseDate" value="${esc(ap.release_date || '')}" ${dis} /></div>
                <div class="form-field"><label>原始发行日期</label><input class="input" id="${uid}_origReleaseDate" value="${esc(ap.original_release_date || '')}" ${dis} /></div>
                <div class="form-field"><label>国家/地区</label><input class="input" id="${uid}_country" value="${esc(ap.country || '')}" ${dis} /></div>
                <div class="form-field full">
                    <label>封面 URL (cover_art_url)</label>
                    <div style="display:flex;gap:10px;align-items:center;">
                        <div id="${uid}_coverPreviewWrap" style="width:44px;height:44px;flex-shrink:0;"></div>
                        <input class="input" id="${uid}_coverUrl" style="flex:1;" value="${esc(ap.cover_art_url || initialCoverURL || '')}" placeholder="https://... 或对象存储相对路径" ${dis} />
                    </div>
                </div>
            </div>
        </section>

        <section class="panel">
            <div class="panel-header">
                <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;">
                    <h3 class="panel-title">曲目列表差异比对与选用 (${tp.length})</h3>
                    <span class="chip ${diffCnt > 0 ? 'warn' : 'ok'}">${diffCnt > 0 ? `${diffCnt} 处差异` : '全部一致'}</span>
                </div>
                <div class="cell-actions">
                    <button type="button" class="btn btn-sm" id="${uid}_pickAllMB" ${dis}>全选 MB 规范曲名</button>
                    <button type="button" class="btn btn-sm" id="${uid}_pickAllEv" ${dis}>${esc(pickAllEvLabel)}</button>
                </div>
            </div>
            <div class="table-wrap" style="max-height:460px;">
                <table class="data-table">
                    <thead><tr><th style="width:110px;">CD/轨</th><th>MB 规范标题</th><th>${esc(evidenceLabel)}</th><th>选用落库标题</th><th>流派</th></tr></thead>
                    <tbody id="${uid}_trackBody">
                        ${tp.map((t, i) => {
                            const mb = String(t.mb_title || '').trim();
                            const ev = String(t.evidence_title || '').trim();
                            const hasDiff = Boolean(t.has_diff || (mb && ev && mb !== ev));
                            const chosen = String(t.title || t.mb_title || '').trim();
                            const mbPicked = Boolean(mb && chosen === mb);
                            const evPicked = Boolean(ev && chosen === ev && !mbPicked);
                            return `
                            <tr class="${hasDiff ? 'diff-row' : ''}">
                                <td class="cell-mono cell-nowrap">D${t.disc_number || 1}-${t.track_number || 0}${hasDiff ? ' <span class="chip warn" style="padding:1px 5px;font-size:10px;">差异</span>' : ''}</td>
                                <td><button type="button" class="btn btn-sm ${mbPicked && hasDiff ? 'btn-primary' : ''}" data-pick-idx="${i}" data-pick-val="${esc(t.mb_title || t.title || '')}" ${dis}>${esc(t.mb_title || '-')}</button></td>
                                <td>${t.evidence_title ? `<button type="button" class="btn btn-sm ${evPicked && hasDiff ? 'btn-primary' : ''}" data-pick-idx="${i}" data-pick-val="${esc(t.evidence_title)}" ${dis}>${esc(t.evidence_title)}</button>` : '<span class="form-hint">-</span>'}</td>
                                <td><input class="input" style="width:100%;" id="${uid}_trackTitle_${i}" value="${esc(t.title || t.mb_title || '')}" ${dis} /></td>
                                <td><input class="input" style="width:120px;" id="${uid}_trackGenre_${i}" value="${esc(t.genre || t.evidence_genre || '')}" ${dis} /></td>
                            </tr>`;
                        }).join('')}
                    </tbody>
                </table>
            </div>
            <div style="margin-top:14px;display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap;">
                <span class="form-hint">落库说明：<code>track.track</code> 存选用落库标题，<code>track_album.track</code>（冗余曲名）始终优先保留 MB 规范标题。</span>
                <div style="display:flex;gap:10px;">
                    ${onSaveDraft ? `<button type="button" class="btn" id="${uid}_saveDraftBtn" ${dis}>仅保存草稿</button>` : ''}
                    ${onApply ? `<button type="button" class="btn btn-primary" id="${uid}_applyBtn" ${dis}>${esc(readOnly ? '专辑已锁定（解锁后可应用）' : applyLabel)}</button>` : ''}
                </div>
            </div>
        </section>
    `;

    const coverInput = container.querySelector(`#${uid}_coverUrl`);
    const paintCover = (url) => {
        const wrap = container.querySelector(`#${uid}_coverPreviewWrap`);
        if (!wrap) return;
        const resolved = mediaURL(url);
        if (!resolved) {
            wrap.innerHTML = '<div style="width:44px;height:44px;border-radius:6px;border:1px solid var(--border);display:flex;align-items:center;justify-content:center;color:var(--text-dim);font-size:14px;">◎</div>';
            return;
        }
        const img = document.createElement('img');
        img.src = resolved;
        img.alt = 'cover preview';
        img.style.cssText = 'width:44px;height:44px;border-radius:6px;object-fit:cover;border:1px solid var(--border);';
        img.onerror = () => {
            wrap.innerHTML = '<div style="width:44px;height:44px;border-radius:6px;border:1px solid var(--border);display:flex;align-items:center;justify-content:center;color:var(--text-dim);font-size:11px;">失效</div>';
        };
        wrap.innerHTML = '';
        wrap.appendChild(img);
    };
    if (coverInput) {
        paintCover(coverInput.value.trim());
        coverInput.addEventListener('input', () => {
            const v = coverInput.value.trim();
            paintCover(v);
            onCoverChange?.(v);
        });
    }

    const genrePicker = mountRelationPicker(container.querySelector(`#${uid}_genreSlot`), {
        id: `${uid}_genre`,
        name: 'genre',
        relation: 'genre',
        value: ap.genre || '',
        allowCustom: true,
        disabled: readOnly,
    });
    if (typeof registerPicker === 'function') registerPicker(genrePicker);

    if (readOnly) return;

    container.querySelectorAll('[data-rt]').forEach((b) => {
        b.onclick = () => { container.querySelector(`#${uid}_releaseType`).value = b.dataset.rt; };
    });

    const syncHighlight = (idx) => {
        const tr = container.querySelectorAll(`#${uid}_trackBody tr`)[idx];
        if (!tr || !tr.classList.contains('diff-row')) return;
        const chosen = (container.querySelector(`#${uid}_trackTitle_${idx}`)?.value || '').trim();
        let matchedFirst = false;
        tr.querySelectorAll('[data-pick-idx]').forEach((btn) => {
            const isMatch = Boolean(chosen && (btn.dataset.pickVal || '').trim() === chosen && !matchedFirst);
            btn.classList.toggle('btn-primary', isMatch);
            if (isMatch) matchedFirst = true;
        });
    };

    container.querySelector(`#${uid}_pickAllMB`)?.addEventListener('click', () => {
        tp.forEach((t, i) => {
            container.querySelector(`#${uid}_trackTitle_${i}`).value = t.mb_title || t.title || '';
            syncHighlight(i);
        });
    });
    container.querySelector(`#${uid}_pickAllEv`)?.addEventListener('click', () => {
        tp.forEach((t, i) => {
            if (t.evidence_title) container.querySelector(`#${uid}_trackTitle_${i}`).value = t.evidence_title;
            syncHighlight(i);
        });
    });
    container.querySelector(`#${uid}_trackBody`)?.addEventListener('click', (e) => {
        const b = e.target.closest('[data-pick-idx]');
        if (!b || b.disabled) return;
        const idx = Number(b.dataset.pickIdx);
        container.querySelector(`#${uid}_trackTitle_${idx}`).value = b.dataset.pickVal;
        syncHighlight(idx);
    });

    const collectPayload = () => {
        const artistVal = container.querySelector(`#${uid}_artist`).value.trim();
        const genreVal = container.querySelector(`#${uid}_genre`)?.value.trim() || '';
        const coverVal = container.querySelector(`#${uid}_coverUrl`)?.value.trim() || ap.cover_art_url || '';
        return {
            release_mb_id: preview.release_mb_id || 0,
            mbid: preview.mbid || '',
            manual_album: {
                name: container.querySelector(`#${uid}_name`).value.trim(),
                album_subtitle: container.querySelector(`#${uid}_subtitle`).value.trim(),
                release_type: container.querySelector(`#${uid}_releaseType`).value.trim(),
                album_artist: artistVal,
                display_artist: artistVal,
                genre: genreVal,
                release_date: container.querySelector(`#${uid}_releaseDate`).value.trim(),
                original_release_date: container.querySelector(`#${uid}_origReleaseDate`).value.trim(),
                country: container.querySelector(`#${uid}_country`).value.trim(),
                status: ap.status || '',
                packaging: ap.packaging || '',
                barcode: ap.barcode || '',
                cover_art_url: coverVal,
            },
            manual_tracks: tp.map((t, i) => ({
                disc_number: t.disc_number || 1,
                track_number: t.track_number || (i + 1),
                title: container.querySelector(`#${uid}_trackTitle_${i}`).value.trim(),
                mb_title: t.mb_title || '',
                artist: t.artist || artistVal,
                genre: container.querySelector(`#${uid}_trackGenre_${i}`).value.trim(),
                duration: t.duration || 0,
                composer: t.composer || '',
                music_brainz_id: t.music_brainz_id || '',
                evidence_titles: t.evidence_titles || [],
            })),
        };
    };

    const buildUpdatedDraft = (payload) => {
        const updatedTracks = tp.map((t, i) => {
            const mt = payload.manual_tracks[i] || {};
            return {
                ...t,
                title: mt.title ?? t.title,
                genre: mt.genre ?? t.genre,
            };
        });
        return {
            ...preview,
            album_preview: {
                ...ap,
                name: payload.manual_album.name,
                album_subtitle: payload.manual_album.album_subtitle,
                release_type: payload.manual_album.release_type,
                album_artist: payload.manual_album.album_artist,
                display_artist: payload.manual_album.display_artist,
                genre: payload.manual_album.genre,
                release_date: payload.manual_album.release_date,
                original_release_date: payload.manual_album.original_release_date,
                country: payload.manual_album.country,
                cover_art_url: payload.manual_album.cover_art_url,
            },
            track_previews: updatedTracks,
            suggested_input: payload,
        };
    };

    container.querySelector(`#${uid}_saveDraftBtn`)?.addEventListener('click', async (e) => {
        await withButtonBusy(e.currentTarget, '保存中...', async () => {
            const payload = collectPayload();
            await onSaveDraft(payload, buildUpdatedDraft(payload));
        });
    });
    container.querySelector(`#${uid}_applyBtn`)?.addEventListener('click', async (e) => {
        await withButtonBusy(e.currentTarget, '落库中...', async () => {
            await onApply(collectPayload());
        });
    });
    container.querySelector(`#${uid}_forceRefreshBtn`)?.addEventListener('click', async (e) => {
        await withButtonBusy(e.currentTarget, '重算中...', async () => {
            await onForceRefresh();
        });
    });
}

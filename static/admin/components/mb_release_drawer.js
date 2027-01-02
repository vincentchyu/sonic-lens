import {esc, prettyJSON} from '../core/format.js';
import {showToast} from './toast.js';
import {openJSONDrawer} from './edit_drawer.js';

const fmtMs = (ms) => {
    const n = Number(ms || 0);
    if (!n) return '-';
    const sec = Math.round(n / 1000);
    return `${Math.floor(sec / 60)}:${String(sec % 60).padStart(2, '0')}`;
};

export function openMBReleaseVisualDrawer(full, {
    titleFallback,
    onLoadCached,
    onFetchDetail,
    onLink,
    onLinkAndPreview,
    isBound = false,
    readOnly = false,
} = {}) {
    const rootEl = document.getElementById('drawerRoot');
    rootEl.innerHTML = '';
    const backdrop = document.createElement('div');
    backdrop.className = 'drawer-backdrop';
    rootEl.appendChild(backdrop);

    let current = full;
    let boundState = Boolean(isBound);
    let fromCache = Boolean(full?.from_cache);
    let cacheChecked = false;

    const render = () => {
        let parsed = null;
        try {
            parsed = JSON.parse(current?.json_data || '{}');
        } catch {
            parsed = null;
        }
        const mbid = current?.mbid || parsed?.id || '';
        const hasValidObject = parsed && typeof parsed === 'object' && !Array.isArray(parsed) && Object.keys(parsed).length > 0;
        if (!hasValidObject && !onFetchDetail) {
            backdrop.remove();
            openJSONDrawer({
                title: titleFallback || `MB 候选缓存 ${current?.id ? `#${current.id}` : (mbid ? `(${mbid})` : '')}`.trim(),
                data: current?.json_data || '{}',
            });
            return;
        }

        const safeParsed = hasValidObject ? parsed : {};
        const artistCredit = Array.isArray(safeParsed['artist-credit'])
            ? safeParsed['artist-credit'].map((a) => `${a.name || a.artist?.name || ''}${a.joinphrase || ''}`).join('')
            : '';
        const labels = Array.isArray(safeParsed['label-info'])
            ? safeParsed['label-info'].map((li) => `${li.label?.name || ''}${li['catalog-number'] ? ` (${li['catalog-number']})` : ''}`).filter(Boolean).join(' / ')
            : '';
        const mediaList = Array.isArray(safeParsed.media) ? safeParsed.media : [];
        const totalTracks = mediaList.reduce((sum, m) => sum + (Array.isArray(m.tracks) ? m.tracks.length : 0), 0);
        const headerTitle = safeParsed.title || current?.name || mbid || titleFallback || 'MB 候选详情';

        const fetchBtnHTML = onFetchDetail && mbid
            ? `<button class="btn btn-sm ${totalTracks === 0 ? 'btn-primary' : ''}" data-act="fetch-detail" data-force-refresh="${totalTracks === 0 ? '0' : '1'}">${totalTracks === 0 ? '拉取完整曲目详情' : '刷新 MB 详情'}</button>`
            : '';
        const cacheBadgeHTML = fromCache ? ' · <span class="chip ok">已读 Redis 缓存</span>' : '';

        const mediaHTML = mediaList.length === 0
            ? `<div class="empty-state">
                <div>当前缓存不含碟片曲目列表</div>
                ${onFetchDetail && mbid ? '<div style="margin-top:10px;"><button class="btn btn-primary btn-sm" data-act="fetch-detail">从 MusicBrainz 拉取完整曲目列表</button></div>' : ''}
            </div>`
            : mediaList.map((m, idx) => {
                const tracks = Array.isArray(m.tracks) ? m.tracks : [];
                return `
                    <div class="disc-group">
                        <div class="disc-header">Disc ${m.position || (idx + 1)} ${m.format ? `· ${esc(m.format)}` : ''}（${tracks.length} 首）</div>
                        ${tracks.length === 0 ? `
                            <div class="empty-state" style="padding:18px 12px;">
                                <div>该碟片暂无曲目明细（当前仅为搜索摘要数据）</div>
                                ${onFetchDetail && mbid ? '<div style="margin-top:10px;"><button class="btn btn-primary btn-sm" data-act="fetch-detail">从 MusicBrainz 拉取完整曲目列表</button></div>' : ''}
                            </div>
                        ` : `
                            <div class="table-wrap">
                                <table class="data-table">
                                    <thead><tr><th style="width:52px;">轨号</th><th>曲名</th><th style="width:72px;">时长</th><th>Recording ID</th></tr></thead>
                                    <tbody>
                                        ${tracks.map((tr) => `
                                            <tr>
                                                <td class="cell-mono">${esc(tr.number || tr.position || '-')}</td>
                                                <td><strong>${esc(tr.title || tr.recording?.title || '-')}</strong></td>
                                                <td class="cell-mono">${fmtMs(tr.length || tr.recording?.length)}</td>
                                                <td class="cell-mono">${esc(tr.recording?.id || '-')}</td>
                                            </tr>
                                        `).join('')}
                                    </tbody>
                                </table>
                            </div>
                        `}
                    </div>
                `;
            }).join('');

        backdrop.innerHTML = `
            <div class="drawer-panel wide">
                <div class="drawer-header">
                    <div>
                        <h3 class="drawer-title">${esc(headerTitle)}</h3>
                        <div class="form-hint">${artistCredit ? `${esc(artistCredit)}` : ''}${mbid ? `${artistCredit ? ' · ' : ''}MBID <span class="code-inline">${esc(mbid)}</span> · <a class="fk-link" href="https://musicbrainz.org/release/${encodeURIComponent(mbid)}" target="_blank" rel="noopener">↗ 在 MusicBrainz 打开</a>` : ''}${cacheBadgeHTML}</div>
                    </div>
                    <div style="display:flex;align-items:center;gap:8px;flex-shrink:0;">
                        ${fetchBtnHTML}
                        <button class="icon-btn" data-act="close" title="关闭">×</button>
                    </div>
                </div>
                <div class="drawer-body">
                    <div class="kv-grid">
                        <div class="kv-item"><span class="kv-label">发行日期 (date)</span><span class="kv-value">${esc(safeParsed.date || '-')}</span></div>
                        <div class="kv-item"><span class="kv-label">国家/地区 (country)</span><span class="kv-value">${esc(safeParsed.country || '-')}</span></div>
                        <div class="kv-item"><span class="kv-label">发行状态 (status)</span><span class="kv-value">${esc(safeParsed.status || '-')}</span></div>
                        <div class="kv-item"><span class="kv-label">包装形式 (packaging)</span><span class="kv-value">${esc(safeParsed.packaging || '-')}</span></div>
                        <div class="kv-item"><span class="kv-label">条形码 (barcode)</span><span class="kv-value cell-mono">${esc(safeParsed.barcode || '-')}</span></div>
                        <div class="kv-item"><span class="kv-label">厂牌 / 目录号</span><span class="kv-value">${esc(labels || '-')}</span></div>
                        <div class="kv-item"><span class="kv-label">发行类型 / 消歧</span><span class="kv-value">${esc(safeParsed.disambiguation || safeParsed['release-group']?.['primary-type'] || '-')}</span></div>
                        <div class="kv-item"><span class="kv-label">匹配分 (score)</span><span class="kv-value cell-mono">${esc(safeParsed.score ?? '-')}</span></div>
                    </div>
                    ${mediaHTML}
                    <details style="margin-top:14px;">
                        <summary class="form-hint" style="cursor:pointer;">展开原始 MusicBrainz JSON（排障用）</summary>
                        <pre class="diff-preview" style="margin-top:8px;">${esc(prettyJSON(current?.json_data || '{}'))}</pre>
                    </details>
                </div>
                <div class="drawer-footer">
                    ${onLink ? `<button class="btn" data-act="link-release" ${(readOnly || boundState) ? 'disabled' : ''}>${boundState ? '✓ 已绑定' : '绑定此版本'}</button>` : ''}
                    ${onLinkAndPreview ? `<button class="btn btn-primary" data-act="link-preview" ${readOnly ? 'disabled' : ''}>${boundState ? '预审差异' : '绑定并预审'}</button>` : ''}
                    <button class="btn" data-act="close">关闭</button>
                </div>
            </div>
        `;
    };

    let fetching = false;
    backdrop.addEventListener('click', async (ev) => {
        if (ev.target === backdrop || ev.target.closest('[data-act="close"]')) {
            backdrop.remove();
            return;
        }
        const fetchBtn = ev.target.closest('[data-act="fetch-detail"]');
        if (fetchBtn && onFetchDetail && !fetching) {
            const forceRefresh = fetchBtn.dataset.forceRefresh === '1';
            fetching = true;
            const prevBtns = backdrop.querySelectorAll('[data-act="fetch-detail"]');
            prevBtns.forEach((b) => {
                b.disabled = true;
                b.textContent = '拉取中...';
            });
            try {
                const updated = await onFetchDetail(current, forceRefresh);
                if (updated && typeof updated === 'object' && updated.json_data) {
                    current = updated;
                    fromCache = Boolean(updated.from_cache);
                    showToast(fromCache ? '已从 Redis 缓存读取曲目详情' : '已拉取完整 MusicBrainz 曲目详情', 'ok');
                } else {
                    showToast('未获取到有效曲目详情数据', 'warn');
                }
            } catch (err) {
                showToast(`拉取详情失败：${err?.message || err}`, 'error');
            } finally {
                fetching = false;
                if (backdrop.isConnected) render();
            }
            return;
        }
        const linkBtn = ev.target.closest('[data-act="link-release"]');
        if (linkBtn && onLink && !linkBtn.disabled && !fetching) {
            fetching = true;
            linkBtn.disabled = true;
            linkBtn.textContent = '绑定中...';
            try {
                await onLink(current);
                boundState = true;
                render();
            } catch (err) {
                showToast(`绑定失败：${err?.message || err}`, 'error');
                render();
            } finally {
                fetching = false;
            }
            return;
        }
        const linkPreviewBtn = ev.target.closest('[data-act="link-preview"]');
        if (linkPreviewBtn && onLinkAndPreview && !linkPreviewBtn.disabled && !fetching) {
            fetching = true;
            linkPreviewBtn.disabled = true;
            linkPreviewBtn.textContent = '处理中...';
            try {
                await onLinkAndPreview(current);
                backdrop.remove();
            } catch (err) {
                showToast(`绑定并预审失败：${err?.message || err}`, 'error');
                render();
            } finally {
                fetching = false;
            }
        }
    });

    render();

    // 若当前仅为搜索摘要（无曲目明细），静默尝试命中 Redis 7 天缓存；未命中不自动请求外部 API。
    if (!cacheChecked && onLoadCached) {
        cacheChecked = true;
        let parsed = null;
        try {
            parsed = JSON.parse(current?.json_data || '{}');
        } catch {
            parsed = null;
        }
        const mediaList = Array.isArray(parsed?.media) ? parsed.media : [];
        const totalTracks = mediaList.reduce((sum, m) => sum + (Array.isArray(m.tracks) ? m.tracks.length : 0), 0);
        const mbid = current?.mbid || parsed?.id || '';
        if (totalTracks === 0 && mbid) {
            Promise.resolve(onLoadCached(current))
                .then((cached) => {
                    if (!backdrop.isConnected || fetching) return;
                    if (cached && typeof cached === 'object' && cached.json_data) {
                        current = cached;
                        fromCache = Boolean(cached.from_cache);
                        render();
                    }
                })
                .catch(() => {
                });
        }
    }
}

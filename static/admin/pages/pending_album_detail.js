import { api } from '../core/api.js';
import { navigate } from '../core/router.js';
import { esc, fmtTime, prettyJSON, mediaURL, pendingWorkStatusMeta } from '../core/format.js';
import { openJSONDrawer } from '../components/edit_drawer.js';
import { openMBReleaseVisualDrawer } from '../components/mb_release_drawer.js';
import { extractMBID, mountMBPreviewEditor } from '../components/mb_preview_editor.js';
import { showToast } from '../components/toast.js';
import { withButtonBusy } from '../core/ui.js';
import { mountRelationPicker } from '../components/relation_picker.js';
import { RELEASE_TYPE_OPTIONS, renderSelectOptionsHTML } from '../core/enums.js';

export async function renderPendingAlbumDetail(root, ctx) {
    const workItemId = Number(ctx.id);
    if (!workItemId) { root.innerHTML = '<div class="empty-state">无效的工单 ID</div>'; return; }

    const state = {
        tab: ctx.params.tab || 'workspace',
        detail: null,
        candidates: [],
        candidatesCached: false,
        candidatesCachedAt: '',
        preview: null,
        coverArtURL: '',
        staleDismissed: false,
        tabPickers: [],
    };

    const extractDraftCoverURL = (wi) => {
        if (state.preview?.album_preview?.cover_art_url) return state.preview.album_preview.cover_art_url;
        if (state.preview?.suggested_input?.manual_album?.cover_art_url) return state.preview.suggested_input.manual_album.cover_art_url;
        const raw = wi?.staging_draft_json;
        if (!raw) return '';
        try {
            const parsed = JSON.parse(raw);
            return parsed?.album_preview?.cover_art_url
                || parsed?.suggested_input?.manual_album?.cover_art_url
                || '';
        } catch {
            return '';
        }
    };

    const resolveFallbackCoverURL = async (wi) => {
        const direct = extractDraftCoverURL(wi);
        if (direct) return direct;
        if (wi?.resolved_album_id > 0) {
            try {
                const album = await api.get(`/api/admin/albums/${wi.resolved_album_id}`);
                if (album?.cover_art_url) return album.cover_art_url;
            } catch { /* noop */ }
        }
        const artist = wi?.album_artist || wi?.artist || '';
        const albumName = wi?.album || '';
        if (artist && albumName) {
            try {
                const res = await api.get('/api/artwork/resolve', { artist, album: albumName });
                if (res?.url) return res.url;
                if (res?.cover_art_url) return res.cover_art_url;
            } catch { /* noop */ }
        }
        return '';
    };

    const applyHeroCover = (url) => {
        const hero = root.querySelector('#padHeroCoverWrap');
        if (!hero) return;
        const finalURL = mediaURL(url);
        if (!finalURL) {
            hero.innerHTML = '<div class="entity-cover">⚑</div>';
            return;
        }
        const img = document.createElement('img');
        img.className = 'entity-cover';
        img.src = finalURL;
        img.alt = state.detail?.work_item?.album || 'album cover';
        img.onerror = () => { hero.innerHTML = '<div class="entity-cover">⚑</div>'; };
        hero.innerHTML = '';
        hero.appendChild(img);
    };

    const cleanupTabPickers = () => {
        state.tabPickers.forEach((p) => p?.destroy?.());
        state.tabPickers = [];
    };

    const load = async () => {
        cleanupTabPickers();
        const detail = await api.get(`/api/pending-albums/work-items/${workItemId}`);
        state.detail = detail;
        const wi = detail.work_item || detail;
        const isTerminal = wi.status === 'completed' || wi.resolved_album_id > 0;
        if (!isTerminal) {
            try {
                const cachedRes = await api.get(`/api/pending-albums/work-items/${workItemId}/musicbrainz/candidates`, { cache_only: 1 });
                if (cachedRes && cachedRes.cached && Array.isArray(cachedRes.candidates)) {
                    state.candidates = cachedRes.candidates;
                    state.candidatesCached = true;
                    state.candidatesCachedAt = cachedRes.cached_at || '';
                } else {
                    state.candidates = [];
                    state.candidatesCached = false;
                    state.candidatesCachedAt = '';
                }
            } catch {
                // 缓存静默读取失败不阻塞工单打开
            }
        }
        ctx.setBreadcrumb([
            { label: '待归因专辑工作台', href: '#/pending-albums' },
            { label: `${wi.album_artist || wi.artist || ''} · ${wi.album || ''} (#${wi.id})` },
        ]);
        state.coverArtURL = extractDraftCoverURL(wi);
        renderShell();
        renderActiveTab();
        if (!state.coverArtURL) {
            resolveFallbackCoverURL(wi).then((url) => {
                if (url && !state.coverArtURL) {
                    state.coverArtURL = url;
                    applyHeroCover(url);
                }
            });
        }
    };

    const renderShell = () => {
        const d = state.detail;
        const wi = d.work_item || d;
        const st = pendingWorkStatusMeta(wi.status);
        const isTerminal = wi.status === 'completed' || wi.resolved_album_id > 0;
        const showStale = !isTerminal && Boolean(d.context_stale) && !state.staleDismissed;

        root.innerHTML = `
            <div class="entity-hero">
                <div class="entity-hero-left">
                    <div id="padHeroCoverWrap"><div class="entity-cover">⚑</div></div>
                    <div class="entity-meta">
                        <h1 class="entity-title">
                            ${esc(wi.album || '-')}
                            ${wi.album_subtitle ? `<span class="chip accent">${esc(wi.album_subtitle)}</span>` : ''}
                        </h1>
                        <div class="entity-subtitle">${esc(wi.album_artist || wi.artist || '-')} · 工单 #${wi.id} · 更新于 ${fmtTime(wi.updated_at)}</div>
                        <div class="entity-pills">
                            <span class="chip ${st.cls}" title="${esc(st.desc)}">${esc(st.text)}</span>
                            ${wi.selected_mbid ? `<span class="code-inline">MBID: ${esc(wi.selected_mbid)}</span>` : '<span class="chip">未绑定 MBID</span>'}
                            ${wi.resolved_album_id > 0 ? `<a class="fk-link" href="#/albums/${wi.resolved_album_id}">已生成专辑 #${wi.resolved_album_id} →</a>` : ''}
                            <span class="chip">流水 ${(d.play_records || []).length}</span>
                            <span class="chip accent">点赞 ${(d.favorite_events || []).length}</span>
                        </div>
                    </div>
                </div>
                <div class="entity-actions">
                    <button class="btn" id="padBackBtn">← 返回工作台</button>
                    ${isTerminal
                        ? (wi.resolved_album_id > 0 ? `<a class="btn btn-primary" href="#/albums/${wi.resolved_album_id}">前往专辑工作台 →</a>` : '')
                        : `<button class="btn" id="padRefreshCtxBtn">刷新冻结上下文</button><button class="btn" id="padResetBtn">重置为待处理</button>`}
                </div>
            </div>

            ${isTerminal ? `
                <div class="alert-banner" style="border-color:rgba(52,211,153,0.4);background:var(--ok-soft);color:var(--ok);">
                    <span>此工单已深度维护完成（终态只读归档），不可修改或重置；如需继续维护元数据、曲目、NeoDB 或音眸，请前往对应专辑工作台。</span>
                    ${wi.resolved_album_id > 0 ? `<a class="btn btn-sm btn-primary" href="#/albums/${wi.resolved_album_id}">→ 专辑 #${wi.resolved_album_id}</a>` : ''}
                </div>
            ` : ''}

            ${showStale ? `
                <div class="alert-banner">
                    <div>
                        <strong>冻结上下文已变化 (context_stale)</strong>
                        <div style="font-size:12px;margin-top:2px;">实时播放流水或点赞事件已新增，建议先刷新冻结上下文再做维护。</div>
                    </div>
                    <div style="display:flex;gap:8px;flex-shrink:0;">
                        <button class="btn btn-sm btn-primary" id="padBannerRefresh">刷新冻结上下文</button>
                        <button class="btn btn-sm" id="padBannerDismiss">继续使用冻结</button>
                    </div>
                </div>
            ` : ''}

            ${wi.last_error ? `<div class="alert-banner" style="border-color:rgba(248,113,113,0.4);background:var(--danger-soft);color:var(--danger);"><span>最近错误：${esc(wi.last_error)}</span></div>` : ''}

            <div class="segmented-tabs" id="padTabs">
                <button class="seg-btn ${state.tab === 'workspace' ? 'active' : ''}" data-tab="workspace">${isTerminal ? '上下文与流水 (只读)' : '工作台 (上下文 + MB 候选)'}</button>
                ${isTerminal ? '' : `
                <button class="seg-btn ${state.tab === 'diff' ? 'active' : ''}" data-tab="diff">预审差异与落库${state.preview ? ` (${state.preview.diff_track_count || 0})` : ''}</button>
                <button class="seg-btn ${state.tab === 'manual' ? 'active' : ''}" data-tab="manual">手动维护 (专辑+曲目)</button>`}
                <button class="seg-btn ${state.tab === 'ops' ? 'active' : ''}" data-tab="ops">底层草稿${isTerminal ? ' (只读)' : '与状态'}</button>
            </div>
            <div id="padTabBody"></div>
        `;

        root.querySelector('#padBackBtn').onclick = () => navigate('/pending-albums');
        applyHeroCover(state.coverArtURL || extractDraftCoverURL(wi));
        const doRefresh = async () => {
            await api.post(`/api/pending-albums/work-items/${workItemId}/refresh-context`);
            state.staleDismissed = false;
            showToast('冻结上下文已刷新', 'ok');
            load();
        };
        root.querySelector('#padRefreshCtxBtn')?.addEventListener('click', doRefresh);
        root.querySelector('#padBannerRefresh')?.addEventListener('click', doRefresh);
        root.querySelector('#padBannerDismiss')?.addEventListener('click', () => { state.staleDismissed = true; renderShell(); renderActiveTab(); });
        root.querySelector('#padResetBtn')?.addEventListener('click', async () => {
            await api.post(`/api/admin/pending-work-items/${workItemId}/reset`);
            showToast('工单已重置为待处理', 'ok');
            load();
        });
        root.querySelectorAll('#padTabs .seg-btn').forEach((btn) => {
            btn.onclick = () => {
                state.tab = btn.dataset.tab;
                root.querySelectorAll('#padTabs .seg-btn').forEach((b) => b.classList.toggle('active', b.dataset.tab === state.tab));
                renderActiveTab();
            };
        });
    };

    const renderActiveTab = () => {
        cleanupTabPickers();
        const body = root.querySelector('#padTabBody');
        if (state.tab === 'workspace') renderWorkspaceTab(body);
        else if (state.tab === 'diff') renderDiffTab(body);
        else if (state.tab === 'manual') renderManualTab(body);
        else renderOpsTab(body);
    };

    const renderWorkspaceTab = (body) => {
        const d = state.detail;
        const wi = d.work_item || d;
        const tracks = d.context_tracks || [];
        const plays = d.play_records || [];
        const favs = d.favorite_events || [];

        body.innerHTML = `
            <div class="split-grid">
                <div>
                    <section class="panel">
                        <div class="panel-header"><h3 class="panel-title">上下文曲目摘要 (${tracks.length})</h3></div>
                        <div class="table-wrap"><table class="data-table"><thead><tr><th>曲目</th><th>播放</th><th>点赞</th><th>来源</th></tr></thead><tbody>
                            ${tracks.length === 0 ? '<tr><td colspan="4" class="empty-state">暂无上下文曲目</td></tr>' : tracks.map((t) => `
                                <tr>
                                    <td><strong>${esc(t.track)}</strong></td>
                                    <td class="cell-mono">${t.play_record_count || 0}</td>
                                    <td class="cell-mono">${t.favorite_count || 0}</td>
                                    <td>${(t.sources || []).map((s) => `<span class="chip">${esc(s)}</span>`).join(' ')}</td>
                                </tr>
                            `).join('')}
                        </tbody></table></div>
                    </section>
                    <section class="panel">
                        <div class="panel-header"><h3 class="panel-title">关联播放流水 (${plays.length})</h3></div>
                        <div class="table-wrap"><table class="data-table"><thead><tr><th>ID</th><th>播放时间</th><th>曲目</th><th>来源</th></tr></thead><tbody>
                            ${plays.length === 0 ? '<tr><td colspan="4" class="empty-state">暂无流水</td></tr>' : plays.map((r) => `
                                <tr><td class="cell-mono"><a class="fk-link" href="#/play-records?id=${r.id}">#${r.id}</a></td><td class="cell-time">${fmtTime(r.play_time)}</td><td>${esc(r.track)}</td><td>${esc(r.source)}</td></tr>
                            `).join('')}
                        </tbody></table></div>
                    </section>
                    <section class="panel">
                        <div class="panel-header"><h3 class="panel-title">关联点赞事件 (${favs.length})</h3></div>
                        <div class="table-wrap"><table class="data-table"><thead><tr><th>ID</th><th>平台</th><th>曲目</th><th>意图</th></tr></thead><tbody>
                            ${favs.length === 0 ? '<tr><td colspan="4" class="empty-state">暂无点赞事件</td></tr>' : favs.map((r) => `
                                <tr><td class="cell-mono"><a class="fk-link" href="#/favorite-events?id=${r.id}">#${r.id}</a></td><td>${esc(r.source)}</td><td>${esc(r.track)}</td><td>${r.provider_favorite ? '<span class="chip accent">收藏</span>' : '<span class="chip">取消</span>'}</td></tr>
                            `).join('')}
                        </tbody></table></div>
                    </section>
                </div>

                <div>
                    <section class="panel">
                        <div class="panel-header">
                            <h3 class="panel-title">MusicBrainz 候选与精选维护${(wi.status === 'completed' || wi.resolved_album_id > 0) ? ' (只读归档)' : ''}</h3>
                            ${(wi.status === 'completed' || wi.resolved_album_id > 0) ? '' : `<button class="btn btn-primary btn-sm" id="padSearchMBBtn">${state.candidates.length > 0 ? '重新搜索' : '搜索候选'}</button>`}
                        </div>
                        <div class="form-hint" style="margin-bottom:10px;display:flex;align-items:center;gap:8px;flex-wrap:wrap;">
                            <span>当前选中：${wi.selected_mbid ? `<span class="code-inline">${esc(wi.selected_mbid)}</span> <a class="fk-link" href="https://musicbrainz.org/release/${encodeURIComponent(wi.selected_mbid)}" target="_blank" rel="noopener">↗ MB 原页</a>` : '尚未选择候选版本'}</span>
                            ${state.candidatesCached ? `<span class="chip info">已复用缓存${state.candidatesCachedAt ? ` · ${fmtTime(state.candidatesCachedAt)}` : ''}</span>` : ''}
                        </div>
                        ${(wi.status === 'completed' || wi.resolved_album_id > 0) ? `
                            <div class="form-hint">工单已落库归档，如需查看或重新调整 MusicBrainz 绑定，请前往 <a href="#/albums/${wi.resolved_album_id}?tab=mb">专辑 #${wi.resolved_album_id} 工作台 →</a></div>
                        ` : `
                        <div style="margin-bottom:12px;padding:10px;border-radius:8px;background:var(--bg-surface-2);border:1px solid var(--border);display:flex;gap:8px;flex-wrap:wrap;align-items:center;">
                            <input class="input" id="padManualMBIDInput" style="flex:1;min-width:210px;" placeholder="粘贴 MBID 或 https://musicbrainz.org/release/..." autocomplete="off" />
                            <button class="btn btn-sm" id="padManualMBLinkBtn">绑定</button>
                            <button class="btn btn-sm btn-primary" id="padManualMBPreviewBtn">绑定并预审</button>
                        </div>
                        <div id="padMBCandList">
                            ${state.candidates.length === 0
                                ? '<div class="empty-state">点击「搜索候选」检索 MusicBrainz 发行版</div>'
                                : state.candidates.map((c, idx) => `
                                    <div class="cand-card ${wi.selected_mbid === c.mbid ? 'active' : ''}" data-mb-id="${c.id}" data-mbid="${esc(c.mbid)}">
                                        <div class="cand-title">${esc(c.name || c.title || c.mbid)}</div>
                                        <div class="cand-meta"><span class="code-inline">${esc(c.mbid)}</span><span>候选 #${idx + 1}</span></div>
                                        <div class="cell-actions">
                                            <button class="btn btn-sm" data-mb-act="link">绑定此版本</button>
                                            <button class="btn btn-sm btn-primary" data-mb-act="preview">预审差异</button>
                                            <button class="btn btn-sm" data-mb-act="json">查看详情</button>
                                            <a class="btn btn-sm" href="https://musicbrainz.org/release/${encodeURIComponent(c.mbid)}" target="_blank" rel="noopener">↗ MB 原页</a>
                                        </div>
                                    </div>
                                `).join('')}
                        </div>
                        <div style="margin-top:12px;padding-top:12px;border-top:1px solid var(--border);display:flex;gap:8px;flex-wrap:wrap;">
                            <button class="btn btn-primary" id="padDeepPreviewBtn">预审 MusicBrainz 差异并维护</button>
                        </div>`}
                    </section>
                </div>
            </div>
        `;

        if (wi.status === 'completed' || wi.resolved_album_id > 0) return;

        const manualInput = body.querySelector('#padManualMBIDInput');
        body.querySelector('#padManualMBLinkBtn')?.addEventListener('click', async (e) => {
            const mbid = extractMBID(manualInput?.value);
            if (!mbid) {
                showToast('请输入有效的 MusicBrainz Release URL 或 UUID', 'warn');
                manualInput?.focus();
                return;
            }
            await withButtonBusy(e.currentTarget, '绑定中...', async () => {
                await api.post(`/api/pending-albums/work-items/${workItemId}/musicbrainz/link`, { release_mb_id: 0, mbid });
                showToast(`已绑定手动 MBID：${mbid}`, 'ok');
                load();
            });
        });
        body.querySelector('#padManualMBPreviewBtn')?.addEventListener('click', async (e) => {
            const mbid = extractMBID(manualInput?.value);
            if (!mbid) {
                showToast('请输入有效的 MusicBrainz Release URL 或 UUID', 'warn');
                manualInput?.focus();
                return;
            }
            await withButtonBusy(e.currentTarget, '正在拉取预审...', async () => {
                await api.post(`/api/pending-albums/work-items/${workItemId}/musicbrainz/link`, { release_mb_id: 0, mbid });
                await runPreview(0, mbid, null);
            });
        });
        manualInput?.addEventListener('keydown', (e) => {
            if (e.key === 'Enter') {
                e.preventDefault();
                body.querySelector('#padManualMBPreviewBtn')?.click();
            }
        });

        body.querySelector('#padSearchMBBtn').onclick = async (e) => {
            const btn = e.currentTarget;
            const listEl = body.querySelector('#padMBCandList');
            const prevListHTML = listEl ? listEl.innerHTML : '';
            await withButtonBusy(btn, '搜索中...', async () => {
                if (listEl) listEl.innerHTML = '<div class="loading-state">正在向 MusicBrainz 检索候选发行版，请稍候...</div>';
                try {
                    const res = await api.get(`/api/pending-albums/work-items/${workItemId}/musicbrainz/candidates`, { force: 1 });
                    state.candidates = Array.isArray(res) ? res : (res.candidates || []);
                    state.candidatesCached = Boolean(res && res.cached);
                    state.candidatesCachedAt = (res && res.cached_at) || '';
                    if (state.candidates.length === 0) {
                        showToast('未找到匹配的 MusicBrainz 候选发行版', 'warn');
                    } else {
                        showToast(`已获取 ${state.candidates.length} 个候选发行版`, 'ok');
                    }
                    renderWorkspaceTab(body);
                } catch (err) {
                    if (listEl) listEl.innerHTML = prevListHTML;
                    throw err;
                }
            });
        };

        const runPreview = async (releaseMBID = 0, mbid = '', btn = null) => {
            await withButtonBusy(btn, '预审中...', async () => {
                const preview = await api.get(`/api/pending-albums/work-items/${workItemId}/musicbrainz/preview`, {
                    release_mb_id: releaseMBID || '', mbid: mbid || '',
                });
                state.preview = preview;
                state.tab = 'diff';
                renderShell();
                renderActiveTab();
                showToast('已生成差异预审对比', 'ok');
            });
        };

        body.querySelector('#padDeepPreviewBtn').onclick = async (e) => {
            await withButtonBusy(e.currentTarget, '正在预审 MB...', async () => {
                const res = await api.post(`/api/pending-albums/work-items/${workItemId}/deep-maintenance`);
                state.preview = res.preview || res;
                state.tab = 'diff';
                renderShell();
                renderActiveTab();
                showToast('已生成草稿快照，请审核差异后落库', 'ok');
            });
        };

        body.querySelector('#padMBCandList').onclick = async (e) => {
            const btn = e.target.closest('[data-mb-act]');
            if (!btn) return;
            const card = btn.closest('.cand-card');
            const releaseMBID = Number(card.dataset.mbId);
            const mbid = card.dataset.mbid;
            const act = btn.dataset.mbAct;
            if (act === 'link') {
                await withButtonBusy(btn, '绑定中...', async () => {
                    await api.post(`/api/pending-albums/work-items/${workItemId}/musicbrainz/link`, { release_mb_id: releaseMBID, mbid });
                    showToast(`已绑定候选 ${mbid}`, 'ok');
                    load();
                });
            } else if (act === 'preview') {
                await runPreview(releaseMBID, mbid, btn);
            } else if (act === 'json') {
                const cand = state.candidates.find((c) => c.mbid === mbid)
                    || state.candidates.find((c) => Number(c.id) === releaseMBID);
                if (!cand) {
                    showToast('未找到该候选的本地详情数据', 'warn');
                    return;
                }
                openMBReleaseVisualDrawer(cand, {
                    titleFallback: `MB 候选详情 (${cand.mbid || mbid})`,
                    isBound: wi.selected_mbid === (cand.mbid || mbid),
                    onFetchDetail: async (cur) => {
                        const updated = await api.post('/api/admin/release-mbs/lookup', {
                            release_mb_id: Number(cur?.id || releaseMBID || 0),
                            mbid: cur?.mbid || mbid,
                        });
                        if (updated && typeof updated === 'object') {
                            cand.json_data = updated.json_data;
                            if (updated.name) cand.name = updated.name;
                        }
                        return updated;
                    },
                    onLink: async (cur) => {
                        const targetID = Number(cur?.id || releaseMBID || 0);
                        const targetMBID = cur?.mbid || mbid;
                        await api.post(`/api/pending-albums/work-items/${workItemId}/musicbrainz/link`, { release_mb_id: targetID, mbid: targetMBID });
                        showToast(`已绑定候选 ${targetMBID}`, 'ok');
                        load();
                    },
                    onLinkAndPreview: async (cur) => {
                        const targetID = Number(cur?.id || releaseMBID || 0);
                        const targetMBID = cur?.mbid || mbid;
                        await api.post(`/api/pending-albums/work-items/${workItemId}/musicbrainz/link`, { release_mb_id: targetID, mbid: targetMBID });
                        await runPreview(targetID, targetMBID, null);
                    },
                });
            }
        };
    };

    const renderDiffTab = (body) => {
        const preview = state.preview;
        if (!preview) {
            body.innerHTML = `<section class="panel"><div class="empty-state">尚未生成差异预审快照，请回到「工作台」选择 MB 候选并点击「预审差异」。</div></section>`;
            return;
        }
        mountMBPreviewEditor(body, {
            preview,
            evidenceLabel: '监听源上报标题',
            pickAllEvLabel: '全选听歌记录曲名',
            applyLabel: '确认审核并落库数据',
            initialCoverURL: state.coverArtURL || '',
            onCoverChange: (v) => {
                state.coverArtURL = v;
                applyHeroCover(v);
            },
            registerPicker: (p) => state.tabPickers.push(p),
            onForceRefresh: async () => {
                await runPreview(preview.release_mb_id || 0, preview.mbid || '', null, true);
            },
            onSaveDraft: async (_payload, updatedPreview) => {
                await api.post(`/api/pending-albums/work-items/${workItemId}/musicbrainz/draft`, updatedPreview);
                state.preview = updatedPreview;
                showToast('草稿已保存', 'ok');
            },
            onApply: async (payload) => {
                const res = await api.post(`/api/pending-albums/work-items/${workItemId}/manual-maintenance`, payload);
                showToast('审核维护已落库并完成流水/收藏重放', 'ok');
                const albumId = res.report?.album_id;
                if (albumId) navigate(`/albums/${albumId}`);
                else load();
            },
        });
    };

    const renderManualTab = (body) => {
        const d = state.detail;
        const wi = d.work_item || d;
        const tracks = (d.context_tracks || []).map((t, i) => ({
            disc_number: 1, track_number: i + 1, title: t.track || '', artist: wi.artist || '', genre: '',
        }));

        const renumberTracks = () => {
            const perDisc = new Map();
            tracks.forEach((t) => {
                const disc = Number(t.disc_number || 1) || 1;
                t.disc_number = disc;
                const next = (perDisc.get(disc) || 0) + 1;
                perDisc.set(disc, next);
                t.track_number = next;
            });
        };

        const albumDraft = {
            name: wi.album || '',
            album_subtitle: wi.album_subtitle || '',
            release_type: '',
            display_artist: wi.album_artist || wi.artist || '',
            release_date: '',
            original_release_date: '',
            genre: '',
            country: '',
        };

        const syncAlbumDraftFromDOM = () => {
            const f = body.querySelector('#manForm');
            if (!f) return;
            albumDraft.name = f.name?.value ?? albumDraft.name;
            albumDraft.album_subtitle = f.album_subtitle?.value ?? albumDraft.album_subtitle;
            albumDraft.release_type = f.release_type?.value ?? albumDraft.release_type;
            albumDraft.display_artist = f.display_artist?.value ?? albumDraft.display_artist;
            albumDraft.release_date = f.release_date?.value ?? albumDraft.release_date;
            albumDraft.original_release_date = f.original_release_date?.value ?? albumDraft.original_release_date;
            albumDraft.genre = f.genre?.value ?? albumDraft.genre;
            albumDraft.country = f.country?.value ?? albumDraft.country;
        };

        const paint = () => {
            body.innerHTML = `
                <section class="panel">
                    <div class="panel-header"><h3 class="panel-title">手动维护（无 MusicBrainz 匹配时直接建档落库）</h3></div>
                    <form id="manForm">
                        <div class="form-grid" style="margin-bottom:14px;">
                            <div class="form-field"><label>专辑名</label><input class="input" name="name" value="${esc(albumDraft.name)}" /></div>
                            <div class="form-field"><label>版本说明 (album_subtitle)</label><input class="input" name="album_subtitle" value="${esc(albumDraft.album_subtitle)}" /></div>
                            <div class="form-field"><label>发行格式 (release_type)</label>
                                <select class="select" name="release_type">
                                    ${renderSelectOptionsHTML(RELEASE_TYPE_OPTIONS, albumDraft.release_type)}
                                </select>
                            </div>
                            <div class="form-field"><label>艺术家</label><input class="input" name="display_artist" value="${esc(albumDraft.display_artist)}" /></div>
                            <div class="form-field"><label>发行日期</label><input class="input" name="release_date" value="${esc(albumDraft.release_date)}" placeholder="YYYY-MM-DD" /></div>
                            <div class="form-field"><label>原始发行日期</label><input class="input" name="original_release_date" value="${esc(albumDraft.original_release_date)}" placeholder="YYYY-MM-DD" /></div>
                            <div class="form-field"><label>流派</label><div class="picker-slot" id="manGenreSlot"></div></div>
                            <div class="form-field"><label>国家/地区</label><input class="input" name="country" value="${esc(albumDraft.country)}" /></div>
                        </div>
                        <div class="panel-header">
                            <div style="display:flex;align-items:center;gap:8px;">
                                <h4 class="panel-title">曲目表 (${tracks.length})</h4>
                                <span class="form-hint">拖动左侧 ⋮⋮ 可调整顺序并自动重排轨号</span>
                            </div>
                            <div class="cell-actions">
                                <button type="button" class="btn btn-sm" id="manRenumberBtn" title="按当前行顺序为每张碟重新编号 1..N">重排轨号</button>
                                <button type="button" class="btn btn-sm" id="manAddTrackBtn">+ 添加一行曲目</button>
                            </div>
                        </div>
                        <div class="table-wrap" style="margin-bottom:14px;">
                            <table class="data-table">
                                <thead><tr><th style="width:36px;"></th><th style="width:65px;">碟</th><th style="width:65px;">轨</th><th>曲名</th><th>艺术家</th><th>流派</th><th style="width:60px;">删</th></tr></thead>
                                <tbody id="manTrackBody">
                                    ${tracks.map((t, i) => `
                                        <tr class="drag-track-row" draggable="true" data-drag-idx="${i}">
                                            <td class="drag-handle-cell" title="拖动调整曲目顺序"><span class="drag-handle">⋮⋮</span></td>
                                            <td><input class="input" type="number" style="width:52px;" data-idx="${i}" data-field="disc_number" value="${t.disc_number}" /></td>
                                            <td><input class="input" type="number" style="width:52px;" data-idx="${i}" data-field="track_number" value="${t.track_number}" /></td>
                                            <td><input class="input" style="width:100%;" data-idx="${i}" data-field="title" value="${esc(t.title)}" /></td>
                                            <td><input class="input" style="width:100%;" data-idx="${i}" data-field="artist" value="${esc(t.artist)}" /></td>
                                            <td><input class="input" style="width:110px;" data-idx="${i}" data-field="genre" value="${esc(t.genre)}" /></td>
                                            <td><button type="button" class="btn btn-sm btn-danger" data-del-idx="${i}">×</button></td>
                                        </tr>
                                    `).join('')}
                                </tbody>
                            </table>
                        </div>
                        <button type="submit" class="btn btn-primary">提交手动维护并重放</button>
                    </form>
                </section>
            `;
            cleanupTabPickers();
            state.tabPickers.push(
                mountRelationPicker(body.querySelector('#manGenreSlot'), {
                    name: 'genre',
                    relation: 'genre',
                    value: albumDraft.genre,
                    allowCustom: true,
                }),
            );
            const tbody = body.querySelector('#manTrackBody');
            let dragFromIdx = -1;

            tbody.oninput = (e) => {
                const idx = e.target.dataset.idx;
                const field = e.target.dataset.field;
                if (idx === undefined || !field) return;
                tracks[Number(idx)][field] = (field === 'disc_number' || field === 'track_number') ? Number(e.target.value || 0) : e.target.value;
            };
            tbody.onclick = (e) => {
                const delIdx = e.target.closest('[data-del-idx]')?.dataset.delIdx;
                if (delIdx === undefined) return;
                syncAlbumDraftFromDOM();
                tracks.splice(Number(delIdx), 1);
                renumberTracks();
                paint();
            };

            const clearDragClasses = () => {
                tbody.querySelectorAll('.drag-track-row').forEach((r) => {
                    r.classList.remove('dragging', 'drag-over-top', 'drag-over-bottom');
                });
            };

            // 在输入框/按钮上按下时禁用拖拽，避免影响文本选择与编辑
            tbody.querySelectorAll('.drag-track-row').forEach((tr) => {
                tr.addEventListener('mousedown', (e) => {
                    if (e.target.closest('input, textarea, select, button')) {
                        tr.draggable = false;
                    } else {
                        tr.draggable = true;
                    }
                });
                tr.addEventListener('mouseup', () => { tr.draggable = true; });
                tr.addEventListener('dragstart', (e) => {
                    dragFromIdx = Number(tr.dataset.dragIdx);
                    tr.classList.add('dragging');
                    e.dataTransfer.effectAllowed = 'move';
                    e.dataTransfer.setData('text/plain', String(dragFromIdx));
                });
                tr.addEventListener('dragover', (e) => {
                    if (dragFromIdx < 0) return;
                    const targetIdx = Number(tr.dataset.dragIdx);
                    if (targetIdx === dragFromIdx) return;
                    e.preventDefault();
                    e.dataTransfer.dropEffect = 'move';
                    const rect = tr.getBoundingClientRect();
                    const insertAfter = e.clientY > rect.top + rect.height / 2;
                    clearDragClasses();
                    tbody.querySelector(`.drag-track-row[data-drag-idx="${dragFromIdx}"]`)?.classList.add('dragging');
                    tr.classList.add(insertAfter ? 'drag-over-bottom' : 'drag-over-top');
                });
                tr.addEventListener('drop', (e) => {
                    if (dragFromIdx < 0) return;
                    e.preventDefault();
                    const targetIdx = Number(tr.dataset.dragIdx);
                    if (targetIdx === dragFromIdx) {
                        clearDragClasses();
                        dragFromIdx = -1;
                        return;
                    }
                    const rect = tr.getBoundingClientRect();
                    const insertAfter = e.clientY > rect.top + rect.height / 2;
                    let insertIdx = insertAfter ? targetIdx + 1 : targetIdx;
                    if (dragFromIdx < insertIdx) insertIdx -= 1;

                    syncAlbumDraftFromDOM();
                    const [moved] = tracks.splice(dragFromIdx, 1);
                    tracks.splice(insertIdx, 0, moved);
                    renumberTracks();
                    dragFromIdx = -1;
                    paint();
                });
                tr.addEventListener('dragend', () => {
                    clearDragClasses();
                    dragFromIdx = -1;
                });
            });

            body.querySelector('#manRenumberBtn').onclick = () => {
                syncAlbumDraftFromDOM();
                renumberTracks();
                paint();
                showToast('已按当前顺序重排轨号', 'ok');
            };
            body.querySelector('#manAddTrackBtn').onclick = () => {
                syncAlbumDraftFromDOM();
                tracks.push({ disc_number: 1, track_number: tracks.length + 1, title: '', artist: wi.artist || '', genre: '' });
                paint();
            };
            body.querySelector('#manForm').onsubmit = async (e) => {
                e.preventDefault();
                const f = e.currentTarget;
                const res = await api.post(`/api/pending-albums/work-items/${workItemId}/manual-maintenance`, {
                    manual_album: {
                        name: f.name.value, album_subtitle: f.album_subtitle.value,
                        release_type: f.release_type.value, display_artist: f.display_artist.value,
                        album_artist: f.display_artist.value, release_date: f.release_date.value,
                        original_release_date: f.original_release_date.value, genre: f.genre.value, country: f.country.value,
                    },
                    manual_tracks: tracks.filter((t) => t.title.trim() !== ''),
                });
                showToast('手动维护执行成功', 'ok');
                const albumId = res.report?.album_id;
                if (albumId) navigate(`/albums/${albumId}`);
                else load();
            };
        };
        paint();
    };

    const renderOpsTab = (body) => {
        const wi = state.detail.work_item || state.detail;
        const isTerminal = wi.status === 'completed' || wi.resolved_album_id > 0;
        const dis = isTerminal ? 'disabled' : '';
        body.innerHTML = `
            <section class="panel">
                <div class="panel-header"><h3 class="panel-title">底层字段与 staging_draft_json ${isTerminal ? '（终态只读）' : '修复'}</h3></div>
                <form class="form-grid" id="opsForm">
                    <div class="form-field"><label>状态</label>
                        <select class="select" name="status" ${dis}>
                            ${['pending', 'working', 'completed', 'failed'].map((s) => `<option value="${s}" ${wi.status === s ? 'selected' : ''}>${pendingWorkStatusMeta(s).text} (${s})</option>`).join('')}
                        </select>
                    </div>
                    <div class="form-field"><label>resolved_album_id</label><div class="picker-slot" id="opsResolvedAlbumSlot"></div></div>
                    <div class="form-field full"><label>last_error</label><textarea class="textarea" name="last_error" rows="2" ${dis}>${esc(wi.last_error || '')}</textarea></div>
                    <div class="form-field full"><label>staging_draft_json</label><textarea class="textarea" name="staging_draft_json" rows="12" ${dis}>${esc(prettyJSON(wi.staging_draft_json || ''))}</textarea></div>
                    ${isTerminal ? '' : '<div class="form-field full" style="align-items:flex-end;"><button type="submit" class="btn btn-primary">保存底层修复</button></div>'}
                </form>
            </section>
        `;
        state.tabPickers.push(
            mountRelationPicker(body.querySelector('#opsResolvedAlbumSlot'), {
                name: 'resolved_album_id',
                relation: 'album',
                value: wi.resolved_album_id || 0,
                disabled: isTerminal,
            }),
        );
        if (isTerminal) return;
        body.querySelector('#opsForm').onsubmit = async (e) => {
            e.preventDefault();
            const f = e.currentTarget;
            await api.put(`/api/admin/pending-work-items/${workItemId}`, {
                status: f.status.value,
                resolved_album_id: Number(f.resolved_album_id.value || 0),
                last_error: f.last_error.value,
                staging_draft_json: f.staging_draft_json.value,
            });
            showToast('底层字段已保存', 'ok');
            load();
        };
    };

    ctx.setPageRefresh(load);
    await load();
}

import {api} from '../core/api.js';
import {esc} from '../core/format.js';
import {showToast} from './toast.js';
import {withButtonBusy} from '../core/ui.js';

const UUID_RE = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i;

/**
 * 智能解析用户粘贴的 MusicBrainz 链接或 UUID，区分 release-group 与 release。
 */
export function parseMBInput(raw) {
    const text = String(raw || '').trim();
    if (!text) return null;
    const match = text.match(UUID_RE);
    if (!match) return null;
    const mbid = match[0].toLowerCase();
    const isGroup = /\/release-group\//i.test(text) || /^release-group:/i.test(text);
    return { kind: isGroup ? 'release-group' : 'release', mbid };
}

function safeParseJSON(raw) {
    if (!raw) return null;
    if (typeof raw === 'object') return raw;
    try { return JSON.parse(raw); } catch { return null; }
}

/**
 * 统一将 Release Group API 摘要或旧版 ReleaseMB 缓存对象归一化为表格展示行。
 */
export function normalizeReleaseRow(item) {
    if (!item) return null;
    const parsed = safeParseJSON(item.json_data);

    let formatSummary = item.format_summary || '';
    let tracksSummary = item.tracks_summary || '';
    let discCount = Number(item.disc_count || 0);
    let totalTracks = Number(item.total_tracks || 0);
    let labels = Array.isArray(item.labels) ? item.labels : [];
    let status = item.status || parsed?.status || '';
    let date = item.date || parsed?.date || '';
    let country = item.country || parsed?.country || '';
    let barcode = item.barcode || parsed?.barcode || '';
    let releaseGroupMBID = item.release_group_mbid || parsed?.['release-group']?.id || '';

    if ((!formatSummary || !tracksSummary) && Array.isArray(parsed?.media) && parsed.media.length > 0) {
        const formatOrder = [];
        const formatCounts = {};
        const trackParts = [];
        discCount = 0;
        totalTracks = 0;
        for (const m of parsed.media) {
            discCount += 1;
            const fmt = (m.format || 'Unknown').trim();
            if (!(fmt in formatCounts)) {
                formatOrder.push(fmt);
                formatCounts[fmt] = 0;
            }
            formatCounts[fmt] += 1;
            const tc = Number(m['track-count'] || (Array.isArray(m.tracks) ? m.tracks.length : 0));
            totalTracks += tc;
            trackParts.push(String(tc));
        }
        formatSummary = formatOrder.map((f) => (formatCounts[f] > 1 ? `${formatCounts[f]}×${f}` : f)).join(' + ');
        tracksSummary = trackParts.join(' + ');
    }

    if (!labels.length && Array.isArray(parsed?.['label-info'])) {
        const seen = new Set();
        labels = parsed['label-info']
            .map((li) => (li?.label?.name || '').trim())
            .filter((name) => {
                if (!name || seen.has(name)) return false;
                seen.add(name);
                return true;
            });
    }

    return {
        id: Number(item.id || 0),
        mbid: item.mbid || parsed?.id || '',
        title: item.title || item.name || parsed?.title || item.mbid || '',
        name: item.name || item.title || parsed?.title || item.mbid || '',
        status,
        date,
        country,
        format_summary: formatSummary,
        tracks_summary: tracksSummary,
        disc_count: discCount,
        total_tracks: totalTracks,
        labels,
        barcode,
        release_group_mbid: releaseGroupMBID,
        json_data: item.json_data || (parsed ? JSON.stringify(parsed) : ''),
        raw: item,
    };
}

function scoreReleaseRow(row, { preferDigital, expectedTrackCount }) {
    let score = 0;
    const isOfficial = !row.status || row.status.toLowerCase() === 'official';
    if (isOfficial) score += 100;
    const fmt = (row.format_summary || '').toLowerCase();
    if (preferDigital && fmt.includes('digital media')) score += 40;
    if (row.country === 'XW') score += 10;
    if (expectedTrackCount > 0 && row.total_tracks > 0) {
        const diff = Math.abs(row.total_tracks - expectedTrackCount);
        if (diff === 0) score += 30;
        else if (diff <= 2) score += 15;
    }
    return score;
}

/**
 * 挂载共享的 MusicBrainz Release Group 检索与结构化版本对比表组件。
 * 供「待归因专辑工作台」与「正式专辑详情 · MusicBrainz 维护」100% 复用。
 */
export function mountMBCandidatePicker(container, options = {}) {
    if (!container) return;

    const {
        artist = '',
        album = '',
        initialCandidates = [],
        boundMBIDs = [],
        selectedMBID = '',
        preferDigital = false,
        expectedTrackCount = 0,
        readOnly = false,
        showLinkButton = true,
        showManualLink = false,
        onManualLink,
        onManualPreview,
        onLink,
        onPreview,
        onDetail,
        onLegacySearch,
        extraHeaderActionsHTML = '',
        persistedState = null,
        onGroupChange = null,
    } = options;

    const boundSet = new Set(Array.isArray(boundMBIDs) ? boundMBIDs.filter(Boolean) : []);
    const pickerState = persistedState && typeof persistedState === 'object' ? persistedState : {};
    if (!Array.isArray(pickerState.groups)) pickerState.groups = [];
    if (pickerState.activeGroupMBID === undefined) pickerState.activeGroupMBID = '';
    if (pickerState.activeGroupTitle === undefined) pickerState.activeGroupTitle = '';
    if (pickerState.groupReleases === undefined) pickerState.groupReleases = null; // null 表示当前显示传入的 initialCandidates
    if (pickerState.groupFromCache === undefined) pickerState.groupFromCache = false;
    if (pickerState.onlyOfficial === undefined) pickerState.onlyOfficial = true;
    if (pickerState.formatFilter === undefined) pickerState.formatFilter = '';

    const getDisplayRows = () => {
        const source = pickerState.groupReleases !== null ? pickerState.groupReleases : initialCandidates;
        const normalized = source.map(normalizeReleaseRow).filter((r) => r && r.mbid);
        const filtered = normalized.filter((r) => {
            if (pickerState.onlyOfficial && r.status && r.status.toLowerCase() !== 'official' && !boundSet.has(r.mbid)) {
                return false;
            }
            if (pickerState.formatFilter && !(r.format_summary || '').includes(pickerState.formatFilter)) {
                return false;
            }
            return true;
        });

        const scored = filtered.map((r) => ({
            row: r,
            isBound: boundSet.has(r.mbid),
            score: scoreReleaseRow(r, { preferDigital, expectedTrackCount }),
        }));
        scored.sort((a, b) => {
            if (a.isBound !== b.isBound) return a.isBound ? -1 : 1;
            if (a.score !== b.score) return b.score - a.score;
            return (a.row.date || '9999').localeCompare(b.row.date || '9999');
        });
        const topScore = scored.find((s) => !s.isBound && s.score >= 130)?.score || 0;
        return scored.map((s) => ({
            ...s.row,
            isBound: s.isBound,
            isRecommended: !s.isBound && topScore > 0 && s.score === topScore,
        }));
    };

    const collectFormatOptions = () => {
        const source = pickerState.groupReleases !== null ? pickerState.groupReleases : initialCandidates;
        const set = new Set();
        source.map(normalizeReleaseRow).forEach((r) => {
            if (r?.format_summary) set.add(r.format_summary);
        });
        return Array.from(set);
    };

    const loadGroupReleases = async (rgMBID, rgTitle = '', forceRefresh = false) => {
        pickerState.activeGroupMBID = rgMBID;
        pickerState.activeGroupTitle = rgTitle;
        const listHost = container.querySelector('#mbpTableHost');
        if (listHost) listHost.innerHTML = `<div class="loading-state">${forceRefresh ? '正在强制刷新 Release Group 发行版...' : '正在展开 Release Group 全部发行版...'}</div>`;
        try {
            const url = `/api/admin/musicbrainz/release-groups/${encodeURIComponent(rgMBID)}/releases${forceRefresh ? '?force_refresh=1' : ''}`;
            const res = await api.get(url);
            pickerState.groupReleases = Array.isArray(res?.items) ? res.items : [];
            pickerState.groupFromCache = Boolean(res?.from_cache);
            if (typeof onGroupChange === 'function') {
                onGroupChange(rgMBID, rgTitle);
            }
            if (forceRefresh) {
                showToast('已重新从 MusicBrainz 拉取作品组发行版并刷新缓存', 'ok');
            }
            renderBody();
        } catch (err) {
            showToast(err.message || '展开 Release Group 失败', 'danger');
            renderBody();
        }
    };

    const searchGroups = async (btn) => {
        await withButtonBusy(btn, '检索作品组...', async () => {
            const res = await api.get('/api/admin/musicbrainz/release-groups', { artist, album });
            const items = Array.isArray(res?.items) ? res.items : [];
            pickerState.groups = items;
            if (!items.length) {
                showToast('未找到匹配的 Release Group，可尝试直接粘贴链接或使用传统搜索', 'warn');
                renderBody();
                return;
            }
            showToast(`已找到 ${items.length} 个作品组，正在展开首选组`, 'ok');
            await loadGroupReleases(items[0].mbid, items[0].title);
        });
    };

    const renderBody = () => {
        const rows = getDisplayRows();
        const formats = collectFormatOptions();
        const sourceCount = (pickerState.groupReleases !== null ? pickerState.groupReleases : initialCandidates).length;

        container.innerHTML = `
            <div style="display:flex;flex-direction:column;gap:10px;">
                ${readOnly ? '' : `
                <div style="padding:10px;border-radius:8px;background:var(--bg-surface-2);border:1px solid var(--border);display:flex;gap:8px;flex-wrap:wrap;align-items:center;">
                    <input class="input" id="mbpManualInput" style="flex:1;min-width:240px;" placeholder="粘贴 release 或 release-group 链接 / MBID..." autocomplete="off" />
                    ${showManualLink ? '<button class="btn btn-sm" id="mbpManualLinkBtn">绑定</button>' : ''}
                    <button class="btn btn-sm btn-primary" id="mbpManualGoBtn">识别 / 预审</button>
                    <button class="btn btn-sm" id="mbpSearchGroupBtn">按作品组检索</button>
                    ${onLegacySearch ? '<button class="btn btn-sm" id="mbpLegacySearchBtn">搜缓存</button>' : ''}
                    ${extraHeaderActionsHTML}
                </div>`}

                ${(pickerState.groups.length > 0 || pickerState.activeGroupMBID) ? `
                <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;padding:6px 10px;border-radius:8px;background:var(--bg-surface-2);border:1px solid var(--border);font-size:12.5px;">
                    <span class="form-hint">作品组：</span>
                    ${pickerState.groups.length > 1
                        ? `<select class="select" id="mbpGroupSelect" style="max-width:360px;">
                            ${pickerState.groups.map((g) => `<option value="${esc(g.mbid)}" ${g.mbid === pickerState.activeGroupMBID ? 'selected' : ''}>${esc(g.title)} · ${esc(g.primary_type || '')} · ${esc(g.first_release_date || '-')}</option>`).join('')}
                           </select>`
                        : `<strong>${esc(pickerState.activeGroupTitle || pickerState.groups[0]?.title || pickerState.activeGroupMBID)}</strong>`}
                    <a class="fk-link" href="https://musicbrainz.org/release-group/${encodeURIComponent(pickerState.activeGroupMBID)}" target="_blank" rel="noopener">↗ MB 作品组</a>
                    ${pickerState.groupFromCache ? '<span class="chip ok">已读 Redis 缓存</span>' : ''}
                    ${pickerState.groupReleases !== null ? `<div style="margin-left:auto;display:flex;gap:6px;align-items:center;">
                        <button class="btn btn-sm" id="mbpRefreshGroupBtn">刷新作品组</button>
                        <button class="btn btn-sm" id="mbpBackCacheBtn">切回本地缓存</button>
                    </div>` : ''}
                </div>` : ''}

                ${sourceCount > 0 ? `
                <div style="display:flex;align-items:center;gap:12px;flex-wrap:wrap;font-size:12px;">
                    <label class="checkbox-inline"><input type="checkbox" id="mbpOnlyOfficial" ${pickerState.onlyOfficial ? 'checked' : ''} /> 仅看 Official</label>
                    ${formats.length > 1 ? `
                    <select class="select" id="mbpFormatFilter" style="width:auto;min-width:140px;">
                        <option value="">全部介质 (${sourceCount})</option>
                        ${formats.map((f) => `<option value="${esc(f)}" ${f === pickerState.formatFilter ? 'selected' : ''}>${esc(f)}</option>`).join('')}
                    </select>` : ''}
                    <span class="form-hint">显示 ${rows.length} / ${sourceCount} 个发行版${preferDigital ? ' · 已按 Digital Media 优先排序' : ''}</span>
                </div>` : ''}

                <div id="mbpTableHost">
                    ${rows.length === 0
                        ? '<div class="empty-state">暂无发行版候选。可点击「按作品组检索」或直接粘贴 MusicBrainz Release / Release Group 链接。</div>'
                        : `
                        <div class="table-wrap" style="max-height:360px;overflow-y:auto;">
                            <table class="data-table">
                                <thead>
                                    <tr>
                                        <th>格式 / 碟数</th>
                                        <th>各碟轨数</th>
                                        <th>地区 / 日期</th>
                                        <th>厂牌</th>
                                        <th style="text-align:right;">操作</th>
                                    </tr>
                                </thead>
                                <tbody>
                                    ${rows.map((r, idx) => {
                                        const isSelected = selectedMBID && selectedMBID === r.mbid;
                                        const badges = [
                                            r.isBound ? '<span class="chip ok">已绑定</span>' : '',
                                            r.isRecommended ? '<span class="chip accent">★ 推荐</span>' : '',
                                            (r.status && r.status.toLowerCase() !== 'official') ? `<span class="chip">${esc(r.status)}</span>` : '',
                                        ].filter(Boolean).join(' ');
                                        const titleDiff = album && r.title && r.title.toLowerCase() !== album.toLowerCase()
                                            ? `<div class="form-hint">${esc(r.title)}</div>`
                                            : '';
                                        const labelText = r.labels?.length ? r.labels.join(', ') : '-';
                                        return `
                                            <tr class="${r.isBound ? 'row-bound' : ''} ${isSelected ? 'row-selected' : ''}" data-mbp-idx="${idx}" title="MBID: ${esc(r.mbid)}${r.barcode ? ` · 条码: ${esc(r.barcode)}` : ''}">
                                                <td>
                                                    <div style="display:flex;align-items:center;gap:6px;flex-wrap:wrap;">
                                                        <strong>${esc(r.format_summary || r.title || '未知格式')}</strong>
                                                        ${badges}
                                                    </div>
                                                    ${titleDiff}
                                                </td>
                                                <td class="cell-mono">${esc(r.tracks_summary || '-')}</td>
                                                <td class="cell-mono">${esc(r.country || '-')} · ${esc(r.date || '-')}</td>
                                                <td>${esc(labelText)}</td>
                                                <td style="text-align:right;white-space:nowrap;">
                                                    <div class="cell-actions" style="justify-content:flex-end;">
                                                        <button class="btn btn-sm ${(r.isBound || r.isRecommended) ? 'btn-primary' : ''}" data-mbp-act="preview">预审</button>
                                                        ${showLinkButton ? `<button class="btn btn-sm" data-mbp-act="link" ${(readOnly || r.isBound) ? 'disabled' : ''}>${r.isBound ? '已绑定' : '绑定'}</button>` : ''}
                                                        ${onDetail ? '<button class="btn btn-sm" data-mbp-act="detail">详情</button>' : ''}
                                                        <a class="btn btn-sm" href="https://musicbrainz.org/release/${encodeURIComponent(r.mbid)}" target="_blank" rel="noopener" title="打开 MusicBrainz 原页">↗</a>
                                                    </div>
                                                </td>
                                            </tr>
                                        `;
                                    }).join('')}
                                </tbody>
                            </table>
                        </div>`}
                </div>
            </div>
        `;

        const manualInput = container.querySelector('#mbpManualInput');
        const handleManualGo = async (btn, forceLinkOnly = false) => {
            const parsed = parseMBInput(manualInput?.value);
            if (!parsed) {
                showToast('请输入有效的 MusicBrainz Release / Release Group 链接或 UUID', 'warn');
                manualInput?.focus();
                return;
            }
            if (parsed.kind === 'release-group') {
                await withButtonBusy(btn, '展开中...', () => loadGroupReleases(parsed.mbid));
                return;
            }
            if (forceLinkOnly && onManualLink) {
                await onManualLink(parsed.mbid, btn);
                return;
            }
            if (onManualPreview) {
                await onManualPreview(parsed.mbid, btn);
            }
        };

        container.querySelector('#mbpManualGoBtn')?.addEventListener('click', (e) => handleManualGo(e.currentTarget, false));
        container.querySelector('#mbpManualLinkBtn')?.addEventListener('click', (e) => handleManualGo(e.currentTarget, true));
        manualInput?.addEventListener('keydown', (e) => {
            if (e.key === 'Enter') {
                e.preventDefault();
                handleManualGo(container.querySelector('#mbpManualGoBtn'), false);
            }
        });
        container.querySelector('#mbpSearchGroupBtn')?.addEventListener('click', (e) => searchGroups(e.currentTarget));
        container.querySelector('#mbpLegacySearchBtn')?.addEventListener('click', (e) => {
            if (onLegacySearch) onLegacySearch(e.currentTarget);
        });
        container.querySelector('#mbpGroupSelect')?.addEventListener('change', (e) => {
            const sel = pickerState.groups.find((g) => g.mbid === e.target.value);
            if (sel) loadGroupReleases(sel.mbid, sel.title);
        });
        container.querySelector('#mbpRefreshGroupBtn')?.addEventListener('click', () => {
            if (pickerState.activeGroupMBID) {
                loadGroupReleases(pickerState.activeGroupMBID, pickerState.activeGroupTitle, true);
            }
        });
        container.querySelector('#mbpBackCacheBtn')?.addEventListener('click', () => {
            pickerState.groupReleases = null;
            pickerState.groupFromCache = false;
            pickerState.activeGroupMBID = '';
            pickerState.activeGroupTitle = '';
            if (typeof onGroupChange === 'function') {
                onGroupChange('', '');
            }
            renderBody();
        });
        container.querySelector('#mbpOnlyOfficial')?.addEventListener('change', (e) => {
            pickerState.onlyOfficial = e.target.checked;
            renderBody();
        });
        container.querySelector('#mbpFormatFilter')?.addEventListener('change', (e) => {
            pickerState.formatFilter = e.target.value;
            renderBody();
        });

        container.querySelector('#mbpTableHost')?.addEventListener('click', async (e) => {
            const btn = e.target.closest('[data-mbp-act]');
            if (!btn || btn.disabled) return;
            const tr = btn.closest('tr[data-mbp-idx]');
            if (!tr) return;
            const row = rows[Number(tr.dataset.mbpIdx)];
            if (!row) return;
            const act = btn.dataset.mbpAct;
            if (act === 'preview' && onPreview) {
                await onPreview(row, btn);
            } else if (act === 'link' && onLink) {
                await onLink(row, btn);
            } else if (act === 'detail' && onDetail) {
                await onDetail(row, btn);
            }
        });
    };

    renderBody();
}

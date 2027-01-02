import {api} from '../core/api.js';
import {esc, fmtTime} from '../core/format.js';
import {showToast} from './toast.js';

export const BIO_SOURCE_LABELS = {
    wikipedia_zh: 'Wikipedia 中文',
    wikipedia_en: 'Wikipedia 英文',
    theaudiodb: 'TheAudioDB',
    manual: '手动编辑',
};

export function bioSourceLabel(source) {
    const key = String(source || '').trim().toLowerCase();
    return BIO_SOURCE_LABELS[key] || (source || '未知来源');
}

export function parseBioMeta(raw) {
    if (!raw || !String(raw).trim()) return null;
    try {
        const obj = typeof raw === 'string' ? JSON.parse(raw) : raw;
        return obj && typeof obj === 'object' ? obj : null;
    } catch {
        return null;
    }
}

export function formatReadableURL(raw) {
    const val = String(raw || '').trim();
    if (!val) return '';
    try {
        const decoded = decodeURI(val);
        return decoded.replace(/^https?:\/\//, '');
    } catch {
        return val.replace(/^https?:\/\//, '');
    }
}

export function hasInfoboxContent(box) {
    if (!box || typeof box !== 'object') return false;
    return Boolean(
        box.type
        || (Array.isArray(box.aliases) && box.aliases.length)
        || box.nationality
        || box.origin
        || (Array.isArray(box.genres) && box.genres.length)
        || (Array.isArray(box.instruments) && box.instruments.length)
        || box.years_active
        || (Array.isArray(box.labels) && box.labels.length)
        || (Array.isArray(box.current_members) && box.current_members.length)
        || (Array.isArray(box.past_members) && box.past_members.length),
    );
}

// renderArtistInfoboxHTML 生成结构化艺术家档案信息卡（供弹窗与详情页共同复用）。
export function renderArtistInfoboxHTML(box, {compact = false, subtitle = ''} = {}) {
    if (!hasInfoboxContent(box)) return '';

    const rows = [];
    const addText = (label, val) => {
        if (val && String(val).trim()) rows.push([label, String(val).trim()]);
    };
    const addList = (label, arr, joiner = ' · ') => {
        if (Array.isArray(arr) && arr.length) rows.push([label, arr.join(joiner)]);
    };
    addText('类型', box.type);
    addList('别名', box.aliases, '、');
    addText('国籍', box.nationality);
    addText('出道地点', box.origin);
    addText('活跃年代', box.years_active);
    addList('音乐类型', box.genres, ' · ');
    addList('演奏乐器', box.instruments, '、');
    addList('唱片公司', box.labels, '、');

    const memberBlock = (title, list) => {
        if (!Array.isArray(list) || !list.length) return '';
        return `
            <div style="border-top:1px solid var(--border);padding:${compact ? '10px 12px' : '12px 14px'};">
                <div style="font-size:11.5px;font-weight:600;color:var(--text-muted, var(--text-2));margin-bottom:6px;">
                    ${esc(title)}（${list.length}）
                </div>
                <div style="display:flex;flex-wrap:wrap;gap:6px;">
                    ${list.map((m) => `<span style="font-size:12px;line-height:1.4;padding:3px 8px;border-radius:6px;background:var(--bg-input);border:1px solid var(--border);color:var(--text-1);">${esc(m)}</span>`).join('')}
                </div>
            </div>
        `;
    };

    const gridCols = compact ? 'repeat(auto-fit, minmax(210px, 1fr))' : '1fr';
    return `
        <div style="border:1px solid var(--border);border-radius:10px;background:var(--bg-surface);overflow:hidden;">
            <div style="padding:${compact ? '9px 12px' : '10px 14px'};border-bottom:1px solid var(--border);display:flex;align-items:center;justify-content:space-between;gap:8px;">
                <span style="font-size:12.5px;font-weight:600;color:var(--text-1);">档案信息（${esc(box.type || '艺术家')}）</span>
                ${subtitle ? `<span style="font-size:11.5px;color:var(--text-muted, var(--text-2));">${esc(subtitle)}</span>` : ''}
            </div>
            ${rows.length ? `
                <div style="display:grid;grid-template-columns:${gridCols};gap:1px;background:var(--border);">
                    ${rows.map(([label, value]) => `
                        <div style="display:grid;grid-template-columns:72px minmax(0,1fr);gap:8px;padding:${compact ? '7px 12px' : '8px 14px'};background:var(--bg-surface);font-size:12.5px;line-height:1.5;">
                            <span style="color:var(--text-muted, var(--text-2));font-weight:500;">${esc(label)}</span>
                            <span style="color:var(--text-1);word-break:break-word;">${esc(value)}</span>
                        </div>
                    `).join('')}
                </div>
            ` : ''}
            ${memberBlock('现任成员', box.current_members)}
            ${memberBlock('已离开成员', box.past_members)}
        </div>
    `;
}

// openArtistBioModal 采用双栏桌面工作台布局：左栏浏览与切换外部候选，右栏编辑正文并完整预览结构化档案信息。
export function openArtistBioModal({profile, onSaved}) {
    if (!profile || !profile.id) return;

    const initialMeta = parseBioMeta(profile.bio_meta);
    const state = {
        loading: false,
        saving: false,
        dirty: false,
        selectedSource: String(profile.bio_source || ''),
        candidates: [],
        sourceErrors: [],
        message: '',
        bio: String(profile.bio || ''),
        bioSource: String(profile.bio_source || ''),
        bioSourceURL: String(profile.bio_source_url || ''),
        bioMetaObj: initialMeta,
        bioMetaRaw: initialMeta ? JSON.stringify(initialMeta) : '',
    };

    const backdrop = document.createElement('div');
    backdrop.className = 'modal-backdrop';
    backdrop.innerHTML = `
        <div class="modal-box" style="width:min(1120px,94vw);height:min(84vh,800px);max-height:90vh;display:flex;flex-direction:column;border-radius:12px;">
            <div class="modal-header" style="padding:14px 20px;align-items:center;">
                <div style="display:flex;flex-direction:column;gap:2px;min-width:0;">
                    <h3 class="drawer-title" style="margin:0;font-size:16px;">${esc(profile.artist_name || `#${profile.id}`)} · 艺术家简介</h3>
                    <div style="display:flex;align-items:center;gap:8px;font-size:12px;color:var(--text-muted, var(--text-2));">
                        <span>${profile.artist_mbid ? `MBID: <span class="cell-mono">${esc(profile.artist_mbid.slice(0, 8))}…</span>` : '未绑定 MBID'}</span>
                        <span>·</span>
                        <span id="abHeaderMeta">
                            ${profile.bio_source ? `当前来源：${esc(bioSourceLabel(profile.bio_source))}` : '尚未保存简介'}
                            ${profile.bio_updated_at ? ` · ${fmtTime(profile.bio_updated_at)}` : ''}
                        </span>
                    </div>
                </div>
                <button class="btn btn-sm" data-close aria-label="关闭" style="min-width:28px;min-height:28px;">×</button>
            </div>

            <div style="flex:1;min-height:0;display:grid;grid-template-columns:360px minmax(0,1fr);overflow:hidden;">
                <!-- 左栏：外部候选源 -->
                <aside style="border-right:1px solid var(--border);display:flex;flex-direction:column;min-height:0;background:var(--bg-elevated, var(--bg-input));">
                    <div style="padding:12px 14px;border-bottom:1px solid var(--border);display:flex;align-items:center;justify-content:space-between;gap:8px;flex-shrink:0;">
                        <span style="font-size:12.5px;font-weight:600;color:var(--text-1);">外部数据源候选</span>
                        <button class="btn btn-sm btn-primary" id="abFetchBtn">拉取最新</button>
                    </div>
                    <div id="abResultHost" style="flex:1;min-height:0;overflow-y:auto;padding:12px 14px;display:flex;flex-direction:column;gap:10px;"></div>
                </aside>

                <!-- 右栏：当前编辑正文 & 完整结构化档案预览 -->
                <section style="min-height:0;overflow-y:auto;padding:16px 20px;display:flex;flex-direction:column;gap:16px;background:var(--bg-surface);">
                    <div style="display:flex;flex-direction:column;gap:8px;flex-shrink:0;">
                        <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;">
                            <label for="abBioInput" style="font-size:13px;font-weight:600;color:var(--text-1);">简介正文</label>
                            <span id="abCharCount" style="font-size:11.5px;color:var(--text-muted, var(--text-2));font-variant-numeric:tabular-nums;"></span>
                        </div>
                        <textarea
                            class="input"
                            id="abBioInput"
                            rows="6"
                            style="width:100%;min-height:140px;flex-shrink:0;line-height:1.65;font-size:13.5px;padding:10px 12px;resize:vertical;border-radius:8px;"
                            placeholder="点击左侧「拉取最新」获取 Wikipedia / TheAudioDB 内容，或直接在此输入简介…"
                        >${esc(state.bio)}</textarea>
                    </div>

                    <div id="abInfoboxHost" style="flex-shrink:0;"></div>

                    <details id="abSourceDetails" style="border:1px solid var(--border);border-radius:8px;padding:10px 12px;flex-shrink:0;">
                        <summary style="cursor:pointer;font-size:12.5px;color:var(--text-muted, var(--text-2));display:flex;align-items:center;justify-content:space-between;gap:8px;list-style:none;">
                            <span>来源信息：<strong style="color:var(--text-1);" id="abSourceSummaryLabel">${esc(bioSourceLabel(state.bioSource || 'manual'))}</strong></span>
                            <span id="abSourceSummaryURL" style="font-size:11.5px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;max-width:340px;">${esc(formatReadableURL(state.bioSourceURL))}</span>
                        </summary>
                        <div style="display:grid;grid-template-columns:160px minmax(0,1fr);gap:10px;margin-top:10px;">
                            <label style="display:flex;flex-direction:column;gap:4px;font-size:12px;">
                                <span style="color:var(--text-muted, var(--text-2));">来源</span>
                                <select class="input" id="abSourceInput">
                                    <option value="">自动（手动编辑）</option>
                                    <option value="wikipedia_zh">Wikipedia 中文</option>
                                    <option value="wikipedia_en">Wikipedia 英文</option>
                                    <option value="theaudiodb">TheAudioDB</option>
                                    <option value="manual">手动编辑</option>
                                </select>
                            </label>
                            <label style="display:flex;flex-direction:column;gap:4px;font-size:12px;">
                                <span style="color:var(--text-muted, var(--text-2));">原文链接</span>
                                <input class="input" id="abSourceURLInput" value="${esc(state.bioSourceURL)}" placeholder="https://zh.wikipedia.org/wiki/..." />
                            </label>
                        </div>
                    </details>
                </section>
            </div>

            <div class="modal-footer" style="padding:12px 20px;align-items:center;justify-content:space-between;gap:12px;flex-shrink:0;">
                <span id="abFooterStatus" style="font-size:12px;color:var(--text-muted, var(--text-2));"></span>
                <div style="display:flex;align-items:center;gap:8px;">
                    <button class="btn" data-close>取消</button>
                    <button class="btn btn-primary" id="abSaveBtn">保存简介</button>
                </div>
            </div>
        </div>
    `;
    document.body.appendChild(backdrop);

    const close = () => backdrop.remove();
    backdrop.querySelectorAll('[data-close]').forEach((btn) => btn.addEventListener('click', close));
    backdrop.addEventListener('click', (e) => {
        if (e.target === backdrop) close();
    });

    const fetchBtn = backdrop.querySelector('#abFetchBtn');
    const saveBtn = backdrop.querySelector('#abSaveBtn');
    const resultHost = backdrop.querySelector('#abResultHost');
    const infoboxHost = backdrop.querySelector('#abInfoboxHost');
    const bioInput = backdrop.querySelector('#abBioInput');
    const sourceInput = backdrop.querySelector('#abSourceInput');
    const sourceURLInput = backdrop.querySelector('#abSourceURLInput');
    const charCountEl = backdrop.querySelector('#abCharCount');
    const sourceSummaryLabel = backdrop.querySelector('#abSourceSummaryLabel');
    const sourceSummaryURL = backdrop.querySelector('#abSourceSummaryURL');
    const footerStatus = backdrop.querySelector('#abFooterStatus');

    sourceInput.value = BIO_SOURCE_LABELS[state.bioSource] ? state.bioSource : (state.bioSource ? 'manual' : '');

    const updateStatusBar = (text = '') => {
        if (text) {
            footerStatus.textContent = text;
            return;
        }
        footerStatus.textContent = state.dirty
            ? '有未保存的更改'
            : (state.bioSource ? `当前已保存 · ${bioSourceLabel(state.bioSource)}` : '未保存简介');
    };

    const updateCharCount = () => {
        const len = bioInput.value.trim().length;
        charCountEl.textContent = len > 0 ? `${len} 字` : '0 字';
    };

    const updateSourceSummary = () => {
        const src = sourceInput.value || (bioInput.value.trim() ? 'manual' : '');
        sourceSummaryLabel.textContent = bioSourceLabel(src);
        sourceSummaryURL.textContent = formatReadableURL(sourceURLInput.value) || '无链接';
    };

    const renderInfobox = () => {
        const html = renderArtistInfoboxHTML(state.bioMetaObj, {compact: true, subtitle: '随简介一并保存'});
        if (html) {
            infoboxHost.innerHTML = html;
            return;
        }
        infoboxHost.innerHTML = `
            <div style="border:1px dashed var(--border);border-radius:10px;padding:16px;text-align:center;font-size:12.5px;color:var(--text-muted, var(--text-2));">
                暂无结构化档案信息（类型 / 活跃年代 / 流派 / 成员等）
                ${state.candidates.length ? '' : '<br/>点击左侧「拉取最新」可从 Wikipedia 同步右侧信息框'}
            </div>
        `;
    };

    const formatCandidateStats = (box) => {
        if (!hasInfoboxContent(box)) return '';
        const tags = [];
        if (box.type) tags.push(box.type);
        if (box.years_active) tags.push(box.years_active);
        if (Array.isArray(box.current_members) && box.current_members.length) tags.push(`现任 ${box.current_members.length}`);
        if (Array.isArray(box.past_members) && box.past_members.length) tags.push(`曾任 ${box.past_members.length}`);
        if (!tags.length) return '';
        return `<div style="display:flex;gap:5px;flex-wrap:wrap;">${tags.map((t) => `<span style="font-size:11px;padding:2px 7px;border-radius:5px;background:var(--bg-input);color:var(--text-muted, var(--text-2));">${esc(t)}</span>`).join('')}</div>`;
    };

    const renderResults = () => {
        if (state.loading) {
            resultHost.innerHTML = `
                <div style="padding:24px 8px;text-align:center;font-size:12.5px;color:var(--text-muted, var(--text-2));line-height:1.6;">
                    正在查询 Wikipedia 与 TheAudioDB…
                </div>
            `;
            return;
        }

        const errHTML = state.sourceErrors.length
            ? `<div style="margin-top:4px;padding:8px 10px;border-radius:8px;font-size:11.5px;line-height:1.5;color:var(--text-muted, var(--text-2));background:var(--bg-surface);border:1px solid var(--border);">
                ${state.sourceErrors.map((e) => {
                const cleanReason = String(e.reason || '').replace(new RegExp(`^${e.source}\\s*[:：]?\\s*`, 'i'), '');
                return `<div>未命中 ${esc(bioSourceLabel(e.source))}：${esc(cleanReason || '无可用内容')}</div>`;
            }).join('')}
               </div>`
            : '';

        if (!state.candidates.length) {
            resultHost.innerHTML = `
                <div style="padding:22px 10px;text-align:center;font-size:12.5px;line-height:1.65;color:var(--text-muted, var(--text-2));">
                    ${state.message
                ? `<strong style="color:var(--text-1);display:block;margin-bottom:4px;">${esc(state.message)}</strong>`
                : '点击上方「拉取最新」检索外部百科简介与右侧档案信息。'}
                    ${!profile.artist_mbid ? '<div style="margin-top:6px;">提示：当前艺术家未绑定 MBID，将仅检索 TheAudioDB。</div>' : ''}
                </div>
                ${errHTML}
            `;
            return;
        }

        resultHost.innerHTML = state.candidates.map((c, idx) => {
            const isSelected = state.selectedSource && state.selectedSource === c.source;
            const borderColor = isSelected ? 'var(--accent, #b08230)' : 'var(--border)';
            const bgColor = isSelected ? 'color-mix(in srgb, var(--accent, #b08230) 6%, var(--bg-surface))' : 'var(--bg-surface)';
            return `
                <div style="border:1px solid ${borderColor};background:${bgColor};border-radius:10px;padding:12px;display:flex;flex-direction:column;gap:8px;">
                    <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;">
                        <div style="display:flex;align-items:center;gap:6px;min-width:0;flex-wrap:wrap;">
                            <span class="chip ok" style="font-size:11px;">${esc(bioSourceLabel(c.source))}</span>
                            ${c.source_url ? `<a style="font-size:11.5px;color:var(--text-muted, var(--text-2));" href="${esc(c.source_url)}" target="_blank" rel="noopener">原文 ↗</a>` : ''}
                        </div>
                        <button class="btn btn-sm ${isSelected ? '' : 'btn-primary'}" data-pick-bio="${idx}" ${isSelected ? 'disabled' : ''}>
                            ${isSelected ? '已采用' : '采用'}
                        </button>
                    </div>
                    ${c.title ? `<div style="font-size:13px;font-weight:600;color:var(--text-1);">${esc(c.title)}</div>` : ''}
                    <div style="font-size:12.5px;line-height:1.55;color:var(--text-muted, var(--text-2));display:-webkit-box;-webkit-line-clamp:4;-webkit-box-orient:vertical;overflow:hidden;">${esc(c.bio)}</div>
                    ${formatCandidateStats(c.infobox)}
                </div>
            `;
        }).join('') + errHTML;

        resultHost.querySelectorAll('[data-pick-bio]').forEach((btn) => {
            btn.addEventListener('click', () => {
                const c = state.candidates[Number(btn.dataset.pickBio)];
                if (!c) return;
                applyCandidate(c);
            });
        });
    };

    const applyCandidate = (c) => {
        bioInput.value = c.bio || '';
        sourceInput.value = BIO_SOURCE_LABELS[c.source] ? c.source : 'manual';
        sourceURLInput.value = c.source_url || '';
        state.selectedSource = c.source || '';
        state.bioSource = c.source || '';
        state.bioSourceURL = c.source_url || '';
        state.bioMetaObj = hasInfoboxContent(c.infobox) ? c.infobox : null;
        state.bioMetaRaw = state.bioMetaObj ? JSON.stringify(state.bioMetaObj) : '';
        state.dirty = true;
        updateCharCount();
        updateSourceSummary();
        renderInfobox();
        renderResults();
        updateStatusBar(`已切换至「${bioSourceLabel(c.source)}」· 请点击右下角保存`);
    };

    bioInput.addEventListener('input', () => {
        state.dirty = true;
        updateCharCount();
        updateStatusBar();
    });
    sourceInput.addEventListener('change', () => {
        state.bioSource = sourceInput.value;
        state.dirty = true;
        updateSourceSummary();
        updateStatusBar();
    });
    sourceURLInput.addEventListener('input', () => {
        state.bioSourceURL = sourceURLInput.value.trim();
        state.dirty = true;
        updateSourceSummary();
        updateStatusBar();
    });

    fetchBtn.addEventListener('click', async () => {
        state.loading = true;
        fetchBtn.disabled = true;
        fetchBtn.textContent = '拉取中…';
        renderResults();
        try {
            const res = await api.post(`/api/admin/artist-profiles/${profile.id}/bio/fetch`, {save: false});
            state.candidates = Array.isArray(res?.candidates) ? res.candidates : [];
            state.sourceErrors = Array.isArray(res?.source_errors) ? res.source_errors : [];
            state.message = res?.message || '';
            if (res?.selected && !bioInput.value.trim()) {
                applyCandidate(res.selected);
            } else if (res?.selected && !state.bioMetaObj && hasInfoboxContent(res.selected.infobox)) {
                // 若此前已有正文但缺少结构化档案信息，自动补全预览便于核对保存。
                state.bioMetaObj = res.selected.infobox;
                state.bioMetaRaw = JSON.stringify(res.selected.infobox);
                state.dirty = true;
                renderInfobox();
                updateStatusBar('已同步右侧结构化档案预览 · 请点击保存');
            }
        } catch (err) {
            state.candidates = [];
            state.sourceErrors = [];
            state.message = err?.message || '拉取简介失败';
        } finally {
            state.loading = false;
            fetchBtn.disabled = false;
            fetchBtn.textContent = '重新拉取';
            renderResults();
        }
    });

    saveBtn.addEventListener('click', async () => {
        state.saving = true;
        saveBtn.disabled = true;
        saveBtn.textContent = '保存中…';
        try {
            const bio = bioInput.value.trim();
            const bioSource = sourceInput.value.trim() || (bio ? 'manual' : '');
            const bioSourceURL = sourceURLInput.value.trim();
            await api.put(`/api/admin/artist-profiles/${profile.id}`, {
                bio,
                bio_source: bioSource,
                bio_source_url: bioSourceURL,
                ...(state.bioMetaRaw ? {bio_meta: state.bioMetaRaw} : {}),
            });
            showToast('已保存艺术家简介与档案信息', 'ok');
            close();
            if (onSaved) await onSaved();
        } catch (err) {
            showToast(err?.message || '保存失败', 'danger');
            saveBtn.disabled = false;
            saveBtn.textContent = '保存简介';
        }
    });

    // 初始渲染
    updateCharCount();
    updateSourceSummary();
    renderInfobox();
    renderResults();
    updateStatusBar();
}

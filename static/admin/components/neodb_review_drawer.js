import {api} from '../core/api.js';
import {esc, fmtTime} from '../core/format.js';
import {insightToMarkdown, renderMarkdownPreviewHTML} from '../core/insight_editorial.js';
import {withButtonBusy} from '../core/ui.js';
import {mountFactCheckLoading, openFactCheckConfirmModal, renderFactCheckResultHTML} from './fact_check_panel.js';
import {showToast} from './toast.js';

const VISIBILITY_OPTIONS = [
    {value: 0, label: '公开（所有人可见）'},
    {value: 1, label: '仅关注者可见'},
    {value: 2, label: '仅自己可见'},
];

/**
 * 打开「发布到 NeoDB 长评」统一抽屉。
 * 复用 insightToMarkdown(..., { includeTitleHeading: false }) 与客户端编辑部渲染视图：
 * 标题默认留空，方便用户先阅读渲染后的文案再自行拟定标题并提交。
 */
export async function openNeoDBReviewDrawer({albumId, insightData, targetType = 'album', onPublished}) {
    const normalizedAlbumId = Number(albumId || insightData?.album_id || 0);
    const root = document.getElementById('drawerRoot');
    root.innerHTML = '';

    const backdrop = document.createElement('div');
    backdrop.className = 'drawer-backdrop';
    backdrop.innerHTML = `
        <div class="drawer-panel wide">
            <div class="drawer-header">
                <h3 class="drawer-title">发布到 NeoDB 长评</h3>
                <div class="cell-actions">
                    <button class="icon-btn" data-act="close" title="关闭">×</button>
                </div>
            </div>
            <div class="drawer-body" id="ndRevBody">
                <div class="loading-state">正在检查专辑 NeoDB 绑定与已有长评状态...</div>
            </div>
        </div>
    `;
    root.appendChild(backdrop);

    const close = () => backdrop.remove();
    const body = backdrop.querySelector('#ndRevBody');
    backdrop.addEventListener('click', (e) => {
        if (e.target === backdrop || e.target.closest('[data-act="close"]')) close();
    });

    if (!normalizedAlbumId) {
        body.innerHTML = `
            <div class="alert-banner">
                <span>当前音眸尚未关联到具体专辑，无法发布到 NeoDB（NeoDB 长评仅挂载在专辑条目下）。</span>
            </div>
        `;
        return;
    }

    let reviewState = null;
    try {
        reviewState = await api.get(`/api/albums/${normalizedAlbumId}/neodb/review`);
    } catch (err) {
        const msg = String(err?.message || '');
        const isNotBound = msg.includes('尚未绑定') || err?.status === 404;
        body.innerHTML = `
            <div class="alert-banner" style="flex-direction:column;align-items:flex-start;gap:10px;">
                <span>${isNotBound ? '该专辑尚未绑定 NeoDB 条目，请先绑定后再发布长评。' : `读取 NeoDB 长评状态失败：${esc(msg || '请检查服务配置与网络')}`}</span>
                <a class="btn btn-sm btn-primary" href="#/albums/${normalizedAlbumId}?tab=neodb" data-act="go-bind">前往绑定 NeoDB →</a>
            </div>
        `;
        const goBind = body.querySelector('[data-act="go-bind"]');
        if (goBind) goBind.onclick = () => close();
        return;
    }

    const hasInsightData = !!(insightData && (insightData.analysis_summary || insightData.analysis_by_section || insightData.lyrics_translation || insightData.background_info || insightData.era_context));
    const defaultMarkdown = hasInsightData ? insightToMarkdown(insightData, targetType, {includeTitleHeading: false}) : (reviewState.content || '');
    const isAlbum = targetType === 'album';
    const subjectTitle = (isAlbum ? insightData?.album : insightData?.track) || reviewState.album_title || '';
    const titlePlaceholder = subjectTitle
        ? `阅读下方文案后拟定标题，例如：${isAlbum ? subjectTitle : `《${subjectTitle}》`}听感与 AI 辅助解析`
        : '阅读下方文案后输入你的长评标题...';

    let viewMode = 'preview';
    let currentTitle = hasInsightData ? '' : (reviewState.title || '');
    let currentContent = defaultMarkdown;
    let currentVisibility = hasInsightData ? 0 : Number(reviewState.visibility || 0);
    let currentPostToFediverse = false;
    let factCheckResult = null;

    const existingBannerHTML = reviewState.exists
        ? `
            <div class="alert-banner" style="margin-bottom:14px;display:flex;align-items:center;justify-content:space-between;gap:10px;flex-wrap:wrap;">
                <div>
                    <strong>检测到已有长评</strong>
                    <span class="form-hint" style="margin-left:6px;">
                        ${reviewState.title ? `「${esc(reviewState.title)}」` : ''}${reviewState.created_time ? ` · ${fmtTime(reviewState.created_time)}` : ''}
                        — 本次提交将<strong>覆盖更新</strong>原长评
                    </span>
                </div>
                <div class="cell-actions">
                    ${reviewState.review_url ? `<a class="btn btn-sm" href="${esc(reviewState.review_url)}" target="_blank" rel="noopener">↗ 查看原长评</a>` : ''}
                    <button type="button" class="btn btn-sm" id="ndRevSyncRemoteBtn">同步远端</button>
                    <button type="button" class="btn btn-sm" id="ndRevLoadExistingBtn">载入已有长评</button>
                </div>
            </div>
        `
        : '';

    const render = () => {
        body.innerHTML = `
            <div style="margin-bottom:12px;display:flex;align-items:center;justify-content:space-between;gap:10px;flex-wrap:wrap;">
                <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;">
                    <strong>${esc(reviewState.album_title || subjectTitle || `专辑 #${normalizedAlbumId}`)}</strong>
                    <span class="chip info">${isAlbum ? '专辑音眸' : '曲目音眸 → 所属专辑长评'}</span>
                </div>
                ${reviewState.neodb_url ? `<a class="form-hint" href="${esc(reviewState.neodb_url)}" target="_blank" rel="noopener">↗ NeoDB 专辑页</a>` : ''}
            </div>
            ${existingBannerHTML}
            <div id="ndRevResultHost"></div>
            <div id="ndRevFactCheckHost">
                ${factCheckResult ? `
                    ${renderFactCheckResultHTML(factCheckResult, {checkboxName: 'ndRevFcIssue', compact: true})}
                    ${(factCheckResult.issues || []).length > 0 ? `
                        <div style="display:flex;justify-content:flex-end;gap:8px;margin:-4px 0 12px;">
                            <button type="button" class="btn btn-sm" id="ndRevFcDismissBtn">收起报告</button>
                            <button type="button" class="btn btn-sm btn-primary" id="ndRevFcApplyBtn">应用选中项到草稿</button>
                        </div>
                    ` : ''}
                ` : ''}
            </div>
            <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap;margin-bottom:10px;">
                <div class="segmented-tabs" style="margin-bottom:0;" id="ndRevModeTabs">
                    <button type="button" class="seg-btn ${viewMode === 'preview' ? 'active' : ''}" data-mode="preview">阅读渲染效果</button>
                    <button type="button" class="seg-btn ${viewMode === 'edit' ? 'active' : ''}" data-mode="edit">编辑 Markdown 正文</button>
                </div>
                <div class="cell-actions">
                    <span class="form-hint" id="ndRevCharCount">${currentContent.length} 字</span>
                    ${hasInsightData && Number(insightData?.id) > 0 ? `<button type="button" class="btn btn-sm" id="ndRevFactCheckBtn">${factCheckResult ? '重新核查事实' : '事实核查'}</button>` : ''}
                    ${hasInsightData ? '<button type="button" class="btn btn-sm" id="ndRevResetMdBtn">恢复音眸默认文案</button>' : ''}
                </div>
            </div>
            <div id="ndRevContentHost" style="margin-bottom:16px;">
                ${viewMode === 'preview'
            ? `<div class="panel" style="background:var(--bg-surface-2);max-height:48vh;overflow:auto;">${renderMarkdownPreviewHTML(currentContent)}</div>`
            : `<textarea class="textarea" id="ndRevContentInput" rows="16" style="font-family:var(--mono);font-size:12.5px;line-height:1.6;">${esc(currentContent)}</textarea>
                       <div class="form-hint" style="margin-top:6px;">已自动去掉顶部 <code># 标题</code> 行避免与下方标题重复；你可以在开头补充自己的真实听感。</div>`
        }
            </div>
            <div class="panel" style="background:var(--bg-surface-2);margin-bottom:12px;">
                <div style="display:flex;flex-direction:column;gap:12px;">
                    <div>
                        <label class="form-label" for="ndRevTitleInput">长评标题 <span style="color:var(--danger);">*</span></label>
                        <input class="input" id="ndRevTitleInput" type="text" placeholder="${esc(titlePlaceholder)}" value="${esc(currentTitle)}" style="width:100%;" />
                    </div>
                    <div style="display:flex;align-items:center;justify-content:space-between;gap:14px;flex-wrap:wrap;">
                        <div style="display:flex;align-items:center;gap:14px;flex-wrap:wrap;">
                            <label style="display:inline-flex;align-items:center;gap:6px;font-size:12.5px;color:var(--text-muted);">
                                可见性
                                <select class="select" id="ndRevVisibilitySelect">
                                    ${VISIBILITY_OPTIONS.map((opt) => `<option value="${opt.value}" ${Number(currentVisibility) === opt.value ? 'selected' : ''}>${esc(opt.label)}</option>`).join('')}
                                </select>
                            </label>
                            <label class="checkbox-inline">
                                <input type="checkbox" id="ndRevFediverseCheck" ${currentPostToFediverse ? 'checked' : ''} />
                                同步发布到联邦动态（Fediverse）
                            </label>
                        </div>
                        <div class="cell-actions">
                            <button type="button" class="btn" data-act="close">取消</button>
                            <button type="button" class="btn btn-primary" id="ndRevSubmitBtn">${reviewState.exists ? '覆盖更新 NeoDB 长评' : '确认发布到 NeoDB'}</button>
                        </div>
                    </div>
                </div>
            </div>
        `;

        const titleInput = body.querySelector('#ndRevTitleInput');
        titleInput.oninput = (e) => {
            currentTitle = e.target.value;
        };

        const contentInput = body.querySelector('#ndRevContentInput');
        if (contentInput) {
            contentInput.oninput = (e) => {
                currentContent = e.target.value;
                const countEl = body.querySelector('#ndRevCharCount');
                if (countEl) countEl.textContent = `${currentContent.length} 字`;
            };
        }

        body.querySelector('#ndRevVisibilitySelect').onchange = (e) => {
            currentVisibility = Number(e.target.value);
        };
        body.querySelector('#ndRevFediverseCheck').onchange = (e) => {
            currentPostToFediverse = !!e.target.checked;
        };

        body.querySelector('#ndRevModeTabs').onclick = (e) => {
            const btn = e.target.closest('[data-mode]');
            if (!btn || btn.dataset.mode === viewMode) return;
            viewMode = btn.dataset.mode;
            render();
        };

        const fcBtn = body.querySelector('#ndRevFactCheckBtn');
        if (fcBtn) {
            fcBtn.onclick = async (e) => {
                const choice = await openFactCheckConfirmModal({
                    targetType,
                    insightId: insightData.id,
                    subjectTitle,
                });
                if (!choice) return;
                await withButtonBusy(e.currentTarget, '核查中...', async () => {
                    const fcHost = body.querySelector('#ndRevFactCheckHost');
                    const stopLoading = mountFactCheckLoading(fcHost, {
                        provider: choice.provider,
                        model: choice.model,
                        compact: true
                    });
                    try {
                        factCheckResult = await api.post(
                            `/api/admin/insights/${insightData.id}/fact-check?analysis_target_type=${encodeURIComponent(targetType)}`,
                            {provider: choice.provider, model: choice.model}
                        );
                        showToast('事实核查完成', 'ok');
                        render();
                    } catch (err) {
                        if (fcHost) {
                            fcHost.innerHTML = `<div class="alert-banner" style="border-color:rgba(248,113,113,0.4);background:var(--danger-soft);color:var(--danger);margin-bottom:12px;"><span>事实核查失败：${esc(err?.message || '请检查网络或模型配置')}</span></div>`;
                        }
                    } finally {
                        stopLoading();
                    }
                });
            };
        }
        const fcDismissBtn = body.querySelector('#ndRevFcDismissBtn');
        if (fcDismissBtn) {
            fcDismissBtn.onclick = () => {
                factCheckResult = null;
                render();
            };
        }
        const fcApplyBtn = body.querySelector('#ndRevFcApplyBtn');
        if (fcApplyBtn) {
            fcApplyBtn.onclick = () => {
                const issues = factCheckResult?.issues || [];
                const selected = Array.from(body.querySelectorAll('input[name="ndRevFcIssue"]:checked'))
                    .map((el) => issues[Number(el.value)])
                    .filter(Boolean);
                if (selected.length === 0) {
                    showToast('请先勾选至少一条要应用的修订', 'warn');
                    return;
                }
                let applied = 0;
                let missed = 0;
                for (const item of selected) {
                    const quoted = String(item.quoted_text || '');
                    const fix = String(item.suggested_fix || '');
                    if (quoted && currentContent.includes(quoted)) {
                        currentContent = currentContent.replace(quoted, fix);
                        applied++;
                    } else {
                        missed++;
                    }
                }
                if (applied === 0) {
                    showToast(`未能在草稿中精确匹配所选片段（${missed} 条），可切到编辑模式手动调整`, 'warn');
                    return;
                }
                factCheckResult = null;
                render();
                showToast(missed > 0 ? `已替换草稿 ${applied} 处（${missed} 处未精确命中）` : `已将 ${applied} 处事实修订应用到当前草稿`, 'ok');
            };
        }

        const resetMdBtn = body.querySelector('#ndRevResetMdBtn');
        if (resetMdBtn) {
            resetMdBtn.onclick = () => {
                currentContent = defaultMarkdown;
                viewMode = 'edit';
                render();
                showToast('已恢复音眸默认 Markdown 文案', 'ok');
            };
        }

        const syncRemoteBtn = body.querySelector('#ndRevSyncRemoteBtn');
        if (syncRemoteBtn) {
            syncRemoteBtn.onclick = async (e) => {
                await withButtonBusy(e.currentTarget, '同步中...', async () => {
                    reviewState = await api.get(`/api/albums/${normalizedAlbumId}/neodb/review`, {refresh: 1});
                    if (!hasInsightData && reviewState.exists) {
                        currentTitle = reviewState.title || '';
                        currentContent = reviewState.content || '';
                        currentVisibility = Number(reviewState.visibility || 0);
                    }
                    render();
                    showToast('已从 NeoDB 同步最新长评并更新本地快照', 'ok');
                });
            };
        }

        const loadExistingBtn = body.querySelector('#ndRevLoadExistingBtn');
        if (loadExistingBtn) {
            loadExistingBtn.onclick = () => {
                currentTitle = reviewState.title || '';
                currentContent = reviewState.content || '';
                currentVisibility = Number(reviewState.visibility || 0);
                viewMode = 'edit';
                render();
                showToast('已载入已有长评内容，可继续编辑', 'ok');
            };
        }

        body.querySelector('#ndRevSubmitBtn').onclick = async (e) => {
            const title = currentTitle.trim();
            const content = currentContent.trim();
            if (!title) {
                showToast('请先输入长评标题再提交', 'warn');
                body.querySelector('#ndRevTitleInput')?.focus();
                return;
            }
            if (!content) {
                showToast('长评正文不能为空', 'warn');
                return;
            }
            await withButtonBusy(e.currentTarget, '发布中...', async () => {
                const res = await api.post(`/api/albums/${normalizedAlbumId}/neodb/review`, {
                    title,
                    content,
                    visibility: currentVisibility,
                    post_to_fediverse: currentPostToFediverse,
                });
                reviewState = res;
                showToast(reviewState.review_url ? 'NeoDB 长评已发布' : 'NeoDB 长评已提交', 'ok');
                if (onPublished) onPublished(res);
                const resultHost = body.querySelector('#ndRevResultHost');
                if (resultHost) {
                    const linkURL = res.review_url || res.neodb_url;
                    resultHost.innerHTML = `
                        <div class="alert-banner" style="border-color:var(--ok);background:var(--ok-soft);color:var(--text-main);margin-bottom:14px;display:flex;align-items:center;justify-content:space-between;gap:10px;flex-wrap:wrap;">
                            <span>✓ 已成功发布到 NeoDB 长评：<strong>${esc(res.title || title)}</strong></span>
                            ${linkURL ? `<a class="btn btn-sm btn-primary" href="${esc(linkURL)}" target="_blank" rel="noopener">↗ 查看 NeoDB 长评</a>` : ''}
                        </div>
                    `;
                }
            });
        };
    };

    render();
}

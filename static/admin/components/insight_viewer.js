import {api} from '../core/api.js';
import {esc, fmtTime, llmLogStatusMeta, prettyJSON} from '../core/format.js';
import {downloadInsightMarkdown, insightToMarkdown, renderInsightEditorialHTML} from '../core/insight_editorial.js';
import {copyText, withButtonBusy} from '../core/ui.js';
import {openEditDrawer, openJSONDrawer} from './edit_drawer.js';
import {
    buildFactCheckFeedbackText,
    mountFactCheckLoading,
    openFactCheckConfirmModal,
    renderFactCheckResultHTML
} from './fact_check_panel.js';
import {openNeoDBReviewDrawer} from './neodb_review_drawer.js';
import {showToast} from './toast.js';

const REASON_TAGS = ['不准确', '太空泛', '不贴合歌曲', '缺少关键信息', '结构混乱', '其他'];

/**
 * 统一渲染音眸版本卡片头部（ID、模型、推荐标识、启停状态、累计反馈分值、赞踩数与生成时间），
 * 让专辑详情与曲目详情页直观体现“评分降序、同分最新优先”的真实排序依据。
 */
export function renderInsightVersionHeader(ins, recommendedId = 0) {
    const isRecommended = Number(recommendedId) > 0 && Number(ins.id) === Number(recommendedId);
    const statusChip = ins.is_disabled
        ? '<span class="chip danger">已禁用</span>'
        : '<span class="chip ok">启用中</span>';
    const recChip = isRecommended ? '<span class="chip accent">推荐</span>' : '';
    const score = Number(ins.total_score ?? 0);
    const scoreCls = score > 0 ? 'ok' : (score < 0 ? 'danger' : '');
    const scoreText = score > 0 ? `+${score}` : String(score);
    const likes = Number(ins.like_count ?? 0);
    const dislikes = Number(ins.dislike_count ?? 0);
    const createdText = ins.created_at ? fmtTime(ins.created_at) : '';

    return `
        <div class="cand-title" style="display:flex;align-items:center;justify-content:space-between;flex-wrap:wrap;gap:8px;">
            <div style="display:flex;align-items:center;flex-wrap:wrap;gap:6px;">
                <span>#${esc(ins.id)} · ${esc(ins.llm_provider || 'AI')}</span>
                ${recChip}
                ${statusChip}
                <span class="chip ${scoreCls}" title="按反馈累计分值降序排列，同分按创建时间最新优先">评分 ${esc(scoreText)}</span>
            </div>
            <div style="display:flex;align-items:center;gap:10px;font-size:12px;font-weight:400;color:var(--text-dim);">
                <span>赞 ${likes} / 踩 ${dislikes}</span>
                ${createdText ? `<span>${esc(createdText)}</span>` : ''}
            </div>
        </div>
    `;
}

export async function openInsightViewer({ id, targetType = 'track', onChanged }) {
    const isAlbum = targetType === 'album';
    const root = document.getElementById('drawerRoot');
    root.innerHTML = '';

    const backdrop = document.createElement('div');
    backdrop.className = 'drawer-backdrop';
    backdrop.innerHTML = `
        <div class="drawer-panel wide">
            <div class="drawer-header">
                <h3 class="drawer-title">音眸阅读与审核 #${esc(id)}</h3>
                <div class="cell-actions">
                    <button class="btn btn-sm" data-act="publish-neodb">发布到 NeoDB</button>
                    <button class="btn btn-sm" data-act="export-md">导出 Markdown</button>
                    <button class="btn btn-sm" data-act="edit">在线修订</button>
                    <button class="icon-btn" data-act="close">×</button>
                </div>
            </div>
            <div style="padding:10px 18px 0;">
                <div class="segmented-tabs" style="margin-bottom:0;" id="ivTabs">
                    <button class="seg-btn active" data-tab="read">结构化阅读</button>
                    <button class="seg-btn" data-tab="markdown">Markdown</button>
                    <button class="seg-btn" data-tab="feedback">反馈与评价</button>
                    <button class="seg-btn" data-tab="fact-check">事实核查</button>
                    <button class="seg-btn" data-tab="logs">LLM 调用日志</button>
                    <button class="seg-btn" data-tab="raw">原始 JSON</button>
                </div>
            </div>
            <div class="drawer-body" id="ivBody"><div class="loading-state">正在加载音眸详情...</div></div>
        </div>
    `;
    root.appendChild(backdrop);

    let activeTab = 'read';
    let data = null;
    let factCheckResult = null;

    const close = () => backdrop.remove();
    const body = backdrop.querySelector('#ivBody');

    const renderTab = async () => {
        if (!data) return;
        if (activeTab === 'read') {
            body.innerHTML = `
                <div style="margin-bottom:16px;display:flex;gap:8px;flex-wrap:wrap;align-items:center;">
                    <strong>${esc(isAlbum ? data.album : data.track)}</strong>
                    <span class="form-hint">${esc(data.artist || '')}</span>
                    <span class="chip">${esc(data.llm_provider || '-')}</span>
                    <span class="chip ${data.is_disabled ? 'danger' : 'ok'}">${data.is_disabled ? '已禁用' : '启用中'}</span>
                    <span class="chip">赞 ${data.like_count || 0} / 踩 ${data.dislike_count || 0}</span>
                </div>
                ${renderInsightEditorialHTML(data, targetType)}
            `;
        } else if (activeTab === 'markdown') {
            const md = insightToMarkdown(data, targetType);
            body.innerHTML = `
                <div style="margin-bottom:10px;display:flex;justify-content:flex-end;gap:8px;">
                    <button class="btn btn-sm" id="ivCopyMdBtn">复制 Markdown</button>
                    <button class="btn btn-sm btn-primary" id="ivDownloadMdBtn">下载 .md</button>
                </div>
                <pre class="diff-preview" style="max-height:none;white-space:pre-wrap;word-break:break-word;">${esc(md)}</pre>
            `;
            body.querySelector('#ivCopyMdBtn').onclick = async () => {
                const ok = await copyText(md);
                if (ok) {
                    showToast('已复制 Markdown 到剪贴板', 'ok');
                } else {
                    showToast('复制失败，请手动选择复制', 'warn');
                }
            };
            body.querySelector('#ivDownloadMdBtn').onclick = () => {
                const filename = downloadInsightMarkdown(data, targetType);
                showToast(`已导出 ${filename}`, 'ok');
            };
        } else if (activeTab === 'feedback') {
            body.innerHTML = '<div class="loading-state">加载反馈中...</div>';
            const [sumRes, listRes] = await Promise.all([
                api.get(`/api/insights/${id}/feedback-summary`, { analysis_target_type: targetType }).catch(() => ({})),
                api.get(`/api/insights/${id}/feedbacks`, { analysis_target_type: targetType }).catch(() => ({ feedbacks: [] })),
            ]);
            const fbs = listRes.feedbacks || [];
            body.innerHTML = `
                <div class="panel" style="background:var(--bg-surface-2);">
                    <div class="panel-header"><h4 class="panel-title">反馈摘要</h4></div>
                    <div style="display:flex;gap:10px;flex-wrap:wrap;">
                        <span class="chip ok">点赞 ${sumRes.like_count || 0}</span>
                        <span class="chip danger">点踩 ${sumRes.dislike_count || 0}</span>
                        ${(sumRes.top_reason_codes || []).map((r) => `<span class="chip warn">${esc(r)}</span>`).join('')}
                    </div>
                </div>
                <form class="panel" id="ivFeedbackForm" style="background:var(--bg-surface-2);">
                    <div class="panel-header"><h4 class="panel-title">提交人工审核评价</h4></div>
                    <div style="display:flex;gap:12px;margin-bottom:10px;">
                        <label class="checkbox-inline"><input type="radio" name="score" value="1" checked /> 点赞 (1)</label>
                        <label class="checkbox-inline"><input type="radio" name="score" value="-1" /> 点踩 (-1)</label>
                    </div>
                    <div style="display:flex;gap:8px;flex-wrap:wrap;margin-bottom:10px;">
                        ${REASON_TAGS.map((tag) => `<label class="checkbox-inline"><input type="checkbox" name="reasons" value="${esc(tag)}" /> ${esc(tag)}</label>`).join('')}
                    </div>
                    <textarea class="textarea" name="comment" rows="3" placeholder="输入审核备注或修订建议..."></textarea>
                    <div style="margin-top:8px;display:flex;justify-content:flex-end;">
                        <button type="submit" class="btn btn-primary btn-sm">提交评价</button>
                    </div>
                </form>
                <div class="table-wrap">
                    <table class="data-table">
                        <thead><tr><th>评价</th><th>标签</th><th>评论</th><th>端</th><th>时间</th></tr></thead>
                        <tbody>
                            ${fbs.length === 0 ? '<tr><td colspan="5" class="empty-state">暂无反馈记录</td></tr>' : fbs.map((f) => `
                                <tr>
                                    <td>${f.score > 0 ? '<span class="chip ok">赞</span>' : '<span class="chip danger">踩</span>'}</td>
                                    <td>${esc(f.reason_codes || '-')}</td>
                                    <td>${esc(f.comment || '-')}</td>
                                    <td>${esc(f.source_platform || '-')}</td>
                                    <td>${fmtTime(f.created_at)}</td>
                                </tr>
                            `).join('')}
                        </tbody>
                    </table>
                </div>
            `;
            body.querySelector('#ivFeedbackForm').onsubmit = async (e) => {
                e.preventDefault();
                const f = e.currentTarget;
                const score = Number(f.score.value);
                const reasonCodes = Array.from(f.querySelectorAll('input[name="reasons"]:checked')).map((el) => el.value);
                const endpoint = isAlbum ? `/api/album-insight/${id}/feedback` : `/api/track-insight/${id}/feedback`;
                await api.post(endpoint, { score, comment: f.comment.value.trim(), reason_codes: reasonCodes, source_platform: 'web_admin' });
                showToast('反馈已提交', 'ok');
                if (onChanged) onChanged();
                renderTab();
            };
        } else if (activeTab === 'fact-check') {
            const issues = factCheckResult?.issues || [];
            body.innerHTML = `
                <div class="panel" style="background:var(--bg-surface-2);margin-bottom:12px;">
                    <div style="display:flex;align-items:center;justify-content:space-between;gap:10px;flex-wrap:wrap;">
                        <div>
                            <div style="font-weight:600;font-size:13.5px;margin-bottom:3px;">本地事实包 + 云端客观核查</div>
                            <div class="form-hint">自动聚合本地精确轨序、去时间戳原歌词与元数据作为铁证，仅挑客观硬伤，不改写文风。点击右侧按钮选择厂商与模型并确认执行。</div>
                        </div>
                        <div class="cell-actions">
                            <button type="button" class="btn btn-primary btn-sm" id="ivFcRunBtn">${factCheckResult ? '重新核查' : '开始事实核查'}</button>
                        </div>
                    </div>
                </div>
                <div id="ivFcResultHost">
                    ${factCheckResult ? renderFactCheckResultHTML(factCheckResult, {checkboxName: 'ivFcIssue'}) : '<div class="empty-state">点击右上角「开始事实核查」，选择厂商与模型后检查歌词引用、轨序、封面与典故等客观事实。</div>'}
                </div>
                ${issues.length > 0 ? `
                    <div style="display:flex;justify-content:flex-end;gap:8px;flex-wrap:wrap;">
                        <button type="button" class="btn btn-sm" id="ivFcToFeedbackBtn">转为负向评价</button>
                        <button type="button" class="btn btn-primary btn-sm" id="ivFcApplyBtn">应用选中修订并保存</button>
                    </div>
                ` : ''}
            `;

            const runBtn = body.querySelector('#ivFcRunBtn');
            if (runBtn) {
                runBtn.onclick = async (e) => {
                    const choice = await openFactCheckConfirmModal({
                        targetType,
                        insightId: id,
                        subjectTitle: isAlbum ? (data.album || '') : (data.track || ''),
                    });
                    if (!choice) return;
                    await withButtonBusy(e.currentTarget, '核查中...', async () => {
                        const resultHost = body.querySelector('#ivFcResultHost');
                        const stopLoading = mountFactCheckLoading(resultHost, {
                            provider: choice.provider,
                            model: choice.model
                        });
                        try {
                            factCheckResult = await api.post(
                                `/api/admin/insights/${id}/fact-check?analysis_target_type=${encodeURIComponent(targetType)}`,
                                {provider: choice.provider, model: choice.model}
                            );
                            showToast('事实核查完成', 'ok');
                            renderTab();
                        } catch (err) {
                            if (resultHost) {
                                resultHost.innerHTML = `<div class="alert-banner" style="border-color:rgba(248,113,113,0.4);background:var(--danger-soft);color:var(--danger);"><span>事实核查失败：${esc(err?.message || '请检查网络或模型配置')}</span></div>`;
                            }
                        } finally {
                            stopLoading();
                        }
                    });
                };
            }
            const getSelectedIssues = () => Array.from(body.querySelectorAll('input[name="ivFcIssue"]:checked'))
                .map((el) => issues[Number(el.value)])
                .filter(Boolean);

            const applyBtn = body.querySelector('#ivFcApplyBtn');
            if (applyBtn) {
                applyBtn.onclick = async (e) => {
                    const selected = getSelectedIssues();
                    if (selected.length === 0) {
                        showToast('请先勾选至少一条要应用的修订', 'warn');
                        return;
                    }
                    const topLevelKeys = new Set(['analysis_summary', 'background_info', 'era_context']);
                    const payload = {};
                    let sectionObj = null;
                    if (data.analysis_by_section && typeof data.analysis_by_section === 'object') {
                        sectionObj = {...data.analysis_by_section};
                    } else if (typeof data.analysis_by_section === 'string') {
                        try {
                            sectionObj = JSON.parse(data.analysis_by_section);
                        } catch {
                            sectionObj = null;
                        }
                    }
                    let appliedCount = 0;
                    let missedCount = 0;
                    for (const item of selected) {
                        const key = String(item.section_key || '').trim();
                        const quoted = String(item.quoted_text || '');
                        const fix = String(item.suggested_fix || '');
                        if (!key || !quoted) {
                            missedCount++;
                            continue;
                        }
                        if (topLevelKeys.has(key)) {
                            const cur = String(payload[key] !== undefined ? payload[key] : (data[key] || ''));
                            if (cur.includes(quoted)) {
                                payload[key] = cur.replace(quoted, fix);
                                appliedCount++;
                            } else {
                                missedCount++;
                            }
                        } else if (sectionObj && typeof sectionObj[key] === 'string') {
                            if (sectionObj[key].includes(quoted)) {
                                sectionObj[key] = sectionObj[key].replace(quoted, fix);
                                payload.analysis_by_section = sectionObj;
                                appliedCount++;
                            } else {
                                missedCount++;
                            }
                        } else {
                            missedCount++;
                        }
                    }
                    if (appliedCount === 0) {
                        showToast(`未能在原文中精确匹配所选片段（${missedCount} 条），请使用在线修订手动修改`, 'warn');
                        return;
                    }
                    await withButtonBusy(e.currentTarget, '保存中...', async () => {
                        await api.put(`/api/admin/insights/${id}?analysis_target_type=${encodeURIComponent(targetType)}`, payload);
                        data = await api.get(`/api/insights/${id}`, {analysis_target_type: targetType});
                        showToast(missedCount > 0 ? `已应用 ${appliedCount} 条修订（${missedCount} 条未精确命中）` : `已应用 ${appliedCount} 条事实修订并保存`, 'ok');
                        if (onChanged) onChanged();
                        factCheckResult = null;
                        activeTab = 'read';
                        backdrop.querySelectorAll('#ivTabs .seg-btn').forEach((b) => b.classList.toggle('active', b.dataset.tab === activeTab));
                        await renderTab();
                    });
                };
            }
            const toFbBtn = body.querySelector('#ivFcToFeedbackBtn');
            if (toFbBtn) {
                toFbBtn.onclick = async (e) => {
                    const selected = getSelectedIssues();
                    if (selected.length === 0) {
                        showToast('请先勾选要转为负向评价的问题', 'warn');
                        return;
                    }
                    const comment = buildFactCheckFeedbackText(selected, factCheckResult?.checker_provider);
                    const endpoint = isAlbum ? `/api/album-insight/${id}/feedback` : `/api/track-insight/${id}/feedback`;
                    await withButtonBusy(e.currentTarget, '提交中...', async () => {
                        await api.post(endpoint, {
                            score: -1,
                            comment,
                            reason_codes: ['不准确'],
                            source_platform: 'web_admin'
                        });
                        showToast('已转为负向评价，下次重生成时将自动生效', 'ok');
                        if (onChanged) onChanged();
                    });
                };
            }
        } else if (activeTab === 'logs') {
            body.innerHTML = '<div class="loading-state">加载调用日志...</div>';
            const res = await api.get(`/api/insights/${id}/logs`, { analysis_target_type: targetType }).catch(() => ({ logs: [] }));
            const logs = res.logs || [];
            body.innerHTML = `
                <div class="table-wrap">
                    <table class="data-table">
                        <thead><tr><th>ID</th><th>模型</th><th>步骤</th><th>状态</th><th>耗时</th><th>详情</th></tr></thead>
                        <tbody>
                            ${logs.length === 0 ? '<tr><td colspan="6" class="empty-state">暂无关联调用日志</td></tr>' : logs.map((l) => {
                                const sm = llmLogStatusMeta(l.status);
                                return `<tr>
                                    <td class="cell-mono">#${l.id}</td>
                                    <td>${esc(l.provider)} / ${esc(l.model)}</td>
                                    <td>${esc(l.call_type || '-')}</td>
                                    <td><span class="chip ${sm.cls}">${esc(sm.text)}</span></td>
                                    <td class="cell-mono">${l.duration_ms || 0}ms</td>
                                    <td><button class="btn btn-sm" data-log-id="${l.id}">JSON</button></td>
                                </tr>`;
                            }).join('')}
                        </tbody>
                    </table>
                </div>
            `;
            body.onclick = async (e) => {
                const logId = Number(e.target.closest('[data-log-id]')?.dataset.logId);
                if (!logId) return;
                const full = await api.get(`/api/admin/llm-call-logs/${logId}`);
                openJSONDrawer({title: `LLM 调用日志 #${logId}`, data: full});
            };
        } else {
            body.innerHTML = `<pre class="diff-preview" style="max-height:none;">${esc(prettyJSON(data))}</pre>`;
        }
    };

    backdrop.querySelector('#ivTabs').onclick = (e) => {
        const btn = e.target.closest('[data-tab]');
        if (!btn) return;
        activeTab = btn.dataset.tab;
        backdrop.querySelectorAll('#ivTabs .seg-btn').forEach((b) => b.classList.toggle('active', b.dataset.tab === activeTab));
        renderTab();
    };
    backdrop.addEventListener('click', (e) => {
        if (e.target === backdrop) { close(); return; }
        const act = e.target.closest('[data-act]')?.dataset.act;
        if (act === 'close') close();
        else if (act === 'publish-neodb' && data) {
            openNeoDBReviewDrawer({albumId: Number(data.album_id || 0), insightData: data, targetType});
        } else if (act === 'export-md' && data) {
            const filename = downloadInsightMarkdown(data, targetType);
            showToast(`已导出 ${filename}`, 'ok');
        }
        else if (act === 'edit' && data) {
            const fields = [
                { name: 'analysis_summary', label: '核心总结', type: 'textarea', rows: 6, full: true },
                ...(!isAlbum ? [{ name: 'lyrics_translation', label: '歌词翻译', type: 'textarea', rows: 6, full: true }] : []),
                { name: 'background_info', label: '背景信息', type: 'textarea', rows: 5, full: true },
                { name: 'era_context', label: '时代语境', type: 'textarea', rows: 4, full: true },
                { name: 'analysis_by_section', label: '分段解析', type: 'textarea', rows: 6, full: true },
                { name: 'is_disabled', label: '已禁用', type: 'checkbox' },
            ];
            openEditDrawer({
                title: `修订${isAlbum ? '专辑' : '曲目'}音眸 #${id}`,
                initial: data, fields, wide: true,
                onSave: async (p) => {
                    await api.put(`/api/admin/insights/${id}?analysis_target_type=${targetType}`, p);
                    showToast('音眸修订已保存', 'ok');
                    if (onChanged) onChanged();
                    openInsightViewer({ id, targetType, onChanged });
                },
            });
        }
    });

    try {
        data = await api.get(`/api/insights/${id}`, { analysis_target_type: targetType });
        await renderTab();
    } catch {
        body.innerHTML = '<div class="empty-state">加载音眸详情失败</div>';
    }
}

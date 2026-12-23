import { api } from '../core/api.js';
import { esc, fmtTime, prettyJSON, llmLogStatusMeta } from '../core/format.js';
import { openEditDrawer, openJSONDrawer } from './edit_drawer.js';
import { showToast } from './toast.js';

const REASON_TAGS = ['不准确', '太空泛', '不贴合歌曲', '缺少关键信息', '结构混乱', '其他'];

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
                    <button class="btn btn-sm" data-act="edit">在线修订</button>
                    <button class="icon-btn" data-act="close">×</button>
                </div>
            </div>
            <div style="padding:10px 18px 0;">
                <div class="segmented-tabs" style="margin-bottom:0;" id="ivTabs">
                    <button class="seg-btn active" data-tab="read">结构化阅读</button>
                    <button class="seg-btn" data-tab="feedback">反馈与评价</button>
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

    const close = () => backdrop.remove();
    const body = backdrop.querySelector('#ivBody');

    const renderSection = (title, content) => {
        if (!content) return '';
        const text = typeof content === 'object' ? JSON.stringify(content, null, 2) : String(content);
        return `
            <div class="panel" style="background:var(--bg-surface-2);margin-bottom:12px;">
                <div class="panel-header" style="margin-bottom:6px;"><h4 class="panel-title">${esc(title)}</h4></div>
                <div style="white-space:pre-wrap;word-break:break-word;line-height:1.65;font-size:13px;">${esc(text)}</div>
            </div>
        `;
    };

    const renderTab = async () => {
        if (!data) return;
        if (activeTab === 'read') {
            body.innerHTML = `
                <div style="margin-bottom:12px;display:flex;gap:8px;flex-wrap:wrap;align-items:center;">
                    <strong>${esc(isAlbum ? data.album : data.track)}</strong>
                    <span class="form-hint">${esc(data.artist || '')}</span>
                    <span class="chip">${esc(data.llm_provider || '-')}</span>
                    <span class="chip ${data.is_disabled ? 'danger' : 'ok'}">${data.is_disabled ? '已禁用' : '启用中'}</span>
                    <span class="chip">赞 ${data.like_count || 0} / 踩 ${data.dislike_count || 0}</span>
                </div>
                ${renderSection('核心总结 (analysis_summary)', data.analysis_summary)}
                ${!isAlbum ? renderSection('歌词翻译 (lyrics_translation)', data.lyrics_translation) : ''}
                ${renderSection('背景信息 (background_info)', data.background_info)}
                ${renderSection('时代语境 (era_context)', data.era_context)}
                ${renderSection('分段解析 (analysis_by_section)', prettyJSON(data.analysis_by_section))}
            `;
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
                openJSONDrawer({ title: `LLM 调用日志 #${logId}`, data: { ...full, request_json: prettyJSON(full.request_json), response_json: prettyJSON(full.response_json) } });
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

import {api} from '../core/api.js';
import {navigate} from '../core/router.js';
import {artistLinkHTML} from '../core/artist_nav.js';
import {esc, fmtTime, jobStatusMeta, llmLogStatusMeta} from '../core/format.js';
import {openJSONDrawer} from '../components/edit_drawer.js';
import {openInsightViewer} from '../components/insight_viewer.js';
import {confirmAction} from '../components/confirm_modal.js';
import {showToast} from '../components/toast.js';

const STEP_STATUS_TEXT = {
    pending: '待执行',
    running: '执行中',
    completed: '已完成',
    degraded: '已降级',
    failed: '失败',
    skipped: '已跳过',
};

function fmtStepDuration(ms) {
    if (typeof ms !== 'number' || !Number.isFinite(ms) || ms < 0) return '';
    if (ms < 1000) return `${ms}ms`;
    const sec = ms / 1000;
    return sec < 60 ? `${sec.toFixed(1)}s` : `${Math.floor(sec / 60)}m ${(sec % 60).toFixed(0)}s`;
}

export async function renderInsightJobDetail(root, ctx) {
    const jobId = ctx.id;
    if (!jobId) { root.innerHTML = '<div class="empty-state">无效的任务 ID</div>'; return; }

    let pollTimer = null;
    let alive = true;

    const stopPolling = () => {
        if (pollTimer) { clearTimeout(pollTimer); pollTimer = null; }
    };

    const cleanupCheck = () => {
        if (!window.location.hash.includes(`/insight-jobs/${encodeURIComponent(jobId)}`) && !window.location.hash.includes(`/insight-jobs/${jobId}`)) {
            alive = false;
            stopPolling();
            window.removeEventListener('sl:insight-job-updated', onWS);
            window.removeEventListener('hashchange', cleanupCheck);
        }
    };

    const load = async () => {
        if (!alive) return;
        const res = await api.get(`/api/insight-jobs/${encodeURIComponent(jobId)}`);
        if (!alive) return;
        const job = res.job || res;
        const callLogs = res.call_logs || [];
        const steps = job.steps || [];
        const jm = jobStatusMeta(job.status);

        ctx.setBreadcrumb([
            { label: '音眸任务队列', href: '#/insight-jobs' },
            { label: `${job.track || job.album || job.id}` },
        ]);

        root.innerHTML = `
            <div class="entity-hero">
                <div class="entity-hero-left">
                    <div class="entity-cover">◌</div>
                    <div class="entity-meta">
                        <h1 class="entity-title">${esc(job.track || job.album || job.id)}</h1>
                        <div class="entity-subtitle">${artistLinkHTML(job.artist, 0, { cls: '' })} · ${job.analysis_target_type === 'album' ? '专辑分析' : '曲目分析'} · ${esc(job.provider_display_name || job.provider)} / ${esc(job.model_display_name || job.model)}</div>
                        <div class="entity-pills">
                            <span class="chip ${jm.cls}" title="${esc(jm.desc)}">${esc(jm.text)} ${job.progress || 0}%</span>
                            <span class="code-inline">${esc(job.id)}</span>
                            ${job.album_id > 0 ? `<a class="fk-link" href="#/albums/${job.album_id}">专辑 #${job.album_id} →</a>` : ''}
                            ${job.result_insight_id > 0 ? `<button class="btn btn-sm btn-primary" id="ijViewResultBtn">阅读音眸产物 #${job.result_insight_id}</button>` : ''}
                        </div>
                    </div>
                </div>
                <div class="entity-actions">
                    <button class="btn" id="ijBackBtn">← 返回队列</button>
                    ${(job.status === 'queued' || job.status === 'running') ? '<button class="btn" id="ijCancelBtn">取消任务</button>' : ''}
                    ${(job.status === 'failed' || job.status === 'canceled') ? '<button class="btn btn-primary" id="ijRetryBtn">重试</button><button class="btn btn-danger" id="ijDelBtn">删除</button>' : ''}
                </div>
            </div>

            ${job.error_message ? `<div class="alert-banner" style="border-color:rgba(248,113,113,0.4);background:var(--danger-soft);color:var(--danger);"><span>错误信息：${esc(job.error_message)}</span></div>` : ''}

            <div class="split-grid">
                <section class="panel">
                    <div class="panel-header">
                        <h3 class="panel-title">执行步骤时间线 (${steps.length})</h3>
                        ${(job.status === 'queued' || job.status === 'running') ? '<span class="chip info">自动同步中</span>' : ''}
                    </div>
                    <div class="timeline-steps">
                        ${steps.length === 0 ? `<div class="empty-state">${esc(job.current_step || '暂无步骤明细')}</div>` : steps.map((s) => {
            const note = s.note || s.message || s.detail || '';
            const dur = fmtStepDuration(s.duration_ms);
            return `
                            <div class="step-node ${esc(s.status || '')}">
                                <span class="step-dot"></span>
                                <div>
                                    <div><strong>${esc(s.label || s.title || s.code)}</strong> <span class="chip">${esc(STEP_STATUS_TEXT[s.status] || s.status || '-')}</span>${dur ? ` <span class="form-hint cell-mono">${esc(dur)}</span>` : ''}</div>
                                    ${note ? `<div class="form-hint">${esc(note)}</div>` : ''}
                                </div>
                            </div>
                        `;
        }).join('')}
                    </div>
                </section>
                <section class="panel">
                    <div class="panel-header"><h3 class="panel-title">关联 LLM 调用流水 (${callLogs.length})</h3></div>
                    <div class="table-wrap">
                        <table class="data-table">
                            <thead><tr><th>ID</th><th>步骤</th><th>状态</th><th>耗时</th><th>详情</th></tr></thead>
                            <tbody>
                                ${callLogs.length === 0 ? '<tr><td colspan="5" class="empty-state">暂无调用流水</td></tr>' : callLogs.map((l) => {
                                    const sm = llmLogStatusMeta(l.status);
                                    return `<tr>
                                        <td class="cell-mono">#${l.id}</td>
                                        <td>${esc(l.call_type || '-')}</td>
                                        <td><span class="chip ${sm.cls}">${esc(sm.text)}</span></td>
                                        <td class="cell-mono">${l.duration_ms || 0}ms</td>
                                        <td><button class="btn btn-sm" data-log-id="${l.id}">JSON</button></td>
                                    </tr>`;
                                }).join('')}
                            </tbody>
                        </table>
                    </div>
                    <div class="form-hint" style="margin-top:8px;">创建时间：${fmtTime(job.created_at)} · 更新时间：${fmtTime(job.updated_at)}</div>
                </section>
            </div>
        `;

        root.querySelector('#ijBackBtn').onclick = () => navigate('/insight-jobs');
        root.querySelector('#ijViewResultBtn')?.addEventListener('click', () => {
            openInsightViewer({ id: job.result_insight_id, targetType: job.analysis_target_type });
        });
        root.querySelector('#ijCancelBtn')?.addEventListener('click', async () => { await api.post(`/api/insight-jobs/${jobId}/cancel`); showToast('已请求取消', 'ok'); load(); });
        root.querySelector('#ijRetryBtn')?.addEventListener('click', async () => {
            const r = await api.post(`/api/insight-jobs/${jobId}/retry`);
            showToast('已重新入队', 'ok');
            if (r.job?.id) navigate(`/insight-jobs/${encodeURIComponent(r.job.id)}`);
            else load();
        });
        root.querySelector('#ijDelBtn')?.addEventListener('click', async () => {
            const ok = await confirmAction({ title: '删除任务', message: `确认删除任务 ${esc(jobId)}？`, confirmText: '删除', danger: true });
            if (!ok) return;
            await api.del(`/api/insight-jobs/${jobId}`);
            showToast('已删除', 'ok');
            navigate('/insight-jobs');
        });
        root.onclick = async (e) => {
            const logId = Number(e.target.closest('[data-log-id]')?.dataset.logId);
            if (!logId) return;
            const full = await api.get(`/api/admin/llm-call-logs/${logId}`);
            openJSONDrawer({title: `LLM 调用日志 #${logId}`, data: full});
        };

        stopPolling();
        if (job.status === 'queued' || job.status === 'running') {
            pollTimer = setTimeout(load, 3000);
        }
    };

    const onWS = (e) => {
        const eventId = e.detail?.job?.id || e.detail?.data?.id || e.detail?.id || '';
        if (!eventId || eventId === jobId) load();
    };
    window.addEventListener('sl:insight-job-updated', onWS);
    window.addEventListener('hashchange', cleanupCheck);
    ctx.setPageRefresh(load);
    await load();
}

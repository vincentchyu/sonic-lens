import { api } from '../core/api.js';
import { artistLinkHTML } from '../core/artist_nav.js';
import { esc, fmtTime, jobStatusMeta, filterChip } from '../core/format.js';
import { renderDataTable } from '../components/data_table.js';
import { openInsightViewer } from '../components/insight_viewer.js';
import { confirmAction } from '../components/confirm_modal.js';
import { showToast } from '../components/toast.js';

export async function renderInsightJobs(root, ctx) {
    const state = {
        tab: ctx.params.tab || 'monitor',
        status: ctx.params.status || '',
        target: ctx.params.target || '',
        keyword: ctx.params.keyword || '',
        limit: 50,
        offset: 0,
    };

    root.innerHTML = `
        <div class="page-header">
            <div>
                <h1 class="page-title">音眸异步任务队列 (insight_job)</h1>
                <p class="page-subtitle">实时 WebSocket + 兜底同步 · 执行监控置顶展示活跃与失败任务，支持重试、取消、清理与直达产物审核</p>
            </div>
        </div>
        <div class="kpi-grid" id="ijSummaryGrid"></div>
        <div class="segmented-tabs" id="ijTabs">
            <button class="seg-btn ${state.tab === 'monitor' ? 'active' : ''}" data-tab="monitor">执行监控</button>
            <button class="seg-btn ${state.tab === 'list' ? 'active' : ''}" data-tab="list">全部任务</button>
        </div>
        <div id="ijFilterBar" class="filter-bar" style="${state.tab === 'list' ? '' : 'display:none;'}">
            <input class="input" id="ijKeyword" placeholder="搜索曲目/专辑/模型..." value="${esc(state.keyword)}" style="width:220px;" />
            <select class="select" id="ijStatus">
                <option value="">全部状态</option>
                <option value="queued" ${state.status === 'queued' ? 'selected' : ''}>已排队 (queued)</option>
                <option value="running" ${state.status === 'running' ? 'selected' : ''}>执行中 (running)</option>
                <option value="completed" ${state.status === 'completed' ? 'selected' : ''}>已完成 (completed)</option>
                <option value="failed" ${state.status === 'failed' ? 'selected' : ''}>失败 (failed)</option>
                <option value="canceled" ${state.status === 'canceled' ? 'selected' : ''}>已取消 (canceled)</option>
            </select>
            <select class="select" id="ijTarget">
                <option value="">全部对象</option>
                <option value="track" ${state.target === 'track' ? 'selected' : ''}>曲目任务</option>
                <option value="album" ${state.target === 'album' ? 'selected' : ''}>专辑任务</option>
            </select>
            <button class="btn btn-primary" id="ijSearchBtn">查询</button>
        </div>
        <div id="ijContentHost"></div>
    `;

    const renderSummary = (jobs) => {
        const counts = { all: jobs.length, active: 0, failed: 0, completed: 0, canceled: 0 };
        jobs.forEach((j) => {
            if (j.status === 'queued' || j.status === 'running') counts.active++;
            else if (j.status === 'failed') counts.failed++;
            else if (j.status === 'completed') counts.completed++;
            else if (j.status === 'canceled') counts.canceled++;
        });
        const cards = [
            { label: '近期快照总数', val: counts.all, cls: '', status: '' },
            { label: '执行中 / 排队中', val: counts.active, cls: counts.active > 0 ? 'warn' : 'ok', status: 'running' },
            { label: '失败待处理', val: counts.failed, cls: counts.failed > 0 ? 'danger' : 'ok', status: 'failed' },
            { label: '已完成', val: counts.completed, cls: 'ok', status: 'completed' },
            { label: '已取消', val: counts.canceled, cls: '', status: 'canceled' },
        ];
        const grid = root.querySelector('#ijSummaryGrid');
        grid.innerHTML = cards.map((c) => `
            <div class="kpi-card ${c.cls}" style="cursor:pointer;" data-kpi-status="${c.status}">
                <span class="kpi-label">${esc(c.label)}</span>
                <span class="kpi-value">${c.val}</span>
            </div>
        `).join('');
        grid.onclick = (e) => {
            const card = e.target.closest('[data-kpi-status]');
            if (!card) return;
            state.status = card.dataset.kpiStatus;
            state.tab = 'list';
            state.offset = 0;
            root.querySelector('#ijStatus').value = state.status;
            syncTabUI();
            load();
        };
    };

    const syncTabUI = () => {
        root.querySelectorAll('#ijTabs .seg-btn').forEach((b) => b.classList.toggle('active', b.dataset.tab === state.tab));
        root.querySelector('#ijFilterBar').style.display = state.tab === 'list' ? '' : 'none';
    };

    const load = async () => {
        const snapshot = await api.get('/api/insight-jobs', { limit: 120, offset: 0 });
        const allJobs = snapshot.jobs || [];
        renderSummary(allJobs);

        const host = root.querySelector('#ijContentHost');
        if (state.tab === 'monitor') {
            // 监控页不走 renderDataTable，需清掉列表页遗留的置底弹性标记，恢复自然文档流。
            host.classList.remove('table-host-fill');
            root.querySelector('.console-content')?.classList.remove('console-content-fill');
            const active = allJobs.filter((j) => j.status === 'queued' || j.status === 'running');
            const needAction = allJobs.filter((j) => j.status === 'failed' || j.status === 'canceled');
            const recentDone = allJobs.filter((j) => j.status === 'completed').slice(0, 8);

            const renderCards = (items, emptyText) => {
                if (!items.length) return `<div class="empty-state">${esc(emptyText)}</div>`;
                return `<div class="split-grid">${items.map((j) => {
                    const jm = jobStatusMeta(j.status);
                    return `
                        <div class="cand-card" data-job-id="${esc(j.id)}">
                            <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;">
                                <a class="entity-link" href="#/insight-jobs/${encodeURIComponent(j.id)}">${esc(j.track || j.album || j.id)}</a>
                                <span class="chip ${jm.cls}">${esc(jm.text)} ${j.progress || 0}%</span>
                            </div>
                            <div class="cand-meta">
                                <span>${artistLinkHTML(j.artist, 0, { cls: '' })}</span>
                                <span>${esc(j.analysis_target_type)}</span>
                                <span>${esc(j.provider_display_name || j.provider)} / ${esc(j.model_display_name || j.model)}</span>
                            </div>
                            <div class="form-hint">${esc(j.current_step || j.error_message || '')}</div>
                            <div class="cell-actions">
                                <a class="btn btn-sm" href="#/insight-jobs/${encodeURIComponent(j.id)}">详情时间线</a>
                                ${j.result_insight_id > 0 ? `<button class="btn btn-sm btn-primary" data-view-ins="${j.result_insight_id}" data-view-type="${esc(j.analysis_target_type)}">阅读产物</button>` : ''}
                                ${(j.status === 'queued' || j.status === 'running') ? '<button class="btn btn-sm" data-job-act="cancel">取消</button>' : ''}
                                ${(j.status === 'failed' || j.status === 'canceled') ? '<button class="btn btn-sm btn-primary" data-job-act="retry">重试</button><button class="btn btn-sm btn-danger" data-job-act="delete">删除</button>' : ''}
                            </div>
                        </div>
                    `;
                }).join('')}</div>`;
            };

            host.innerHTML = `
                <section class="panel">
                    <div class="panel-header"><h3 class="panel-title">进行中 / 排队中 (${active.length})</h3></div>
                    ${renderCards(active, '当前没有正在执行的音眸任务')}
                </section>
                <section class="panel">
                    <div class="panel-header"><h3 class="panel-title">失败 / 已取消待处理 (${needAction.length})</h3></div>
                    ${renderCards(needAction, '当前没有失败或已取消任务')}
                </section>
                <section class="panel">
                    <div class="panel-header"><h3 class="panel-title">最近已完成 (${recentDone.length})</h3></div>
                    ${renderCards(recentDone, '暂无已完成任务')}
                </section>
            `;
            host.onclick = async (e) => {
                const viewBtn = e.target.closest('[data-view-ins]');
                if (viewBtn) {
                    openInsightViewer({ id: Number(viewBtn.dataset.viewIns), targetType: viewBtn.dataset.viewType, onChanged: load });
                    return;
                }
                const actBtn = e.target.closest('[data-job-act]');
                if (!actBtn) return;
                const jobId = actBtn.closest('[data-job-id]')?.dataset.jobId;
                const act = actBtn.dataset.jobAct;
                if (act === 'cancel') { await api.post(`/api/insight-jobs/${jobId}/cancel`); showToast('已请求取消', 'ok'); load(); }
                else if (act === 'retry') { await api.post(`/api/insight-jobs/${jobId}/retry`); showToast('已重新入队', 'ok'); load(); }
                else if (act === 'delete') {
                    const ok = await confirmAction({ title: '删除任务', message: `确认删除任务 ${esc(jobId)}？`, confirmText: '删除', danger: true });
                    if (!ok) return;
                    await api.del(`/api/insight-jobs/${jobId}`);
                    showToast('已删除任务', 'ok'); load();
                }
            };
            return;
        }

        const res = await api.get('/api/insight-jobs', {
            status: state.status, analysis_target_type: state.target, keyword: state.keyword,
            limit: state.limit, offset: state.offset,
        });
        renderDataTable({
            container: host,
            rows: res.jobs || [], total: res.total || 0, limit: state.limit, offset: state.offset,
            onPageChange: (n) => { state.offset = n; load(); },
            onChipFilter: (key, val) => {
                if (key === 'status') { state.status = val; root.querySelector('#ijStatus').value = val; }
                state.offset = 0; load();
            },
            onRowAction: async (act, row) => {
                if (act === 'view_ins' && row.result_insight_id > 0) {
                    openInsightViewer({ id: row.result_insight_id, targetType: row.analysis_target_type, onChanged: load });
                } else if (act === 'retry') {
                    await api.post(`/api/insight-jobs/${row.id}/retry`); showToast('已重新入队', 'ok'); load();
                } else if (act === 'cancel') {
                    await api.post(`/api/insight-jobs/${row.id}/cancel`); showToast('已请求取消', 'ok'); load();
                } else if (act === 'delete') {
                    const ok = await confirmAction({ title: '删除任务', message: `确认删除任务 ${esc(row.id)}？`, confirmText: '删除', danger: true });
                    if (!ok) return;
                    await api.del(`/api/insight-jobs/${row.id}`); showToast('已删除任务', 'ok'); load();
                }
            },
            columns: [
                { key: 'id', label: 'Job ID', cls: 'cell-mono', render: (r) => `<a class="fk-link" href="#/insight-jobs/${encodeURIComponent(r.id)}">${esc(String(r.id).slice(0, 10))}…</a>` },
                { key: 'target', label: '任务对象（点击查看详情）', render: (r) => `<a class="entity-link" href="#/insight-jobs/${encodeURIComponent(r.id)}">${esc(r.track || r.album)}</a><div class="form-hint">${artistLinkHTML(r.artist, 0, { cls: 'form-hint' })} · ${esc(r.analysis_target_type)}</div>` },
                { key: 'model', label: '平台/模型', render: (r) => `${esc(r.provider_display_name || r.provider)} / ${esc(r.model_display_name || r.model)}` },
                { key: 'status', label: '状态/进度', render: (r) => {
                    const jm = jobStatusMeta(r.status);
                    return `${filterChip(`${jm.text} ${r.progress || 0}%`, jm.cls, 'status', r.status, `${jm.desc}（点击筛选）`)}<div class="form-hint">${esc(r.current_step || '')}</div>`;
                }},
                { key: 'updated_at', label: '更新时间', render: (r) => fmtTime(r.updated_at) },
                { key: 'actions', label: '操作', render: (r) => `<div class="cell-actions">${r.result_insight_id > 0 ? '<button class="btn btn-sm btn-primary" data-row-action="view_ins">阅读产物</button>' : ''}${(r.status === 'queued' || r.status === 'running') ? '<button class="btn btn-sm" data-row-action="cancel">取消</button>' : ''}${(r.status === 'failed' || r.status === 'canceled') ? '<button class="btn btn-sm" data-row-action="retry">重试</button><button class="btn btn-sm btn-danger" data-row-action="delete">删除</button>' : ''}</div>` },
            ],
        });
    };

    root.querySelector('#ijTabs').onclick = (e) => {
        const btn = e.target.closest('[data-tab]');
        if (!btn) return;
        state.tab = btn.dataset.tab;
        syncTabUI();
        load();
    };
    root.querySelector('#ijSearchBtn').onclick = () => {
        state.keyword = root.querySelector('#ijKeyword').value.trim();
        state.status = root.querySelector('#ijStatus').value;
        state.target = root.querySelector('#ijTarget').value;
        state.offset = 0;
        load();
    };

    const onWS = () => { load(); };
    window.addEventListener('sl:insight-job-updated', onWS);
    ctx.setPageRefresh(load);
    await load();
}

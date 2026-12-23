import { api } from '../core/api.js';
import { esc, fmtTime, prettyJSON, llmLogStatusMeta, filterChip } from '../core/format.js';
import { renderDataTable } from '../components/data_table.js';
import { openJSONDrawer } from '../components/edit_drawer.js';
import { confirmAction } from '../components/confirm_modal.js';
import { showToast } from '../components/toast.js';

export async function renderLLMLogs(root, ctx) {
    const state = {
        keyword: ctx.params.keyword || '',
        job_id: ctx.params.job_id || '',
        provider: '',
        status: '',
        limit: 50,
        offset: 0,
    };

    root.innerHTML = `
        <div class="page-header">
            <div>
                <h1 class="page-title">LLM 调用日志 (llm_call_logs)</h1>
                <p class="page-subtitle">全库体积最大表 · 列表轻量查询，按需查看完整 Request/Response JSON 并支持按天数预演清理</p>
            </div>
            <div class="page-actions">
                <button class="btn btn-danger" id="llCleanupBtn">按保留天数清理</button>
            </div>
        </div>
        <div class="filter-bar">
            <input class="input" id="llKeyword" placeholder="搜索曲目/错误..." value="${esc(state.keyword)}" style="width:200px;" />
            <input class="input" id="llJobId" placeholder="job_id" value="${esc(state.job_id)}" style="width:180px;" />
            <input class="input" id="llProvider" placeholder="provider" style="width:120px;" />
            <select class="select" id="llStatus">
                <option value="">全部状态</option>
                <option value="success">成功 (success)</option>
                <option value="failed">失败 (failed)</option>
            </select>
            <button class="btn btn-primary" id="llSearchBtn">查询</button>
        </div>
        <div id="llTableHost"></div>
    `;

    const load = async () => {
        const res = await api.get('/api/admin/llm-call-logs', state);
        renderDataTable({
            container: root.querySelector('#llTableHost'),
            rows: res.items || [], total: res.total || 0, limit: state.limit, offset: state.offset,
            onPageChange: (n) => { state.offset = n; load(); },
            onChipFilter: (key, val) => {
                if (key === 'status') { state.status = val; root.querySelector('#llStatus').value = val; }
                else if (key === 'provider') { state.provider = val; root.querySelector('#llProvider').value = val; }
                state.offset = 0; load();
            },
            onRowAction: async (act, row) => {
                if (act === 'view') {
                    const full = await api.get(`/api/admin/llm-call-logs/${row.id}`);
                    openJSONDrawer({
                        title: `LLM 调用日志 #${row.id} (${full.provider} / ${full.model})`,
                        data: {
                            id: full.id, job_id: full.job_id, status: full.status, duration_ms: full.duration_ms,
                            error_msg: full.error_msg,
                            request: (() => { try { return JSON.parse(full.request_json); } catch { return full.request_json; } })(),
                            response: (() => { try { return JSON.parse(full.response_json); } catch { return prettyJSON(full.response_json); } })(),
                        },
                    });
                }
            },
            columns: [
                { key: 'id', label: 'ID', cls: 'cell-mono' },
                { key: 'provider', label: '模型', render: (r) => `${filterChip(r.provider, '', 'provider', r.provider)} / ${esc(r.model)}` },
                { key: 'call_type', label: '步骤' },
                { key: 'track_info', label: '对象', cls: 'cell-truncate' },
                { key: 'status', label: '状态', render: (r) => {
                    const m = llmLogStatusMeta(r.status);
                    return filterChip(m.text, m.cls, 'status', r.status, `${m.desc}（点击筛选）`);
                }},
                { key: 'duration_ms', label: '耗时(ms)', cls: 'cell-mono' },
                { key: 'created_at', label: '时间', render: (r) => fmtTime(r.created_at) },
                { key: 'actions', label: '操作', render: () => `<button class="btn btn-sm" data-row-action="view">详情 JSON</button>` },
            ],
        });
    };

    root.querySelector('#llSearchBtn').onclick = () => {
        state.keyword = root.querySelector('#llKeyword').value.trim();
        state.job_id = root.querySelector('#llJobId').value.trim();
        state.provider = root.querySelector('#llProvider').value.trim();
        state.status = root.querySelector('#llStatus').value;
        state.offset = 0;
        load();
    };
    root.querySelector('#llCleanupBtn').onclick = async () => {
        const preview = await api.post('/api/admin/llm-call-logs/cleanup', { retention_days: 30, only_success: true, dry_run: true });
        if (!preview.affected) { showToast('30 天前没有可清理的成功日志', 'ok'); return; }
        const ok = await confirmAction({
            title: '清理历史 LLM 调用日志',
            message: `预演结果：将清理 <strong>${preview.affected}</strong> 条 30 天前的 success 调用日志（保留全部失败日志用于排障）。确认执行？`,
            confirmText: '确认清理', danger: true,
        });
        if (!ok) return;
        const done = await api.post('/api/admin/llm-call-logs/cleanup', { retention_days: 30, only_success: true, dry_run: false });
        showToast(`已清理 ${done.affected} 条日志`, 'ok');
        load();
    };

    ctx.setPageRefresh(load);
    await load();
}

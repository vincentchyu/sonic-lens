import { api } from '../core/api.js';
import { esc, fmtTime, fmtNum } from '../core/format.js';
import { renderDataTable } from '../components/data_table.js';
import { confirmAction } from '../components/confirm_modal.js';
import { showToast } from '../components/toast.js';
import { withButtonBusy } from '../core/ui.js';

export async function renderGovernance(root, ctx) {
    const state = { table: ctx.params.table || 'top_album_stat', limit: 50, offset: 0 };

    root.innerHTML = `
        <div class="page-header">
            <div>
                <h1 class="page-title">数据治理与只读快照</h1>
                <p class="page-subtitle">一站式全量对账、专辑后缀清洗 (Dry-Run/Apply) 以及 8 张 *_stat 派生快照表只读浏览器</p>
            </div>
        </div>
        <div class="panel">
            <div class="panel-header">
                <h3 class="panel-title">治理工具箱</h3>
                <span class="form-hint">涉及全表统计与命名规范清洗，执行 Apply 前请务必先运行 Dry-Run 预演核对报告</span>
            </div>
            <div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(240px,1fr));gap:12px;">
                <div class="cand-card" style="margin-bottom:0;justify-content:space-between;">
                    <div style="display:flex;flex-direction:column;gap:4px;">
                        <div class="cand-title">全量播放与统计对账</div>
                        <div class="form-hint" style="line-height:1.5;">
                            以播放流水表（SST）为基准，重算并纠偏 <code>album</code> / <code>track</code> 播放数，刷新 8 张 <code>*_stat</code> 派生统计快照表与关联缓存。
                        </div>
                    </div>
                    <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;margin-top:6px;">
                        <span class="chip info">写库 · 可重复执行</span>
                        <button class="btn btn-primary btn-sm" id="govReconcileBtn" title="以播放流水为准重算播放数并刷新全部统计快照表">执行全量对账</button>
                    </div>
                </div>
                <div class="cand-card" style="margin-bottom:0;justify-content:space-between;">
                    <div style="display:flex;flex-direction:column;gap:4px;">
                        <div class="cand-title">后缀清洗预演 (Dry-Run)</div>
                        <div class="form-hint" style="line-height:1.5;">
                            只读扫描专辑标题中的 <code>- EP</code> / <code>- Single</code> / <code>- LP</code> 等发行格式后缀，预览拟剥离、写入 <code>release_type</code> 及合并同名的明细，<strong>不修改任何数据</strong>。
                        </div>
                    </div>
                    <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;margin-top:6px;">
                        <span class="chip ok">只读 · 安全预览</span>
                        <button class="btn btn-sm" id="govSuffixDryBtn" title="只读预览即将清洗的专辑发行格式后缀与影响行数">运行 Dry-Run</button>
                    </div>
                </div>
                <div class="cand-card" style="margin-bottom:0;justify-content:space-between;">
                    <div style="display:flex;flex-direction:column;gap:4px;">
                        <div class="cand-title">执行后缀清洗 (Apply)</div>
                        <div class="form-hint" style="line-height:1.5;">
                            按预演规则正式剥离专辑与流水中的发行后缀、回填 <code>release_type</code>，并将存在同名干净专辑的重复记录合并归并。
                        </div>
                    </div>
                    <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;margin-top:6px;">
                        <span class="chip danger">高危写库 · 需二次确认</span>
                        <button class="btn btn-danger btn-sm" id="govSuffixApplyBtn" title="正式落库执行后缀剥离与同名专辑合并（需二次确认）">执行清洗 (Apply)</button>
                    </div>
                </div>
            </div>
            <div id="govReportArea" style="margin-top:12px;"></div>
        </div>
        <div class="panel" id="govD1Panel">
            <div class="panel-header">
                <div>
                    <h3 class="panel-title">Cloudflare D1 同步诊断与修复</h3>
                    <span class="form-hint" id="govD1Summary">正在查询 D1 水位与待同步积压...</span>
                </div>
                <div class="page-actions">
                    <button class="btn btn-sm" id="govD1RefreshBtn">刷新 D1 状态</button>
                    <button class="btn btn-sm btn-primary" id="govD1SyncAllBtn">执行全表增量同步</button>
                </div>
            </div>
            <div id="govD1Body"><div class="loading-state">加载中...</div></div>
        </div>
        <div class="panel">
            <div class="panel-header">
                <h3 class="panel-title">只读派生统计快照浏览器 (Tier 4)</h3>
                <select class="select" id="govTableSelect" style="min-width:240px;"></select>
            </div>
            <div id="govTableHost"></div>
        </div>
    `;

    const metaRes = await api.get('/api/admin/stats-tables');
    const metas = metaRes.items || [];
    const sel = root.querySelector('#govTableSelect');
    sel.innerHTML = metas.map((m) => `<option value="${esc(m.table_name)}" ${m.table_name === state.table ? 'selected' : ''}>${esc(m.display_name)} (${esc(m.table_name)})</option>`).join('');

    const loadTable = async () => {
        const res = await api.get(`/api/admin/stats-tables/${encodeURIComponent(state.table)}`, { limit: state.limit, offset: state.offset });
        const rows = res.items || [];
        const cols = rows.length > 0
            ? Object.keys(rows[0]).map((k) => ({ key: k, label: k, cls: 'cell-mono' }))
            : [{ key: 'empty', label: '无数据' }];
        renderDataTable({
            container: root.querySelector('#govTableHost'),
            columns: cols, rows, total: res.total || 0, limit: state.limit, offset: state.offset,
            onPageChange: (n) => { state.offset = n; loadTable(); },
        });
    };

    sel.onchange = () => { state.table = sel.value; state.offset = 0; loadTable(); };

    root.querySelector('#govReconcileBtn').onclick = async (e) => {
        await withButtonBusy(e.currentTarget, '对账中...', async () => {
            const res = await api.post('/api/admin/stats/reconcile');
            showToast(res.message || '对账完成', 'ok');
            loadTable();
        });
    };

    root.querySelector('#govSuffixDryBtn').onclick = async (e) => {
        await withButtonBusy(e.currentTarget, '预演中...', async () => {
            const report = await api.post('/api/admin/governance/clean-album-suffix', { apply: false });
            root.querySelector('#govReportArea').innerHTML = `<pre class="diff-preview">${esc(JSON.stringify(report, null, 2))}</pre>`;
            showToast('Dry-Run 预演完成', 'ok');
        });
    };

    root.querySelector('#govSuffixApplyBtn').onclick = async (e) => {
        const btn = e.currentTarget;
        const ok = await confirmAction({
            title: '执行专辑发行后缀清洗',
            message: '建议先点击 Dry-Run 确认影响范围。确认正式执行落库清洗与流水对账？',
            confirmText: '确认执行', danger: true,
        });
        if (!ok) return;
        await withButtonBusy(btn, '清洗中...', async () => {
            const report = await api.post('/api/admin/governance/clean-album-suffix', { apply: true });
            root.querySelector('#govReportArea').innerHTML = `<pre class="diff-preview">${esc(JSON.stringify(report, null, 2))}</pre>`;
            showToast('后缀清洗已完成', 'ok');
        });
    };

    const loadD1Status = async () => {
        const summaryEl = root.querySelector('#govD1Summary');
        const bodyEl = root.querySelector('#govD1Body');
        if (!bodyEl) return;
        try {
            const report = await api.get('/api/admin/d1/status');
            if (!report.enabled || !report.configured) {
                summaryEl.textContent = !report.enabled ? 'D1 同步已在配置中禁用' : 'D1 配置不完整';
                bodyEl.innerHTML = '<div class="empty-state">未启用或未完整配置 Cloudflare D1 同步</div>';
                return;
            }
            summaryEl.textContent = `同步周期 ${report.interval_hours || 24}h · 单表熔断阈值 ${fmtNum(report.max_incremental_rows)} 行 · ${report.running ? '正在同步中' : '空闲'}${report.last_attempt_at ? ` · 最近调度 ${fmtTime(report.last_attempt_at)}` : ''}`;
            const tables = report.tables || [];
            bodyEl.innerHTML = `
                ${report.last_error ? `<div class="alert-banner" style="border-color:rgba(248,113,113,0.45);background:var(--danger-soft);color:var(--danger);margin-bottom:10px;"><span>最近一次同步错误：${esc(report.last_error)}</span></div>` : ''}
                <div class="table-wrap">
                    <table class="data-table">
                        <thead><tr><th>同步表</th><th>当前 D1 水位 (last_sync_time)</th><th>本地待同步积压</th><th>状态</th><th style="width:280px;">修复操作</th></tr></thead>
                        <tbody>
                            ${tables.map((t) => {
                                const canChunk = (t.table === 'tracks' || t.table === 'play_records') && t.pending_rows > 0;
                                const statusChip = t.error
                                    ? `<span class="chip danger" title="${esc(t.error)}">读取失败</span>`
                                    : (t.over_limit
                                        ? `<span class="chip danger" title="积压超过单表熔断阈值 ${t.limit}，定时增量同步已被阻止">超限熔断</span>`
                                        : (t.pending_rows > 0 ? '<span class="chip warn">待同步</span>' : '<span class="chip ok">正常</span>'));
                                return `
                                    <tr data-d1-table="${esc(t.table)}">
                                        <td class="cell-mono"><strong>${esc(t.table)}</strong></td>
                                        <td class="cell-time">${t.last_sync_time ? fmtTime(t.last_sync_time) : '<span class="form-hint">无水位</span>'}</td>
                                        <td class="cell-mono">${fmtNum(t.pending_rows)} / ${fmtNum(t.limit)}</td>
                                        <td>${statusChip}</td>
                                        <td>
                                            <div class="cell-actions">
                                                <button class="btn btn-sm" data-d1-act="incremental" ${t.over_limit ? 'disabled title="积压超限，请先分批推送或推进水位"' : ''}>增量同步</button>
                                                ${canChunk ? `<button class="btn btn-sm ${t.over_limit ? 'btn-primary' : ''}" data-d1-act="chunked" title="安全分批推送最多 500 行并推进水位至本批最后一条">分批推 500 行</button>` : ''}
                                                <button class="btn btn-sm btn-danger" data-d1-act="watermark" title="跳过当前积压（不写入业务数据行），直接将水位推进至当前时间">推进水位</button>
                                            </div>
                                        </td>
                                    </tr>
                                `;
                            }).join('')}
                        </tbody>
                    </table>
                </div>
            `;
            bodyEl.onclick = async (e) => {
                const btn = e.target.closest('[data-d1-act]');
                if (!btn || btn.disabled) return;
                const table = btn.closest('tr[data-d1-table]')?.dataset.d1Table;
                const act = btn.dataset.d1Act;
                if (!table) return;
                if (act === 'incremental') {
                    await withButtonBusy(btn, '同步中...', async () => {
                        const res = await api.post('/api/admin/d1/sync', { table, mode: 'incremental' });
                        showToast(res.message || '同步完成', 'ok');
                        await loadD1Status();
                    });
                } else if (act === 'chunked') {
                    await withButtonBusy(btn, '分批中...', async () => {
                        const res = await api.post('/api/admin/d1/sync', { table, mode: 'chunked', batch_limit: 500 });
                        showToast(res.message || '分批推送完成', 'ok');
                        await loadD1Status();
                    });
                } else if (act === 'watermark') {
                    const ok = await confirmAction({
                        title: `推进 ${table} D1 同步水位`,
                        message: `将把 <strong>${esc(table)}</strong> 的 D1 水位直接推进到当前时间，<strong>跳过当前积压且不写入业务数据行</strong>。<br/>适用于“误刷 updated_at 导致超限熔断卡死”的场景。确认执行？`,
                        confirmText: '确认推进水位',
                        danger: true,
                    });
                    if (!ok) return;
                    await withButtonBusy(btn, '推进中...', async () => {
                        const res = await api.post('/api/admin/d1/watermark', { table });
                        showToast(res.message || '水位已推进', 'ok');
                        await loadD1Status();
                    });
                }
            };
        } catch (err) {
            bodyEl.innerHTML = `<div class="empty-state">读取 D1 状态失败：${esc(err.message || '未知错误')}</div>`;
        }
    };

    root.querySelector('#govD1RefreshBtn').onclick = async (e) => {
        await withButtonBusy(e.currentTarget, '刷新中...', loadD1Status);
    };
    root.querySelector('#govD1SyncAllBtn').onclick = async (e) => {
        await withButtonBusy(e.currentTarget, '同步中...', async () => {
            const res = await api.post('/api/admin/d1/sync', { table: 'all', mode: 'incremental' });
            showToast(res.message || '全表增量同步完成', 'ok');
            await loadD1Status();
        });
    };

    ctx.setPageRefresh(() => { loadTable(); loadD1Status(); });
    await Promise.all([loadTable(), loadD1Status()]);
}

import { api } from '../core/api.js';
import { artistLinkHTML } from '../core/artist_nav.js';
import { esc, fmtTime } from '../core/format.js';
import { renderDataTable } from '../components/data_table.js';
import { openEditDrawer } from '../components/edit_drawer.js';
import { openInsightViewer } from '../components/insight_viewer.js';
import { confirmAction } from '../components/confirm_modal.js';
import { showToast } from '../components/toast.js';

export async function renderInsights(root, ctx) {
    const state = { target: ctx.params.target || 'track', keyword: ctx.params.keyword || '', limit: 50, offset: 0 };

    root.innerHTML = `
        <div class="page-header">
            <div>
                <h1 class="page-title">音眸解析 (track_insight / album_insight)</h1>
                <p class="page-subtitle">支持在线修订 AI 正文错别字与幻觉、切换启用/禁用状态及清理无效解析</p>
            </div>
        </div>
        <div class="tabs-bar">
            <button class="tab-btn ${state.target === 'track' ? 'active' : ''}" data-target="track">曲目音眸</button>
            <button class="tab-btn ${state.target === 'album' ? 'active' : ''}" data-target="album">专辑音眸</button>
        </div>
        <div class="filter-bar">
            <input class="input" id="inKeyword" placeholder="搜索曲目/专辑/艺人..." value="${esc(state.keyword)}" style="width:240px;" />
            <button class="btn" id="inSearchBtn">查询</button>
        </div>
        <div id="inTableHost"></div>
    `;

    const load = async () => {
        const res = await api.get('/api/insights/all', {
            analysis_target_type: state.target, keyword: state.keyword, limit: state.limit, offset: state.offset,
        });
        renderDataTable({
            container: root.querySelector('#inTableHost'),
            rows: res.insights || [], total: res.total || 0, limit: state.limit, offset: state.offset,
            onPageChange: (n) => { state.offset = n; load(); },
            onRowAction: async (act, row) => {
                if (act === 'view') {
                    openInsightViewer({ id: row.id, targetType: state.target, onChanged: load });
                } else if (act === 'edit') {
                    const full = await api.get(`/api/insights/${row.id}`, { analysis_target_type: state.target });
                    const fields = [
                        { name: 'analysis_summary', label: '核心总结 (analysis_summary)', type: 'textarea', rows: 6, full: true },
                        { name: 'background_info', label: '背景信息 (background_info)', type: 'textarea', rows: 5, full: true },
                        { name: 'era_context', label: '时代语境 (era_context)', type: 'textarea', rows: 4, full: true },
                        ...(state.target === 'track' ? [{ name: 'lyrics_translation', label: '歌词翻译', type: 'textarea', rows: 6, full: true }] : []),
                        { name: 'analysis_by_section', label: '分段解析 JSON/文本', type: 'textarea', rows: 6, full: true },
                        { name: 'is_disabled', label: '已禁用', type: 'checkbox' },
                    ];
                    openEditDrawer({
                        title: `修订${state.target === 'album' ? '专辑' : '曲目'}音眸 #${row.id}`,
                        initial: full, fields, wide: true,
                        onSave: async (p) => {
                            await api.put(`/api/admin/insights/${row.id}?analysis_target_type=${state.target}`, p);
                            showToast('音眸正文已保存', 'ok'); load();
                        },
                    });
                } else if (act === 'toggle') {
                    await api.post(`/api/insights/${row.id}/toggle-status?analysis_target_type=${state.target}`);
                    showToast('已切换状态', 'ok'); load();
                } else if (act === 'delete') {
                    const ok = await confirmAction({ title: '删除音眸', message: `确认删除音眸 #${row.id} 及关联调用流水？`, confirmText: '删除', danger: true });
                    if (!ok) return;
                    await api.del(`/api/insights/${row.id}`, { analysis_target_type: state.target });
                    showToast('已删除', 'ok'); load();
                }
            },
            columns: [
                { key: 'id', label: 'ID', cls: 'cell-mono' },
                { key: 'target', label: '对象', render: (r) => `<strong>${esc(state.target === 'album' ? r.album : r.track)}</strong><div class="form-hint">${artistLinkHTML(r.artist, 0, { cls: 'form-hint' })}</div>` },
                { key: 'llm_provider', label: '模型来源', render: (r) => `<span class="chip">${esc(r.llm_provider || '-')}</span>` },
                { key: 'votes', label: '赞/踩', cls: 'cell-mono', render: (r) => `${r.like_count || 0} / ${r.dislike_count || 0}` },
                { key: 'is_disabled', label: '状态', render: (r) => r.is_disabled ? '<span class="chip danger">禁用</span>' : '<span class="chip ok">启用</span>' },
                { key: 'updated_at', label: '更新时间', render: (r) => fmtTime(r.updated_at) },
                { key: 'actions', label: '操作', render: () => `<div class="cell-actions"><button class="btn btn-sm btn-primary" data-row-action="view">阅读</button><button class="btn btn-sm" data-row-action="edit">修订</button><button class="btn btn-sm" data-row-action="toggle">启停</button><button class="btn btn-sm btn-danger" data-row-action="delete">删除</button></div>` },
            ],
        });
    };

    root.querySelectorAll('.tab-btn').forEach((btn) => {
        btn.onclick = () => {
            root.querySelectorAll('.tab-btn').forEach((b) => b.classList.remove('active'));
            btn.classList.add('active');
            state.target = btn.dataset.target;
            state.offset = 0;
            load();
        };
    });
    root.querySelector('#inSearchBtn').onclick = () => {
        state.keyword = root.querySelector('#inKeyword').value.trim();
        state.offset = 0;
        load();
    };
    root.querySelector('#inKeyword').addEventListener('keydown', (e) => {
        if (e.key === 'Enter') root.querySelector('#inSearchBtn').click();
    });

    ctx.setPageRefresh(load);
    await load();
}

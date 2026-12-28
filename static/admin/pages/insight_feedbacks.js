import { api } from '../core/api.js';
import { artistLinkHTML } from '../core/artist_nav.js';
import { esc, fmtTime } from '../core/format.js';
import { renderDataTable } from '../components/data_table.js';
import { confirmAction } from '../components/confirm_modal.js';
import { showToast } from '../components/toast.js';

export async function renderInsightFeedbacks(root, ctx) {
    const state = { target_type: ctx.params.target || 'track', score: '', keyword: ctx.params.keyword || '', limit: 50, offset: 0 };

    root.innerHTML = `
        <div class="page-header">
            <div>
                <h1 class="page-title">音眸反馈收件箱</h1>
                <p class="page-subtitle">统一排查 track_insight_feedbacks 与 album_insight_feedbacks</p>
            </div>
        </div>
        <div class="tabs-bar">
            <button class="tab-btn ${state.target_type === 'track' ? 'active' : ''}" data-target="track">曲目反馈</button>
            <button class="tab-btn ${state.target_type === 'album' ? 'active' : ''}" data-target="album">专辑反馈</button>
        </div>
        <div class="filter-bar">
            <input class="input" id="fbKeyword" placeholder="搜索评论/曲目/艺人/ID..." value="${esc(state.keyword)}" style="width:240px;" />
            <select class="select" id="fbScore">
                <option value="">全部评价</option>
                <option value="1">点赞 (1)</option>
                <option value="-1">点踩 (-1)</option>
            </select>
            <button class="btn" id="fbSearchBtn">查询</button>
        </div>
        <div id="fbTableHost"></div>
    `;

    const load = async () => {
        const res = await api.get('/api/admin/insight-feedbacks', state);
        renderDataTable({
            container: root.querySelector('#fbTableHost'),
            rows: res.items || [], total: res.total || 0, limit: state.limit, offset: state.offset,
            onPageChange: (n) => { state.offset = n; load(); },
            onRowAction: async (act, row) => {
                if (act === 'delete') {
                    const ok = await confirmAction({ title: '删除反馈', message: `确认删除反馈 #${row.id}？`, confirmText: '删除', danger: true });
                    if (!ok) return;
                    await api.del(`/api/admin/insight-feedbacks/${row.id}`, { target_type: state.target_type });
                    showToast('已删除', 'ok'); load();
                }
            },
            columns: [
                { key: 'id', label: 'ID', cls: 'cell-mono' },
                { key: 'insight_id', label: 'Insight', render: (r) => `<a class="fk-link" href="#/insights?target=${r.target_type}">#${r.insight_id}</a>` },
                { key: 'target', label: '对象', render: (r) => `<strong>${esc(r.track || r.album)}</strong><div class="form-hint">${artistLinkHTML(r.artist, 0, { cls: 'form-hint' })}</div>` },
                { key: 'score', label: '评价', render: (r) => r.score > 0 ? '<span class="chip ok">赞</span>' : '<span class="chip danger">踩</span>' },
                { key: 'comment', label: '评论', cls: 'cell-truncate' },
                { key: 'source_platform', label: '来源端' },
                { key: 'created_at', label: '时间', render: (r) => fmtTime(r.created_at) },
                { key: 'actions', label: '操作', render: () => `<button class="btn btn-sm btn-danger" data-row-action="delete">删除</button>` },
            ],
        });
    };

    root.querySelectorAll('.tab-btn').forEach((btn) => {
        btn.onclick = () => {
            root.querySelectorAll('.tab-btn').forEach((b) => b.classList.remove('active'));
            btn.classList.add('active');
            state.target_type = btn.dataset.target;
            state.offset = 0;
            load();
        };
    });
    root.querySelector('#fbSearchBtn').onclick = () => {
        state.keyword = root.querySelector('#fbKeyword').value.trim();
        state.score = root.querySelector('#fbScore').value;
        state.offset = 0;
        load();
    };
    root.querySelector('#fbKeyword').addEventListener('keydown', (e) => {
        if (e.key === 'Enter') root.querySelector('#fbSearchBtn').click();
    });

    ctx.setPageRefresh(load);
    await load();
}

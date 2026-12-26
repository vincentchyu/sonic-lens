import { api } from '../core/api.js';
import { esc } from '../core/format.js';
import { renderDataTable } from '../components/data_table.js';
import { openEditDrawer } from '../components/edit_drawer.js';
import { openMergeModal } from '../components/merge_modal.js';
import { showToast } from '../components/toast.js';
import { withButtonBusy } from '../core/ui.js';

export async function renderGenres(root, ctx) {
    const state = { keyword: ctx.params.keyword || '', sort: 'play_count', limit: 50, offset: 0 };

    root.innerHTML = `
        <div class="page-header">
            <div>
                <h1 class="page-title">流派权威库 (genre)</h1>
                <p class="page-subtitle">全站唯一流派标准源 · 支持归因沙盒、未匹配映射、新建/编辑与安全合并（禁止物理删有播放量的流派）</p>
            </div>
            <div class="page-actions">
                <button class="btn" id="gnReconcileBtn">全量流派对账</button>
                <button class="btn" id="gnMergeBtn">合并流派</button>
                <button class="btn btn-primary" id="gnCreateBtn">+ 新增流派</button>
            </div>
        </div>
        <div class="panel">
            <div class="panel-header">
                <h3 class="panel-title">操作说明：映射 vs 合并</h3>
                <span class="form-hint">两者最终都会把别名写入解析缓存，以后播放器再上报同名词会自动命中权威流派</span>
            </div>
            <div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(300px,1fr));gap:12px;">
                <div class="cand-card" style="margin-bottom:0;gap:6px;">
                    <div style="display:flex;align-items:center;gap:6px;">
                        <span class="chip warn">映射</span>
                        <strong>未归因文本 → 标准流派（无表行时用）</strong>
                    </div>
                    <div class="form-hint" style="line-height:1.6;">
                        示例：<code>播放器报「沙发」</code> → <code>待归因</code> → <code>映射至 Lounge (弛放)</code>
                    </div>
                    <div class="form-hint" style="line-height:1.5;">
                        把「沙发」注册为 <code>Lounge</code> 的<strong>别名</strong>，同步把历史专辑 / 曲目 / 流水里的「沙发」改为 <code>Lounge</code>；不会在流派表里新建多余行。
                    </div>
                </div>
                <div class="cand-card" style="margin-bottom:0;gap:6px;">
                    <div style="display:flex;align-items:center;gap:6px;">
                        <span class="chip info">合并</span>
                        <strong>冗余流派行 → 权威流派行（多表行时用）</strong>
                    </div>
                    <div class="form-hint" style="line-height:1.6;">
                        示例：<code>#2308 氛围音乐</code> → <code>合并至 #15 Ambient</code> → <code>#2308 归档重定向</code>
                    </div>
                    <div class="form-hint" style="line-height:1.5;">
                        迁移全部历史引用并合并播放数，遵守<strong>只改不删</strong>红线：<code>#2308</code> 播放数归零并标「已合并至 #15 Ambient」，同时追加为 <code>Ambient</code> 别名并自动重定向。
                    </div>
                </div>
            </div>
        </div>
        <div class="panel">
            <div class="panel-header"><h3 class="panel-title">流派归因沙盒 (Resolver Sandbox)</h3></div>
            <div style="display:flex;gap:8px;">
                <input class="input" id="gnTestInput" placeholder="输入原始流派文本（如 中國流行樂; Pop）..." style="flex:1;" />
                <button class="btn btn-primary" id="gnTestBtn">解析测试</button>
            </div>
            <div id="gnTestOutput" style="margin-top:10px;"></div>
        </div>
        <div id="gnUnmatchedPanel"></div>
        <div class="filter-bar">
            <input class="input" id="gnKeyword" placeholder="搜索英文名或中文译名..." value="${esc(state.keyword)}" style="width:220px;" />
            <select class="select" id="gnSort">
                <option value="play_count">播放量降序</option>
                <option value="name_asc">英文名 A-Z</option>
                <option value="updated_at_desc">最近更新</option>
                <option value="created_at_desc">最近创建</option>
            </select>
            <button class="btn" id="gnSearchBtn">查询</button>
        </div>
        <div id="gnTableHost"></div>
    `;

    const load = async () => {
        const res = await api.get('/api/genres', {
            keyword: state.keyword, sort: state.sort, limit: state.limit, offset: state.offset,
        });
        renderDataTable({
            container: root.querySelector('#gnTableHost'),
            rows: res.genres || [],
            total: res.total || 0,
            limit: state.limit,
            offset: state.offset,
            onPageChange: (n) => { state.offset = n; load(); },
            onRowAction: (act, row) => {
                if (act === 'edit') {
                    openEditDrawer({
                        title: `编辑流派 #${row.id}`,
                        initial: row,
                        fields: [
                            { name: 'name', label: '英文标准名 (name)' },
                            { name: 'name_zh', label: '中文译名 (name_zh)' },
                        ],
                        onSave: async (p) => {
                            await api.put(`/api/genres/${row.id}`, p);
                            showToast('流派已更新并刷新缓存', 'ok');
                            load();
                        },
                    });
                } else if (act === 'merge') {
                    openMergeModal({ title: '安全合并流派', endpoint: '/api/admin/genres/merge', defaultSourceId: row.id, label: 'Genre ID', entityType: 'genre_id', onMerged: load });
                }
            },
            columns: [
                { key: 'id', label: 'ID', cls: 'cell-mono' },
                { key: 'name', label: '英文名 (name)', render: (r) => {
                    const meta = parseGenreExtra(r.extra);
                    const mergedLabel = meta.mergedIntoName
                        ? `${meta.mergedIntoID ? `#${meta.mergedIntoID} ` : ''}${meta.mergedIntoName}`
                        : '';
                    const aliasHTML = meta.aliases.length
                        ? `<div class="form-hint" style="margin-top:3px;">别名: ${meta.aliases.map((a) => `<span class="chip" style="font-size:11px;">${esc(a)}</span>`).join(' ')}</div>`
                        : '';
                    return `<strong>${esc(r.name)}</strong>${mergedLabel ? ` <span class="chip" title="严格遵循只改不删红线，已安全合并并自动重定向至目标流派">已合并至 ${esc(mergedLabel)}</span>` : ''}${aliasHTML}`;
                } },
                { key: 'name_zh', label: '中文译名', render: (r) => esc(r.name_zh || '-') },
                { key: 'play_count', label: '播放数', cls: 'cell-mono' },
                { key: 'actions', label: '操作', render: () => `<div class="cell-actions"><button class="btn btn-sm" data-row-action="edit">编辑</button><button class="btn btn-sm" data-row-action="merge">合并</button></div>` },
            ],
        });
    };

    const loadUnmatched = async () => {
        const panel = root.querySelector('#gnUnmatchedPanel');
        try {
            const res = await api.get('/api/genres/unmatched');
            const list = res.unmatched || [];
            if (!list.length) { panel.innerHTML = ''; return; }
            panel.innerHTML = `
                <section class="panel" style="border-color:rgba(245,158,11,0.35);">
                    <div class="panel-header">
                        <h3 class="panel-title" style="color:var(--warn);">待人工干预未归因流派 (${list.length})</h3>
                        <span class="form-hint">点击「→ 映射」可将该词注册为标准流派别名并清洗历史记录</span>
                    </div>
                    <div style="display:flex;flex-wrap:wrap;gap:8px;">
                        ${list.map((raw) => `<button class="btn btn-sm" data-map-raw="${esc(typeof raw === 'string' ? raw : (raw.raw_genre || raw.name || ''))}">${esc(typeof raw === 'string' ? raw : (raw.raw_genre || raw.name || ''))} → 映射</button>`).join('')}
                    </div>
                </section>
            `;
            panel.onclick = (e) => {
                const raw = e.target.closest('[data-map-raw]')?.dataset.mapRaw;
                if (!raw) return;
                openEditDrawer({
                    title: `映射未归因流派: ${raw}`,
                    initial: { raw_genre: raw, target_genre: '', target_genre_zh: '' },
                    fields: [
                        { name: 'raw_genre', label: '原始流派（将注册为目标标准流派的别名，并同步清洗历史记录）', readOnly: true },
                        { name: 'target_genre', label: '目标标准英文流派（必填，选择已有或输入新英文名）', type: 'relation', relation: 'genre', allowCustom: true, onSelect: (item, { form }) => {
                            const zhEl = form.elements.namedItem('target_genre_zh');
                            if (item && item.name_zh && zhEl && !zhEl.value.trim()) zhEl.value = item.name_zh;
                        }},
                        { name: 'target_genre_zh', label: '新建标准流派时的中文译名（可选，映射到已有流派可留空）' },
                    ],
                    onSave: async (p) => {
                        const res = await api.post('/api/genres/map', { raw_genre: raw, target_genre: p.target_genre, target_genre_zh: p.target_genre_zh });
                        const rep = res?.report || {};
                        showToast(
                            `已将「${raw}」映射至 ${rep.target_genre || p.target_genre}（清洗专辑 ${rep.albums_updated || 0} / 曲目 ${rep.tracks_updated || 0} / 流水 ${rep.play_records_updated || 0}）`,
                            'ok',
                        );
                        ctx.refreshBadges?.();
                        loadUnmatched();
                        load();
                    },
                });
            };
        } catch {
            panel.innerHTML = '';
        }
    };

    root.querySelector('#gnTestBtn').onclick = async (e) => {
        const raw = root.querySelector('#gnTestInput').value.trim();
        if (!raw) return;
        await withButtonBusy(e.currentTarget, '解析中...', async () => {
            const res = await api.post('/api/genres/resolve-test', { raw_genre: raw });
            root.querySelector('#gnTestOutput').innerHTML = `<pre class="diff-preview">${esc(JSON.stringify(res, null, 2))}</pre>`;
            showToast('解析测试完成', 'ok');
        });
    };
    root.querySelector('#gnTestInput').addEventListener('keydown', (e) => {
        if (e.key === 'Enter' && !e.isComposing) {
            e.preventDefault();
            root.querySelector('#gnTestBtn').click();
        }
    });
    root.querySelector('#gnSearchBtn').onclick = () => {
        state.keyword = root.querySelector('#gnKeyword').value.trim();
        state.sort = root.querySelector('#gnSort').value;
        state.offset = 0;
        load();
    };
    root.querySelector('#gnReconcileBtn').onclick = async (e) => {
        await withButtonBusy(e.currentTarget, '对账中...', async () => {
            await api.post('/api/genres/reconcile');
            showToast('流派对账完成', 'ok');
            ctx.refreshBadges?.();
            loadUnmatched();
            load();
        });
    };
    root.querySelector('#gnMergeBtn').onclick = () => openMergeModal({ title: '安全合并流派', endpoint: '/api/admin/genres/merge', label: 'Genre ID', entityType: 'genre_id', onMerged: load });
    root.querySelector('#gnCreateBtn').onclick = () => openEditDrawer({
        title: '新建流派',
        fields: [
            { name: 'name', label: '英文标准名 (name)' },
            { name: 'name_zh', label: '中文译名 (name_zh)' },
        ],
        onSave: async (p) => { await api.post('/api/genres', p); showToast('流派已创建', 'ok'); load(); },
    });

    ctx.setPageRefresh(() => { loadUnmatched(); load(); });
    await loadUnmatched();
    await load();
}

function parseGenreExtra(raw) {
    const s = String(raw || '').trim();
    if (!s) return { mergedIntoID: 0, mergedIntoName: '', aliases: [] };
    if (s.startsWith('{')) {
        try {
            const obj = JSON.parse(s);
            return {
                mergedIntoID: Number(obj.merged_into_id || 0),
                mergedIntoName: String(obj.merged_into_name || '').trim(),
                aliases: Array.isArray(obj.aliases) ? obj.aliases.map((a) => String(a || '').trim()).filter(Boolean) : [],
            };
        } catch {
            // 回退兼容旧格式
        }
    }
    if (s.startsWith('merged_into:')) {
        const rest = s.slice('merged_into:'.length).trim().replace(/^#/, '');
        const idx = rest.indexOf(' ');
        if (idx > 0) {
            return {
                mergedIntoID: Number(rest.slice(0, idx).trim()) || 0,
                mergedIntoName: rest.slice(idx + 1).trim(),
                aliases: [],
            };
        }
        return { mergedIntoID: 0, mergedIntoName: rest, aliases: [] };
    }
    return { mergedIntoID: 0, mergedIntoName: '', aliases: [] };
}

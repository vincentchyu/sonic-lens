import { api } from '../core/api.js';
import { esc, fmtTime, mediaURL } from '../core/format.js';
import { renderDataTable } from '../components/data_table.js';
import { openEditDrawer } from '../components/edit_drawer.js';
import { confirmAction } from '../components/confirm_modal.js';
import { showToast } from '../components/toast.js';

export async function renderArtists(root, ctx) {
    const state = { keyword: ctx.params.keyword || '', limit: 50, offset: 0 };

    const fields = [
        { name: 'artist_name', label: '艺术家名称 (artist_name)' },
        { name: 'normalized_artist_key', label: '归一化 Key（留空自动生成）' },
        { name: 'avatar_url', label: '头像 URL', full: true },
        { name: 'avatar_object_key', label: '头像对象存储 Key', full: true },
    ];

    let candidateList = [];

    root.innerHTML = `
        <div class="page-header">
            <div>
                <h1 class="page-title">艺术家资料 (artist_profile)</h1>
                <p class="page-subtitle">覆盖播放榜与收歌榜头部艺人（支持最多 200+ 候选与任意名称），自动标记已上传头像状态</p>
            </div>
            <div class="page-actions"><button class="btn btn-primary" id="arCreateBtn">+ 新建资料</button></div>
        </div>
        <div class="panel">
            <div class="panel-header">
                <h3 class="panel-title">快速上传艺术家头像</h3>
                <div style="display:flex;align-items:center;gap:12px;">
                    <span class="form-hint" id="arCandidateStats"></span>
                    <label class="checkbox-inline"><input type="checkbox" id="arOnlyMissingAvatar" /> 仅看缺头像</label>
                </div>
            </div>
            <div style="display:flex;gap:8px;flex-wrap:wrap;align-items:center;">
                <select class="select" id="arTopArtistSelect" style="min-width:260px;max-width:340px;">
                    <option value="">从热门艺术家选择...</option>
                </select>
                <input class="input" id="arUploadName" placeholder="或直接输入任意艺术家名称..." style="width:220px;" />
                <input type="file" id="arUploadFile" accept="image/*" />
                <button class="btn btn-primary" id="arUploadBtn">上传头像</button>
            </div>
        </div>
        <div class="filter-bar">
            <input class="input" id="arKeyword" placeholder="搜索艺术家或 ID..." value="${esc(state.keyword)}" style="width:220px;" />
            <button class="btn" id="arSearchBtn">查询</button>
        </div>
        <div id="arTableHost"></div>
    `;

    const load = async () => {
        const res = await api.get('/api/artist-profiles', { keyword: state.keyword, limit: state.limit, offset: state.offset });
        renderDataTable({
            container: root.querySelector('#arTableHost'),
            rows: res.items || [],
            total: res.total || 0,
            limit: state.limit,
            offset: state.offset,
            onPageChange: (n) => { state.offset = n; load(); },
            onRowAction: async (act, row) => {
                if (act === 'edit') {
                    openEditDrawer({
                        title: `编辑艺术家资料 #${row.id}`, initial: row, fields,
                        onSave: async (p) => { await api.put(`/api/admin/artist-profiles/${row.id}`, p); showToast('已更新资料', 'ok'); load(); loadTopArtists(); },
                    });
                } else if (act === 'delete') {
                    const ok = await confirmAction({ title: '删除艺术家资料', message: `确认删除 <strong>${esc(row.artist_name)}</strong> 的资料记录？`, confirmText: '删除', danger: true });
                    if (!ok) return;
                    await api.del(`/api/admin/artist-profiles/${row.id}`);
                    showToast('已删除', 'ok');
                    load();
                    loadTopArtists();
                }
            },
            columns: [
                { key: 'id', label: 'ID', cls: 'cell-mono' },
                { key: 'avatar', label: '头像', render: (r) => r.avatar_url ? `<img src="${esc(mediaURL(r.avatar_url))}" style="width:28px;height:28px;border-radius:50%;object-fit:cover;" />` : '<span class="chip">无</span>' },
                { key: 'artist_name', label: '名称', render: (r) => `<a href="#/albums?keyword=${encodeURIComponent(r.artist_name)}"><strong>${esc(r.artist_name)}</strong></a>` },
                { key: 'normalized_artist_key', label: '归一化 Key', cls: 'cell-mono' },
                { key: 'updated_at', label: '更新时间', render: (r) => fmtTime(r.updated_at) },
                { key: 'actions', label: '操作', render: () => `<div class="cell-actions"><button class="btn btn-sm" data-row-action="edit">编辑</button><button class="btn btn-sm btn-danger" data-row-action="delete">删除</button></div>` },
            ],
        });
    };

    const formatCandidateOption = (c) => {
        const mark = c.has_avatar ? '✓' : '○';
        const stats = (c.track_count || c.play_count) ? ` · ${c.track_count || 0}首/${c.play_count || 0}播` : '';
        return `<option value="${esc(c.artist_name)}">${mark} ${esc(c.artist_name)}${esc(stats)}</option>`;
    };

    const renderCandidateSelect = () => {
        const sel = root.querySelector('#arTopArtistSelect');
        const onlyMissing = root.querySelector('#arOnlyMissingAvatar')?.checked;
        const missing = candidateList.filter((c) => !c.has_avatar);
        const uploaded = candidateList.filter((c) => c.has_avatar);
        const prev = sel.value;

        const parts = ['<option value="">从热门艺术家选择...</option>'];
        if (missing.length) {
            parts.push(`<optgroup label="待上传头像 (${missing.length})">${missing.map(formatCandidateOption).join('')}</optgroup>`);
        }
        if (!onlyMissing && uploaded.length) {
            parts.push(`<optgroup label="已上传头像 (${uploaded.length})">${uploaded.map(formatCandidateOption).join('')}</optgroup>`);
        }
        sel.innerHTML = parts.join('');
        if (prev) sel.value = prev;

        const statsEl = root.querySelector('#arCandidateStats');
        if (statsEl) {
            statsEl.textContent = `候选 ${candidateList.length} 位（待上传 ${missing.length} · 已上传 ${uploaded.length}）`;
        }
    };

    const loadTopArtists = async () => {
        try {
            const res = await api.get('/api/artist-profiles/top-artists', { limit: 200 });
            if (Array.isArray(res.candidates) && res.candidates.length) {
                candidateList = res.candidates;
            } else {
                candidateList = (res.items || []).map((a) => {
                    const name = typeof a === 'string' ? a : (a.artist || a.artist_name || a.name || '');
                    return name ? { artist_name: name, has_avatar: false, play_count: 0, track_count: 0 } : null;
                }).filter(Boolean);
            }
            renderCandidateSelect();
        } catch { /* noop */ }
    };

    root.querySelector('#arTopArtistSelect').onchange = (e) => {
        if (e.target.value) root.querySelector('#arUploadName').value = e.target.value;
    };
    root.querySelector('#arOnlyMissingAvatar').onchange = renderCandidateSelect;

    root.querySelector('#arUploadBtn').onclick = () => {
        const name = root.querySelector('#arUploadName').value.trim();
        const file = root.querySelector('#arUploadFile').files?.[0];
        if (!name || !file) { showToast('请填写艺术家名称并选择图片', 'warn'); return; }
        const reader = new FileReader();
        reader.onload = async () => {
            await api.post('/api/artist-profiles/avatar', { artist_name: name, data: reader.result });
            showToast(`已上传 ${name} 头像`, 'ok');
            root.querySelector('#arUploadFile').value = '';
            load();
            loadTopArtists();
        };
        reader.readAsDataURL(file);
    };
    root.querySelector('#arSearchBtn').onclick = () => {
        state.keyword = root.querySelector('#arKeyword').value.trim();
        state.offset = 0;
        load();
    };
    root.querySelector('#arKeyword').addEventListener('keydown', (e) => {
        if (e.key === 'Enter') root.querySelector('#arSearchBtn').click();
    });
    root.querySelector('#arCreateBtn').onclick = () => openEditDrawer({
        title: '新建艺术家资料', fields,
        onSave: async (p) => { await api.post('/api/admin/artist-profiles', p); showToast('创建成功', 'ok'); load(); loadTopArtists(); },
    });

    loadTopArtists();

    ctx.setPageRefresh(() => { load(); loadTopArtists(); });
    await load();
}

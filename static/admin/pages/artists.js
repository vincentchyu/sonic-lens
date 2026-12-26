import { api } from '../core/api.js';
import { esc, fmtTime, mediaURL } from '../core/format.js';
import { renderDataTable } from '../components/data_table.js';
import { openEditDrawer } from '../components/edit_drawer.js';
import { confirmAction } from '../components/confirm_modal.js';
import { showToast } from '../components/toast.js';

const SCOPE_LABELS = {
    both: '曲目 + 专辑',
    artist: '仅曲目艺术家',
    album_artist: '仅专辑艺术家',
};

const SOURCE_LABELS = {
    seed: '内置种子',
    manual: '手动维护',
    musicbrainz: 'MusicBrainz',
    library_hint: '曲库反查',
};

const STATUS_META = {
    pending: { label: '待确认', cls: 'warn' },
    confirmed: { label: '已生效', cls: 'ok' },
    ignored: { label: '已忽略', cls: '' },
};

function openMBAliasModal({ profile, onImported }) {
    const backdrop = document.createElement('div');
    backdrop.className = 'modal-backdrop';
    backdrop.innerHTML = `
        <div class="modal-box" style="width:min(780px,95vw);max-height:86vh;display:flex;flex-direction:column;">
            <div class="modal-header">
                <h3 class="drawer-title">MusicBrainz 别名拉取 · ${esc(profile.artist_name)}</h3>
                <button class="btn btn-sm" data-close>×</button>
            </div>
            <div class="modal-body" style="display:flex;flex-direction:column;gap:14px;">
                <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap;">
                    <input class="input" id="mbArtistQuery" value="${esc(profile.artist_name)}" placeholder="输入歌手名搜索 MusicBrainz..." style="flex:1;min-width:200px;" />
                    <button class="btn" id="mbArtistSearchBtn">搜索候选</button>
                    <input class="input cell-mono" id="mbArtistMbidInput" value="${esc(profile.artist_mbid || '')}" placeholder="或直接粘贴 Artist MBID..." style="width:260px;" />
                    <button class="btn btn-primary" id="mbFetchAliasesBtn">拉取别名</button>
                </div>
                <div id="mbSearchResults"></div>
                <div id="mbAliasList"></div>
            </div>
            <div class="modal-footer" style="display:flex;justify-content:space-between;align-items:center;">
                <span class="form-hint" id="mbModalHint">提示：选定 MBID 后拉取多语言别名，导入即刻热生效。</span>
                <div style="display:flex;gap:8px;">
                    <button class="btn" data-close>取消</button>
                    <button class="btn btn-primary" id="mbImportSelectedBtn" disabled>导入选中别名</button>
                </div>
            </div>
        </div>
    `;
    document.body.appendChild(backdrop);

    const initialMBID = (profile.artist_mbid || '').trim();
    let currentMBID = initialMBID;
    let currentAliases = [];

    const close = () => backdrop.remove();
    backdrop.querySelectorAll('[data-close]').forEach((btn) => btn.addEventListener('click', close));
    backdrop.addEventListener('click', (e) => {
        if (e.target === backdrop) close();
    });

    const updateImportButton = () => {
        const inputMBID = (backdrop.querySelector('#mbArtistMbidInput')?.value || '').trim();
        currentMBID = inputMBID || currentMBID;
        const checkedCount = backdrop.querySelectorAll('input[data-mb-alias-idx]:checked').length;
        const hasNewMBID = Boolean(currentMBID && currentMBID !== initialMBID);
        const btn = backdrop.querySelector('#mbImportSelectedBtn');
        if (checkedCount > 0 && currentMBID) {
            btn.disabled = false;
            btn.textContent = hasNewMBID ? `关联并导入 (${checkedCount})` : `导入选中别名 (${checkedCount})`;
        } else if (hasNewMBID) {
            btn.disabled = false;
            btn.textContent = '仅关联 MBID';
        } else {
            btn.disabled = true;
            btn.textContent = '导入选中别名';
        }
    };

    const renderAliases = (data) => {
        currentMBID = data.artist_mbid;
        currentAliases = data.aliases || [];
        backdrop.querySelector('#mbArtistMbidInput').value = currentMBID;
        const host = backdrop.querySelector('#mbAliasList');

        if (!currentAliases.length) {
            host.innerHTML = `<div class="panel form-hint" style="padding:16px;text-align:center;">该艺术家在 MusicBrainz 上未找到额外别名（与当前名称 <strong>${esc(data.canonical_name)}</strong> 不同）。</div>`;
            updateImportButton();
            return;
        }

        host.innerHTML = `
            <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:8px;">
                <div><strong>多语言别名 (${currentAliases.length})</strong> <span class="form-hint">规范名：${esc(data.canonical_name)}</span></div>
                <div style="display:flex;gap:6px;">
                    <button class="btn btn-sm" id="mbSelectRecBtn">仅选推荐</button>
                    <button class="btn btn-sm" id="mbSelectAllBtn">全选未导入</button>
                    <button class="btn btn-sm" id="mbSelectNoneBtn">全不选</button>
                </div>
            </div>
            <div class="table-wrap" style="max-height:300px;overflow-y:auto;">
                <table class="data-table">
                    <thead>
                        <tr>
                            <th style="width:36px;">选</th>
                            <th>别名</th>
                            <th>语种</th>
                            <th>类型</th>
                            <th>状态</th>
                        </tr>
                    </thead>
                    <tbody>
                        ${currentAliases.map((a, idx) => {
                            const statusChip = a.exists
                                ? `<span class="chip ${STATUS_META[a.existing_status]?.cls || ''}">已在库(${esc(STATUS_META[a.existing_status]?.label || a.existing_status)})</span>`
                                : (a.recommended ? '<span class="chip accent">推荐</span>' : (a.ended ? '<span class="chip">已停用</span>' : '<span class="chip">可选</span>'));
                            return `
                                <tr>
                                    <td><input type="checkbox" data-mb-alias-idx="${idx}" ${a.recommended ? 'checked' : ''} /></td>
                                    <td><strong>${esc(a.name)}</strong>${a.is_primary ? ' <span class="chip info">Primary</span>' : ''}</td>
                                    <td class="cell-mono">${esc(a.locale || '-')}</td>
                                    <td>${esc(a.type || '-')}</td>
                                    <td>${statusChip}</td>
                                </tr>
                            `;
                        }).join('')}
                    </tbody>
                </table>
            </div>
        `;

        host.querySelectorAll('input[data-mb-alias-idx]').forEach((cb) => {
            cb.addEventListener('change', updateImportButton);
        });
        host.querySelector('#mbSelectRecBtn').onclick = () => {
            host.querySelectorAll('input[data-mb-alias-idx]').forEach((cb) => {
                cb.checked = Boolean(currentAliases[Number(cb.dataset.mbAliasIdx)]?.recommended);
            });
            updateImportButton();
        };
        host.querySelector('#mbSelectAllBtn').onclick = () => {
            host.querySelectorAll('input[data-mb-alias-idx]').forEach((cb) => {
                cb.checked = !currentAliases[Number(cb.dataset.mbAliasIdx)]?.exists;
            });
            updateImportButton();
        };
        host.querySelector('#mbSelectNoneBtn').onclick = () => {
            host.querySelectorAll('input[data-mb-alias-idx]').forEach((cb) => { cb.checked = false; });
            updateImportButton();
        };
        updateImportButton();
    };

    const fetchAliases = async (mbid) => {
        const target = (mbid || backdrop.querySelector('#mbArtistMbidInput').value || '').trim();
        if (!target) {
            showToast('请先搜索选择或填入 Artist MBID', 'warn');
            return;
        }
        const host = backdrop.querySelector('#mbAliasList');
        host.innerHTML = '<div class="form-hint" style="padding:12px;">正在从 MusicBrainz 拉取多语言别名...</div>';
        try {
            const data = await api.get(`/api/admin/artist-profiles/${profile.id}/mb-aliases`, { mbid: target });
            renderAliases(data);
        } catch (err) {
            host.innerHTML = `<div class="chip danger">${esc(err.message || '拉取失败')}</div>`;
        }
    };

    const searchMB = async () => {
        const kw = backdrop.querySelector('#mbArtistQuery').value.trim();
        if (!kw) {
            showToast('请输入搜索关键字', 'warn');
            return;
        }
        const host = backdrop.querySelector('#mbSearchResults');
        host.innerHTML = '<div class="form-hint" style="padding:8px 0;">正在搜索 MusicBrainz...</div>';
        try {
            const res = await api.get('/api/admin/artist-profiles/mb-search', { keyword: kw });
            const items = res.items || [];
            if (!items.length) {
                host.innerHTML = '<div class="form-hint">未找到匹配的 MusicBrainz 艺术家。</div>';
                return;
            }
            host.innerHTML = `
                <div class="table-wrap" style="max-height:190px;overflow-y:auto;">
                    <table class="data-table">
                        <thead><tr><th>名称</th><th>国家/地区</th><th>类型</th><th>消歧</th><th>匹配</th><th>操作</th></tr></thead>
                        <tbody>
                            ${items.map((c) => `
                                <tr>
                                    <td><strong>${esc(c.name)}</strong><div class="cell-mono form-hint">${esc(c.mbid)}</div></td>
                                    <td>${esc(c.country || '-')}</td>
                                    <td>${esc(c.type || '-')}</td>
                                    <td>${esc(c.disambiguation || '-')}</td>
                                    <td>${esc(String(c.score ?? '-'))}</td>
                                    <td><button class="btn btn-sm btn-primary" data-pick-mbid="${esc(c.mbid)}">选用并拉取</button></td>
                                </tr>
                            `).join('')}
                        </tbody>
                    </table>
                </div>
            `;
            host.querySelectorAll('[data-pick-mbid]').forEach((btn) => {
                btn.onclick = () => fetchAliases(btn.dataset.pickMbid);
            });
        } catch (err) {
            host.innerHTML = `<div class="chip danger">${esc(err.message || '搜索失败')}</div>`;
        }
    };

    backdrop.querySelector('#mbArtistSearchBtn').onclick = searchMB;
    backdrop.querySelector('#mbArtistQuery').addEventListener('keydown', (e) => {
        if (e.key === 'Enter') searchMB();
    });
    backdrop.querySelector('#mbArtistMbidInput').addEventListener('input', updateImportButton);
    backdrop.querySelector('#mbFetchAliasesBtn').onclick = () => fetchAliases();
    backdrop.querySelector('#mbImportSelectedBtn').onclick = async () => {
        const mbid = (backdrop.querySelector('#mbArtistMbidInput').value || currentMBID || '').trim();
        if (!mbid) return;
        const selected = Array.from(backdrop.querySelectorAll('input[data-mb-alias-idx]:checked'))
            .map((cb) => currentAliases[Number(cb.dataset.mbAliasIdx)])
            .filter(Boolean)
            .map((a) => ({ name: a.name, scope: 'both' }));
        const btn = backdrop.querySelector('#mbImportSelectedBtn');
        btn.disabled = true;
        try {
            const res = await api.post(`/api/admin/artist-profiles/${profile.id}/mb-aliases/import`, {
                artist_mbid: mbid,
                canonical_name: profile.artist_name,
                aliases: selected,
            });
            if (!selected.length) {
                showToast(`已关联 MBID：${mbid}`, 'ok');
            } else {
                showToast(`已绑定 MBID 并导入 ${res.imported_count || selected.length} 条别名（已热生效）`, 'ok');
            }
            close();
            if (onImported) onImported();
        } catch (err) {
            showToast(err.message || '导入失败', 'danger');
            updateImportButton();
        }
    };

    if (currentMBID) {
        fetchAliases(currentMBID);
    } else {
        searchMB();
    }
}

function openArtistBackfillModal({ sourceArtist = '', targetArtist = '', defaultSaveAlias = true, onApplied }) {
    const backdrop = document.createElement('div');
    backdrop.className = 'modal-backdrop';
    backdrop.innerHTML = `
        <div class="modal-box" style="width:min(760px,95vw);max-height:86vh;display:flex;flex-direction:column;">
            <div class="modal-header">
                <h3 class="drawer-title">艺术家历史数据纠偏 / 回填</h3>
                <button class="btn btn-sm" data-close>×</button>
            </div>
            <div class="modal-body" style="display:flex;flex-direction:column;gap:12px;">
                <div style="display:grid;grid-template-columns:1fr 1.3fr;gap:10px;align-items:end;">
                    <label class="form-field">
                        <span>源艺术家名（历史旧名）</span>
                        <input class="input" id="bfSourceArtist" value="${esc(sourceArtist)}" placeholder="例如：Yorushika / 平克·弗洛伊德" />
                    </label>
                    <label class="form-field">
                        <span>目标规范名（可从 MB 选用或手动输入）</span>
                        <div style="display:flex;gap:8px;">
                            <input class="input" id="bfTargetArtist" value="${esc(targetArtist)}" placeholder="例如：ヨルシカ / Pink Floyd" style="flex:1;" />
                            <button class="btn" id="bfSearchMBBtn" type="button">查 MB 规范名</button>
                        </div>
                    </label>
                </div>
                <div id="bfSelectedMBHint" class="form-hint" style="display:none;"></div>
                <div id="bfMBCandidates"></div>
                <div style="display:flex;flex-wrap:wrap;gap:14px;">
                    <label class="checkbox-inline"><input type="checkbox" id="bfSaveAlias" ${defaultSaveAlias ? 'checked' : ''} /> 同时写入别名映射并热生效</label>
                    <label class="checkbox-inline"><input type="checkbox" id="bfMergeProfile" checked /> 合并/清理旧艺术家资料</label>
                    <label class="checkbox-inline"><input type="checkbox" id="bfRunReconcile" checked /> 执行后后台重算排行榜统计</label>
                </div>
                <div id="bfPreviewHost"></div>
            </div>
            <div class="modal-footer" style="display:flex;justify-content:space-between;align-items:center;">
                <span class="form-hint">先预览影响面，确认无误后再执行（冲突专辑/曲目走安全合并，不物理删除）。</span>
                <div style="display:flex;gap:8px;">
                    <button class="btn" data-close>取消</button>
                    <button class="btn" id="bfPreviewBtn">预览影响 (Dry-Run)</button>
                    <button class="btn btn-primary" id="bfApplyBtn" disabled>确认执行纠偏</button>
                </div>
            </div>
        </div>
    `;
    document.body.appendChild(backdrop);

    let lastPreviewKey = '';
    let selectedTargetMBID = '';
    let selectedTargetName = '';
    const close = () => backdrop.remove();
    backdrop.querySelectorAll('[data-close]').forEach((btn) => btn.addEventListener('click', close));
    backdrop.addEventListener('click', (e) => {
        if (e.target === backdrop) close();
    });

    const syncSelectedMBHint = () => {
        const hint = backdrop.querySelector('#bfSelectedMBHint');
        if (!hint) return;
        if (selectedTargetMBID) {
            hint.innerHTML = `已关联 MusicBrainz 规范名：<strong>${esc(selectedTargetName)}</strong> <span class="cell-mono">(${esc(selectedTargetMBID)})</span>`;
            hint.style.display = '';
        } else {
            hint.innerHTML = '';
            hint.style.display = 'none';
        }
    };

    const getPayload = (dryRun) => ({
        source_artist: backdrop.querySelector('#bfSourceArtist').value.trim(),
        target_artist: backdrop.querySelector('#bfTargetArtist').value.trim(),
        target_artist_mbid: selectedTargetMBID,
        dry_run: dryRun,
        save_alias: backdrop.querySelector('#bfSaveAlias').checked,
        merge_profile: backdrop.querySelector('#bfMergeProfile').checked,
        run_reconcile: backdrop.querySelector('#bfRunReconcile').checked,
    });

    const currentKey = () => {
        const p = getPayload(true);
        return `${p.source_artist}=>${p.target_artist}|${p.merge_profile}`;
    };

    const syncApplyButton = () => {
        backdrop.querySelector('#bfApplyBtn').disabled = !lastPreviewKey || lastPreviewKey !== currentKey();
    };

    backdrop.querySelector('#bfTargetArtist').addEventListener('input', () => {
        const val = backdrop.querySelector('#bfTargetArtist').value.trim();
        if (val !== selectedTargetName) {
            selectedTargetMBID = '';
            selectedTargetName = '';
            syncSelectedMBHint();
        }
        syncApplyButton();
    });
    backdrop.querySelectorAll('#bfSourceArtist,#bfMergeProfile').forEach((el) => {
        el.addEventListener('input', syncApplyButton);
        el.addEventListener('change', syncApplyButton);
    });

    const PROFILE_ACTION_LABELS = {
        none: '无旧资料行',
        renamed: '直接改名为目标规范名',
        merged_deleted_source: '合并头像/MBID 到目标并清理旧行',
    };

    const renderReport = (r) => {
        const locked = Array.isArray(r.locked_album_conflicts) && r.locked_album_conflicts.length > 0
            ? `<div class="chip danger" style="margin-top:8px;">已锁定专辑冲突（将跳过）：${esc(r.locked_album_conflicts.join('；'))}</div>`
            : '';
        return `
            <div class="panel" style="padding:12px;">
                <div style="margin-bottom:8px;"><strong>${esc(r.source_artist)}</strong> → <strong>${esc(r.target_artist)}</strong> <span class="chip ${r.dry_run ? 'info' : 'ok'}">${r.dry_run ? '预演结果' : '已执行'}</span></div>
                <div style="display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:6px 12px;font-size:12.5px;">
                    <div>专辑改名：<strong>${r.albums_renamed || 0}</strong></div>
                    <div>专辑安全合并：<strong>${r.albums_merged || 0}</strong></div>
                    <div>曲目改名：<strong>${r.tracks_renamed || 0}</strong></div>
                    <div>曲目安全合并：<strong>${r.tracks_merged || 0}</strong></div>
                    <div>曲目专辑艺术家：<strong>${r.tracks_album_artist_updated || 0}</strong></div>
                    <div>播放流水 artist：<strong>${r.play_records_artist_updated || 0}</strong></div>
                    <div>播放流水 album_artist：<strong>${r.play_records_album_artist_updated || 0}</strong></div>
                    <div>收藏事件：<strong>${r.favorite_events_updated || 0}</strong></div>
                    <div>歌词更新 / 冲突跳过：<strong>${r.track_lyrics_updated || 0} / ${r.track_lyrics_skipped_conflicts || 0}</strong></div>
                    <div>曲目音眸：<strong>${r.track_insights_updated || 0}</strong></div>
                    <div>专辑音眸：<strong>${r.album_insights_updated || 0}</strong></div>
                    <div>待归因工单：<strong>${r.pending_work_items_updated || 0}</strong></div>
                </div>
                <div class="form-hint" style="margin-top:8px;">艺术家资料处理：${esc(PROFILE_ACTION_LABELS[r.artist_profile_action] || r.artist_profile_action || '无')}</div>
                ${locked}
            </div>
        `;
    };

    const runPreview = async () => {
        const payload = getPayload(true);
        if (!payload.source_artist || !payload.target_artist) {
            showToast('请填写源艺术家名和目标规范名', 'warn');
            return;
        }
        const host = backdrop.querySelector('#bfPreviewHost');
        host.innerHTML = '<div class="form-hint">正在扫描全库影响范围...</div>';
        try {
            const report = await api.post('/api/admin/artist-aliases/backfill', payload);
            lastPreviewKey = currentKey();
            host.innerHTML = renderReport(report);
            syncApplyButton();
        } catch (err) {
            lastPreviewKey = '';
            host.innerHTML = `<div class="chip danger">${esc(err.message || '预览失败')}</div>`;
            syncApplyButton();
        }
    };

    const searchMBCandidates = async () => {
        const kw = (backdrop.querySelector('#bfTargetArtist').value.trim() || backdrop.querySelector('#bfSourceArtist').value.trim());
        if (!kw) {
            showToast('请先填写源艺术家名或搜索关键词', 'warn');
            return;
        }
        const host = backdrop.querySelector('#bfMBCandidates');
        host.innerHTML = '<div class="form-hint">正在从 MusicBrainz 查询规范名候选...</div>';
        try {
            const res = await api.get('/api/admin/artist-profiles/mb-search', { keyword: kw });
            const items = res.items || [];
            if (!items.length) {
                host.innerHTML = '<div class="form-hint">未找到 MusicBrainz 候选，可在上方手动输入目标规范名。</div>';
                return;
            }
            host.innerHTML = `
                <div class="table-wrap" style="max-height:175px;overflow-y:auto;">
                    <table class="data-table">
                        <thead><tr><th>规范名</th><th>排序名</th><th>地区</th><th>类型</th><th>匹配</th><th>操作</th></tr></thead>
                        <tbody>
                            ${items.map((c, idx) => `
                                <tr>
                                    <td><strong>${esc(c.name)}</strong><div class="cell-mono form-hint">${esc(c.mbid)}</div></td>
                                    <td>${esc(c.sort_name || '-')}</td>
                                    <td>${esc(c.country || '-')}</td>
                                    <td>${esc(c.type || '-')}</td>
                                    <td>${esc(String(c.score ?? '-'))}</td>
                                    <td><button class="btn btn-sm btn-primary" data-bf-pick-idx="${idx}">设为目标</button></td>
                                </tr>
                            `).join('')}
                        </tbody>
                    </table>
                </div>
            `;
            host.querySelectorAll('[data-bf-pick-idx]').forEach((btn) => {
                btn.onclick = () => {
                    const picked = items[Number(btn.dataset.bfPickIdx)];
                    if (!picked) return;
                    selectedTargetMBID = picked.mbid || '';
                    selectedTargetName = picked.name || '';
                    backdrop.querySelector('#bfTargetArtist').value = selectedTargetName;
                    syncSelectedMBHint();
                    runPreview();
                };
            });
        } catch (err) {
            host.innerHTML = `<div class="chip danger">${esc(err.message || '查询 MusicBrainz 失败')}</div>`;
        }
    };

    backdrop.querySelector('#bfSearchMBBtn').onclick = searchMBCandidates;
    backdrop.querySelector('#bfPreviewBtn').onclick = runPreview;

    backdrop.querySelector('#bfApplyBtn').onclick = async () => {
        const payload = getPayload(false);
        const btn = backdrop.querySelector('#bfApplyBtn');
        btn.disabled = true;
        try {
            const report = await api.post('/api/admin/artist-aliases/backfill', payload);
            showToast(`已完成纠偏：${report.source_artist} → ${report.target_artist}`, 'ok');
            close();
            if (onApplied) onApplied(report);
        } catch (err) {
            showToast(err.message || '执行纠偏失败', 'danger');
            syncApplyButton();
        }
    };

    if (sourceArtist && targetArtist) {
        runPreview();
    } else if (sourceArtist && !targetArtist) {
        searchMBCandidates();
    }
}

export async function renderArtists(root, ctx) {
    const state = {
        tab: ctx.params.tab === 'aliases' ? 'aliases' : 'profiles',
        keyword: ctx.params.keyword || '',
        limit: 50,
        offset: 0,
        aliasStatus: ctx.params.status || '',
        aliasKeyword: '',
        aliasLimit: 50,
        aliasOffset: 0,
        pendingCount: 0,
    };

    const profileFields = [
        { name: 'artist_name', label: '艺术家名称 (artist_name)' },
        { name: 'artist_mbid', label: 'MusicBrainz Artist MBID' },
        { name: 'normalized_artist_key', label: '归一化 Key（留空自动生成）' },
        { name: 'avatar_url', label: '头像 URL', full: true },
        { name: 'avatar_object_key', label: '头像对象存储 Key', full: true },
    ];

    const aliasFields = [
        { name: 'alias_name', label: '播放器别名 (alias_name，如：艾芙琳·布荷许)' },
        { name: 'canonical_name', label: '权威规范名 (canonical_name，如：Évelyne Brochu)' },
        {
            name: 'scope', label: '作用域', type: 'select',
            options: [
                { value: 'both', label: '曲目 + 专辑艺术家' },
                { value: 'artist', label: '仅曲目艺术家' },
                { value: 'album_artist', label: '仅专辑艺术家' },
            ],
        },
        {
            name: 'status', label: '状态', type: 'select',
            options: [
                { value: 'confirmed', label: '已生效 (confirmed)' },
                { value: 'pending', label: '待确认 (pending)' },
                { value: 'ignored', label: '已忽略 (ignored)' },
            ],
        },
        { name: 'artist_mbid', label: '关联 MBID（可选）' },
        { name: 'sample_album', label: '样本专辑（可选）' },
    ];

    let candidateList = [];

    root.innerHTML = `
        <div class="page-header">
            <div>
                <h1 class="page-title">艺术家管理</h1>
                <p class="page-subtitle">维护头像资料、绑定 MusicBrainz MBID，并热管理繁体译名/罗马字别名映射规则</p>
            </div>
            <div class="page-actions">
                <button class="btn btn-primary" id="arCreateBtn">+ 新建资料</button>
                <button class="btn btn-primary" id="aaCreateBtn" style="display:none;">+ 新增别名</button>
            </div>
        </div>
        <div class="tabs-bar" style="margin-bottom:14px;">
            <button class="tab-btn ${state.tab === 'profiles' ? 'active' : ''}" data-tab="profiles">艺术家资料 (artist_profile)</button>
            <button class="tab-btn ${state.tab === 'aliases' ? 'active' : ''}" data-tab="aliases">别名映射 (artist_alias) <span class="chip warn" id="aaPendingBadge" style="display:none;margin-left:4px;">0</span></button>
        </div>
        <div id="arProfilesPane">
            <div class="panel">
                <div class="panel-header">
                    <h3 class="panel-title">快速添加艺术家 / 上传头像（头像可选）</h3>
                    <div style="display:flex;align-items:center;gap:12px;">
                        <span class="form-hint" id="arCandidateStats"></span>
                        <label class="checkbox-inline"><input type="checkbox" id="arOnlyMissingAvatar" /> 仅看缺头像</label>
                    </div>
                </div>
                <div style="display:flex;gap:8px;flex-wrap:wrap;align-items:center;position:relative;">
                    <div style="position:relative;min-width:280px;flex:1;max-width:380px;">
                        <input class="input" id="arCandidateSearch" placeholder="搜索全曲库歌手（支持任意 keyword）..." autocomplete="off" style="width:100%;" />
                        <div id="arCandidateDropdown" style="display:none;position:absolute;top:100%;left:0;right:0;z-index:30;max-height:280px;overflow-y:auto;margin-top:4px;background:var(--bg-elevated, #1c1f26);border:1px solid var(--border, #2e3440);border-radius:8px;box-shadow:0 8px 24px rgba(0,0,0,0.35);"></div>
                    </div>
                    <input class="input" id="arUploadName" placeholder="或直接输入任意艺术家名称..." style="width:220px;" />
                    <button class="btn" id="arAddWithoutAvatarBtn">跳过头像加入</button>
                    <input type="file" id="arUploadFile" accept="image/*" />
                    <button class="btn btn-primary" id="arUploadBtn">上传头像</button>
                </div>
            </div>
            <div class="filter-bar">
                <input class="input" id="arKeyword" placeholder="搜索艺术家或 ID..." value="${esc(state.keyword)}" style="width:220px;" />
                <button class="btn" id="arSearchBtn">查询</button>
            </div>
            <div id="arTableHost"></div>
        </div>
        <div id="arAliasesPane" style="display:none;">
            <div class="filter-bar">
                <select class="select" id="aaStatusFilter">
                    <option value="">全部状态</option>
                    <option value="pending">待确认候选</option>
                    <option value="confirmed">已生效</option>
                    <option value="ignored">已忽略</option>
                </select>
                <input class="input" id="aaKeyword" placeholder="搜索别名、规范名、样本专辑..." style="width:260px;" />
                <button class="btn" id="aaSearchBtn">查询</button>
            </div>
            <div id="aaTableHost"></div>
        </div>
    `;

    const updatePendingBadge = (count) => {
        state.pendingCount = Number(count || 0);
        const badge = root.querySelector('#aaPendingBadge');
        if (!badge) return;
        if (state.pendingCount > 0) {
            badge.textContent = String(state.pendingCount);
            badge.style.display = 'inline-flex';
        } else {
            badge.style.display = 'none';
        }
    };

    const syncTabUI = () => {
        const isProfiles = state.tab === 'profiles';
        root.querySelectorAll('.tab-btn').forEach((btn) => {
            btn.classList.toggle('active', btn.dataset.tab === state.tab);
        });
        root.querySelector('#arProfilesPane').style.display = isProfiles ? '' : 'none';
        root.querySelector('#arAliasesPane').style.display = isProfiles ? 'none' : '';
        root.querySelector('#arCreateBtn').style.display = isProfiles ? '' : 'none';
        root.querySelector('#aaCreateBtn').style.display = isProfiles ? 'none' : '';
    };

    const loadProfiles = async () => {
        const res = await api.get('/api/artist-profiles', { keyword: state.keyword, limit: state.limit, offset: state.offset });
        renderDataTable({
            container: root.querySelector('#arTableHost'),
            rows: res.items || [],
            total: res.total || 0,
            limit: state.limit,
            offset: state.offset,
            onPageChange: (n) => { state.offset = n; loadProfiles(); },
            onRowAction: async (act, row) => {
                if (act === 'edit') {
                    openEditDrawer({
                        title: `编辑艺术家资料 #${row.id}`, initial: row, fields: profileFields,
                        onSave: async (p) => { await api.put(`/api/admin/artist-profiles/${row.id}`, p); showToast('已更新资料', 'ok'); loadProfiles(); loadTopArtists(); },
                    });
                } else if (act === 'mb_aliases') {
                    openMBAliasModal({
                        profile: row,
                        onImported: () => { loadProfiles(); loadAliases(); },
                    });
                } else if (act === 'backfill') {
                    openArtistBackfillModal({
                        sourceArtist: row.artist_name,
                        defaultSaveAlias: true,
                        onApplied: () => { loadProfiles(); loadAliases(); loadTopArtists(); },
                    });
                } else if (act === 'delete') {
                    const ok = await confirmAction({ title: '删除艺术家资料', message: `确认删除 <strong>${esc(row.artist_name)}</strong> 的资料记录？`, confirmText: '删除', danger: true });
                    if (!ok) return;
                    await api.del(`/api/admin/artist-profiles/${row.id}`);
                    showToast('已删除', 'ok');
                    loadProfiles();
                    loadTopArtists();
                }
            },
            columns: [
                { key: 'id', label: 'ID', cls: 'cell-mono' },
                { key: 'avatar', label: '头像', render: (r) => r.avatar_url ? `<img src="${esc(mediaURL(r.avatar_url))}" style="width:28px;height:28px;border-radius:50%;object-fit:cover;" />` : '<span class="chip">无</span>' },
                { key: 'artist_name', label: '名称', render: (r) => `<a href="#/albums?keyword=${encodeURIComponent(r.artist_name)}"><strong>${esc(r.artist_name)}</strong></a>` },
                {
                    key: 'artist_mbid', label: 'MBID', cls: 'cell-mono',
                    render: (r) => r.artist_mbid
                        ? `<a href="https://musicbrainz.org/artist/${encodeURIComponent(r.artist_mbid)}" target="_blank" rel="noopener">${esc(r.artist_mbid.slice(0, 8))}…</a>`
                        : '<span class="chip">未关联</span>',
                },
                { key: 'normalized_artist_key', label: '归一化 Key', cls: 'cell-mono' },
                { key: 'updated_at', label: '更新时间', render: (r) => fmtTime(r.updated_at) },
                { key: 'actions', label: '操作', render: () => `<div class="cell-actions"><button class="btn btn-sm" data-row-action="mb_aliases">MB 别名</button><button class="btn btn-sm" data-row-action="backfill">纠偏</button><button class="btn btn-sm" data-row-action="edit">编辑</button><button class="btn btn-sm btn-danger" data-row-action="delete">删除</button></div>` },
            ],
        });
    };

    const loadAliases = async () => {
        const res = await api.get('/api/admin/artist-aliases', {
            status: state.aliasStatus,
            keyword: state.aliasKeyword,
            limit: state.aliasLimit,
            offset: state.aliasOffset,
        });
        updatePendingBadge(res.pending_count);
        renderDataTable({
            container: root.querySelector('#aaTableHost'),
            rows: res.items || [],
            total: res.total || 0,
            limit: state.aliasLimit,
            offset: state.aliasOffset,
            onPageChange: (n) => { state.aliasOffset = n; loadAliases(); },
            onRowAction: async (act, row) => {
                if (act === 'confirm') {
                    await api.put(`/api/admin/artist-aliases/${row.id}`, { status: 'confirmed' });
                    showToast(`已确认生效：${row.alias_name} → ${row.canonical_name}`, 'ok');
                    loadAliases();
                } else if (act === 'ignore') {
                    await api.put(`/api/admin/artist-aliases/${row.id}`, { status: 'ignored' });
                    showToast(`已忽略候选：${row.alias_name}`, 'ok');
                    loadAliases();
                } else if (act === 'backfill') {
                    openArtistBackfillModal({
                        sourceArtist: row.alias_name,
                        targetArtist: row.canonical_name,
                        defaultSaveAlias: false,
                        onApplied: () => { loadProfiles(); loadAliases(); loadTopArtists(); },
                    });
                } else if (act === 'edit') {
                    openEditDrawer({
                        title: `编辑别名映射 #${row.id}`, initial: row, fields: aliasFields,
                        onSave: async (p) => { await api.put(`/api/admin/artist-aliases/${row.id}`, p); showToast('已更新并热生效', 'ok'); loadAliases(); },
                    });
                } else if (act === 'delete') {
                    const ok = await confirmAction({ title: '删除别名规则', message: `确认删除 <strong>${esc(row.alias_name)}</strong> → <strong>${esc(row.canonical_name)}</strong>？`, confirmText: '删除', danger: true });
                    if (!ok) return;
                    await api.del(`/api/admin/artist-aliases/${row.id}`);
                    showToast('已删除并热刷新缓存', 'ok');
                    loadAliases();
                }
            },
            columns: [
                { key: 'id', label: 'ID', cls: 'cell-mono' },
                {
                    key: 'mapping', label: '映射关系',
                    render: (r) => `<strong>${esc(r.alias_name)}</strong> <span class="form-hint">→</span> <strong>${esc(r.canonical_name)}</strong>`,
                },
                { key: 'scope', label: '作用域', render: (r) => `<span class="chip">${esc(SCOPE_LABELS[r.scope] || r.scope)}</span>` },
                { key: 'source', label: '来源', render: (r) => `<span class="chip info">${esc(SOURCE_LABELS[r.source] || r.source)}</span>` },
                {
                    key: 'status', label: '状态',
                    render: (r) => {
                        const meta = STATUS_META[r.status] || { label: r.status, cls: '' };
                        return `<span class="chip ${meta.cls}">${esc(meta.label)}</span>`;
                    },
                },
                { key: 'sample_album', label: '样本专辑', render: (r) => r.sample_album ? esc(r.sample_album) : '<span class="form-hint">-</span>' },
                { key: 'updated_at', label: '更新时间', render: (r) => fmtTime(r.updated_at) },
                {
                    key: 'actions', label: '操作',
                    render: (r) => {
                        const pendingBtns = r.status === 'pending'
                            ? `<button class="btn btn-sm btn-primary" data-row-action="confirm">确认生效</button><button class="btn btn-sm" data-row-action="ignore">忽略</button>`
                            : '';
                        return `<div class="cell-actions">${pendingBtns}<button class="btn btn-sm" data-row-action="backfill">回填</button><button class="btn btn-sm" data-row-action="edit">编辑</button><button class="btn btn-sm btn-danger" data-row-action="delete">删除</button></div>`;
                    },
                },
            ],
        });
    };

    const renderCandidateDropdown = (items) => {
        const dropdown = root.querySelector('#arCandidateDropdown');
        if (!dropdown) return;
        const onlyMissing = root.querySelector('#arOnlyMissingAvatar')?.checked;
        const filtered = onlyMissing ? items.filter((c) => !c.has_avatar) : items;

        if (!filtered.length) {
            dropdown.innerHTML = '<div class="form-hint" style="padding:10px 12px;">未匹配到曲库艺人，可直接点「跳过头像加入」手动建档。</div>';
            return;
        }
        dropdown.innerHTML = filtered.map((c) => {
            const avatarTag = c.has_avatar ? '<span class="chip ok">有头像</span>' : '<span class="chip">无头像</span>';
            const profileTag = c.has_profile ? '<span class="chip info">已建档</span>' : '<span class="chip warn">未建档</span>';
            const mbTag = c.artist_mbid ? '<span class="chip accent">MBID</span>' : '';
            const stats = `${c.track_count || 0}首 / ${c.play_count || 0}播`;
            return `
                <div data-pick-artist="${esc(c.artist_name)}" style="padding:8px 12px;cursor:pointer;display:flex;justify-content:space-between;align-items:center;gap:8px;border-bottom:1px solid rgba(255,255,255,0.06);">
                    <div style="min-width:0;">
                        <div style="font-weight:600;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;">${esc(c.artist_name)}</div>
                        <div class="form-hint">${esc(stats)}</div>
                    </div>
                    <div style="display:flex;gap:4px;flex-shrink:0;">${profileTag}${avatarTag}${mbTag}</div>
                </div>
            `;
        }).join('');

        dropdown.querySelectorAll('[data-pick-artist]').forEach((el) => {
            el.addEventListener('mousedown', (e) => {
                e.preventDefault();
                const name = el.dataset.pickArtist;
                root.querySelector('#arCandidateSearch').value = name;
                root.querySelector('#arUploadName').value = name;
                dropdown.style.display = 'none';
            });
        });
    };

    const updateCandidateStats = () => {
        const missing = candidateList.filter((c) => !c.has_avatar);
        const uploaded = candidateList.filter((c) => c.has_avatar);
        const statsEl = root.querySelector('#arCandidateStats');
        if (statsEl) {
            statsEl.textContent = `热门候选 ${candidateList.length} 位（待上传 ${missing.length} · 已上传 ${uploaded.length}）`;
        }
    };

    let searchTimer = null;
    const searchCandidates = async (kw) => {
        const dropdown = root.querySelector('#arCandidateDropdown');
        const trimmed = (kw || '').trim();
        if (!trimmed) {
            renderCandidateDropdown(candidateList);
            return;
        }
        dropdown.innerHTML = '<div class="form-hint" style="padding:10px 12px;">正在检索全曲库歌手...</div>';
        try {
            const res = await api.get('/api/artist-profiles/top-artists', { keyword: trimmed, limit: 50 });
            renderCandidateDropdown(Array.isArray(res.candidates) ? res.candidates : []);
        } catch {
            dropdown.innerHTML = '<div class="form-hint" style="padding:10px 12px;">检索失败，请稍后重试。</div>';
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
            updateCandidateStats();
            const dropdown = root.querySelector('#arCandidateDropdown');
            if (dropdown && dropdown.style.display !== 'none') {
                searchCandidates(root.querySelector('#arCandidateSearch').value);
            }
        } catch { /* noop */ }
    };

    root.querySelectorAll('.tab-btn').forEach((btn) => {
        btn.onclick = () => {
            state.tab = btn.dataset.tab;
            syncTabUI();
            if (state.tab === 'aliases') loadAliases();
            else loadProfiles();
        };
    });

    const candidateSearchInput = root.querySelector('#arCandidateSearch');
    const candidateDropdown = root.querySelector('#arCandidateDropdown');
    candidateSearchInput.addEventListener('focus', () => {
        candidateDropdown.style.display = 'block';
        searchCandidates(candidateSearchInput.value);
    });
    candidateSearchInput.addEventListener('blur', () => {
        setTimeout(() => { candidateDropdown.style.display = 'none'; }, 150);
    });
    candidateSearchInput.addEventListener('input', () => {
        root.querySelector('#arUploadName').value = candidateSearchInput.value.trim();
        candidateDropdown.style.display = 'block';
        clearTimeout(searchTimer);
        searchTimer = setTimeout(() => searchCandidates(candidateSearchInput.value), 220);
    });
    root.querySelector('#arOnlyMissingAvatar').onchange = () => {
        if (candidateDropdown.style.display !== 'none') {
            searchCandidates(candidateSearchInput.value);
        }
    };

    root.querySelector('#arAddWithoutAvatarBtn').onclick = async () => {
        const name = (root.querySelector('#arUploadName').value || candidateSearchInput.value || '').trim();
        if (!name) { showToast('请先选择或输入艺术家名称', 'warn'); return; }
        const btn = root.querySelector('#arAddWithoutAvatarBtn');
        btn.disabled = true;
        try {
            await api.post('/api/admin/artist-profiles', { artist_name: name });
            showToast(`已添加艺术家资料：${name}`, 'ok');
            loadProfiles();
            loadTopArtists();
        } catch (err) {
            showToast(err.message || '添加失败（可能已存在）', 'warn');
        } finally {
            btn.disabled = false;
        }
    };

    root.querySelector('#arUploadBtn').onclick = () => {
        const name = root.querySelector('#arUploadName').value.trim();
        const file = root.querySelector('#arUploadFile').files?.[0];
        if (!name || !file) { showToast('请填写艺术家名称并选择图片', 'warn'); return; }
        const reader = new FileReader();
        reader.onload = async () => {
            await api.post('/api/artist-profiles/avatar', { artist_name: name, data: reader.result });
            showToast(`已上传 ${name} 头像`, 'ok');
            root.querySelector('#arUploadFile').value = '';
            loadProfiles();
            loadTopArtists();
        };
        reader.readAsDataURL(file);
    };
    root.querySelector('#arSearchBtn').onclick = () => {
        state.keyword = root.querySelector('#arKeyword').value.trim();
        state.offset = 0;
        loadProfiles();
    };
    root.querySelector('#arKeyword').addEventListener('keydown', (e) => {
        if (e.key === 'Enter') root.querySelector('#arSearchBtn').click();
    });
    root.querySelector('#arCreateBtn').onclick = () => openEditDrawer({
        title: '新建艺术家资料', fields: profileFields,
        onSave: async (p) => { await api.post('/api/admin/artist-profiles', p); showToast('创建成功', 'ok'); loadProfiles(); loadTopArtists(); },
    });

    root.querySelector('#aaStatusFilter').value = state.aliasStatus;
    root.querySelector('#aaStatusFilter').onchange = (e) => {
        state.aliasStatus = e.target.value;
        state.aliasOffset = 0;
        loadAliases();
    };
    root.querySelector('#aaSearchBtn').onclick = () => {
        state.aliasKeyword = root.querySelector('#aaKeyword').value.trim();
        state.aliasOffset = 0;
        loadAliases();
    };
    root.querySelector('#aaKeyword').addEventListener('keydown', (e) => {
        if (e.key === 'Enter') root.querySelector('#aaSearchBtn').click();
    });
    root.querySelector('#aaCreateBtn').onclick = () => openEditDrawer({
        title: '新增艺术家别名映射', initial: { scope: 'both', status: 'confirmed' }, fields: aliasFields,
        onSave: async (p) => { await api.post('/api/admin/artist-aliases', p); showToast('已保存并热生效', 'ok'); loadAliases(); },
    });

    syncTabUI();
    loadTopArtists();
    loadAliases();

    ctx.setPageRefresh(() => {
        loadProfiles();
        loadAliases();
        loadTopArtists();
    });
    await loadProfiles();
}

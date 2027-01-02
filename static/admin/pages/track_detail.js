import {api} from '../core/api.js';
import {navigate} from '../core/router.js';
import {artistLinkHTML} from '../core/artist_nav.js';
import {esc, fmtDuration, fmtTime} from '../core/format.js';
import {downloadInsightMarkdown} from '../core/insight_editorial.js';
import {openNeoDBReviewDrawer} from '../components/neodb_review_drawer.js';
import {openEditDrawer} from '../components/edit_drawer.js';
import {openInsightLauncher} from '../components/insight_launcher.js';
import {openInsightViewer, renderInsightVersionHeader} from '../components/insight_viewer.js';
import {openMergeModal} from '../components/merge_modal.js';
import {confirmAction} from '../components/confirm_modal.js';
import {openUnlinkModal} from '../components/unlink_modal.js';
import {showToast} from '../components/toast.js';
import {withButtonBusy} from '../core/ui.js';
import {mountCombobox, mountRelationPicker} from '../components/relation_picker.js';
import {mountArtistPicker} from '../components/artist_picker.js';
import {LYRICS_LANG_OPTIONS, LYRICS_SOURCE_OPTIONS, PLAYER_SOURCE_OPTIONS,} from '../core/enums.js';

const TABS = [
    { key: 'info', label: '基础元数据' },
    { key: 'albums', label: '所属专辑' },
    { key: 'lyrics', label: '歌词维护' },
    { key: 'insight', label: '曲目音眸' },
    { key: 'activity', label: '播放流水与收藏' },
];

export async function renderTrackDetail(root, ctx) {
    const trackId = Number(ctx.id);
    if (!trackId) { root.innerHTML = '<div class="empty-state">无效的曲目 ID</div>'; return; }

    const state = { tab: ctx.params.tab || 'info', track: null, tabPickers: [] };

    const cleanupTabPickers = () => {
        state.tabPickers.forEach((p) => p?.destroy?.());
        state.tabPickers = [];
    };

    const loadTrack = async () => {
        cleanupTabPickers();
        const track = await api.get(`/api/admin/tracks/${trackId}`);
        state.track = track;
        ctx.setBreadcrumb([
            { label: '曲目 (track)', href: '#/tracks' },
            { label: `${track.artist} · ${track.track} (#${track.id})` },
        ]);
        renderShell();
        await renderActiveTab();
    };

    const renderShell = () => {
        const t = state.track;
        root.innerHTML = `
            <div class="entity-hero">
                <div class="entity-hero-left">
                    <div class="entity-cover">♪</div>
                    <div class="entity-meta">
                        <h1 class="entity-title">${esc(t.track)}</h1>
                        <div class="entity-subtitle">
                            ${artistLinkHTML(t.artist, 0, { cls: '' })} · ${esc(t.album)} ${t.album_subtitle ? `(${esc(t.album_subtitle)})` : ''}
                        </div>
                        <div class="entity-pills">
                            <span class="chip">ID #${t.id}</span>
                            <span class="code-inline">D${t.disc_number || 1}-${t.track_number || 0}</span>
                            <span class="chip">时长 ${fmtDuration(t.duration)}</span>
                            <span class="chip">播放 ${t.play_count || 0}</span>
                            ${t.is_apple_music_fav ? '<span class="chip accent">AM 已收藏</span>' : ''}
                            ${t.is_last_fm_fav ? '<span class="chip accent">Last.fm 已收藏</span>' : ''}
                            ${t.is_listenbrainz_fav ? '<span class="chip accent">LB 已收藏</span>' : ''}
                        </div>
                    </div>
                </div>
                <div class="entity-actions">
                    <button class="btn" id="tdBackBtn">← 返回曲目库</button>
                    <button class="btn" id="tdMergeBtn">安全合并</button>
                </div>
            </div>
            <div class="segmented-tabs" id="tdTabs">
                ${TABS.map((tb) => `<button class="seg-btn ${state.tab === tb.key ? 'active' : ''}" data-tab="${tb.key}">${esc(tb.label)}</button>`).join('')}
            </div>
            <div id="tdTabBody"><div class="loading-state">加载中...</div></div>
        `;
        root.querySelector('#tdBackBtn').onclick = () => navigate('/tracks');
        root.querySelector('#tdMergeBtn').onclick = () => openMergeModal({
            title: `安全合并曲目 #${trackId}`, endpoint: '/api/admin/tracks/merge', defaultSourceId: trackId, label: 'Track ID', entityType: 'track',
            onMerged: (r) => { if (r?.target_id) navigate(`/tracks/${r.target_id}`); else loadTrack(); },
        });
        root.querySelectorAll('#tdTabs .seg-btn').forEach((btn) => {
            btn.onclick = () => {
                state.tab = btn.dataset.tab;
                root.querySelectorAll('#tdTabs .seg-btn').forEach((b) => b.classList.toggle('active', b.dataset.tab === state.tab));
                renderActiveTab();
            };
        });
    };

    const renderActiveTab = async () => {
        cleanupTabPickers();
        const body = root.querySelector('#tdTabBody');
        body.innerHTML = '<div class="loading-state">加载中...</div>';
        if (state.tab === 'info') await renderInfoTab(body);
        else if (state.tab === 'albums') await renderAlbumsTab(body);
        else if (state.tab === 'lyrics') await renderLyricsTab(body);
        else if (state.tab === 'insight') await renderInsightTab(body);
        else if (state.tab === 'activity') await renderActivityTab(body);
    };

    const renderInfoTab = async (body) => {
        const t = state.track;
        body.innerHTML = `
            <section class="panel">
                <div class="panel-header"><h3 class="panel-title">曲目基础元数据</h3></div>
                <form class="form-grid" id="tdInfoForm">
                    <div class="form-field"><label>曲名 (track)</label><input class="input" name="track" value="${esc(t.track)}" /></div>
                    <div class="form-field"><label>艺术家 (artist)</label><div class="picker-slot" id="tdArtistSlot"></div></div>
                    <div class="form-field"><label>专辑 (album)</label><input class="input" name="album" value="${esc(t.album)}" /></div>
                    <div class="form-field"><label>版本说明 (album_subtitle)</label><input class="input" name="album_subtitle" value="${esc(t.album_subtitle)}" /></div>
                    <div class="form-field"><label>专辑艺人</label><div class="picker-slot" id="tdAlbumArtistSlot"></div></div>
                    <div class="form-field"><label>流派 (genre)</label><div class="picker-slot" id="tdGenreSlot"></div></div>
                    <div class="form-field"><label>碟号</label><input class="input" type="number" name="disc_number" value="${esc(t.disc_number || 1)}" /></div>
                    <div class="form-field"><label>轨号</label><input class="input" type="number" name="track_number" value="${esc(t.track_number || 0)}" /></div>
                    <div class="form-field"><label>时长 (秒)</label><input class="input" type="number" name="duration" value="${esc(t.duration || 0)}" /></div>
                    <div class="form-field"><label>播放数</label><input class="input" type="number" name="play_count" value="${esc(t.play_count || 0)}" /></div>
                    <div class="form-field"><label>作曲</label><input class="input" name="composer" value="${esc(t.composer)}" /></div>
                    <div class="form-field"><label>来源</label><div class="picker-slot" id="tdSourceSlot"></div></div>
                    <div class="form-field full"><label>MusicBrainz Recording ID</label><input class="input" name="music_brainz_id" value="${esc(t.music_brainz_id)}" /></div>
                    <div class="form-field full" style="flex-direction:column;gap:8px;">
                        <div style="display:flex;gap:16px;flex-wrap:wrap;align-items:center;">
                            <label class="checkbox-inline"><input type="checkbox" name="is_apple_music_fav" ${t.is_apple_music_fav ? 'checked' : ''} /> Apple Music 收藏</label>
                            <label class="checkbox-inline"><input type="checkbox" name="is_last_fm_fav" ${t.is_last_fm_fav ? 'checked' : ''} /> Last.fm 收藏</label>
                            <label class="checkbox-inline"><input type="checkbox" name="is_listenbrainz_fav" ${t.is_listenbrainz_fav ? 'checked' : ''} /> ListenBrainz 收藏</label>
                            <label class="checkbox-inline"><input type="checkbox" name="skip_normalize" /> 跳过繁简归一</label>
                        </div>
                        <span class="form-hint">以上收藏勾选框仅修正本地 track 表记录，不会调用外部平台接口；如需同步至 Last.fm / ListenBrainz 并写入意图事件与 Outbox，请前往「播放流水与收藏」Tab。</span>
                    </div>
                    <div class="form-field full" style="align-items:flex-end;">
                        <button type="submit" class="btn btn-primary">保存曲目修改</button>
                    </div>
                </form>
            </section>
        `;
        state.tabPickers.push(
            mountArtistPicker(body.querySelector('#tdArtistSlot'), {name: 'artist', value: t.artist || ''}),
            mountArtistPicker(body.querySelector('#tdAlbumArtistSlot'), {
                name: 'album_artist',
                value: t.album_artist || ''
            }),
            mountRelationPicker(body.querySelector('#tdGenreSlot'), {
                name: 'genre', relation: 'genre', value: t.genre || '', allowCustom: true,
            }),
            mountCombobox(body.querySelector('#tdSourceSlot'), {
                name: 'source', options: PLAYER_SOURCE_OPTIONS, value: t.source || '',
            }),
        );
        body.querySelector('#tdInfoForm').onsubmit = async (e) => {
            e.preventDefault();
            const f = e.currentTarget;
            const payload = {
                track: f.track.value, artist: f.artist.value, album: f.album.value,
                album_subtitle: f.album_subtitle.value, album_artist: f.album_artist.value,
                genre: f.genre.value, disc_number: Number(f.disc_number.value || 1),
                track_number: Number(f.track_number.value || 0), duration: Number(f.duration.value || 0),
                play_count: Number(f.play_count.value || 0), composer: f.composer.value,
                source: f.source.value, music_brainz_id: f.music_brainz_id.value,
                is_apple_music_fav: f.is_apple_music_fav.checked,
                is_last_fm_fav: f.is_last_fm_fav.checked,
                is_listenbrainz_fav: f.is_listenbrainz_fav.checked,
                skip_normalize: f.skip_normalize.checked,
            };
            await api.put(`/api/admin/tracks/${trackId}`, payload);
            showToast('曲目已保存', 'ok');
            loadTrack();
        };
    };

    const renderAlbumsTab = async (body) => {
        const res = await api.get('/api/admin/track-albums', { track_id: trackId, limit: 50, offset: 0 });
        const rows = res.items || [];
        body.innerHTML = `
            <section class="panel">
                <div class="panel-header">
                    <h3 class="panel-title">所属专辑关联 (${rows.length})</h3>
                    <button class="btn btn-primary btn-sm" id="tdBindAlbumBtn">+ 挂接至专辑</button>
                </div>
                <div class="table-wrap">
                    <table class="data-table">
                        <thead><tr><th>专辑（点击进入专辑工作台）</th><th>位置</th><th>MB Recording ID</th><th>操作</th></tr></thead>
                        <tbody>
                            ${rows.length === 0 ? '<tr><td colspan="4" class="empty-state">该曲目为孤儿曲目，尚未关联任何专辑</td></tr>' : rows.map((r) => `
                                <tr>
                                    <td><a class="entity-link" href="#/albums/${r.album_id}">${esc(r.album_name || `专辑 #${r.album_id}`)}</a> <a class="fk-link" href="#/albums/${r.album_id}">#${r.album_id}</a><div class="form-hint">${artistLinkHTML(r.album_artist, 0, { cls: 'form-hint' })}</div></td>
                                    <td class="cell-mono">D${r.disc_number || 1}-${r.track_number || 0}</td>
                                    <td class="cell-mono">${esc(r.mb_recording_id || '-')}</td>
                                    <td><button class="btn btn-sm btn-danger" data-unlink-id="${r.id}">解绑</button></td>
                                </tr>
                            `).join('')}
                        </tbody>
                    </table>
                </div>
            </section>
        `;
        body.querySelector('#tdBindAlbumBtn').onclick = () => openEditDrawer({
            title: `将曲目 #${trackId} 挂接至专辑`,
            initial: { track_id: trackId, disc_number: state.track.disc_number || 1, track_number: state.track.track_number || 0, track: state.track.track },
            fields: [
                { name: 'album_id', label: '目标 album_id', type: 'relation', relation: 'album' },
                { name: 'disc_number', label: '碟号', type: 'number' },
                { name: 'track_number', label: '轨号', type: 'number' },
                { name: 'track', label: '冗余曲名' },
            ],
            onSave: async (p) => {
                await api.post('/api/admin/track-albums', { ...p, track_id: trackId });
                showToast('已挂接至专辑', 'ok');
                renderAlbumsTab(body);
            },
        });
        body.onclick = async (e) => {
            const id = Number(e.target.closest('[data-unlink-id]')?.dataset.unlinkId);
            if (!id) return;
            const row = rows.find((x) => Number(x.id) === id) || { id, track_id: trackId };
            await openUnlinkModal({
                kind: 'track_album',
                row,
                track: state.track,
                onConfirm: async () => {
                    await api.del(`/api/admin/track-albums/${id}`);
                    showToast('已解绑', 'ok');
                    renderAlbumsTab(body);
                },
            });
        };
    };

    const renderLyricsTab = async (body) => {
        const t = state.track;
        const res = await api.get('/api/admin/lyrics', { keyword: t.track, limit: 20, offset: 0 });
        const norm = (s) => String(s || '').trim().toLowerCase();
        const matched = (res.items || []).find((x) => Number(x.track_id) === trackId)
            || (res.items || []).find((x) => norm(x.artist) === norm(t.artist) && norm(x.album) === norm(t.album) && norm(x.track) === norm(t.track))
            || null;
        body.innerHTML = `
            <section class="panel">
                <div class="panel-header">
                    <h3 class="panel-title">歌词在线维护 ${matched ? `<span class="chip">#${matched.id} · ${esc(matched.lyrics_source || '')}</span>` : '<span class="chip">暂无歌词</span>'}</h3>
                    <div class="cell-actions">
                        <button class="btn btn-sm ${matched ? '' : 'btn-primary'}" id="tlFetchBtn">${matched ? '强制重抓' : '获取歌词'}</button>
                        ${matched ? '<button class="btn btn-sm btn-danger" id="tlDeleteBtn">删除</button>' : ''}
                    </div>
                </div>
                <form class="form-grid" id="tlForm">
                    <div class="form-field"><label>来源 (lyrics_source)</label><div class="picker-slot" id="tlSourceSlot"></div></div>
                    <div class="form-field"><label>语言代码</label><div class="picker-slot" id="tlLangSlot"></div></div>
                    <div class="form-field full"><label class="checkbox-inline"><input type="checkbox" name="synced" ${matched?.synced ? 'checked' : ''} /> 同步 LRC 时间轴</label></div>
                    <div class="form-field full"><label>歌词正文</label><textarea class="textarea" name="lyrics_original" rows="16">${esc(matched?.lyrics_original || '')}</textarea></div>
                    <div class="form-field full" style="align-items:flex-end;">
                        <button type="submit" class="btn btn-primary">${matched ? '保存歌词修订' : '新建并保存歌词'}</button>
                    </div>
                </form>
            </section>
        `;
        state.tabPickers.push(
            mountCombobox(body.querySelector('#tlSourceSlot'), {
                name: 'lyrics_source', options: LYRICS_SOURCE_OPTIONS, value: matched?.lyrics_source || 'admin_manual',
            }),
            mountCombobox(body.querySelector('#tlLangSlot'), {
                name: 'lang_code', options: LYRICS_LANG_OPTIONS, value: matched?.lang_code || '',
            }),
        );
        body.querySelector('#tlForm').onsubmit = async (e) => {
            e.preventDefault();
            const f = e.currentTarget;
            const payload = {
                track_id: trackId, artist: t.artist, album: t.album, track: t.track,
                lyrics_source: f.lyrics_source.value, lang_code: f.lang_code.value,
                synced: f.synced.checked, lyrics_original: f.lyrics_original.value,
            };
            if (matched) await api.put(`/api/admin/lyrics/${matched.id}`, payload);
            else await api.post('/api/admin/lyrics', payload);
            showToast('歌词已保存', 'ok');
            renderLyricsTab(body);
        };
        body.querySelector('#tlFetchBtn')?.addEventListener('click', async (e) => {
            await withButtonBusy(e.currentTarget, '抓取中...', async () => {
                if (matched) {
                    const r = await api.post(`/api/admin/lyrics/${matched.id}/refetch`);
                    showToast(`已触发强制重抓 (${r.status || 'pending'})`, 'ok');
                } else {
                    const r = await api.get('/api/track-lyrics', {
                        artist: t.artist,
                        album: t.album,
                        track: t.track,
                        trackNumber: t.track_number || 0,
                        discNumber: t.disc_number || 1,
                        force: 'true',
                    });
                    if (r?.lyrics) {
                        showToast('歌词抓取成功', 'ok');
                        renderLyricsTab(body);
                        return;
                    }
                    showToast(`已触发后台抓取歌词 (${r?.status || 'pending'})，稍候自动刷新`, 'ok');
                }
                // 异步抓取场景：短暂延迟后自动复查刷新最多 3 次
                for (let attempt = 0; attempt < 3; attempt++) {
                    await new Promise((resolve) => setTimeout(resolve, 2000));
                    const check = await api.get('/api/admin/lyrics', { keyword: t.track, limit: 20, offset: 0 });
                    const found = (check.items || []).find((x) => Number(x.track_id) === trackId)
                        || (check.items || []).find((x) => norm(x.artist) === norm(t.artist) && norm(x.album) === norm(t.album) && norm(x.track) === norm(t.track));
                    if (found && (!matched || found.updated_at !== matched.updated_at || found.lyrics_original !== matched.lyrics_original)) {
                        showToast('歌词已抓取入库并自动刷新', 'ok');
                        renderLyricsTab(body);
                        return;
                    }
                }
            });
        });
        body.querySelector('#tlDeleteBtn')?.addEventListener('click', async () => {
            const ok = await confirmAction({ title: '删除歌词', message: '确认删除该曲目歌词记录？', confirmText: '删除', danger: true });
            if (!ok) return;
            await api.del(`/api/admin/lyrics/${matched.id}`);
            showToast('已删除歌词', 'ok');
            renderLyricsTab(body);
        });
    };

    const renderInsightTab = async (body) => {
        const t = state.track;
        const res = await api.get('/api/track-insight', { artist: t.artist, album: t.album, track: t.track, trackNumber: t.track_number, discNumber: t.disc_number });
        const insights = res.insights || [];
        const recommendedId = res.recommended_insight_id || 0;
        body.innerHTML = `
            <section class="panel">
                <div class="panel-header">
                    <h3 class="panel-title">曲目音眸版本 (${insights.length})</h3>
                    <span style="font-size:12px;color:var(--text-dim);margin-right:auto;margin-left:10px;">按反馈评分降序，同分最新优先</span>
                    <button class="btn btn-primary btn-sm" id="tdNewInsBtn">+ 发起新音眸任务</button>
                </div>
                ${insights.length === 0 ? '<div class="empty-state">暂无曲目音眸解析</div>' : insights.map((ins) => `
                    <div class="cand-card" data-ins-id="${ins.id}">
                        ${renderInsightVersionHeader(ins, recommendedId)}
                        <div style="font-size:12.5px;color:var(--text-muted);">${esc((ins.analysis_summary || '').slice(0, 180))}...</div>
                        <div class="cell-actions">
                            <button class="btn btn-sm btn-primary" data-ins-act="view">阅读与审核</button>
                            <button class="btn btn-sm" data-ins-act="edit">在线修订</button>
                            <button class="btn btn-sm" data-ins-act="export-md">导出 Markdown</button>
                            <button class="btn btn-sm" data-ins-act="publish-neodb">发布到 NeoDB</button>
                            <button class="btn btn-sm" data-ins-act="toggle">切换启停</button>
                            <button class="btn btn-sm btn-danger" data-ins-act="delete">删除</button>
                        </div>
                    </div>
                `).join('')}
            </section>
        `;
        body.querySelector('#tdNewInsBtn').onclick = () => {
            openInsightLauncher({
                targetType: 'track',
                artist: t.artist,
                album: t.album,
                track: t.track,
                trackNumber: t.track_number,
                discNumber: t.disc_number,
            });
        };
        body.onclick = async (e) => {
            const btn = e.target.closest('[data-ins-act]');
            if (!btn) return;
            const id = Number(btn.closest('[data-ins-id]').dataset.insId);
            const act = btn.dataset.insAct;
            if (act === 'view') {
                openInsightViewer({ id, targetType: 'track', onChanged: () => renderInsightTab(body) });
            } else if (act === 'edit') {
                const full = await api.get(`/api/insights/${id}`, { analysis_target_type: 'track' });
                openEditDrawer({
                    title: `修订曲目音眸 #${id}`, initial: full, wide: true,
                    fields: [
                        { name: 'analysis_summary', label: '核心总结', type: 'textarea', rows: 6, full: true },
                        { name: 'lyrics_translation', label: '歌词翻译', type: 'textarea', rows: 6, full: true },
                        { name: 'background_info', label: '背景信息', type: 'textarea', rows: 4, full: true },
                        { name: 'era_context', label: '时代语境', type: 'textarea', rows: 4, full: true },
                        { name: 'is_disabled', label: '已禁用', type: 'checkbox' },
                    ],
                    onSave: async (p) => { await api.put(`/api/admin/insights/${id}?analysis_target_type=track`, p); showToast('已更新', 'ok'); renderInsightTab(body); },
                });
            } else if (act === 'export-md') {
                const full = await api.get(`/api/insights/${id}`, {analysis_target_type: 'track'});
                const filename = downloadInsightMarkdown(full, 'track');
                showToast(`已导出 ${filename}`, 'ok');
            } else if (act === 'publish-neodb') {
                const full = await api.get(`/api/insights/${id}`, {analysis_target_type: 'track'});
                const resolvedAlbumId = Number(full?.album_id || state.albums?.[0]?.id || 0);
                openNeoDBReviewDrawer({albumId: resolvedAlbumId, insightData: full, targetType: 'track'});
            } else if (act === 'toggle') {
                await api.post(`/api/insights/${id}/toggle-status?analysis_target_type=track`);
                renderInsightTab(body);
            } else if (act === 'delete') {
                const ok = await confirmAction({ title: '删除音眸', message: `确认删除曲目音眸 #${id}？`, confirmText: '删除', danger: true });
                if (!ok) return;
                await api.del(`/api/insights/${id}`, { analysis_target_type: 'track' });
                renderInsightTab(body);
            }
        };
    };

    const renderActivityTab = async (body) => {
        const t = state.track;
        const [plays, favs] = await Promise.all([
            api.get('/api/admin/play-records', { resolved_track_id: trackId, limit: 50, offset: 0 }),
            api.get('/api/admin/favorite-events', { keyword: t.track, limit: 30, offset: 0 }),
        ]);
        const playRows = plays.items || [];
        const favRows = (favs.items || []).filter((x) => Number(x.resolved_track_id) === trackId || x.artist === t.artist);
        body.innerHTML = `
            <section class="panel" style="margin-bottom:16px;">
                <div class="panel-header">
                    <h3 class="panel-title">外部收藏状态同步</h3>
                    <span class="form-hint">先写入 track_favorite_event 留痕，再经统一 Dispatcher 同步；失败自动进入 scrobble_outbox 重试</span>
                </div>
                <div style="display:flex;gap:14px;flex-wrap:wrap;align-items:center;justify-content:space-between;">
                    <div style="display:flex;gap:10px;flex-wrap:wrap;align-items:center;">
                        <span class="chip ${t.is_last_fm_fav ? 'accent' : ''}">Last.fm：${t.is_last_fm_fav ? '已收藏' : '未收藏'}</span>
                        <span class="chip ${t.is_listenbrainz_fav ? 'accent' : ''}">ListenBrainz：${t.is_listenbrainz_fav ? '已收藏' : '未收藏'}</span>
                        <span class="chip ${t.is_apple_music_fav ? 'accent' : ''}" title="Apple Music 仅支持宿主当前播放曲目实时控制，历史曲目请使用基础元数据本地纠偏">Apple Music：${t.is_apple_music_fav ? '已收藏' : '未收藏'}（仅本地纠偏）</span>
                    </div>
                    <div class="cell-actions" style="flex-wrap:wrap;">
                        <button class="btn btn-sm btn-primary" data-fav-sync="lastfm" data-fav-val="1">同步收藏 → Last.fm</button>
                        <button class="btn btn-sm" data-fav-sync="lastfm" data-fav-val="0">取消收藏 → Last.fm</button>
                        <button class="btn btn-sm btn-primary" data-fav-sync="listenbrainz" data-fav-val="1">同步收藏 → ListenBrainz</button>
                        <button class="btn btn-sm" data-fav-sync="listenbrainz" data-fav-val="0">取消收藏 → ListenBrainz</button>
                    </div>
                </div>
            </section>
            <div class="split-grid">
                <section class="panel">
                    <div class="panel-header"><h3 class="panel-title">播放流水 (${plays.total || 0})</h3><a class="btn btn-sm" href="#/play-records?resolved_track_id=${trackId}">全部 →</a></div>
                    <div class="table-wrap"><table class="data-table"><thead><tr><th>ID</th><th>时间</th><th>专辑</th><th>状态</th></tr></thead><tbody>
                        ${playRows.length === 0 ? '<tr><td colspan="4" class="empty-state">暂无流水</td></tr>' : playRows.map((r) => `<tr><td class="cell-mono"><a class="fk-link" href="#/play-records?id=${r.id}">#${r.id}</a></td><td class="cell-time">${fmtTime(r.play_time)}</td><td>${r.album_id > 0 ? `<a class="fk-link" href="#/albums/${r.album_id}">#${r.album_id}</a>` : '-'} ${esc(r.album)}</td><td>${r.scrobbled ? '<span class="chip ok">已上报</span>' : '<span class="chip warn">未上报</span>'}</td></tr>`).join('')}
                    </tbody></table></div>
                </section>
                <section class="panel">
                    <div class="panel-header"><h3 class="panel-title">关联收藏意图事件 (${favRows.length})</h3></div>
                    <div class="table-wrap"><table class="data-table"><thead><tr><th>ID</th><th>平台</th><th>意图</th><th>状态</th></tr></thead><tbody>
                        ${favRows.length === 0 ? '<tr><td colspan="4" class="empty-state">暂无事件</td></tr>' : favRows.map((r) => `<tr><td class="cell-mono"><a class="fk-link" href="#/favorite-events?id=${r.id}">#${r.id}</a></td><td>${esc(r.source)}</td><td>${r.provider_favorite ? '<span class="chip accent">收藏</span>' : '<span class="chip">取消</span>'}</td><td>${r.applied ? '<span class="chip ok">已应用</span>' : '<span class="chip warn">待应用</span>'}</td></tr>`).join('')}
                    </tbody></table></div>
                </section>
            </div>
        `;
        body.querySelectorAll('[data-fav-sync]').forEach((btn) => {
            btn.onclick = async () => {
                const provider = btn.dataset.favSync;
                const isFavorite = btn.dataset.favVal === '1';
                btn.disabled = true;
                try {
                    const res = await api.post(`/api/admin/tracks/${trackId}/favorite-sync`, {
                        providers: [provider],
                        is_favorite: isFavorite,
                    });
                    const item = (res.results || [])[0];
                    if (item?.status === 'synced') {
                        showToast(`${provider}: ${item.message}`, 'ok');
                    } else if (item?.status === 'queued_outbox') {
                        showToast(`${provider}: ${item.message}`, 'warn');
                    } else {
                        showToast(`${provider}: ${item?.message || '已处理'}`, 'warn');
                    }
                    if (res.track) state.track = res.track;
                    renderShell();
                    await renderActivityTab(root.querySelector('#tdTabBody'));
                } finally {
                    btn.disabled = false;
                }
            };
        });
    };

    ctx.setPageRefresh(loadTrack);
    await loadTrack();
}

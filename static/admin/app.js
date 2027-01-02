import {api} from './core/api.js';
import {matchRoute, navigate, parseHash} from './core/router.js';
import {createWSClient} from './core/ws.js';
import {esc, setMediaBaseURL} from './core/format.js';
import {evaluateHealth} from './core/health.js';
import {showToast} from './components/toast.js';

import {renderOverview} from './pages/overview.js';
import {renderHealth} from './pages/health.js';
import {renderAlbums} from './pages/albums.js';
import {renderAlbumDetail} from './pages/album_detail.js';
import {renderTracks} from './pages/tracks.js';
import {renderTrackDetail} from './pages/track_detail.js';
import {renderTrackAlbums} from './pages/track_albums.js';
import {renderGenres} from './pages/genres.js';
import {renderArtists} from './pages/artists.js';
import {renderArtistDetail} from './pages/artist_detail.js';
import {bindArtistLookupDelegate} from './core/artist_nav.js';
import {renderPlayRecords} from './pages/play_records.js';
import {renderFavoriteEvents} from './pages/favorite_events.js';
import {renderScrobbleOutbox} from './pages/scrobble_outbox.js';
import {renderChangeLogs} from './pages/change_logs.js';
import {renderPendingAlbums} from './pages/pending_albums.js';
import {renderPendingAlbumDetail} from './pages/pending_album_detail.js';
import {renderExternalMeta} from './pages/external_meta.js';
import {renderLyrics} from './pages/lyrics.js';
import {renderInsights} from './pages/insights.js';
import {renderInsightFeedbacks} from './pages/insight_feedbacks.js';
import {renderInsightJobs} from './pages/insight_jobs.js';
import {renderInsightJobDetail} from './pages/insight_job_detail.js';
import {renderLLMLogs} from './pages/llm_logs.js';
import {renderGovernance} from './pages/governance.js';

const ROUTES = {
    '/overview': { title: '运维总览', render: renderOverview },
    '/health': { title: '运行健康', render: renderHealth },
    '/albums': { title: '专辑 (album)', render: renderAlbums },
    '/albums/:id': { title: '专辑工作台', render: renderAlbumDetail },
    '/tracks': { title: '曲目 (track)', render: renderTracks },
    '/tracks/:id': { title: '曲目工作台', render: renderTrackDetail },
    '/track-albums': { title: '曲目专辑关联 (track_album)', render: renderTrackAlbums },
    '/genres': { title: '流派权威库 (genre)', render: renderGenres },
    '/artists': { title: '艺术家资料 (artist_profile)', render: renderArtists },
    '/artists/:id': { title: '艺术家工作台', render: renderArtistDetail },
    '/play-records': { title: '播放流水 (track_play_records)', render: renderPlayRecords },
    '/favorite-events': { title: '收藏意图事件 (track_favorite_event)', render: renderFavoriteEvents },
    '/scrobble-outbox': { title: '上报外发队列 (scrobble_outbox)', render: renderScrobbleOutbox },
    '/change-logs': { title: '增量变更日志 (library_change_log)', render: renderChangeLogs },
    '/pending-albums': { title: '待归因工单 (pending_album_work_item)', render: renderPendingAlbums },
    '/pending-albums/:id': { title: '待归因工单工作台', render: renderPendingAlbumDetail },
    '/external-meta': { title: '外部元数据 (MB / NeoDB)', render: renderExternalMeta },
    '/lyrics': { title: '曲目歌词 (track_lyrics)', render: renderLyrics },
    '/insights': { title: '音眸解析 (track/album_insight)', render: renderInsights },
    '/insight-feedbacks': { title: '音眸反馈收件箱', render: renderInsightFeedbacks },
    '/insight-jobs': { title: '音眸异步任务队列 (insight_job)', render: renderInsightJobs },
    '/insight-jobs/:id': { title: '音眸任务详情', render: renderInsightJobDetail },
    '/llm-logs': { title: 'LLM 调用日志 (llm_call_logs)', render: renderLLMLogs },
    '/governance': { title: '数据治理与只读快照', render: renderGovernance },
};

let currentNowPlaying = null;
let currentPageRefresh = null;

function fmtBadgeCount(n) {
    return Number(n || 0).toLocaleString();
}

function setBadge(id, count, tip = '', levelClass = undefined) {
    const el = document.getElementById(id);
    if (!el) return;
    if (levelClass !== undefined) {
        el.className = levelClass ? `nav-badge ${levelClass}` : 'nav-badge';
    }
    if (count > 0) {
        el.textContent = count > 999 ? '999+' : String(count);
        if (tip) {
            el.dataset.tip = tip;
            el.title = tip;
        } else {
            delete el.dataset.tip;
            el.removeAttribute('title');
        }
        el.hidden = false;
    } else {
        delete el.dataset.tip;
        el.removeAttribute('title');
        el.hidden = true;
    }
}

export async function refreshSidebarBadges() {
    try {
        const overview = await api.get('/api/admin/overview');
        if (overview.media_base_url) setMediaBaseURL(overview.media_base_url);
        const a = overview.alerts || {};
        const unlockedAlbums = a.unlocked_albums || 0;
        const orphanTracks = a.orphan_tracks || 0;
        const unmatchedGenres = a.unmatched_genres || 0;
        const artistProfiles = a.artist_profiles || 0;
        const unappliedPlayRecords = a.unapplied_play_records || 0;
        const pendingFav = a.pending_favorite_events || 0;
        const outboxUnfinished = a.outbox_unfinished || 0;
        const outboxPending = a.outbox_pending || 0;
        const outboxDead = a.outbox_dead || 0;
        const pendingWork = a.pending_work_items || 0;
        const lyricsMissingTrack = a.lyrics_missing_track_id || 0;
        const insightJobs = a.running_or_failed_jobs || 0;

        setBadge('badgeUnlockedAlbums', unlockedAlbums, `非锁定专辑数（未进入 sync_status=4 终态）：${fmtBadgeCount(unlockedAlbums)}`, '');
        setBadge('badgeOrphanTracks', orphanTracks, `孤儿曲目数（未关联任何专辑）：${fmtBadgeCount(orphanTracks)}`, 'warn');
        setBadge('badgeUnmatchedGenres', unmatchedGenres, `待人工干预的未归因流派数：${fmtBadgeCount(unmatchedGenres)}`, 'warn');
        setBadge('badgeArtistProfiles', artistProfiles, `已入库艺术家资料总数：${fmtBadgeCount(artistProfiles)}`, '');
        setBadge('badgeUnappliedPlayRecords', unappliedPlayRecords, `未入库播放流水数（library_applied = 0）：${fmtBadgeCount(unappliedPlayRecords)}`, 'warn');
        setBadge('badgePendingFav', pendingFav, `待应用收藏意图事件数（applied = 0）：${fmtBadgeCount(pendingFav)}`, 'warn');
        setBadge(
            'badgeOutboxUnfinished',
            outboxUnfinished,
            `未完成上报外发任务数：${fmtBadgeCount(outboxUnfinished)}（待补推 ${fmtBadgeCount(outboxPending)} / 死信 ${fmtBadgeCount(outboxDead)}）`,
            outboxDead > 0 ? 'danger' : 'warn',
        );
        setBadge('badgePendingWork', pendingWork, `维护中待归因专辑工单数：${fmtBadgeCount(pendingWork)}`, 'warn');
        setBadge('badgeLyricsMissingTrack', lyricsMissingTrack, `未关联 track_id 的曲目歌词数：${fmtBadgeCount(lyricsMissingTrack)}`, 'warn');
        setBadge('badgeInsightJobs', insightJobs, `运行中或失败的音眸任务数：${fmtBadgeCount(insightJobs)}`, '');
        return overview;
    } catch {
        return null;
    }
}

export async function refreshHealthIndicator() {
    const pill = document.getElementById('topbarHealthPill');
    if (!pill) return null;
    const textEl = pill.querySelector('.hp-text');
    let evalResult;
    try {
        const health = await api.get('/health');
        evalResult = evaluateHealth(health);
    } catch (err) {
        evalResult = evaluateHealth(null, err);
    }
    pill.className = `health-pill ${evalResult.level}`;
    if (textEl) textEl.textContent = evalResult.summary;
    pill.title = evalResult.issues.length
        ? evalResult.issues.map((i) => `[${i.level.toUpperCase()}] ${i.title}: ${i.detail}`).join('\n')
        : '所有已注册服务与上报端运行正常 (/health)';
    const badge = document.getElementById('badgeHealthIssues');
    if (badge) {
        badge.className = `nav-badge ${evalResult.level === 'error' ? 'danger' : 'warn'}`;
        if (evalResult.issues.length > 0) {
            const tip = `运行健康告警项数：${evalResult.issues.length}`;
            badge.textContent = String(evalResult.issues.length);
            badge.dataset.tip = tip;
            badge.title = tip;
            badge.hidden = false;
        } else {
            delete badge.dataset.tip;
            badge.removeAttribute('title');
            badge.hidden = true;
        }
    }
    return evalResult;
}

function setBreadcrumb(items = []) {
    const el = document.getElementById('topbarBreadcrumb');
    if (!el) return;
    if (!items.length) { el.textContent = ''; return; }
    el.innerHTML = `<span class="breadcrumb-path">${items.map((item, idx) => {
        const isLast = idx === items.length - 1;
        const label = esc(item.label || '');
        const part = (!isLast && item.href) ? `<a href="${esc(item.href)}">${label}</a>` : `<span>${label}</span>`;
        return idx === 0 ? part : `<span class="breadcrumb-sep">›</span>${part}`;
    }).join('')}</span>`;
}

function updateNowPlayingStrip(msg) {
    const dot = document.getElementById('npDot');
    const text = document.getElementById('npText');
    const actions = document.getElementById('npActions');
    if (!dot || !text || !actions) return;

    if (msg.type === 'now_playing' || msg.type === 'paused') {
        const track = msg.track || msg.data || msg;
        const title = track.title || track.track || '';
        const artist = track.artist || '';
        const album = track.album || '';
        const src = track.source || msg.source || '';
        if (!title && !artist) return;
        currentNowPlaying = { title, artist, album, source: src };
        dot.className = `np-dot ${msg.type === 'paused' ? 'paused' : 'playing'}`;
        text.textContent = `${src ? `[${src}] ` : ''}${artist} - ${title}${album ? ` · ${album}` : ''}`;
        actions.hidden = false;
    } else if (msg.type === 'stop') {
        currentNowPlaying = null;
        dot.className = 'np-dot';
        text.textContent = '空闲 / 等待播放器事件';
        actions.hidden = true;
    }
}

function renderCurrentRoute() {
    const { path, params } = parseHash();
    const { route, id, baseRoute } = matchRoute(path, ROUTES);
    const root = document.getElementById('pageRoot');

    setBreadcrumb([{ label: route.title }]);
    document.querySelectorAll('.nav-link').forEach((el) => {
        el.classList.toggle('active', el.dataset.route === baseRoute);
    });

    const ctx = {
        id,
        path,
        params,
        setBreadcrumb,
        refreshBadges: refreshSidebarBadges,
        refreshHealth: refreshHealthIndicator,
        setPageRefresh: (fn) => { currentPageRefresh = fn; },
    };
    currentPageRefresh = null;
    // 路由切换先清掉上一页遗留的置底分页标记：概览/健康/详情等不用分页组件的页面
    // 若残留 console-content-fill（overflow:hidden）会整页无法滚动。
    root.classList.remove('console-content-fill');
    root.querySelectorAll('.table-host-fill').forEach((el) => el.classList.remove('table-host-fill'));
    root.innerHTML = '<div class="loading-state">加载中...</div>';
    route.render(root, ctx);
}

function setupShellEvents() {
    const shell = document.getElementById('consoleShell');
    document.getElementById('sidebarToggleBtn')?.addEventListener('click', () => {
        shell?.classList.toggle('sidebar-collapsed');
    });

    const savedTheme = localStorage.getItem('sl_admin_theme') || 'dark';
    document.documentElement.setAttribute('data-theme', savedTheme);
    document.getElementById('themeToggleBtn')?.addEventListener('click', () => {
        const cur = document.documentElement.getAttribute('data-theme') || 'dark';
        const next = cur === 'dark' ? 'light' : 'dark';
        document.documentElement.setAttribute('data-theme', next);
        localStorage.setItem('sl_admin_theme', next);
    });

    document.getElementById('globalRefreshBtn')?.addEventListener('click', () => {
        refreshSidebarBadges();
        refreshHealthIndicator();
        if (currentPageRefresh) currentPageRefresh();
        else renderCurrentRoute();
    });

    document.getElementById('npFixTrackBtn')?.addEventListener('click', () => {
        if (currentNowPlaying?.title) navigate('/tracks', { keyword: currentNowPlaying.title });
    });
    document.getElementById('npFixPlayBtn')?.addEventListener('click', () => {
        if (currentNowPlaying?.title) navigate('/play-records', { keyword: currentNowPlaying.title });
    });
    document.getElementById('npFixLyricsBtn')?.addEventListener('click', () => {
        if (currentNowPlaying?.title) navigate('/lyrics', { keyword: currentNowPlaying.title });
    });

    const quickInput = document.getElementById('globalQuickJump');
    if (quickInput) {
        window.addEventListener('keydown', (e) => {
            if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
                e.preventDefault();
                quickInput.focus();
                quickInput.select();
            }
        });
        quickInput.addEventListener('keydown', (e) => {
            if (e.key !== 'Enter') return;
            const raw = quickInput.value.trim();
            const q = raw.toLowerCase();
            if (!q) return;

            // 1. 模块跳表：优先匹配路由路径或标题
            const hit = Object.entries(ROUTES).find(([p, r]) => !p.includes(':') && (p.includes(q) || r.title.toLowerCase().includes(q)));
            if (hit) {
                navigate(hit[0]);
                quickInput.value = '';
                quickInput.blur();
                return;
            }

            const { path } = parseHash();
            const { baseRoute } = matchRoute(path, ROUTES);
            const isNumeric = /^\d+$/.test(raw);
            const isUUID = /^[0-9a-f-]{8,}$/i.test(raw) && raw.includes('-');

            // 2. 详情直达
            const detailCapable = new Set(['/albums', '/tracks', '/pending-albums']);
            if (isNumeric && detailCapable.has(baseRoute)) {
                navigate(`${baseRoute}/${raw}`);
                quickInput.value = '';
                quickInput.blur();
                return;
            }
            if (isUUID && baseRoute === '/insight-jobs') {
                navigate(`/insight-jobs/${raw}`);
                quickInput.value = '';
                quickInput.blur();
                return;
            }
            if (isNumeric && baseRoute === '/play-records') {
                navigate('/play-records', { id: raw });
                quickInput.value = '';
                quickInput.blur();
                return;
            }

            // 3. 当前页精准筛选（纯数字在后端 DAO 已支持命中主键/外键 ID）
            if (isNumeric && baseRoute === '/change-logs') {
                navigate('/change-logs', { entity_id: raw });
                quickInput.blur();
                return;
            }
            const searchableRoutes = new Set([
                '/albums', '/tracks', '/track-albums', '/genres', '/artists',
                '/play-records', '/favorite-events', '/pending-albums',
                '/external-meta', '/lyrics', '/insights', '/insight-feedbacks',
                '/insight-jobs', '/llm-logs',
            ]);
            if (searchableRoutes.has(baseRoute)) {
                navigate(baseRoute, { keyword: raw });
                quickInput.blur();
                return;
            }

            // 4. 无搜索栏页面友好提示，避免乱跳
            showToast('未匹配到模块名，可输入如：专辑 / 曲目 / 关联 / 流水 / 歌词 / 外发', 'warn');
        });
    }

    setupSidebarBadgeTooltips();
    setupGlobalEnterSearch();
    window.addEventListener('hashchange', renderCurrentRoute);
}

// 全站 .filter-bar 输入框统一支持回车触发查询（忽略中文输入法选词阶段）。
function setupGlobalEnterSearch() {
    const pageRoot = document.getElementById('pageRoot');
    if (!pageRoot) return;
    pageRoot.addEventListener('keydown', (e) => {
        if (e.key !== 'Enter' || e.isComposing || e.defaultPrevented) return;
        const input = e.target;
        if (!(input instanceof HTMLInputElement)) return;
        if (input.type === 'checkbox' || input.type === 'radio' || input.type === 'file') return;

        const bar = input.closest('.filter-bar');
        if (!bar) return;
        const buttons = Array.from(bar.querySelectorAll('button:not(:disabled)'));
        const submitBtn = buttons.find((b) => b.classList.contains('btn-primary'))
            || buttons.find((b) => /查询|搜索/.test(b.textContent || ''))
            || buttons[0];
        if (!submitBtn) return;
        e.preventDefault();
        submitBtn.click();
    });
}

function setupSidebarBadgeTooltips() {
    const nav = document.getElementById('sidebarNav');
    if (!nav) return;

    let tipEl = document.getElementById('sidebarBadgeTooltip');
    if (!tipEl) {
        tipEl = document.createElement('div');
        tipEl.id = 'sidebarBadgeTooltip';
        tipEl.className = 'sidebar-tooltip';
        tipEl.hidden = true;
        document.body.appendChild(tipEl);
    }

    let activeBadge = null;
    let savedTitle = '';

    const hideTip = () => {
        tipEl.hidden = true;
        if (activeBadge) {
            if (savedTitle) activeBadge.title = savedTitle;
            activeBadge = null;
            savedTitle = '';
        }
    };

    nav.addEventListener('mouseover', (e) => {
        const badge = e.target.closest('.nav-badge[data-tip]');
        if (!badge || badge.hidden || !badge.dataset.tip) return;
        if (activeBadge === badge) return;
        hideTip();
        activeBadge = badge;
        savedTitle = badge.title || '';
        // 暂存并清空原生 title，避免浏览器默认 tooltip 与自定义提示重叠。
        badge.removeAttribute('title');
        tipEl.textContent = badge.dataset.tip;
        tipEl.hidden = false;

        const rect = badge.getBoundingClientRect();
        const top = rect.top + rect.height / 2;
        const left = rect.right + 10;
        tipEl.style.left = `${left}px`;
        tipEl.style.top = `${top}px`;
    });

    nav.addEventListener('mouseout', (e) => {
        if (!activeBadge) return;
        const related = e.relatedTarget;
        if (related && activeBadge.contains(related)) return;
        if (e.target.closest('.nav-badge[data-tip]') === activeBadge) {
            hideTip();
        }
    });

    nav.addEventListener('scroll', hideTip, { passive: true });
}

setupShellEvents();
bindArtistLookupDelegate();
refreshSidebarBadges();
refreshHealthIndicator();
renderCurrentRoute();
setInterval(refreshHealthIndicator, 60000);

createWSClient((msg) => {
    if (msg.type === 'now_playing' || msg.type === 'paused' || msg.type === 'stop') {
        updateNowPlayingStrip(msg);
    } else if (msg.type === 'insight_job_updated') {
        window.dispatchEvent(new CustomEvent('sl:insight-job-updated', { detail: msg }));
    } else if (msg.type === 'recent_plays_updated') {
        window.dispatchEvent(new CustomEvent('sl:recent-plays-updated', {detail: msg}));
    }
});

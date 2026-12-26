import { api } from '../core/api.js';
import { esc, fmtNum, tierLabel } from '../core/format.js';
import { evaluateHealth } from '../core/health.js';
import { showToast } from '../components/toast.js';
import { withButtonBusy } from '../core/ui.js';

const DOMAIN_TITLES = {
    catalog: '曲库主数据 (Catalog)',
    playback: '流水与同步 (Playback & Sync)',
    metadata: '归因与外部库 (Metadata)',
    content: '歌词与音眸 (Content & AI)',
    stats: '只读派生快照 (Read-Only Stats)',
};

export async function renderOverview(root, ctx) {
    const fetchHealthReport = async () => {
        try {
            const health = await api.get('/health');
            return evaluateHealth(health);
        } catch (err) {
            return evaluateHealth(null, err);
        }
    };

    const load = async () => {
        const [overview, healthReport] = await Promise.all([
            api.get('/api/admin/overview'),
            fetchHealthReport(),
        ]);
        const a = overview.alerts || {};
        const tables = overview.tables || [];

        const grouped = {};
        tables.forEach((t) => {
            if (!grouped[t.domain]) grouped[t.domain] = [];
            grouped[t.domain].push(t);
        });

        const alertCards = [
            { label: '未归因播放流水', val: a.unattributed_play_records, href: '#/play-records?unattributed=1', cls: a.unattributed_play_records > 0 ? 'warn' : 'ok' },
            { label: '未上报 Scrobble', val: a.unscrobbled_play_records, href: '#/play-records?scrobbled=0', cls: a.unscrobbled_play_records > 0 ? 'warn' : 'ok' },
            { label: '未应用收藏事件', val: a.pending_favorite_events, href: '#/favorite-events?applied=0', cls: a.pending_favorite_events > 0 ? 'warn' : 'ok' },
            { label: '外发死信队列', val: a.outbox_dead, href: '#/scrobble-outbox?status=dead', cls: a.outbox_dead > 0 ? 'danger' : 'ok' },
            { label: '待归因工单', val: a.pending_work_items, href: '#/pending-albums', cls: a.pending_work_items > 0 ? 'warn' : 'ok' },
            { label: '孤儿曲目 (无专辑)', val: a.orphan_tracks, href: '#/tracks?orphan=1', cls: a.orphan_tracks > 0 ? 'warn' : 'ok' },
            { label: '缺封面专辑', val: a.albums_missing_cover, href: '#/albums?missing_cover=1', cls: a.albums_missing_cover > 0 ? 'warn' : 'ok' },
            { label: '活跃/失败音眸任务', val: a.running_or_failed_jobs, href: '#/insight-jobs', cls: a.running_or_failed_jobs > 0 ? 'warn' : 'ok' },
            { label: '未挂接 ID 歌词', val: a.lyrics_missing_track_id, href: '#/lyrics?missing_track_id=1', cls: a.lyrics_missing_track_id > 0 ? 'warn' : 'ok' },
            { label: '全库总行数 (28表)', val: overview.total_rows, href: '#/governance', cls: '' },
        ];

        const groupsHTML = Object.entries(DOMAIN_TITLES).map(([domain, title]) => {
            const items = grouped[domain] || [];
            if (!items.length) return '';
            const cards = items.map((t) => {
                const tl = tierLabel(t.safety_tier);
                return `
                    <a class="table-mini-card" href="${esc(t.route)}">
                        <div class="table-mini-meta">
                            <span class="table-mini-title">${esc(t.display_name)}</span>
                            <span class="table-mini-name">${esc(t.table_name)} · <span class="chip ${tl.cls}" style="padding:0 5px;font-size:10px;">${esc(tl.text)}</span></span>
                        </div>
                        <span class="table-mini-count">${t.row_count < 0 ? 'N/A' : fmtNum(t.row_count)}</span>
                    </a>
                `;
            }).join('');
            return `
                <section class="panel">
                    <div class="panel-header"><h3 class="panel-title">${esc(title)}</h3><span class="chip">${items.length} 张表</span></div>
                    <div class="table-grid-cards">${cards}</div>
                </section>
            `;
        }).join('');

        const demoSeedBannerHTML = overview.demo_seed?.active
            ? `<div style="margin-bottom:14px;padding:12px 16px;border-radius:10px;border:1px solid rgba(229,169,60,0.42);background:rgba(229,169,60,0.09);display:flex;align-items:center;justify-content:space-between;gap:12px;font-size:13px;line-height:1.6;">
                <span><strong style="color:#f0bc5e;">♪ ${esc(overview.demo_seed.source || 'Developer Top 10')}</strong> · ${esc(overview.demo_seed.message || '当前包含开发者精选演示数据，希望你会喜欢。')}</span>
                <span class="chip" style="flex-shrink:0;">${fmtNum(overview.demo_seed.albums || 0)} 张唱片 · ${fmtNum(overview.demo_seed.play_records || 0)} 条流水</span>
            </div>`
            : '';

        // 数据库总览保持纯净：运行态异常仅以极简 1 行警示条呈现，详情下沉至独立 #/health 页面
        const healthStripHTML = healthReport.level !== 'ok'
            ? `<a class="health-alert-strip ${esc(healthReport.level)}" href="#/health">
                <span class="has-dot"></span>
                <span class="has-text"><strong>${esc(healthReport.summary)}</strong>${healthReport.issues[0]?.detail ? ` · ${esc(healthReport.issues[0].detail)}` : ''}</span>
                <span class="has-action">前往运行健康 →</span>
            </a>`
            : '';

        root.innerHTML = `
            <div class="page-header">
                <div>
                    <h1 class="page-title">运维总览</h1>
                    <p class="page-subtitle">覆盖全部 ${overview.total_tables} 张 MySQL 业务表 · 最新增量同步版本 <span class="code-inline">#${overview.latest_change_version}</span></p>
                </div>
                <div class="page-actions">
                    <button class="btn" id="btnRunHealthCheck">运行一致性体检</button>
                    <button class="btn btn-primary" id="btnQuickReconcile">一键全量对账</button>
                </div>
            </div>

            ${demoSeedBannerHTML}
            ${healthStripHTML}

            <div class="kpi-grid">
                ${alertCards.map((c) => `
                    <a class="kpi-card ${c.cls}" href="${c.href}">
                        <span class="kpi-label">${esc(c.label)}</span>
                        <span class="kpi-value">${fmtNum(c.val || 0)}</span>
                    </a>
                `).join('')}
            </div>

            <div id="healthCheckOutput"></div>
            ${groupsHTML}
        `;

        root.querySelector('#btnRunHealthCheck')?.addEventListener('click', async (e) => {
            const btn = e.currentTarget;
            btn.disabled = true;
            try {
                const report = await api.get('/api/admin/health-check');
                const out = root.querySelector('#healthCheckOutput');
                const rows = (report.items || []).map((i) => `
                    <tr>
                        <td><span class="chip ${i.severity === 'ok' ? 'ok' : i.severity === 'error' ? 'danger' : 'warn'}">${esc(i.severity)}</span></td>
                        <td><strong>${esc(i.title)}</strong><div class="form-hint">${esc(i.description)}</div></td>
                        <td class="cell-mono">${fmtNum(i.count)}</td>
                        <td><a href="${esc(i.action_route)}">前往处理 →</a></td>
                    </tr>
                `).join('');
                out.innerHTML = `
                    <section class="panel">
                        <div class="panel-header"><h3 class="panel-title">全库一致性体检报告</h3></div>
                        <div class="table-wrap"><table class="data-table"><thead><tr><th>级别</th><th>检查项</th><th>异常数</th><th>快捷入口</th></tr></thead><tbody>${rows}</tbody></table></div>
                    </section>
                `;
                showToast('体检完成', 'ok');
            } finally { btn.disabled = false; }
        });

        root.querySelector('#btnQuickReconcile')?.addEventListener('click', async (e) => {
            await withButtonBusy(e.currentTarget, '对账中...', async () => {
                await api.post('/api/admin/stats/reconcile');
                showToast('播放统计与一致性全量对账完成', 'ok');
                load();
            });
        });
    };

    ctx.setPageRefresh(load);
    await load();
}

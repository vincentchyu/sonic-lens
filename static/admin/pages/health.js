import { api } from '../core/api.js';
import { esc, fmtNum, fmtTime } from '../core/format.js';
import { evaluateHealth } from '../core/health.js';
import { openJSONDrawer } from '../components/edit_drawer.js';
import { showToast } from '../components/toast.js';
import { withButtonBusy } from '../core/ui.js';

function healthBadgeClass(level) {
    if (level === 'error') return 'danger';
    if (level === 'warn') return 'warn';
    return 'ok';
}

export async function renderHealth(root, ctx) {
    const load = async () => {
        let report;
        try {
            const raw = await api.get('/health');
            report = evaluateHealth(raw);
        } catch (err) {
            report = evaluateHealth(null, err);
        }

        const errorCount = report.issues.filter((i) => i.level === 'error').length;
        const warnCount = report.issues.filter((i) => i.level === 'warn').length;
        const overallText = report.level === 'error'
            ? `异常 ${errorCount}${warnCount ? ` · 告警 ${warnCount}` : ''}`
            : report.level === 'warn'
                ? `告警 ${warnCount}`
                : '全部正常';

        const providerCardsHTML = report.providers.length
            ? report.providers.map((p) => {
                const caps = [
                    p.nowPlayingEnabled ? 'NowPlaying' : '',
                    p.scrobbleEnabled ? 'Scrobble' : '',
                    p.favoriteEnabled ? (p.favoriteAvailable ? 'Favorite' : 'Favorite(不可用)') : '',
                ].filter(Boolean);
                const statusCls = healthBadgeClass(p.level);
                return `
                    <article class="health-card health-provider-card ${esc(p.level)}">
                        <div class="health-card-head">
                            <div class="health-card-title-group">
                                <strong>${esc(p.name)}</strong>
                                <span class="chip ${p.circuitState === 'open' ? 'danger' : p.circuitState === 'half_open' ? 'warn' : ''}">熔断: ${esc(p.circuitText)}</span>
                            </div>
                            <span class="chip ${statusCls}">${esc(p.statusText)}</span>
                        </div>
                        <div class="health-card-caps">
                            ${caps.length ? caps.map((c) => `<span class="chip info">${esc(c)}</span>`).join('') : '<span class="chip">无启用的路由能力</span>'}
                        </div>
                        ${p.reason
                            ? `<div class="health-card-reason" title="${esc(p.reason)}">${esc(p.reason)}</div>`
                            : `<div class="health-card-reason muted">运行正常，无近期报错或鉴权异常</div>`}
                        <div class="health-card-footer">
                            <div class="health-card-stats">
                                <span>成功 <strong>${fmtNum(p.totalSuccesses)}</strong></span>
                                <span>失败 <strong>${fmtNum(p.totalFailures)}</strong></span>
                                <span>降级 <strong>${fmtNum(p.totalDegraded)}</strong></span>
                            </div>
                            <div class="health-card-links" style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;">
                                <a class="fk-link" href="#/scrobble-outbox?provider=${encodeURIComponent(p.key)}">Outbox: 待推 ${fmtNum(p.outboxPending)} / 死信 ${fmtNum(p.outboxDead)}</a>
                                <button class="btn btn-sm" data-provider-probe="${esc(p.key)}" title="立即重新校验该端鉴权/连通性；通过后会自动复位熔断器">重检鉴权</button>
                                <button class="btn btn-sm ${p.circuitState !== 'closed' || p.consecutiveFailures > 0 ? 'btn-primary' : ''}" data-provider-reset="${esc(p.key)}" title="将熔断器复位为正常状态并清零连续失败计数">重置熔断</button>
                            </div>
                        </div>
                        ${(p.lastSuccessAt || p.lastErrorAt)
                            ? `<div class="form-hint">${p.lastSuccessAt ? `最近成功 ${esc(fmtTime(p.lastSuccessAt))}` : ''}${p.lastSuccessAt && p.lastErrorAt ? ' · ' : ''}${p.lastErrorAt ? `最近异常 ${esc(fmtTime(p.lastErrorAt))}` : ''}</div>`
                            : ''}
                    </article>
                `;
            }).join('')
            : '<div class="health-empty">未检测到已注册的外部上报平台（Last.fm / ListenBrainz）。</div>';

        const playerCardsHTML = report.players.length
            ? report.players.map((pl) => `
                <article class="health-card health-player-card ${esc(pl.level)}">
                    <div class="health-card-head">
                        <strong>${esc(pl.source)}</strong>
                        <span class="chip ${healthBadgeClass(pl.level)}">${pl.level === 'ok' ? (pl.activePlaying ? '播放中' : '就绪') : '需关注'}</span>
                    </div>
                    <div class="health-card-caps">
                        ${pl.collectorMode ? `<span class="chip ${pl.collectorMode === 'fallback' ? 'warn' : 'ok'}">采集: ${esc(pl.collectorMode)}</span>` : '<span class="chip">采集: 轮询</span>'}
                        <span class="chip">通道: ${pl.channelCount}</span>
                    </div>
                    ${pl.channelIssues.length
                        ? `<div class="health-card-reason compact">${pl.channelIssues.map((x) => esc(x)).join('<br/>')}</div>`
                        : ''}
                </article>
            `).join('')
            : '<div class="health-empty">当前无运行中的播放器采集器。</div>';

        root.innerHTML = `
            <div class="page-header">
                <div>
                    <div style="display:flex;align-items:center;gap:10px;">
                        <h1 class="page-title">运行健康</h1>
                        <span class="chip ${healthBadgeClass(report.level)}">${esc(overallText)}</span>
                    </div>
                    <p class="page-subtitle">实时监控外部上报平台（Last.fm / ListenBrainz）、播放器采集器与 Outbox 外发状态（来源：<code>GET /health</code>）</p>
                </div>
                <div class="page-actions">
                    <button class="btn" id="btnDrainOutbox" title="立即触发一轮 Outbox 批量补推排空，不必等待 60 秒后台周期">排空 Outbox</button>
                    <button class="btn" id="btnViewHealthJSON">查看原始 JSON</button>
                    <button class="btn btn-primary" id="btnRefreshHealth">刷新状态</button>
                </div>
            </div>

            <section class="panel">
                <div class="panel-header">
                    <h3 class="panel-title">外部上报平台</h3>
                    <span class="chip">${report.providers.length} 个端点</span>
                </div>
                <div class="health-provider-grid">${providerCardsHTML}</div>
            </section>

            <section class="panel">
                <div class="panel-header">
                    <h3 class="panel-title">播放器采集器</h3>
                    <span class="chip">${report.players.length} 个采集源</span>
                </div>
                <div class="health-player-grid">${playerCardsHTML}</div>
            </section>

            <section class="panel">
                <div class="panel-header">
                    <h3 class="panel-title">异常处置入口</h3>
                    <a class="fk-link" href="#/scrobble-outbox">前往上报外发队列 →</a>
                </div>
                <div class="health-guidance">
                    <div class="health-guidance-item">
                        <strong>鉴权超时 / 熔断恢复</strong>
                        <span>点击对应平台卡片的「重检鉴权」即可重新校验 Token 或会话状态（通过后自动复位熔断器）；若网络已恢复仅被熔断短路，可直接点「重置熔断」。</span>
                    </div>
                    <div class="health-guidance-item">
                        <strong>积压补推与死信处理</strong>
                        <span>服务恢复后点击右上角「排空 Outbox」立即执行一轮批量补推；死信任务可前往 <a href="#/scrobble-outbox?status=dead">上报外发队列</a> 批量重试或人工完结。</span>
                    </div>
                </div>
            </section>
        `;

        root.querySelector('#btnViewHealthJSON')?.addEventListener('click', () => {
            openJSONDrawer({
                title: '服务运行健康原始快照 (/health)',
                data: report.raw || { error: '无法获取 /health 数据' },
            });
        });

        root.querySelector('#btnRefreshHealth')?.addEventListener('click', async (e) => {
            await withButtonBusy(e.currentTarget, '刷新中...', async () => {
                await load();
                await ctx.refreshHealth?.();
                showToast('运行健康状态已刷新', 'ok');
            });
        });

        root.querySelector('#btnDrainOutbox')?.addEventListener('click', async (e) => {
            await withButtonBusy(e.currentTarget, '排空中...', async () => {
                const res = await api.post('/api/admin/scrobble-outbox/drain');
                await load();
                await ctx.refreshHealth?.();
                showToast(`已触发 Outbox 补推排空，处理 ${res.processed ?? 0} 条`, 'ok');
            });
        });

        root.querySelectorAll('[data-provider-probe]').forEach((btn) => {
            btn.addEventListener('click', async (e) => {
                const targetBtn = e.currentTarget;
                const provider = targetBtn.dataset.providerProbe;
                await withButtonBusy(targetBtn, '检测中...', async () => {
                    const res = await api.post(`/api/admin/health/providers/${encodeURIComponent(provider)}/probe`);
                    const ok = Boolean(res?.provider?.auth_ok);
                    const msg = res?.provider?.auth_message || '';
                    await load();
                    await ctx.refreshHealth?.();
                    showToast(
                        ok ? `${provider} 鉴权校验通过${msg ? `（${msg}）` : ''}` : `${provider} 鉴权校验失败：${msg || '请检查配置与网络'}`,
                        ok ? 'ok' : 'warn'
                    );
                });
            });
        });

        root.querySelectorAll('[data-provider-reset]').forEach((btn) => {
            btn.addEventListener('click', async (e) => {
                const targetBtn = e.currentTarget;
                const provider = targetBtn.dataset.providerReset;
                await withButtonBusy(targetBtn, '重置中...', async () => {
                    await api.post(`/api/admin/health/providers/${encodeURIComponent(provider)}/reset-circuit`);
                    await load();
                    await ctx.refreshHealth?.();
                    showToast(`${provider} 熔断器已重置为正常状态`, 'ok');
                });
            });
        });
    };

    ctx.setPageRefresh(load);
    await load();
}

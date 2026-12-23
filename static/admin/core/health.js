const PROVIDER_DISPLAY_NAMES = {
    lastfm: 'Last.fm',
    listenbrainz: 'ListenBrainz',
};

function providerDisplayName(key) {
    const k = String(key || '').trim().toLowerCase();
    return PROVIDER_DISPLAY_NAMES[k] || key || '未知端';
}

function elevateLevel(current, next) {
    const rank = { ok: 0, warn: 1, error: 2 };
    return (rank[next] ?? 0) > (rank[current] ?? 0) ? next : current;
}

function formatCircuitText(state) {
    const s = String(state || 'closed').toLowerCase();
    if (s === 'open') return '已熔断';
    if (s === 'half_open') return '半开探测';
    return '正常';
}

/**
 * 评估 /health 接口返回的整体健康状态，供顶栏警示胶囊与运维总览健康面板复用。
 * @param {object|null} health - GET /health 的 JSON 响应
 * @param {Error|string|null} fetchError - 请求失败时的错误信息
 */
export function evaluateHealth(health, fetchError = null) {
    const issues = [];
    const providers = [];
    const players = [];
    let level = 'ok';

    if (fetchError || !health || typeof health !== 'object') {
        const detail = fetchError
            ? (typeof fetchError === 'string' ? fetchError : fetchError.message || '网络或服务异常')
            : '健康检查返回为空';
        return {
            level: 'error',
            summary: '健康检查不可达',
            issues: [{
                level: 'error',
                target: 'health',
                title: '健康检查接口不可达',
                detail,
                route: '#/overview',
            }],
            providers,
            players,
            outbox: {},
            raw: health || null,
        };
    }

    const outboxMap = health.scrobble_outbox && typeof health.scrobble_outbox === 'object'
        ? health.scrobble_outbox
        : {};

    // 1. 外部上报平台（Last.fm / ListenBrainz 等）
    const providerMap = health.scrobble_providers && typeof health.scrobble_providers === 'object'
        ? health.scrobble_providers
        : {};
    const providerEntries = Object.entries(providerMap);

    if (providerEntries.length === 0) {
        level = elevateLevel(level, 'warn');
        issues.push({
            level: 'warn',
            target: 'providers',
            title: '未注册外部上报平台',
            detail: 'scrobble_providers 为空，Last.fm / ListenBrainz 均未启用或未注册',
            route: '#/scrobble-outbox',
        });
    } else {
        for (const [key, p] of providerEntries) {
            const info = p || {};
            const name = providerDisplayName(info.name || key);
            const outboxStat = outboxMap[key] || outboxMap[info.name] || { pending: 0, dead: 0 };
            let pLevel = 'ok';
            let statusText = '正常';
            let reason = '';

            if (!info.registered) {
                pLevel = 'error';
                statusText = '未启动 / 未注册';
                reason = info.auth_message || info.last_error || '配置或初始化未成功，该端尚未注册进调度中枢';
                issues.push({
                    level: 'error',
                    target: key,
                    title: `${name} 未启动`,
                    detail: reason,
                    route: '#/scrobble-outbox',
                });
            } else if (info.auth_checked && !info.auth_ok) {
                pLevel = 'error';
                statusText = '鉴权失败';
                reason = info.auth_message || info.last_error || '凭据无效或登录校验未通过';
                issues.push({
                    level: 'error',
                    target: key,
                    title: `${name} 鉴权失败`,
                    detail: reason,
                    route: '#/scrobble-outbox',
                });
            } else if (info.circuit_state === 'open') {
                pLevel = 'error';
                statusText = '已熔断';
                reason = info.last_error || (info.circuit_open_until ? `熔断至 ${info.circuit_open_until}` : '连续失败触发熔断保护');
                issues.push({
                    level: 'error',
                    target: key,
                    title: `${name} 已熔断`,
                    detail: reason,
                    route: '#/scrobble-outbox',
                });
            } else if (info.circuit_state === 'half_open') {
                pLevel = 'warn';
                statusText = '半开探测';
                reason = info.last_error || '正在尝试恢复通信';
                issues.push({
                    level: 'warn',
                    target: key,
                    title: `${name} 半开探测`,
                    detail: reason,
                    route: '#/scrobble-outbox',
                });
            } else if ((info.consecutive_failures || 0) > 0 || (info.last_error && String(info.last_error).trim())) {
                pLevel = 'warn';
                statusText = '存在异常';
                reason = info.last_error || `连续失败 ${info.consecutive_failures} 次`;
                issues.push({
                    level: 'warn',
                    target: key,
                    title: `${name} 调用告警`,
                    detail: reason,
                    route: '#/scrobble-outbox',
                });
            }

            if ((outboxStat.dead || 0) > 0) {
                pLevel = elevateLevel(pLevel, 'error');
                issues.push({
                    level: 'error',
                    target: `${key}-outbox-dead`,
                    title: `${name} 外发死信 ${outboxStat.dead} 条`,
                    detail: '存在超过重试上限的待人工处理任务',
                    route: '#/scrobble-outbox?status=dead',
                });
            } else if ((outboxStat.pending || 0) > 0) {
                pLevel = elevateLevel(pLevel, 'warn');
                issues.push({
                    level: 'warn',
                    target: `${key}-outbox-pending`,
                    title: `${name} 待补推 ${outboxStat.pending} 条`,
                    detail: 'Outbox 队列尚有未完成的外发任务',
                    route: '#/scrobble-outbox?status=pending',
                });
            }

            level = elevateLevel(level, pLevel);
            providers.push({
                key,
                name,
                level: pLevel,
                statusText,
                reason,
                registered: Boolean(info.registered),
                favoriteAvailable: Boolean(info.favorite_available),
                nowPlayingEnabled: Boolean(info.now_playing_enabled),
                scrobbleEnabled: Boolean(info.scrobble_enabled),
                favoriteEnabled: Boolean(info.favorite_enabled),
                authChecked: Boolean(info.auth_checked),
                authOK: Boolean(info.auth_ok),
                authMessage: info.auth_message || '',
                circuitState: info.circuit_state || 'closed',
                circuitText: formatCircuitText(info.circuit_state),
                circuitOpenUntil: info.circuit_open_until || '',
                totalSuccesses: Number(info.total_successes || 0),
                totalFailures: Number(info.total_failures || 0),
                totalDegraded: Number(info.total_degraded || 0),
                consecutiveFailures: Number(info.consecutive_failures || 0),
                lastSuccessAt: info.last_success_at || '',
                lastError: info.last_error || '',
                lastErrorAt: info.last_error_at || '',
                outboxPending: Number(outboxStat.pending || 0),
                outboxDead: Number(outboxStat.dead || 0),
            });
        }
    }

    // 2. 补充检查未匹配到 provider 卡片的 Outbox 异常
    for (const [key, stat] of Object.entries(outboxMap)) {
        if (providerMap[key]) continue;
        const dead = Number(stat?.dead || 0);
        const pending = Number(stat?.pending || 0);
        const name = providerDisplayName(key);
        if (dead > 0) {
            level = elevateLevel(level, 'error');
            issues.push({
                level: 'error',
                target: `${key}-outbox-dead`,
                title: `${name} 外发死信 ${dead} 条`,
                detail: '存在超过重试上限的待人工处理任务',
                route: '#/scrobble-outbox?status=dead',
            });
        } else if (pending > 0) {
            level = elevateLevel(level, 'warn');
            issues.push({
                level: 'warn',
                target: `${key}-outbox-pending`,
                title: `${name} 待补推 ${pending} 条`,
                detail: 'Outbox 队列尚有未完成的外发任务',
                route: '#/scrobble-outbox?status=pending',
            });
        }
    }

    // 3. 播放器采集器与异步通道（scrobbler_async）
    const asyncMap = health.scrobbler_async && typeof health.scrobbler_async === 'object'
        ? health.scrobbler_async
        : {};
    for (const [source, snap] of Object.entries(asyncMap)) {
        const info = snap || {};
        const collectorMode = info.collector?.mode || '';
        const collectorErr = info.collector?.last_error || '';
        const channels = info.channels && typeof info.channels === 'object' ? info.channels : {};
        const channelIssues = [];
        let plLevel = 'ok';

        if (collectorMode === 'fallback') {
            plLevel = elevateLevel(plLevel, 'warn');
            const detail = collectorErr || '常驻 Helper 未就绪，当前处于降级轮询模式';
            channelIssues.push(`采集降级：${detail}`);
            issues.push({
                level: 'warn',
                target: `player-${source}`,
                title: `${source} 采集器降级`,
                detail,
                route: '#/overview',
            });
        }

        for (const [chName, ch] of Object.entries(channels)) {
            const c = ch || {};
            if ((c.consecutive_failures || 0) > 0 || (c.last_error && String(c.last_error).trim())) {
                plLevel = elevateLevel(plLevel, 'warn');
                const detail = c.last_error || `连续失败 ${c.consecutive_failures} 次`;
                channelIssues.push(`${chName}: ${detail}`);
                issues.push({
                    level: 'warn',
                    target: `player-${source}-${chName}`,
                    title: `${source} 通道 ${chName} 异常`,
                    detail,
                    route: '#/overview',
                });
            }
        }

        level = elevateLevel(level, plLevel);
        players.push({
            source: info.source || source,
            level: plLevel,
            activePlaying: Boolean(info.active_playing),
            collectorMode,
            collectorHealthy: info.collector?.healthy,
            collectorError: collectorErr,
            channelIssues,
            channelCount: Object.keys(channels).length,
        });
    }

    // 4. 汇总短文案（供顶栏胶囊展示）
    let summary = '运行正常';
    if (issues.length === 1) {
        summary = issues[0].title;
    } else if (issues.length > 1) {
        const firstErr = issues.find((i) => i.level === 'error');
        summary = firstErr ? `${firstErr.title} (+${issues.length - 1})` : `健康告警 (${issues.length})`;
    }

    return {
        level,
        summary,
        issues,
        providers,
        players,
        outbox: outboxMap,
        raw: health,
    };
}

export function esc(val) {
    if (val === undefined || val === null) return '';
    return String(val)
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;')
        .replace(/'/g, '&#39;');
}

export function fmtTime(val) {
    if (!val) return '-';
    const d = new Date(val);
    if (Number.isNaN(d.getTime())) return esc(val);
    const pad = (n) => String(n).padStart(2, '0');
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function fmtDuration(sec) {
    const n = Number(sec || 0);
    if (!n || n < 0) return '-';
    const m = Math.floor(n / 60);
    const s = Math.floor(n % 60);
    return `${m}:${String(s).padStart(2, '0')}`;
}

export function fmtNum(val) {
    const n = Number(val);
    if (!Number.isFinite(n)) return '0';
    return n.toLocaleString('zh-CN');
}

export function prettyJSON(raw) {
    if (!raw) return '';
    if (typeof raw === 'object') return JSON.stringify(raw, null, 2);
    try {
        return JSON.stringify(JSON.parse(raw), null, 2);
    } catch {
        return String(raw);
    }
}

let mediaBaseURL = '';

export function setMediaBaseURL(base) {
    mediaBaseURL = String(base || '').replace(/\/+$/, '');
}

export function mediaURL(raw) {
    const val = String(raw || '').trim();
    if (!val) return '';
    if (/^(data:|blob:)/i.test(val) || val.startsWith('/static/')) return val;
    if (/^https?:\/\//i.test(val)) {
        return normalizeLegacyMediaURL(val);
    }
    if (!mediaBaseURL) return val;
    return val.startsWith('/') ? `${mediaBaseURL}${val}` : `${mediaBaseURL}/${val}`;
}

function normalizeLegacyMediaURL(raw) {
    try {
        const url = new URL(raw, window.location.href);
        // 非回环绝对 URL（正式 CDN、局域网对象存储或 Last.fm 外链）一律原样保留，
        // 严禁剥离 mediaBaseURL origin，否则会把对象存储请求打到后台自身导致 404 裂图。
        if (!isLoopbackHost(url.hostname)) return raw;
        // 本机直接访问时保留回环绝对 URL（包括端口，如 :9000）。
        if (isLoopbackHost(window.location.hostname)) return raw;
        // 从局域网/远程域名访问后台时，历史固化的 127.0.0.1 会指向访问者本机：
        // 若配置了非回环 mediaBaseURL，替换为 mediaBaseURL + 路径；否则退回同源相对路径由反代承载。
        const path = url.pathname + url.search + url.hash;
        if (mediaBaseURL) {
            const mediaBase = new URL(mediaBaseURL, window.location.href);
            if (!isLoopbackHost(mediaBase.hostname)) {
                return `${mediaBase.origin}${path}`;
            }
        }
        return path;
    } catch {
        return raw;
    }
}

function isLoopbackHost(host) {
    const value = String(host || '').toLowerCase().replace(/^\[|\]$/g, '');
    return value === '127.0.0.1' || value === 'localhost' || value === '::1';
}

export function tierLabel(tier) {
    switch (tier) {
        case 'tier1_core': return { text: 'T1 核心(禁删)', cls: 'danger' };
        case 'tier2_relation': return { text: 'T2 关系', cls: 'warn' };
        case 'tier3_ops': return { text: 'T3 内容/日志', cls: 'info' };
        case 'tier4_stat': return { text: 'T4 只读快照', cls: '' };
        default: return { text: tier || '-', cls: '' };
    }
}


// --- 全站统一状态语义映射与可点击筛选胶囊助手 ---

const ALBUM_SYNC_STATUS_MAP = {
    0: { text: '0 · 未同步', short: '未同步', cls: '', desc: '默认状态，尚未执行 MusicBrainz 匹配搜索' },
    1: { text: '1 · 初选搜索', short: '初选搜索', cls: 'info', desc: '已完成 MusicBrainz 候选搜索缓存' },
    2: { text: '2 · 初选关联', short: '初选关联', cls: 'warn', desc: '已绑定候选 MBID，待精选维护对齐' },
    3: { text: '3 · 精选维护', short: '精选维护', cls: 'ok', desc: '已完成曲目与元数据深度维护' },
    4: { text: '4 · 已锁定', short: '已锁定', cls: 'accent', desc: '人工确认锁定，跳过后续自动覆盖' },
};

export function albumSyncStatusMeta(val) {
    const n = Number(val ?? 0);
    return ALBUM_SYNC_STATUS_MAP[n] || { text: `${n} · 未知`, short: String(n), cls: '', desc: `未知同步状态码 ${n}` };
}

const RELEASE_TYPE_MAP = {
    album: { text: 'album · 专辑', cls: 'accent', desc: '正式录音室专辑 (LP/Full Album)' },
    lp: { text: 'lp · LP', cls: 'accent', desc: '长篇专辑 (Long Play)' },
    ep: { text: 'ep · EP', cls: 'info', desc: '迷你专辑 (Extended Play)' },
    single: { text: 'single · 单曲', cls: 'info', desc: '单曲发行 (Single)' },
    live: { text: 'live · 现场', cls: 'warn', desc: '现场录音专辑 (Live)' },
    compilation: { text: 'compilation · 精选', cls: '', desc: '精选辑/合辑 (Compilation)' },
    soundtrack: { text: 'soundtrack · 原声', cls: '', desc: '电影/剧集/游戏原声 (Soundtrack)' },
};

export function releaseTypeMeta(val) {
    const k = String(val || '').trim().toLowerCase();
    if (!k) return null;
    return RELEASE_TYPE_MAP[k] || { text: k, cls: 'info' };
}

const RESOLUTION_STATUS_MAP = {
    pending: { text: '待归因', cls: 'warn', desc: 'pending：尚未完成归因匹配' },
    resolved: { text: '已归因', cls: 'ok', desc: 'resolved：已准确归因至主曲库实体' },
    unresolved: { text: '未匹配', cls: 'danger', desc: 'unresolved：未能在曲库中找到匹配项' },
    ambiguous: { text: '有歧义', cls: 'warn', desc: 'ambiguous：存在多条候选需人工核验' },
};

export function resolutionStatusMeta(val) {
    const k = String(val || 'pending').trim().toLowerCase();
    return RESOLUTION_STATUS_MAP[k] || { text: k, cls: '', desc: k };
}

const CONFIDENCE_MAP = {
    0: { text: '0 · 未评', cls: '', desc: '尚未评估归因置信度' },
    1: { text: '1 · 低', cls: 'danger', desc: 'Low：低置信源，不自动新建专辑' },
    2: { text: '2 · 中', cls: 'warn', desc: 'Medium：中等置信' },
    3: { text: '3 · 高', cls: 'info', desc: 'High：高置信匹配' },
    4: { text: '4 · 权威', cls: 'ok', desc: 'Authoritative：权威来源确认' },
};

export function resolutionConfidenceMeta(val) {
    const n = Number(val ?? 0);
    return CONFIDENCE_MAP[n] || { text: `${n} · 未知`, cls: '', desc: `未知置信度 ${n}` };
}

const PENDING_WORK_STATUS_MAP = {
    pending: { text: '待处理', cls: 'warn', desc: 'pending：已建单，等待匹配与维护' },
    working: { text: '维护中', cls: 'info', desc: 'working：正在预审或维护草稿中' },
    completed: { text: '已完成', cls: 'ok', desc: 'completed：已完成归因与专辑落库' },
    failed: { text: '失败', cls: 'danger', desc: 'failed：维护执行异常，请查看 last_error' },
};

export function pendingWorkStatusMeta(val) {
    const k = String(val || '').trim().toLowerCase();
    return PENDING_WORK_STATUS_MAP[k] || { text: k || '-', cls: '', desc: k };
}

const OUTBOX_STATUS_MAP = {
    pending: { text: '待重试', cls: 'warn', desc: 'pending：等待后台 Worker 调度补推' },
    done: { text: '已完成', cls: 'ok', desc: 'done：已成功投递或已按策略完结' },
    dead: { text: '死信', cls: 'danger', desc: 'dead：超过重试上限，需人工介入' },
};

export function outboxStatusMeta(val) {
    const k = String(val || '').trim().toLowerCase();
    return OUTBOX_STATUS_MAP[k] || { text: k || '-', cls: '', desc: k };
}

const JOB_STATUS_MAP = {
    queued: { text: '已排队', cls: 'info', desc: 'queued：等待执行器领取' },
    running: { text: '执行中', cls: 'warn', desc: 'running：正在多轮分析处理中' },
    completed: { text: '已完成', cls: 'ok', desc: 'completed：已生成音眸产物' },
    failed: { text: '失败', cls: 'danger', desc: 'failed：执行出错，可点击重试' },
    canceled: { text: '已取消', cls: '', desc: 'canceled：已被人工取消' },
};

export function jobStatusMeta(val) {
    const k = String(val || '').trim().toLowerCase();
    return JOB_STATUS_MAP[k] || { text: k || '-', cls: '', desc: k };
}

const LLM_LOG_STATUS_MAP = {
    success: { text: '成功', cls: 'ok', desc: 'LLM 调用已成功返回并解析' },
    failed: { text: '失败', cls: 'danger', desc: 'LLM 调用失败（超时、鉴权、格式错误等），请查看详情' },
};

export function llmLogStatusMeta(val) {
    const k = String(val || '').trim().toLowerCase();
    return LLM_LOG_STATUS_MAP[k] || { text: k || '-', cls: '', desc: k };
}

const CHANGE_OP_MAP = {
    upsert: { text: 'upsert · 新增/更新', cls: 'ok', desc: 'upsert：实体新增或更新，客户端增量同步会拉取最新数据' },
    delete: { text: 'delete · 删除', cls: 'danger', desc: 'delete：实体 Tombstone 信号，客户端增量同步会移除本地记录' },
};

export function changeOpMeta(val) {
    const k = String(val || '').trim().toLowerCase();
    return CHANGE_OP_MAP[k] || { text: k || '-', cls: '', desc: k };
}

export function filterChip(label, cls = '', filterKey = '', filterVal = '', title = '') {
    const clickable = filterKey ? `chip-clickable` : '';
    const dataAttrs = filterKey ? `data-filter-key="${esc(filterKey)}" data-filter-val="${esc(filterVal)}"` : '';
    const tip = title ? `title="${esc(title)}"` : (filterKey ? `title="点击按此条件筛选"` : '');
    return `<span class="chip ${cls} ${clickable}" ${dataAttrs} ${tip}>${esc(label)}</span>`;
}

import {esc} from '../core/format.js';
import {showToast} from './toast.js';

const DEFAULT_EXPAND_DEPTH = 2;
const MAX_PARSE_DEPTH = 8;
const MULTILINE_TEXT_THRESHOLD = 90;

/**
 * 尝试将可能是 JSON 的字符串解析为对象/数组；
 * 若遇到被多包了一层的转义 JSON 字符串，会在有限深度内继续解包。
 */
function tryParseJSONString(raw) {
    const trimmed = raw.trim();
    if (!trimmed) return {ok: false, value: raw};
    const first = trimmed[0];
    const last = trimmed[trimmed.length - 1];
    const looksLikeContainer = (first === '{' && last === '}') || (first === '[' && last === ']');
    const looksLikeQuotedJSON = first === '"' && last === '"' && trimmed.length > 2;
    if (!looksLikeContainer && !looksLikeQuotedJSON) {
        return {ok: false, value: raw};
    }
    try {
        const parsed = JSON.parse(trimmed);
        return {ok: true, value: parsed};
    } catch {
        return {ok: false, value: raw};
    }
}

/**
 * 将字符串中残留的字面量转义符号（如 \n、\r\n、\t、\"）转换为人类可直接阅读的真实字符。
 * 仅在检测到字面量反斜杠转义时处理，避免破坏普通文本中的路径或正则。
 */
export function unescapeDisplayText(str) {
    if (typeof str !== 'string' || !str.includes('\\')) return str;
    return str
        .replace(/\\r\\n/g, '\n')
        .replace(/\\n/g, '\n')
        .replace(/\\r/g, '\n')
        .replace(/\\t/g, '\t')
        .replace(/\\"/g, '"')
        .replace(/\\\\/g, '\\');
}

/**
 * 递归归一化数据：自动解包嵌套 JSON 字符串，供 KV 视图与“原始 JSON（已解包）”共用。
 */
export function normalizeJSONValue(value, depth = 0) {
    if (depth >= MAX_PARSE_DEPTH || value === null || value === undefined) return value;
    if (typeof value === 'string') {
        const parsed = tryParseJSONString(value);
        if (parsed.ok) {
            return normalizeJSONValue(parsed.value, depth + 1);
        }
        return value;
    }
    if (Array.isArray(value)) {
        return value.map((item) => normalizeJSONValue(item, depth + 1));
    }
    if (typeof value === 'object') {
        const out = {};
        for (const [k, v] of Object.entries(value)) {
            out[k] = normalizeJSONValue(v, depth + 1);
        }
        return out;
    }
    return value;
}

function summarizeContainer(val) {
    if (Array.isArray(val)) return `[${val.length} 项]`;
    const count = Object.keys(val).length;
    return `{${count} 字段}`;
}

function renderScalar(val) {
    if (val === null) return `<span class="jv-null">null</span>`;
    if (val === undefined) return `<span class="jv-null">undefined</span>`;
    const type = typeof val;
    if (type === 'boolean') {
        return `<span class="jv-bool ${val ? 'is-true' : 'is-false'}">${val ? 'true' : 'false'}</span>`;
    }
    if (type === 'number') {
        return `<span class="jv-num">${esc(val)}</span>`;
    }
    const readable = unescapeDisplayText(String(val));
    if (readable === '') {
        return `<span class="jv-null">"" (空字符串)</span>`;
    }
    const isLongOrMultiline = readable.includes('\n') || readable.length > MULTILINE_TEXT_THRESHOLD;
    if (isLongOrMultiline) {
        return `<div class="jv-text-block">${esc(readable)}</div>`;
    }
    return `<span class="jv-str">${esc(readable)}</span>`;
}

function isLongTextValue(val) {
    if (typeof val !== 'string') return false;
    const readable = unescapeDisplayText(val);
    return readable.includes('\n') || readable.length > MULTILINE_TEXT_THRESHOLD;
}

function renderValueNode(val, depth, expandDepth) {
    if (val === null || val === undefined || typeof val !== 'object') {
        return renderScalar(val);
    }

    const isArray = Array.isArray(val);
    const entries = isArray
        ? val.map((item, idx) => [String(idx), item])
        : Object.entries(val);

    if (entries.length === 0) {
        return `<span class="jv-empty">${isArray ? '[] (空数组)' : '{} (空对象)'}</span>`;
    }

    const rowsHTML = entries.map(([k, v]) => {
        const keyLabel = isArray ? `#${k}` : k;
        const isContainer = v !== null && typeof v === 'object';

        if (isContainer) {
            const childIsArray = Array.isArray(v);
            const childEntries = childIsArray ? v : Object.keys(v);
            if (childEntries.length === 0) {
                return `
                    <div class="jv-leaf-row">
                        <span class="jv-key" title="${esc(keyLabel)}">${esc(keyLabel)}</span>
                        <span class="jv-val"><span class="jv-empty">${childIsArray ? '[] (空数组)' : '{} (空对象)'}</span></span>
                    </div>
                `;
            }
            const nextDepth = depth + 1;
            const openAttr = nextDepth < expandDepth ? 'open' : '';
            return `
                <details class="jv-details jv-branch" ${openAttr}>
                    <summary class="jv-summary">
                        <span class="jv-key">${esc(keyLabel)}</span>
                        <span class="jv-badge">${esc(summarizeContainer(v))}</span>
                    </summary>
                    <div class="jv-children">
                        ${renderValueNode(v, nextDepth, expandDepth)}
                    </div>
                </details>
            `;
        }

        if (isLongTextValue(v)) {
            return `
                <div class="jv-block-row">
                    <div class="jv-key">${esc(keyLabel)}</div>
                    <div class="jv-val">${renderScalar(v)}</div>
                </div>
            `;
        }

        return `
            <div class="jv-leaf-row">
                <span class="jv-key" title="${esc(keyLabel)}">${esc(keyLabel)}</span>
                <span class="jv-val">${renderScalar(v)}</span>
            </div>
        `;
    }).join('');

    const cls = depth === 0 ? 'jv-list jv-root' : 'jv-list';
    return `<div class="${cls}">${rowsHTML}</div>`;
}

async function copyText(text) {
    try {
        await navigator.clipboard.writeText(text);
        showToast('已复制 JSON 到剪贴板', 'ok');
    } catch {
        const ta = document.createElement('textarea');
        ta.value = text;
        ta.style.position = 'fixed';
        ta.style.opacity = '0';
        document.body.appendChild(ta);
        ta.select();
        document.execCommand('copy');
        ta.remove();
        showToast('已复制 JSON 到剪贴板', 'ok');
    }
}

/**
 * 在指定容器内挂载通用 JSON 查看器。
 * 默认展示结构化 KV 视图（自动解嵌套 JSON 字符串并还原转义换行/引号），支持一键切换原始 JSON 与复制。
 */
export function mountJSONViewer(container, data, options = {}) {
    if (!container) return;
    const expandDepth = options.expandDepth ?? DEFAULT_EXPAND_DEPTH;
    const normalized = normalizeJSONValue(data);
    const formattedRaw = typeof normalized === 'string'
        ? unescapeDisplayText(normalized)
        : JSON.stringify(normalized, null, 2);

    let mode = options.defaultMode || 'kv';

    container.innerHTML = `
        <div class="jv-wrapper">
            <div class="jv-toolbar">
                <div class="seg-group" data-jv-tabs>
                    <button type="button" class="seg-btn ${mode === 'kv' ? 'active' : ''}" data-jv-mode="kv">KV 视图</button>
                    <button type="button" class="seg-btn ${mode === 'raw' ? 'active' : ''}" data-jv-mode="raw">原始 JSON</button>
                </div>
                <div class="jv-actions">
                    <button type="button" class="btn btn-sm" data-jv-act="expand">展开全部</button>
                    <button type="button" class="btn btn-sm" data-jv-act="collapse">折叠全部</button>
                    <button type="button" class="btn btn-sm" data-jv-act="copy">复制 JSON</button>
                </div>
            </div>
            <div class="jv-body" data-jv-body></div>
        </div>
    `;

    const bodyEl = container.querySelector('[data-jv-body]');
    const expandBtn = container.querySelector('[data-jv-act="expand"]');
    const collapseBtn = container.querySelector('[data-jv-act="collapse"]');

    const renderBody = () => {
        const isKV = mode === 'kv';
        if (expandBtn) expandBtn.style.display = isKV ? '' : 'none';
        if (collapseBtn) collapseBtn.style.display = isKV ? '' : 'none';

        if (isKV) {
            bodyEl.innerHTML = renderValueNode(normalized, 0, expandDepth);
        } else {
            bodyEl.innerHTML = `<pre class="diff-preview jv-raw-pre">${esc(formattedRaw)}</pre>`;
        }
    };

    container.addEventListener('click', (e) => {
        const modeBtn = e.target.closest('[data-jv-mode]');
        if (modeBtn) {
            const next = modeBtn.dataset.jvMode;
            if (next === mode) return;
            mode = next;
            container.querySelectorAll('[data-jv-mode]').forEach((b) => {
                b.classList.toggle('active', b.dataset.jvMode === mode);
            });
            renderBody();
            return;
        }
        const actBtn = e.target.closest('[data-jv-act]');
        if (!actBtn) return;
        const act = actBtn.dataset.jvAct;
        if (act === 'expand') {
            bodyEl.querySelectorAll('details.jv-details').forEach((d) => {
                d.open = true;
            });
        } else if (act === 'collapse') {
            bodyEl.querySelectorAll('details.jv-details').forEach((d) => {
                d.open = false;
            });
        } else if (act === 'copy') {
            copyText(formattedRaw);
        }
    });

    renderBody();
}

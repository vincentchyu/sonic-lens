/**
 * 全站通用异步按钮加载态助手
 * - 自动禁用防重复点击
 * - 注入旋转 Spinner 与进行中文案
 * - 执行结束（无论成功或报错）自动恢复原始文案与禁用态
 */

function escapeHTML(val) {
    return String(val ?? '')
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;')
        .replace(/'/g, '&#39;');
}

export async function withButtonBusy(btn, busyText, fn) {
    if (!btn) return fn();
    if (btn.dataset.busy === '1') return;
    const origHTML = btn.innerHTML;
    const origDisabled = btn.disabled;
    btn.dataset.busy = '1';
    btn.disabled = true;
    btn.innerHTML = `<span class="btn-spinner" aria-hidden="true"></span><span>${escapeHTML(busyText || '处理中...')}</span>`;
    try {
        return await fn();
    } finally {
        delete btn.dataset.busy;
        if (btn.isConnected) {
            btn.innerHTML = origHTML;
            btn.disabled = origDisabled;
        }
    }
}

/**
 * 复制文本到剪贴板：优先使用 Clipboard API，在局域网 HTTP 等非安全上下文下自动降级为 execCommand('copy')。
 * @param {string} text
 * @returns {Promise<boolean>}
 */
export async function copyText(text) {
    const value = String(text ?? '');
    if (navigator.clipboard && window.isSecureContext) {
        try {
            await navigator.clipboard.writeText(value);
            return true;
        } catch {
            // 降级到传统方式
        }
    }
    const ta = document.createElement('textarea');
    ta.value = value;
    ta.setAttribute('readonly', '');
    ta.style.position = 'fixed';
    ta.style.top = '-9999px';
    ta.style.left = '-9999px';
    document.body.appendChild(ta);
    ta.focus();
    ta.select();
    let ok = false;
    try {
        ok = document.execCommand('copy');
    } catch {
        ok = false;
    } finally {
        ta.remove();
    }
    return ok;
}

import {showToast} from '../components/toast.js';

export async function apiRequest(url, options = {}) {
    const opts = { ...options };
    opts.headers = { ...(opts.headers || {}) };
    if (opts.body && typeof opts.body !== 'string' && !(opts.body instanceof FormData)) {
        opts.body = JSON.stringify(opts.body);
        opts.headers['Content-Type'] = 'application/json';
    }
    const resp = await fetch(url, opts);
    const traceId = resp.headers.get('Trace-Id') || '';
    const contentType = resp.headers.get('Content-Type') || '';
    const data = contentType.includes('application/json') ? await resp.json() : await resp.text();
    if (!resp.ok) {
        const msg = (data && data.error) ? data.error : `HTTP ${resp.status}`;
        const err = new Error(traceId ? `${msg} (Trace: ${traceId.slice(0, 8)})` : msg);
        err.status = resp.status;
        err.traceId = traceId;
        err.payload = data;
        if (!opts.silent) {
            showToast(err.message, 'error');
        }
        throw err;
    }
    return data;
}

export function buildQuery(params = {}) {
    const sp = new URLSearchParams();
    Object.entries(params).forEach(([k, v]) => {
        if (v !== undefined && v !== null && v !== '') {
            sp.set(k, String(v));
        }
    });
    const qs = sp.toString();
    return qs ? `?${qs}` : '';
}

export const api = {
    get: (url, params, options) => apiRequest(`${url}${buildQuery(params)}`, options),
    post: (url, body, options) => apiRequest(url, {...options, method: 'POST', body}),
    put: (url, body, options) => apiRequest(url, {...options, method: 'PUT', body}),
    del: (url, params, options) => apiRequest(`${url}${buildQuery(params)}`, {...options, method: 'DELETE'}),
};

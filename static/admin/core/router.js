export function parseHash() {
    const raw = (window.location.hash || '#/overview').replace(/^#/, '');
    const [pathPart, queryPart] = raw.split('?');
    const path = (pathPart && pathPart.startsWith('/')) ? pathPart : `/${pathPart || 'overview'}`;
    const cleanPath = path.length > 1 ? path.replace(/\/+$/, '') : path;
    const params = Object.fromEntries(new URLSearchParams(queryPart || ''));
    return { path: cleanPath || '/overview', params };
}

export function matchRoute(path, routes) {
    if (routes[path]) {
        return { route: routes[path], id: '', baseRoute: path };
    }
    const dynamicDefs = [
        { pattern: /^\/albums\/(\d+)$/, key: '/albums/:id', base: '/albums' },
        { pattern: /^\/tracks\/(\d+)$/, key: '/tracks/:id', base: '/tracks' },
        { pattern: /^\/artists\/(\d+)$/, key: '/artists/:id', base: '/artists' },
        { pattern: /^\/pending-albums\/(\d+)$/, key: '/pending-albums/:id', base: '/pending-albums' },
        { pattern: /^\/insight-jobs\/([^/]+)$/, key: '/insight-jobs/:id', base: '/insight-jobs' },
    ];
    for (const def of dynamicDefs) {
        const m = path.match(def.pattern);
        if (m && routes[def.key]) {
            return { route: routes[def.key], id: decodeURIComponent(m[1]), baseRoute: def.base };
        }
    }
    return { route: routes['/overview'], id: '', baseRoute: '/overview' };
}

export function navigate(path, params = {}) {
    const sp = new URLSearchParams();
    Object.entries(params).forEach(([k, v]) => {
        if (v !== undefined && v !== null && v !== '') {
            sp.set(k, String(v));
        }
    });
    const qs = sp.toString();
    const target = `#${path}${qs ? `?${qs}` : ''}`;
    if (window.location.hash === target) {
        window.dispatchEvent(new HashChangeEvent('hashchange'));
    } else {
        window.location.hash = target;
    }
}

// 专辑列表顺序导航快照工具：列表页写入当前视图顺序，详情页读取后按顺序切换下一张专辑。
// 采用 sessionStorage 而非后端接口，仅在浏览器刷新前有效；纯前端导航辅助，不影响任何列表页自身状态。
const ALBUM_NAV_STORAGE_KEY = 'sl_admin_album_nav';

// saveAlbumNavSnapshot 记录列表页当前这一页的专辑 id 顺序与筛选/排序上下文。
// ids 顺序必须与列表实际展示顺序一致（由 sort_by/sort_order 决定），详情页据此取下一张。
export function saveAlbumNavSnapshot(ids, sortBy, sortOrder, filters) {
    try {
        const snapshot = {
            ids: Array.isArray(ids) ? ids.map((v) => Number(v)).filter((v) => Number.isInteger(v) && v > 0) : [],
            sort_by: sortBy || '',
            sort_order: sortOrder || '',
            filters: filters || {},
        };
        sessionStorage.setItem(ALBUM_NAV_STORAGE_KEY, JSON.stringify(snapshot));
    } catch {
        // sessionStorage 不可用（隐私模式/配额）时静默降级，仅丢失顺序切换辅助功能。
    }
}

// resolveNextAlbumId 依据快照返回给定专辑的下一张专辑 id。
// 返回 null 表示无快照或当前专辑不在快照中（例如直接刷新详情页、从非列表入口进入）；
// 返回 undefined 表示当前专辑已是快照中的最后一张。
export function resolveNextAlbumId(albumId) {
    try {
        const raw = sessionStorage.getItem(ALBUM_NAV_STORAGE_KEY);
        if (!raw) return null;
        const snapshot = JSON.parse(raw);
        const ids = Array.isArray(snapshot?.ids) ? snapshot.ids : [];
        const idx = ids.indexOf(Number(albumId));
        if (idx < 0) return null;
        if (idx >= ids.length - 1) return undefined;
        return ids[idx + 1];
    } catch {
        return null;
    }
}

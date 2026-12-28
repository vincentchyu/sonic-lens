import { api } from './api.js';
import { navigate } from './router.js';
import { esc } from './format.js';
import { showToast } from '../components/toast.js';

// artistLinkHTML 渲染指向艺术家工作台的超链接；已知 ID 时直达 #/artists/:id，
// 仅知名称时挂载 data-artist-lookup 交由全局委托按名称/别名反查跳转。
export function artistLinkHTML(name, id, { cls = 'entity-link', bold = false } = {}) {
    const label = String(name || '').trim();
    if (!label) return '-';
    const inner = bold ? `<strong>${esc(label)}</strong>` : esc(label);
    const numId = Number(id || 0);
    if (numId > 0) {
        return `<a class="${esc(cls)}" href="#/artists/${numId}" title="${esc(label)}">${inner}</a>`;
    }
    return `<a class="${esc(cls)}" href="#/artists?keyword=${encodeURIComponent(label)}" data-artist-lookup="${esc(label)}" title="查看艺术家详情：${esc(label)}">${inner}</a>`;
}

// bindArtistLookupDelegate 在 document 级别监听带 data-artist-lookup 的艺术家超链接点击，
// 优先按名称/已确认别名反查 artist_profile.id 直达详情页，未建档时回退列表页并提示。
export function bindArtistLookupDelegate() {
    if (window.__slArtistLookupBound) return;
    window.__slArtistLookupBound = true;
    document.addEventListener('click', async (e) => {
        const link = e.target.closest('a[data-artist-lookup]');
        if (!link) return;
        if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return;
        e.preventDefault();
        const name = (link.dataset.artistLookup || '').trim();
        if (!name) return;
        try {
            const profile = await api.get(`/api/admin/artist-profiles/by-name?name=${encodeURIComponent(name)}`, { silent: true });
            if (profile && profile.id) {
                navigate(`/artists/${profile.id}`);
                return;
            }
        } catch {
            // 未找到档案时安静回退到列表页筛选。
        }
        showToast(`「${name}」尚未建档，已跳转艺术家列表供创建`, 'info');
        navigate('/artists', { keyword: name });
    });
}

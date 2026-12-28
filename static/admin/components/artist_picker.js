import {api} from '../core/api.js';
import {esc} from '../core/format.js';

export function mountArtistPicker(slot, {
    name,
    value = '',
    placeholder = '输入关键词搜索曲库艺术家…',
    readOnly = false
} = {}) {
    const initial = String(value || '').trim();
    slot.innerHTML = `
        <div class="artist-picker" style="position:relative;">
            <input class="input" type="hidden" name="${esc(name)}" value="${esc(initial)}">
            <input class="input" type="search" autocomplete="off" aria-label="搜索艺术家" placeholder="${esc(placeholder)}" value="${esc(initial)}" ${readOnly ? 'disabled' : ''}>
            <div class="artist-picker-options" role="listbox" hidden style="position:absolute;z-index:30;top:calc(100% + 4px);left:0;right:0;max-height:260px;overflow:auto;background:var(--panel,#1b1e26);border:1px solid var(--border,#343844);border-radius:8px;box-shadow:0 10px 28px rgba(0,0,0,.35);"></div>
            <span class="form-hint" aria-live="polite"></span>
        </div>`;
    const hidden = slot.querySelector(`input[type="hidden"]`);
    const query = slot.querySelector('input[type="search"]');
    const options = slot.querySelector('[role="listbox"]');
    const hint = slot.querySelector('.form-hint');
    let timer = 0;
    let requestSeq = 0;

    const close = () => {
        options.hidden = true;
    };
    const render = (items) => {
        options.replaceChildren();
        if (!items.length) {
            const empty = document.createElement('div');
            empty.className = 'form-hint';
            empty.textContent = '没有匹配的曲库艺术家';
            empty.style.padding = '10px 12px';
            options.append(empty);
        } else {
            for (const item of items) {
                const button = document.createElement('button');
                button.type = 'button';
                button.setAttribute('role', 'option');
                button.className = 'artist-picker-option';
                button.style.cssText = 'display:flex;width:100%;justify-content:space-between;gap:12px;padding:9px 12px;text-align:left;background:transparent;border:0;border-bottom:1px solid var(--border,#343844);color:inherit;cursor:pointer;';
                const label = document.createElement('span');
                label.textContent = item.artist_name || '';
                const meta = document.createElement('span');
                meta.className = 'form-hint';
                meta.textContent = `${item.has_profile ? '已建档' : '未建档'} · ${item.track_count || 0}首`;
                button.append(label, meta);
                button.addEventListener('click', () => {
                    hidden.value = item.artist_name || '';
                    query.value = item.artist_name || '';
                    hint.textContent = '';
                    close();
                });
                options.append(button);
            }
        }
        options.hidden = false;
    };
    const search = async (keyword) => {
        const seq = ++requestSeq;
        const trimmed = keyword.trim();
        if (!trimmed) {
            close();
            return;
        }
        hint.textContent = '正在搜索曲库艺术家…';
        try {
            const result = await api.get('/api/artist-profiles/top-artists', {keyword: trimmed, limit: 50});
            if (seq !== requestSeq) return;
            hint.textContent = '';
            render(Array.isArray(result.candidates) ? result.candidates : []);
        } catch {
            if (seq !== requestSeq) return;
            hint.textContent = '艺术家搜索失败，请稍后重试';
            close();
        }
    };
    query.addEventListener('input', () => {
        hidden.value = '';
        hint.textContent = '请从搜索结果中选择艺术家';
        options.hidden = true;
        clearTimeout(timer);
        timer = setTimeout(() => search(query.value), 220);
    });
    query.addEventListener('focus', () => {
        if (query.value.trim()) search(query.value);
    });
    query.addEventListener('keydown', (event) => {
        if (event.key === 'Escape') close();
    });
    const onPointerDown = (event) => {
        if (!slot.contains(event.target)) close();
    };
    document.addEventListener('pointerdown', onPointerDown);
    return {
        destroy() {
            clearTimeout(timer);
            document.removeEventListener('pointerdown', onPointerDown);
            close();
        },
    };
}

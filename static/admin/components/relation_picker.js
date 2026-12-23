/**
 * 关联表异步搜索选择器 & 标准枚举组合框组件
 * - 内部维护 <input type="hidden"> 以透明兼容 FormData / form.elements.namedItem / querySelector('#id')
 * - 下拉浮层挂载在 document.body 并使用 position: fixed 动态定位，彻底避免抽屉/弹窗 overflow 裁切
 */

import { api } from './../core/api.js';
import { esc } from './../core/format.js';

const entityCache = {
    album: new Map(),
    track: new Map(),
    genre_id: new Map(),
    release_mb: new Map(),
};

let genreListLoaded = false;

export const RELATION_PRESETS = {
    album: {
        valueType: 'number',
        placeholder: '搜索专辑名 / 艺人 / ID...',
        getValue: (item) => item.id,
        getTitle: (item) => `#${item.id} · ${item.name || ''}${item.name_subtitle ? ` (${item.name_subtitle})` : ''}`,
        getSubtitle: (item) => `${item.artist || '-'}${item.release_date ? ` · ${item.release_date}` : ''}`,
        getDisplay: (item) => `#${item.id} · ${item.name || ''}${item.artist ? ` (${item.artist})` : ''}`,
        async search(q) {
            const res = await api.get('/api/admin/albums', { keyword: q, limit: 20 });
            const items = res.items || [];
            items.forEach((it) => entityCache.album.set(String(it.id), it));
            return items;
        },
        async resolve(id) {
            const key = String(id);
            if (!key || key === '0') return null;
            if (entityCache.album.has(key)) return entityCache.album.get(key);
            const item = await api.get(`/api/admin/albums/${encodeURIComponent(key)}`);
            if (item && item.id) {
                entityCache.album.set(String(item.id), item);
                return item;
            }
            return null;
        },
    },
    track: {
        valueType: 'number',
        placeholder: '搜索曲名 / 艺人 / 专辑 / ID...',
        getValue: (item) => item.id,
        getTitle: (item) => `#${item.id} · ${item.track || ''}`,
        getSubtitle: (item) => `${item.artist || '-'} · ${item.album || '-'} (D${item.disc_number || 1}-${item.track_number || 0})`,
        getDisplay: (item) => `#${item.id} · ${item.track || ''}${item.artist ? ` (${item.artist})` : ''}`,
        async search(q) {
            const res = await api.get('/api/admin/tracks', { keyword: q, limit: 20 });
            const items = res.items || [];
            items.forEach((it) => entityCache.track.set(String(it.id), it));
            return items;
        },
        async resolve(id) {
            const key = String(id);
            if (!key || key === '0') return null;
            if (entityCache.track.has(key)) return entityCache.track.get(key);
            const item = await api.get(`/api/admin/tracks/${encodeURIComponent(key)}`);
            if (item && item.id) {
                entityCache.track.set(String(item.id), item);
                return item;
            }
            return null;
        },
    },
    genre: {
        valueType: 'string',
        placeholder: '搜索标准流派（支持自定义）...',
        getValue: (item) => item.name,
        getTitle: (item) => `${item.name || ''}`,
        getSubtitle: (item) => `${item.name_zh || ''}${item.play_count ? ` · ${item.play_count} 播` : ''}`.replace(/^ · /, ''),
        getDisplay: (item) => item.name || '',
        async search(q) {
            const res = await api.get('/api/genres', { keyword: q, sort: 'play_count', limit: 30 });
            return res.genres || [];
        },
        async resolve(val) {
            if (!val) return null;
            return { name: String(val), name_zh: '' };
        },
    },
    genre_id: {
        valueType: 'number',
        placeholder: '搜索流派名 / ID...',
        getValue: (item) => item.id,
        getTitle: (item) => `#${item.id} · ${item.name || ''}`,
        getSubtitle: (item) => `${item.name_zh || '-'} · ${item.play_count || 0} 播`,
        getDisplay: (item) => `#${item.id} · ${item.name || ''}${item.name_zh ? ` (${item.name_zh})` : ''}`,
        async search(q) {
            const res = await api.get('/api/genres', { keyword: q, sort: 'play_count', limit: 30 });
            const items = res.genres || [];
            items.forEach((it) => entityCache.genre_id.set(String(it.id), it));
            return items;
        },
        async resolve(id) {
            const key = String(id);
            if (!key || key === '0') return null;
            if (entityCache.genre_id.has(key)) return entityCache.genre_id.get(key);
            if (!genreListLoaded) {
                genreListLoaded = true;
                const res = await api.get('/api/genres', { sort: 'play_count', limit: 200 });
                (res.genres || []).forEach((it) => entityCache.genre_id.set(String(it.id), it));
            }
            return entityCache.genre_id.get(key) || null;
        },
    },
    release_mb: {
        valueType: 'number',
        placeholder: '搜索发行名 / MBID / ID...',
        getValue: (item) => item.id,
        getTitle: (item) => `#${item.id} · ${item.name || item.mbid || ''}`,
        getSubtitle: (item) => `MBID: ${item.mbid || '-'}`,
        getDisplay: (item) => `#${item.id} · ${item.name || item.mbid || ''}`,
        async search(q) {
            const res = await api.get('/api/admin/release-mbs', { keyword: q, limit: 20 });
            const items = res.items || [];
            items.forEach((it) => entityCache.release_mb.set(String(it.id), it));
            return items;
        },
        async resolve(id) {
            const key = String(id);
            if (!key || key === '0') return null;
            if (entityCache.release_mb.has(key)) return entityCache.release_mb.get(key);
            const item = await api.get(`/api/admin/release-mbs/${encodeURIComponent(key)}`);
            if (item && item.id) {
                entityCache.release_mb.set(String(item.id), item);
                return item;
            }
            return null;
        },
    },
};

function positionDropdown(anchorEl, dropdownEl) {
    const rect = anchorEl.getBoundingClientRect();
    const spaceBelow = window.innerHeight - rect.bottom;
    const width = Math.max(rect.width, 220);
    dropdownEl.style.width = `${width}px`;
    dropdownEl.style.left = `${Math.max(8, Math.min(rect.left, window.innerWidth - width - 8))}px`;
    if (spaceBelow < 220 && rect.top > spaceBelow) {
        const maxH = Math.min(280, rect.top - 14);
        dropdownEl.style.maxHeight = `${Math.max(120, maxH)}px`;
        dropdownEl.style.top = 'auto';
        dropdownEl.style.bottom = `${window.innerHeight - rect.top + 4}px`;
    } else {
        const maxH = Math.min(280, spaceBelow - 14);
        dropdownEl.style.maxHeight = `${Math.max(120, maxH)}px`;
        dropdownEl.style.bottom = 'auto';
        dropdownEl.style.top = `${rect.bottom + 4}px`;
    }
}

function normalizePickerValue(val, valueType) {
    if (val === undefined || val === null) return '';
    const str = String(val);
    if (valueType === 'number' && (str === '' || str === '0')) return '';
    return str;
}

/**
 * 挂载关联表异步搜索选择器
 */
export function mountRelationPicker(container, config = {}) {
    const {
        name = '',
        id = '',
        relation = 'album',
        value = '',
        placeholder = '',
        disabled = false,
        readOnly = false,
        allowClear = true,
        allowCustom = false,
        onSelect,
        onChange,
    } = config;

    let currentRelation = relation;
    let preset = RELATION_PRESETS[currentRelation] || RELATION_PRESETS.album;
    let isLocked = Boolean(disabled || readOnly);
    let currentVal = normalizePickerValue(value, preset.valueType);
    let lastDisplay = '';
    let isOpen = false;
    let destroyed = false;
    let debounceTimer = null;
    let searchSeq = 0;
    let resolveSeq = 0;
    let activeIdx = -1;
    let currentItems = [];

    const wrap = document.createElement('div');
    wrap.className = 'picker-wrap';
    wrap.innerHTML = `
        <input type="hidden" ${name ? `name="${esc(name)}"` : ''} ${id ? `id="${esc(id)}"` : ''} value="${esc(currentVal)}" />
        <input type="text" class="input picker-input" autocomplete="off" spellcheck="false"
            placeholder="${esc(placeholder || preset.placeholder)}" ${isLocked ? 'disabled' : ''} />
        ${allowClear && !isLocked ? '<button type="button" class="picker-clear" title="清空" tabindex="-1">×</button>' : ''}
        <span class="picker-caret" aria-hidden="true">▾</span>
    `;
    container.innerHTML = '';
    container.appendChild(wrap);

    const hiddenEl = wrap.querySelector('input[type="hidden"]');
    const inputEl = wrap.querySelector('.picker-input');
    const clearBtn = wrap.querySelector('.picker-clear');

    const dropdown = document.createElement('div');
    dropdown.className = 'picker-dropdown';
    dropdown.style.display = 'none';
    document.body.appendChild(dropdown);

    const updateClearVisibility = () => {
        if (!clearBtn) return;
        clearBtn.style.display = (hiddenEl.value || inputEl.value) ? 'inline-flex' : 'none';
    };

    const setHiddenAndNotify = (nextVal, item = null) => {
        const normalized = normalizePickerValue(nextVal, preset.valueType);
        const prev = currentVal;
        currentVal = normalized;
        hiddenEl.value = normalized;
        updateClearVisibility();
        if (onChange && prev !== normalized) onChange(normalized, item);
    };

    const closeDropdown = () => {
        isOpen = false;
        activeIdx = -1;
        dropdown.style.display = 'none';
    };

    const openDropdown = () => {
        if (isLocked || destroyed) return;
        isOpen = true;
        positionDropdown(wrap, dropdown);
        dropdown.style.display = 'block';
    };

    const renderList = (items, query, loading = false) => {
        if (destroyed) return;
        currentItems = items || [];
        activeIdx = -1;
        if (loading) {
            dropdown.innerHTML = '<div class="picker-empty">搜索中...</div>';
            return;
        }
        const trimmed = String(query || '').trim();
        const html = [];
        currentItems.forEach((it, idx) => {
            const title = preset.getTitle(it);
            const sub = preset.getSubtitle(it);
            const itemVal = String(preset.getValue(it) ?? '');
            const isSelected = currentVal !== '' && itemVal === currentVal;
            html.push(`
                <div class="picker-item ${isSelected ? 'selected' : ''}" data-idx="${idx}">
                    <div class="picker-item-title">${esc(title)}</div>
                    ${sub ? `<div class="picker-item-sub">${esc(sub)}</div>` : ''}
                </div>
            `);
        });

        if (allowCustom && trimmed) {
            const exact = currentItems.some((it) => String(preset.getValue(it) ?? '').toLowerCase() === trimmed.toLowerCase());
            if (!exact) {
                html.push(`
                    <div class="picker-item picker-item-custom" data-custom="${esc(trimmed)}">
                        <div class="picker-item-title">使用自定义值：${esc(trimmed)}</div>
                    </div>
                `);
            }
        }

        if (!html.length) {
            dropdown.innerHTML = '<div class="picker-empty">无匹配记录</div>';
            return;
        }
        dropdown.innerHTML = html.join('');
    };

    const runSearch = async (query) => {
        const seq = ++searchSeq;
        renderList([], query, true);
        try {
            const items = await preset.search(String(query || '').trim());
            if (seq !== searchSeq || destroyed) return;
            renderList(items, query, false);
            if (isOpen) positionDropdown(wrap, dropdown);
        } catch {
            if (seq !== searchSeq || destroyed) return;
            dropdown.innerHTML = '<div class="picker-empty">查询失败，请重试</div>';
        }
    };

    const resolveCurrent = async (val) => {
        const normalized = normalizePickerValue(val, preset.valueType);
        if (!normalized) {
            lastDisplay = '';
            inputEl.value = '';
            updateClearVisibility();
            return;
        }
        const seq = ++resolveSeq;
        // 先占位显示原始值，避免异步期间空白
        inputEl.value = preset.valueType === 'number' ? `#${normalized}` : normalized;
        lastDisplay = inputEl.value;
        updateClearVisibility();
        try {
            const item = await preset.resolve(normalized);
            if (seq !== resolveSeq || destroyed) return;
            if (item) {
                lastDisplay = preset.getDisplay(item);
                inputEl.value = lastDisplay;
            }
        } catch {
            // 回显失败时保留占位 ID
        }
    };

    const selectItem = (item) => {
        const val = preset.getValue(item);
        lastDisplay = preset.getDisplay(item);
        inputEl.value = lastDisplay;
        setHiddenAndNotify(val, item);
        closeDropdown();
        if (onSelect) onSelect(item, val);
    };

    const selectCustom = (text) => {
        lastDisplay = text;
        inputEl.value = text;
        setHiddenAndNotify(text, null);
        closeDropdown();
        if (onSelect) onSelect({ name: text, custom: true }, text);
    };

    const updateActiveHighlight = () => {
        const rows = dropdown.querySelectorAll('.picker-item');
        rows.forEach((r, idx) => r.classList.toggle('active', idx === activeIdx));
        if (activeIdx >= 0 && rows[activeIdx]) {
            rows[activeIdx].scrollIntoView({ block: 'nearest' });
        }
    };

    const onInput = () => {
        updateClearVisibility();
        if (!isOpen) openDropdown();
        clearTimeout(debounceTimer);
        const q = inputEl.value;
        debounceTimer = setTimeout(() => runSearch(q), 200);
    };

    const onFocus = () => {
        if (isLocked) return;
        openDropdown();
        runSearch(allowCustom ? inputEl.value : '');
    };

    const onBlur = () => {
        // 延迟关闭以允许点击浮层项
        setTimeout(() => {
            if (destroyed) return;
            if (dropdown.contains(document.activeElement)) return;
            if (allowCustom) {
                const text = inputEl.value.trim();
                if (text !== lastDisplay) {
                    lastDisplay = text;
                    setHiddenAndNotify(text, null);
                }
            } else {
                const text = inputEl.value.trim();
                if (!text && currentVal !== '') {
                    lastDisplay = '';
                    setHiddenAndNotify('', null);
                } else {
                    inputEl.value = lastDisplay;
                }
            }
            closeDropdown();
        }, 140);
    };

    const onKeyDown = (e) => {
        if (!isOpen && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) {
            openDropdown();
            runSearch(allowCustom ? inputEl.value : '');
            return;
        }
        const rows = dropdown.querySelectorAll('.picker-item');
        if (e.key === 'ArrowDown') {
            e.preventDefault();
            if (!rows.length) return;
            activeIdx = (activeIdx + 1) % rows.length;
            updateActiveHighlight();
        } else if (e.key === 'ArrowUp') {
            e.preventDefault();
            if (!rows.length) return;
            activeIdx = activeIdx <= 0 ? rows.length - 1 : activeIdx - 1;
            updateActiveHighlight();
        } else if (e.key === 'Enter') {
            if (isOpen && activeIdx >= 0 && rows[activeIdx]) {
                e.preventDefault();
                rows[activeIdx].dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
            } else if (allowCustom && isOpen) {
                const text = inputEl.value.trim();
                selectCustom(text);
            }
        } else if (e.key === 'Escape') {
            closeDropdown();
            inputEl.value = lastDisplay;
        }
    };

    const onDropdownMouseDown = (e) => {
        const row = e.target.closest('.picker-item');
        if (!row) return;
        e.preventDefault();
        if (row.dataset.custom !== undefined) {
            selectCustom(row.dataset.custom);
            return;
        }
        const idx = Number(row.dataset.idx);
        if (Number.isFinite(idx) && currentItems[idx]) {
            selectItem(currentItems[idx]);
        }
    };

    const onClearClick = (e) => {
        e.preventDefault();
        e.stopPropagation();
        lastDisplay = '';
        inputEl.value = '';
        setHiddenAndNotify('', null);
        if (onSelect) onSelect(null, '');
        inputEl.focus();
    };

    const onDocPointerDown = (e) => {
        if (!isOpen) return;
        if (wrap.contains(e.target) || dropdown.contains(e.target)) return;
        closeDropdown();
    };

    const onViewportChange = (e) => {
        if (!isOpen) return;
        if (e && e.target && dropdown.contains(e.target)) return;
        positionDropdown(wrap, dropdown);
    };

    inputEl.addEventListener('input', onInput);
    inputEl.addEventListener('focus', onFocus);
    inputEl.addEventListener('blur', onBlur);
    inputEl.addEventListener('keydown', onKeyDown);
    dropdown.addEventListener('mousedown', onDropdownMouseDown);
    if (clearBtn) clearBtn.addEventListener('mousedown', onClearClick);
    document.addEventListener('mousedown', onDocPointerDown);
    window.addEventListener('resize', onViewportChange);
    window.addEventListener('scroll', onViewportChange, true);

    if (currentVal) {
        resolveCurrent(currentVal);
    } else {
        updateClearVisibility();
    }

    return {
        getValue() {
            if (preset.valueType === 'number') {
                return hiddenEl.value === '' ? 0 : Number(hiddenEl.value);
            }
            return hiddenEl.value;
        },
        setValue(nextVal, item = null) {
            const normalized = normalizePickerValue(nextVal, preset.valueType);
            currentVal = normalized;
            hiddenEl.value = normalized;
            if (item) {
                lastDisplay = preset.getDisplay(item);
                inputEl.value = lastDisplay;
                updateClearVisibility();
            } else {
                resolveCurrent(normalized);
            }
        },
        setRelation(nextRelation) {
            if (!RELATION_PRESETS[nextRelation] || nextRelation === currentRelation) return;
            currentRelation = nextRelation;
            preset = RELATION_PRESETS[nextRelation];
            inputEl.placeholder = placeholder || preset.placeholder;
            lastDisplay = '';
            inputEl.value = '';
            setHiddenAndNotify('', null);
            closeDropdown();
        },
        destroy() {
            destroyed = true;
            clearTimeout(debounceTimer);
            inputEl.removeEventListener('input', onInput);
            inputEl.removeEventListener('focus', onFocus);
            inputEl.removeEventListener('blur', onBlur);
            inputEl.removeEventListener('keydown', onKeyDown);
            dropdown.removeEventListener('mousedown', onDropdownMouseDown);
            if (clearBtn) clearBtn.removeEventListener('mousedown', onClearClick);
            document.removeEventListener('mousedown', onDocPointerDown);
            window.removeEventListener('resize', onViewportChange);
            window.removeEventListener('scroll', onViewportChange, true);
            dropdown.remove();
        },
    };
}

/**
 * 挂载「标准枚举下拉 + 允许自定义输入」组合框
 */
export function mountCombobox(container, config = {}) {
    const {
        name = '',
        id = '',
        options = [],
        value = '',
        placeholder = '选择或输入...',
        disabled = false,
        readOnly = false,
        allowClear = true,
        onChange,
    } = config;

    const isLocked = Boolean(disabled || readOnly);
    let currentVal = value === null || value === undefined ? '' : String(value);
    let isOpen = false;
    let destroyed = false;
    let activeIdx = -1;
    let filtered = [];

    const wrap = document.createElement('div');
    wrap.className = 'picker-wrap';
    wrap.innerHTML = `
        <input type="text" class="input picker-input" autocomplete="off" spellcheck="false"
            ${name ? `name="${esc(name)}"` : ''} ${id ? `id="${esc(id)}"` : ''}
            value="${esc(currentVal)}" placeholder="${esc(placeholder)}" ${isLocked ? 'disabled' : ''} />
        ${allowClear && !isLocked ? '<button type="button" class="picker-clear" title="清空" tabindex="-1">×</button>' : ''}
        <span class="picker-caret" aria-hidden="true">▾</span>
    `;
    container.innerHTML = '';
    container.appendChild(wrap);

    const inputEl = wrap.querySelector('.picker-input');
    const clearBtn = wrap.querySelector('.picker-clear');

    const dropdown = document.createElement('div');
    dropdown.className = 'picker-dropdown';
    dropdown.style.display = 'none';
    document.body.appendChild(dropdown);

    const updateClearVisibility = () => {
        if (!clearBtn) return;
        clearBtn.style.display = inputEl.value ? 'inline-flex' : 'none';
    };

    const closeDropdown = () => {
        isOpen = false;
        activeIdx = -1;
        dropdown.style.display = 'none';
    };

    const renderOptions = (query) => {
        const q = String(query || '').trim().toLowerCase();
        filtered = options.filter((o) => {
            if (!q) return true;
            return String(o.value ?? '').toLowerCase().includes(q)
                || String(o.label ?? '').toLowerCase().includes(q);
        });
        activeIdx = -1;
        if (!filtered.length) {
            dropdown.innerHTML = `<div class="picker-empty">${q ? `将使用自定义值：${esc(query.trim())}` : '无候选枚举'}</div>`;
            return;
        }
        dropdown.innerHTML = filtered.map((o, idx) => {
            const v = String(o.value ?? '');
            const selected = v === inputEl.value;
            return `
                <div class="picker-item ${selected ? 'selected' : ''}" data-idx="${idx}">
                    <div class="picker-item-title">${esc(o.label ?? v)}</div>
                </div>
            `;
        }).join('');
    };

    const openDropdown = (showAll = false) => {
        if (isLocked || destroyed) return;
        isOpen = true;
        renderOptions(showAll ? '' : inputEl.value);
        positionDropdown(wrap, dropdown);
        dropdown.style.display = 'block';
    };

    const updateActiveHighlight = () => {
        const rows = dropdown.querySelectorAll('.picker-item');
        rows.forEach((r, idx) => r.classList.toggle('active', idx === activeIdx));
        if (activeIdx >= 0 && rows[activeIdx]) {
            rows[activeIdx].scrollIntoView({ block: 'nearest' });
        }
    };

    const onInput = () => {
        const prev = currentVal;
        currentVal = inputEl.value;
        updateClearVisibility();
        openDropdown(false);
        if (onChange && prev !== currentVal) onChange(currentVal);
    };

    const onFocus = () => openDropdown(true);
    const onBlur = () => {
        setTimeout(() => {
            if (destroyed) return;
            closeDropdown();
        }, 140);
    };

    const onKeyDown = (e) => {
        if (!isOpen && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) {
            openDropdown(true);
            return;
        }
        const rows = dropdown.querySelectorAll('.picker-item');
        if (e.key === 'ArrowDown') {
            e.preventDefault();
            if (!rows.length) return;
            activeIdx = (activeIdx + 1) % rows.length;
            updateActiveHighlight();
        } else if (e.key === 'ArrowUp') {
            e.preventDefault();
            if (!rows.length) return;
            activeIdx = activeIdx <= 0 ? rows.length - 1 : activeIdx - 1;
            updateActiveHighlight();
        } else if (e.key === 'Enter' && isOpen && activeIdx >= 0 && rows[activeIdx]) {
            e.preventDefault();
            rows[activeIdx].dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
        } else if (e.key === 'Escape') {
            closeDropdown();
        }
    };

    const onDropdownMouseDown = (e) => {
        const row = e.target.closest('.picker-item');
        if (!row) return;
        e.preventDefault();
        const idx = Number(row.dataset.idx);
        if (Number.isFinite(idx) && filtered[idx]) {
            const val = String(filtered[idx].value ?? '');
            const prev = currentVal;
            currentVal = val;
            inputEl.value = val;
            updateClearVisibility();
            closeDropdown();
            if (onChange && prev !== currentVal) onChange(currentVal);
        }
    };

    const onClearClick = (e) => {
        e.preventDefault();
        e.stopPropagation();
        const prev = currentVal;
        currentVal = '';
        inputEl.value = '';
        updateClearVisibility();
        if (onChange && prev !== '') onChange('');
        inputEl.focus();
    };

    const onDocPointerDown = (e) => {
        if (!isOpen) return;
        if (wrap.contains(e.target) || dropdown.contains(e.target)) return;
        closeDropdown();
    };

    const onViewportChange = (e) => {
        if (!isOpen) return;
        if (e && e.target && dropdown.contains(e.target)) return;
        positionDropdown(wrap, dropdown);
    };

    inputEl.addEventListener('input', onInput);
    inputEl.addEventListener('focus', onFocus);
    inputEl.addEventListener('blur', onBlur);
    inputEl.addEventListener('keydown', onKeyDown);
    dropdown.addEventListener('mousedown', onDropdownMouseDown);
    if (clearBtn) clearBtn.addEventListener('mousedown', onClearClick);
    document.addEventListener('mousedown', onDocPointerDown);
    window.addEventListener('resize', onViewportChange);
    window.addEventListener('scroll', onViewportChange, true);

    updateClearVisibility();

    return {
        getValue() {
            return inputEl.value;
        },
        setValue(nextVal) {
            currentVal = nextVal === null || nextVal === undefined ? '' : String(nextVal);
            inputEl.value = currentVal;
            updateClearVisibility();
        },
        destroy() {
            destroyed = true;
            inputEl.removeEventListener('input', onInput);
            inputEl.removeEventListener('focus', onFocus);
            inputEl.removeEventListener('blur', onBlur);
            inputEl.removeEventListener('keydown', onKeyDown);
            dropdown.removeEventListener('mousedown', onDropdownMouseDown);
            if (clearBtn) clearBtn.removeEventListener('mousedown', onClearClick);
            document.removeEventListener('mousedown', onDocPointerDown);
            window.removeEventListener('resize', onViewportChange);
            window.removeEventListener('scroll', onViewportChange, true);
            dropdown.remove();
        },
    };
}

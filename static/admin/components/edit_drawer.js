import {esc} from '../core/format.js';
import {withCurrentOption} from '../core/enums.js';
import {mountCombobox, mountRelationPicker, RELATION_PRESETS} from './relation_picker.js';
import {mountArtistPicker} from './artist_picker.js';
import {mountJSONViewer} from './json_viewer.js';

export function openEditDrawer({
    title,
    fields = [],
    initial = {},
    wide = false,
    showSkipNormalize = false,
    onSave,
    extraFooterHTML = '',
    onExtraAction,
    readOnly = false,
}) {
    const root = document.getElementById('drawerRoot');
    root.innerHTML = '';

    const backdrop = document.createElement('div');
    backdrop.className = 'drawer-backdrop';

    const formHTML = fields.map((f) => {
        const rawVal = initial[f.name] !== undefined && initial[f.name] !== null ? initial[f.name] : (f.default ?? '');
        const val = (f.type === 'textarea' && rawVal !== null && typeof rawVal === 'object')
            ? JSON.stringify(rawVal, null, 2)
            : rawVal;
        const fullCls = f.full ? 'full' : '';
        const disabledAttr = (readOnly || f.readOnly) ? 'disabled' : '';
        let control = '';
        if (f.type === 'textarea') {
            control = `<textarea class="textarea" name="${esc(f.name)}" rows="${f.rows || 5}" ${disabledAttr}>${esc(val)}</textarea>`;
        } else if (f.type === 'select') {
            const optsList = f.strict
                ? (f.options || [])
                : withCurrentOption(f.options || [], val, { emptyLabel: f.emptyLabel });
            const opts = optsList.map((o) => {
                const selected = String(o.value) === String(val) ? 'selected' : '';
                return `<option value="${esc(o.value)}" ${selected}>${esc(o.label)}</option>`;
            }).join('');
            control = `<select class="select" name="${esc(f.name)}" ${disabledAttr}>${opts}</select>`;
        } else if (f.type === 'relation' || f.type === 'combobox' || f.type === 'artist') {
            control = `<div class="picker-slot" data-picker-field="${esc(f.name)}"></div>`;
        } else if (f.type === 'checkbox') {
            const checked = Boolean(val) ? 'checked' : '';
            control = `<label class="checkbox-inline"><input type="checkbox" name="${esc(f.name)}" ${checked} ${disabledAttr} /> ${esc(f.checkboxLabel || '启用')}</label>`;
        } else {
            const inputType = f.type === 'number' ? 'number' : 'text';
            control = `<input class="input" type="${inputType}" name="${esc(f.name)}" value="${esc(val)}" ${disabledAttr} />`;
        }
        return `
            <div class="form-field ${fullCls}">
                <label>${esc(f.label)}</label>
                ${control}
                ${f.hint ? `<span class="form-hint">${esc(f.hint)}</span>` : ''}
            </div>
        `;
    }).join('');

    const skipHTML = showSkipNormalize && !readOnly
        ? `<div class="form-field full"><label class="checkbox-inline"><input type="checkbox" name="skip_normalize" /> 跳过自动繁简与标点归一（极端排障用）</label></div>`
        : '';

    backdrop.innerHTML = `
        <div class="drawer-panel ${wide ? 'wide' : ''}">
            <div class="drawer-header">
                <h3 class="drawer-title">${esc(title)}</h3>
                <button class="icon-btn" data-act="close" title="关闭">×</button>
            </div>
            <div class="drawer-body">
                <form class="form-grid" id="drawerForm">
                    ${formHTML}
                    ${skipHTML}
                </form>
            </div>
            <div class="drawer-footer">
                ${extraFooterHTML}
                <button class="btn" data-act="close">${readOnly ? '关闭' : '取消'}</button>
                ${readOnly ? '' : '<button class="btn btn-primary" data-act="save">保存修改</button>'}
            </div>
        </div>
    `;

    root.appendChild(backdrop);

    const form = backdrop.querySelector('#drawerForm');
    const pickers = {};

    // 挂载所有关联表选择器与枚举组合框
    fields.forEach((f) => {
        const rawVal = initial[f.name] !== undefined && initial[f.name] !== null ? initial[f.name] : (f.default ?? '');
        const slot = form.querySelector(`[data-picker-field="${CSS.escape(f.name)}"]`);
        if (f.type === 'artist' && slot) {
            pickers[f.name] = mountArtistPicker(slot, {
                name: f.name,
                value: rawVal,
                placeholder: f.placeholder,
                readOnly: readOnly || f.readOnly,
            });
        } else if (f.type === 'relation' && slot) {
            pickers[f.name] = mountRelationPicker(slot, {
                name: f.name,
                relation: f.relation,
                value: rawVal,
                placeholder: f.placeholder,
                readOnly: readOnly || f.readOnly,
                allowClear: f.allowClear !== false,
                allowCustom: Boolean(f.allowCustom),
                onSelect: f.onSelect ? (item, val) => f.onSelect(item, { form, pickers, val }) : undefined,
                onChange: f.onChange ? (val, item) => f.onChange(val, { form, pickers, item }) : undefined,
            });
        } else if (f.type === 'combobox' && slot) {
            pickers[f.name] = mountCombobox(slot, {
                name: f.name,
                options: f.options || [],
                value: rawVal,
                placeholder: f.placeholder,
                readOnly: readOnly || f.readOnly,
                allowClear: f.allowClear !== false,
                onChange: f.onChange ? (val) => f.onChange(val, { form, pickers }) : undefined,
            });
        } else if (f.type === 'select' && f.onChange) {
            const el = form.elements.namedItem(f.name);
            if (el) {
                el.addEventListener('change', () => f.onChange(el.value, { form, pickers }));
            }
        }
    });

    const close = () => {
        Object.values(pickers).forEach((p) => p?.destroy?.());
        backdrop.remove();
    };

    backdrop.addEventListener('click', async (e) => {
        if (e.target === backdrop) { close(); return; }
        const btn = e.target.closest('[data-act]');
        if (!btn) return;
        const act = btn.dataset.act;
        if (act === 'close') { close(); return; }
        if (act === 'save' && onSave) {
            const payload = {};
            fields.forEach((f) => {
                if (f.readOnly) return;
                const el = form.elements.namedItem(f.name);
                if (!el) return;
                if (f.type === 'checkbox') {
                    payload[f.name] = el.checked;
                } else if (f.type === 'relation' || f.type === 'artist') {
                    const preset = RELATION_PRESETS[f.relation];
                    const isNum = f.valueType === 'number' || (f.valueType !== 'string' && preset?.valueType === 'number');
                    payload[f.name] = isNum ? (el.value === '' ? 0 : Number(el.value)) : el.value;
                } else if (f.type === 'number' || f.valueType === 'number') {
                    payload[f.name] = el.value === '' ? 0 : Number(el.value);
                } else {
                    payload[f.name] = el.value;
                }
            });
            if (showSkipNormalize) {
                const skipEl = form.elements.namedItem('skip_normalize');
                if (skipEl && skipEl.checked) payload.skip_normalize = true;
            }
            btn.disabled = true;
            try {
                await onSave(payload);
                close();
            } finally {
                btn.disabled = false;
            }
        } else if (onExtraAction) {
            onExtraAction(act, close);
        }
    });
}

export function openJSONDrawer({title, data, expandDepth, defaultMode}) {
    const root = document.getElementById('drawerRoot');
    root.innerHTML = '';
    const backdrop = document.createElement('div');
    backdrop.className = 'drawer-backdrop';
    backdrop.innerHTML = `
        <div class="drawer-panel wide">
            <div class="drawer-header">
                <h3 class="drawer-title">${esc(title)}</h3>
                <button class="icon-btn" data-act="close">×</button>
            </div>
            <div class="drawer-body" data-json-viewer-host></div>
            <div class="drawer-footer">
                <button class="btn" data-act="close">关闭</button>
            </div>
        </div>
    `;
    const host = backdrop.querySelector('[data-json-viewer-host]');
    mountJSONViewer(host, data, {expandDepth, defaultMode});
    backdrop.addEventListener('click', (e) => {
        if (e.target === backdrop || e.target.closest('[data-act="close"]')) backdrop.remove();
    });
    root.appendChild(backdrop);
}

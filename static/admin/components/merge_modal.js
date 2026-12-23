import { api } from '../core/api.js';
import { esc } from '../core/format.js';
import { showToast } from './toast.js';
import { mountRelationPicker } from './relation_picker.js';

export function openMergeModal({ title, endpoint, defaultSourceId = '', label = 'ID', entityType = '', onMerged }) {
    const root = document.getElementById('modalRoot');
    const backdrop = document.createElement('div');
    backdrop.className = 'modal-backdrop';
    const usePicker = Boolean(entityType);
    backdrop.innerHTML = `
        <div class="modal-box">
            <div class="modal-header">
                <h3 class="drawer-title">${esc(title)}</h3>
                <button class="icon-btn" data-act="close">×</button>
            </div>
            <div class="modal-body">
                <p class="form-hint" style="margin-top:0;">安全合并严格遵守“只改不删”红线：源记录保留并将播放数归零，全部关联数据事务迁移至目标记录。</p>
                <div class="form-grid" style="margin-bottom:12px;">
                    <div class="form-field">
                        <label>源 ${esc(label)}（被合并方）</label>
                        ${usePicker
                            ? '<div class="picker-slot" id="mergeSourceSlot"></div>'
                            : `<input class="input" type="number" id="mergeSourceId" value="${esc(defaultSourceId)}" placeholder="输入源 ID" />`}
                    </div>
                    <div class="form-field">
                        <label>目标 ${esc(label)}（保留权威方）</label>
                        ${usePicker
                            ? '<div class="picker-slot" id="mergeTargetSlot"></div>'
                            : '<input class="input" type="number" id="mergeTargetId" placeholder="输入目标 ID" />'}
                    </div>
                </div>
                <div id="mergePreviewArea"></div>
            </div>
            <div class="modal-footer">
                <button class="btn" data-act="close">取消</button>
                <button class="btn" data-act="preview">预演 Dry-Run</button>
                <button class="btn btn-danger" data-act="execute" disabled>确认执行合并</button>
            </div>
        </div>
    `;

    root.appendChild(backdrop);

    let sourcePicker = null;
    let targetPicker = null;
    if (usePicker) {
        sourcePicker = mountRelationPicker(backdrop.querySelector('#mergeSourceSlot'), {
            id: 'mergeSourceId',
            relation: entityType,
            value: defaultSourceId,
            placeholder: '搜索被合并的源记录...',
        });
        targetPicker = mountRelationPicker(backdrop.querySelector('#mergeTargetSlot'), {
            id: 'mergeTargetId',
            relation: entityType,
            value: '',
            placeholder: '搜索要保留的目标权威记录...',
        });
    }

    const close = () => {
        sourcePicker?.destroy?.();
        targetPicker?.destroy?.();
        backdrop.remove();
    };
    const previewArea = backdrop.querySelector('#mergePreviewArea');
    const execBtn = backdrop.querySelector('[data-act="execute"]');

    backdrop.addEventListener('click', async (e) => {
        if (e.target === backdrop) { close(); return; }
        const act = e.target.closest('[data-act]')?.dataset.act;
        if (!act) return;
        if (act === 'close') { close(); return; }

        const sourceId = Number(backdrop.querySelector('#mergeSourceId').value);
        const targetId = Number(backdrop.querySelector('#mergeTargetId').value);
        if (!sourceId || !targetId || sourceId === targetId) {
            showToast('请填写不同的源 ID 和目标 ID', 'warn');
            return;
        }

        if (act === 'preview') {
            try {
                const report = await api.post(endpoint, { source_id: sourceId, target_id: targetId, dry_run: true });
                previewArea.innerHTML = `<pre class="diff-preview">${esc(JSON.stringify(report, null, 2))}</pre>`;
                execBtn.disabled = false;
                showToast('预演完成，请确认影响行数后执行', 'ok');
            } catch { /* handled */ }
        } else if (act === 'execute') {
            execBtn.disabled = true;
            try {
                const report = await api.post(endpoint, { source_id: sourceId, target_id: targetId, dry_run: false });
                showToast('安全合并执行成功', 'ok');
                close();
                if (onMerged) onMerged(report);
            } catch {
                execBtn.disabled = false;
            }
        }
    });
}

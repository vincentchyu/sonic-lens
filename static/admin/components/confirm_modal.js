import { esc } from '../core/format.js';

export function confirmAction({ title = '确认操作', message = '', confirmText = '确认执行', danger = false }) {
    return new Promise((resolve) => {
        const root = document.getElementById('modalRoot');
        const backdrop = document.createElement('div');
        backdrop.className = 'modal-backdrop';
        backdrop.innerHTML = `
            <div class="modal-box">
                <div class="modal-header">
                    <h3 class="drawer-title">${esc(title)}</h3>
                    <button class="icon-btn" data-act="cancel">×</button>
                </div>
                <div class="modal-body">${message}</div>
                <div class="modal-footer">
                    <button class="btn" data-act="cancel">取消</button>
                    <button class="btn ${danger ? 'btn-danger' : 'btn-primary'}" data-act="ok">${esc(confirmText)}</button>
                </div>
            </div>
        `;
        const close = (result) => {
            backdrop.remove();
            resolve(result);
        };
        backdrop.addEventListener('click', (e) => {
            const act = e.target.closest('[data-act]')?.dataset.act;
            if (act === 'ok') close(true);
            else if (act === 'cancel' || e.target === backdrop) close(false);
        });
        root.appendChild(backdrop);
    });
}

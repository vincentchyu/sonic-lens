import { esc, fmtNum } from '../core/format.js';

export function renderDataTable({
    container,
    columns = [],
    rows = [],
    total = 0,
    limit = 50,
    offset = 0,
    sortBy = '',
    sortOrder = 'desc',
    selectable = false,
    selectedIds = new Set(),
    onPageChange,
    onSortChange,
    onSelectionChange,
    onRowAction,
    onChipFilter,
    rowKey = 'id',
}) {
    const startIdx = total === 0 ? 0 : offset + 1;
    const endIdx = Math.min(offset + rows.length, total);

    const headCells = [
        selectable ? `<th style="width:32px;"><input type="checkbox" data-act="select-all" ${rows.length > 0 && rows.every((r) => selectedIds.has(r[rowKey])) ? 'checked' : ''} /></th>` : '',
        ...columns.map((c) => {
            const sortCls = c.sortable ? 'sortable' : '';
            const arrow = sortBy === c.key ? (sortOrder === 'asc' ? ' ▲' : ' ▼') : '';
            return `<th class="${sortCls}" data-sort="${c.sortable ? esc(c.key) : ''}" style="${c.width ? `width:${c.width}` : ''}">${esc(c.label)}${arrow}</th>`;
        }),
    ].join('');

    const bodyRows = rows.length === 0
        ? `<tr><td colspan="${columns.length + (selectable ? 1 : 0)}" class="empty-state">暂无匹配记录</td></tr>`
        : rows.map((row) => {
            const id = row[rowKey];
            const checkCell = selectable
                ? `<td><input type="checkbox" data-select-id="${esc(id)}" ${selectedIds.has(id) ? 'checked' : ''} /></td>`
                : '';
            const cells = columns.map((c) => {
                const content = c.render ? c.render(row) : esc(row[c.key] ?? '');
                const cls = c.cls || '';
                return `<td class="${cls}">${content}</td>`;
            }).join('');
            return `<tr data-row-id="${esc(id)}">${checkCell}${cells}</tr>`;
        }).join('');

    container.innerHTML = `
        <div class="table-wrap">
            <table class="data-table">
                <thead><tr>${headCells}</tr></thead>
                <tbody>${bodyRows}</tbody>
            </table>
        </div>
        <div class="pagination-bar">
            <div>显示 <strong>${fmtNum(startIdx)}-${fmtNum(endIdx)}</strong> / 共 <strong>${fmtNum(total)}</strong> 条</div>
            <div class="pagination-controls">
                <button class="btn btn-sm" data-act="prev" ${offset <= 0 ? 'disabled' : ''}>上一页</button>
                <button class="btn btn-sm" data-act="next" ${offset + limit >= total ? 'disabled' : ''}>下一页</button>
            </div>
        </div>
    `;

    container.onclick = (e) => {
        const th = e.target.closest('th[data-sort]');
        if (th && th.dataset.sort && onSortChange) {
            const nextOrder = sortBy === th.dataset.sort && sortOrder === 'desc' ? 'asc' : 'desc';
            onSortChange(th.dataset.sort, nextOrder);
            return;
        }
        const actBtn = e.target.closest('[data-act]');
        if (actBtn) {
            const act = actBtn.dataset.act;
            if (act === 'prev' && onPageChange) onPageChange(Math.max(0, offset - limit));
            else if (act === 'next' && onPageChange) onPageChange(offset + limit);
            return;
        }
        const chipBtn = e.target.closest('[data-filter-key]');
        if (chipBtn && onChipFilter) {
            onChipFilter(chipBtn.dataset.filterKey, chipBtn.dataset.filterVal ?? '');
            return;
        }
        const rowBtn = e.target.closest('[data-row-action]');
        if (rowBtn && onRowAction) {
            const tr = rowBtn.closest('tr[data-row-id]');
            const rawId = tr ? tr.dataset.rowId : '';
            const row = rows.find((r) => String(r[rowKey]) === String(rawId));
            onRowAction(rowBtn.dataset.rowAction, row);
        }
    };

    if (selectable && onSelectionChange) {
        const syncHeaderCheckbox = () => {
            const headBox = container.querySelector('input[data-act="select-all"]');
            if (!headBox) return;
            const selectedCount = rows.filter((r) => selectedIds.has(r[rowKey])).length;
            headBox.checked = rows.length > 0 && selectedCount === rows.length;
            headBox.indeterminate = selectedCount > 0 && selectedCount < rows.length;
        };

        syncHeaderCheckbox();

        container.onchange = (e) => {
            if (e.target.dataset.act === 'select-all') {
                const checked = Boolean(e.target.checked);
                rows.forEach((r) => {
                    if (checked) selectedIds.add(r[rowKey]);
                    else selectedIds.delete(r[rowKey]);
                });
                container.querySelectorAll('input[data-select-id]').forEach((box) => {
                    box.checked = checked;
                });
                e.target.indeterminate = false;
                onSelectionChange(selectedIds);
            } else if (e.target.dataset.selectId !== undefined) {
                const raw = e.target.dataset.selectId;
                const matched = rows.find((r) => String(r[rowKey]) === raw);
                const keyVal = matched ? matched[rowKey] : raw;
                if (e.target.checked) selectedIds.add(keyVal);
                else selectedIds.delete(keyVal);
                syncHeaderCheckbox();
                onSelectionChange(selectedIds);
            }
        };
    }
}

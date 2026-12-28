import {esc, fmtNum} from '../core/format.js';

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
                                    footerActionsHtml = '',
                                    onFooterAction,
                                    stickyFooter = true,
}) {
    const startIdx = total === 0 ? 0 : offset + 1;
    const endIdx = Math.min(offset + rows.length, total);
    const allSelected = rows.length > 0 && rows.every((r) => selectedIds.has(r[rowKey]));
    // 全站统一置底贴边布局：所有列表页的数据区内部滚动、分页栏收口贴底；
    // 仅当调用方显式传入 stickyFooter: false（如嵌在小面板内的只读表格）时才退回普通流式分页条。
    const useStickyFooter = stickyFooter;

    // 计算页码窗口：当前页高亮可直达，最多展示 7 个页码，首尾用省略号收拢，与常见的分页器交互一致。
    const totalPages = Math.max(1, Math.ceil(total / limit));
    const currentPage = Math.floor(offset / limit) + 1;
    const buildPageItems = () => {
        if (totalPages <= 7) {
            return Array.from({ length: totalPages }, (_, i) => i + 1);
        }
        const items = new Set([1, totalPages, currentPage]);
        if (currentPage - 1 > 1) items.add(currentPage - 1);
        if (currentPage + 1 < totalPages) items.add(currentPage + 1);
        const sorted = [...items].sort((a, b) => a - b);
        const result = [];
        let prev = 0;
        for (const p of sorted) {
            if (prev && p - prev > 1) result.push('…');
            result.push(p);
            prev = p;
        }
        return result;
    };
    const pageItemsHtml = buildPageItems().map((p) => {
        if (p === '…') return `<span class="pagination-ellipsis">…</span>`;
        return `<button class="btn btn-sm ${p === currentPage ? 'btn-primary' : ''}" data-page="${p}" ${p === currentPage ? 'aria-current="page"' : ''}>${p}</button>`;
    }).join('');

    const headCells = [
        selectable ? `<th style="width:32px;"><input type="checkbox" data-act="select-all" ${allSelected ? 'checked' : ''} /></th>` : '',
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
        <div class="table-wrap${useStickyFooter ? ' table-wrap-scroll' : ''}">
            <table class="data-table">
                <thead><tr>${headCells}</tr></thead>
                <tbody>${bodyRows}</tbody>
            </table>
        </div>
        <div class="pagination-bar${useStickyFooter ? ' pagination-bar-sticky' : ''}">
            <div class="pagination-meta">
                ${selectable ? `<label class="checkbox-inline pagination-select-all"><input type="checkbox" data-act="select-all" ${allSelected ? 'checked' : ''} /> 全选本页</label>` : ''}
                <span>显示 <strong>${fmtNum(startIdx)}-${fmtNum(endIdx)}</strong> / 共 <strong>${fmtNum(total)}</strong> 条</span>
            </div>
            <div class="pagination-actions">
                ${footerActionsHtml ? `<div class="pagination-bulk-actions">${footerActionsHtml}</div>` : ''}
                <div class="pagination-controls">
                    ${totalPages > 1 ? pageItemsHtml : ''}
                    <button class="btn btn-sm" data-act="prev" ${offset <= 0 ? 'disabled' : ''}>上一页</button>
                    <button class="btn btn-sm" data-act="next" ${offset + limit >= total ? 'disabled' : ''}>下一页</button>
                </div>
            </div>
        </div>
    `;

    // 置底贴边布局：页面容器（.console-content）收口为 flex 纵向布局，
    // 表格宿主（container）作为可伸长的中间段，数据区 flex:1 内部滚动，
    // 分页栏自然收口在容器可视区底边，不依赖 JS 逐像素计算高度。
    // 宿主可能嵌在面板/标签页容器内（如艺术家资料页、音眸任务监控页），
    // 此时从宿主向上逐级标记中间层为弹性伸展段；遇到面板等普通块级元素
    // 会中断下放（面板内部保持自然文档流），此时宿主自身占满面板剩余高度。
    // 仅当宿主处于当前可见分支时才接管布局并清理旧标记，避免隐藏 Tab 的
    // 并发预拉取或迟到响应清掉可见 Tab 的置底弹性类名。
    if (useStickyFooter) {
        const cc = container.closest('.console-content');
        const isHidden = container.offsetParent === null || Boolean(container.closest('[hidden]'));
        if (cc && !isHidden) {
            cc.querySelectorAll('.table-host-fill').forEach((el) => el.classList.remove('table-host-fill'));
            cc.classList.add('console-content-fill');
            container.classList.add('table-host-fill');
            let node = container;
            while (node && node !== cc) {
                const parent = node.parentElement;
                if (!parent || parent === cc) break;
                if (parent.classList.contains('panel')) break;
                parent.classList.add('table-host-fill');
                node = parent;
            }
        }
    }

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
        const pageBtn = e.target.closest('[data-page]');
        if (pageBtn && onPageChange) {
            const page = Number(pageBtn.dataset.page);
            const targetOffset = (page - 1) * limit;
            if (targetOffset !== offset) onPageChange(targetOffset);
            return;
        }
        const chipBtn = e.target.closest('[data-filter-key]');
        if (chipBtn && onChipFilter) {
            onChipFilter(chipBtn.dataset.filterKey, chipBtn.dataset.filterVal ?? '');
            return;
        }
        const footerBtn = e.target.closest('[data-footer-action]');
        if (footerBtn && onFooterAction) {
            onFooterAction(footerBtn.dataset.footerAction, footerBtn);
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
        const syncSelectAllCheckboxes = () => {
            const boxes = container.querySelectorAll('input[data-act="select-all"]');
            if (!boxes.length) return;
            const selectedCount = rows.filter((r) => selectedIds.has(r[rowKey])).length;
            const checked = rows.length > 0 && selectedCount === rows.length;
            const indeterminate = selectedCount > 0 && selectedCount < rows.length;
            boxes.forEach((box) => {
                box.checked = checked;
                box.indeterminate = indeterminate;
            });
        };

        syncSelectAllCheckboxes();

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
                syncSelectAllCheckboxes();
                onSelectionChange(selectedIds);
            } else if (e.target.dataset.selectId !== undefined) {
                const raw = e.target.dataset.selectId;
                const matched = rows.find((r) => String(r[rowKey]) === raw);
                const keyVal = matched ? matched[rowKey] : raw;
                if (e.target.checked) selectedIds.add(keyVal);
                else selectedIds.delete(keyVal);
                syncSelectAllCheckboxes();
                onSelectionChange(selectedIds);
            }
        };
    }
}

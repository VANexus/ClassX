import { jsx as _jsx, jsxs as _jsxs } from "react/jsx-runtime";
import { flexRender, rowSortingFeature, tableFeatures, useTable, } from '@tanstack/react-table';
import { useState } from 'react';
const features = tableFeatures({ rowSortingFeature });
export function DataTable({ data, columns, emptyText = '暂无数据', onRowClick, className, }) {
    const [sorting, setSorting] = useState([]);
    const table = useTable({
        features,
        data,
        columns,
        state: { sorting },
        onSortingChange: setSorting,
    });
    if (data.length === 0) {
        return (_jsx("div", { className: "rounded-md border border-[var(--border-subtle)] px-3 py-6 text-center text-dense text-[var(--text-tertiary)]", children: emptyText }));
    }
    return (_jsx("div", { className: `overflow-x-auto rounded-md border border-[var(--border-subtle)] ${className ?? ''}`, children: _jsxs("table", { className: "w-full border-collapse text-left text-dense", children: [_jsx("thead", { className: "border-b border-[var(--border-subtle)] bg-[var(--surface-inset)] text-meta text-[var(--text-tertiary)]", children: table.getHeaderGroups().map((hg) => (_jsx("tr", { children: hg.headers.map((header) => (_jsx("th", { onClick: header.column.getToggleSortingHandler(), className: "cursor-pointer select-none px-3 py-2 font-medium", children: header.isPlaceholder
                                ? null
                                : flexRender(header.column.columnDef.header, header.getContext()) }, header.id))) }, hg.id))) }), _jsx("tbody", { className: "divide-y divide-[var(--border-subtle)]", children: table.getRowModel().rows.map((row) => (_jsx("tr", { onClick: onRowClick ? () => onRowClick(row.original) : undefined, className: onRowClick ? 'cursor-pointer hover:bg-[var(--surface-elevated)]' : undefined, children: row.getAllCells().map((cell) => (_jsx("td", { className: "px-3 py-2 text-[var(--text-secondary)]", children: flexRender(cell.column.columnDef.cell, cell.getContext()) }, cell.id))) }, row.id))) })] }) }));
}
//# sourceMappingURL=data-table.js.map
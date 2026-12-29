import { jsx as _jsx } from "react/jsx-runtime";
import { cn } from '../index.js';
/**
 * 数据表。故意不加 shadcn 的 overflow-x-auto 外壳：外层页面已有滚动容器，
 * 多一层会让 sticky 表头失去参照，表头会随页面滚走。
 */
export const Table = ({ children, className, }) => (_jsx("table", { "data-slot": "table", className: cn('w-full border-collapse text-left text-dense tabular-nums', className), children: children }));
export const TableHeader = ({ children, sticky = false, className, }) => (_jsx("thead", { className: cn('bg-[var(--surface-inset)] text-meta font-medium text-[var(--text-tertiary)]', sticky && 'sticky top-0 z-[var(--z-sticky)]', className), children: children }));
export const TableBody = ({ children, className, }) => _jsx("tbody", { className: cn('divide-y divide-[var(--border-subtle)]', className), children: children });
export const TableRow = ({ children, className, interactive = false, ...rest }) => (_jsx("tr", { "data-slot": "table-row", className: cn(interactive &&
        'cursor-default transition-colors duration-[var(--dur-fast)] hover:bg-[var(--surface-elevated)] focus-visible:bg-[var(--surface-elevated)] focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-[var(--focus-ring)]', className), ...rest, children: children }));
export const TableHead = ({ children, align = 'left', className }) => (_jsx("th", { scope: "col", className: cn('whitespace-nowrap px-3 py-2.5 font-medium', align === 'right' ? 'text-right' : 'text-left', className), children: children }));
export const TableCell = ({ children, align = 'left', mono = false, muted = false, className }) => (_jsx("td", { className: cn('px-3 py-2.5 align-top', align === 'right' ? 'text-right' : 'text-left', mono && 'font-mono-code tabular-nums', muted ? 'text-[var(--text-tertiary)]' : 'text-[var(--text-secondary)]', className), children: children }));
//# sourceMappingURL=data.js.map
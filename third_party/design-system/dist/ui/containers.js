import { jsx as _jsx, jsxs as _jsxs } from "react/jsx-runtime";
import { cn } from '../index.js';
export const Surface = ({ padding = 'md', interactive = false, className, children, ...rest }) => (_jsx("div", { "data-slot": "card", className: cn('surface-card', padding === 'sm' ? 'p-3' : padding === 'md' ? 'p-4' : '', interactive &&
        'cursor-default transition-colors duration-[var(--dur-fast)] hover:border-[var(--border-strong)]', className), ...rest, children: children }));
/**
 * 折叠容器。内容常驻 DOM，用 grid 行轨道 0fr ↔ 1fr 过渡高度，
 * 避免条件渲染造成的突现突隐；收起时对辅助技术和指针一并隐藏。
 */
export const Collapse = ({ open, children, className, contentClassName }) => (_jsx("div", { "data-slot": "collapse", "data-open": open ? 'true' : 'false', className: cn('collapse-rows', className), children: _jsx("div", { "aria-hidden": !open, inert: !open, className: cn('min-h-0 overflow-hidden', !open && 'pointer-events-none'), children: _jsx("div", { className: contentClassName, children: children }) }) }));
/**
 * 页面标题栏。所有空间共用同一套字号、字距与描述宽度，
 * 避免每个页面各写一份 `text-title` + `tracking-*`。
 */
export const PageHeader = ({ title, description, badges, actions, className }) => (_jsxs("header", { className: cn('flex flex-wrap items-start justify-between gap-3', className), children: [_jsxs("div", { className: "min-w-0", children: [_jsxs("div", { className: "flex flex-wrap items-center gap-2", children: [_jsx("h1", { className: "text-title font-semibold tracking-[-0.01em] text-[var(--text-primary)]", children: title }), badges] }), description ? (_jsx("p", { className: "mt-1 max-w-[62ch] text-dense leading-relaxed text-pretty text-[var(--text-tertiary)]", children: description })) : null] }), actions ? _jsx("div", { className: "flex shrink-0 items-center gap-2", children: actions }) : null] }));
const DeltaText = ({ value, unit = '', convention = 'cn', }) => {
    if (!Number.isFinite(value) || Math.abs(value) < 1e-9) {
        return _jsx("span", { className: "meta", children: "\u2014" });
    }
    const up = value > 0;
    const isRed = convention === 'mono' ? false : (convention === 'cn' && up) || (convention === 'intl' && !up);
    return (_jsxs("span", { className: cn('font-mono-code text-dense tabular-nums', convention === 'mono'
            ? 'text-[var(--text-secondary)]'
            : isRed
                ? 'text-[var(--danger-ink)]'
                : 'text-[var(--ok-ink)]'), children: [up ? '▲' : '▼', " ", up ? '+' : '−', Math.abs(value).toFixed(2), unit] }));
};
export const Metric = ({ label, value, subtext, delta, className }) => (_jsxs("div", { "data-slot": "metric", className: cn('rounded-lg border border-[var(--border-subtle)] bg-[var(--surface-inset)] p-3', className), children: [_jsx("div", { className: "text-meta leading-tight text-[var(--text-tertiary)]", children: label }), _jsxs("div", { className: "mt-1.5 flex items-baseline gap-2", children: [_jsx("span", { className: "text-subtitle font-semibold leading-none tabular-nums text-[var(--text-primary)]", children: value }), delta ? _jsx(DeltaText, { value: delta.value, unit: delta.unit, convention: delta.convention }) : null] }), subtext ? (_jsx("div", { className: "mt-1.5 text-meta leading-snug text-[var(--text-secondary)]", children: subtext })) : null] }));
export const EmptyState = ({ icon, title, description, action, className }) => (_jsxs("div", { "data-slot": "empty-state", className: cn('flex flex-col items-center justify-center px-6 py-10 text-center', className), children: [icon ? _jsx("div", { className: "mb-3 text-[var(--text-tertiary)]", children: icon }) : null, _jsx("div", { className: "text-body font-medium text-balance text-[var(--text-primary)]", children: title }), description ? (_jsx("div", { className: "mt-1.5 max-w-[48ch] text-dense leading-relaxed text-pretty text-[var(--text-tertiary)]", children: description })) : null, action ? _jsx("div", { className: "mt-4", children: action }) : null] }));
//# sourceMappingURL=containers.js.map
import { jsx as _jsx, jsxs as _jsxs } from "react/jsx-runtime";
import { ContextMenu as RContextMenu, Dialog as RDialog, DropdownMenu as RDropdownMenu, HoverCard as RHoverCard, Popover as RPopover, Tooltip as RTooltip, } from 'radix-ui';
import { cn } from '../index.js';
import { IconButton } from './feedback.js';
/**
 * 浮层。焦点陷阱、Esc、滚动锁、aria-modal 全部由 Radix 负责。
 * 动效只做遮罩淡入与侧板滑入，尊重 prefers-reduced-motion。
 */
export const Dialog = RDialog.Root;
export const DialogTrigger = RDialog.Trigger;
export const DialogClose = RDialog.Close;
const SCRIM = 'fixed inset-0 z-[var(--z-overlay)] bg-[var(--surface-scrim)] ' +
    'data-[state=open]:animate-in data-[state=open]:fade-in-0 ' +
    'data-[state=closed]:animate-out data-[state=closed]:fade-out-0';
export const DialogContent = ({ children, className, ariaLabel, width = 'max-w-lg', variant = 'center', dismissible = true }) => (_jsxs(RDialog.Portal, { children: [variant === 'center' ? _jsx(RDialog.Overlay, { className: SCRIM }) : null, _jsx(RDialog.Content, { "data-slot": "dialog-content", "aria-modal": "true", ...(ariaLabel ? { 'aria-label': ariaLabel } : {}), onEscapeKeyDown: dismissible ? undefined : (e) => e.preventDefault(), onPointerDownOutside: dismissible ? undefined : (e) => e.preventDefault(), className: cn('fixed z-[var(--z-modal)] bg-[var(--surface-overlay)] focus:outline-none', variant === 'center'
                ? 'data-[state=open]:animate-in data-[state=open]:fade-in-0 data-[state=open]:zoom-in-95 left-1/2 top-1/2 max-h-[calc(100dvh-3rem)] w-[calc(100vw-2rem)] -translate-x-1/2 -translate-y-1/2 overflow-y-auto overscroll-contain rounded-xl border border-[var(--border-strong)] shadow-[var(--shadow-e3)]'
                : 'inset-0 overflow-y-auto bg-[var(--surface-sunken)]', variant === 'center' ? width : '', className), children: children })] }));
/** 首次启动等必须可读的对话框标题。 */
export const DialogHiddenTitle = ({ children }) => (_jsx(RDialog.Title, { className: "sr-only", children: children }));
export const DialogTitle = ({ children, className, }) => (_jsx(RDialog.Title, { className: cn('text-subtitle font-semibold text-[var(--text-primary)]', className), children: children }));
export const DialogDescription = ({ children, className, }) => (_jsx(RDialog.Description, { className: cn('text-dense leading-relaxed text-[var(--text-tertiary)]', className), children: children }));
/** 右侧滑出面板：证据溯源、详情检查用。关闭后焦点自动回到触发元素。 */
export const Popover = RPopover.Root;
export const PopoverTrigger = RPopover.Trigger;
export const PopoverAnchor = RPopover.Anchor;
/** 就地气泡：用于证据编号这类「不离开当前上下文」的轻量展开。 */
export const PopoverContent = ({ children, className, side = 'top', align = 'start', sideOffset = 6 }) => (_jsx(RPopover.Portal, { children: _jsx(RPopover.Content, { side: side, align: align, sideOffset: sideOffset, className: cn('z-[var(--z-modal)] w-64 origin-[var(--radix-popover-content-transform-origin)] rounded-lg border border-[var(--border-strong)] bg-[var(--surface-overlay)] p-2.5 text-[var(--text-primary)] shadow-[var(--shadow-e3)] outline-none', 'data-[state=open]:animate-in data-[state=open]:fade-in-0 data-[state=open]:zoom-in-95', 'data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=closed]:zoom-out-95', 'data-[side=bottom]:data-[state=open]:slide-in-from-top-1', 'data-[side=top]:data-[state=open]:slide-in-from-bottom-1', className), children: children }) }));
/**
 * HoverCard —— 悬停即就地展开的富信息卡（如证据溯源）。
 * 打开/关闭用与弹出面板一致的轻量显影，尊重 prefers-reduced-motion。
 */
export const HoverCard = RHoverCard.Root;
export const HoverCardTrigger = RHoverCard.Trigger;
export const HoverCardContent = ({ children, className, side = 'top', align = 'start', sideOffset = 6 }) => (_jsx(RHoverCard.Portal, { children: _jsx(RHoverCard.Content, { side: side, align: align, sideOffset: sideOffset, className: cn('z-[var(--z-modal)] w-64 origin-[var(--radix-hover-card-content-transform-origin)] rounded-lg border border-[var(--border-strong)] bg-[var(--surface-overlay)] p-2.5 text-[var(--text-primary)] shadow-[var(--shadow-e3)] outline-none', 'data-[state=open]:animate-in data-[state=open]:fade-in-0 data-[state=open]:zoom-in-95 data-[state=open]:slide-in-from-bottom-1', 'data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=closed]:zoom-out-95', 'data-[side=bottom]:data-[state=open]:slide-in-from-top-1', className), children: children }) }));
export const Sheet = ({ open, onOpenChange, title, description, children, footer, width = 'w-[min(30rem,94vw)]' }) => (_jsx(RDialog.Root, { open: open, onOpenChange: onOpenChange, children: _jsxs(RDialog.Portal, { children: [_jsx(RDialog.Overlay, { className: SCRIM }), _jsxs(RDialog.Content, { "data-slot": "sheet", "aria-modal": "true", className: cn('fixed inset-y-0 right-0 z-[var(--z-modal)] flex flex-col border-l border-[var(--border-strong)]', 'bg-[var(--surface-overlay)] shadow-[var(--shadow-e3)] focus:outline-none', 'data-[state=open]:animate-in data-[state=open]:slide-in-from-right data-[state=open]:duration-200', width), children: [_jsxs("header", { className: "flex shrink-0 items-start justify-between gap-3 border-b border-[var(--border-subtle)] px-4 py-3", children: [_jsxs("div", { className: "min-w-0", children: [_jsx(RDialog.Title, { className: "truncate text-body font-semibold text-[var(--text-primary)]", children: title }), description ? (_jsx(RDialog.Description, { className: "mt-0.5 text-meta text-[var(--text-tertiary)]", children: description })) : null] }), _jsx(RDialog.Close, { asChild: true, children: _jsx(IconButton, { label: "\u5173\u95ED", children: _jsx("svg", { viewBox: "0 0 16 16", className: "size-4", fill: "none", stroke: "currentColor", strokeWidth: "1.5", children: _jsx("path", { d: "M4 4l8 8M12 4l-8 8", strokeLinecap: "round" }) }) }) })] }), _jsx("div", { className: "min-h-0 flex-1 overflow-y-auto overscroll-contain px-4 py-4", children: children }), footer ? (_jsx("footer", { className: "shrink-0 border-t border-[var(--border-subtle)] px-4 py-3", children: footer })) : null] })] }) }));
// ---------------------------------------------------------------------------
// Tooltip —— 只给图标按钮和缩写补全名，不重复可见文案
// ---------------------------------------------------------------------------
export const TooltipProvider = ({ children }) => (_jsx(RTooltip.Provider, { delayDuration: 400, skipDelayDuration: 200, children: children }));
export const Tooltip = ({ content, children, side = 'bottom' }) => (_jsxs(RTooltip.Root, { children: [_jsx(RTooltip.Trigger, { asChild: true, children: children }), _jsx(RTooltip.Portal, { children: _jsxs(RTooltip.Content, { side: side, sideOffset: 6, className: cn('z-[var(--z-toast)] max-w-[44ch] rounded-md border border-[var(--border-default)]', 'bg-[var(--surface-overlay)] px-2.5 py-1.5 text-dense leading-snug text-[var(--text-primary)]', 'shadow-[var(--shadow-e2)] data-[state=delayed-open]:animate-in data-[state=delayed-open]:fade-in-0'), children: [content, _jsx(RTooltip.Arrow, { className: "fill-[var(--surface-overlay)]" })] }) })] }));
// ---------------------------------------------------------------------------
// DropdownMenu —— 之前缺失，现在补齐（菜单项、分隔、快捷键提示）
// ---------------------------------------------------------------------------
export const DropdownMenu = RDropdownMenu.Root;
export const DropdownMenuTrigger = RDropdownMenu.Trigger;
export const DropdownMenuContent = ({ children, align = 'end', className }) => (_jsx(RDropdownMenu.Portal, { children: _jsx(RDropdownMenu.Content, { align: align, sideOffset: 6, className: cn('z-[var(--z-modal)] min-w-44 overflow-hidden rounded-lg border border-[var(--border-default)]', 'bg-[var(--surface-overlay)] p-1 shadow-[var(--shadow-e3)]', 'data-[state=open]:animate-in data-[state=open]:fade-in-0 data-[state=open]:zoom-in-95', className), children: children }) }));
export const DropdownMenuItem = ({ children, onSelect, disabled, destructive, className }) => (_jsx(RDropdownMenu.Item, { onSelect: onSelect, disabled: disabled, className: cn('flex cursor-default select-none items-center gap-2 rounded-md px-2.5 py-2 text-body outline-none', 'data-[highlighted]:bg-[var(--surface-elevated)] data-[highlighted]:text-[var(--text-primary)]', 'data-[disabled]:pointer-events-none data-[disabled]:opacity-45', destructive
        ? 'text-[var(--danger-ink)] data-[highlighted]:bg-[var(--danger-tint)]'
        : 'text-[var(--text-secondary)]', className), children: children }));
export const DropdownMenuSeparator = () => (_jsx(RDropdownMenu.Separator, { className: "-mx-1 my-1 h-px bg-[var(--border-subtle)]" }));
// ---------------------------------------------------------------------------
// ContextMenu —— 桌面端右键菜单，与 DropdownMenu 同一视觉口径
// ---------------------------------------------------------------------------
export const ContextMenu = RContextMenu.Root;
export const ContextMenuTrigger = RContextMenu.Trigger;
export const ContextMenuContent = ({ children, className }) => (_jsx(RContextMenu.Portal, { children: _jsx(RContextMenu.Content, { className: cn('z-[var(--z-modal)] min-w-44 overflow-hidden rounded-lg border border-[var(--border-default)]', 'bg-[var(--surface-overlay)] p-1 shadow-[var(--shadow-e3)]', 'data-[state=open]:animate-in data-[state=open]:fade-in-0 data-[state=open]:zoom-in-95', className), children: children }) }));
export const ContextMenuItem = ({ children, onSelect, disabled, className }) => (_jsx(RContextMenu.Item, { onSelect: onSelect, disabled: disabled, className: cn('flex cursor-default select-none items-center gap-2 rounded-md px-2.5 py-2 text-body outline-none', 'text-[var(--text-secondary)]', 'data-[highlighted]:bg-[var(--surface-elevated)] data-[highlighted]:text-[var(--text-primary)]', 'data-[disabled]:pointer-events-none data-[disabled]:opacity-45', className), children: children }));
export const ContextMenuSeparator = () => (_jsx(RContextMenu.Separator, { className: "-mx-1 my-1 h-px bg-[var(--border-subtle)]" }));
//# sourceMappingURL=overlay.js.map
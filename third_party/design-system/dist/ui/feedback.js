import { jsx as _jsx, jsxs as _jsxs } from "react/jsx-runtime";
import { cva } from 'class-variance-authority';
import { Slot } from 'radix-ui';
import React from 'react';
import { cn } from '../index.js';
/**
 * shadcn 结构 + Vercel 视觉的基元组件。
 *
 * 约定：
 * 1. 颜色只取 tokens.css 的语义变量，禁止 hex 或调色板类名。
 * 2. 键盘/焦点/屏幕阅读器行为交给 Radix，不自造 tabindex 或 Esc。
 * 3. 字号只用 text-meta / text-dense / text-body 三档，不写任意 px。
 */
const buttonVariants = cva('inline-flex select-none items-center justify-center gap-2 whitespace-nowrap rounded-md font-medium ' +
    'transition-[background-color,border-color,color] duration-[var(--dur-fast)] ease-[var(--ease-out)] ' +
    'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--focus-ring)] ' +
    'disabled:pointer-events-none disabled:opacity-45', {
    variants: {
        variant: {
            primary: 'bg-[var(--accent-primary)] text-[var(--accent-ink)] hover:bg-[var(--accent-hover)]',
            secondary: 'border border-[var(--border-default)] bg-[var(--surface-base)] text-[var(--text-primary)] ' +
                'hover:border-[var(--border-strong)] hover:bg-[var(--surface-elevated)]',
            ghost: 'text-[var(--text-secondary)] hover:bg-[var(--surface-elevated)] hover:text-[var(--text-primary)]',
            text: 'text-[var(--text-secondary)] transition-colors duration-[var(--dur-base)] ease-[var(--ease-out)] hover:text-[var(--text-primary)]',
            danger: 'border border-[var(--danger-border)] bg-[var(--danger-tint)] text-[var(--danger-ink)] hover:bg-[var(--danger-border)]',
            subtle: 'bg-[var(--surface-inset)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]',
        },
        size: {
            sm: 'h-7 px-2.5 text-dense',
            md: 'h-8 px-3 text-body',
            lg: 'h-10 px-4 text-body',
        },
    },
    defaultVariants: { variant: 'secondary', size: 'md' },
});
export const Button = React.forwardRef(function Button({ variant = 'secondary', size = 'md', asChild = false, loading = false, className, type = 'button', children, disabled, ...rest }, ref) {
    const Comp = asChild ? Slot.Root : 'button';
    return (_jsx(Comp, { ref: ref, "data-slot": "button", "data-variant": variant, ...(asChild ? {} : { type }), "aria-busy": loading || undefined, disabled: asChild ? undefined : disabled || loading, className: cn(buttonVariants({ variant, size }), className), ...rest, children: children }));
});
export const Spinner = ({ className }) => (_jsx("span", { "aria-hidden": true, className: cn('inline-block size-3 shrink-0 animate-spin rounded-full border-[1.5px] border-current border-r-transparent opacity-80', className) }));
export const IconButton = React.forwardRef(function IconButton({ label, tone = 'default', size = 'sm', className, type = 'button', children, ...rest }, ref) {
    return (_jsx("button", { ref: ref, type: type, "data-slot": "icon-button", "aria-label": label, title: label, className: cn('inline-flex shrink-0 items-center justify-center rounded-md text-[var(--text-tertiary)]', 'transition-colors duration-[var(--dur-fast)] ease-[var(--ease-out)]', 'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--focus-ring)]', 'disabled:pointer-events-none disabled:opacity-45', size === 'sm' ? 'size-7' : 'size-8', tone === 'danger'
            ? 'hover:bg-[var(--danger-tint)] hover:text-[var(--danger-ink)]'
            : 'hover:bg-[var(--surface-elevated)] hover:text-[var(--text-primary)]', className), ...rest, children: children }));
});
const badgeVariants = cva('inline-flex items-center gap-1 border px-1.5 py-0.5 text-meta font-medium leading-[1.5]', {
    variants: {
        tone: {
            neutral: 'border-[var(--border-default)] bg-[var(--surface-inset)] text-[var(--text-secondary)]',
            ok: 'border-[var(--ok-border)] bg-[var(--ok-tint)] text-[var(--ok-ink)]',
            warn: 'border-[var(--warn-border)] bg-[var(--warn-tint)] text-[var(--warn-ink)]',
            danger: 'border-[var(--danger-border)] bg-[var(--danger-tint)] text-[var(--danger-ink)]',
            info: 'border-[var(--info-border)] bg-[var(--info-tint)] text-[var(--info-ink)]',
            accent: 'border-[var(--border-strong)] bg-[var(--surface-elevated)] text-[var(--text-primary)]',
        },
        pill: {
            true: 'rounded-full',
            false: 'rounded-sm',
        },
    },
    defaultVariants: { tone: 'neutral', pill: true },
});
export const TONE_ICON = {
    neutral: 'text-[var(--text-tertiary)]',
    ok: 'text-[var(--ok-ink)]',
    warn: 'text-[var(--warn-ink)]',
    danger: 'text-[var(--danger-ink)]',
    info: 'text-[var(--info-ink)]',
    accent: 'text-[var(--text-secondary)]',
};
const TONE_SOLID = {
    neutral: 'bg-[var(--idle-solid)]',
    ok: 'bg-[var(--ok-solid)]',
    warn: 'bg-[var(--warn-solid)]',
    danger: 'bg-[var(--danger-solid)]',
    info: 'bg-[var(--info-solid)]',
    accent: 'bg-[var(--text-primary)]',
};
export const Badge = ({ tone = 'neutral', pill = true, className, children, ...rest }) => (_jsx("span", { "data-slot": "badge", 
    // 徽标是短状态词，任何容器变窄都不应换行或压扁成多行文字块。
    className: cn('shrink-0 whitespace-nowrap', badgeVariants({ tone, pill }), className), ...rest, children: children }));
export const StatusDot = ({ tone = 'neutral', label, pulse = false, className, }) => (_jsxs("span", { className: cn('inline-flex items-center gap-1.5 text-dense text-[var(--text-secondary)]', className), children: [_jsxs("span", { "aria-hidden": true, className: "relative flex size-1.5 shrink-0", children: [pulse ? (_jsx("span", { className: cn('absolute inset-0 animate-ping rounded-full opacity-60', TONE_SOLID[tone]) })) : null, _jsx("span", { className: cn('relative size-1.5 rounded-full', TONE_SOLID[tone]) })] }), label ? _jsx("span", { children: label }) : null] }));
/** 行内提示。危险/警告只用于真的需要用户决策的地方，不做装饰。 */
export const Alert = ({ tone = 'neutral', icon, title, children, action, className, }) => (_jsxs("div", { "data-slot": "alert", role: tone === 'danger' ? 'alert' : 'status', className: cn(badgeVariants({ tone, pill: false }), 'flex items-start gap-2.5 rounded-lg px-3 py-2.5 text-body', className), children: [icon ? _jsx("span", { className: cn('mt-0.5 shrink-0', TONE_ICON[tone]), children: icon }) : null, _jsxs("div", { className: "min-w-0 flex-1", children: [title ? _jsx("div", { className: "text-body font-medium leading-snug", children: title }) : null, children ? (_jsx("div", { className: cn('text-dense leading-relaxed text-pretty', title ? 'mt-1' : ''), children: children })) : null] }), action ? _jsx("div", { className: "shrink-0 self-center", children: action }) : null] }));
export const Skeleton = ({ className }) => (_jsx("div", { "aria-hidden": true, "data-slot": "skeleton", className: cn('animate-pulse rounded-md bg-[var(--surface-elevated)]', className) }));
export const Divider = ({ className }) => (_jsx("hr", { className: cn('h-px w-full shrink-0 border-0 bg-[var(--border-subtle)]', className) }));
export const Kbd = ({ children, className }) => (_jsx("kbd", { "data-slot": "kbd", className: cn('inline-flex items-center rounded-sm border border-[var(--border-default)] bg-[var(--surface-inset)] px-1.5 py-0.5', 'font-mono-code text-meta leading-[1.4] text-[var(--text-tertiary)]', className), children: children }));
//# sourceMappingURL=feedback.js.map
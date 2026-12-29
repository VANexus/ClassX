import { jsx as _jsx, jsxs as _jsxs } from "react/jsx-runtime";
import { gsap } from 'gsap';
import { Tabs as RTabs, ToggleGroup as RToggleGroup } from 'radix-ui';
import { useEffect, useLayoutEffect, useRef } from 'react';
import { cn } from '../index.js';
// ---------------------------------------------------------------------------
// Tabs —— Radix，自带 roving tabindex 与 aria-controls
// ---------------------------------------------------------------------------
export const Tabs = RTabs.Root;
export const TabsList = ({ children, className, ariaLabel, }) => {
    const listRef = useRef(null);
    const indicatorRef = useRef(null);
    const hasPositionedRef = useRef(false);
    const syncRef = useRef((_animate) => { });
    syncRef.current = (animate) => {
        const list = listRef.current;
        const indicator = indicatorRef.current;
        if (!list || !indicator)
            return;
        const active = list.querySelector('[data-state="active"]');
        if (!active)
            return;
        const x = active.offsetLeft;
        const width = active.offsetWidth;
        const reduce = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
        if (!animate || reduce || !hasPositionedRef.current) {
            gsap.killTweensOf(indicator);
            gsap.set(indicator, { x, width, autoAlpha: 1 });
            hasPositionedRef.current = true;
            return;
        }
        gsap.to(indicator, {
            x,
            width,
            autoAlpha: 1,
            duration: 0.24,
            ease: 'power3.out',
            overwrite: 'auto',
        });
    };
    useLayoutEffect(() => {
        syncRef.current(false);
    }, []);
    useEffect(() => {
        const list = listRef.current;
        if (!list)
            return;
        const mo = new MutationObserver(() => syncRef.current(true));
        mo.observe(list, { attributes: true, attributeFilter: ['data-state'], subtree: true });
        let lastWidth = list.clientWidth;
        const ro = typeof ResizeObserver !== 'undefined'
            ? new ResizeObserver(() => {
                if (list.clientWidth === lastWidth)
                    return;
                lastWidth = list.clientWidth;
                syncRef.current(false);
            })
            : null;
        ro?.observe(list);
        return () => {
            mo.disconnect();
            ro?.disconnect();
        };
    }, []);
    return (_jsxs(RTabs.List, { ref: listRef, "data-slot": "tabs-list", "aria-label": ariaLabel, className: cn('relative flex shrink-0 items-center gap-1 border-b border-[var(--border-subtle)]', className), children: [children, _jsx("span", { ref: indicatorRef, "aria-hidden": true, className: "pointer-events-none absolute -bottom-px left-0 h-0.5 rounded-full bg-[var(--text-primary)] opacity-0" })] }));
};
export const TabsTrigger = ({ value, children, className, }) => (_jsx(RTabs.Trigger, { value: value, "data-slot": "tabs-trigger", className: cn('relative -mb-px inline-flex h-9 items-center gap-2 rounded-t-md px-3 text-body text-[var(--text-tertiary)]', 'transition-colors duration-[var(--dur-fast)] hover:text-[var(--text-secondary)]', 'data-[state=active]:text-[var(--text-primary)]', className), children: children }));
export const TabsPanel = ({ value, children, className, forceMount }) => (_jsx(RTabs.Content, { value: value, forceMount: forceMount ? true : undefined, className: cn('min-h-0 focus-visible:outline-none', className), children: children }));
export function SegmentedControl({ options, value, onChange, ariaLabel, size = 'sm', className, }) {
    return (_jsx(RToggleGroup.Root, { type: "single", value: value, onValueChange: (next) => {
            if (next)
                onChange(next);
        }, "aria-label": ariaLabel, "data-slot": "segmented-control", className: cn('inline-flex shrink-0 items-center rounded-md border border-[var(--border-default)] bg-[var(--surface-inset)] p-0.5', className), children: options.map((opt) => {
            const active = opt.value === value;
            return (_jsxs(RToggleGroup.Item, { value: opt.value, "aria-checked": active, className: cn('inline-flex items-center gap-1.5 rounded-sm transition-colors duration-[var(--dur-fast)]', 'text-[var(--text-tertiary)] hover:text-[var(--text-secondary)]', 'focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-[var(--focus-ring)]', size === 'sm' ? 'h-6 px-2.5 text-dense' : 'h-8 px-3 text-body', active &&
                    'bg-[var(--surface-elevated)] font-medium text-[var(--text-primary)] shadow-[var(--shadow-e1)]'), children: [opt.icon, opt.label] }, opt.value));
        }) }));
}
//# sourceMappingURL=navigation.js.map
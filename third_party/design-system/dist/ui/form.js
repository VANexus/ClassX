import { jsx as _jsx, jsxs as _jsxs } from "react/jsx-runtime";
import { Switch as RSwitch } from 'radix-ui';
import React from 'react';
import { cn } from '../index.js';
/**
 * 表单控件。外观统一由 tokens.css 的 `.field` 承担，这里只补尺寸与状态。
 * 选择框保留原生 <select>：桌面端原生下拉的键盘与无障碍行为比浮层更可靠。
 */
const FIELD = 'field w-full text-body';
export const Field = ({ className, ...rest }) => (_jsx("input", { "data-slot": "input", className: cn(FIELD, className), ...rest }));
export const SelectField = ({ className, children, ...rest }) => (_jsx("select", { "data-slot": "select", className: cn(FIELD, className), ...rest, children: children }));
export const Textarea = ({ className, ...rest }) => _jsx("textarea", { "data-slot": "textarea", className: cn(FIELD, 'resize-none', className), ...rest });
/** 复选框：保留原生 input 的键盘与读屏行为，只统一外观。 */
export const Checkbox = React.forwardRef(function Checkbox({ className, ...rest }, ref) {
    return (_jsx("input", { ref: ref, type: "checkbox", "data-slot": "checkbox", className: cn('size-4 shrink-0 cursor-default appearance-none rounded-sm border border-[var(--border-strong)]', 'bg-[var(--surface-inset)] transition-colors duration-[var(--dur-fast)]', 'checked:border-[var(--accent-primary)] checked:bg-[var(--accent-primary)]', 'bg-[length:10px] bg-center bg-no-repeat', "checked:bg-[url(\"data:image/svg+xml;charset=utf-8,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 12 12' fill='none' stroke='%230a0a0a' stroke-width='2' stroke-linecap='round' stroke-linejoin='round'%3E%3Cpath d='M2.5 6.5l2.5 2.5 4.5-5'/%3E%3C/svg%3E\")]", 'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--focus-ring)]', 'disabled:cursor-not-allowed disabled:opacity-45', className), ...rest }));
});
export const Label = ({ children, htmlFor, hint, className }) => (_jsxs("label", { htmlFor: htmlFor, "data-slot": "label", className: cn('block text-dense font-medium text-[var(--text-secondary)]', className), children: [children, hint ? _jsx("span", { className: "ml-1.5 font-normal text-[var(--text-tertiary)]", children: hint }) : null] }));
export const Switch = ({ checked, onCheckedChange, label, disabled, className }) => (_jsx(RSwitch.Root, { checked: checked, onCheckedChange: onCheckedChange, disabled: disabled, "aria-label": label, "data-slot": "switch", className: cn('relative inline-flex h-5 w-9 shrink-0 cursor-default items-center rounded-full border', 'transition-colors duration-[var(--dur-fast)] ease-[var(--ease-out)]', 'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--focus-ring)]', 'disabled:cursor-not-allowed disabled:opacity-45', checked
        ? 'border-[var(--accent-primary)] bg-[var(--accent-primary)]'
        : 'border-[var(--border-strong)] bg-[var(--surface-elevated)]', className), children: _jsx(RSwitch.Thumb, { className: cn('pointer-events-none block size-4 rounded-full transition-transform duration-[var(--dur-fast)] ease-[var(--ease-out)]', checked ? 'translate-x-[18px] bg-[var(--accent-ink)]' : 'translate-x-[2px] bg-[var(--text-tertiary)]') }) }));
//# sourceMappingURL=form.js.map
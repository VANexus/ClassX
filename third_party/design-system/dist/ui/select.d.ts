import type React from 'react';
/**
 * shadcn 结构的 Radix Select。
 *
 * 与原生 <select> 的差别只在展开后的外观与动效：类型选择、键盘、读屏、
 * 表单语义全部交给 Radix。业务页统一用这个组件，不再直接写 <select>。
 */
export interface SelectOption {
    value: string;
    label: string;
    /** 选项右侧的补充说明，例如日期或口径。 */
    hint?: string;
    /** 选项文字后的静态预览节点，例如涨跌配色的红绿样例。 */
    preview?: React.ReactNode;
    disabled?: boolean;
}
export interface SelectProps {
    value: string;
    onValueChange: (value: string) => void;
    options: ReadonlyArray<SelectOption>;
    ariaLabel: string;
    placeholder?: string;
    size?: 'sm' | 'md';
    className?: string;
    disabled?: boolean;
    /** 触发器前置图标，用于「时点」「模式」这类带语义的选择。 */
    icon?: React.ReactNode;
    /** 触发器内紧跟在选中值后面的静态预览节点，例如涨跌配色的小折线。 */
    preview?: React.ReactNode;
}
export declare const Select: React.FC<SelectProps>;
//# sourceMappingURL=select.d.ts.map
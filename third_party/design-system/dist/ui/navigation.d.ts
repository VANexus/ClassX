import { Tabs as RTabs } from 'radix-ui';
import type React from 'react';
export declare const Tabs: React.ForwardRefExoticComponent<RTabs.TabsProps & React.RefAttributes<HTMLDivElement>>;
export declare const TabsList: React.FC<{
    children: React.ReactNode;
    className?: string;
    ariaLabel: string;
}>;
export declare const TabsTrigger: React.FC<{
    value: string;
    children: React.ReactNode;
    className?: string;
}>;
export declare const TabsPanel: React.FC<{
    value: string;
    children: React.ReactNode;
    className?: string;
    /** 桌面端切换标签时保留内容与滚动位置，避免重新挂载带来的闪烁。 */
    forceMount?: boolean;
}>;
export interface SegmentedOption<T extends string> {
    value: T;
    label: string;
    icon?: React.ReactNode;
}
export declare function SegmentedControl<T extends string>({ options, value, onChange, ariaLabel, size, className, }: {
    options: ReadonlyArray<SegmentedOption<T>>;
    value: T;
    onChange: (next: T) => void;
    ariaLabel: string;
    size?: 'sm' | 'md';
    className?: string;
}): React.ReactElement;
//# sourceMappingURL=navigation.d.ts.map
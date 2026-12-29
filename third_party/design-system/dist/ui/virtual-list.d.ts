import type React from 'react';
export interface VirtualListProps<TItem> {
    items: TItem[];
    estimateSize?: number;
    overscan?: number;
    className?: string;
    renderItem: (item: TItem, index: number) => React.ReactNode;
}
export declare function VirtualList<TItem>({ items, estimateSize, overscan, className, renderItem, }: VirtualListProps<TItem>): React.JSX.Element;
//# sourceMappingURL=virtual-list.d.ts.map
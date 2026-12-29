import { jsx as _jsx } from "react/jsx-runtime";
import { useVirtualizer } from '@tanstack/react-virtual';
import { useRef } from 'react';
export function VirtualList({ items, estimateSize = 48, overscan = 6, className, renderItem, }) {
    const parentRef = useRef(null);
    const virtualizer = useVirtualizer({
        count: items.length,
        getScrollElement: () => parentRef.current,
        estimateSize: () => estimateSize,
        overscan,
    });
    return (_jsx("div", { ref: parentRef, className: `overflow-y-auto ${className ?? ''}`, children: _jsx("div", { style: { height: `${virtualizer.getTotalSize()}px`, position: 'relative', width: '100%' }, children: virtualizer.getVirtualItems().map((vItem) => (_jsx("div", { style: {
                    position: 'absolute',
                    top: 0,
                    left: 0,
                    width: '100%',
                    transform: `translateY(${vItem.start}px)`,
                }, children: renderItem(items[vItem.index], vItem.index) }, vItem.key))) }) }));
}
//# sourceMappingURL=virtual-list.js.map
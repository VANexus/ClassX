import type React from 'react';
/**
 * 数据表。故意不加 shadcn 的 overflow-x-auto 外壳：外层页面已有滚动容器，
 * 多一层会让 sticky 表头失去参照，表头会随页面滚走。
 */
export declare const Table: React.FC<{
    children: React.ReactNode;
    className?: string;
}>;
export declare const TableHeader: React.FC<{
    children: React.ReactNode;
    sticky?: boolean;
    className?: string;
}>;
export declare const TableBody: React.FC<{
    children: React.ReactNode;
    className?: string;
}>;
export declare const TableRow: React.FC<React.HTMLAttributes<HTMLTableRowElement> & {
    interactive?: boolean;
}>;
export declare const TableHead: React.FC<{
    children?: React.ReactNode;
    align?: 'left' | 'right';
    className?: string;
}>;
export declare const TableCell: React.FC<{
    children?: React.ReactNode;
    align?: 'left' | 'right';
    mono?: boolean;
    muted?: boolean;
    className?: string;
}>;
//# sourceMappingURL=data.d.ts.map
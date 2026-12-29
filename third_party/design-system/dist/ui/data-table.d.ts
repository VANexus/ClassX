import { type ColumnDef } from '@tanstack/react-table';
declare const features: {
    rowSortingFeature: import("@tanstack/react-table").TableFeature;
};
export interface DataTableProps<TData extends Record<string, unknown>> {
    data: TData[];
    columns: ColumnDef<typeof features, TData, unknown>[];
    emptyText?: string;
    onRowClick?: (row: TData) => void;
    className?: string;
}
export declare function DataTable<TData extends Record<string, unknown>>({ data, columns, emptyText, onRowClick, className, }: DataTableProps<TData>): import("react").JSX.Element;
export {};
//# sourceMappingURL=data-table.d.ts.map
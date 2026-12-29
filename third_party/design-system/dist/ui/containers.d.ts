import type React from 'react';
/**
 * 容器与展示型组件。Surface 对应 shadcn Card 的视觉，但保留 CBR 的
 * `--surface-*` 契约与 padding 选项，避免业务页改调用方式。
 */
export interface SurfaceProps extends React.HTMLAttributes<HTMLDivElement> {
    padding?: 'none' | 'sm' | 'md';
    /** 可点击时补上 hover 与键盘焦点反馈。 */
    interactive?: boolean;
}
export declare const Surface: React.FC<SurfaceProps>;
export interface CollapseProps {
    /** 是否展开；内容始终挂载，只过渡高度与透明度。 */
    open: boolean;
    children: React.ReactNode;
    className?: string;
    /** 内容层附加类名，例如内边距、分隔线。 */
    contentClassName?: string;
}
/**
 * 折叠容器。内容常驻 DOM，用 grid 行轨道 0fr ↔ 1fr 过渡高度，
 * 避免条件渲染造成的突现突隐；收起时对辅助技术和指针一并隐藏。
 */
export declare const Collapse: React.FC<CollapseProps>;
export interface PageHeaderProps {
    title: React.ReactNode;
    description?: React.ReactNode;
    /** 标题右侧的状态徽章；与标题同一行，允许换行。 */
    badges?: React.ReactNode;
    /** 页面级唯一主动作组，固定在右上角。 */
    actions?: React.ReactNode;
    className?: string;
}
/**
 * 页面标题栏。所有空间共用同一套字号、字距与描述宽度，
 * 避免每个页面各写一份 `text-title` + `tracking-*`。
 */
export declare const PageHeader: React.FC<PageHeaderProps>;
export interface MetricProps {
    label: string;
    value: React.ReactNode;
    subtext?: React.ReactNode;
    /** 变化值：按 A 股/国际/单色三种约定着色，由 convention 控制。 */
    delta?: {
        value: number;
        unit?: string;
        convention?: 'cn' | 'intl' | 'mono';
    } | null;
    className?: string;
}
export declare const Metric: React.FC<MetricProps>;
export interface EmptyStateProps {
    icon?: React.ReactNode;
    title: string;
    description?: React.ReactNode;
    /** 空状态必须给一个明确下一步，否则用户只能退出。 */
    action?: React.ReactNode;
    className?: string;
}
export declare const EmptyState: React.FC<EmptyStateProps>;
//# sourceMappingURL=containers.d.ts.map
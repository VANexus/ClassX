import { ContextMenu as RContextMenu, Dialog as RDialog, DropdownMenu as RDropdownMenu, HoverCard as RHoverCard, Popover as RPopover } from 'radix-ui';
import type React from 'react';
/**
 * 浮层。焦点陷阱、Esc、滚动锁、aria-modal 全部由 Radix 负责。
 * 动效只做遮罩淡入与侧板滑入，尊重 prefers-reduced-motion。
 */
export declare const Dialog: React.FC<RDialog.DialogProps>;
export declare const DialogTrigger: React.ForwardRefExoticComponent<RDialog.DialogTriggerProps & React.RefAttributes<HTMLButtonElement>>;
export declare const DialogClose: React.ForwardRefExoticComponent<RDialog.DialogCloseProps & React.RefAttributes<HTMLButtonElement>>;
export declare const DialogContent: React.FC<{
    children: React.ReactNode;
    className?: string;
    /** 无标题对话框必须显式提供，否则屏幕阅读器只报“对话框”。 */
    ariaLabel?: string;
    width?: string;
    /** fullscreen 用于首次启动这类阻塞式流程：铺满窗口，仍保留焦点陷阱与 Esc。 */
    variant?: 'center' | 'fullscreen';
    /** 首次启动不可取消时关掉 Esc 与背景点击。 */
    dismissible?: boolean;
}>;
/** 首次启动等必须可读的对话框标题。 */
export declare const DialogHiddenTitle: React.FC<{
    children: React.ReactNode;
}>;
export declare const DialogTitle: React.FC<{
    children: React.ReactNode;
    className?: string;
}>;
export declare const DialogDescription: React.FC<{
    children: React.ReactNode;
    className?: string;
}>;
/** 右侧滑出面板：证据溯源、详情检查用。关闭后焦点自动回到触发元素。 */
export declare const Popover: React.FC<RPopover.PopoverProps>;
export declare const PopoverTrigger: React.ForwardRefExoticComponent<RPopover.PopoverTriggerProps & React.RefAttributes<HTMLButtonElement>>;
export declare const PopoverAnchor: React.ForwardRefExoticComponent<RPopover.PopoverAnchorProps & React.RefAttributes<HTMLDivElement>>;
/** 就地气泡：用于证据编号这类「不离开当前上下文」的轻量展开。 */
export declare const PopoverContent: React.FC<{
    children: React.ReactNode;
    className?: string;
    side?: 'top' | 'right' | 'bottom' | 'left';
    align?: 'start' | 'center' | 'end';
    sideOffset?: number;
}>;
/**
 * HoverCard —— 悬停即就地展开的富信息卡（如证据溯源）。
 * 打开/关闭用与弹出面板一致的轻量显影，尊重 prefers-reduced-motion。
 */
export declare const HoverCard: React.FC<RHoverCard.HoverCardProps>;
export declare const HoverCardTrigger: React.ForwardRefExoticComponent<RHoverCard.HoverCardTriggerProps & React.RefAttributes<HTMLAnchorElement>>;
export declare const HoverCardContent: React.FC<{
    children: React.ReactNode;
    className?: string;
    side?: 'top' | 'right' | 'bottom' | 'left';
    align?: 'start' | 'center' | 'end';
    sideOffset?: number;
}>;
export declare const Sheet: React.FC<{
    open: boolean;
    onOpenChange: (v: boolean) => void;
    title: React.ReactNode;
    description?: string;
    children: React.ReactNode;
    footer?: React.ReactNode;
    width?: string;
}>;
export declare const TooltipProvider: React.FC<{
    children: React.ReactNode;
}>;
export declare const Tooltip: React.FC<{
    content: React.ReactNode;
    children: React.ReactNode;
    side?: 'top' | 'bottom' | 'left' | 'right';
}>;
export declare const DropdownMenu: React.FC<RDropdownMenu.DropdownMenuProps>;
export declare const DropdownMenuTrigger: React.ForwardRefExoticComponent<RDropdownMenu.DropdownMenuTriggerProps & React.RefAttributes<HTMLButtonElement>>;
export declare const DropdownMenuContent: React.FC<{
    children: React.ReactNode;
    align?: 'start' | 'center' | 'end';
    className?: string;
}>;
export declare const DropdownMenuItem: React.FC<{
    children: React.ReactNode;
    onSelect?: (event: Event) => void;
    disabled?: boolean;
    destructive?: boolean;
    className?: string;
}>;
export declare const DropdownMenuSeparator: React.FC;
export declare const ContextMenu: React.FC<RContextMenu.ContextMenuProps>;
export declare const ContextMenuTrigger: React.ForwardRefExoticComponent<RContextMenu.ContextMenuTriggerProps & React.RefAttributes<HTMLSpanElement>>;
export declare const ContextMenuContent: React.FC<{
    children: React.ReactNode;
    className?: string;
}>;
export declare const ContextMenuItem: React.FC<{
    children: React.ReactNode;
    onSelect?: (event: Event) => void;
    disabled?: boolean;
    className?: string;
}>;
export declare const ContextMenuSeparator: React.FC;
//# sourceMappingURL=overlay.d.ts.map
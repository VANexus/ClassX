import { type VariantProps } from 'class-variance-authority';
import React from 'react';
/**
 * shadcn 结构 + Vercel 视觉的基元组件。
 *
 * 约定：
 * 1. 颜色只取 tokens.css 的语义变量，禁止 hex 或调色板类名。
 * 2. 键盘/焦点/屏幕阅读器行为交给 Radix，不自造 tabindex 或 Esc。
 * 3. 字号只用 text-meta / text-dense / text-body 三档，不写任意 px。
 */
declare const buttonVariants: (props?: ({
    variant?: "primary" | "secondary" | "ghost" | "text" | "danger" | "subtle" | null | undefined;
    size?: "sm" | "md" | "lg" | null | undefined;
} & import("class-variance-authority/types").ClassProp) | undefined) => string;
export type ButtonVariant = 'primary' | 'secondary' | 'ghost' | 'text' | 'danger' | 'subtle';
export type ButtonSize = 'sm' | 'md' | 'lg';
export interface ButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement>, VariantProps<typeof buttonVariants> {
    /** 渲染为子元素（如 <a>），保留按钮语义与样式。 */
    asChild?: boolean;
    /** 进行中：禁用并显示转圈，标签保留以免布局跳动。 */
    loading?: boolean;
}
export declare const Button: React.ForwardRefExoticComponent<ButtonProps & React.RefAttributes<HTMLButtonElement>>;
export declare const Spinner: React.FC<{
    className?: string;
}>;
export interface IconButtonProps extends Omit<React.ButtonHTMLAttributes<HTMLButtonElement>, 'aria-label'> {
    /** 图标按钮必须有无障碍名称——这是唯一的必填项。 */
    label: string;
    tone?: 'default' | 'danger';
    size?: 'sm' | 'md';
}
export declare const IconButton: React.ForwardRefExoticComponent<IconButtonProps & React.RefAttributes<HTMLButtonElement>>;
export type Tone = 'neutral' | 'ok' | 'warn' | 'danger' | 'info' | 'accent';
export declare const TONE_ICON: Record<Tone, string>;
export type BadgeTone = Tone;
export interface BadgeProps extends React.HTMLAttributes<HTMLSpanElement> {
    tone?: BadgeTone;
    /** 默认胶囊；表格/密集区用方角更整齐。 */
    pill?: boolean;
}
export declare const Badge: React.FC<BadgeProps>;
export declare const StatusDot: React.FC<{
    tone?: Tone;
    label?: string;
    pulse?: boolean;
    className?: string;
}>;
export interface AlertProps {
    tone?: Tone;
    icon?: React.ReactNode;
    title?: React.ReactNode;
    children?: React.ReactNode;
    action?: React.ReactNode;
    className?: string;
}
/** 行内提示。危险/警告只用于真的需要用户决策的地方，不做装饰。 */
export declare const Alert: React.FC<AlertProps>;
export declare const Skeleton: React.FC<{
    className?: string;
}>;
export declare const Divider: React.FC<{
    className?: string;
}>;
export declare const Kbd: React.FC<{
    children: React.ReactNode;
    className?: string;
}>;
export {};
//# sourceMappingURL=feedback.d.ts.map
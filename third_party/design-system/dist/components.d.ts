import type React from 'react';
import { type Tone } from './ui/feedback.js';
/**
 * 设计系统出口。
 *
 * 结构：ui/* 是 shadcn 结构的通用基元；本文件只保留产品领域语义。
 * 业务页一律从这里导入，不直接引用 ui/* 或 radix，保证只有一套组件词汇。
 */
export * from './ui/containers.js';
export * from './ui/data.js';
export * from './ui/feedback.js';
export * from './ui/form.js';
export * from './ui/navigation.js';
export * from './ui/overlay.js';
export * from './ui/select.js';
export * from './ui/toast.js';
export type RiskLevel = 'low' | 'medium' | 'high' | 'critical';
export declare const RISK_META: Record<RiskLevel, {
    label: string;
    short: string;
    tone: Tone;
}>;
export declare function riskMeta(level: string | null | undefined): {
    label: string;
    short: string;
    tone: Tone;
};
export declare const RiskBadge: React.FC<{
    level: string | null | undefined;
    className?: string;
}>;
//# sourceMappingURL=components.d.ts.map
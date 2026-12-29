import { type ClassValue } from 'clsx';
export declare function cn(...inputs: ClassValue[]): string;
export declare const VIZ_PALETTE_DARK: readonly ["#6C9BE8", "#F0A44B", "#34C2B0", "#A78BFA", "#F08A5D", "#9DC15A", "#4FC3E8", "#E17FD0"];
export declare const VIZ_PALETTE_LIGHT: readonly ["#3B6FD4", "#D97706", "#0E9384", "#7C3AED", "#C2410C", "#4D7C0F", "#0891B2", "#A21CAF"];
/**
 * Token 数量的唯一展示口径：过万用「万」，过亿用「亿」，避免 k/M/原始数字混用。
 * 仅用于展示，不参与计算。
 */
export declare function formatTokenCount(value: number): string;
export declare function formatSignedChange(value: number, convention?: 'cn' | 'intl' | 'mono', unit?: string): {
    text: string;
    arrow: '▲' | '▼' | '—';
    colorClass: string;
};
export * from './a2ui/index.js';
export * from './components.js';
export * from './ui/data-table.js';
export * from './ui/virtual-list.js';
//# sourceMappingURL=index.d.ts.map
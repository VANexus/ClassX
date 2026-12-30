import { type ClassValue, clsx } from "clsx";
import { extendTailwindMerge } from "tailwind-merge";

/**
 * tailwind-merge 默认不认识 `text-meta` / `text-body` 这类自定义字阶，
 * 会把它们和 `text-[var(--accent-ink)]` 归为同一组 text-*，合并时丢掉其中一个——
 * 表现为主按钮反相色失效。这里显式登记字阶组，字号与文字色从此互不冲突。
 */
const twMerge = extendTailwindMerge({
  extend: {
    classGroups: {
      "font-size": [{ text: ["meta", "dense", "body", "subtitle", "title", "display"] }],
    },
  },
});

export function cn(...inputs: ClassValue[]): string {
  return twMerge(clsx(inputs));
}

export const VIZ_PALETTE_DARK = [
  "#6C9BE8",
  "#F0A44B",
  "#34C2B0",
  "#A78BFA",
  "#F08A5D",
  "#9DC15A",
  "#4FC3E8",
  "#E17FD0",
] as const;

export const VIZ_PALETTE_LIGHT = [
  "#3B6FD4",
  "#D97706",
  "#0E9384",
  "#7C3AED",
  "#C2410C",
  "#4D7C0F",
  "#0891B2",
  "#A21CAF",
] as const;

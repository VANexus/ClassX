export type ParsedSlot = {
  day: number; // 1..7 (Mon..Sun)
  startPeriod: number; // 1..15
  endPeriod: number; // 1..15
  weekLabel: string;
  weekMask: number;
};

const DAY_MAP: Record<string, number> = {
  一: 1,
  二: 2,
  三: 3,
  四: 4,
  五: 5,
  六: 6,
  日: 7,
  天: 7,
};

export const DAY_LABELS = ["周一", "周二", "周三", "周四", "周五", "周六", "周日"] as const;
export const SCHEDULE_SEPARATOR_RE = /<br\s*\/?>|[\n\r+＋;；]/i;

export function parseScheduleSlots(raw: string): ParsedSlot[] {
  if (!raw) return [];
  const parts = raw.split(SCHEDULE_SEPARATOR_RE);
  const slots: ParsedSlot[] = [];

  for (const rawPart of parts) {
    const p = rawPart.trim();
    if (!p) continue;

    const dayMatch = p.match(/(?:星期|周)([一二三四五六日天])/);
    if (!dayMatch) continue;
    const day = DAY_MAP[dayMatch[1]] ?? 0;
    if (day === 0) continue;

    const wm = p.match(/(\d+(?:\s*[-~至]\s*\d+)?(?:\s*[,，、]\s*\d+(?:\s*[-~至]\s*\d+)?)*)\s*([单双])?周(?:[（(]([单双])周?[）)])?/);
    let weeks = "1-20";
    let parity = "";
    if (wm) {
      weeks = wm[1];
      parity = wm[2] || wm[3] || "";
    } else if (p.includes("单周")) {
      parity = "单";
    } else if (p.includes("双周")) {
      parity = "双";
    }
    const weekLabel = weeks + parity + "周";
    let weekMask = 0;
    for (const range of weeks.split(/[,，、]/)) {
      const nums = range.split(/[-~至]/).map((s) => Number(s.trim()));
      const start = nums[0];
      const end = nums.length > 1 ? nums[1] : start;
      if (!Number.isFinite(start) || !Number.isFinite(end) || end < start) continue;
      for (let w = Math.max(1, start); w <= end && w <= 30; w++) {
        if (parity === "单" && w % 2 === 0) continue;
        if (parity === "双" && w % 2 === 1) continue;
        weekMask |= 1 << w;
      }
    }
    if (!weekMask) continue;

    let startPeriod = 0;
    let endPeriod = 0;
    const pm = p.match(/(\d+)(?:-(\d+))?节/);
    if (pm) {
      startPeriod = Number(pm[1]);
      endPeriod = pm[2] ? Number(pm[2]) : startPeriod;
    } else {
      const sm = p.match(/(\d+)-(\d+)$/);
      if (sm) {
        startPeriod = Number(sm[1]);
        endPeriod = Number(sm[2]);
      }
    }
    if (startPeriod <= 0 || startPeriod > 15 || endPeriod < startPeriod) continue;
    endPeriod = Math.min(15, endPeriod);

    slots.push({
      day,
      startPeriod,
      endPeriod,
      weekLabel,
      weekMask,
    });
  }
  return slots;
}

export function slotsOverlap(a: ParsedSlot[], b: ParsedSlot[]): boolean {
  for (const sa of a) {
    for (const sb of b) {
      if (sa.day !== sb.day) continue;
      if ((sa.weekMask & sb.weekMask) === 0) continue;
      if (sa.startPeriod <= sb.endPeriod && sb.startPeriod <= sa.endPeriod) return true;
    }
  }
  return false;
}

export function parseCredits(raw?: string | number): number {
  if (typeof raw === "number") return Number.isFinite(raw) && raw > 0 ? raw : 0;
  if (!raw) return 0;
  const n = Number.parseFloat(raw.trim());
  return Number.isFinite(n) && n > 0 ? n : 0;
}

export type WeekView = "全部" | "单周" | "双周";
export function visibleWeeks(mask: number, view: WeekView) {
  return mask & (view === "单周" ? 0x2aaaaaaa : view === "双周" ? 0x55555555 : 0x7fffffff);
}

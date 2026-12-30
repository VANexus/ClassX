import type { GlobalSettings } from "./types";

export function campusTime(timestamp: number) {
  return timestamp > 0
    ? new Date(timestamp).toLocaleString("zh-CN", { timeZone: "Asia/Shanghai", hour12: false })
    : "待定";
}

export function roundName(n: number) {
  return ["", "", "第二轮", "第三轮", "第四轮", "第五轮"][n] || "选课";
}

export function scheduleName(settings: GlobalSettings) {
  if (settings.fireMode === "manual") return "手动";
  if (settings.autoNext && !settings.fireAt) return "下一轮";
  return roundName(settings.roundNumber ?? 4);
}

export function scheduleNote(settings: GlobalSettings) {
  const term = settings.selectionTerm ? ` (${settings.selectionTerm})` : "";
  if (settings.fireMode === "manual") return `管理员手动设置${term} · 北京时间`;
  if (settings.roundSyncError) {
    return settings.roundSyncError + (settings.fireAt ? "。当前显示上次同步时间。" : "");
  }
  if (!settings.roundCheckedAt) return `正在核对教务系统${scheduleName(settings)}${term}选课批次…`;
  const source = settings.fireAt
    ? `教务系统${scheduleName(settings)}${term} · 北京时间`
    : `教务系统尚未列出${scheduleName(settings)}${term}时间，可先保存草稿`;
  return source + " · 上次核对 " + campusTime(settings.roundCheckedAt);
}

export function formatBeijingInput(ms: number) {
  if (!ms) return "";
  const fmt = new Intl.DateTimeFormat("sv-SE", {
    timeZone: "Asia/Shanghai",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hour12: false,
  });
  return fmt.format(new Date(ms)).replace(" ", "T");
}

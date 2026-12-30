"use client";

import { useState } from "react";
import { DAY_LABELS, parseScheduleSlots, slotsOverlap, visibleWeeks, type ParsedSlot, type WeekView } from "@/lib/schedule";
import type { Course, EnrolledCourse } from "@/lib/types";
import styles from "./WeeklyTimetable.module.css";

export type VolunteerItem = Course & { groupKey: string };

type Block = {
  course: EnrolledCourse;
  slot: ParsedSlot;
  kind: "已选" | "志愿" | "备选" | "预览";
  group?: string;
  key: string;
  room: string;
};

const colors = { 已选: "ok", 志愿: "info", 备选: "warn", 冲突: "danger", 预览: "idle" };
const views: WeekView[] = ["全部", "单周", "双周"];

function collide(a: Block, b: Block) {
  if (a === b || (a.group !== undefined && a.group === b.group)) return false;
  if (a.kind === "已选" && b.kind === "已选") return false;
  return slotsOverlap([a.slot], [b.slot]);
}

// Alternatives and disjoint weeks can occupy the same periods. Stack all of
// them instead of hiding every course after the first one in a grid cell.
function stackBlocks(blocks: Block[]) {
  const stacks: { day: number; start: number; end: number; items: Block[] }[] = [];
  for (const b of blocks.sort((a,b) => a.slot.day - b.slot.day || a.slot.startPeriod - b.slot.startPeriod)) {
    const { day, startPeriod: start, endPeriod: end } = b.slot;
    const last = stacks.at(-1);
    if (last && last.day === day && last.end >= start) {
      last.items.push(b);
      last.end = Math.max(last.end, end);
    } else {
      stacks.push({ day, start, end, items: [b] });
    }
  }
  return stacks;
}

export function WeeklyTimetable({ ticket, hoveredCourse, enrolled }: {
  ticket: VolunteerItem[];
  hoveredCourse: Course | null;
  enrolled: EnrolledCourse[];
}) {
  const [view, setView] = useState<WeekView>("全部");
  const [selected, setSelected] = useState("");
  const groups = new Set<string>();
  const blocks: Block[] = [];
  const unscheduled: string[] = [];
  function add(course: EnrolledCourse, kind: Block["kind"], group?: string) {
    const slots = parseScheduleSlots(course.scheduleRaw);
    const rooms = (course.room || "").split(/<br\s*\/?>|[\n\r+＋;；]/i);
    if (!slots.length && kind !== "预览") unscheduled.push(course.courseName);
    slots.forEach((slot, index) => {
      const weekMask = visibleWeeks(slot.weekMask, view);
      if (weekMask) blocks.push({
        course, kind, group, slot: { ...slot, weekMask },
        key: [kind, course.classId || course.courseCode, course.teacher, index, slot.day, slot.startPeriod].join(":"),
        room: rooms[index] || rooms[0],
      });
    });
  }
  const isSameCourse = (a: EnrolledCourse, b: EnrolledCourse) =>
    (Boolean(a.classId) && Boolean(b.classId) && a.classId === b.classId) ||
    (!a.classId && a.courseCode !== "" && a.courseCode === b.courseCode && a.scheduleRaw === b.scheduleRaw);
  for (const c of enrolled) add(c, "已选");
  for (const c of ticket) {
    if (enrolled.some((e) => isSameCourse(e, c))) continue;
    const group = c.groupKey.trim() || c.courseName;
    add(c, groups.has(group) ? "备选" : "志愿", group);
    groups.add(group);
  }
  if (hoveredCourse && ![...enrolled, ...ticket].some((c) => isSameCourse(c, hoveredCourse))) {
    add(hoveredCourse, "预览", hoveredCourse.courseName);
  }
  const stacks = stackBlocks(blocks);
  const detail = blocks.find((b) => b.key === selected);
  const overlaps = detail && blocks.filter((b) => collide(detail, b) && b.kind !== "预览");
  return (
    <div className={styles.root}>
      <div className={styles.tools}>
        <div className={styles.views} role="group" aria-label="显示周次">
          {views.map((v) => (
            <button type="button" key={v} aria-pressed={v === view} onClick={() => setView(v)}>{v}</button>
          ))}
        </div>
        <div className={styles.legend}>
          {Object.entries(colors).map(([label, tone]) => (
            <span key={label} data-tone={tone}><i />{label}</span>
          ))}
        </div>
      </div>
      <p className={styles.tip}>点击课程查看上课地点和周次</p>
      <div className={styles.scroll} role="region" aria-label="一周课程安排" tabIndex={0}>
        <div className={styles.grid}>
          {DAY_LABELS.map((d,i) => <div key={d} className={styles.day} style={{ gridRow: 1, gridColumn: i + 2 }}>{d}</div>)}
          {Array.from({length:15}, (_, i) => (
            <div key={i} className={styles.period} style={{ gridRow: i + 2, gridColumn: 1 }}>{i + 1}</div>
          ))}
          {Array.from({length:105}, (_, i) => (
            <div key={i} aria-hidden className={styles.empty} style={{ gridRow: Math.floor(i / 7) + 2, gridColumn: (i % 7) + 2 }} />
          ))}
          {stacks.map(({day, start, end, items}) => (
            <div key={day + "-" + start} className={styles.stack} style={{gridColumn:day+1,gridRow: (start+1)+" / "+(end+2)}}>
              {items.map((b) => {
                const { course, slot, kind } = b;
                const conflict = items.some((other) => collide(b, other) && other.kind !== "预览");
                const label = [kind, conflict && "冲突", course.courseName, DAY_LABELS[day-1], slot.startPeriod+"–"+slot.endPeriod+"节", slot.weekLabel, course.teacher, b.room].filter(Boolean).join(" · ");
                return (
                  <button type="button" key={b.key} title={label} aria-label={label} aria-pressed={selected === b.key}
                    data-tone={colors[conflict ? "冲突" : kind]} data-preview={kind === "预览"}
                    onClick={() => setSelected(selected === b.key ? "" : b.key)}>
                    <strong>{conflict ? "冲突 · " : ""}{course.courseName}</strong>
                    <small data-stacked={items.length > 1}>
                      {items.length > 1 ? slot.startPeriod+"–"+slot.endPeriod+"节" : slot.weekLabel}
                    </small>
                  </button>
                );
              })}
            </div>
          ))}
        </div>
      </div>
      <div className={styles.detail} aria-live="polite">
        {detail ? <>
          <strong>{detail.kind} · {detail.course.courseName}</strong>
          <div>{[DAY_LABELS[detail.slot.day-1], detail.slot.startPeriod+"–"+detail.slot.endPeriod+"节", detail.slot.weekLabel, detail.course.teacher, detail.room].filter(Boolean).join(" · ")}</div>
          {!!overlaps?.length && <div className="text-[var(--danger-ink)]">与{overlaps.map((b) => "《"+b.course.courseName+"》").join("、")}冲突</div>}
        </> : blocks.length ? "点击课程查看教师、地点和周次。同组备选互不计冲突。" : "本视图暂无已排时间的课程。"}
        {!!unscheduled.length && <div className="mt-1 text-[var(--warn-ink)]">未排时间或无法识别，未计入冲突检查 · {unscheduled.join("、")}</div>}
      </div>
    </div>
  );
}

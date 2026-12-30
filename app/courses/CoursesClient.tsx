"use client";

import Fuse from "fuse.js";
import {
  ArrowDown,
  ArrowUp,
  CalendarDays,
  Check,
  Clock3,
  Layers,
  MapPin,
  Plus,
  RefreshCw,
  SearchX,
} from "lucide-react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { syncCoursesAction } from "@/app/actions/admin";
import { createJobAction, updateDraftJobAction } from "@/app/actions/jobs";
import { useAppSession } from "@/components/AppSessionProvider";
import { SmartRecommenderPanel } from "@/components/SmartRecommenderPanel";
import { VolunteerWorkbench } from "@/components/VolunteerWorkbench";
import { type VolunteerItem, WeeklyTimetable } from "@/components/WeeklyTimetable";
import { apiFetch } from "@/lib/api";
import { DAY_LABELS, parseScheduleSlots, slotsOverlap } from "@/lib/schedule";
import { resolveCoursesDraftTransition } from "@/lib/sessionState";
import type { ConflictPair, Course, Job, RecommendedPlan } from "@/lib/types";
import { usePersonalTimetable } from "@/lib/usePersonalTimetable";
import { CourseFilters, defaults, matchesMeeting, type Filters } from "./CourseFilters";
import styles from "./courses.module.css";

const PAGE_SIZE = 50;
const DRAFT_STORAGE_KEY = "socl.draftTicket.v1";
const formatText = (value: string) => value.replace(/<br\s*\/?>|[\r\n]+/gi, " / ");
const normSchedule = (value: string) => value.replace(/<br\s*\/?>|\s+/gi, "");
const groupOf = (item: VolunteerItem) => item.groupKey.trim() || item.courseName;

function badgeColors(tier: string) {
  if (tier === "red") return { bg: "var(--ok-tint)", fg: "var(--ok-ink)", label: "红榜" };
  if (tier === "black") return { bg: "var(--danger-tint)", fg: "var(--danger-ink)", label: "避雷" };
  if (tier === "neutral") return { bg: "var(--warn-tint)", fg: "var(--warn-ink)", label: "中性" };
  return { bg: "var(--segmented)", fg: "var(--text-secondary)", label: "暂无评分" };
}

export function CoursesClient({
  initialCourses,
  initialSyncedAt,
  initialHasPlan,
  initialReputationDegraded,
}: {
  initialCourses: Course[];
  initialSyncedAt: number;
  initialHasPlan: boolean;
  initialReputationDegraded: boolean;
}) {
  const router = useRouter();
  const searchParams = useSearchParams();
  const draftParam = searchParams.get("draft") ?? "";
  const urlQ = searchParams.get("q") ?? "";
  const urlPlanGap = searchParams.get("planGap") === "1";

  const { user, settings } = useAppSession();
  const personal = usePersonalTimetable(user?.id);
  const enrolled = useMemo(() => personal.data?.courses ?? [], [personal.data]);
  const enrolledIds = useMemo(
    () => new Set(enrolled.map((item) => item.classId).filter(Boolean)),
    [enrolled],
  );
  const enrolledParsed = useMemo(
    () => enrolled.map((item) => ({ item, slots: parseScheduleSlots(item.scheduleRaw) })),
    [enrolled],
  );

  const isCourseEnrolled = useCallback(
    (c: { classId?: string; courseName: string; scheduleRaw: string }) => {
      if (c.classId && enrolledIds.has(c.classId)) return true;
      const ns = normSchedule(c.scheduleRaw);
      return enrolled.some(
        (e) => !e.classId && e.courseName === c.courseName && normSchedule(e.scheduleRaw) === ns,
      );
    },
    [enrolled, enrolledIds],
  );

  const [prevInitialCourses, setPrevInitialCourses] = useState(initialCourses);
  const [prevInitialSyncedAt, setPrevInitialSyncedAt] = useState(initialSyncedAt);
  const [courses, setCourses] = useState<Course[]>(initialCourses);
  const [syncedAt, setSyncedAt] = useState<number>(initialSyncedAt);
  if (prevInitialCourses !== initialCourses || prevInitialSyncedAt !== initialSyncedAt) {
    setPrevInitialCourses(initialCourses);
    setPrevInitialSyncedAt(initialSyncedAt);
    setCourses(initialCourses);
    setSyncedAt(initialSyncedAt);
  }
  const [filters, setFilters] = useState<Filters>(() => ({
    ...defaults,
    q: urlQ,
    onlyPlanGap: urlPlanGap && initialHasPlan,
  }));
  const [previewPlan, setPreviewPlan] = useState<RecommendedPlan | null>(null);

  const [ticket, setTicket] = useState<VolunteerItem[]>([]);
  const [editingDraftId, setEditingDraftId] = useState("");
  const [hoveredCourse, setHoveredCourse] = useState<Course | null>(null);
  const [rightTab, setRightTab] = useState<"ticket" | "timetable">("timetable");
  const catalogRef = useRef<HTMLElement>(null);
  const scheduleRef = useRef<HTMLDivElement>(null);
  const planRef = useRef<HTMLDivElement>(null);
  const [maxResults, setMaxResults] = useState(PAGE_SIZE);
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState("");
  const [announcement, setAnnouncement] = useState("");
  const listRef = useRef<HTMLDivElement>(null);
  const [jobName, setJobName] = useState("本轮选课志愿");
  const [mode, setMode] = useState<"scheduled" | "watch">("scheduled");
  const [watchPolicy, setWatchPolicy] = useState<"single_shot" | "continuous">("single_shot");
  const [fallbackOnConflict, setFallbackOnConflict] = useState(false);
  const [watchIntervalMs, setWatchIntervalMs] = useState(1500);
  const storageHydratedRef = useRef(false);

  const [msg, setMsg] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);

  const prevDraftIdRef = useRef("");
  useEffect(() => {
    if (!draftParam) {
      const leavingDraft = Boolean(prevDraftIdRef.current);
      prevDraftIdRef.current = "";
      const timer = window.setTimeout(() => {
        setEditingDraftId("");
        if (!storageHydratedRef.current || leavingDraft) {
          storageHydratedRef.current = true;
          let restored: VolunteerItem[] = [];
          try {
            const raw = window.sessionStorage.getItem(DRAFT_STORAGE_KEY);
            if (raw) {
              const parsed = JSON.parse(raw) as VolunteerItem[];
              if (Array.isArray(parsed)) restored = parsed;
            }
          } catch {
            // Ignore malformed draft cache.
          }
          setTicket(restored);
        }
      }, 0);
      return () => window.clearTimeout(timer);
    }
    prevDraftIdRef.current = draftParam;
    const controller = new AbortController();
    apiFetch<{ job: Job }>(`/api/jobs/${encodeURIComponent(draftParam)}`, {
      signal: controller.signal,
    })
      .then(({ job }) => {
        if (controller.signal.aborted || !job) return;
        if (job.status !== "draft" || job.dispatchedAt) {
          setErr("仅允许编辑尚未派发的草稿任务。");
          return;
        }
        setEditingDraftId(job.id);
        setJobName(job.name || "本轮选课志愿");
        setMode(job.mode === "watch" ? "watch" : "scheduled");
        setWatchPolicy(job.watchPolicy === "continuous" ? "continuous" : "single_shot");
        setFallbackOnConflict(Boolean(job.fallbackOnConflict));
        setWatchIntervalMs(job.watchIntervalMs || 1500);
        const sorted = [...(job.targets ?? [])].sort((a, b) => a.priority - b.priority);
        setTicket(
          sorted.map((t) => ({
            classId: t.classId,
            category: "",
            endpoint: t.endpoint || "bxxkOper",
            courseCode: "",
            courseName: t.courseName || t.classId,
            teacher: t.teacher || "",
            scheduleRaw: t.scheduleRaw || "",
            room: "",
            capacity: 0,
            seats: 0,
            conflictText: "",
            observedAt: 0,
            groupKey: t.groupKey || t.courseName,
          })),
        );
        setRightTab("ticket");
      })
      .catch(() => {
        if (!controller.signal.aborted) setErr("无法加载指定草稿任务。");
      });
    return () => controller.abort();
  }, [draftParam]);

  // Hydrate catalog metadata onto draft targets once courses finish loading.
  useEffect(() => {
    if (!editingDraftId || courses.length === 0) return;
    const byId = new Map(courses.map((c) => [c.classId, c]));
    const timer = window.setTimeout(() => {
      setTicket((prev) =>
        prev.map((item) => {
          const hit = byId.get(item.classId);
          if (!hit || (item.campus && item.credits && item.courseCode)) return item;
          return {
            ...hit,
            ...item,
            campus: item.campus || hit.campus,
            credits: item.credits || hit.credits,
            creditsNum: item.creditsNum ?? hit.creditsNum,
            room: item.room || hit.room,
            courseCode: item.courseCode || hit.courseCode,
            category: item.category || hit.category,
            capacity: item.capacity || hit.capacity,
            seats: item.seats || hit.seats,
          };
        }),
      );
    }, 0);
    return () => window.clearTimeout(timer);
  }, [editingDraftId, courses]);

  useEffect(() => {
    const tr = resolveCoursesDraftTransition(editingDraftId, draftParam, ticket.length > 0);
    if (!tr.shouldPersistToStorage || !storageHydratedRef.current) return;
    try {
      if (ticket.length === 0) window.sessionStorage.removeItem(DRAFT_STORAGE_KEY);
      else window.sessionStorage.setItem(DRAFT_STORAGE_KEY, JSON.stringify(ticket));
    } catch {
      // Ignore storage quota errors.
    }
  }, [ticket, draftParam, editingDraftId]);

  const fuse = useMemo(
    () =>
      new Fuse(courses, {
        keys: [
          { name: "courseName", weight: 0.4 },
          { name: "teacher", weight: 0.25 },
          { name: "courseCode", weight: 0.15 },
          { name: "scheduleRaw", weight: 0.1 },
          { name: "room", weight: 0.05 },
          { name: "classId", weight: 0.05 },
        ],
        threshold: 0.35,
        ignoreLocation: true,
        minMatchCharLength: 1,
      }),
    [courses],
  );

  const courseSlots = useMemo(
    () => new Map(courses.map((c) => [c.classId, parseScheduleSlots(c.scheduleRaw)])),
    [courses],
  );

  const ticketParsed = useMemo(
    () => ticket.map((t) => ({ item: t, slots: parseScheduleSlots(t.scheduleRaw) })),
    [ticket],
  );

  const personalConflicts = useMemo(() => {
    const matches = new Map<string, string[]>();
    for (const c of courses) {
      if (isCourseEnrolled(c)) continue;
      const slots = courseSlots.get(c.classId) ?? [];
      const names = enrolledParsed
        .filter((e) => slotsOverlap(slots, e.slots))
        .map((e) => e.item.courseName);
      if (names.length) matches.set(c.classId, names);
    }
    return matches;
  }, [courses, courseSlots, isCourseEnrolled, enrolledParsed]);

  const conflicts = useMemo<ConflictPair[]>(() => {
    const pairs: ConflictPair[] = [];
    for (let i = 0; i < ticketParsed.length; i++) {
      const candidate = ticketParsed[i];
      for (const existing of enrolledParsed) {
        if (
          candidate.item.classId !== existing.item.classId &&
          slotsOverlap(candidate.slots, existing.slots)
        ) {
          pairs.push({
            aId: candidate.item.classId,
            aName: candidate.item.courseName,
            bId: existing.item.classId || existing.item.courseCode,
            bName: existing.item.courseName,
            reason: "与教务已选课程冲突",
          });
        }
      }
      for (let j = i + 1; j < ticketParsed.length; j++) {
        const a = ticketParsed[i];
        const b = ticketParsed[j];
        if (groupOf(a.item) === groupOf(b.item)) continue;
        if (slotsOverlap(a.slots, b.slots)) {
          pairs.push({
            aId: a.item.classId,
            aName: `${a.item.courseName}(${a.item.teacher})`,
            bId: b.item.classId,
            bName: `${b.item.courseName}(${b.item.teacher})`,
            reason: "上课时间重叠",
          });
        }
      }
    }
    return pairs;
  }, [ticketParsed, enrolledParsed]);

  const { filteredCourses, categoryCounts } = useMemo(() => {
    const {
      q,
      category,
      campus,
      credits,
      module,
      courseType,
      teacher,
      onlyAvailable,
      hideConflict,
      hideTicketConflict,
      onlyPlanGap,
      avoidBlack,
      onlyRed,
      noEarlyMorning,
      day,
      period,
      sort,
    } = filters;
    const query = q.trim();
    const instructor = teacher.trim().toLowerCase();
    const matches = (query ? fuse.search(query).map((r) => r.item) : courses).filter((c) => {
      if (campus && (c.campus || "unknown") !== campus) return false;
      if (credits && c.credits !== credits) return false;
      if (module && c.module !== module) return false;
      if (courseType && c.courseType !== courseType) return false;
      if (instructor && !c.teacher.toLowerCase().includes(instructor)) return false;
      if (onlyAvailable && c.seats <= 0) return false;
      if (hideConflict && (c.conflictText || personalConflicts.has(c.classId))) return false;
      if (onlyPlanGap && (!c.planTag || c.planTag.priority <= 0)) return false;
      if (onlyRed && c.reputation?.tier !== "red") return false;
      if (avoidBlack && (c.reputation?.tier === "black" || c.reputation?.teacherBlackWarning)) {
        return false;
      }
      if (noEarlyMorning || day || period || (hideTicketConflict && ticketParsed.length)) {
        const slots = courseSlots.get(c.classId) ?? [];
        if (noEarlyMorning && slots.some((s) => s.startPeriod <= 2)) return false;
        if ((day || period) && !slots.some((slot) => matchesMeeting(slot, filters))) return false;
        if (
          hideTicketConflict &&
          ticketParsed.some(
            (tp) =>
              !(tp.item.courseName === c.courseName && groupOf(tp.item) === c.courseName) &&
              slotsOverlap(slots, tp.slots),
          )
        ) {
          return false;
        }
      }
      return true;
    });
    const counts = new Map([["all", matches.length]]);
    for (const c of matches) counts.set(c.category, (counts.get(c.category) ?? 0) + 1);
    const list = category === "all" ? matches : matches.filter((c) => c.category === category);
    if (sort === "seats") list.sort((a, b) => b.seats - a.seats);
    if (sort === "name") list.sort((a, b) => a.courseName.localeCompare(b.courseName, "zh-CN"));
    if (sort === "reputation") {
      list.sort((a, b) => (b.reputation?.score ?? -1) - (a.reputation?.score ?? -1));
    }
    if (sort === "planGap") {
      list.sort((a, b) => (b.planTag?.priority ?? 0) - (a.planTag?.priority ?? 0));
    }
    return { filteredCourses: list, categoryCounts: counts };
  }, [courses, courseSlots, fuse, filters, personalConflicts, ticketParsed]);

  const handleAdminSync = async () => {
    setBusy(true);
    setErr("");
    setMsg("");
    try {
      const res = await syncCoursesAction();
      if (res.error) {
        setErr(res.error);
      } else {
        setMsg(`管理员已刷新全校课程目录，共 ${res.count} 个教学班`);
        const cs = await apiFetch<{ courses: Course[]; syncedAt: number }>("/api/courses");
        setCourses(cs.courses ?? []);
        setSyncedAt(cs.syncedAt ?? Date.now());
      }
    } finally {
      setBusy(false);
    }
  };

  const addToTicket = (c: Course) => {
    if (isCourseEnrolled(c) || ticket.some((t) => t.classId === c.classId)) return;
    setTicket((prev) => [...prev, { ...c, groupKey: c.courseName }]);
    setAnnouncement(`已将${c.courseName}加入志愿`);
  };

  const applyRecommendedPlan = (plan: RecommendedPlan) => {
    const byId = new Map(courses.map((c) => [c.classId, c]));
    const nextTicket: VolunteerItem[] = [];
    for (const item of plan.items) {
      const primary = byId.get(item.classId);
      nextTicket.push({
        ...(primary ?? {
          classId: item.classId,
          category: "",
          endpoint: item.endpoint,
          courseCode: item.courseCode,
          courseName: item.courseName,
          teacher: item.teacher,
          scheduleRaw: item.scheduleRaw,
          room: item.room,
          campus: item.campus,
          creditsNum: item.creditsNum,
          module: item.module,
          capacity: item.capacity,
          seats: item.seats,
          conflictText: "",
          observedAt: 0,
        }),
        groupKey: item.courseName,
      });
      for (const bk of item.backups ?? []) {
        const bkCourse = byId.get(bk.classId);
        if (bkCourse) {
          nextTicket.push({ ...bkCourse, groupKey: item.courseName });
        }
      }
    }
    setTicket(nextTicket);
    setJobName(`智能推荐 · ${plan.title}`);
    setPreviewPlan(null);
    setRightTab("ticket");
    setMsg(`已填入「${plan.title}」共 ${plan.items.length} 组志愿（含替补），请核对后保存或启用任务。`);
  };

  const handleSave = async (armNow: boolean) => {
    if (saving) return false;
    if (ticket.some((t) => isCourseEnrolled(t))) {
      setSaveError("志愿中已有选中的教学班，请移除后再保存。");
      return false;
    }
    if (ticket.length === 0) {
      setSaveError("请先选择至少一门课程");
      return false;
    }
    setSaving(true);
    setSaveError("");
    const payload = {
      name: jobName.trim() || "本轮选课志愿",
      mode,
      watchPolicy,
      fallbackOnConflict,
      watchIntervalMs,
      targets: ticket.map((t, idx) => ({
        groupKey: groupOf(t),
        priority: idx + 1,
        classId: t.classId,
        endpoint: t.endpoint || "bxxkOper",
        courseName: t.courseName,
        teacher: t.teacher,
        scheduleRaw: t.scheduleRaw,
      })),
    };
    const res = editingDraftId
      ? await updateDraftJobAction(editingDraftId, payload, armNow)
      : await createJobAction(payload, armNow);
    if (res.error) {
      setSaveError(res.error);
      setSaving(false);
      return false;
    }
    setTicket([]);
    setEditingDraftId("");
    try {
      window.sessionStorage.removeItem(DRAFT_STORAGE_KEY);
    } catch {
      // Ignore storage errors.
    }
    setSaving(false);
    router.push("/");
    return true;
  };

  const changeFilters = (patch: Partial<Filters>) => {
    setFilters((prev) => ({ ...prev, ...patch }));
    setHoveredCourse(null);
    setMaxResults(PAGE_SIZE);
    listRef.current?.scrollTo({ top: 0 });
  };
  const showPane = (tab: "ticket" | "timetable") => {
    setRightTab(tab);
    setHoveredCourse(null);
  };
  const jumpTo = (section: HTMLElement | null) => {
    section?.focus({ preventScroll: true });
    const target =
      section === catalogRef.current && window.matchMedia("(min-width: 941px)").matches
        ? scheduleRef.current
        : section;
    target?.scrollIntoView({
      behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches ? "instant" : "smooth",
    });
  };
  const alreadySelected = ticket.filter((t) => isCourseEnrolled(t));
  const displayTicket = useMemo<VolunteerItem[]>(() => {
    if (!previewPlan) return ticket;
    const previewItems: VolunteerItem[] = previewPlan.items.map((it) => ({
      classId: it.classId,
      category: "",
      endpoint: it.endpoint,
      courseCode: it.courseCode,
      courseName: `[预览] ${it.courseName}`,
      teacher: it.teacher,
      scheduleRaw: it.scheduleRaw,
      room: it.room,
      capacity: it.capacity,
      seats: it.seats,
      conflictText: "",
      observedAt: 0,
      groupKey: `preview:${it.classId}`,
    }));
    return [...ticket, ...previewItems];
  }, [ticket, previewPlan]);

  return (
    <main className={`workspace ${styles.workspace}`}>
      <div className={`page-heading ${styles.heading}`}>
        <div>
          <h1>{editingDraftId ? "编辑草稿任务" : "选课工作台"}</h1>
          <p>
            全校共 {courses.length} 个教学班
            {!!syncedAt && (
              <>
                {" · "}
                {new Date(syncedAt).toLocaleString("zh-CN", {
                  timeZone: "Asia/Shanghai",
                  hour12: false,
                  month: "numeric",
                  day: "numeric",
                  hour: "2-digit",
                  minute: "2-digit",
                })}{" "}
                更新
              </>
            )}
            {initialReputationDegraded && " · 口碑库降级中"}
          </p>
        </div>
        {user?.role === "admin" && (
          <button
            type="button"
            className={`btn ${styles.syncCatalog}`}
            onClick={handleAdminSync}
            disabled={busy || saving}
          >
            <RefreshCw size={16} className={busy ? "animate-spin" : ""} />
            <span>{busy ? "更新中…" : "刷新全校目录"}</span>
          </button>
        )}
      </div>

      <SmartRecommenderPanel
        hasPlan={initialHasPlan}
        onApplyPlan={applyRecommendedPlan}
        onPreviewPlan={setPreviewPlan}
        activePreviewStrategy={previewPlan?.strategy ?? ""}
      />

      {msg && <p className="notice success" role="status">{msg}</p>}
      {err && <p className="notice error" role="alert">{err}</p>}
      <div className="sr-only" role="status">{announcement}</div>

      <div className={styles.columns}>
        <section ref={catalogRef} tabIndex={-1} className={`glass-panel ${styles.catalog}`} aria-label="全校课程">
          <CourseFilters
            courses={courses}
            counts={categoryCounts}
            filters={filters}
            update={changeFilters}
            hasPlan={initialHasPlan}
          />
          <div ref={listRef} className={styles.results}>
            {filteredCourses.length === 0 ? (
              <div className={styles.empty}>
                <SearchX size={30} />
                <strong>{courses.length ? "没有符合条件的课程" : "课程目录暂无数据"}</strong>
                {courses.length > 0 && (
                  <button type="button" className={styles.textButton} onClick={() => changeFilters(defaults)}>
                    清空搜索和筛选条件
                  </button>
                )}
              </div>
            ) : (
              filteredCourses.slice(0, maxResults).map((course) => {
                const isEnrolled = isCourseEnrolled(course);
                const picked = ticket.some((item) => item.classId === course.classId);
                const clashes = personalConflicts.get(course.classId);
                const periods = courseSlots.get(course.classId) ?? [];
                const first = periods.find((slot) => matchesMeeting(slot, filters));
                const rep = course.reputation;
                const badgeStyle = rep ? badgeColors(rep.tier) : null;
                return (
                  <article
                    key={course.classId}
                    className={styles.course}
                    data-picked={picked}
                    onMouseEnter={() => setHoveredCourse(course)}
                    onMouseLeave={() => setHoveredCourse(null)}
                    onFocus={() => setHoveredCourse(course)}
                    onBlur={() => setHoveredCourse(null)}
                  >
                    <div className={styles.day} aria-hidden="true">
                      {first ? (
                        <>
                          <strong>{DAY_LABELS[first.day - 1]}</strong>
                          <span>
                            {first.startPeriod}
                            {first.endPeriod !== first.startPeriod && `–${first.endPeriod}`} 节
                          </span>
                        </>
                      ) : (
                        <CalendarDays size={21} />
                      )}
                    </div>
                    <div className={styles.info}>
                      <div style={{ display: "flex", alignItems: "center", gap: 6, flexWrap: "wrap" }}>
                        <h2 style={{ margin: 0 }}>{course.courseName}</h2>
                        {course.planTag && course.planTag.priority > 0 && (
                          <span
                            style={{
                              fontSize: 11,
                              padding: "2px 7px",
                              borderRadius: 6,
                              background: "var(--accent-soft)",
                              color: "var(--accent-ink)",
                              fontWeight: 600,
                            }}
                          >
                            {course.planTag.label}
                          </span>
                        )}
                        {rep && badgeStyle && rep.entryId && (
                          <Link
                            href={`/reputation/${encodeURIComponent(rep.entryId)}`}
                            title={rep.matchNote || "点击查看口碑详情"}
                            style={{
                              fontSize: 11.5,
                              padding: "2px 8px",
                              borderRadius: 999,
                              background: badgeStyle.bg,
                              color: badgeStyle.fg,
                              fontWeight: 650,
                              textDecoration: "none",
                            }}
                            onClick={(e) => e.stopPropagation()}
                          >
                            {badgeStyle.label}
                            {rep.score !== undefined ? ` ${rep.score.toFixed(1)}` : ""}
                            {rep.lowSample ? " · 低样本" : ""}
                            {rep.matchLevel === "teacher_only" ? " · 同师" : rep.matchLevel === "course_only" ? " · 同课" : ""}
                          </Link>
                        )}
                      </div>
                      <div className={styles.meta}>
                        {course.teacher && <span>{course.teacher}</span>}
                        {course.credits && <span>{course.credits} 学分</span>}
                        <span>{course.campus || "校区未标明"}</span>
                        <span data-seats={course.seats > 0}>
                          余 {course.seats} / {course.capacity}
                        </span>
                      </div>
                      <div className={styles.subject}>
                        {[course.courseCode, course.category, course.module].filter(Boolean).join(" · ")}
                        {rep?.teacherBlackWarning && rep.tier !== "black" ? " · ⚠ 该教师另有避雷记录" : ""}
                      </div>
                    </div>
                    <div className={styles.timing}>
                      <div className={styles.when}>
                        <Clock3 size={13} />
                        <span>{formatText(course.scheduleRaw) || "时间待定"}</span>
                      </div>
                      {!!course.room && (
                        <div className={styles.when}>
                          <MapPin size={13} />
                          <span>{formatText(course.room)}</span>
                        </div>
                      )}
                      {clashes ? (
                        <p className={styles.clash}>
                          与{clashes.map((name) => `《${name}》`).join("、")}时间重叠
                        </p>
                      ) : (
                        !!course.conflictText && <p className={styles.clash}>教务冲突 · {course.conflictText}</p>
                      )}
                    </div>
                    <button
                      type="button"
                      className={styles.add}
                      disabled={isEnrolled || picked || saving}
                      onClick={() => addToTicket(course)}
                      aria-label={`${isEnrolled ? "教务已选" : picked ? "已加入" : "加入志愿"} · ${course.courseName}`}
                    >
                      {isEnrolled || picked ? <Check size={16} /> : <Plus size={16} />}
                      {isEnrolled ? "教务已选" : picked ? "已加入" : "加入志愿"}
                    </button>
                  </article>
                );
              })
            )}
            {maxResults < filteredCourses.length && (
              <button
                type="button"
                className={styles.more}
                onClick={() => setMaxResults(maxResults + PAGE_SIZE)}
              >
                显示更多 · 还有 {filteredCourses.length - maxResults} 个教学班
              </button>
            )}
          </div>
          <div className={styles.foot}>
            <span role="status">
              {filteredCourses.length} 个结果 · 已加入 <strong>{ticket.length}</strong>
            </span>
            <button
              type="button"
              className={ticket.length ? "btn primary small" : "btn quiet small"}
              onClick={() => {
                showPane("ticket");
                requestAnimationFrame(() => jumpTo(planRef.current));
              }}
            >
              查看任务编排 <ArrowDown size={15} />
            </button>
          </div>
        </section>

        <section className={styles.sidebar} aria-label="志愿与课表" data-pane={rightTab} tabIndex={0}>
          <div className={`segmented ${styles.views}`} role="group" aria-label="切换视图">
            <button
              type="button"
              onClick={() => showPane("timetable")}
              data-active={rightTab === "timetable"}
              aria-pressed={rightTab === "timetable"}
            >
              <CalendarDays size={16} /> 周课表
            </button>
            <button
              type="button"
              onClick={() => showPane("ticket")}
              data-active={rightTab === "ticket"}
              aria-pressed={rightTab === "ticket"}
            >
              <Layers size={16} /> 任务编排 <span>{ticket.length}</span>
            </button>
          </div>
          <div ref={scheduleRef} tabIndex={-1} className={`glass-panel ${styles.timetable}`}>
            <div className={styles.paneHeading}>
              <h2>
                <CalendarDays size={19} />周课表{previewPlan ? `（含「${previewPlan.title}」预览）` : ""}
              </h2>
              <div className={styles.sync}>
                <button
                  className={styles.refresh}
                  type="button"
                  onClick={personal.refresh}
                  disabled={personal.loading || !user}
                >
                  <RefreshCw size={14} className={personal.loading ? "animate-spin" : ""} />
                  刷新课表
                </button>
              </div>
            </div>
            <WeeklyTimetable enrolled={enrolled} ticket={displayTicket} hoveredCourse={hoveredCourse} />
          </div>
          <div ref={planRef} tabIndex={-1} className={`glass-panel ${styles.plan}`}>
            <div className={styles.paneHeading}>
              <h2>
                <Layers size={19} />任务编排 <span>{ticket.length}</span>
              </h2>
              <button type="button" className={styles.refresh} onClick={() => jumpTo(catalogRef.current)}>
                <ArrowUp size={15} />返回选课
              </button>
            </div>
            {alreadySelected.length > 0 && (
              <p role="alert" className={styles.alert}>
                教务已选中{alreadySelected.map((t) => `《${t.courseName}》`).join("、")}，请从志愿单移除。
              </p>
            )}
            <VolunteerWorkbench
              ticket={ticket}
              setTicket={setTicket}
              enrolled={enrolled}
              conflicts={conflicts}
              settings={settings}
              jobName={jobName}
              setJobName={setJobName}
              editingDraftId={editingDraftId}
              mode={mode}
              setMode={setMode}
              watchPolicy={watchPolicy}
              setWatchPolicy={setWatchPolicy}
              fallbackOnConflict={fallbackOnConflict}
              setFallbackOnConflict={setFallbackOnConflict}
              watchIntervalMs={watchIntervalMs}
              setWatchIntervalMs={setWatchIntervalMs}
              busy={saving}
              saveError={saveError}
              clearError={() => setSaveError("")}
              alreadySelected={alreadySelected.length > 0}
              onSave={handleSave}
              onTimetable={() => {
                showPane("timetable");
                requestAnimationFrame(() => jumpTo(scheduleRef.current));
              }}
              onBrowse={() => jumpTo(catalogRef.current)}
            />
          </div>
        </section>
      </div>
    </main>
  );
}

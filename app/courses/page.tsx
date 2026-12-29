"use client";

import Fuse from "fuse.js";
import {
  ArrowDown, ArrowUp, CalendarDays, Check, Clock3, Layers,
  MapPin, Plus, RefreshCw, SearchX,
} from "lucide-react";
import styles from "./courses.module.css";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useMemo, useRef, useState } from "react";
import { NavShell } from "@/components/NavShell";
import { VolunteerWorkbench } from "@/components/VolunteerWorkbench";
import { type VolunteerItem, WeeklyTimetable } from "@/components/WeeklyTimetable";
import { usePersonalTimetable } from "@/lib/usePersonalTimetable";
import { apiFetch } from "@/lib/api";
import { DAY_LABELS, parseScheduleSlots, slotsOverlap } from "@/lib/schedule";
import type { ConflictPair, Course, GlobalSettings, JwxtStatus, User } from "@/lib/types";
import { CourseFilters, defaults, matchesMeeting, type Filters } from "./CourseFilters";

const PAGE_SIZE = 50;
const formatText = (value: string) => value.replace(/<br\s*\/?>|[\r\n]+/gi, " / ");
const groupOf = (item: VolunteerItem) => item.groupKey.trim() || item.courseName;

export default function CoursesPage() {
  const router = useRouter();
  const [user, setUser] = useState<User | null>(null);
  const personal = usePersonalTimetable(user?.id);
  const enrolled = useMemo(() => personal.data?.courses ?? [], [personal.data]);
  const enrolledIds = useMemo(() => new Set(enrolled.map((item) => item.classId).filter(Boolean)), [enrolled]);
  const enrolledParsed = useMemo(() => enrolled.map((item) => ({item, slots: parseScheduleSlots(item.scheduleRaw)})), [enrolled]);
  const [engineOk, setEngineOk] = useState(false);
  const [jwxtStatus, setJwxtStatus] = useState<JwxtStatus | null>(null);
  const [settings, setSettings] = useState<GlobalSettings | null>(null);

  const [courses, setCourses] = useState<Course[]>([]);
  const [syncedAt, setSyncedAt] = useState<number>(0);

  // Instant Fuse.js search & multi-dimensional filters
  const [filters, setFilters] = useState<Filters>(defaults);

  // Volunteer workbench state
  const [ticket, setTicket] = useState<VolunteerItem[]>([]);
  const [hoveredCourse, setHoveredCourse] = useState<Course | null>(null);
  const [rightTab, setRightTab] = useState<"ticket" | "timetable">("timetable");
  const catalogRef = useRef<HTMLElement>(null);
  const scheduleRef = useRef<HTMLDivElement>(null);
  const planRef = useRef<HTMLDivElement>(null);
  const [maxResults, setMaxResults] = useState(PAGE_SIZE);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState("");
  const [announcement, setAnnouncement] = useState("");
  const listRef = useRef<HTMLDivElement>(null);
  const [jobName, setJobName] = useState("本轮选课志愿");
  const [mode, setMode] = useState<"scheduled" | "watch">("scheduled");
  const [watchIntervalMs, setWatchIntervalMs] = useState(1500);

  const [msg, setMsg] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    async function loadAll() {
      try {
        const me = await apiFetch<{ user: User }>("/api/auth/me", { signal });
        if (signal.aborted) return;
        setUser(me.user);
        const [jw, eng, gs, cs] = await Promise.all([
          apiFetch<JwxtStatus>("/api/jwxt/status", { signal }),
          apiFetch<{ ok: boolean }>("/api/engine/health", { signal }),
          apiFetch<GlobalSettings>("/api/settings/public", { signal }),
          apiFetch<{ courses: Course[]; syncedAt: number }>("/api/courses", { signal }),
        ]);
        if (signal.aborted) return;
        setJwxtStatus(jw);
        setEngineOk(Boolean(eng.ok));
        setSettings(gs);
        setCourses(cs.courses ?? []);
        setSyncedAt(cs.syncedAt ?? 0);
      } catch (e) {
        if (signal.aborted) return;
        if ((e as {status?:number}).status === 401) router.push("/login");
        else setErr("课程目录加载失败，请刷新页面重试。");
      } finally {
        if (!signal.aborted) setLoading(false);
      }
    }
    void loadAll();
    const timer = setInterval(() => {
      if (!document.hidden) {
        apiFetch<GlobalSettings>("/api/settings/public", { signal }).then(setSettings).catch(() => {});
      }
    }, 60000);
    return () => {
      controller.abort();
      clearInterval(timer);
    };
  }, [router]);

  // Pre-build Fuse.js index once whenever catalog updates (<1ms query time)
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

  // Pre-parse ticket slots for fast conflict filtering
  const ticketParsed = useMemo(
    () => ticket.map((t) => ({ item: t, slots: parseScheduleSlots(t.scheduleRaw) })),
    [ticket],
  );

  const personalConflicts = useMemo(() => {
    const matches = new Map<string, string[]>();
    for (const c of courses) {
      if (enrolledIds.has(c.classId)) continue;
      const slots = parseScheduleSlots(c.scheduleRaw);
      const names = enrolledParsed.filter((e) => slotsOverlap(slots, e.slots)).map((e) => e.item.courseName);
      if (names.length) matches.set(c.classId, names);
    }
    return matches;
  }, [courses, enrolledIds, enrolledParsed]);

  // Compute cross-group conflicts in real time
  const conflicts = useMemo<ConflictPair[]>(() => {
    const pairs: ConflictPair[] = [];
    for (let i = 0; i < ticketParsed.length; i++) {
      const candidate = ticketParsed[i];
      for (const existing of enrolledParsed) {
        if (candidate.item.classId !== existing.item.classId && slotsOverlap(candidate.slots, existing.slots)) {
          pairs.push({
            aId: candidate.item.classId, aName: candidate.item.courseName,
            bId: existing.item.classId || existing.item.courseCode, bName: existing.item.courseName,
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

  // Count within the current search and filters, before applying the active tab.
  const { filteredCourses, categoryCounts } = useMemo(() => {
    const { q, category, campus, credits, module, courseType, teacher, onlyAvailable,
      hideConflict, hideTicketConflict, day, period, sort } = filters;
    const query = q.trim();
    const instructor = teacher.trim().toLowerCase();
    const matches = (query ? fuse.search(query).map(r => r.item) : courses).filter(c => {
      if (campus && (c.campus || "unknown") !== campus) return false;
      if (credits && c.credits !== credits) return false;
      if (module && c.module !== module) return false;
      if (courseType && c.courseType !== courseType) return false;
      if (instructor && !c.teacher.toLowerCase().includes(instructor)) return false;
      if (onlyAvailable && c.seats <= 0) return false;
      if (hideConflict && (c.conflictText || personalConflicts.has(c.classId))) return false;
      if (day || period || (hideTicketConflict && ticketParsed.length)) {
        const slots = parseScheduleSlots(c.scheduleRaw);
        // A weekday and period must refer to the same meeting of a multi-day class.
        if ((day || period) && !slots.some(slot => matchesMeeting(slot, filters))) return false;
        if (hideTicketConflict && ticketParsed.some(tp =>
          groupOf(tp.item) !== c.courseName && slotsOverlap(slots, tp.slots)
        )) return false;
      }
      return true;
    });
    const counts = new Map([["all", matches.length]]);
    for (const c of matches) counts.set(c.category, (counts.get(c.category) ?? 0) + 1);
    const list = category === "all" ? matches : matches.filter(c => c.category === category);
    if (sort === "seats") list.sort((a, b) => b.seats - a.seats);
    if (sort === "name") list.sort((a, b) => a.courseName.localeCompare(b.courseName, "zh-CN"));
    return { filteredCourses: list, categoryCounts: counts };
  }, [courses, fuse, filters, personalConflicts, ticketParsed]);

  const handleAdminSync = async () => {
    setBusy(true);
    setErr("");
    setMsg("");
    try {
      const res = await apiFetch<{ count: number; syncedAt: number }>("/api/courses/sync", { method: "POST" });
      setMsg(`管理员已刷新全校课程目录，共 ${res.count} 个教学班`);
      setSyncedAt(res.syncedAt);
      const cs = await apiFetch<{ courses: Course[] }>("/api/courses");
      setCourses(cs.courses ?? []);
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };

  const addToTicket = (c: Course) => {
    if (enrolledIds.has(c.classId) || ticket.some((t) => t.classId === c.classId)) return;
    setTicket((prev) => [...prev, { ...c, groupKey: c.courseName }]);
    setAnnouncement(`已将${c.courseName}加入志愿`);
  };

  const handleSave = async (armNow: boolean) => {
    if (saving) return false;
    if (ticket.some((t) => enrolledIds.has(t.classId))) {
      setSaveError("志愿中已有选中的教学班，请移除后再保存。");
      return false;
    }
    if (ticket.length === 0) {
      setSaveError("请先选择至少一门课程");
      return false;
    }
    setSaving(true);
    setSaveError("");
    try {
      await apiFetch("/api/jobs", {
        method: "POST",
        body: JSON.stringify({
          name: jobName.trim() || "本轮选课志愿",
          mode,
          fireAt: settings?.fireAt ?? 0,
          watchIntervalMs,
          armNow,
          targets: ticket.map((t, idx) => ({
            groupKey: groupOf(t),
            priority: idx + 1,
            classId: t.classId,
            endpoint: t.endpoint,
            courseName: t.courseName,
            teacher: t.teacher,
            scheduleRaw: t.scheduleRaw,
          })),
        }),
      });
      setTicket([]);
      setSaving(false);
      router.push("/");
      return true;
    } catch (e) {
      setSaveError(e instanceof Error ? e.message : String(e));
      setSaving(false);
      return false;
    }
  };

  const changeFilters = (patch: Partial<Filters>) => {
    setFilters(prev => ({ ...prev, ...patch }));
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
    // Returning to the catalog restores the timetable without moving the course list.
    const target = section === catalogRef.current && window.matchMedia("(min-width: 941px)").matches
      ? scheduleRef.current : section;
    target?.scrollIntoView({ behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches ? "instant" : "smooth" });
  };
  const alreadySelected = ticket.filter((t) => enrolledIds.has(t.classId));
  const views = (
    <>
      <button type="button" onClick={() => showPane("timetable")}
        data-active={rightTab === "timetable"} aria-pressed={rightTab === "timetable"}>
        <CalendarDays size={16} /> 周课表
      </button>
      <button type="button" onClick={() => showPane("ticket")}
        data-active={rightTab === "ticket"} aria-pressed={rightTab === "ticket"}>
        <Layers size={16} /> 任务编排 <span>{ticket.length}</span>
      </button>
    </>
  );

  return (
    <div className={styles.page}>
      <NavShell username={user?.username} role={user?.role} engineOk={engineOk} jwxtStatus={jwxtStatus?.status} />
      <main className={`workspace ${styles.workspace}`}>
        <div className={`page-heading ${styles.heading}`}>
          <div>
            <h1>选课工作台</h1>
            <p>{loading ? "正在读取课程目录…" : `全校共 ${courses.length} 个教学班`}
              {!!syncedAt && <> · {new Date(syncedAt).toLocaleString("zh-CN", {
                timeZone: "Asia/Shanghai", hour12: false, month: "numeric", day: "numeric", hour: "2-digit", minute: "2-digit",
              })} 更新</>}</p>
          </div>
          {user?.role === "admin" && (
            <button type="button" className={`btn ${styles.syncCatalog}`} aria-label={busy ? "更新中…" : "刷新全校目录"} title="刷新全校目录" onClick={handleAdminSync} disabled={busy || saving}>
              <RefreshCw size={16} className={busy ? "animate-spin" : ""} />
              <span>{busy ? "更新中…" : "刷新全校目录"}</span>
            </button>
          )}
        </div>
        {msg && <p className="notice success" role="status">{msg}</p>}
        {err && <p className="notice error" role="alert">{err}</p>}
        <div className="sr-only" role="status">{announcement}</div>
        <div className={styles.columns}>
          <section ref={catalogRef} tabIndex={-1} className={`glass-panel ${styles.catalog}`} aria-label="全校课程">
            <CourseFilters courses={courses} counts={categoryCounts} filters={filters} update={changeFilters} />
            <div ref={listRef} className={styles.results} aria-busy={loading}>
              {loading ? <div className={styles.loading} aria-label="正在加载"><div /><div /><div /></div>
              : filteredCourses.length === 0 ? (
                <div className={styles.empty}>
                  <SearchX size={30} />
                  <strong>{courses.length ? "没有符合条件的课程" : "课程目录暂无数据"}</strong>
                  {courses.length > 0 && <button type="button" className={styles.textButton} onClick={() => changeFilters(defaults)}>清空搜索和筛选条件</button>}
                </div>
              ) : filteredCourses.slice(0, maxResults).map((course) => {
                const enrolled = enrolledIds.has(course.classId);
                const picked = ticket.some((item) => item.classId === course.classId);
                const clashes = personalConflicts.get(course.classId);
                const periods = parseScheduleSlots(course.scheduleRaw);
                const first = periods.find(slot => matchesMeeting(slot, filters));
                return (
                  <article key={course.classId} className={styles.course} data-picked={picked}
                    onMouseEnter={() => setHoveredCourse(course)} onMouseLeave={() => setHoveredCourse(null)}
                    onFocus={() => setHoveredCourse(course)} onBlur={() => setHoveredCourse(null)}>
                    <div className={styles.day} aria-hidden="true">
                      {first ? <><strong>{DAY_LABELS[first.day-1]}</strong><span>
                        {first.startPeriod}{first.endPeriod !== first.startPeriod && `–${first.endPeriod}`} 节</span></> : <CalendarDays size={21} />}
                    </div>
                    <div className={styles.info}>
                      <h2>{course.courseName}</h2>
                      <div className={styles.meta}>
                        {course.teacher && <span>{course.teacher}</span>}
                        {course.credits && <span>{course.credits} 学分</span>}
                        <span>{course.campus || "校区未标明"}</span>
                        <span data-seats={course.seats > 0}>余 {course.seats} / {course.capacity}</span>
                      </div>
                      <div className={styles.subject}>
                        {[course.courseCode, course.category, course.module].filter(Boolean).join(" · ")}
                      </div>
                    </div>
                    <div className={styles.timing}>
                      <div className={styles.when}><Clock3 size={13} /><span>{formatText(course.scheduleRaw) || "时间待定"}</span></div>
                      {!!course.room && <div className={styles.when}><MapPin size={13} /><span>{formatText(course.room)}</span></div>}
                      {clashes ? <p className={styles.clash}>与{clashes.map((name) => `《${name}》`).join("、")}时间重叠</p>
                        : !!course.conflictText && <p className={styles.clash}>教务冲突 · {course.conflictText}</p>}
                    </div>
                    <button type="button" className={styles.add} disabled={enrolled || picked || saving} onClick={() => addToTicket(course)}
                      aria-label={`${enrolled ? "教务已选" : picked ? "已加入" : "加入志愿"} · ${course.courseName} · ${course.teacher} · ${course.classId}`}
                      title={`课号 ${course.courseCode} · 教学班 ${course.classId}`}>
                      {enrolled || picked ? <Check size={16} /> : <Plus size={16} />}
                      {enrolled ? "教务已选" : picked ? "已加入" : "加入志愿"}
                    </button>
                  </article>
                );
              })}
              {maxResults < filteredCourses.length && <button type="button" className={styles.more} onClick={() => setMaxResults(maxResults + PAGE_SIZE)}>
                显示更多 · 还有 {filteredCourses.length-maxResults} 个教学班
              </button>}
            </div>
            <div className={styles.foot}>
              <span role="status">{filteredCourses.length} 个结果 · 已加入 <strong>{ticket.length}</strong></span>
              <button type="button" className={ticket.length ? "btn primary small" : "btn quiet small"}
                onClick={() => { showPane("ticket"); requestAnimationFrame(() => jumpTo(planRef.current)); }}>查看任务编排 <ArrowDown size={15} /></button>
            </div>
          </section>
          <section className={styles.sidebar} aria-label="志愿与课表" data-pane={rightTab} tabIndex={0}>
            <div className={`segmented ${styles.views}`} role="group" aria-label="切换视图">{views}</div>
            <div ref={scheduleRef} tabIndex={-1} className={`glass-panel ${styles.timetable}`}>
              <div className={styles.paneHeading}>
                <h2><CalendarDays size={19} />周课表</h2>
                <div className={styles.sync}>
                  <span role="status">{personal.data ? (
                    <>教务已选 <strong>{enrolled.length}</strong> 门 · {personal.error ? "上次同步" : "已同步"} {new Date(personal.data.syncedAt).toLocaleTimeString("zh-CN", {hour12:false})}</>
                  ) : personal.loading ? "正在同步课表…" : "个人课表未同步"}</span>
                  <button className={styles.refresh} type="button" aria-label="刷新个人课表" onClick={personal.refresh} disabled={personal.loading || !user}>
                    <RefreshCw size={14} className={personal.loading ? "animate-spin" : ""} />刷新课表
                  </button>
                </div>
              </div>
              {personal.error && <div className={styles.alert} role="alert">
                {personal.error}。{personal.data ? "当前显示上次同步结果。" : "暂时只显示志愿。"}
                <Link href="/connect">检查教务连接</Link>
              </div>}
              <WeeklyTimetable enrolled={enrolled} ticket={ticket} hoveredCourse={hoveredCourse} />
            </div>
            <div ref={planRef} tabIndex={-1} className={`glass-panel ${styles.plan}`}>
              <div className={styles.paneHeading}>
                <h2><Layers size={19} />任务编排 <span>{ticket.length}</span></h2>
                <button type="button" className={styles.refresh} onClick={() => jumpTo(catalogRef.current)}><ArrowUp size={15} />返回选课</button>
              </div>
              {personal.error && <div className={styles.alert} role="alert">
                {personal.error}。{personal.data ? "当前显示上次同步结果。" : "暂时只检查志愿之间的冲突。"}
                <Link href="/connect">检查教务连接</Link>
              </div>}
              {alreadySelected.length > 0 && <p role="alert" className={styles.alert}>
                教务已选中{alreadySelected.map((t) => `《${t.courseName}》`).join("、")}，请从志愿单移除。
              </p>}
              <VolunteerWorkbench ticket={ticket} setTicket={setTicket} conflicts={conflicts} settings={settings}
                jobName={jobName} setJobName={setJobName} mode={mode} setMode={setMode}
                watchIntervalMs={watchIntervalMs} setWatchIntervalMs={setWatchIntervalMs}
                busy={saving} saveError={saveError} clearError={() => setSaveError("")}
                alreadySelected={alreadySelected.length > 0} onSave={handleSave}
                onTimetable={() => { showPane("timetable"); requestAnimationFrame(() => jumpTo(scheduleRef.current)); }} onBrowse={() => jumpTo(catalogRef.current)} />
            </div>
          </section>
        </div>
      </main>
    </div>
  );
}

"use client";

import {
  Activity, AlarmClock, ArrowRight, BookOpen, CalendarDays, CheckCircle2,
  ChevronDown, ChevronRight, CircleAlert, CircleCheck, Clock3, FilePenLine,
  ListChecks, LoaderCircle, Pause, Plus, Radio, RefreshCw, Send, Timer, X,
} from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { memo, useCallback, useEffect, useRef, useState } from "react";
import { NavShell } from "@/components/NavShell";
import { apiFetch, useTelemetryStream } from "@/lib/api";
import { campusTime, scheduleName, roundName } from "@/lib/round";
import type { GlobalSettings, JobEvent, Attempt, CalibrationResult, Job, JwxtStatus, User, TelemetryEvent } from "@/lib/types";
import styles from "./terminal.module.css";

const stages: Record<string, string> = {
  started: "开始", round: "轮次", login: "登录", login_failed: "登录失败", clock: "校时",
  batch_check: "等待批次", batch_ready: "批次可选", batch_stop: "批次异常",
  candidate: "资格预检", dispatch: "交付引擎", warmup_ready: "连接预热", wave_fired: "开始提交",
  attempt_result: "教务响应", confirmed: "已选确认", unconfirmed: "待核对", job_finished: "执行结束",
  session_expired: "会话失效", failed: "失败", circuit_tripped: "暂停提交", group_completed: "志愿组完成",
  session_heartbeat: "教务心跳", job_audit: "任务动态", clock_sample: "时钟采样", seat_delta: "余量变化",
};
const sources = { scheduled: "定时", manual: "手动", watch: "捡漏" };
const statusNames = {
  draft: "草稿", armed: "已启用", running: "执行中", succeeded: "已成功", partial: "部分成功", failed: "未成功", cancelled: "已取消",
};
const outcomes: Record<string, string> = {
  filled: "选课成功", full: "已满员", duplicate: "已选过", not_open_yet: "未到时间",
  auth_expired: "登录过期", rate_limited: "请求受限", transport_error: "网络异常", invalid_response: "结果不明",
};
const targetStatuses = { pending: "等待提交", submitted: "已提交", skipped: "已跳过", failed: "未成功" };
const filters = { all: "全部", active: "进行中", draft: "草稿", ended: "已结束" };
type Filter = keyof typeof filters;
type Action = "arm" | "disarm" | "fire";

function group(job: Job): Filter {
  return job.status === "draft" ? "draft" : job.status === "armed" || job.status === "running" ? "active" : "ended";
}

function modeName(job: Job) {
  if (job.mode === "watch") return "余量捡漏";
  return job.personalRound ? `个人${roundName(job.personalRound)}` : "定时选课";
}

function stamp(ms: number) {
  if (!ms) return "—";
  return new Date(ms + 8 * 3600000).toISOString().slice(5, 23).replace("T", " ");
}

function countdown(ms: number) {
  const seconds = Math.ceil(ms / 1000);
  const days = Math.floor(seconds / 86400);
  const rest = [Math.floor(seconds / 3600) % 24, Math.floor(seconds / 60) % 60, seconds % 60];
  return `${days ? days + " 天 " : ""}${rest.map((n) => String(n).padStart(2, "0")).join(":")}`;
}

function ClockFace({ now }: { now: number }) {
  const seconds = Math.floor(now / 1000) + 8 * 3600;
  return (
    <svg className={styles.dial} viewBox="0 0 120 120" aria-hidden="true">
      <circle cx="60" cy="60" r="58.5" fill="var(--glass)" stroke="var(--surface-base)" strokeWidth="2" />
      {Array.from({ length: 60 }, (_, i) => (
        <path key={i} transform={`rotate(${i * 6} 60 60)`} d={i % 5 === 0 ? "M60 9v6" : "M60 9v2"}
          stroke={i % 5 ? "var(--text-tertiary)" : "currentColor"} strokeLinecap="round" strokeWidth={i % 5 ? 1 : 2} />
      ))}
      {now > 0 && (
        <g strokeLinecap="round">
          <path d="M60 60V35" stroke="currentColor" strokeWidth="5" transform={`rotate(${seconds % 43200 / 120} 60 60)`} />
          <path d="M60 60V21" stroke="currentColor" strokeWidth="3" transform={`rotate(${seconds % 3600 / 10} 60 60)`} />
          <path d="M60 70V16" stroke="var(--accent-ink)" strokeWidth="1.75" transform={`rotate(${seconds % 60 * 6} 60 60)`} />
          <circle cx="60" cy="60" r="3.5" fill="var(--accent-ink)" />
        </g>
      )}
    </svg>
  );
}

function Schedule({ jobs, settings, now, sample }: {
  jobs: Job[]; settings: GlobalSettings | null; now: number; sample?: TelemetryEvent;
}) {
  const [calibrating, setCalibrating] = useState(false);
  const [manual, setManual] = useState<{ result: CalibrationResult; prior?: TelemetryEvent } | null>(null);
  const [error, setError] = useState("");
  const measured = sample === manual?.prior ? undefined : sample?.payload;
  const clock = measured && typeof measured.server_offset_ms === "number" && typeof measured.rtt_p50_us === "number"
    && typeof measured.rtt_p99_us === "number" ? measured as CalibrationResult : manual?.result;

  const calibrate = async () => {
    setCalibrating(true);
    setError("");
    try {
      const result = await apiFetch<CalibrationResult>("/api/engine/calibrate", {
        method: "POST", body: JSON.stringify({ samples: 8 }),
      });
      setManual({ result, prior: sample });
    } catch (e) {
      setError(e instanceof Error ? e.message.replace(/^calibrate failed \(\d+\): /, "校时失败，") : "教务校时失败，请稍后重试。");
    } finally { setCalibrating(false); }
  };

  // A scheduled job enters "running" while the server is still preparing it.
  const next = jobs.filter((j) => group(j) === "active" && j.mode === "scheduled" && j.fireAt > 0)
    .sort((a, b) => a.fireAt - b.fireAt)[0];
  const fireAt = next?.fireAt ?? settings?.fireAt ?? 0;
  const round = settings ? scheduleName(settings) : "";
  const waiting = now && fireAt > now;
  const schedule = !settings ? "正在获取开抢时间" : settings.fireMode === "manual" ? "管理员手动设置"
    : settings.roundSyncError || (settings.fireAt ? "教务自动同步" : "教务暂未公布开抢时间");
  const title = next ? (waiting ? "距下次任务执行" : "定时任务") : settings?.fireMode === "auto" ? `${round}选课` : "选课时间";
  const value = !now || (!settings && !next) ? "—" : waiting ? countdown(fireAt - now)
    : !fireAt ? "时间待定" : next ? (next.status === "running" ? "执行中" : "等待执行") : "已到开抢时间";

  return (
    <section className={`glass-panel ${styles.schedule}`} aria-label="选课时间">
      <div className={styles.clockGroup}>
        <ClockFace now={now} />
        <div>
          <h2>{title}</h2>
          <div className={styles.countdown}>{value}</div>
          <p>{next ? next.name : schedule}{fireAt > 0 && <> · {campusTime(fireAt)}</>}</p>
          {!next && waiting ? <p>尚未启用定时任务</p> : null}
          {next && settings && (next.personalRound || next.fireAt !== settings.fireAt) ? (
            <p>全员{round} · {campusTime(settings.fireAt)}</p>
          ) : null}
        </div>
      </div>
      <div className={styles.timeInfo}>
        <div className={styles.timeRow}>
          <div>
            <span>北京时间</span>
            <time>{now ? stamp(now).slice(6, 14) : "—"}</time>
          </div>
          <button type="button" className="btn small" onClick={calibrate} disabled={calibrating}>
            <RefreshCw size={15} className={calibrating ? styles.spin : undefined} />{calibrating ? "校时中" : "校准教务时钟"}
          </button>
        </div>
        {clock ? (
          <div className={styles.metrics}>
            <p>教务偏移 {clock.server_offset_ms.toFixed(1)} ms</p>
            <p>RTT P50 / P99　{clock.rtt_p50_us} / {clock.rtt_p99_us} µs</p>
            {Math.abs(clock.server_offset_ms) > 5000 && <p>教务比服务器{clock.server_offset_ms < 0 ? "慢" : "快"} {(Math.abs(clock.server_offset_ms) / 1000).toFixed(2)} 秒，建议检查主机对时。</p>}
          </div>
        ) : <p>定时任务执行前会自动校准教务时钟</p>}
        {error && <p className={styles.error} role="alert">{error}</p>}
      </div>
    </section>
  );
}

function Status({ job }: { job: Job }) {
  return <span className={styles.status} data-status={job.status}>{statusNames[job.status] ?? job.status}</span>;
}

function JobDetails({ job, now, event, reload }: {
  job: Job; now: number; event?: TelemetryEvent; reload: () => Promise<void>;
}) {
  const [tab, setTab] = useState<"courses" | "history" | "attempts">("courses");
  const [records, setRecords] = useState<{ history: JobEvent[]; attempts: Attempt[] } | null>(null);
  const [error, setError] = useState("");
  const [action, setAction] = useState<Action | null>(null);
  const [acting, setActing] = useState(false);
  const modal = useRef<HTMLDialogElement>(null);
  const [retry, setRetry] = useState(0);
  const [loadError, setLoadError] = useState(false);
  const targets = [...(job.targets ?? [])].sort((a, b) => a.priority - b.priority);
  const isTimed = job.mode === "scheduled";
  const actions = {
    arm: isTimed ? "启用定时任务" : "开启捡漏",
    disarm: "撤回到草稿",
    fire: "立即提交",
  };
  const descriptions = {
    arm: isTimed ? `系统将在北京时间 ${campusTime(job.fireAt)} 自动提交下列志愿。` : "发现余量后系统将自动提交下列志愿。",
    disarm: "撤回后将停止自动执行，志愿保留在草稿中。已选课程不受影响。",
    fire: "确认后将立即尝试向教务系统提交下列志愿，成功后会改变已选课表。",
  };

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    const refresh = async () => {
      try {
        const [a, h] = await Promise.all([
          apiFetch<{ attempts: Attempt[] }>(`/api/jobs/${job.id}/attempts`, { signal }),
          apiFetch<{ events: JobEvent[] }>(`/api/jobs/${job.id}/events`, { signal }),
        ]);
        if (signal.aborted) return;
        setRecords({ attempts: a.attempts ?? [], history: h.events ?? [] });
        setLoadError(false);
      } catch { if (!signal.aborted) setLoadError(true); }
    };
    const timer = window.setTimeout(() => void refresh(), 80);
    return () => { controller.abort(); clearTimeout(timer); };
  }, [job.id, job.status, event, retry]);

  const attempts = records?.attempts ?? [];
  const history = records?.history ?? [];
  const verification = history.filter((e) => e.stage === "confirmed" || e.stage === "unconfirmed");
  const dispatched = attempts.length > 0 || history.some((e) => e.stage === "dispatch");
  const canFire = job.status === "draft" || job.status === "failed" || (!isTimed && job.status === "armed");
  const pendingTime = isTimed && !job.fireAt;
  const invalidTime = isTimed && (!now || job.fireAt <= now);
  const canSubmit = !pendingTime && (!job.personalRound || job.fireAt <= now) && targets.some((t) => t.status === "pending");
  const ready = records !== null && !loadError && !acting;
  const allowed = {
    arm: ready && job.status === "draft" && !invalidTime && !dispatched,
    disarm: !acting && job.status === "armed",
    fire: ready && canFire && canSubmit && !dispatched,
  };
  useEffect(() => {
    if (action) modal.current?.showModal();
  }, [action]);
  const requestAction = (type: Action) => {
    setAction(type);
    setError("");
  };
  const confirm = async () => {
    if (!action || !allowed[action]) return;
    setActing(true);
    modal.current?.close();
    try {
      await apiFetch(`/api/jobs/${job.id}/${action}`, { method: "POST" });
    } catch (e) {
      setError(e instanceof Error ? e.message : "操作未完成，请刷新任务状态。");
    } finally {
      await reload();
      setRetry((n) => n + 1);
      setActing(false);
    }
  };

  return (
    <article className={styles.detail} aria-label="任务详情">
      <div className={styles.detailTop}>
        <div>
          <div className={styles.name}><h2>{job.name}</h2><Status job={job} /></div>
          <p className={styles.metadata}>{modeName(job)} · {isTimed ? campusTime(job.fireAt) : `每 ${job.watchIntervalMs} ms 查询余量`}</p>
        </div>
        <div className={styles.actions}>
          {job.status === "armed" && <button className="btn small" disabled={!allowed.disarm} onClick={() => requestAction("disarm")}><Pause size={15} />撤回</button>}
          {job.status === "draft" && !dispatched && <button className="btn small primary" disabled={!allowed.arm} onClick={() => requestAction("arm")}><AlarmClock size={15} />{actions.arm}</button>}
          {canFire && !dispatched && <button className="btn small" disabled={!allowed.fire} onClick={() => requestAction("fire")}><Send size={15} />立即提交</button>}
          {acting && <span role="status">正在处理…</span>}
        </div>
      </div>
      {isTimed && job.status === "draft" && invalidTime && <p className="notice">{pendingTime ? "开抢时间待定，公布后可启用定时任务。" : "原开抢时间已过，请核对最新选课时间。"}</p>}
      {job.lastError && <p className="notice error">{job.lastError}</p>}
      {error && <p className="notice error" role="alert">{error}</p>}
      {loadError && <div className="notice error" role="alert">执行记录加载失败。<button className="btn small" onClick={() => setRetry((n) => n + 1)}>重试</button></div>}
      {verification.length > 0 && <div className={styles.verifications}>{verification.map((e) => (
        <p className={e.stage === "confirmed" ? styles.ok : styles.warn} key={e.id}>
          {e.stage === "confirmed" ? <CheckCircle2 size={16} /> : <CircleAlert size={16} />}{e.detail}
        </p>
      ))}</div>}
      <div className={styles.tabs} role="group" aria-label="任务内容">
        <button aria-pressed={tab === "courses"} onClick={() => setTab("courses")}>志愿清单 <span>{targets.length}</span></button>
        <button aria-pressed={tab === "history"} onClick={() => setTab("history")}>执行记录</button>
        <button aria-pressed={tab === "attempts"} onClick={() => setTab("attempts")}>提交明细</button>
      </div>
      <div className={styles.records}>
        {tab === "courses" ? (
          targets.length ? targets.map((t) => (
            <div className={styles.course} key={t.id}>
              <BookOpen size={19} />
              <div>
                <h3>{t.courseName || t.classId}</h3>
                <p>{[t.teacher, t.scheduleRaw].filter(Boolean).join(" · ")}</p>
                <p>教学班 {t.classId}{t.groupKey && t.groupKey !== t.courseName ? ` · ${t.groupKey}` : ""}</p>
                {t.lastError && <p className={styles.error}>{t.lastError}</p>}
              </div>
              <span className={t.status === "submitted" ? styles.ok : undefined}>{targetStatuses[t.status]}</span>
            </div>
          )) : <p className={styles.emptyText}>此任务暂无教学班。</p>
        ) : !records ? <p className={styles.emptyText}>{loadError ? "未能获取记录" : "正在读取记录…"}</p>
        : tab === "history" ? (history.length ? history.map((e) => (
          <div className={styles.record} key={e.id}>
            <div><strong>{stages[e.stage] ?? e.stage}</strong><span>{sources[e.source]}</span>
              {e.elapsedUs > 0 && <span>{(e.elapsedUs / 1000).toFixed(1)} ms</span>}<time>{stamp(e.atMs)}</time></div>
            <p>{e.detail}</p>
          </div>
        )) : <p className={styles.emptyText}>暂无分阶段记录，可在「提交明细」查看历史请求。</p>)
        : attempts.length ? attempts.map((a, i) => (
          <div className={styles.record} key={a.id ?? i}>
            <div>
              <strong className={a.success ? styles.ok : styles.warn}>{outcomes[a.outcome ?? ""] ?? a.outcome ?? "提交请求"}</strong>
              <span>第 {a.wave} 次</span><span>{a.latencyUs} µs</span><time>{a.requestedAt ? stamp(a.requestedAt) : ""}</time>
            </div>
            <p>{a.classId} · {a.message}{a.statusCode ? ` · HTTP ${a.statusCode}` : ""}</p>
          </div>
        )) : <p className={styles.emptyText}>任务提交后，这里会显示每次请求的结果和耗时。</p>}
      </div>
      <dialog className={styles.dialog} ref={modal} aria-labelledby="action-heading" onClose={() => setAction(null)}>
        {action && <>
          <div className={styles.dialogTop}>
            <h2 id="action-heading">{actions[action]}？</h2>
            <button aria-label="关闭" onClick={() => modal.current?.close()}><X size={20} /></button>
          </div>
          <strong>{job.name}</strong>
          <p>{descriptions[action]}</p>
          {action !== "disarm" && <ul>{targets.map((t) => <li key={t.id}>{[t.courseName, t.teacher, t.classId].filter(Boolean).join(" · ")}</li>)}</ul>}
          {!allowed[action] && <p role="alert" className={styles.error}>任务状态已变化，请关闭后重新核对。</p>}
          <div className={styles.actions}>
            <button className="btn" onClick={() => modal.current?.close()}>取消</button>
            <button className={action === "fire" ? "btn danger" : "btn primary"} disabled={!allowed[action]} onClick={confirm}>{actions[action]}</button>
          </div>
        </>}
      </dialog>
    </article>
  );
}

const LiveEvents = memo(function LiveEvents({ events, connected }: { events: TelemetryEvent[]; connected: boolean }) {
  return (
    <details className={`glass-panel ${styles.events}`}>
      <summary><Activity size={18} />实时动态<span className={connected ? styles.ok : styles.warn}><Radio size={15} />{connected ? "实时连接" : "重新连接中"}</span><ChevronDown size={18} /></summary>
      <div className={styles.feed}>
        {!events.length && <p className={styles.emptyText}>教务连接、校时和任务的实时变化会显示在这里。</p>}
        {events.map((e, index) => (
          <div key={`${e.type}-${e.atUnixMs}-${index}`} className={styles.record}>
            <div><strong>{stages[e.type] ?? e.type}</strong><span>{e.type}</span><time>{stamp(e.atUnixMs)}</time></div>
            {e.payload && <pre>{JSON.stringify(e.payload, null, 2)}</pre>}
          </div>
        ))}
      </div>
    </details>
  );
});

export default function TerminalPage() {
  const router = useRouter();
  const [user, setUser] = useState<User | null>(null);
  const [engineOk, setEngineOk] = useState<boolean>();
  const [jwxtStatus, setJwxtStatus] = useState<JwxtStatus | null>(null);
  const [jobs, setJobs] = useState<Job[] | null>(null);
  const [selectedId, setSelectedId] = useState("");
  const [filter, setFilter] = useState<Filter>("all");
  const [settings, setSettings] = useState<GlobalSettings | null>(null);
  const [error, setError] = useState("");
  const [now, setNow] = useState(0);
  const { events, connected } = useTelemetryStream(Boolean(user));
  const request = useRef(0);
  const load = useCallback(async (signal?: AbortSignal) => {
    const current = ++request.current;
    try {
      const me = await apiFetch<{ user: User }>("/api/auth/me", { signal });
      if (signal?.aborted || current !== request.current) return;
      setUser(me.user);
      const [jw, eng, jb, gs] = await Promise.all([
        apiFetch<JwxtStatus>("/api/jwxt/status", { signal }),
        apiFetch<{ ok: boolean }>("/api/engine/health", { signal }).catch(() => ({ ok: false })),
        apiFetch<{ jobs: Job[] }>("/api/jobs", { signal }),
        apiFetch<GlobalSettings>("/api/settings/public", { signal }),
      ]);
      if (signal?.aborted || current !== request.current) return;
      setError("");
      setJwxtStatus(jw);
      setSettings(gs);
      setEngineOk(Boolean(eng.ok));
      setJobs(jb.jobs ?? []);
    } catch (e) {
      if (signal?.aborted || current !== request.current) return;
      if ((e as { status?: number }).status === 401) router.replace("/login");
      else setError("任务数据暂时无法更新，请检查网络后重试。");
    }
  }, [router]);

  useEffect(() => {
    const controller = new AbortController();
    const reload = () => { if (!document.hidden) void load(controller.signal); };
    const initial = window.setTimeout(() => { setNow(Date.now()); void load(controller.signal); }, 0);
    const timer = setInterval(() => setNow(Date.now()), 500);
    const refresh = setInterval(reload, 60_000);
    document.addEventListener("visibilitychange", reload);
    return () => {
      controller.abort();
      clearTimeout(initial);
      clearInterval(timer);
      clearInterval(refresh);
      document.removeEventListener("visibilitychange", reload);
    };
  }, [load]);

  const lifecycle = events.find((e) => e.type === "job_finished" || (e.type === "job_audit" &&
    (e.payload?.stage === "started" || e.payload?.stage === "job_finished" || e.payload?.stage === "failed")));
  useEffect(() => {
    if (!lifecycle && !connected) return;
    const controller = new AbortController();
    const timer = window.setTimeout(() => void load(controller.signal), 120);
    return () => { controller.abort(); clearTimeout(timer); };
  }, [lifecycle, connected, load]);

  const list = (jobs ?? []).filter((job) => filter === "all" || group(job) === filter);
  const selected = list.find((job) => job.id === selectedId) ?? list.find((job) => group(job) === "active") ?? list[0];
  const latest = events.find((e) => {
    const jobId = e.payload?.jobId ?? e.payload?.job_id;
    if (jobId && jobId !== selected?.id) return false;
    return e.type === "job_finished" || e.type === "attempt_result" ||
      (e.type === "job_audit" && (e.payload?.stage !== "batch_check" || String(e.payload?.detail).startsWith("第 1 次")));
  });

  return (
    <>
      <NavShell username={user?.username} role={user?.role} engineOk={engineOk} jwxtStatus={jwxtStatus?.status} />
      <main className="workspace">
        <div className="page-heading">
          <div>
            <h1>任务中心</h1>
            <p>{jobs ? `共 ${jobs.length} 个任务 · ${jobs.filter((j) => group(j) === "active").length} 个进行中` : "选课计划与执行记录"}</p>
          </div>
          <Link href="/courses" className="btn primary"><Plus size={18} />新建选课任务</Link>
        </div>
        <div className={styles.stack}>
          {error && <div className="notice error" role="alert">{error}<button className="btn small" onClick={() => void load()}>重试</button></div>}
          {jwxtStatus && jwxtStatus.status !== "active" && (
            <div className="notice">
              {jwxtStatus.status === "expired" ? "教务会话已过期" : "尚未连接教务系统"}，请检查连接状态。
              <Link href="/connect" className="btn small">前往连接<ChevronRight size={15} /></Link>
            </div>
          )}
          <Schedule jobs={jobs ?? []} settings={settings} now={now} sample={events.find((e) => e.type === "clock_sample")} />
          <section className={`glass-panel ${styles.board}`} aria-label="我的任务">
            {!jobs ? (
              <div className={styles.empty} role="status">
                {!error && <LoaderCircle size={24} className={styles.spin} />}
                {error ? "任务暂不可用" : "正在读取任务…"}
              </div>
            ) : jobs.length === 0 ? (
              <div className={styles.empty}>
                <ListChecks size={38} strokeWidth={1.6} />
                <h2>还没有选课任务</h2>
                <p>先在选课工作台添加志愿，排好顺序后可以保存草稿或启用任务。</p>
                <Link href="/courses" className="btn">去选课<ArrowRight size={16} /></Link>
              </div>
            ) : (
              <>
                <aside className={styles.list} aria-label="任务列表">
                  <div className={`segmented ${styles.filter}`} role="group" aria-label="筛选任务">
                    {(Object.keys(filters) as Filter[]).map((key) => (
                      <button key={key} data-active={filter === key} aria-pressed={filter === key} onClick={() => setFilter(key)}>{filters[key]}</button>
                    ))}
                  </div>
                  <div className={styles.items}>
                    {list.map((j) => {
                      const Icon = j.status === "succeeded" ? CircleCheck : j.status === "draft" ? FilePenLine
                        : j.status === "failed" ? CircleAlert : j.mode === "watch" ? Timer : CalendarDays;
                      return (
                        <button key={j.id} className={styles.item} onClick={() => setSelectedId(j.id)} aria-pressed={selected?.id === j.id}>
                          <Icon size={21} />
                          <span><strong>{j.name}</strong><small>{modeName(j)} · {j.targets?.length ?? 0} 个教学班</small></span>
                          <Status job={j} />
                        </button>
                      );
                    })}
                  </div>
                </aside>
                {selected ? (
                  <JobDetails key={selected.id} job={selected} event={latest} now={now} reload={load} />
                ) : (
                  <div className={styles.empty}>
                    <Clock3 size={26} />
                    <p>暂无{filters[filter]}任务</p>
                    <button className="btn small" onClick={() => setFilter("all")}>查看全部</button>
                  </div>
                )}
              </>
            )}
          </section>
          <LiveEvents events={events} connected={connected} />
        </div>
      </main>
    </>
  );
}

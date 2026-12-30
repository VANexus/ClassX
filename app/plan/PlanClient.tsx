"use client";

import * as Tabs from "@radix-ui/react-tabs";
import { ArrowRight, RefreshCw, Save } from "lucide-react";
import Link from "next/link";
import { useMemo, useState, useTransition } from "react";
import { savePlanPrefsAction, syncPlanAction } from "@/app/actions/plan";
import type { AcademicPrefs, CurriculumDiagnostic, DiagnosedCourse } from "@/lib/types";
import styles from "./plan.module.css";

function fmtDate(ms: number) {
  if (!ms) return "未同步";
  return new Date(ms).toLocaleString("zh-CN", {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  });
}

function CourseRows({ rows }: { rows: DiagnosedCourse[] }) {
  if (rows.length === 0) {
    return <p className="muted" style={{ padding: "16px 4px" }}>当前分类下暂无课程。</p>;
  }
  return (
    <div style={{ overflowX: "auto" }}>
      <table className={styles.courseTable}>
        <thead>
          <tr>
            <th>课程名称</th>
            <th>代码</th>
            <th>模块</th>
            <th>学分</th>
            <th>建议学期</th>
            <th>考核</th>
            <th>操作</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((c) => (
            <tr key={`${c.courseCode}-${c.courseName}`}>
              <td>
                <strong>{c.courseName}</strong>
              </td>
              <td className="muted">{c.courseCode}</td>
              <td>
                <span className={styles.chip}>{c.module || c.category}</span>
              </td>
              <td>{c.credits}</td>
              <td>{c.suggestedSemesters?.join(",") || "灵活"}</td>
              <td className="muted">{c.examMode || "—"}</td>
              <td>
                {c.status !== "completed" && c.status !== "enrolled_now" ? (
                  <Link
                    className="btn small quiet"
                    href={`/courses?q=${encodeURIComponent(c.courseName)}&planGap=1`}
                  >
                    去选课 <ArrowRight size={14} />
                  </Link>
                ) : (
                  <span className={`${styles.chip} ${styles.chipOk}`}>
                    {c.status === "completed" ? `已修 ${c.earnedCredits}` : "本学期已选"}
                  </span>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export function PlanClient({
  initialDiagnostic,
  initialPrefs,
  initialError,
}: {
  initialDiagnostic: CurriculumDiagnostic | null;
  initialPrefs: AcademicPrefs | null;
  initialError?: string;
}) {
  const [diag, setDiag] = useState<CurriculumDiagnostic | null>(initialDiagnostic);
  const [prefs, setPrefs] = useState<AcademicPrefs>(
    initialPrefs ?? {
      currentSemester: initialDiagnostic?.activeSemester ?? 0,
      campus: initialDiagnostic?.activeCampus ?? "",
      targetCredits: 6,
      noEarlyMorning: true,
      avoidBlack: true,
      preferCompact: true,
      includeFullForWatch: false,
      minorActive: false,
      strategy: "gap_first",
    },
  );
  const [msg, setMsg] = useState("");
  const [err, setErr] = useState(initialError ?? "");
  const [syncing, startSync] = useTransition();
  const [saving, startSave] = useTransition();

  const grouped = useMemo(() => {
    const list = diag?.courses ?? [];
    return {
      overdue: list.filter((c) => c.status === "overdue"),
      current: list.filter((c) => c.status === "current_term_due"),
      upcoming: list.filter((c) => c.status === "upcoming"),
      done: list.filter((c) => c.status === "completed" || c.status === "enrolled_now"),
    };
  }, [diag]);

  const earnedPct = diag?.totalRequired
    ? Math.min(100, (diag.totalEarned / diag.totalRequired) * 100)
    : 0;
  const nowPct = diag?.totalRequired
    ? Math.min(100 - earnedPct, (diag.totalInProgress / diag.totalRequired) * 100)
    : 0;

  function handleSync() {
    setErr("");
    setMsg("");
    startSync(async () => {
      const res = await syncPlanAction();
      if (res.error) {
        setErr(
          res.retryAfterSeconds
            ? `${res.error}（剩余冷却 ${Math.ceil(res.retryAfterSeconds / 60)} 分钟）`
            : res.error,
        );
        return;
      }
      if (res.diagnostic) setDiag(res.diagnostic);
      if (res.prefs) setPrefs(res.prefs);
      setMsg("已同步最新培养方案与学业进度留档。");
    });
  }

  function handleSavePrefs(e: React.FormEvent) {
    e.preventDefault();
    setErr("");
    setMsg("");
    startSave(async () => {
      const res = await savePlanPrefsAction(prefs);
      if (res.error) {
        setErr(res.error);
        return;
      }
      if (res.prefs) setPrefs(res.prefs);
      setMsg("个人学业与排课偏好已保存，选课工作台与智能推荐已即时生效。");
    });
  }

  return (
    <div>
      {err && <p className="notice error" role="alert" style={{ marginBottom: 16 }}>{err}</p>}
      {msg && <p className="notice success" role="status" style={{ marginBottom: 16 }}>{msg}</p>}

      <div className={styles.gridTop}>
        <section className={`glass-panel ${styles.summaryCard}`}>
          <div className={styles.summaryHeader}>
            <div>
              <h2>{diag?.planTitle || "尚未缓存培养方案"}</h2>
              <div className={styles.metaRow}>
                {diag?.college && <span>{diag.college}</span>}
                <span className={styles.chip}>
                  学期：第 {diag?.activeSemester || "—"} 学期
                  {diag?.inferredSemester && diag.activeSemester === diag.inferredSemester ? "（自动推断）" : ""}
                </span>
                <span
                  className={`${styles.chip} ${
                    diag?.cache.progressSource === "xyjdcx" ? styles.chipOk : styles.chipWarn
                  }`}
                >
                  {diag?.cache.progressSource === "xyjdcx"
                    ? "三源完整（方案+进度+课表）"
                    : "降级模式（方案+当前课表）"}
                </span>
              </div>
            </div>
            <button className="btn primary small" onClick={handleSync} disabled={syncing}>
              <RefreshCw size={15} />
              {syncing ? "正在同步…" : "同步方案与进度"}
            </button>
          </div>

          {diag?.cache.degradedReason && (
            <p className="notice" style={{ marginBottom: 14 }}>{diag.cache.degradedReason}</p>
          )}

          <div className={styles.kpiGrid}>
            <div className={styles.kpi}>
              <span>已获学分</span>
              <strong>{diag?.totalEarned ?? 0}</strong>
            </div>
            <div className={styles.kpi}>
              <span>本学期在修</span>
              <strong>{diag?.totalInProgress ?? 0}</strong>
            </div>
            <div className={styles.kpi}>
              <span>毕业要求</span>
              <strong>{diag?.totalRequired ?? 0}</strong>
            </div>
            <div className={styles.kpi}>
              <span>剩余总缺口</span>
              <strong style={{ color: (diag?.totalGap ?? 0) > 0 ? "var(--accent-ink)" : "var(--ok-ink)" }}>
                {diag?.totalGap ?? 0}
              </strong>
            </div>
          </div>

          <div className={styles.progressTrack} aria-label="毕业学分进度">
            <div className={styles.progressEarned} style={{ width: `${earnedPct}%` }} />
            <div className={styles.progressNow} style={{ width: `${nowPct}%` }} />
          </div>
          <div className={styles.metaRow} style={{ marginTop: 10 }}>
            <span>培养方案模板缓存（90天共享）：{fmtDate(diag?.cache.templateFetchedAt ?? 0)}</span>
            <span>学业进度缓存（7天留档）：{fmtDate(diag?.cache.progressFetchedAt ?? 0)}</span>
          </div>
        </section>

        <form className={`glass-panel ${styles.prefsCard}`} onSubmit={handleSavePrefs}>
          <h2>学业与排课偏好</h2>
          <div className={styles.prefsGrid}>
            <div className={styles.prefsField}>
              <label htmlFor="pref-sem">当前学期（0 = 自动推断）</label>
              <select
                id="pref-sem"
                className="field"
                value={prefs.currentSemester}
                onChange={(e) => setPrefs({ ...prefs, currentSemester: Number(e.target.value) })}
              >
                <option value={0}>自动推断（第 {diag?.inferredSemester || "?"} 学期）</option>
                {[1, 2, 3, 4, 5, 6, 7, 8].map((s) => (
                  <option key={s} value={s}>第 {s} 学期</option>
                ))}
              </select>
            </div>
            <div className={styles.prefsField}>
              <label htmlFor="pref-campus">常驻校区</label>
              <select
                id="pref-campus"
                className="field"
                value={prefs.campus}
                onChange={(e) => setPrefs({ ...prefs, campus: e.target.value })}
              >
                <option value="">自动识别（{diag?.inferredCampus || "不限"}）</option>
                <option value="佛山校区">佛山校区</option>
                <option value="广州校区">广州校区</option>
              </select>
            </div>
            <div className={styles.prefsField}>
              <label htmlFor="pref-credits">智能排课目标补充学分</label>
              <input
                id="pref-credits"
                className="field"
                type="number"
                min={1}
                max={18}
                step={0.5}
                value={prefs.targetCredits}
                onChange={(e) => setPrefs({ ...prefs, targetCredits: Number(e.target.value) })}
              />
            </div>
            <div className={styles.prefsField}>
              <label htmlFor="pref-strategy">默认推荐策略</label>
              <select
                id="pref-strategy"
                className="field"
                value={prefs.strategy}
                onChange={(e) =>
                  setPrefs({
                    ...prefs,
                    strategy: e.target.value as AcademicPrefs["strategy"],
                  })
                }
              >
                <option value="gap_first">稳妥补缺</option>
                <option value="reputation_first">红榜优选</option>
                <option value="compact_no_morning">紧凑无早八</option>
              </select>
            </div>
          </div>

          <div className={styles.toggles}>
            <label>
              <input
                type="checkbox"
                checked={prefs.noEarlyMorning}
                onChange={(e) => setPrefs({ ...prefs, noEarlyMorning: e.target.checked })}
              />
              禁早八（1–2节）
            </label>
            <label>
              <input
                type="checkbox"
                checked={prefs.avoidBlack}
                onChange={(e) => setPrefs({ ...prefs, avoidBlack: e.target.checked })}
              />
              自动避黑榜
            </label>
            <label>
              <input
                type="checkbox"
                checked={prefs.preferCompact}
                onChange={(e) => setPrefs({ ...prefs, preferCompact: e.target.checked })}
              />
              紧凑连堂
            </label>
            <label>
              <input
                type="checkbox"
                checked={prefs.includeFullForWatch}
                onChange={(e) => setPrefs({ ...prefs, includeFullForWatch: e.target.checked })}
              />
              含满员课捡漏
            </label>
          </div>

          <div style={{ display: "flex", gap: 10, flexWrap: "wrap" }}>
            <button type="submit" className="btn primary small" disabled={saving}>
              <Save size={15} />
              {saving ? "保存中…" : "保存偏好"}
            </button>
            <Link className="btn small" href="/courses?planGap=1">
              带缺口去选课 <ArrowRight size={15} />
            </Link>
          </div>
        </form>
      </div>

      {diag && (diag.moduleGaps?.length > 0 || diag.subModuleGaps?.length > 0) && (
        <section className={styles.moduleGrid} aria-label="模块学分缺口">
          {diag.moduleGaps?.map((m) => {
            const pctE = m.required > 0 ? Math.min(100, (m.earned / m.required) * 100) : 0;
            const pctN = m.required > 0 ? Math.min(100 - pctE, (m.inProgress / m.required) * 100) : 0;
            return (
              <div key={m.key} className={`glass-panel ${styles.moduleCard}`}>
                <div className={styles.moduleHead}>
                  <strong>{m.label}</strong>
                  <span>{m.earned + m.inProgress} / {m.required}</span>
                </div>
                <div className={styles.progressTrack}>
                  <div className={styles.progressEarned} style={{ width: `${pctE}%` }} />
                  <div className={styles.progressNow} style={{ width: `${pctN}%` }} />
                </div>
                <div className={styles.moduleFoot}>
                  <span>已修 {m.earned} · 在修 {m.inProgress}</span>
                  <strong style={{ color: m.gap > 0 ? "var(--warn-ink)" : "var(--ok-ink)" }}>
                    {m.gap > 0 ? `缺 ${m.gap}` : "已满足"}
                  </strong>
                </div>
              </div>
            );
          })}
          {diag.subModuleGaps?.map((sm) => (
            <div key={`${sm.parentCategory}-${sm.module}`} className={`glass-panel ${styles.moduleCard}`}>
              <div className={styles.moduleHead}>
                <strong>{sm.module}（硬约束）</strong>
                <span>{sm.earned + sm.inProgress} / {sm.minCredits}</span>
              </div>
              <div className={styles.moduleFoot}>
                <span>归属：{sm.parentCategory}</span>
                <span className={`${styles.chip} ${sm.satisfied ? styles.chipOk : styles.chipDanger}`}>
                  {sm.satisfied ? "已满足" : `缺 ${sm.gap} 学分`}
                </span>
              </div>
            </div>
          ))}
        </section>
      )}

      {diag?.hasPlan && (
        <section className={`glass-panel ${styles.coursesPanel}`}>
          <Tabs.Root defaultValue={grouped.overdue.length > 0 ? "overdue" : "current"}>
            <Tabs.List className={styles.tabList} aria-label="培养方案课程分类">
              <Tabs.Trigger className={styles.tabTrigger} value="overdue">
                历史欠账 ({grouped.overdue.length})
              </Tabs.Trigger>
              <Tabs.Trigger className={styles.tabTrigger} value="current">
                本学期应修 ({grouped.current.length})
              </Tabs.Trigger>
              <Tabs.Trigger className={styles.tabTrigger} value="upcoming">
                后续学期 ({grouped.upcoming.length})
              </Tabs.Trigger>
              <Tabs.Trigger className={styles.tabTrigger} value="done">
                已修与在修 ({grouped.done.length})
              </Tabs.Trigger>
            </Tabs.List>
            <Tabs.Content value="overdue">
              <CourseRows rows={grouped.overdue} />
            </Tabs.Content>
            <Tabs.Content value="current">
              <CourseRows rows={grouped.current} />
            </Tabs.Content>
            <Tabs.Content value="upcoming">
              <CourseRows rows={grouped.upcoming} />
            </Tabs.Content>
            <Tabs.Content value="done">
              <CourseRows rows={grouped.done} />
            </Tabs.Content>
          </Tabs.Root>
        </section>
      )}

      {diag && diag.snapshots?.length > 0 && (
        <section className={`glass-panel ${styles.snapshotPanel}`}>
          <details>
            <summary style={{ fontWeight: 650, fontSize: 15 }}>
              学业进度历史留档快照（{diag.snapshots.length} 条）
            </summary>
            <div className={styles.snapshotList}>
              {diag.snapshots.map((s) => (
                <div key={s.snapshotId} className={styles.snapshotRow}>
                  <div>
                    <strong>{s.selectionTerm}</strong>{" "}
                    <span className={styles.chip}>{s.source === "xyjdcx" ? "学业进度" : "降级快照"}</span>
                  </div>
                  <div>
                    <span>已获 {s.earnedTotal} 学分</span>
                    {s.deltaFromPrev ? (
                      <span className={`${styles.chip} ${styles.chipOk}`} style={{ marginLeft: 8 }}>
                        {s.deltaFromPrev > 0 ? `+${s.deltaFromPrev}` : s.deltaFromPrev}
                      </span>
                    ) : null}
                  </div>
                  <span className="muted">留档：{fmtDate(s.fetchedAt)}</span>
                </div>
              ))}
            </div>
          </details>
        </section>
      )}
    </div>
  );
}

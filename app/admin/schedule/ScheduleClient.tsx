"use client";

import { Database, Megaphone, RefreshCw, ShieldAlert, Upload } from "lucide-react";
import { useState, useTransition } from "react";
import {
  importSampleCoursesAction,
  syncCoursesAction,
  updateGlobalSettingsAction,
} from "@/app/actions/admin";
import { formatBeijingInput, roundName } from "@/lib/round";
import type { GlobalSettings, ReadyStatus } from "@/lib/types";

export function ScheduleClient({
  initialSettings,
  initialReady,
}: {
  initialSettings: GlobalSettings;
  initialReady: ReadyStatus;
}) {
  const [selectionTerm, setSelectionTerm] = useState(initialSettings.selectionTerm || "2026-2027-2");
  const [roundChoice, setRoundChoice] = useState(
    initialSettings.autoNext ? "next" : String(initialSettings.roundNumber ?? 4),
  );
  const [manual, setManual] = useState(initialSettings.fireMode === "manual");
  const [fireAtLocal, setFireAtLocal] = useState(formatBeijingInput(initialSettings.fireAt));
  const [leadMs, setLeadMs] = useState(initialSettings.leadMs ?? 20);
  const [waveIntervalMs, setWaveIntervalMs] = useState(initialSettings.waveIntervalMs ?? 35);
  const [maxWaves, setMaxWaves] = useState(initialSettings.maxWaves ?? 12);
  const [maxConcurrentGroups, setMaxConcurrentGroups] = useState(
    initialSettings.maxConcurrentGroups ?? 2,
  );

  // Dynamic ops & wind control
  const [inviteMode, setInviteMode] = useState<"env" | "on" | "off">(
    initialSettings.inviteRequired === true
      ? "on"
      : initialSettings.inviteRequired === false
        ? "off"
        : "env",
  );
  const [maxArmedJobs, setMaxArmedJobs] = useState(initialSettings.maxArmedJobsPerUser ?? 8);
  const [cooldownMin, setCooldownMin] = useState(initialSettings.curriculumCooldownMin ?? 10);
  const [dispatchPaused, setDispatchPaused] = useState(Boolean(initialSettings.dispatchPaused));
  const [maintenanceMode, setMaintenanceMode] = useState(Boolean(initialSettings.maintenanceMode));

  // Platform announcement
  const [announcementText, setAnnouncementText] = useState(initialSettings.announcementText ?? "");
  const [announcementLevel, setAnnouncementLevel] = useState<"info" | "warning" | "critical">(
    initialSettings.announcementLevel ?? "info",
  );
  const [announcementExpLocal, setAnnouncementExpLocal] = useState(
    formatBeijingInput(initialSettings.announcementExpiresAt ?? 0),
  );

  const [reason, setReason] = useState("");
  const [msg, setMsg] = useState("");
  const [err, setErr] = useState("");
  const [pending, startTransition] = useTransition();

  function save(e: React.FormEvent) {
    e.preventDefault();
    setMsg("");
    setErr("");
    const parsedFireAt = fireAtLocal ? new Date(`${fireAtLocal}:00+08:00`).getTime() : 0;
    const parsedExp = announcementExpLocal ? new Date(`${announcementExpLocal}:00+08:00`).getTime() : 0;
    startTransition(async () => {
      const res = await updateGlobalSettingsAction({
        selectionTerm,
        roundNumber: roundChoice === "next" ? initialSettings.roundNumber : Number(roundChoice),
        autoNext: roundChoice === "next",
        fireMode: manual ? "manual" : "auto",
        fireAt: Number.isFinite(parsedFireAt) ? parsedFireAt : 0,
        leadMs: Number(leadMs),
        waveIntervalMs: Number(waveIntervalMs),
        maxWaves: Number(maxWaves),
        maxConcurrentGroups: Number(maxConcurrentGroups),
        resetInviteToEnv: inviteMode === "env",
        inviteRequired: inviteMode === "env" ? undefined : inviteMode === "on",
        maxArmedJobsPerUser: Number(maxArmedJobs),
        curriculumCooldownMin: Number(cooldownMin),
        dispatchPaused,
        maintenanceMode,
        announcementText,
        announcementLevel,
        announcementExpiresAt: Number.isFinite(parsedExp) ? parsedExp : 0,
        reason: reason.trim() || "后台全局设置更新",
      });
      if (res.error) setErr(res.error);
      else {
        setReason("");
        setMsg("全局设置、运营参数、风控开关与公告已保存并即时生效。");
      }
    });
  }

  return (
    <div style={{ display: "grid", gap: 20 }}>
      {err && <p className="notice error" role="alert">{err}</p>}
      {msg && <p className="notice success" role="status">{msg}</p>}

      <section className="glass-panel" style={{ padding: 22 }}>
        <h2 style={{ margin: "0 0 12px", fontSize: 17 }}>
          <Database size={18} style={{ display: "inline", marginRight: 6 }} />
          四层存储与引擎健康状态
        </h2>
        <div style={{ display: "flex", flexWrap: "wrap", gap: 12, fontSize: 13.5 }}>
          <span className="chip">PostgreSQL 18：{initialReady.postgres}</span>
          <span className="chip">Redis 8：{initialReady.redis}</span>
          <span className="chip">Rust 引擎：{initialReady.engine}</span>
          <span className="chip">MongoDB 8：{initialReady.mongo}</span>
        </div>
      </section>

      <form className="glass-panel" style={{ padding: 24, display: "grid", gap: 20 }} onSubmit={save}>
        <section style={{ display: "grid", gap: 12 }}>
          <h2 style={{ margin: 0, fontSize: 17 }}>选课轮次与执行参数</h2>
          <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(190px, 1fr))", gap: 12 }}>
            <label>
              <span className="muted" style={{ fontSize: 12 }}>选课学期</span>
              <input className="field" value={selectionTerm} onChange={(e) => setSelectionTerm(e.target.value)} />
            </label>
            <label>
              <span className="muted" style={{ fontSize: 12 }}>当前轮次</span>
              <select className="field" value={roundChoice} onChange={(e) => setRoundChoice(e.target.value)}>
                <option value="next">自动识别下一轮</option>
                {[2, 3, 4, 5].map((n) => (
                  <option key={n} value={String(n)}>{roundName(n)}</option>
                ))}
              </select>
            </label>
            <label>
              <span className="muted" style={{ fontSize: 12 }}>开抢时间（北京时间）</span>
              <input className="field" type="datetime-local" value={fireAtLocal} onChange={(e) => setFireAtLocal(e.target.value)} />
            </label>
            <label>
              <span className="muted" style={{ fontSize: 12 }}>提前量 (ms)</span>
              <input className="field" type="number" value={leadMs} onChange={(e) => setLeadMs(Number(e.target.value))} />
            </label>
            <label>
              <span className="muted" style={{ fontSize: 12 }}>波次间隔 (ms)</span>
              <input className="field" type="number" value={waveIntervalMs} onChange={(e) => setWaveIntervalMs(Number(e.target.value))} />
            </label>
            <label>
              <span className="muted" style={{ fontSize: 12 }}>最大波次</span>
              <input className="field" type="number" value={maxWaves} onChange={(e) => setMaxWaves(Number(e.target.value))} />
            </label>
            <label>
              <span className="muted" style={{ fontSize: 12 }}>并发志愿组数</span>
              <input className="field" type="number" min={1} max={8} value={maxConcurrentGroups} onChange={(e) => setMaxConcurrentGroups(Number(e.target.value))} />
            </label>
          </div>
          <label style={{ display: "inline-flex", alignItems: "center", gap: 8, fontSize: 13.5 }}>
            <input type="checkbox" checked={manual} onChange={(e) => setManual(e.target.checked)} />
            手动控制开抢时间（关闭则由教务系统自动同步）
          </label>
        </section>

        <section style={{ display: "grid", gap: 12, paddingTop: 12, borderTop: "1px solid var(--border-subtle)" }}>
          <h2 style={{ margin: 0, fontSize: 17, display: "flex", alignItems: "center", gap: 6 }}>
            <ShieldAlert size={18} />动态运营参数与双档风控开关
          </h2>
          <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(190px, 1fr))", gap: 12 }}>
            <label>
              <span className="muted" style={{ fontSize: 12 }}>新用户邀请码策略（免重启）</span>
              <select className="field" value={inviteMode} onChange={(e) => setInviteMode(e.target.value as "env" | "on" | "off")}>
                <option value="env">跟随环境变量</option>
                <option value="on">强制需要邀请码</option>
                <option value="off">开放注册（免邀请码）</option>
              </select>
            </label>
            <label>
              <span className="muted" style={{ fontSize: 12 }}>单用户最大武装任务数</span>
              <input className="field" type="number" min={1} max={50} value={maxArmedJobs} onChange={(e) => setMaxArmedJobs(Number(e.target.value))} />
            </label>
            <label>
              <span className="muted" style={{ fontSize: 12 }}>培养方案刷新冷却 (分钟)</span>
              <input className="field" type="number" min={1} max={120} value={cooldownMin} onChange={(e) => setCooldownMin(Number(e.target.value))} />
            </label>
          </div>
          <div style={{ display: "flex", flexWrap: "wrap", gap: 20 }}>
            <label style={{ display: "inline-flex", alignItems: "center", gap: 8, fontSize: 13.5 }}>
              <input type="checkbox" checked={dispatchPaused} onChange={(e) => setDispatchPaused(e.target.checked)} />
              <strong>暂停开抢熔断</strong>（停调度点火与巡检，学生仍可排志愿）
            </label>
            <label style={{ display: "inline-flex", alignItems: "center", gap: 8, fontSize: 13.5 }}>
              <input type="checkbox" checked={maintenanceMode} onChange={(e) => setMaintenanceMode(e.target.checked)} />
              <strong>维护只读模式</strong>（普通用户不可写，管理员不受影响）
            </label>
          </div>
        </section>

        <section style={{ display: "grid", gap: 12, paddingTop: 12, borderTop: "1px solid var(--border-subtle)" }}>
          <h2 style={{ margin: 0, fontSize: 17, display: "flex", alignItems: "center", gap: 6 }}>
            <Megaphone size={18} />全站公告横幅
          </h2>
          <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(200px, 1fr))", gap: 12 }}>
            <label>
              <span className="muted" style={{ fontSize: 12 }}>公告级别</span>
              <select className="field" value={announcementLevel} onChange={(e) => setAnnouncementLevel(e.target.value as "info" | "warning" | "critical")}>
                <option value="info">常规通知 (Info)</option>
                <option value="warning">重要提醒 (Warning)</option>
                <option value="critical">紧急公告 (Critical)</option>
              </select>
            </label>
            <label>
              <span className="muted" style={{ fontSize: 12 }}>过期时间（留空永不过期）</span>
              <input className="field" type="datetime-local" value={announcementExpLocal} onChange={(e) => setAnnouncementExpLocal(e.target.value)} />
            </label>
          </div>
          <label>
            <span className="muted" style={{ fontSize: 12 }}>公告内容（留空隐藏横幅）</span>
            <input className="field" placeholder="例如：今晚 20:00 第四轮选课开启，请提前确认志愿。" value={announcementText} onChange={(e) => setAnnouncementText(e.target.value)} />
          </label>
          {announcementText.trim() && (
            <div style={{ fontSize: 13, padding: "8px 14px", borderRadius: 10, background: announcementLevel === "critical" ? "rgba(220,38,38,0.12)" : announcementLevel === "warning" ? "rgba(217,119,6,0.12)" : "rgba(15,118,110,0.10)" }}>
              预览：{announcementText}
            </div>
          )}
        </section>

        <label style={{ display: "grid", gap: 4 }}>
          <span className="muted" style={{ fontSize: 12 }}>变更备注（记入审计日志）</span>
          <input className="field" placeholder="例如：调整第四轮提前量并发布开抢通知" value={reason} onChange={(e) => setReason(e.target.value)} />
        </label>

        <div style={{ display: "flex", flexWrap: "wrap", gap: 10 }}>
          <button type="submit" className="btn primary" disabled={pending}>
            {pending ? "保存中…" : "保存全部全局设置"}
          </button>
          <button
            type="button"
            className="btn"
            disabled={pending}
            onClick={() =>
              startTransition(async () => {
                setMsg("");
                setErr("");
                const r = await syncCoursesAction();
                if (r.error) setErr(r.error);
                else setMsg(`已同步全校课程目录，共 ${r.count} 个教学班。`);
              })
            }
          >
            <RefreshCw size={15} />同步实时课程目录
          </button>
          <button
            type="button"
            className="btn"
            disabled={pending}
            onClick={() =>
              startTransition(async () => {
                setMsg("");
                setErr("");
                const r = await importSampleCoursesAction();
                if (r.error) setErr(r.error);
                else setMsg(`已导入样本课程目录，共 ${r.count} 个教学班。`);
              })
            }
          >
            <Upload size={15} />导入样本目录
          </button>
        </div>
      </form>
    </div>
  );
}

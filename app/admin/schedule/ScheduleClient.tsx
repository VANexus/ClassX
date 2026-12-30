"use client";

import { Database, RefreshCw, Upload } from "lucide-react";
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
  const [msg, setMsg] = useState("");
  const [err, setErr] = useState("");
  const [pending, startTransition] = useTransition();

  function save(e: React.FormEvent) {
    e.preventDefault();
    setMsg("");
    setErr("");
    const parsedFireAt = fireAtLocal ? new Date(`${fireAtLocal}:00+08:00`).getTime() : 0;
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
      });
      if (res.error) setErr(res.error);
      else setMsg("全局选课设置已保存并生效。");
    });
  }

  return (
    <div style={{ display: "grid", gap: 20 }}>
      {err && <p className="notice error" role="alert">{err}</p>}
      {msg && <p className="notice success" role="status">{msg}</p>}

      <section className="glass-panel" style={{ padding: 24 }}>
        <h2 style={{ margin: "0 0 12px", fontSize: 18 }}>
          <Database size={18} style={{ display: "inline", marginRight: 6 }} />
          三层存储健康状态
        </h2>
        <div style={{ display: "flex", flexWrap: "wrap", gap: 12, fontSize: 13.5 }}>
          <span>PostgreSQL 18：{initialReady.postgres}</span>
          <span>Redis 8：{initialReady.redis}</span>
          <span>Rust 引擎：{initialReady.engine}</span>
          <span>MongoDB 8：{initialReady.mongo}</span>
        </div>
      </section>

      <form className="glass-panel" style={{ padding: 24, display: "grid", gap: 14 }} onSubmit={save}>
        <h2 style={{ margin: 0, fontSize: 18 }}>选课轮次与执行参数</h2>
        <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(200px, 1fr))", gap: 12 }}>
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
            <input
              className="field"
              type="datetime-local"
              value={fireAtLocal}
              onChange={(e) => setFireAtLocal(e.target.value)}
            />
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
            <input
              className="field"
              type="number"
              min={1}
              max={8}
              value={maxConcurrentGroups}
              onChange={(e) => setMaxConcurrentGroups(Number(e.target.value))}
            />
          </label>
        </div>

        <label style={{ display: "inline-flex", alignItems: "center", gap: 8, fontSize: 14 }}>
          <input type="checkbox" checked={manual} onChange={(e) => setManual(e.target.checked)} />
          手动控制开抢时间（关闭则由教务系统自动同步）
        </label>

        <div style={{ display: "flex", flexWrap: "wrap", gap: 10 }}>
          <button type="submit" className="btn primary" disabled={pending}>
            {pending ? "保存中…" : "保存全局设置"}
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

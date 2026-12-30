"use client";

import { Activity, Database, PauseCircle, PlayCircle, ShieldAlert, Wrench } from "lucide-react";
import Link from "next/link";
import { useState, useTransition } from "react";
import { updateGlobalSettingsAction } from "@/app/actions/admin";
import { ConfirmReasonDialog } from "@/components/ConfirmReasonDialog";
import type { AdminOverview } from "@/lib/types";

function fmtTime(ms?: number) {
  if (!ms) return "—";
  return new Date(ms).toLocaleString("zh-CN", { hour12: false });
}

export function AdminOverviewClient({ initialOverview }: { initialOverview: AdminOverview }) {
  const [ov, setOv] = useState(initialOverview);
  const [prevInitial, setPrevInitial] = useState(initialOverview);
  if (prevInitial !== initialOverview) {
    setPrevInitial(initialOverview);
    setOv(initialOverview);
  }
  const [confirmKind, setConfirmKind] = useState<"pause" | "maintenance" | null>(null);
  const [msg, setMsg] = useState("");
  const [err, setErr] = useState("");
  const [pending, startTransition] = useTransition();

  const paused = Boolean(ov.settings?.dispatchPaused);
  const maint = Boolean(ov.settings?.maintenanceMode);

  function toggleFlag(kind: "pause" | "maintenance", reason: string) {
    setMsg("");
    setErr("");
    startTransition(async () => {
      const payload =
        kind === "pause"
          ? { dispatchPaused: !paused, reason }
          : { maintenanceMode: !maint, reason };
      const res = await updateGlobalSettingsAction(payload);
      if (res.error) setErr(res.error);
      else if (res.settings) {
        setOv((prev) => ({ ...prev, settings: res.settings! }));
        setMsg(
          kind === "pause"
            ? !paused
              ? "已开启暂停开抢熔断保护。"
              : "已恢复全站自动开抢与巡检。"
            : !maint
              ? "已进入系统维护只读模式。"
              : "已退出维护模式，恢复正常写入。",
        );
      }
      setConfirmKind(null);
    });
  }

  const armed = (ov.stats?.jobsByStatus?.armed ?? 0) + (ov.stats?.jobsByStatus?.running_preflight ?? 0) + (ov.stats?.jobsByStatus?.running_dispatched ?? 0);

  return (
    <div style={{ display: "grid", gap: 20 }}>
      {err && <p className="notice error" role="alert">{err}</p>}
      {msg && <p className="notice success" role="status">{msg}</p>}

      <section style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(180px, 1fr))", gap: 14 }}>
        <div className="glass-panel" style={{ padding: 18 }}>
          <div className="muted" style={{ fontSize: 12.5 }}>总用户 / 教务已连</div>
          <div style={{ fontSize: 24, fontWeight: 700, marginTop: 6 }}>
            {ov.stats?.totalUsers ?? 0} <span className="muted" style={{ fontSize: 14 }}>/ {ov.stats?.connectedJwxt ?? 0}</span>
          </div>
          <div className="muted" style={{ fontSize: 12, marginTop: 4 }}>
            管理员 {ov.stats?.adminUsers ?? 0} · 禁用 {ov.stats?.disabledUsers ?? 0}
          </div>
        </div>
        <div className="glass-panel" style={{ padding: 18 }}>
          <div className="muted" style={{ fontSize: 12.5 }}>任务总数 / 活跃待发</div>
          <div style={{ fontSize: 24, fontWeight: 700, marginTop: 6 }}>
            {ov.stats?.totalJobs ?? 0} <span className="muted" style={{ fontSize: 14 }}>/ {armed}</span>
          </div>
          <div className="muted" style={{ fontSize: 12, marginTop: 4 }}>
            成功 {ov.stats?.jobsByStatus?.succeeded ?? 0} · 失败 {ov.stats?.jobsByStatus?.failed ?? 0}
          </div>
        </div>
        <div className="glass-panel" style={{ padding: 18 }}>
          <div className="muted" style={{ fontSize: 12.5 }}>目录课程 / 口碑覆盖率</div>
          <div style={{ fontSize: 24, fontWeight: 700, marginTop: 6 }}>
            {ov.stats?.catalogCourses ?? 0} <span className="muted" style={{ fontSize: 14 }}>/ {ov.reputation?.coverage.coveragePct ?? 0}%</span>
          </div>
          <div className="muted" style={{ fontSize: 12, marginTop: 4 }}>
            未匹配 {ov.reputation?.coverage.unmatchedCount ?? 0} · 加密条目 {ov.reputation?.vault.active ?? 0}
          </div>
        </div>
        <div className="glass-panel" style={{ padding: 18 }}>
          <div className="muted" style={{ fontSize: 12.5 }}>培养方案模板 / 降级率</div>
          <div style={{ fontSize: 24, fontWeight: 700, marginTop: 6 }}>
            {ov.curriculum?.templateCount ?? 0} <span className="muted" style={{ fontSize: 14 }}>/ {ov.curriculum?.fallbackRatePct ?? 0}%</span>
          </div>
          <div className="muted" style={{ fontSize: 12, marginTop: 4 }}>
            绑定用户 {ov.curriculum?.bindingCount ?? 0} · 快照 {ov.curriculum?.snapshotCount ?? 0}
          </div>
        </div>
      </section>

      <section className="glass-panel" style={{ padding: 22, display: "grid", gap: 14 }}>
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", flexWrap: "wrap", gap: 10 }}>
          <h2 style={{ margin: 0, fontSize: 17, display: "flex", alignItems: "center", gap: 8 }}>
            <Database size={18} />四层存储与引擎健康探针
          </h2>
          <div style={{ display: "flex", flexWrap: "wrap", gap: 8 }}>
            <button
              type="button"
              className={paused ? "btn small primary" : "btn small danger"}
              disabled={pending}
              onClick={() => setConfirmKind("pause")}
            >
              {paused ? <PlayCircle size={15} /> : <PauseCircle size={15} />}
              {paused ? "恢复开抢调度" : "暂停开抢熔断"}
            </button>
            <button
              type="button"
              className={maint ? "btn small primary" : "btn small"}
              disabled={pending}
              onClick={() => setConfirmKind("maintenance")}
            >
              <Wrench size={15} />
              {maint ? "退出维护只读" : "开启维护模式"}
            </button>
          </div>
        </div>
        <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(180px, 1fr))", gap: 10, fontSize: 13.5 }}>
          <div className="chip">PostgreSQL 18：{ov.health.postgres} ({ov.health.postgresMs} ms)</div>
          <div className="chip">Redis 8：{ov.health.redis} ({ov.health.redisMs} ms)</div>
          <div className="chip">Rust Engine：{ov.health.engine} ({ov.health.engineMs} ms)</div>
          <div className="chip">MongoDB 8：{ov.health.mongo} ({ov.health.mongoMs} ms)</div>
        </div>
        <div style={{ display: "flex", flexWrap: "wrap", gap: 8, fontSize: 12.5 }} className="muted">
          <span>邀请码注册：{ov.settings?.effectiveInviteRequired ? "需要邀请码" : "开放注册"}</span>
          <span>·</span>
          <span>单用户武装上限：{ov.settings?.maxArmedJobsPerUser ?? 8}</span>
          <span>·</span>
          <span>培养方案刷新冷却：{ov.settings?.curriculumCooldownMin ?? 10} 分钟</span>
          <span>·</span>
          <span>审计日志累计：{ov.stats?.totalAuditLogs ?? 0} 条</span>
        </div>
      </section>

      <section className="glass-panel" style={{ padding: 22, display: "grid", gap: 12 }}>
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
          <h2 style={{ margin: 0, fontSize: 17, display: "flex", alignItems: "center", gap: 8 }}>
            <Activity size={18} />最近审计动态
          </h2>
          <Link href="/admin/audit" className="btn small quiet">查看全部</Link>
        </div>
        <div style={{ overflowX: "auto" }}>
          <table style={{ width: "100%", borderCollapse: "collapse", fontSize: 13 }}>
            <thead>
              <tr>
                <th style={{ textAlign: "left", padding: 8 }}>时间</th>
                <th style={{ textAlign: "left", padding: 8 }}>操作人</th>
                <th style={{ textAlign: "left", padding: 8 }}>模块 / 动作</th>
                <th style={{ textAlign: "left", padding: 8 }}>目标</th>
                <th style={{ textAlign: "left", padding: 8 }}>原因 / 摘要</th>
              </tr>
            </thead>
            <tbody>
              {(ov.audits ?? []).map((a) => (
                <tr key={a.id} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                  <td style={{ padding: 8, whiteSpace: "nowrap" }} className="muted">{fmtTime(a.createdAt)}</td>
                  <td style={{ padding: 8 }}>{a.actorName}</td>
                  <td style={{ padding: 8 }}><code>{a.module}:{a.action}</code></td>
                  <td style={{ padding: 8 }}>{a.targetLabel || a.targetId || "—"}</td>
                  <td style={{ padding: 8 }} className="muted">{a.reason || a.summary || "—"}</td>
                </tr>
              ))}
              {(ov.audits ?? []).length === 0 && (
                <tr>
                  <td colSpan={5} style={{ padding: 14, textAlign: "center" }} className="muted">
                    暂无后台审计记录。
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      </section>

      <section style={{ display: "flex", flexWrap: "wrap", gap: 10 }}>
        <Link href="/admin/jobs" className="btn small">前往任务监控台</Link>
        <Link href="/admin/reputation" className="btn small"><ShieldAlert size={14} />进入口碑 CMS 与缺口诊断</Link>
        <Link href="/admin/curriculum" className="btn small">查看培养方案缓存</Link>
        <Link href="/admin/users" className="btn small">管理用户与角色</Link>
      </section>

      <ConfirmReasonDialog
        open={confirmKind !== null}
        onOpenChange={(open) => !open && setConfirmKind(null)}
        title={
          confirmKind === "pause"
            ? paused
              ? "恢复全站开抢调度"
              : "暂停全站开抢（紧急熔断）"
            : maint
              ? "退出系统维护模式"
              : "开启系统维护只读模式"
        }
        description={
          confirmKind === "pause"
            ? paused
              ? "恢复后调度器将重新认领已武装的定时与捡漏任务。"
              : "开启后仅暂停调度点火与巡检（学生仍可正常排志愿与管理草稿）。"
            : maint
              ? "退出后普通用户恢复正常写入能力。"
              : "开启后普通用户将无法修改任务、偏好或教务绑定，管理员不受影响。"
        }
        danger={confirmKind === "pause" ? !paused : !maint}
        pending={pending}
        onConfirm={(reason) => {
          if (confirmKind) toggleFlag(confirmKind, reason);
        }}
      />
    </div>
  );
}

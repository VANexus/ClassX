"use client";

import * as Dialog from "@radix-ui/react-dialog";
import { Eye, Search, ShieldOff, X } from "lucide-react";
import { useState, useTransition } from "react";
import {
  disarmAllJobsAction,
  forceCancelJobAction,
  getAdminJobDetailAction,
} from "@/app/actions/admin";
import { ConfirmReasonDialog } from "@/components/ConfirmReasonDialog";
import type { AdminJobSummary, Attempt, JobEvent } from "@/lib/types";

function fmtTime(ms?: number) {
  if (!ms) return "—";
  return new Date(ms).toLocaleString("zh-CN", { hour12: false });
}

export function JobsAdminClient({
  initialJobs,
  initialTotal,
}: {
  initialJobs: AdminJobSummary[];
  initialTotal: number;
}) {
  const [jobs, setJobs] = useState(initialJobs);
  const [prevInitial, setPrevInitial] = useState(initialJobs);
  if (prevInitial !== initialJobs) {
    setPrevInitial(initialJobs);
    setJobs(initialJobs);
  }
  const [query, setQuery] = useState("");
  const [statusFilter, setStatusFilter] = useState("all");
  const [modeFilter, setModeFilter] = useState("all");
  const [cancelTarget, setCancelTarget] = useState<AdminJobSummary | null>(null);
  const [disarmOpen, setDisarmOpen] = useState(false);
  const [detail, setDetail] = useState<{
    job: AdminJobSummary;
    attempts: Attempt[];
    events: JobEvent[];
  } | null>(null);
  const [msg, setMsg] = useState("");
  const [err, setErr] = useState("");
  const [pending, startTransition] = useTransition();

  const filtered = jobs.filter((j) => {
    if (statusFilter !== "all" && j.status !== statusFilter) return false;
    if (modeFilter !== "all" && j.mode !== modeFilter) return false;
    const q = query.trim().toLowerCase();
    if (!q) return true;
    return (
      j.name.toLowerCase().includes(q) ||
      j.username.toLowerCase().includes(q) ||
      (j.displayName ?? "").toLowerCase().includes(q) ||
      j.id.toLowerCase().includes(q)
    );
  });

  function openDetail(jobId: string) {
    setErr("");
    startTransition(async () => {
      const res = await getAdminJobDetailAction(jobId);
      if (res.error) setErr(res.error);
      else if (res.job) {
        setDetail({ job: res.job, attempts: res.attempts ?? [], events: res.events ?? [] });
      }
    });
  }

  function confirmForceCancel(reason: string) {
    if (!cancelTarget) return;
    setMsg("");
    setErr("");
    startTransition(async () => {
      const res = await forceCancelJobAction(cancelTarget.id, reason);
      if (res.error) setErr(res.error);
      else {
        setJobs((prev) =>
          prev.map((j) =>
            j.id === cancelTarget.id
              ? { ...j, status: "cancelled", lastError: `管理员强停：${reason}` }
              : j,
          ),
        );
        setMsg(`已强制取消任务「${cancelTarget.name}」。`);
      }
      setCancelTarget(null);
    });
  }

  function confirmDisarmAll(reason: string) {
    setMsg("");
    setErr("");
    startTransition(async () => {
      const res = await disarmAllJobsAction(reason);
      if (res.error) setErr(res.error);
      else {
        setJobs((prev) =>
          prev.map((j) =>
            j.status === "armed"
              ? { ...j, status: "draft", lastError: `管理员批量撤防：${reason}` }
              : j,
          ),
        );
        setMsg(`已批量撤防 ${res.disarmed ?? 0} 个任务，取消预检 ${res.cancelledPreflight ?? 0} 个。`);
      }
      setDisarmOpen(false);
    });
  }

  return (
    <div style={{ display: "grid", gap: 16 }}>
      {err && <p className="notice error" role="alert">{err}</p>}
      {msg && <p className="notice success" role="status">{msg}</p>}

      <section className="glass-panel" style={{ padding: 18, display: "flex", flexWrap: "wrap", gap: 10, alignItems: "center" }}>
        <div style={{ position: "relative", flex: 1, minWidth: 200 }}>
          <Search size={15} style={{ position: "absolute", left: 10, top: 11, opacity: 0.5 }} />
          <input
            className="field"
            style={{ paddingLeft: 32 }}
            placeholder="搜学号 / 姓名 / 任务名 / 任务ID"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
        </div>
        <select className="field" style={{ width: 150 }} value={statusFilter} onChange={(e) => setStatusFilter(e.target.value)}>
          <option value="all">全部状态</option>
          <option value="armed">已武装</option>
          <option value="running_preflight">预检中</option>
          <option value="running_dispatched">执行中</option>
          <option value="reconciling">对账中</option>
          <option value="succeeded">已完成</option>
          <option value="failed">失败</option>
          <option value="cancelled">已取消</option>
          <option value="draft">草稿</option>
        </select>
        <select className="field" style={{ width: 130 }} value={modeFilter} onChange={(e) => setModeFilter(e.target.value)}>
          <option value="all">全部模式</option>
          <option value="scheduled">定时开抢</option>
          <option value="watch">捡漏巡检</option>
        </select>
        <button type="button" className="btn small danger" disabled={pending} onClick={() => setDisarmOpen(true)}>
          <ShieldOff size={14} />一键撤防全部武装
        </button>
      </section>

      <section className="glass-panel" style={{ padding: 18, overflowX: "auto" }}>
        <div className="muted" style={{ fontSize: 12.5, marginBottom: 10 }}>
          共 {initialTotal} 条任务（当前筛选 {filtered.length} 条）
        </div>
        <table style={{ width: "100%", borderCollapse: "collapse", fontSize: 13 }}>
          <thead>
            <tr>
              <th style={{ textAlign: "left", padding: 8 }}>用户</th>
              <th style={{ textAlign: "left", padding: 8 }}>任务名称</th>
              <th style={{ textAlign: "left", padding: 8 }}>模式</th>
              <th style={{ textAlign: "left", padding: 8 }}>状态</th>
              <th style={{ textAlign: "left", padding: 8 }}>志愿数</th>
              <th style={{ textAlign: "left", padding: 8 }}>最近错误</th>
              <th style={{ textAlign: "right", padding: 8 }}>操作</th>
            </tr>
          </thead>
          <tbody>
            {filtered.map((j) => {
              const active = j.status === "armed" || j.status === "running_preflight" || j.status === "running_dispatched";
              return (
                <tr key={j.id} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                  <td style={{ padding: 8 }}>
                    <strong>{j.username}</strong>
                    {j.displayName && <span className="muted" style={{ marginLeft: 6 }}>{j.displayName}</span>}
                  </td>
                  <td style={{ padding: 8 }}>{j.name}</td>
                  <td style={{ padding: 8 }}>{j.mode === "watch" ? "捡漏" : "定时"}</td>
                  <td style={{ padding: 8 }}><code>{j.status}</code></td>
                  <td style={{ padding: 8 }}>{j.targets?.length ?? 0}</td>
                  <td style={{ padding: 8, maxWidth: 240, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }} className="muted">
                    {j.lastError || "—"}
                  </td>
                  <td style={{ padding: 8, textAlign: "right", whiteSpace: "nowrap", display: "flex", gap: 6, justifyContent: "flex-end" }}>
                    <button type="button" className="btn small quiet" disabled={pending} onClick={() => openDetail(j.id)}>
                      <Eye size={14} />明细
                    </button>
                    {active && (
                      <button type="button" className="btn small danger" disabled={pending} onClick={() => setCancelTarget(j)}>
                        强停
                      </button>
                    )}
                  </td>
                </tr>
              );
            })}
            {filtered.length === 0 && (
              <tr>
                <td colSpan={7} className="muted" style={{ padding: 18, textAlign: "center" }}>暂无匹配任务。</td>
              </tr>
            )}
          </tbody>
        </table>
      </section>

      <ConfirmReasonDialog
        open={cancelTarget !== null}
        onOpenChange={(open) => !open && setCancelTarget(null)}
        title={`强制停止任务：${cancelTarget?.name ?? ""}`}
        description={`将立即取消用户 ${cancelTarget?.username ?? ""} 的该任务并向引擎发送中止指令。`}
        confirmLabel="强制停止"
        pending={pending}
        onConfirm={confirmForceCancel}
      />

      <ConfirmReasonDialog
        open={disarmOpen}
        onOpenChange={setDisarmOpen}
        title="一键撤防全部已武装任务"
        description="将把全站所有处于 armed 状态的任务退回 draft，并取消正在预检的任务。不会影响已完成的选课结果。"
        confirmLabel="确认批量撤防"
        pending={pending}
        onConfirm={confirmDisarmAll}
      />

      <Dialog.Root open={detail !== null} onOpenChange={(open) => !open && setDetail(null)}>
        <Dialog.Portal>
          <Dialog.Overlay style={{ position: "fixed", inset: 0, background: "rgba(15,23,42,0.45)", zIndex: 70 }} />
          <Dialog.Content
            className="glass-panel"
            style={{
              position: "fixed",
              top: "50%",
              left: "50%",
              transform: "translate(-50%, -50%)",
              width: "min(760px, 94vw)",
              maxHeight: "85vh",
              overflowY: "auto",
              padding: 24,
              borderRadius: 18,
              zIndex: 71,
              display: "grid",
              gap: 14,
            }}
          >
            <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
              <Dialog.Title style={{ margin: 0, fontSize: 17 }}>
                任务明细：{detail?.job.name}（{detail?.job.username}）
              </Dialog.Title>
              <Dialog.Close asChild>
                <button type="button" className="btn small quiet"><X size={16} /></button>
              </Dialog.Close>
            </div>
            {detail && (
              <>
                <div className="muted" style={{ fontSize: 12.5 }}>
                  状态：<code>{detail.job.status}</code> · 模式：{detail.job.mode} · 创建：{fmtTime(detail.job.createdAt)}
                </div>
                <div>
                  <h3 style={{ margin: "0 0 6px", fontSize: 14 }}>志愿目标（{detail.job.targets?.length ?? 0}）</h3>
                  <div style={{ display: "grid", gap: 4, fontSize: 12.5 }}>
                    {(detail.job.targets ?? []).map((t) => (
                      <div key={t.id} style={{ padding: "6px 10px", borderRadius: 8, background: "var(--surface-sunken)" }}>
                        #{t.priority} {t.courseName} · {t.teacher} · <code>{t.classId}</code> · <code>{t.status}</code>
                      </div>
                    ))}
                  </div>
                </div>
                <div>
                  <h3 style={{ margin: "0 0 6px", fontSize: 14 }}>执行尝试（{detail.attempts.length}）</h3>
                  <div style={{ display: "grid", gap: 4, fontSize: 12 }}>
                    {detail.attempts.slice(0, 30).map((a, idx) => (
                      <div key={a.id ?? idx} style={{ padding: "5px 10px", borderRadius: 8, background: "var(--surface-sunken)" }}>
                        W{a.wave} · <code>{a.classId}</code> · HTTP {a.statusCode} · {a.success ? "成功" : a.outcome} · {a.message}
                      </div>
                    ))}
                    {detail.attempts.length === 0 && <span className="muted">暂无执行尝试记录。</span>}
                  </div>
                </div>
                <div>
                  <h3 style={{ margin: "0 0 6px", fontSize: 14 }}>生命周期事件（{detail.events.length}）</h3>
                  <div style={{ display: "grid", gap: 4, fontSize: 12 }}>
                    {detail.events.slice(0, 30).map((e) => (
                      <div key={e.id} style={{ padding: "5px 10px", borderRadius: 8, background: "var(--surface-sunken)" }}>
                        {fmtTime(e.atMs)} · <code>{e.stage}</code> · {e.detail}
                      </div>
                    ))}
                    {detail.events.length === 0 && <span className="muted">暂无事件记录。</span>}
                  </div>
                </div>
              </>
            )}
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    </div>
  );
}

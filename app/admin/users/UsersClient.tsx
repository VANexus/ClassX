"use client";

import * as Dialog from "@radix-ui/react-dialog";
import { Eye, Search, ShieldCheck, X } from "lucide-react";
import { useState, useTransition } from "react";
import {
  cancelUserJobsAction,
  clearUserCooldownAction,
  getUserDetailAction,
  setUserRoleAction,
  userAction,
} from "@/app/actions/admin";
import { useAppSession } from "@/components/AppSessionProvider";
import { ConfirmReasonDialog } from "@/components/ConfirmReasonDialog";
import type { AdminUser, AdminUserDetail } from "@/lib/types";

function fmtTime(ms?: number) {
  if (!ms) return "—";
  return new Date(ms).toLocaleString("zh-CN", { hour12: false });
}

export function UsersClient({ initialUsers }: { initialUsers: AdminUser[] }) {
  const session = useAppSession();
  const [prevInitial, setPrevInitial] = useState(initialUsers);
  const [users, setUsers] = useState<AdminUser[]>(initialUsers);
  if (prevInitial !== initialUsers) {
    setPrevInitial(initialUsers);
    setUsers(initialUsers);
  }
  const [query, setQuery] = useState("");
  const [roleFilter, setRoleFilter] = useState("all");
  const [statusFilter, setStatusFilter] = useState("all");
  const [detail, setDetail] = useState<AdminUserDetail | null>(null);
  const [confirmCtx, setConfirmCtx] = useState<{
    kind: "kick" | "unban" | "role" | "cancel_jobs";
    user: AdminUser;
    nextRole?: "admin" | "user";
  } | null>(null);
  const [msg, setMsg] = useState("");
  const [err, setErr] = useState("");
  const [pending, startTransition] = useTransition();

  const filtered = users.filter((u) => {
    if (roleFilter !== "all" && u.role !== roleFilter) return false;
    if (statusFilter === "active" && u.disabled) return false;
    if (statusFilter === "disabled" && !u.disabled) return false;
    const q = query.trim().toLowerCase();
    if (!q) return true;
    return u.username.toLowerCase().includes(q) || (u.displayName ?? "").toLowerCase().includes(q);
  });

  function openDetail(id: string) {
    setErr("");
    startTransition(async () => {
      const res = await getUserDetailAction(id);
      if (res.error) setErr(res.error);
      else if (res.detail) setDetail(res.detail);
    });
  }

  function clearCooldown(u: AdminUser) {
    setMsg("");
    setErr("");
    startTransition(async () => {
      const res = await clearUserCooldownAction(u.id);
      if (res.error) setErr(res.error);
      else setMsg(`已解除 ${u.username} 的培养方案刷新冷却。`);
    });
  }

  function handleConfirm(reason: string) {
    if (!confirmCtx) return;
    setMsg("");
    setErr("");
    const { kind, user, nextRole } = confirmCtx;
    startTransition(async () => {
      if (kind === "kick" || kind === "unban") {
        const res = await userAction(user.id, kind, reason);
        if (res.error) setErr(res.error);
        else {
          setUsers((prev) => prev.map((u) => (u.id === user.id ? { ...u, disabled: kind === "kick" } : u)));
          setMsg(kind === "kick" ? `已禁用并踢出 ${user.username}。` : `已恢复 ${user.username} 权限。`);
        }
      } else if (kind === "role" && nextRole) {
        const res = await setUserRoleAction(user.id, nextRole, reason);
        if (res.error) setErr(res.error);
        else {
          setUsers((prev) => prev.map((u) => (u.id === user.id ? { ...u, role: nextRole } : u)));
          setMsg(`已将 ${user.username} 角色调整为${nextRole === "admin" ? "管理员" : "普通学生"}。`);
        }
      } else if (kind === "cancel_jobs") {
        const res = await cancelUserJobsAction(user.id, reason);
        if (res.error) setErr(res.error);
        else {
          setUsers((prev) => prev.map((u) => (u.id === user.id ? { ...u, armedJobs: 0 } : u)));
          setMsg(`已取消 ${user.username} 的 ${res.cancelled ?? 0} 个活跃任务。`);
        }
      }
      setConfirmCtx(null);
    });
  }

  return (
    <div style={{ display: "grid", gap: 16 }}>
      {err && <p className="notice error" role="alert">{err}</p>}
      {msg && <p className="notice success" role="status">{msg}</p>}

      <section className="glass-panel" style={{ padding: 18, display: "flex", flexWrap: "wrap", gap: 10 }}>
        <div style={{ position: "relative", flex: 1, minWidth: 200 }}>
          <Search size={15} style={{ position: "absolute", left: 10, top: 11, opacity: 0.5 }} />
          <input
            className="field"
            style={{ paddingLeft: 32 }}
            placeholder="搜学号或姓名"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
        </div>
        <select className="field" style={{ width: 130 }} value={roleFilter} onChange={(e) => setRoleFilter(e.target.value)}>
          <option value="all">全部角色</option>
          <option value="admin">管理员</option>
          <option value="user">学生</option>
        </select>
        <select className="field" style={{ width: 130 }} value={statusFilter} onChange={(e) => setStatusFilter(e.target.value)}>
          <option value="all">全部状态</option>
          <option value="active">正常</option>
          <option value="disabled">已禁用</option>
        </select>
      </section>

      <section className="glass-panel" style={{ padding: 20, overflowX: "auto" }}>
        <table style={{ width: "100%", borderCollapse: "collapse", fontSize: 13 }}>
          <thead>
            <tr>
              <th style={{ textAlign: "left", padding: 8 }}>学号</th>
              <th style={{ textAlign: "left", padding: 8 }}>姓名</th>
              <th style={{ textAlign: "left", padding: 8 }}>角色</th>
              <th style={{ textAlign: "left", padding: 8 }}>教务状态</th>
              <th style={{ textAlign: "left", padding: 8 }}>待执行 / 总任务</th>
              <th style={{ textAlign: "right", padding: 8 }}>操作</th>
            </tr>
          </thead>
          <tbody>
            {filtered.map((u) => {
              const isSelf = session.user?.id === u.id;
              const isProtected = Boolean(u.isBootstrapAdmin);
              return (
                <tr key={u.id} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                  <td style={{ padding: 8 }}>
                    <strong>{u.username}</strong>
                    {u.disabled && <span className="muted" style={{ marginLeft: 6, fontSize: 11.5 }}>[已禁用]</span>}
                  </td>
                  <td style={{ padding: 8 }}>{u.displayName || "—"}</td>
                  <td style={{ padding: 8 }}>
                    {u.role === "admin" ? "管理员" : "学生"}
                    {isProtected && (
                      <span title="环境变量主管理员受保护" style={{ marginLeft: 5, fontSize: 11.5, color: "var(--accent-ink)" }}>
                        <ShieldCheck size={13} style={{ display: "inline", verticalAlign: "-2px" }} /> 主管
                      </span>
                    )}
                  </td>
                  <td style={{ padding: 8 }}>{u.jwxtStatus}</td>
                  <td style={{ padding: 8 }}>{u.armedJobs} / {u.totalJobs ?? 0}</td>
                  <td style={{ padding: 8, textAlign: "right", whiteSpace: "nowrap" }}>
                    <div style={{ display: "inline-flex", gap: 6, flexWrap: "wrap", justifyContent: "flex-end" }}>
                      <button type="button" className="btn small quiet" disabled={pending} onClick={() => openDetail(u.id)}>
                        <Eye size={13} />详情
                      </button>
                      <button type="button" className="btn small quiet" disabled={pending} onClick={() => clearCooldown(u)}>
                        清冷却
                      </button>
                      {u.armedJobs > 0 && (
                        <button type="button" className="btn small" disabled={pending} onClick={() => setConfirmCtx({ kind: "cancel_jobs", user: u })}>
                          停任务
                        </button>
                      )}
                      {!isProtected && !isSelf && (
                        <button
                          type="button"
                          className="btn small"
                          disabled={pending}
                          onClick={() =>
                            setConfirmCtx({
                              kind: "role",
                              user: u,
                              nextRole: u.role === "admin" ? "user" : "admin",
                            })
                          }
                        >
                          {u.role === "admin" ? "降为学生" : "设为管理"}
                        </button>
                      )}
                      {!isProtected && !isSelf && (
                        <button
                          type="button"
                          className={u.disabled ? "btn small" : "btn small danger"}
                          disabled={pending}
                          onClick={() => setConfirmCtx({ kind: u.disabled ? "unban" : "kick", user: u })}
                        >
                          {u.disabled ? "恢复" : "禁用"}
                        </button>
                      )}
                    </div>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </section>

      <ConfirmReasonDialog
        open={confirmCtx !== null}
        onOpenChange={(open) => !open && setConfirmCtx(null)}
        title={
          confirmCtx?.kind === "kick"
            ? `禁用并踢出 ${confirmCtx.user.username}`
            : confirmCtx?.kind === "unban"
              ? `恢复用户 ${confirmCtx.user.username}`
              : confirmCtx?.kind === "cancel_jobs"
                ? `强制停止 ${confirmCtx.user.username} 的全部活跃任务`
                : `调整角色：${confirmCtx?.user.username ?? ""}`
        }
        description={
          confirmCtx?.kind === "role"
            ? `将把 ${confirmCtx.user.username} 的角色改为「${confirmCtx.nextRole === "admin" ? "管理员" : "普通学生"}」。`
            : confirmCtx?.kind === "kick"
              ? "将立即注销该用户所有会话、禁用账号并取消活跃任务。"
              : "操作将记入全站统一审计日志。"
        }
        danger={confirmCtx?.kind === "kick" || confirmCtx?.kind === "cancel_jobs"}
        pending={pending}
        onConfirm={handleConfirm}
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
              width: "min(680px, 94vw)",
              maxHeight: "85vh",
              overflowY: "auto",
              padding: 24,
              borderRadius: 18,
              zIndex: 71,
              display: "grid",
              gap: 12,
            }}
          >
            <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
              <Dialog.Title style={{ margin: 0, fontSize: 17 }}>
                用户详情：{detail?.user.username} {detail?.user.displayName ? `(${detail.user.displayName})` : ""}
              </Dialog.Title>
              <Dialog.Close asChild>
                <button type="button" className="btn small quiet"><X size={16} /></button>
              </Dialog.Close>
            </div>
            {detail && (
              <>
                <div style={{ fontSize: 13 }} className="muted">
                  角色：{detail.user.role} {detail.isBootstrapAdmin ? "（主管理员受保护）" : ""} · 教务状态：{detail.jwxtStatus} · 最近核验：{fmtTime(detail.lastVerifiedAt)}
                </div>
                <div style={{ padding: 12, borderRadius: 12, background: "var(--surface-sunken)", fontSize: 13 }}>
                  <strong>培养方案绑定：</strong>
                  {detail.binding?.hasBinding
                    ? `${detail.binding.planTitle}（过期：${fmtTime(detail.binding.expiresAt)}）`
                    : "尚未同步培养方案"}
                </div>
                <div>
                  <h3 style={{ margin: "0 0 6px", fontSize: 14 }}>关联任务（{detail.jobs.length}）</h3>
                  <div style={{ display: "grid", gap: 4, fontSize: 12.5 }}>
                    {detail.jobs.slice(0, 20).map((j) => (
                      <div key={j.id} style={{ padding: "6px 10px", borderRadius: 8, background: "var(--surface-sunken)" }}>
                        {j.name} · <code>{j.mode}</code> · <code>{j.status}</code> · {fmtTime(j.createdAt)}
                      </div>
                    ))}
                    {detail.jobs.length === 0 && <span className="muted">暂无任务。</span>}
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

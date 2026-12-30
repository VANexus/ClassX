"use client";

import { useState, useTransition } from "react";
import { userAction } from "@/app/actions/admin";
import type { AdminUser } from "@/lib/types";

export function UsersClient({ initialUsers }: { initialUsers: AdminUser[] }) {
  const [prevInitial, setPrevInitial] = useState(initialUsers);
  const [users, setUsers] = useState<AdminUser[]>(initialUsers);
  if (prevInitial !== initialUsers) {
    setPrevInitial(initialUsers);
    setUsers(initialUsers);
  }
  const [msg, setMsg] = useState("");
  const [err, setErr] = useState("");
  const [pending, startTransition] = useTransition();

  function act(id: string, action: "kick" | "unban") {
    setMsg("");
    setErr("");
    startTransition(async () => {
      const res = await userAction(id, action);
      if (res.error) setErr(res.error);
      else {
        setUsers((prev) =>
          prev.map((u) => (u.id === id ? { ...u, disabled: action === "kick" } : u)),
        );
        setMsg(action === "kick" ? "已禁用并踢出该用户。" : "已解除禁用。");
      }
    });
  }

  return (
    <div style={{ display: "grid", gap: 16 }}>
      {err && <p className="notice error" role="alert">{err}</p>}
      {msg && <p className="notice success" role="status">{msg}</p>}
      <section className="glass-panel" style={{ padding: 20, overflowX: "auto" }}>
        <table style={{ width: "100%", borderCollapse: "collapse", fontSize: 13.5 }}>
          <thead>
            <tr>
              <th style={{ textAlign: "left", padding: 8 }}>学号</th>
              <th style={{ textAlign: "left", padding: 8 }}>姓名</th>
              <th style={{ textAlign: "left", padding: 8 }}>角色</th>
              <th style={{ textAlign: "left", padding: 8 }}>教务状态</th>
              <th style={{ textAlign: "left", padding: 8 }}>待执行任务</th>
              <th style={{ textAlign: "right", padding: 8 }}>操作</th>
            </tr>
          </thead>
          <tbody>
            {users.map((u) => (
              <tr key={u.id} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                <td style={{ padding: 8 }}><strong>{u.username}</strong></td>
                <td style={{ padding: 8 }}>{u.displayName || "—"}</td>
                <td style={{ padding: 8 }}>{u.role === "admin" ? "管理员" : "学生"}</td>
                <td style={{ padding: 8 }}>{u.jwxtStatus}</td>
                <td style={{ padding: 8 }}>{u.armedJobs}</td>
                <td style={{ padding: 8, textAlign: "right" }}>
                  {u.role !== "admin" && (
                    <button
                      type="button"
                      className={u.disabled ? "btn small" : "btn small danger"}
                      disabled={pending}
                      onClick={() => act(u.id, u.disabled ? "unban" : "kick")}
                    >
                      {u.disabled ? "恢复权限" : "踢出禁用"}
                    </button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
    </div>
  );
}

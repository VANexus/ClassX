"use client";

import { Plus, Trash2 } from "lucide-react";
import { useState, useTransition } from "react";
import { createInviteAction, deleteInviteAction } from "@/app/actions/admin";
import type { InviteCode } from "@/lib/types";

export function InvitesClient({ initialInvites }: { initialInvites: InviteCode[] }) {
  const [prevInitial, setPrevInitial] = useState(initialInvites);
  const [invites, setInvites] = useState<InviteCode[]>(initialInvites);
  if (prevInitial !== initialInvites) {
    setPrevInitial(initialInvites);
    setInvites(initialInvites);
  }
  const [maxUses, setMaxUses] = useState(1);
  const [note, setNote] = useState("");
  const [msg, setMsg] = useState("");
  const [err, setErr] = useState("");
  const [pending, startTransition] = useTransition();

  function create(e: React.FormEvent) {
    e.preventDefault();
    setMsg("");
    setErr("");
    startTransition(async () => {
      const res = await createInviteAction({ maxUses: Number(maxUses), note });
      if (res.error) setErr(res.error);
      else if (res.invite) {
        setInvites((prev) => [res.invite!, ...prev]);
        setNote("");
        setMsg(`已生成邀请码：${res.invite.code}`);
      }
    });
  }

  function remove(code: string) {
    setMsg("");
    setErr("");
    startTransition(async () => {
      const res = await deleteInviteAction(code);
      if (res.error) setErr(res.error);
      else setInvites((prev) => prev.filter((i) => i.code !== code));
    });
  }

  return (
    <div style={{ display: "grid", gap: 18 }}>
      {err && <p className="notice error" role="alert">{err}</p>}
      {msg && <p className="notice success" role="status">{msg}</p>}

      <form className="glass-panel" style={{ padding: 20, display: "flex", flexWrap: "wrap", gap: 10, alignItems: "end" }} onSubmit={create}>
        <label style={{ width: 120 }}>
          <span className="muted" style={{ fontSize: 12 }}>最大使用次数</span>
          <input className="field" type="number" min={0} value={maxUses} onChange={(e) => setMaxUses(Number(e.target.value))} />
        </label>
        <label style={{ flex: 1, minWidth: 180 }}>
          <span className="muted" style={{ fontSize: 12 }}>备注</span>
          <input className="field" placeholder="如：宿舍同学" value={note} onChange={(e) => setNote(e.target.value)} />
        </label>
        <button type="submit" className="btn primary" disabled={pending}>
          <Plus size={15} />生成邀请码
        </button>
      </form>

      <section className="glass-panel" style={{ padding: 20, overflowX: "auto" }}>
        <table style={{ width: "100%", borderCollapse: "collapse", fontSize: 13.5 }}>
          <thead>
            <tr>
              <th style={{ textAlign: "left", padding: 8 }}>邀请码</th>
              <th style={{ textAlign: "left", padding: 8 }}>已用 / 上限</th>
              <th style={{ textAlign: "left", padding: 8 }}>备注</th>
              <th style={{ textAlign: "right", padding: 8 }}>操作</th>
            </tr>
          </thead>
          <tbody>
            {invites.map((ic) => (
              <tr key={ic.code} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                <td style={{ padding: 8 }}><code>{ic.code}</code></td>
                <td style={{ padding: 8 }}>{ic.usedCount} / {ic.maxUses === 0 ? "不限" : ic.maxUses}</td>
                <td style={{ padding: 8 }} className="muted">{ic.note || "—"}</td>
                <td style={{ padding: 8, textAlign: "right" }}>
                  <button type="button" className="btn small danger" disabled={pending} onClick={() => remove(ic.code)}>
                    <Trash2 size={14} />删除
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
    </div>
  );
}

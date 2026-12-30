"use client";

import { Copy, Plus, Search, Trash2 } from "lucide-react";
import { useState, useTransition } from "react";
import { createInviteAction, deleteInviteAction } from "@/app/actions/admin";
import type { InviteCode } from "@/lib/types";

export function InvitesClient({ initialInvites }: { initialInvites: InviteCode[] }) {
  const [prevInitial, setPrevInitial] = useState(initialInvites);
  const [invites, setInvites] = useState<InviteCode[]>(initialInvites);
  const [nowMs] = useState(() => Date.now());
  if (prevInitial !== initialInvites) {
    setPrevInitial(initialInvites);
    setInvites(initialInvites);
  }
  const [count, setCount] = useState(1);
  const [maxUses, setMaxUses] = useState(1);
  const [expiresInHours, setExpiresInHours] = useState(0);
  const [note, setNote] = useState("");
  const [query, setQuery] = useState("");
  const [msg, setMsg] = useState("");
  const [err, setErr] = useState("");
  const [pending, startTransition] = useTransition();

  const filtered = invites.filter((ic) => {
    const q = query.trim().toLowerCase();
    if (!q) return true;
    return ic.code.toLowerCase().includes(q) || (ic.note ?? "").toLowerCase().includes(q);
  });

  function create(e: React.FormEvent) {
    e.preventDefault();
    setMsg("");
    setErr("");
    startTransition(async () => {
      const res = await createInviteAction({
        count: Number(count),
        maxUses: Number(maxUses),
        expiresInHours: Number(expiresInHours),
        note,
      });
      if (res.error) setErr(res.error);
      else if (res.invites?.length) {
        setInvites((prev) => [...res.invites!, ...prev]);
        setNote("");
        setMsg(
          res.invites.length === 1
            ? `已生成邀请码：${res.invites[0].code}`
            : `已批量生成 ${res.invites.length} 个邀请码。`,
        );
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

  async function copyText(text: string) {
    try {
      await navigator.clipboard.writeText(text);
      setMsg(`已复制：${text}`);
    } catch {
      setErr("浏览器拒绝访问剪贴板，请手动复制。");
    }
  }

  function statusLabel(ic: InviteCode) {
    if (ic.expiresAt > 0 && ic.expiresAt <= nowMs) return "已过期";
    if (ic.maxUses > 0 && ic.usedCount >= ic.maxUses) return "已用尽";
    return "可用";
  }

  return (
    <div style={{ display: "grid", gap: 18 }}>
      {err && <p className="notice error" role="alert">{err}</p>}
      {msg && <p className="notice success" role="status">{msg}</p>}

      <form className="glass-panel" style={{ padding: 20, display: "flex", flexWrap: "wrap", gap: 10, alignItems: "end" }} onSubmit={create}>
        <label style={{ width: 96 }}>
          <span className="muted" style={{ fontSize: 12 }}>生成数量</span>
          <input className="field" type="number" min={1} max={50} value={count} onChange={(e) => setCount(Number(e.target.value))} />
        </label>
        <label style={{ width: 112 }}>
          <span className="muted" style={{ fontSize: 12 }}>最大使用(0不限)</span>
          <input className="field" type="number" min={0} value={maxUses} onChange={(e) => setMaxUses(Number(e.target.value))} />
        </label>
        <label style={{ width: 120 }}>
          <span className="muted" style={{ fontSize: 12 }}>有效期(小时,0永久)</span>
          <input className="field" type="number" min={0} value={expiresInHours} onChange={(e) => setExpiresInHours(Number(e.target.value))} />
        </label>
        <label style={{ flex: 1, minWidth: 160 }}>
          <span className="muted" style={{ fontSize: 12 }}>备注</span>
          <input className="field" placeholder="如：宿舍同学 / 计科班" value={note} onChange={(e) => setNote(e.target.value)} />
        </label>
        <button type="submit" className="btn primary" disabled={pending}>
          <Plus size={15} />{count > 1 ? `批量生成 ${count} 个` : "生成邀请码"}
        </button>
      </form>

      <section className="glass-panel" style={{ padding: 20, overflowX: "auto", display: "grid", gap: 12 }}>
        <div style={{ position: "relative", maxWidth: 320 }}>
          <Search size={15} style={{ position: "absolute", left: 10, top: 11, opacity: 0.5 }} />
          <input className="field" style={{ paddingLeft: 32 }} placeholder="搜邀请码或备注" value={query} onChange={(e) => setQuery(e.target.value)} />
        </div>
        <table style={{ width: "100%", borderCollapse: "collapse", fontSize: 13.5 }}>
          <thead>
            <tr>
              <th style={{ textAlign: "left", padding: 8 }}>邀请码</th>
              <th style={{ textAlign: "left", padding: 8 }}>状态</th>
              <th style={{ textAlign: "left", padding: 8 }}>已用 / 上限</th>
              <th style={{ textAlign: "left", padding: 8 }}>过期时间</th>
              <th style={{ textAlign: "left", padding: 8 }}>备注</th>
              <th style={{ textAlign: "right", padding: 8 }}>操作</th>
            </tr>
          </thead>
          <tbody>
            {filtered.map((ic) => (
              <tr key={ic.code} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                <td style={{ padding: 8 }}><code>{ic.code}</code></td>
                <td style={{ padding: 8 }}>{statusLabel(ic)}</td>
                <td style={{ padding: 8 }}>{ic.usedCount} / {ic.maxUses === 0 ? "不限" : ic.maxUses}</td>
                <td style={{ padding: 8 }} className="muted">
                  {ic.expiresAt > 0 ? new Date(ic.expiresAt).toLocaleString("zh-CN", { hour12: false }) : "永久"}
                </td>
                <td style={{ padding: 8 }} className="muted">{ic.note || "—"}</td>
                <td style={{ padding: 8, textAlign: "right", whiteSpace: "nowrap" }}>
                  <div style={{ display: "inline-flex", gap: 6 }}>
                    <button type="button" className="btn small quiet" onClick={() => copyText(ic.code)}>
                      <Copy size={13} />复制
                    </button>
                    <button type="button" className="btn small danger" disabled={pending} onClick={() => remove(ic.code)}>
                      <Trash2 size={14} />删除
                    </button>
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
    </div>
  );
}

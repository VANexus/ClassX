"use client";

import { Plus, Trash2 } from "lucide-react";
import { useSearchParams } from "next/navigation";
import { useState, useTransition } from "react";
import { deleteAliasAction, upsertAliasAction } from "@/app/actions/admin";
import type { ReputationAlias } from "@/lib/types";

export function AliasesClient({ initialAliases }: { initialAliases: ReputationAlias[] }) {
  const [prevInitial, setPrevInitial] = useState(initialAliases);
  const [aliases, setAliases] = useState<ReputationAlias[]>(initialAliases);
  if (prevInitial !== initialAliases) {
    setPrevInitial(initialAliases);
    setAliases(initialAliases);
  }
  const searchParams = useSearchParams();
  const initialKind = searchParams.get("kind") === "course" ? "course" : "teacher";
  const initialRaw = searchParams.get("raw") ?? "";
  const [kind, setKind] = useState<"course" | "teacher">(initialKind);
  const [from, setFrom] = useState(initialRaw);
  const [to, setTo] = useState("");
  const [note, setNote] = useState("");
  const [msg, setMsg] = useState("");
  const [err, setErr] = useState("");
  const [pending, startTransition] = useTransition();

  function add(e: React.FormEvent) {
    e.preventDefault();
    setMsg("");
    setErr("");
    startTransition(async () => {
      const res = await upsertAliasAction({ kind, from, to, note });
      if (res.error) setErr(res.error);
      else {
        setAliases(res.aliases ?? []);
        setFrom("");
        setTo("");
        setNote("");
        setMsg("别名映射已加密保存并即时热生效。");
      }
    });
  }

  function remove(id: string) {
    setMsg("");
    setErr("");
    startTransition(async () => {
      const res = await deleteAliasAction(id);
      if (res.error) setErr(res.error);
      else {
        setAliases(res.aliases ?? []);
        setMsg("已删除别名映射。");
      }
    });
  }

  return (
    <div style={{ display: "grid", gap: 18 }}>
      {err && <p className="notice error" role="alert">{err}</p>}
      {msg && <p className="notice success" role="status">{msg}</p>}

      <form className="glass-panel" style={{ padding: 20, display: "flex", flexWrap: "wrap", gap: 10, alignItems: "end" }} onSubmit={add}>
        <label style={{ width: 120 }}>
          <span className="muted" style={{ fontSize: 12 }}>类型</span>
          <select className="field" value={kind} onChange={(e) => setKind(e.target.value as "course" | "teacher")}>
            <option value="teacher">教师别名</option>
            <option value="course">课程别名</option>
          </select>
        </label>
        <label style={{ flex: 1, minWidth: 150 }}>
          <span className="muted" style={{ fontSize: 12 }}>原名称 / 缩写</span>
          <input className="field" required placeholder="如：oys" value={from} onChange={(e) => setFrom(e.target.value)} />
        </label>
        <label style={{ flex: 1, minWidth: 150 }}>
          <span className="muted" style={{ fontSize: 12 }}>规范目标名</span>
          <input className="field" required placeholder="如：欧阳珊" value={to} onChange={(e) => setTo(e.target.value)} />
        </label>
        <label style={{ flex: 1, minWidth: 140 }}>
          <span className="muted" style={{ fontSize: 12 }}>备注</span>
          <input className="field" value={note} onChange={(e) => setNote(e.target.value)} />
        </label>
        <button type="submit" className="btn primary" disabled={pending}>
          <Plus size={15} />添加映射
        </button>
      </form>

      <section className="glass-panel" style={{ padding: 20, overflowX: "auto" }}>
        <table style={{ width: "100%", borderCollapse: "collapse", fontSize: 13.5 }}>
          <thead>
            <tr>
              <th style={{ textAlign: "left", padding: 8 }}>类型</th>
              <th style={{ textAlign: "left", padding: 8 }}>原名称</th>
              <th style={{ textAlign: "left", padding: 8 }}>目标名</th>
              <th style={{ textAlign: "left", padding: 8 }}>备注</th>
              <th style={{ textAlign: "right", padding: 8 }}>操作</th>
            </tr>
          </thead>
          <tbody>
            {aliases.map((a) => (
              <tr key={a.aliasId} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                <td style={{ padding: 8 }}>{a.kind === "teacher" ? "教师" : "课程"}</td>
                <td style={{ padding: 8 }}>{a.from}</td>
                <td style={{ padding: 8 }}><strong>{a.to}</strong></td>
                <td style={{ padding: 8 }} className="muted">{a.note || "—"}</td>
                <td style={{ padding: 8, textAlign: "right" }}>
                  <button type="button" className="btn small danger" disabled={pending} onClick={() => remove(a.aliasId)}>
                    <Trash2 size={14} />删除
                  </button>
                </td>
              </tr>
            ))}
            {aliases.length === 0 && (
              <tr>
                <td colSpan={5} className="muted" style={{ padding: 16, textAlign: "center" }}>
                  暂无自定义别名映射。
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </section>
    </div>
  );
}

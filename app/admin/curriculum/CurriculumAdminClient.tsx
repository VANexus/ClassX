"use client";

import { Trash2 } from "lucide-react";
import { useState, useTransition } from "react";
import { invalidateCurriculumTemplateAction } from "@/app/actions/admin";
import { ConfirmReasonDialog } from "@/components/ConfirmReasonDialog";
import type { AdminCurriculumOverview, AdminTemplateSummary } from "@/lib/types";

function fmtTime(ms?: number) {
  if (!ms) return "—";
  return new Date(ms).toLocaleString("zh-CN", { hour12: false });
}

export function CurriculumAdminClient({ initialData }: { initialData: AdminCurriculumOverview }) {
  const [data, setData] = useState(initialData);
  const [prevInitial, setPrevInitial] = useState(initialData);
  if (prevInitial !== initialData) {
    setPrevInitial(initialData);
    setData(initialData);
  }
  const [target, setTarget] = useState<AdminTemplateSummary | null>(null);
  const [msg, setMsg] = useState("");
  const [err, setErr] = useState("");
  const [pending, startTransition] = useTransition();

  function confirmInvalidate(reason: string) {
    if (!target) return;
    setMsg("");
    setErr("");
    startTransition(async () => {
      const res = await invalidateCurriculumTemplateAction(target.templateId, reason);
      if (res.error) setErr(res.error);
      else {
        setData((prev) => ({
          ...prev,
          stats: {
            ...prev.stats,
            templateCount: Math.max(0, prev.stats.templateCount - 1),
            bindingCount: Math.max(0, prev.stats.bindingCount - (res.unboundUsers ?? 0)),
          },
          templates: prev.templates.filter((t) => t.templateId !== target.templateId),
        }));
        setMsg(`已失效模板「${target.planTitle}」，解绑 ${res.unboundUsers ?? 0} 名用户。`);
      }
      setTarget(null);
    });
  }

  return (
    <div style={{ display: "grid", gap: 18 }}>
      {err && <p className="notice error" role="alert">{err}</p>}
      {msg && <p className="notice success" role="status">{msg}</p>}

      <section style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(180px, 1fr))", gap: 14 }}>
        <div className="glass-panel" style={{ padding: 18 }}>
          <div className="muted" style={{ fontSize: 12.5 }}>共享专业模板数</div>
          <div style={{ fontSize: 24, fontWeight: 700, marginTop: 6 }}>{data.stats.templateCount}</div>
        </div>
        <div className="glass-panel" style={{ padding: 18 }}>
          <div className="muted" style={{ fontSize: 12.5 }}>已绑定用户数</div>
          <div style={{ fontSize: 24, fontWeight: 700, marginTop: 6 }}>{data.stats.bindingCount}</div>
        </div>
        <div className="glass-panel" style={{ padding: 18 }}>
          <div className="muted" style={{ fontSize: 12.5 }}>学业进度快照总数</div>
          <div style={{ fontSize: 24, fontWeight: 700, marginTop: 6 }}>{data.stats.snapshotCount}</div>
        </div>
        <div className="glass-panel" style={{ padding: 18 }}>
          <div className="muted" style={{ fontSize: 12.5 }}>课表降级率</div>
          <div style={{ fontSize: 24, fontWeight: 700, marginTop: 6 }}>{data.stats.fallbackRatePct}%</div>
          <div className="muted" style={{ fontSize: 12 }}>降级用户 {data.stats.fallbackBindingCount}</div>
        </div>
      </section>

      <section className="glass-panel" style={{ padding: 20, overflowX: "auto" }}>
        <table style={{ width: "100%", borderCollapse: "collapse", fontSize: 13 }}>
          <thead>
            <tr>
              <th style={{ textAlign: "left", padding: 8 }}>培养方案标题</th>
              <th style={{ textAlign: "left", padding: 8 }}>学院</th>
              <th style={{ textAlign: "left", padding: 8 }}>哈希前缀</th>
              <th style={{ textAlign: "left", padding: 8 }}>课程数</th>
              <th style={{ textAlign: "left", padding: 8 }}>绑定人数</th>
              <th style={{ textAlign: "left", padding: 8 }}>最近更新</th>
              <th style={{ textAlign: "left", padding: 8 }}>最早过期</th>
              <th style={{ textAlign: "right", padding: 8 }}>操作</th>
            </tr>
          </thead>
          <tbody>
            {data.templates.map((t) => (
              <tr key={t.templateId} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                <td style={{ padding: 8 }}><strong>{t.planTitle}</strong></td>
                <td style={{ padding: 8 }}>{t.college || "—"}</td>
                <td style={{ padding: 8 }}><code>{t.hashPrefix}</code></td>
                <td style={{ padding: 8 }}>{t.courseCount}</td>
                <td style={{ padding: 8 }}>{t.bindingCount}</td>
                <td style={{ padding: 8 }} className="muted">{fmtTime(t.updatedAt)}</td>
                <td style={{ padding: 8 }} className="muted">{fmtTime(t.earliestExpiresAt)}</td>
                <td style={{ padding: 8, textAlign: "right" }}>
                  <button type="button" className="btn small danger" disabled={pending} onClick={() => setTarget(t)}>
                    <Trash2 size={14} />失效缓存
                  </button>
                </td>
              </tr>
            ))}
            {data.templates.length === 0 && (
              <tr>
                <td colSpan={8} className="muted" style={{ padding: 18, textAlign: "center" }}>
                  暂无已缓存的培养方案模板。
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </section>

      <ConfirmReasonDialog
        open={target !== null}
        onOpenChange={(open) => !open && setTarget(null)}
        title={`失效培养方案模板：${target?.planTitle ?? ""}`}
        description={`将删除该共享模板并解绑 ${target?.bindingCount ?? 0} 名用户（用户下次同步时重新从教务拉取）。`}
        confirmLabel="确认失效"
        pending={pending}
        onConfirm={confirmInvalidate}
      />
    </div>
  );
}

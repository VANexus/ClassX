"use client";

import { Sparkles, Check, Eye } from "lucide-react";
import Link from "next/link";
import { useState, useTransition } from "react";
import { generateRecommendationsAction } from "@/app/actions/plan";
import type { RecommendedPlan } from "@/lib/types";

export function SmartRecommenderPanel({
  hasPlan,
  onApplyPlan,
  onPreviewPlan,
  activePreviewStrategy,
}: {
  hasPlan: boolean;
  onApplyPlan: (plan: RecommendedPlan) => void;
  onPreviewPlan: (plan: RecommendedPlan | null) => void;
  activePreviewStrategy: string;
}) {
  const [open, setOpen] = useState(false);
  const [targetCredits, setTargetCredits] = useState(6);
  const [campus, setCampus] = useState("");
  const [noEarlyMorning, setNoEarlyMorning] = useState(true);
  const [avoidBlack, setAvoidBlack] = useState(true);
  const [includeFullForWatch, setIncludeFullForWatch] = useState(false);
  const [plans, setPlans] = useState<RecommendedPlan[]>([]);
  const [err, setErr] = useState("");
  const [pending, startTransition] = useTransition();

  function run() {
    setErr("");
    startTransition(async () => {
      const res = await generateRecommendationsAction({
        targetCredits,
        campus,
        noEarlyMorning,
        avoidBlack,
        preferCompact: true,
        includeFullForWatch,
      });
      if (res.error) {
        setErr(res.error);
        return;
      }
      setPlans(res.plans ?? []);
      if ((res.plans ?? []).length === 0) {
        setErr("当前约束下未找到无冲突组合，请适当放宽校区/早八/满员捡漏条件。");
      }
    });
  }

  return (
    <div style={{ marginBottom: 14 }}>
      <div style={{ display: "flex", alignItems: "center", gap: 10, flexWrap: "wrap" }}>
        <button
          type="button"
          className={open ? "btn primary small" : "btn small"}
          onClick={() => {
            setOpen(!open);
            if (open) onPreviewPlan(null);
          }}
        >
          <Sparkles size={15} />
          智能排课推荐
        </button>
        {!hasPlan && (
          <Link href="/plan" className="muted" style={{ fontSize: 12.5 }}>
            先同步培养方案可优先补缺 →
          </Link>
        )}
      </div>

      {open && (
        <div
          className="glass-panel"
          style={{
            marginTop: 10,
            padding: 16,
            borderRadius: 18,
          }}
        >
          <div style={{ display: "flex", flexWrap: "wrap", gap: 10, alignItems: "center", marginBottom: 10 }}>
            <label style={{ fontSize: 12.5, display: "inline-flex", alignItems: "center", gap: 6 }}>
              补充学分
              <input
                className="field"
                type="number"
                min={1}
                max={18}
                step={0.5}
                value={targetCredits}
                onChange={(e) => setTargetCredits(Number(e.target.value))}
                style={{ width: 72, minHeight: 34, padding: "4px 8px" }}
              />
            </label>
            <select
              className="field"
              aria-label="推荐校区"
              value={campus}
              onChange={(e) => setCampus(e.target.value)}
              style={{ width: "auto", minHeight: 34, padding: "4px 10px" }}
            >
              <option value="">自动识别校区</option>
              <option value="佛山校区">佛山校区</option>
              <option value="广州校区">广州校区</option>
            </select>
            <label style={{ fontSize: 12.5, display: "inline-flex", alignItems: "center", gap: 4 }}>
              <input type="checkbox" checked={noEarlyMorning} onChange={(e) => setNoEarlyMorning(e.target.checked)} />
              禁早八
            </label>
            <label style={{ fontSize: 12.5, display: "inline-flex", alignItems: "center", gap: 4 }}>
              <input type="checkbox" checked={avoidBlack} onChange={(e) => setAvoidBlack(e.target.checked)} />
              避黑榜
            </label>
            <label style={{ fontSize: 12.5, display: "inline-flex", alignItems: "center", gap: 4 }}>
              <input
                type="checkbox"
                checked={includeFullForWatch}
                onChange={(e) => setIncludeFullForWatch(e.target.checked)}
              />
              含满员捡漏
            </label>
            <button type="button" className="btn primary small" onClick={run} disabled={pending}>
              {pending ? "正在求解…" : "生成方案"}
            </button>
          </div>

          {err && <p className="notice error" style={{ marginBottom: 10 }}>{err}</p>}

          {plans.length > 0 && (
            <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(230px, 1fr))", gap: 10 }}>
              {plans.map((p) => {
                const isPrev = activePreviewStrategy === p.strategy;
                return (
                  <div
                    key={p.strategy}
                    style={{
                      padding: 12,
                      borderRadius: 14,
                      background: "var(--surface-inset)",
                      border: isPrev ? "1.5px solid var(--primary)" : "1px solid var(--border-subtle)",
                    }}
                  >
                    <div style={{ display: "flex", justifyContent: "space-between", alignItems: "baseline", gap: 6 }}>
                      <strong style={{ fontSize: 14 }}>{p.title}</strong>
                      <span style={{ fontSize: 12, color: "var(--accent-ink)", fontWeight: 600 }}>
                        {p.totalCredits} 学分{p.avgScore > 0 ? ` · 均分 ${p.avgScore}` : ""}
                      </span>
                    </div>
                    <p className="muted" style={{ fontSize: 12, margin: "4px 0 8px" }}>
                      {p.description}
                    </p>
                    <ul style={{ margin: "0 0 10px", paddingLeft: 16, fontSize: 12.5, display: "grid", gap: 3 }}>
                      {p.items.map((it) => (
                        <li key={it.classId}>
                          <strong>{it.courseName}</strong>（{it.teacher || "待定"} · {it.creditsNum}分）
                          {it.backups?.length ? ` +${it.backups.length}备选` : ""}
                        </li>
                      ))}
                    </ul>
                    <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
                      <button
                        type="button"
                        className="btn small"
                        onClick={() => onPreviewPlan(isPrev ? null : p)}
                      >
                        <Eye size={13} />
                        {isPrev ? "取消预览" : "预览"}
                      </button>
                      <button
                        type="button"
                        className="btn primary small"
                        onClick={() => onApplyPlan(p)}
                      >
                        <Check size={13} />
                        一键填入志愿
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      )}
    </div>
  );
}

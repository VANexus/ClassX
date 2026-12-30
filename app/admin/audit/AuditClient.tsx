"use client";

import { Search } from "lucide-react";
import { useState } from "react";
import type { AdminAuditLog } from "@/lib/types";

function fmtTime(ms: number) {
  return new Date(ms).toLocaleString("zh-CN", { hour12: false });
}

export function AuditClient({
  initialLogs,
  initialTotal,
}: {
  initialLogs: AdminAuditLog[];
  initialTotal: number;
}) {
  const [moduleFilter, setModuleFilter] = useState("all");
  const [query, setQuery] = useState("");

  const filtered = initialLogs.filter((l) => {
    if (moduleFilter !== "all" && l.module !== moduleFilter) return false;
    const q = query.trim().toLowerCase();
    if (!q) return true;
    return (
      l.actorName.toLowerCase().includes(q) ||
      l.action.toLowerCase().includes(q) ||
      l.targetLabel.toLowerCase().includes(q) ||
      l.reason.toLowerCase().includes(q) ||
      l.summary.toLowerCase().includes(q)
    );
  });

  return (
    <div style={{ display: "grid", gap: 16 }}>
      <section className="glass-panel" style={{ padding: 18, display: "flex", flexWrap: "wrap", gap: 10 }}>
        <div style={{ position: "relative", flex: 1, minWidth: 200 }}>
          <Search size={15} style={{ position: "absolute", left: 10, top: 11, opacity: 0.5 }} />
          <input
            className="field"
            style={{ paddingLeft: 32 }}
            placeholder="搜操作人 / 动作 / 目标 / 原因"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
        </div>
        <select className="field" style={{ width: 150 }} value={moduleFilter} onChange={(e) => setModuleFilter(e.target.value)}>
          <option value="all">全部模块</option>
          <option value="settings">全局设置</option>
          <option value="jobs">任务监控</option>
          <option value="curriculum">培养方案</option>
          <option value="reputation">口碑 CMS</option>
          <option value="aliases">别名映射</option>
          <option value="invites">邀请码</option>
          <option value="users">用户管理</option>
        </select>
      </section>

      <section className="glass-panel" style={{ padding: 18, overflowX: "auto" }}>
        <div className="muted" style={{ fontSize: 12.5, marginBottom: 10 }}>
          共 {initialTotal} 条审计记录（显示 {filtered.length} 条 · 红黑榜字段严格脱敏零明文）
        </div>
        <table style={{ width: "100%", borderCollapse: "collapse", fontSize: 13 }}>
          <thead>
            <tr>
              <th style={{ textAlign: "left", padding: 8 }}>时间</th>
              <th style={{ textAlign: "left", padding: 8 }}>操作人</th>
              <th style={{ textAlign: "left", padding: 8 }}>模块</th>
              <th style={{ textAlign: "left", padding: 8 }}>动作</th>
              <th style={{ textAlign: "left", padding: 8 }}>目标</th>
              <th style={{ textAlign: "left", padding: 8 }}>原因</th>
              <th style={{ textAlign: "left", padding: 8 }}>摘要</th>
            </tr>
          </thead>
          <tbody>
            {filtered.map((l) => (
              <tr key={l.id} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                <td style={{ padding: 8, whiteSpace: "nowrap" }} className="muted">{fmtTime(l.createdAt)}</td>
                <td style={{ padding: 8 }}>{l.actorName}</td>
                <td style={{ padding: 8 }}><code>{l.module}</code></td>
                <td style={{ padding: 8 }}><code>{l.action}</code></td>
                <td style={{ padding: 8 }}>{l.targetLabel || l.targetId || "—"}</td>
                <td style={{ padding: 8 }}>{l.reason || "—"}</td>
                <td style={{ padding: 8 }} className="muted">{l.summary || "—"}</td>
              </tr>
            ))}
            {filtered.length === 0 && (
              <tr>
                <td colSpan={7} className="muted" style={{ padding: 18, textAlign: "center" }}>暂无匹配审计日志。</td>
              </tr>
            )}
          </tbody>
        </table>
      </section>
    </div>
  );
}

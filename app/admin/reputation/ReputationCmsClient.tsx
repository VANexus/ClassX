"use client";

import * as Dialog from "@radix-ui/react-dialog";
import * as Tabs from "@radix-ui/react-tabs";
import { flexRender } from "@tanstack/react-table/flex-render";
import {
  getCoreRowModel,
  getSortedRowModel,
  useLegacyTable,
  type LegacyColumnDef,
} from "@tanstack/react-table/legacy";
import {
  Download,
  Eye,
  EyeOff,
  Pencil,
  Plus,
  Search,
  Trash2,
  Upload,
  X,
} from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useMemo, useState, useTransition } from "react";
import {
  applyReputationImportAction,
  batchMutateReputationAction,
  createReputationAction,
  deleteReputationAction,
  previewReputationImportAction,
  restoreReputationBackupAction,
  updateReputationAction,
} from "@/app/actions/admin";
import { ConfirmReasonDialog } from "@/components/ConfirmReasonDialog";
import { apiUrl } from "@/lib/api";
import type {
  AdminReputationEntry,
  ImportPreview,
  ReputationAuditLog,
  ReputationGapReport,
  ReputationPayload,
  ReputationStats,
} from "@/lib/types";

const emptyPayload: ReputationPayload = {
  board: "",
  courseName: "",
  teacherName: "",
  score: null,
  statsSummary: "",
  campus: "佛山",
  reasons: "",
  attendance: "",
  examMode: "",
  grading: "",
  notes: "",
};

const tierText: Record<string, string> = {
  red: "红榜",
  neutral: "中性",
  black: "黑榜",
  unrated: "暂无评分",
};

const diffText: Record<string, { label: string; color: string }> = {
  added: { label: "新增", color: "var(--ok-ink)" },
  changed: { label: "变更", color: "var(--accent-ink)" },
  manual_conflict: { label: "人工冲突", color: "var(--warn-ink)" },
  unchanged: { label: "未变", color: "var(--text-secondary)" },
};

export function ReputationCmsClient({
  initialItems,
  initialTotal,
  initialPage,
  initialPageSize,
  initialBoards,
  initialCampuses,
  initialStats,
  initialLogs,
  initialGaps,
  initialDegraded,
  initialQuery,
}: {
  initialItems: AdminReputationEntry[];
  initialTotal: number;
  initialPage: number;
  initialPageSize: number;
  initialBoards: string[];
  initialCampuses: string[];
  initialStats: ReputationStats;
  initialLogs: ReputationAuditLog[];
  initialGaps: ReputationGapReport | null;
  initialDegraded: boolean;
  initialQuery: {
    q: string;
    tier: string;
    status: string;
    campus: string;
    board: string;
    manualOnly: boolean;
  };
}) {
  const router = useRouter();
  const [q, setQ] = useState(initialQuery.q);
  const [tier, setTier] = useState(initialQuery.tier);
  const [status, setStatus] = useState(initialQuery.status);
  const [campus, setCampus] = useState(initialQuery.campus);
  const [board, setBoard] = useState(initialQuery.board);
  const [manualOnly, setManualOnly] = useState(initialQuery.manualOnly);

  const [editing, setEditing] = useState<AdminReputationEntry | null>(null);
  const [creating, setCreating] = useState(false);
  const [form, setForm] = useState<ReputationPayload>(emptyPayload);
  const [formStatus, setFormStatus] = useState<"active" | "hidden">("active");
  const [scoreText, setScoreText] = useState("");

  const [preview, setPreview] = useState<ImportPreview | null>(null);
  const [overwriteManual, setOverwriteManual] = useState(false);

  const [msg, setMsg] = useState("");
  const [err, setErr] = useState("");
  const [pending, startTransition] = useTransition();
  const [sorting, setSorting] = useState<{ id: string; desc: boolean }[]>([]);
  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const [batchCtx, setBatchCtx] = useState<{
    action: "hide" | "restore" | "soft_delete" | "set_tier";
    tier?: "red" | "neutral" | "black";
    label: string;
  } | null>(null);

  function toggleSelect(id: string) {
    setSelectedIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  }

  function toggleSelectAll() {
    if (selectedIds.length === initialItems.length) setSelectedIds([]);
    else setSelectedIds(initialItems.map((it) => it.entryId));
  }

  function executeBatch(reason: string) {
    if (!batchCtx || selectedIds.length === 0) return;
    setMsg("");
    setErr("");
    startTransition(async () => {
      const res = await batchMutateReputationAction({
        ids: selectedIds,
        action: batchCtx.action,
        tier: batchCtx.tier,
        reason,
      });
      if (res.error) setErr(res.error);
      else {
        setMsg(`批量操作完成，共更新 ${res.updated ?? 0} 条加密记录。`);
        setSelectedIds([]);
        router.refresh();
      }
      setBatchCtx(null);
    });
  }

  function openCreatePrefilled(courseName: string, teacherName: string, campusName?: string, category?: string) {
    setEditing(null);
    setForm({
      ...emptyPayload,
      courseName,
      teacherName,
      campus: campusName || "佛山",
      board: category || "",
    });
    setFormStatus("active");
    setScoreText("");
    setCreating(true);
  }

  const totalPages = Math.max(1, Math.ceil(initialTotal / initialPageSize));

  const columns = useMemo<LegacyColumnDef<AdminReputationEntry>[]>(
    () => [
      {
        id: "course",
        accessorFn: (row) => row.payload.courseName,
        header: "课程 / 板块",
        cell: ({ row }) => (
          <>
            <strong>{row.original.payload.courseName}</strong>
            <div className="muted" style={{ fontSize: 12 }}>
              {row.original.payload.board || "未分类"}
            </div>
          </>
        ),
      },
      {
        id: "teacher",
        accessorFn: (row) => row.payload.teacherName || "",
        header: "教师",
        cell: ({ row }) => row.original.payload.teacherName || "—",
      },
      {
        id: "score",
        accessorFn: (row) => row.payload.score ?? -1,
        header: "评分",
        cell: ({ row }) => {
          const it = row.original;
          return (
            <>
              <span style={{ fontWeight: 600 }}>
                {tierText[it.tier]}
                {it.payload.score !== null && it.payload.score !== undefined
                  ? ` · ${it.payload.score.toFixed(1)}`
                  : ""}
              </span>
              {it.manualEdited && (
                <span className="muted" style={{ fontSize: 11, marginLeft: 6 }}>
                  人工保护
                </span>
              )}
            </>
          );
        },
      },
      {
        id: "campus",
        accessorFn: (row) => row.payload.campus || "",
        header: "校区",
        cell: ({ row }) => row.original.payload.campus || "—",
      },
      {
        id: "status",
        accessorFn: (row) => row.status,
        header: "状态",
        cell: ({ row }) => (row.original.status === "hidden" ? "已隐藏" : "展示中"),
      },
    ],
    [],
  );

  const table = useLegacyTable({
    data: initialItems,
    columns,
    state: { sorting },
    onSortingChange: setSorting,
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
  });

  function navigate(nextPage = 1, overrides?: Partial<typeof initialQuery>) {
    const sp = new URLSearchParams();
    const vals = { q, tier, status, campus, board, manualOnly, ...overrides };
    if (vals.q.trim()) sp.set("q", vals.q.trim());
    if (vals.tier && vals.tier !== "all") sp.set("tier", vals.tier);
    if (vals.status && vals.status !== "all") sp.set("status", vals.status);
    if (vals.campus && vals.campus !== "all") sp.set("campus", vals.campus);
    if (vals.board && vals.board !== "all") sp.set("board", vals.board);
    if (vals.manualOnly) sp.set("manualOnly", "true");
    sp.set("page", String(nextPage));
    router.push(`/admin/reputation?${sp.toString()}`);
  }

  function openCreate() {
    setCreating(true);
    setEditing(null);
    setForm(emptyPayload);
    setScoreText("");
    setFormStatus("active");
  }

  function openEdit(item: AdminReputationEntry) {
    setCreating(false);
    setEditing(item);
    setForm({ ...emptyPayload, ...item.payload });
    setScoreText(item.payload.score !== null && item.payload.score !== undefined ? String(item.payload.score) : "");
    setFormStatus(item.status === "hidden" ? "hidden" : "active");
  }

  function saveModal(e: React.FormEvent) {
    e.preventDefault();
    setMsg("");
    setErr("");
    const parsedScore = scoreText.trim() === "" ? null : Number(scoreText);
    if (parsedScore !== null && (!Number.isFinite(parsedScore) || parsedScore < 0 || parsedScore > 5)) {
      setErr("评分需留空或填写 0–5 之间的数字。");
      return;
    }
    const payload = { ...form, score: parsedScore };
    startTransition(async () => {
      const res = editing
        ? await updateReputationAction(editing.entryId, formStatus, payload)
        : await createReputationAction(payload);
      if (res.error) {
        setErr(res.error);
        return;
      }
      setEditing(null);
      setCreating(false);
      setMsg(editing ? "口碑已加密更新并标记人工保护。" : "新口碑已加密入库并即时生效。");
      router.refresh();
    });
  }

  function toggleHidden(item: AdminReputationEntry) {
    setMsg("");
    setErr("");
    startTransition(async () => {
      const nextStatus = item.status === "hidden" ? "active" : "hidden";
      const res = await updateReputationAction(item.entryId, nextStatus, {
        ...emptyPayload,
        ...item.payload,
      });
      if (res.error) setErr(res.error);
      else {
        setMsg(nextStatus === "hidden" ? "已隐藏该口碑记录。" : "已恢复展示该口碑记录。");
        router.refresh();
      }
    });
  }

  function remove(item: AdminReputationEntry) {
    setMsg("");
    setErr("");
    startTransition(async () => {
      const res = await deleteReputationAction(item.entryId);
      if (res.error) setErr(res.error);
      else {
        setMsg("已软删除该口碑记录。");
        router.refresh();
      }
    });
  }

  function handlePreview(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setMsg("");
    setErr("");
    const fd = new FormData(e.currentTarget);
    startTransition(async () => {
      const res = await previewReputationImportAction(fd);
      if (res.error) setErr(res.error);
      else if (res.preview) {
        setPreview(res.preview);
        setMsg("Excel 已纯内存解析完毕，请核对四态 Diff 后再确认加密合并。");
      }
    });
  }

  function handleApplyImport() {
    if (!preview) return;
    setMsg("");
    setErr("");
    startTransition(async () => {
      const res = await applyReputationImportAction(preview.previewToken, overwriteManual);
      if (res.error) setErr(res.error);
      else if (res.result) {
        setPreview(null);
        setMsg(
          `导入完成：新增 ${res.result.added}，更新 ${res.result.updated}，跳过人工冲突 ${res.result.skipped}，未变 ${res.result.unchanged}。`,
        );
        router.refresh();
      }
    });
  }

  function handleRestore(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setMsg("");
    setErr("");
    const fd = new FormData(e.currentTarget);
    startTransition(async () => {
      const res = await restoreReputationBackupAction(fd);
      if (res.error) setErr(res.error);
      else {
        setMsg(`密文灾备恢复完成，共写入 ${res.added} 条记录。`);
        router.refresh();
      }
    });
  }

  return (
    <div style={{ display: "grid", gap: 18 }}>
      {initialDegraded && (
        <p className="notice error" role="alert">
          MongoDB 当前处于降级状态，口碑库读写暂不可用（不影响抢课主链路）。
        </p>
      )}
      {err && <p className="notice error" role="alert">{err}</p>}
      {msg && <p className="notice success" role="status">{msg}</p>}

      <section
        style={{
          display: "grid",
          gridTemplateColumns: "repeat(auto-fit, minmax(120px, 1fr))",
          gap: 10,
        }}
      >
        {[
          ["总记录", initialStats.total],
          ["红榜 ≥4.0", initialStats.red],
          ["中性", initialStats.neutral],
          ["黑榜 ≤2.5", initialStats.black],
          ["暂无评分", initialStats.unrated],
          ["人工保护", initialStats.manualCount],
        ].map(([label, val]) => (
          <div key={String(label)} className="glass-panel" style={{ padding: "12px 14px", borderRadius: 16 }}>
            <div className="muted" style={{ fontSize: 12 }}>{label}</div>
            <strong style={{ fontSize: 20 }}>{val}</strong>
          </div>
        ))}
      </section>

      <Tabs.Root defaultValue="entries">
        <Tabs.List
          className="segmented"
          aria-label="口碑 CMS 分区"
          style={{ marginBottom: 16, maxWidth: 680 }}
        >
          <Tabs.Trigger value="entries" className="btn small quiet">口碑库管理</Tabs.Trigger>
          <Tabs.Trigger value="gaps" className="btn small quiet">
            缺口诊断{initialGaps ? ` (${initialGaps.unmatchedCount})` : ""}
          </Tabs.Trigger>
          <Tabs.Trigger value="import" className="btn small quiet">Excel 增量导入</Tabs.Trigger>
          <Tabs.Trigger value="backup" className="btn small quiet">密文灾备</Tabs.Trigger>
          <Tabs.Trigger value="audit" className="btn small quiet">审计日志</Tabs.Trigger>
        </Tabs.List>

        <Tabs.Content value="entries">
          <section className="glass-panel" style={{ padding: 20, display: "grid", gap: 14 }}>
            <form
              style={{ display: "flex", flexWrap: "wrap", gap: 8, alignItems: "center" }}
              onSubmit={(e) => {
                e.preventDefault();
                navigate(1);
              }}
            >
              <div style={{ position: "relative", flex: 1, minWidth: 200 }}>
                <input
                  className="field"
                  placeholder="搜课程、老师、板块或评语…"
                  value={q}
                  onChange={(e) => setQ(e.target.value)}
                />
              </div>
              <select className="field" style={{ width: "auto" }} value={tier} onChange={(e) => { setTier(e.target.value); navigate(1, { tier: e.target.value }); }}>
                <option value="all">全部档位</option>
                <option value="red">红榜</option>
                <option value="neutral">中性</option>
                <option value="black">黑榜</option>
                <option value="unrated">暂无评分</option>
              </select>
              <select className="field" style={{ width: "auto" }} value={status} onChange={(e) => { setStatus(e.target.value); navigate(1, { status: e.target.value }); }}>
                <option value="all">全部状态</option>
                <option value="active">正常展示</option>
                <option value="hidden">已隐藏</option>
              </select>
              <select className="field" style={{ width: "auto" }} value={campus} onChange={(e) => { setCampus(e.target.value); navigate(1, { campus: e.target.value }); }}>
                <option value="all">全部校区</option>
                {initialCampuses.map((c) => <option key={c} value={c}>{c}</option>)}
              </select>
              <select className="field" style={{ width: "auto" }} value={board} onChange={(e) => { setBoard(e.target.value); navigate(1, { board: e.target.value }); }}>
                <option value="all">全部板块</option>
                {initialBoards.map((b) => <option key={b} value={b}>{b}</option>)}
              </select>
              <label style={{ fontSize: 13, display: "inline-flex", alignItems: "center", gap: 4 }}>
                <input
                  type="checkbox"
                  checked={manualOnly}
                  onChange={(e) => {
                    setManualOnly(e.target.checked);
                    navigate(1, { manualOnly: e.target.checked });
                  }}
                />
                仅人工编辑
              </label>
              <button type="submit" className="btn small">
                <Search size={14} />查询
              </button>
              <button type="button" className="btn primary small" onClick={openCreate}>
                <Plus size={14} />新增口碑
              </button>
            </form>

            {selectedIds.length > 0 && (
              <div
                style={{
                  display: "flex",
                  flexWrap: "wrap",
                  gap: 8,
                  alignItems: "center",
                  padding: "10px 14px",
                  borderRadius: 12,
                  background: "var(--accent-soft)",
                  fontSize: 13,
                }}
              >
                <strong>已选 {selectedIds.length} 条</strong>
                <button type="button" className="btn small" disabled={pending} onClick={() => setBatchCtx({ action: "hide", label: "批量隐藏" })}>批量隐藏</button>
                <button type="button" className="btn small" disabled={pending} onClick={() => setBatchCtx({ action: "restore", label: "批量恢复" })}>批量恢复</button>
                <button type="button" className="btn small" disabled={pending} onClick={() => setBatchCtx({ action: "set_tier", tier: "red", label: "批量改红榜" })}>改红榜</button>
                <button type="button" className="btn small" disabled={pending} onClick={() => setBatchCtx({ action: "set_tier", tier: "neutral", label: "批量改中性" })}>改中性</button>
                <button type="button" className="btn small" disabled={pending} onClick={() => setBatchCtx({ action: "set_tier", tier: "black", label: "批量改黑榜" })}>改黑榜</button>
                <button type="button" className="btn small danger" disabled={pending} onClick={() => setBatchCtx({ action: "soft_delete", label: "批量软删" })}>批量软删</button>
                <button type="button" className="btn small quiet" onClick={() => setSelectedIds([])}>清空选择</button>
              </div>
            )}

            <div style={{ overflowX: "auto" }}>
              <table style={{ width: "100%", borderCollapse: "collapse", fontSize: 13.5 }}>
                <thead>
                  {table.getHeaderGroups().map((hg) => (
                    <tr key={hg.id}>
                      <th style={{ width: 32, padding: 8 }}>
                        <input
                          type="checkbox"
                          aria-label="全选当前页"
                          checked={initialItems.length > 0 && selectedIds.length === initialItems.length}
                          onChange={toggleSelectAll}
                        />
                      </th>
                      {hg.headers.map((header) => (
                        <th
                          key={header.id}
                          style={{ textAlign: "left", padding: 8, cursor: "pointer", userSelect: "none" }}
                          onClick={header.column.getToggleSortingHandler()}
                        >
                          {flexRender(header.column.columnDef.header, header.getContext())}
                          {header.column.getIsSorted() === "asc" ? " ↑" : header.column.getIsSorted() === "desc" ? " ↓" : ""}
                        </th>
                      ))}
                      <th style={{ textAlign: "right", padding: 8 }}>操作</th>
                    </tr>
                  ))}
                </thead>
                <tbody>
                  {table.getRowModel().rows.map((row) => {
                    const it = row.original;
                    return (
                      <tr key={it.entryId} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                        <td style={{ padding: 8 }}>
                          <input
                            type="checkbox"
                            aria-label={`选择 ${it.payload.courseName}`}
                            checked={selectedIds.includes(it.entryId)}
                            onChange={() => toggleSelect(it.entryId)}
                          />
                        </td>
                        {row.getVisibleCells().map((cell) => (
                          <td key={cell.id} style={{ padding: 8 }}>
                            {flexRender(cell.column.columnDef.cell, cell.getContext())}
                          </td>
                        ))}
                        <td style={{ padding: 8, textAlign: "right", whiteSpace: "nowrap" }}>
                          <button type="button" className="btn small quiet" onClick={() => openEdit(it)} title="编辑">
                            <Pencil size={14} />
                          </button>
                          <button type="button" className="btn small quiet" disabled={pending} onClick={() => toggleHidden(it)} title={it.status === "hidden" ? "恢复" : "隐藏"}>
                            {it.status === "hidden" ? <Eye size={14} /> : <EyeOff size={14} />}
                          </button>
                          <button type="button" className="btn small danger" disabled={pending} onClick={() => remove(it)} title="删除">
                            <Trash2 size={14} />
                          </button>
                        </td>
                      </tr>
                    );
                  })}
                  {initialItems.length === 0 && (
                    <tr>
                      <td colSpan={6} className="muted" style={{ padding: 20, textAlign: "center" }}>
                        当前筛选下没有匹配的口碑记录。
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>

            <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", fontSize: 13 }}>
              <span className="muted">共 {initialTotal} 条 · 第 {initialPage} / {totalPages} 页</span>
              <div style={{ display: "flex", gap: 8 }}>
                <button type="button" className="btn small" disabled={initialPage <= 1} onClick={() => navigate(initialPage - 1)}>
                  上一页
                </button>
                <button type="button" className="btn small" disabled={initialPage >= totalPages} onClick={() => navigate(initialPage + 1)}>
                  下一页
                </button>
              </div>
            </div>
          </section>
        </Tabs.Content>

        <Tabs.Content value="import">
          <section className="glass-panel" style={{ padding: 22, display: "grid", gap: 14 }}>
            <h2 style={{ margin: 0, fontSize: 18 }}>纯内存上传新版 Excel（四态 Diff 预览）</h2>
            <p className="muted" style={{ margin: 0, fontSize: 13.5 }}>
              文件仅在 Go 内存解析，绝不落盘；已人工编辑过的条目默认受保护跳过，可按需勾选强制覆盖。
            </p>
            <form onSubmit={handlePreview} style={{ display: "flex", flexWrap: "wrap", gap: 10, alignItems: "center" }}>
              <input className="field" type="file" name="file" accept=".xlsx" required style={{ maxWidth: 360 }} />
              <button type="submit" className="btn primary" disabled={pending}>
                <Upload size={15} />解析并预览 Diff
              </button>
            </form>

            {preview && (
              <div style={{ display: "grid", gap: 12, marginTop: 8 }}>
                <div style={{ display: "flex", flexWrap: "wrap", gap: 12, fontSize: 13.5 }}>
                  <span>总行：{preview.totalRows}</span>
                  <span style={{ color: "var(--ok-ink)" }}>新增：{preview.addedCount}</span>
                  <span style={{ color: "var(--accent-ink)" }}>变更：{preview.changedCount}</span>
                  <span style={{ color: "var(--warn-ink)" }}>人工冲突：{preview.conflictCount}</span>
                  <span className="muted">未变：{preview.unchangedCount}</span>
                </div>
                <label style={{ display: "inline-flex", alignItems: "center", gap: 6, fontSize: 13.5 }}>
                  <input type="checkbox" checked={overwriteManual} onChange={(e) => setOverwriteManual(e.target.checked)} />
                  强制覆盖已人工编辑的 {preview.conflictCount} 条记录
                </label>
                <div style={{ display: "flex", gap: 10 }}>
                  <button type="button" className="btn primary" disabled={pending} onClick={handleApplyImport}>
                    确认加密合并入库
                  </button>
                  <button type="button" className="btn" onClick={() => setPreview(null)}>
                    取消预览
                  </button>
                </div>
                {preview.items.length > 0 && (
                  <div style={{ maxHeight: 320, overflowY: "auto", borderTop: "1px solid var(--border-subtle)" }}>
                    <table style={{ width: "100%", borderCollapse: "collapse", fontSize: 12.5 }}>
                      <tbody>
                        {preview.items.map((it, idx) => (
                          <tr key={`${it.courseName}-${it.teacherName}-${idx}`} style={{ borderBottom: "1px solid var(--border-subtle)" }}>
                            <td style={{ padding: 6, color: diffText[it.kind]?.color, fontWeight: 600 }}>
                              {diffText[it.kind]?.label}
                            </td>
                            <td style={{ padding: 6 }}>{it.courseName}</td>
                            <td style={{ padding: 6 }}>{it.teacherName || "—"}</td>
                            <td style={{ padding: 6 }}>
                              {it.oldScore !== undefined ? `${it.oldScore} → ` : ""}
                              {it.newScore !== undefined ? it.newScore : "—"}
                            </td>
                            <td style={{ padding: 6 }} className="muted">
                              {it.changedFields?.join("、") || ""}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
              </div>
            )}
          </section>
        </Tabs.Content>

        <Tabs.Content value="gaps">
          <section className="glass-panel" style={{ padding: 20, display: "grid", gap: 14 }}>
            <div style={{ display: "flex", flexWrap: "wrap", gap: 10, fontSize: 13 }}>
              <span className="chip">目录教学班：{initialGaps?.totalCourses ?? 0}</span>
              <span className="chip">综合覆盖率：{initialGaps?.coveragePct ?? 0}%</span>
              <span className="chip">精确匹配：{initialGaps?.matchedExact ?? 0}</span>
              <span className="chip">仅教师匹配：{initialGaps?.matchedTeacher ?? 0}</span>
              <span className="chip">仅课程匹配：{initialGaps?.matchedCourse ?? 0}</span>
              <span className="chip">未匹配：{initialGaps?.unmatchedCount ?? 0}</span>
              <span className="chip">低样本：{initialGaps?.lowSampleCount ?? 0}</span>
            </div>
            <div style={{ overflowX: "auto" }}>
              <table style={{ width: "100%", borderCollapse: "collapse", fontSize: 13 }}>
                <thead>
                  <tr>
                    <th style={{ textAlign: "left", padding: 8 }}>类型</th>
                    <th style={{ textAlign: "left", padding: 8 }}>课程</th>
                    <th style={{ textAlign: "left", padding: 8 }}>教师</th>
                    <th style={{ textAlign: "left", padding: 8 }}>校区</th>
                    <th style={{ textAlign: "left", padding: 8 }}>教学班数</th>
                    <th style={{ textAlign: "right", padding: 8 }}>快捷修复</th>
                  </tr>
                </thead>
                <tbody>
                  {(initialGaps?.gaps ?? []).map((g, idx) => (
                    <tr key={`${g.courseName}-${g.teacher}-${idx}`} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                      <td style={{ padding: 8 }}>
                        <code>{g.gapType === "unmatched" ? "未匹配" : "低样本"}</code>
                      </td>
                      <td style={{ padding: 8 }}><strong>{g.courseName}</strong></td>
                      <td style={{ padding: 8 }}>{g.teacher || "—"}</td>
                      <td style={{ padding: 8 }} className="muted">{g.campus || "—"}</td>
                      <td style={{ padding: 8 }}>{g.classCount}</td>
                      <td style={{ padding: 8, textAlign: "right", whiteSpace: "nowrap" }}>
                        <div style={{ display: "inline-flex", gap: 6 }}>
                          {g.teacher && (
                            <Link
                              className="btn small quiet"
                              href={`/admin/aliases?kind=teacher&raw=${encodeURIComponent(g.teacher)}`}
                            >
                              建教师别名
                            </Link>
                          )}
                          <Link
                            className="btn small quiet"
                            href={`/admin/aliases?kind=course&raw=${encodeURIComponent(g.courseName)}`}
                          >
                            建课程别名
                          </Link>
                          <button
                            type="button"
                            className="btn small primary"
                            onClick={() => openCreatePrefilled(g.courseName, g.teacher, g.campus, g.category)}
                          >
                            预填新建
                          </button>
                        </div>
                      </td>
                    </tr>
                  ))}
                  {(!initialGaps || initialGaps.gaps.length === 0) && (
                    <tr>
                      <td colSpan={6} className="muted" style={{ padding: 18, textAlign: "center" }}>
                        当前目录没有检测到未匹配或低样本缺口。
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          </section>
        </Tabs.Content>

        <Tabs.Content value="backup">
          <section className="glass-panel" style={{ padding: 22, display: "grid", gap: 16 }}>
            <div>
              <h2 style={{ margin: "0 0 6px", fontSize: 18 }}>密文灾备导出（不提供明文 Excel 导出）</h2>
              <p className="muted" style={{ margin: "0 0 12px", fontSize: 13.5 }}>
                导出包使用当前口碑主密钥 AES-256-GCM 封装（<code>.soclrep.enc</code>），包含全部条目与别名映射。
              </p>
              <a className="btn primary" href={apiUrl("/api/admin/reputation/backup")}>
                <Download size={15} />下载密文备份包
              </a>
            </div>
            <div style={{ borderTop: "1px solid var(--border-subtle)", paddingTop: 16 }}>
              <h3 style={{ margin: "0 0 8px", fontSize: 16 }}>从密文备份包恢复</h3>
              <form onSubmit={handleRestore} style={{ display: "flex", flexWrap: "wrap", gap: 10, alignItems: "center" }}>
                <input className="field" type="file" name="file" accept=".enc,.soclrep.enc" required style={{ maxWidth: 360 }} />
                <button type="submit" className="btn" disabled={pending}>
                  <Upload size={15} />解密并恢复
                </button>
              </form>
            </div>
          </section>
        </Tabs.Content>

        <Tabs.Content value="audit">
          <section className="glass-panel" style={{ padding: 20, display: "grid", gap: 8 }}>
            <h2 style={{ margin: "0 0 6px", fontSize: 18 }}>加密审计日志（最近 {initialLogs.length} 条）</h2>
            {initialLogs.map((log) => (
              <div
                key={log.logId}
                style={{
                  display: "flex",
                  flexWrap: "wrap",
                  justifyContent: "space-between",
                  gap: 8,
                  padding: "9px 12px",
                  borderRadius: 12,
                  background: "var(--surface-inset)",
                  fontSize: 13,
                }}
              >
                <div>
                  <strong>{log.actorName || log.actorId}</strong> · {log.action} · {log.summary}
                </div>
                <span className="muted">{new Date(log.atMs).toLocaleString("zh-CN")}</span>
              </div>
            ))}
          </section>
        </Tabs.Content>
      </Tabs.Root>

      <ConfirmReasonDialog
        open={batchCtx !== null}
        onOpenChange={(open) => !open && setBatchCtx(null)}
        title={batchCtx?.label ?? "批量操作"}
        description={`将对选中的 ${selectedIds.length} 条加密口碑记录执行「${batchCtx?.label ?? ""}」，操作记入全站审计日志（零明文）。`}
        danger={batchCtx?.action === "soft_delete"}
        pending={pending}
        onConfirm={executeBatch}
      />

      <Dialog.Root
        open={creating || Boolean(editing)}
        onOpenChange={(open) => {
          if (!open) {
            setCreating(false);
            setEditing(null);
          }
        }}
      >
        <Dialog.Portal>
          <Dialog.Overlay
            style={{ position: "fixed", inset: 0, zIndex: 90, background: "rgb(5 17 37 / .4)", backdropFilter: "blur(6px)" }}
          />
          <Dialog.Content
            style={{
              position: "fixed",
              top: "50%",
              left: "50%",
              transform: "translate(-50%, -50%)",
              zIndex: 91,
              width: "min(94vw, 620px)",
              maxHeight: "88dvh",
              overflowY: "auto",
              padding: 24,
              borderRadius: 22,
              background: "var(--surface-overlay)",
              border: "1px solid var(--border-subtle)",
            }}
            aria-describedby={undefined}
          >
            <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", marginBottom: 14 }}>
              <Dialog.Title style={{ margin: 0, fontSize: 19 }}>
                {editing ? "编辑口碑记录" : "新增口碑记录"}
              </Dialog.Title>
              <Dialog.Close asChild>
                <button type="button" className="btn small quiet" aria-label="关闭"><X size={16} /></button>
              </Dialog.Close>
            </div>
            <form onSubmit={saveModal} style={{ display: "grid", gap: 10 }}>
              <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 10 }}>
                <label>
                  <span className="muted" style={{ fontSize: 12 }}>课程名称 *</span>
                  <input className="field" required value={form.courseName} onChange={(e) => setForm({ ...form, courseName: e.target.value })} />
                </label>
                <label>
                  <span className="muted" style={{ fontSize: 12 }}>任课教师</span>
                  <input className="field" value={form.teacherName} onChange={(e) => setForm({ ...form, teacherName: e.target.value })} />
                </label>
                <label>
                  <span className="muted" style={{ fontSize: 12 }}>推荐指数 (0–5，留空为暂无)</span>
                  <input className="field" type="number" step="0.1" min="0" max="5" value={scoreText} onChange={(e) => setScoreText(e.target.value)} />
                </label>
                <label>
                  <span className="muted" style={{ fontSize: 12 }}>校区</span>
                  <input className="field" value={form.campus} onChange={(e) => setForm({ ...form, campus: e.target.value })} />
                </label>
                <label>
                  <span className="muted" style={{ fontSize: 12 }}>板块</span>
                  <input className="field" value={form.board} onChange={(e) => setForm({ ...form, board: e.target.value })} />
                </label>
                {editing && (
                  <label>
                    <span className="muted" style={{ fontSize: 12 }}>展示状态</span>
                    <select className="field" value={formStatus} onChange={(e) => setFormStatus(e.target.value as "active" | "hidden")}>
                      <option value="active">正常展示</option>
                      <option value="hidden">隐藏</option>
                    </select>
                  </label>
                )}
              </div>
              <label>
                <span className="muted" style={{ fontSize: 12 }}>考勤点名情况</span>
                <input className="field" value={form.attendance} onChange={(e) => setForm({ ...form, attendance: e.target.value })} />
              </label>
              <label>
                <span className="muted" style={{ fontSize: 12 }}>考试 / 考核方式</span>
                <input className="field" value={form.examMode} onChange={(e) => setForm({ ...form, examMode: e.target.value })} />
              </label>
              <label>
                <span className="muted" style={{ fontSize: 12 }}>平时分情况</span>
                <input className="field" value={form.grading} onChange={(e) => setForm({ ...form, grading: e.target.value })} />
              </label>
              <label>
                <span className="muted" style={{ fontSize: 12 }}>评价数量与来源统计</span>
                <input className="field" value={form.statsSummary} onChange={(e) => setForm({ ...form, statsSummary: e.target.value })} />
              </label>
              <label>
                <span className="muted" style={{ fontSize: 12 }}>好评 / 差评原因</span>
                <textarea className="field" rows={4} value={form.reasons} onChange={(e) => setForm({ ...form, reasons: e.target.value })} />
              </label>
              <div style={{ display: "flex", justifyContent: "flex-end", gap: 10, marginTop: 6 }}>
                <Dialog.Close asChild>
                  <button type="button" className="btn">取消</button>
                </Dialog.Close>
                <button type="submit" className="btn primary" disabled={pending}>
                  {pending ? "保存中…" : "加密保存"}
                </button>
              </div>
            </form>
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    </div>
  );
}

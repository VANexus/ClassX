"use server";

import { updateTag } from "next/cache";
import { z } from "zod";
import { goServerFetch } from "@/lib/server/go-client";
import type {
  AdminReputationEntry,
  GlobalSettings,
  ImportPreview,
  InviteCode,
  ReputationAlias,
} from "@/lib/types";

const settingsSchema = z.object({
  selectionTerm: z.string().trim().min(1),
  roundNumber: z.number().int().min(2).max(5),
  autoNext: z.boolean(),
  fireMode: z.enum(["auto", "manual"]),
  fireAt: z.number().int().min(0),
  leadMs: z.number().int().min(-500).max(500),
  waveIntervalMs: z.number().int().min(10).max(5000),
  maxWaves: z.number().int().min(1).max(50),
  maxConcurrentGroups: z.number().int().min(1).max(8),
});

const repPayloadSchema = z.object({
  board: z.string().trim().default(""),
  courseName: z.string().trim().min(1, "课程名不能为空"),
  teacherName: z.string().trim().default(""),
  score: z.number().min(0).max(5).nullable(),
  statsSummary: z.string().trim().default(""),
  campus: z.string().trim().default(""),
  reasons: z.string().trim().default(""),
  attendance: z.string().trim().default(""),
  examMode: z.string().trim().default(""),
  grading: z.string().trim().default(""),
  notes: z.string().trim().optional().default(""),
});

const aliasSchema = z.object({
  kind: z.enum(["course", "teacher"]),
  from: z.string().trim().min(1, "原名称不能为空"),
  to: z.string().trim().min(1, "目标名称不能为空"),
  note: z.string().trim().optional().default(""),
});

export async function updateGlobalSettingsAction(
  input: z.infer<typeof settingsSchema>,
): Promise<{ ok?: boolean; settings?: GlobalSettings; error?: string }> {
  const parsed = settingsSchema.safeParse(input);
  if (!parsed.success) return { error: parsed.error.issues[0]?.message ?? "设置无效" };
  try {
    const settings = await goServerFetch<GlobalSettings>("/api/admin/settings", {
      method: "PUT",
      body: JSON.stringify(parsed.data),
    });
    updateTag("admin-settings");
    updateTag("session");
    return { ok: true, settings };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "保存设置失败" };
  }
}

export async function syncCoursesAction(): Promise<{ ok?: boolean; count?: number; error?: string }> {
  try {
    const res = await goServerFetch<{ count: number }>("/api/courses/sync", { method: "POST" });
    updateTag("courses");
    updateTag("admin-settings");
    return { ok: true, count: res.count };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "同步课程失败" };
  }
}

export async function importSampleCoursesAction(): Promise<{ ok?: boolean; count?: number; error?: string }> {
  try {
    const res = await goServerFetch<{ count: number }>("/api/courses/import-sample", { method: "POST" });
    updateTag("courses");
    updateTag("admin-settings");
    return { ok: true, count: res.count };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "导入样本课程失败" };
  }
}

export async function createInviteAction(input: {
  maxUses: number;
  note: string;
}): Promise<{ ok?: boolean; invite?: InviteCode; error?: string }> {
  try {
    const res = await goServerFetch<{ invite: InviteCode }>("/api/admin/invites", {
      method: "POST",
      body: JSON.stringify(input),
    });
    updateTag("admin-invites");
    return { ok: true, invite: res.invite };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "创建邀请码失败" };
  }
}

export async function deleteInviteAction(code: string): Promise<{ ok?: boolean; error?: string }> {
  try {
    await goServerFetch(`/api/admin/invites/${encodeURIComponent(code)}`, { method: "DELETE" });
    updateTag("admin-invites");
    return { ok: true };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "删除邀请码失败" };
  }
}

export async function userAction(
  userId: string,
  action: "kick" | "unban",
): Promise<{ ok?: boolean; error?: string }> {
  try {
    await goServerFetch(`/api/admin/users/${encodeURIComponent(userId)}/${action}`, {
      method: "POST",
    });
    updateTag("admin-users");
    return { ok: true };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "用户操作失败" };
  }
}

export async function createReputationAction(
  payload: z.input<typeof repPayloadSchema>,
): Promise<{ ok?: boolean; item?: AdminReputationEntry; error?: string }> {
  const parsed = repPayloadSchema.safeParse(payload);
  if (!parsed.success) return { error: parsed.error.issues[0]?.message ?? "参数无效" };
  try {
    const res = await goServerFetch<{ item: AdminReputationEntry }>("/api/admin/reputation", {
      method: "POST",
      body: JSON.stringify(parsed.data),
    });
    updateTag("reputation");
    updateTag("courses");
    return { ok: true, item: res.item };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "新增口碑失败" };
  }
}

export async function updateReputationAction(
  entryId: string,
  status: "active" | "hidden" | "deleted",
  payload: z.input<typeof repPayloadSchema>,
): Promise<{ ok?: boolean; item?: AdminReputationEntry; error?: string }> {
  const parsed = repPayloadSchema.safeParse(payload);
  if (!parsed.success) return { error: parsed.error.issues[0]?.message ?? "参数无效" };
  try {
    const res = await goServerFetch<{ item: AdminReputationEntry }>(
      `/api/admin/reputation/${encodeURIComponent(entryId)}`,
      {
        method: "PUT",
        body: JSON.stringify({ status, payload: parsed.data }),
      },
    );
    updateTag("reputation");
    updateTag(`reputation-${entryId}`);
    updateTag("courses");
    return { ok: true, item: res.item };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "更新口碑失败" };
  }
}

export async function deleteReputationAction(entryId: string): Promise<{ ok?: boolean; error?: string }> {
  try {
    await goServerFetch(`/api/admin/reputation/${encodeURIComponent(entryId)}`, {
      method: "DELETE",
    });
    updateTag("reputation");
    updateTag(`reputation-${entryId}`);
    updateTag("courses");
    return { ok: true };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "删除口碑失败" };
  }
}

export async function previewReputationImportAction(
  formData: FormData,
): Promise<{ ok?: boolean; preview?: ImportPreview; error?: string }> {
  const file = formData.get("file");
  if (!(file instanceof File) || file.size === 0) {
    return { error: "请选择有效的 .xlsx 文件" };
  }
  try {
    const fd = new FormData();
    fd.append("file", file);
    const res = await goServerFetch<{ preview: ImportPreview }>(
      "/api/admin/reputation/import/preview",
      { method: "POST", body: fd },
    );
    return { ok: true, preview: res.preview };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "解析预览失败" };
  }
}

export async function applyReputationImportAction(
  previewToken: string,
  overwriteManual: boolean,
): Promise<{
  ok?: boolean;
  result?: { added: number; updated: number; skipped: number; unchanged: number };
  error?: string;
}> {
  try {
    const res = await goServerFetch<{
      result: { added: number; updated: number; skipped: number; unchanged: number };
    }>("/api/admin/reputation/import/apply", {
      method: "POST",
      body: JSON.stringify({ previewToken, overwriteManual }),
    });
    updateTag("reputation");
    updateTag("courses");
    return { ok: true, result: res.result };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "应用导入失败" };
  }
}

export async function restoreReputationBackupAction(
  formData: FormData,
): Promise<{ ok?: boolean; added?: number; error?: string }> {
  const file = formData.get("file");
  if (!(file instanceof File) || file.size === 0) {
    return { error: "请选择 .soclrep.enc 密文备份文件" };
  }
  try {
    const fd = new FormData();
    fd.append("file", file);
    const res = await goServerFetch<{ result: { added: number } }>(
      "/api/admin/reputation/restore",
      { method: "POST", body: fd },
    );
    updateTag("reputation");
    updateTag("courses");
    return { ok: true, added: res.result?.added ?? 0 };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "恢复密文备份失败" };
  }
}

export async function upsertAliasAction(
  input: z.infer<typeof aliasSchema>,
): Promise<{ ok?: boolean; aliases?: ReputationAlias[]; error?: string }> {
  const parsed = aliasSchema.safeParse(input);
  if (!parsed.success) return { error: parsed.error.issues[0]?.message ?? "别名参数无效" };
  try {
    const res = await goServerFetch<{ aliases: ReputationAlias[] }>("/api/admin/reputation/aliases", {
      method: "POST",
      body: JSON.stringify(parsed.data),
    });
    updateTag("reputation");
    updateTag("courses");
    return { ok: true, aliases: res.aliases ?? [] };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "保存别名失败" };
  }
}

export async function deleteAliasAction(
  aliasId: string,
): Promise<{ ok?: boolean; aliases?: ReputationAlias[]; error?: string }> {
  try {
    const res = await goServerFetch<{ aliases: ReputationAlias[] }>(
      `/api/admin/reputation/aliases/${encodeURIComponent(aliasId)}`,
      { method: "DELETE" },
    );
    updateTag("reputation");
    updateTag("courses");
    return { ok: true, aliases: res.aliases ?? [] };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "删除别名失败" };
  }
}

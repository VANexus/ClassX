"use server";

import { updateTag } from "next/cache";
import { z } from "zod";
import { goServerFetch } from "@/lib/server/go-client";
import type {
  AdminJobSummary,
  AdminReputationEntry,
  AdminUserDetail,
  Attempt,
  GlobalSettings,
  ImportPreview,
  InviteCode,
  JobEvent,
  ReputationAlias,
} from "@/lib/types";

const settingsSchema = z.object({
  selectionTerm: z.string().trim().min(1).optional(),
  roundNumber: z.number().int().min(2).max(5).optional(),
  autoNext: z.boolean().optional(),
  fireMode: z.enum(["auto", "manual"]).optional(),
  fireAt: z.number().int().min(0).optional(),
  leadMs: z.number().int().min(-500).max(500).optional(),
  waveIntervalMs: z.number().int().min(10).max(5000).optional(),
  maxWaves: z.number().int().min(1).max(50).optional(),
  maxConcurrentGroups: z.number().int().min(1).max(8).optional(),
  inviteRequired: z.boolean().optional(),
  resetInviteToEnv: z.boolean().optional(),
  maxArmedJobsPerUser: z.number().int().min(1).max(50).optional(),
  curriculumCooldownMin: z.number().int().min(1).max(120).optional(),
  dispatchPaused: z.boolean().optional(),
  maintenanceMode: z.boolean().optional(),
  announcementText: z.string().max(500).optional(),
  announcementLevel: z.enum(["info", "warning", "critical"]).optional(),
  announcementExpiresAt: z.number().int().min(0).optional(),
  reason: z.string().max(200).optional(),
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
    updateTag("admin-overview");
    updateTag("admin-audit");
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
  code?: string;
  count?: number;
  maxUses: number;
  expiresInHours?: number;
  note: string;
}): Promise<{ ok?: boolean; invite?: InviteCode; invites?: InviteCode[]; error?: string }> {
  try {
    const res = await goServerFetch<{ invite: InviteCode; invites?: InviteCode[] }>("/api/admin/invites", {
      method: "POST",
      body: JSON.stringify(input),
    });
    updateTag("admin-invites");
    updateTag("admin-overview");
    updateTag("admin-audit");
    return { ok: true, invite: res.invite, invites: res.invites ?? [res.invite] };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "创建邀请码失败" };
  }
}

export async function deleteInviteAction(code: string): Promise<{ ok?: boolean; error?: string }> {
  try {
    await goServerFetch(`/api/admin/invites/${encodeURIComponent(code)}`, { method: "DELETE" });
    updateTag("admin-invites");
    updateTag("admin-overview");
    updateTag("admin-audit");
    return { ok: true };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "删除邀请码失败" };
  }
}

export async function userAction(
  userId: string,
  action: "kick" | "unban",
  reason?: string,
): Promise<{ ok?: boolean; error?: string }> {
  try {
    await goServerFetch(`/api/admin/users/${encodeURIComponent(userId)}/${action}`, {
      method: "POST",
      body: JSON.stringify({ reason: reason ?? "" }),
    });
    updateTag("admin-users");
    updateTag("admin-overview");
    updateTag("admin-jobs");
    updateTag("admin-audit");
    return { ok: true };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "用户操作失败" };
  }
}

export async function setUserRoleAction(
  userId: string,
  role: "admin" | "user",
  reason: string,
): Promise<{ ok?: boolean; role?: string; error?: string }> {
  try {
    const res = await goServerFetch<{ ok: boolean; role: string }>(
      `/api/admin/users/${encodeURIComponent(userId)}/role`,
      { method: "POST", body: JSON.stringify({ role, reason }) },
    );
    updateTag("admin-users");
    updateTag("admin-overview");
    updateTag("admin-audit");
    return { ok: true, role: res.role };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "变更角色失败" };
  }
}

export async function getUserDetailAction(
  userId: string,
): Promise<{ ok?: boolean; detail?: AdminUserDetail; error?: string }> {
  try {
    const detail = await goServerFetch<AdminUserDetail>(
      `/api/admin/users/${encodeURIComponent(userId)}/detail`,
    );
    return { ok: true, detail };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "读取用户详情失败" };
  }
}

export async function cancelUserJobsAction(
  userId: string,
  reason: string,
): Promise<{ ok?: boolean; cancelled?: number; error?: string }> {
  try {
    const res = await goServerFetch<{ cancelled: number }>(
      `/api/admin/users/${encodeURIComponent(userId)}/cancel-jobs`,
      { method: "POST", body: JSON.stringify({ reason }) },
    );
    updateTag("admin-users");
    updateTag("admin-jobs");
    updateTag("admin-overview");
    updateTag("admin-audit");
    return { ok: true, cancelled: res.cancelled };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "强停用户任务失败" };
  }
}

export async function clearUserCooldownAction(
  userId: string,
): Promise<{ ok?: boolean; error?: string }> {
  try {
    await goServerFetch(`/api/admin/users/${encodeURIComponent(userId)}/clear-cooldown`, {
      method: "POST",
    });
    updateTag("admin-audit");
    return { ok: true };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "解除冷却失败" };
  }
}

export async function getAdminJobDetailAction(
  jobId: string,
): Promise<{
  ok?: boolean;
  job?: AdminJobSummary;
  attempts?: Attempt[];
  events?: JobEvent[];
  error?: string;
}> {
  try {
    const res = await goServerFetch<{
      job: AdminJobSummary;
      attempts: Attempt[];
      events: JobEvent[];
    }>(`/api/admin/jobs/${encodeURIComponent(jobId)}`);
    return { ok: true, job: res.job, attempts: res.attempts ?? [], events: res.events ?? [] };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "读取任务详情失败" };
  }
}

export async function forceCancelJobAction(
  jobId: string,
  reason: string,
): Promise<{ ok?: boolean; error?: string }> {
  try {
    await goServerFetch(`/api/admin/jobs/${encodeURIComponent(jobId)}/force-cancel`, {
      method: "POST",
      body: JSON.stringify({ reason }),
    });
    updateTag("admin-jobs");
    updateTag("admin-overview");
    updateTag("admin-audit");
    updateTag("jobs");
    return { ok: true };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "强停任务失败" };
  }
}

export async function disarmAllJobsAction(
  reason: string,
): Promise<{ ok?: boolean; disarmed?: number; cancelledPreflight?: number; error?: string }> {
  try {
    const res = await goServerFetch<{ disarmed: number; cancelledPreflight: number }>(
      "/api/admin/jobs/disarm-all",
      { method: "POST", body: JSON.stringify({ reason }) },
    );
    updateTag("admin-jobs");
    updateTag("admin-overview");
    updateTag("admin-audit");
    updateTag("jobs");
    return { ok: true, disarmed: res.disarmed, cancelledPreflight: res.cancelledPreflight };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "批量撤防失败" };
  }
}

export async function invalidateCurriculumTemplateAction(
  templateId: string,
  reason: string,
): Promise<{ ok?: boolean; unboundUsers?: number; error?: string }> {
  try {
    const res = await goServerFetch<{ unboundUsers: number }>(
      `/api/admin/curriculum/templates/${encodeURIComponent(templateId)}?reason=${encodeURIComponent(reason)}`,
      { method: "DELETE" },
    );
    updateTag("admin-curriculum");
    updateTag("admin-overview");
    updateTag("admin-audit");
    return { ok: true, unboundUsers: res.unboundUsers };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "失效模板失败" };
  }
}

export async function batchMutateReputationAction(input: {
  ids: string[];
  action: "hide" | "restore" | "soft_delete" | "set_tier";
  tier?: "red" | "neutral" | "black";
  reason: string;
}): Promise<{ ok?: boolean; updated?: number; error?: string }> {
  try {
    const res = await goServerFetch<{ updated: number }>("/api/admin/reputation/batch", {
      method: "POST",
      body: JSON.stringify(input),
    });
    updateTag("reputation");
    updateTag("courses");
    updateTag("admin-overview");
    updateTag("admin-audit");
    return { ok: true, updated: res.updated };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "批量操作失败" };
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

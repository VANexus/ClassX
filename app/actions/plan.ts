"use server";

import { updateTag } from "next/cache";
import { z } from "zod";
import { GoAPIError, goServerFetch } from "@/lib/server/go-client";
import { getSessionUserOptional } from "@/lib/server/data";
import type { AcademicPrefs, CurriculumDiagnostic, RecommendedPlan } from "@/lib/types";

const prefsSchema = z.object({
  currentSemester: z.number().int().min(0).max(8),
  campus: z.string().trim().max(32),
  targetCredits: z.number().min(1).max(20),
  noEarlyMorning: z.boolean(),
  avoidBlack: z.boolean(),
  preferCompact: z.boolean(),
  includeFullForWatch: z.boolean(),
  minorActive: z.boolean(),
  strategy: z.enum(["gap_first", "reputation_first", "compact_no_morning"]),
});

const recSchema = z.object({
  targetCredits: z.number().min(1).max(18).default(6),
  campus: z.string().trim().max(32).default(""),
  noEarlyMorning: z.boolean().default(true),
  avoidBlack: z.boolean().default(true),
  preferCompact: z.boolean().default(true),
  includeFullForWatch: z.boolean().default(false),
  lockedClassIds: z.array(z.string()).optional(),
  excludedClassIds: z.array(z.string()).optional(),
});

export async function syncPlanAction(): Promise<{
  ok?: boolean;
  diagnostic?: CurriculumDiagnostic;
  prefs?: AcademicPrefs;
  retryAfterSeconds?: number;
  error?: string;
}> {
  try {
    const user = await getSessionUserOptional();
    const res = await goServerFetch<{
      ok: boolean;
      diagnostic: CurriculumDiagnostic;
      prefs: AcademicPrefs;
    }>("/api/plan/sync", { method: "POST" });
    if (user?.id) updateTag(`plan-${user.id}`);
    updateTag("courses");
    return { ok: true, diagnostic: res.diagnostic, prefs: res.prefs };
  } catch (err) {
    if (err instanceof GoAPIError) {
      return { error: err.message, retryAfterSeconds: err.retryAfterSeconds };
    }
    return { error: err instanceof Error ? err.message : "同步培养方案失败" };
  }
}

export async function savePlanPrefsAction(
  input: z.infer<typeof prefsSchema>,
): Promise<{ ok?: boolean; prefs?: AcademicPrefs; error?: string }> {
  const parsed = prefsSchema.safeParse(input);
  if (!parsed.success) {
    return { error: parsed.error.issues[0]?.message ?? "偏好参数无效" };
  }
  try {
    const user = await getSessionUserOptional();
    const res = await goServerFetch<{ ok: boolean; prefs: AcademicPrefs }>("/api/plan/prefs", {
      method: "PUT",
      body: JSON.stringify(parsed.data),
    });
    if (user?.id) updateTag(`plan-${user.id}`);
    updateTag("courses");
    return { ok: true, prefs: res.prefs };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "保存偏好失败" };
  }
}

export async function generateRecommendationsAction(
  input: z.infer<typeof recSchema>,
): Promise<{
  ok?: boolean;
  plans?: RecommendedPlan[];
  hasPlan?: boolean;
  usedCampus?: string;
  error?: string;
}> {
  const parsed = recSchema.safeParse(input);
  if (!parsed.success) {
    return { error: parsed.error.issues[0]?.message ?? "推荐条件无效" };
  }
  try {
    const res = await goServerFetch<{
      plans: RecommendedPlan[];
      hasPlan: boolean;
      usedCampus: string;
    }>("/api/recommendations", {
      method: "POST",
      body: JSON.stringify(parsed.data),
    });
    return {
      ok: true,
      plans: res.plans ?? [],
      hasPlan: Boolean(res.hasPlan),
      usedCampus: res.usedCampus ?? "",
    };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "生成推荐方案失败" };
  }
}

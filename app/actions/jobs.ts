"use server";

import { updateTag } from "next/cache";
import { z } from "zod";
import { goServerFetch } from "@/lib/server/go-client";
import type { CalibrationResult, Job } from "@/lib/types";

const targetSchema = z.object({
  groupKey: z.string().min(1),
  priority: z.number().int().min(0),
  classId: z.string().min(1),
  endpoint: z.string().min(1),
  courseName: z.string().min(1),
  teacher: z.string().optional().default(""),
  scheduleRaw: z.string().optional().default(""),
});

const jobPayloadSchema = z.object({
  name: z.string().trim().min(1).max(120),
  mode: z.enum(["scheduled", "watch"]),
  watchPolicy: z.enum(["single_shot", "continuous"]).optional().default("single_shot"),
  fallbackOnConflict: z.boolean().optional().default(false),
  watchIntervalMs: z.number().int().min(500).max(60000).optional().default(1500),
  targets: z.array(targetSchema).min(1, "请至少加入一个教学班"),
});

export async function createJobAction(
  payload: z.infer<typeof jobPayloadSchema>,
  autoArm = false,
): Promise<{ ok?: boolean; job?: Job; error?: string }> {
  const parsed = jobPayloadSchema.safeParse(payload);
  if (!parsed.success) {
    return { error: parsed.error.issues[0]?.message ?? "志愿参数无效" };
  }
  try {
    const res = await goServerFetch<{ job: Job }>("/api/jobs", {
      method: "POST",
      body: JSON.stringify({ ...parsed.data, armNow: autoArm }),
    });
    updateTag("jobs");
    return { ok: true, job: res.job };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "保存任务失败" };
  }
}

export async function updateDraftJobAction(
  jobId: string,
  payload: z.infer<typeof jobPayloadSchema>,
  autoArm = false,
): Promise<{ ok?: boolean; job?: Job; error?: string }> {
  const parsed = jobPayloadSchema.safeParse(payload);
  if (!parsed.success) {
    return { error: parsed.error.issues[0]?.message ?? "志愿参数无效" };
  }
  try {
    const res = await goServerFetch<{ job: Job }>(`/api/jobs/${encodeURIComponent(jobId)}`, {
      method: "PUT",
      body: JSON.stringify(parsed.data),
    });
    if (autoArm) {
      await goServerFetch(`/api/jobs/${encodeURIComponent(jobId)}/arm`, {
        method: "POST",
      });
    }
    updateTag("jobs");
    return { ok: true, job: res.job };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "更新草稿失败" };
  }
}

export async function jobTransitionAction(
  jobId: string,
  action: "arm" | "disarm" | "cancel" | "fire" | "archive",
): Promise<{ ok?: boolean; error?: string }> {
  try {
    if (action === "archive") {
      await goServerFetch(`/api/jobs/${encodeURIComponent(jobId)}`, { method: "DELETE" });
    } else {
      await goServerFetch(`/api/jobs/${encodeURIComponent(jobId)}/${action}`, {
        method: "POST",
      });
    }
    updateTag("jobs");
    return { ok: true };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "任务操作失败" };
  }
}

export async function calibrateClockAction(): Promise<{
  ok?: boolean;
  result?: CalibrationResult;
  error?: string;
}> {
  try {
    const result = await goServerFetch<CalibrationResult>("/api/engine/calibrate", {
      method: "POST",
      body: JSON.stringify({ samples: 22 }),
    });
    return { ok: true, result };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "教务校时失败" };
  }
}

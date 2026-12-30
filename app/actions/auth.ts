"use server";

import { updateTag } from "next/cache";
import { redirect } from "next/navigation";
import { z } from "zod";
import { GoAPIError, goServerFetch } from "@/lib/server/go-client";

export type ActionState = {
  ok?: boolean;
  error?: string;
  message?: string;
  attemptId?: number;
};

const loginSchema = z.object({
  studentNo: z.string().trim().min(1, "请输入学号"),
  password: z.string().min(1, "请输入教务密码"),
  captcha: z.string().trim().optional().default(""),
  inviteCode: z.string().trim().optional().default(""),
  autoCaptcha: z.boolean().optional().default(false),
});

const sessionSchema = z.object({
  studentNo: z.string().trim().min(1, "请输入学号"),
  jsessionid: z.string().trim().min(1, "请粘贴 JSESSIONID"),
  inviteCode: z.string().trim().optional().default(""),
});

export async function loginWithPasswordAction(
  _prev: ActionState,
  formData: FormData,
): Promise<ActionState> {
  const parsed = loginSchema.safeParse({
    studentNo: formData.get("studentNo") ?? "",
    password: formData.get("password") ?? "",
    captcha: formData.get("captcha") ?? "",
    inviteCode: formData.get("inviteCode") ?? "",
    autoCaptcha: formData.get("autoCaptcha") === "true" || formData.get("autoCaptcha") === "on",
  });
  if (!parsed.success) {
    return { error: parsed.error.issues[0]?.message ?? "参数无效" };
  }
  try {
    await goServerFetch("/api/auth/jwxt-login", {
      method: "POST",
      body: JSON.stringify(parsed.data),
      forwardCookies: true,
    });
    updateTag("session");
    updateTag("jobs");
    updateTag("timetable");
  } catch (err) {
    return { error: err instanceof Error ? err.message : "登录失败，请重试", attemptId: Date.now() };
  }
  redirect("/");
}

export async function loginWithSessionAction(
  _prev: ActionState,
  formData: FormData,
): Promise<ActionState> {
  const parsed = sessionSchema.safeParse({
    studentNo: formData.get("studentNo") ?? "",
    jsessionid: formData.get("jsessionid") ?? "",
    inviteCode: formData.get("inviteCode") ?? "",
  });
  if (!parsed.success) {
    return { error: parsed.error.issues[0]?.message ?? "参数无效" };
  }
  try {
    await goServerFetch("/api/auth/jwxt-session", {
      method: "POST",
      body: JSON.stringify(parsed.data),
      forwardCookies: true,
    });
    updateTag("session");
    updateTag("jobs");
    updateTag("timetable");
  } catch (err) {
    return { error: err instanceof Error ? err.message : "会话验证失败", attemptId: Date.now() };
  }
  redirect("/");
}

export async function logoutAction(): Promise<void> {
  try {
    await goServerFetch("/api/auth/logout", {
      method: "POST",
      forwardCookies: true,
    });
  } catch {
    // Ignore already-expired session.
  }
  updateTag("session");
  redirect("/login");
}

export async function checkJwxtAction(): Promise<ActionState> {
  try {
    const res = await goServerFetch<{ status?: string; message?: string }>("/api/jwxt/check", {
      method: "POST",
    });
    updateTag("session");
    return { ok: true, message: res.message ?? `教务连接状态：${res.status ?? "active"}` };
  } catch (err) {
    if (err instanceof GoAPIError && err.status === 401) redirect("/login");
    return { error: err instanceof Error ? err.message : "检测失败" };
  }
}

export async function bindJwxtPasswordAction(input: {
  studentNo: string;
  password: string;
  captcha?: string;
  autoCaptcha?: boolean;
}): Promise<ActionState> {
  const parsed = loginSchema.safeParse({
    ...input,
    inviteCode: "",
  });
  if (!parsed.success) return { error: parsed.error.issues[0]?.message ?? "参数无效" };
  try {
    await goServerFetch("/api/jwxt/login", {
      method: "POST",
      body: JSON.stringify(parsed.data),
    });
    updateTag("session");
    updateTag("timetable");
    return { ok: true, message: "教务账号已重新连接。" };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "重连失败" };
  }
}

export async function bindJwxtSessionAction(input: {
  studentNo: string;
  jsessionid: string;
}): Promise<ActionState> {
  const parsed = sessionSchema.safeParse({ ...input, inviteCode: "" });
  if (!parsed.success) return { error: parsed.error.issues[0]?.message ?? "参数无效" };
  try {
    await goServerFetch("/api/jwxt/session", {
      method: "POST",
      body: JSON.stringify(parsed.data),
    });
    updateTag("session");
    updateTag("timetable");
    return { ok: true, message: "教务会话已更新。" };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "会话导入失败" };
  }
}

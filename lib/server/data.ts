import "server-only";
import { cacheLife, cacheTag } from "next/cache";
import { GoAPIError, goServerFetch } from "./go-client";
import type {
  AcademicPrefs,
  AdminAuditLog,
  AdminCurriculumOverview,
  AdminJobSummary,
  AdminOverview,
  AdminReputationEntry,
  AdminUser,
  Course,
  CurriculumDiagnostic,
  GlobalSettings,
  InviteCode,
  Job,
  JwxtStatus,
  PersonalCourse,
  ReadyStatus,
  ReputationAlias,
  ReputationAuditLog,
  ReputationDetail,
  ReputationGapReport,
  ReputationStats,
  User,
} from "@/lib/types";

export type SessionBundle = {
  user: User;
  jwxtStatus: JwxtStatus | null;
  engineOk: boolean;
  settings: GlobalSettings | null;
};

export async function getSessionUserOptional(): Promise<User | null> {
  try {
    const data = await goServerFetch<{ user: User }>("/api/auth/me");
    return data.user ?? null;
  } catch (err) {
    if (err instanceof GoAPIError && err.status === 401) return null;
    return null;
  }
}

export async function getSessionBundle(): Promise<SessionBundle | null> {
  "use cache: private";
  cacheTag("session");
  cacheLife({ stale: 20, revalidate: 20, expire: 60 });

  const user = await getSessionUserOptional();
  if (!user) return null;

  const [jwxtStatus, eng, settings] = await Promise.all([
    goServerFetch<JwxtStatus>("/api/jwxt/status").catch(() => null),
    goServerFetch<{ ok: boolean }>("/api/engine/health").catch(() => ({ ok: false })),
    goServerFetch<GlobalSettings>("/api/settings/public").catch(() => null),
  ]);

  return {
    user,
    jwxtStatus,
    engineOk: Boolean(eng?.ok),
    settings,
  };
}

export async function getJobsList(includeArchived = true): Promise<Job[]> {
  "use cache: private";
  cacheTag("jobs");
  cacheLife({ stale: 10, revalidate: 10, expire: 30 });

  const data = await goServerFetch<{ jobs: Job[] }>(
    `/api/jobs?includeArchived=${includeArchived ? "true" : "false"}`,
  );
  return data.jobs ?? [];
}

export async function getCoursesWithSignals(): Promise<{
  courses: Course[];
  syncedAt: number;
  hasPlan: boolean;
  reputationDegraded: boolean;
}> {
  "use cache: private";
  cacheTag("courses", "reputation");
  cacheLife({ stale: 60, revalidate: 60, expire: 300 });

  const data = await goServerFetch<{
    courses: Course[];
    syncedAt: number;
    hasPlan?: boolean;
    reputationDegraded?: boolean;
  }>("/api/courses");

  return {
    courses: data.courses ?? [],
    syncedAt: data.syncedAt ?? 0,
    hasPlan: Boolean(data.hasPlan),
    reputationDegraded: Boolean(data.reputationDegraded),
  };
}

export async function getPersonalTimetableServer(): Promise<{
  courses: PersonalCourse[];
  status: string;
  error?: string;
}> {
  "use cache: private";
  cacheTag("timetable");
  cacheLife({ stale: 30, revalidate: 30, expire: 120 });

  try {
    const data = await goServerFetch<{ courses: PersonalCourse[]; status?: string }>("/api/timetable");
    return { courses: data.courses ?? [], status: data.status ?? "ok" };
  } catch (err) {
    return {
      courses: [],
      status: "error",
      error: err instanceof Error ? err.message : "课表同步失败",
    };
  }
}

export async function getCurriculumPlan(userId: string): Promise<{
  diagnostic: CurriculumDiagnostic | null;
  prefs: AcademicPrefs | null;
  error?: string;
}> {
  "use cache: private";
  cacheTag(`plan-${userId}`);
  cacheLife({ stale: 60, revalidate: 60, expire: 300 });

  try {
    const data = await goServerFetch<{
      diagnostic: CurriculumDiagnostic;
      prefs: AcademicPrefs;
    }>("/api/plan");
    return { diagnostic: data.diagnostic ?? null, prefs: data.prefs ?? null };
  } catch (err) {
    return {
      diagnostic: null,
      prefs: null,
      error: err instanceof Error ? err.message : "暂时无法加载培养方案",
    };
  }
}

export async function getReputationDetail(entryId: string): Promise<{
  detail: ReputationDetail | null;
  degraded: boolean;
  error?: string;
}> {
  "use cache: private";
  cacheTag("reputation", `reputation-${entryId}`);
  cacheLife({ stale: 120, revalidate: 120, expire: 600 });

  try {
    const data = await goServerFetch<{ detail: ReputationDetail; degraded?: boolean }>(
      `/api/reputation/${encodeURIComponent(entryId)}`,
    );
    return { detail: data.detail ?? null, degraded: Boolean(data.degraded) };
  } catch (err) {
    return {
      detail: null,
      degraded: false,
      error: err instanceof Error ? err.message : "未找到该口碑记录",
    };
  }
}

export async function getAdminScheduleData(): Promise<{
  settings: GlobalSettings;
  ready: ReadyStatus;
}> {
  "use cache: private";
  cacheTag("admin-settings");
  cacheLife({ stale: 15, revalidate: 15, expire: 60 });

  const [settings, ready] = await Promise.all([
    goServerFetch<GlobalSettings>("/api/settings/public"),
    goServerFetch<ReadyStatus>("/api/readyz").catch(() => ({
      ok: false,
      postgres: "down",
      redis: "down",
      engine: "down",
      mongo: "down",
    })),
  ]);
  return { settings, ready };
}

export async function getAdminInvites(): Promise<InviteCode[]> {
  "use cache: private";
  cacheTag("admin-invites");
  cacheLife({ stale: 15, revalidate: 15, expire: 60 });

  const data = await goServerFetch<{ invites: InviteCode[] }>("/api/admin/invites");
  return data.invites ?? [];
}

export async function getAdminUsers(): Promise<AdminUser[]> {
  "use cache: private";
  cacheTag("admin-users");
  cacheLife({ stale: 15, revalidate: 15, expire: 60 });

  const data = await goServerFetch<{ users: AdminUser[] }>("/api/admin/users");
  return data.users ?? [];
}

export async function getAdminReputationPage(params: {
  q?: string;
  tier?: string;
  status?: string;
  campus?: string;
  board?: string;
  manualOnly?: boolean;
  page?: number;
  pageSize?: number;
}): Promise<{
  items: AdminReputationEntry[];
  total: number;
  page: number;
  pageSize: number;
  boards: string[];
  campuses: string[];
  stats: ReputationStats;
  degraded: boolean;
}> {
  "use cache: private";
  cacheTag("reputation");
  cacheLife({ stale: 30, revalidate: 30, expire: 120 });

  const sp = new URLSearchParams();
  if (params.q) sp.set("q", params.q);
  if (params.tier && params.tier !== "all") sp.set("tier", params.tier);
  if (params.status && params.status !== "all") sp.set("status", params.status);
  if (params.campus && params.campus !== "all") sp.set("campus", params.campus);
  if (params.board && params.board !== "all") sp.set("board", params.board);
  if (params.manualOnly) sp.set("manualOnly", "true");
  sp.set("page", String(params.page ?? 1));
  sp.set("pageSize", String(params.pageSize ?? 25));

  return goServerFetch(`/api/admin/reputation?${sp.toString()}`);
}

export async function getAdminAliases(): Promise<ReputationAlias[]> {
  "use cache: private";
  cacheTag("reputation");
  cacheLife({ stale: 30, revalidate: 30, expire: 120 });

  const data = await goServerFetch<{ aliases: ReputationAlias[] }>("/api/admin/reputation/aliases");
  return data.aliases ?? [];
}

export async function getAdminReputationAudit(limit = 60): Promise<ReputationAuditLog[]> {
  "use cache: private";
  cacheTag("reputation");
  cacheLife({ stale: 15, revalidate: 15, expire: 60 });

  const data = await goServerFetch<{ logs: ReputationAuditLog[] }>(
    `/api/admin/reputation/audit?limit=${limit}`,
  );
  return data.logs ?? [];
}

export async function getAdminOverview(): Promise<AdminOverview> {
  "use cache: private";
  cacheTag("admin-overview", "admin-settings", "admin-users", "admin-jobs", "admin-audit");
  cacheLife({ stale: 10, revalidate: 10, expire: 30 });

  return goServerFetch<AdminOverview>("/api/admin/overview");
}

export async function getAdminJobs(params: {
  status?: string;
  mode?: string;
  q?: string;
  includeArchived?: boolean;
  limit?: number;
  offset?: number;
}): Promise<{ jobs: AdminJobSummary[]; total: number }> {
  "use cache: private";
  cacheTag("admin-jobs");
  cacheLife({ stale: 10, revalidate: 10, expire: 30 });

  const sp = new URLSearchParams();
  if (params.status) sp.set("status", params.status);
  if (params.mode) sp.set("mode", params.mode);
  if (params.q) sp.set("q", params.q);
  if (params.includeArchived) sp.set("includeArchived", "true");
  sp.set("limit", String(params.limit ?? 50));
  sp.set("offset", String(params.offset ?? 0));
  return goServerFetch<{ jobs: AdminJobSummary[]; total: number }>(`/api/admin/jobs?${sp.toString()}`);
}

export async function getAdminCurriculum(): Promise<AdminCurriculumOverview> {
  "use cache: private";
  cacheTag("admin-curriculum");
  cacheLife({ stale: 15, revalidate: 15, expire: 60 });

  return goServerFetch<AdminCurriculumOverview>("/api/admin/curriculum");
}

export async function getAdminReputationGaps(): Promise<ReputationGapReport> {
  "use cache: private";
  cacheTag("reputation", "courses");
  cacheLife({ stale: 30, revalidate: 30, expire: 120 });

  return goServerFetch<ReputationGapReport>("/api/admin/reputation/gaps");
}

export async function getAdminAudit(params: {
  module?: string;
  actor?: string;
  q?: string;
  limit?: number;
  offset?: number;
}): Promise<{ logs: AdminAuditLog[]; total: number }> {
  "use cache: private";
  cacheTag("admin-audit");
  cacheLife({ stale: 10, revalidate: 10, expire: 30 });

  const sp = new URLSearchParams();
  if (params.module) sp.set("module", params.module);
  if (params.actor) sp.set("actor", params.actor);
  if (params.q) sp.set("q", params.q);
  sp.set("limit", String(params.limit ?? 50));
  sp.set("offset", String(params.offset ?? 0));
  return goServerFetch<{ logs: AdminAuditLog[]; total: number }>(`/api/admin/audit?${sp.toString()}`);
}

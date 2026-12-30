export type User = {
  id: string;
  username: string;
  displayName?: string;
  role: string;
  disabled?: boolean;
  createdAt: number;
};

export type JwxtStatus = {
  userId?: string;
  studentNo: string;
  status: "active" | "expired" | "disconnected" | "rebind_required";
  lastVerifiedAt: number;
  lastError: string;
};

export type ReputationBadge = {
  entryId: string;
  matchLevel: "exact" | "teacher_only" | "course_only" | "none";
  tier: "red" | "neutral" | "black" | "unrated";
  score?: number;
  lowSample?: boolean;
  sampleCount?: number;
  attendanceTag?: string;
  examTag?: string;
  gradingTag?: string;
  teacherBlackWarning?: boolean;
  matchNote?: string;
};

export type ReputationPayload = {
  board: string;
  courseName: string;
  teacherName: string;
  score: number | null;
  statsSummary: string;
  campus: string;
  reasons: string;
  attendance: string;
  examMode: string;
  grading: string;
  notes?: string;
  sourceTag?: string;
};

export type ReputationDetail = {
  entryId: string;
  tier: "red" | "neutral" | "black" | "unrated";
  lowSample: boolean;
  sampleCount: number;
  attendanceTag?: string;
  examTag?: string;
  gradingTag?: string;
  teacherBlackWarning?: boolean;
  otherTeacherCount?: number;
  updatedAt: number;
  payload: ReputationPayload;
};

export type AdminReputationEntry = {
  entryId: string;
  status: "active" | "hidden" | "deleted";
  manualEdited: boolean;
  tier: "red" | "neutral" | "black" | "unrated";
  lowSample: boolean;
  sampleCount: number;
  version: number;
  createdAt: number;
  updatedAt: number;
  updatedBy: string;
  payload: ReputationPayload;
};

export type ReputationStats = {
  total: number;
  active: number;
  hidden: number;
  red: number;
  neutral: number;
  black: number;
  unrated: number;
  manualCount: number;
};

export type ReputationAlias = {
  aliasId: string;
  kind: "course" | "teacher";
  from: string;
  to: string;
  note?: string;
  updatedAt: number;
  updatedBy: string;
};

export type ReputationAuditLog = {
  logId: string;
  entryId: string;
  action: string;
  actorId: string;
  actorName: string;
  summary: string;
  atMs: number;
};

export type ImportDiffItem = {
  kind: "added" | "changed" | "manual_conflict" | "unchanged";
  entryId?: string;
  courseName: string;
  teacherName: string;
  oldScore?: number;
  newScore?: number;
  changedFields?: string[];
};

export type ImportPreview = {
  previewToken: string;
  totalRows: number;
  addedCount: number;
  changedCount: number;
  conflictCount: number;
  unchangedCount: number;
  invalidRows?: string[];
  items: ImportDiffItem[];
  expiresAt: number;
};

export type CoursePlanTag = {
  kind:
    | "overdue"
    | "current_term"
    | "sub_module_required"
    | "module_gap"
    | "completed"
    | "already_enrolled"
    | "none";
  label: string;
  priority: number;
  module?: string;
};

export type Course = {
  classId: string;
  category: string;
  endpoint: string;
  courseCode: string;
  courseName: string;
  teacher: string;
  scheduleRaw: string;
  room: string;
  campus?: string;
  credits?: string;
  creditsNum?: number;
  module?: string;
  courseType?: string;
  capacity: number;
  seats: number;
  conflictText: string;
  observedAt: number;
  reputation?: ReputationBadge;
  planTag?: CoursePlanTag;
};

export type AcademicPrefs = {
  userId?: string;
  currentSemester: number;
  campus: string;
  targetCredits: number;
  noEarlyMorning: boolean;
  avoidBlack: boolean;
  preferCompact: boolean;
  includeFullForWatch: boolean;
  minorActive: boolean;
  strategy: "gap_first" | "reputation_first" | "compact_no_morning";
  updatedAt?: number;
};

export type ModuleGap = {
  key: string;
  label: string;
  required: number;
  earned: number;
  inProgress: number;
  gap: number;
};

export type SubModuleGap = {
  parentCategory: string;
  module: string;
  minCredits: number;
  earned: number;
  inProgress: number;
  gap: number;
  satisfied: boolean;
};

export type DiagnosedCourse = {
  category: string;
  nature: string;
  module: string;
  courseCode: string;
  courseName: string;
  credits: number;
  suggestedSemesters: number[];
  status: "completed" | "enrolled_now" | "overdue" | "current_term_due" | "upcoming";
  earnedCredits: number;
  minorApplicable: boolean;
  examMode: string;
};

export type SnapshotSummary = {
  snapshotId: string;
  selectionTerm: string;
  source: string;
  earnedTotal: number;
  deltaFromPrev?: number;
  fetchedAt: number;
  lastCheckedAt: number;
};

export type CurriculumDiagnostic = {
  hasPlan: boolean;
  planTitle: string;
  college: string;
  selectionTerm: string;
  inferredSemester: number;
  activeSemester: number;
  inferredCampus: string;
  activeCampus: string;
  totalRequired: number;
  totalEarned: number;
  totalInProgress: number;
  totalGap: number;
  moduleGaps: ModuleGap[];
  subModuleGaps: SubModuleGap[];
  courses: DiagnosedCourse[];
  snapshots: SnapshotSummary[];
  cache: {
    templateFetchedAt: number;
    templateExpiresAt: number;
    progressFetchedAt: number;
    progressCheckedAt: number;
    progressSource: string;
    degradedReason?: string;
  };
};

export type RecommendedBackup = {
  classId: string;
  endpoint: string;
  teacher: string;
  scheduleRaw: string;
  seats: number;
  score?: number;
  tier?: string;
};

export type RecommendedItem = {
  classId: string;
  endpoint: string;
  courseCode: string;
  courseName: string;
  teacher: string;
  scheduleRaw: string;
  room: string;
  campus: string;
  creditsNum: number;
  module: string;
  seats: number;
  capacity: number;
  reason: string;
  planTag: CoursePlanTag;
  reputation?: ReputationBadge;
  backups?: RecommendedBackup[];
};

export type RecommendedPlan = {
  strategy: "gap_first" | "reputation_first" | "compact_no_morning";
  title: string;
  description: string;
  totalCredits: number;
  avgScore: number;
  earlyCount: number;
  gapCovered: number;
  items: RecommendedItem[];
};

export type ConflictPair = {
  aId: string;
  aName: string;
  bId: string;
  bName: string;
  reason: string;
};

export type JobStatus =
  | "draft"
  | "armed"
  | "running_preflight"
  | "running_dispatched"
  | "reconciling"
  | "succeeded"
  | "partial"
  | "failed"
  | "cancelled"
  | "archived";

export type JobTarget = {
  id: string;
  jobId: string;
  groupKey: string;
  priority: number;
  classId: string;
  endpoint: string;
  courseName: string;
  teacher: string;
  scheduleRaw: string;
  status: "pending" | "submitted" | "skipped" | "failed";
  reconcileLevel?: "" | "exact_class_id" | "fallback_course_schedule" | "unconfirmed";
  lastError: string;
};

export type Job = {
  personalRound?: number;
  id: string;
  name: string;
  mode: "scheduled" | "watch";
  watchPolicy?: "single_shot" | "continuous";
  fallbackOnConflict?: boolean;
  fireAt: number;
  leadMs: number;
  waveIntervalMs: number;
  maxWaves: number;
  maxConcurrentGroups: number;
  watchIntervalMs: number;
  status: JobStatus;
  runId?: string;
  dispatchedAt?: number;
  lastEngineSeq?: number;
  archived?: boolean;
  lastError: string;
  createdAt: number;
  targets?: JobTarget[];
};

export type Attempt = {
  id?: number;
  jobId?: string;
  runId?: string;
  engineSeq?: number;
  targetId?: string;
  groupKey?: string;
  classId?: string;
  wave?: number;
  statusCode?: number;
  success?: boolean;
  outcome?: string;
  message?: string;
  latencyUs?: number;
  requestedAt?: number;
};

export type CalibrationResult = {
  server_offset_ms: number;
  rtt_p50_us: number;
  rtt_p99_us: number;
  jitter_us: number;
  samples: number;
};

export type TelemetryEvent = {
  id?: string;
  type: string;
  atUnixMs: number;
  payload?: Record<string, unknown>;
};

export type JobEvent = {
  id: number;
  jobId: string;
  runId: string;
  source: "scheduled" | "manual" | "watch" | "recovery";
  stage: string;
  detail: string;
  atMs: number;
  elapsedUs: number;
};

export type GlobalSettings = {
  selectionTerm?: string;
  roundNumber: number;
  autoNext: boolean;
  fireMode: "auto" | "manual";
  roundCheckedAt: number;
  roundSyncError?: string;
  fireAt: number;
  leadMs: number;
  waveIntervalMs: number;
  maxWaves: number;
  maxConcurrentGroups: number;
  catalogSyncedAt: number;
  inviteRequired?: boolean | null;
  effectiveInviteRequired?: boolean;
  maxArmedJobsPerUser?: number;
  curriculumCooldownMin?: number;
  dispatchPaused?: boolean;
  maintenanceMode?: boolean;
  announcementText?: string;
  announcementLevel?: "info" | "warning" | "critical";
  announcementExpiresAt?: number;
  version?: number;
};

export type InviteCode = {
  code: string;
  maxUses: number;
  usedCount: number;
  expiresAt: number;
  note: string;
  createdBy?: string;
  createdAt?: number;
};

export type AdminUser = User & {
  jwxtStatus: string;
  armedJobs: number;
  totalJobs?: number;
  succeededJobs?: number;
  lastVerifiedAt?: number;
  isBootstrapAdmin?: boolean;
};

export type AdminJobSummary = Job & {
  username: string;
  displayName?: string;
};

export type AdminAuditLog = {
  id: number;
  actorId: string;
  actorName: string;
  module: string;
  action: string;
  targetId: string;
  targetLabel: string;
  reason: string;
  summary: string;
  createdAt: number;
};

export type AdminOverviewStats = {
  totalUsers: number;
  activeUsers: number;
  disabledUsers: number;
  adminUsers: number;
  connectedJwxt: number;
  catalogCourses: number;
  totalInvites: number;
  activeInvites: number;
  totalJobs: number;
  jobsByStatus: Record<string, number>;
  totalAuditLogs: number;
};

export type AdminCurriculumStats = {
  templateCount: number;
  bindingCount: number;
  snapshotCount: number;
  fallbackBindingCount: number;
  fallbackRatePct: number;
};

export type AdminTemplateSummary = {
  templateId: string;
  planTitle: string;
  college: string;
  hashPrefix: string;
  courseCount: number;
  bindingCount: number;
  updatedAt: number;
  earliestExpiresAt: number;
};

export type AdminCurriculumOverview = {
  stats: AdminCurriculumStats;
  templates: AdminTemplateSummary[];
};

export type ReputationGapItem = {
  courseName: string;
  teacher: string;
  campus?: string;
  category?: string;
  classCount: number;
  gapType: "unmatched" | "low_sample";
  matchLevel?: string;
  existingEntryId?: string;
  score?: number;
  sampleCount?: number;
};

export type ReputationGapReport = {
  totalCourses: number;
  matchedExact: number;
  matchedTeacher: number;
  matchedCourse: number;
  unmatchedCount: number;
  lowSampleCount: number;
  coveragePct: number;
  gaps: ReputationGapItem[];
};

export type AdminOverview = {
  stats: AdminOverviewStats;
  settings: GlobalSettings;
  reputation: {
    vault: ReputationStats;
    degraded: boolean;
    coverage: Omit<ReputationGapReport, "gaps">;
  } | null;
  curriculum: AdminCurriculumStats | null;
  audits: AdminAuditLog[];
  health: ReadyStatus & {
    postgresMs: number;
    redisMs: number;
    engineMs: number;
    mongoMs: number;
  };
};

export type AdminUserDetail = {
  user: User;
  isBootstrapAdmin: boolean;
  jwxtStatus: string;
  jwxtLastError: string;
  lastVerifiedAt: number;
  prefs: AcademicPrefs | null;
  binding: {
    hasBinding: boolean;
    templateId?: string;
    planTitle?: string;
    fetchedAt?: number;
    expiresAt?: number;
  } | null;
  jobs: Job[];
};

export type ReadyStatus = {
  ok: boolean;
  postgres: string;
  redis: string;
  engine: string;
  mongo: string;
};

export type PersonalCourse = {
  classId: string;
  courseCode: string;
  courseName: string;
  teacher: string;
  scheduleRaw: string;
  room: string;
  credits?: string;
  creditsNum?: number;
};

export type EnrolledCourse = Pick<
  Course,
  "classId" | "courseCode" | "courseName" | "teacher" | "room" | "scheduleRaw"
> & { credits?: string; creditsNum?: number };

export type PersonalTimetable = {
  courses: EnrolledCourse[];
  syncedAt: number;
};

export type JobDossier = {
  jobId: string;
  userId: string;
  runId: string;
  name: string;
  mode: string;
  status: JobStatus;
  lastError: string;
  targets?: JobTarget[];
  attempts?: Attempt[];
  events?: JobEvent[];
  archivedAt: number;
};

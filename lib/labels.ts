export const JOB_STATUS_LABELS: Record<string, string> = {
  draft: "草稿",
  armed: "待开抢",
  running_preflight: "预检中",
  running_dispatched: "已派发",
  reconciling: "对账中",
  succeeded: "接口成功",
  partial: "部分成功",
  failed: "失败",
  cancelled: "已取消",
  archived: "已归档",
};

export const TARGET_STATUS_LABELS: Record<string, string> = {
  pending: "待提交",
  submitted: "接口成功",
  skipped: "已跳过",
  failed: "未成功",
};

export const RECONCILE_LABELS: Record<string, string> = {
  "": "",
  exact_class_id: "课表精确确认",
  fallback_course_schedule: "课程/教师/时间降级确认",
  unconfirmed: "课表暂未确认，请人工核对",
};

// Complete mapping for all 15 Rust `Outcome` variants.
export const OUTCOME_LABELS: Record<string, string> = {
  filled: "接口成功",
  not_open_yet: "未到选课时间",
  full: "教学班已满",
  auth_expired: "教务会话失效",
  rate_limited: "请求受限",
  duplicate: "重复选课提示",
  credit_limit: "超过学分限制",
  passed: "已及格/不能重修",
  conflict: "课程冲突",
  not_eligible: "不符合选课条件",
  closed: "选课窗口已关闭",
  busy: "教务繁忙（待核实）",
  invalid_response: "响应不可识别（待核实）",
  conflict_or_error: "未确认成功（待核实）",
  transport_error: "网络异常（结果未知）",
};

export const STAGE_LABELS: Record<string, string> = {
  started: "任务开始",
  round: "目标轮次",
  login: "登录核验",
  login_failed: "登录失败",
  clock: "教务校时",
  clock_sample: "教务校时",
  clock_unavailable: "校时不可用",
  batch_check: "批次检测",
  batch_ready: "批次就绪",
  batch_stop: "批次终止",
  candidate: "资格核验",
  session_expired: "会话失效",
  session_heartbeat: "会话保活",
  dispatch: "交付引擎",
  warmup_ready: "连接预热",
  wave_fired: "发出请求",
  attempt_result: "响应结果",
  group_completed: "志愿组成功",
  circuit_tripped: "熔断停止",
  job_finished: "任务结束",
  confirmed: "课表已确认",
  unconfirmed: "待人工核对",
  seat_delta: "余量变化",
  failed: "执行终止",
};

export const SOURCE_LABELS: Record<string, string> = {
  scheduled: "定时",
  manual: "手动",
  watch: "捡漏",
  recovery: "重启恢复",
};

export const WATCH_POLICY_LABELS: Record<string, string> = {
  single_shot: "单次触发",
  continuous: "持续捡漏",
};

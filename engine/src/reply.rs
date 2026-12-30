use crate::types::Outcome;
use serde::Deserialize;

#[derive(Deserialize)]
struct Reply {
    success: Option<serde_json::Value>,
    message: Option<String>,
    msg: Option<String>,
}

// Keep arbitrary upstream text, including echoed headers and login pages, out
// of the event stream, attempt history and logs.
pub fn classify_response(status: u16, body: &str) -> (bool, Outcome, String) {
    use Outcome::*;
    let (outcome, label) = match status {
        401 | 300..=399 => (AuthExpired, "登录会话失效或请求被重定向"),
        403 | 429 => (RateLimited, "访问受限，已停止提交"),
        500..=599 => (Busy, "教务服务异常，结果待核实"),
        200 => classify_body(body.trim()),
        _ => (InvalidResponse, "异常 HTTP 状态，结果待核实"),
    };
    (outcome == Filled, outcome, label.to_string())
}

fn classify_body(body: &str) -> (Outcome, &'static str) {
    use Outcome::*;
    let Ok(reply) = serde_json::from_str::<Reply>(body) else {
        return if [
            "LoginToXkLdap",
            "SafeCodeImg",
            "请先登录",
            "重新登录",
            "登录超时",
            "登录失效",
            "会话已过期",
        ]
        .iter()
        .any(|s| body.contains(s))
        {
            (AuthExpired, "教务会话失效")
        } else if body.contains("非法访问") {
            (RateLimited, "访问受限，已停止提交")
        } else {
            (InvalidResponse, "无法识别教务响应，请核对已选课表")
        };
    };
    let msg = reply
        .message
        .filter(|s| !s.trim().is_empty())
        .or(reply.msg)
        .unwrap_or_default();
    let has = |words: &[&str]| words.iter().any(|w| msg.contains(w));
    if has(&["登录", "会话失效", "会话过期", "会话已过期"]) {
        return (AuthExpired, "教务会话失效");
    }
    if has(&["频繁", "限流", "非法访问"]) {
        return (RateLimited, "请求受限，已停止提交");
    }
    if reply.success == Some(serde_json::Value::Bool(true)) {
        return (Filled, "教务接口返回成功");
    }
    if has(&[
        "学分上限",
        "学分已满",
        "超过学分",
        "超过最高学分",
        "超出学分",
        "学分超出",
        "已达到学分",
        "最多只能选",
        "最多可选",
    ]) {
        (CreditLimit, "超过选课或学分限制")
    } else if has(&[
        "已及格",
        "已经及格",
        "已通过该课程",
        "已修读",
        "成绩合格",
        "不能重修",
    ]) {
        (Passed, "已通过或不能重修")
    } else if has(&["冲突"]) {
        (Conflict, "课程冲突")
    } else if has(&[
        "非公共选修课",
        "非专业选修课",
        "非专业内计划课",
        "非本专业",
        "无权限",
        "没有权限",
        "不具备",
        "不允许选",
        "非可选课程",
        "不在选课范围",
        "不在可选范围",
        "非计划内",
    ]) {
        (NotEligible, "不符合选课条件")
    } else if has(&[
        "人数已满",
        "人数上限",
        "人数达到上限",
        "容量已满",
        "课堂已满",
        "教学班已满",
        "课程已满",
        "名额已满",
        "满员",
        "人满",
        "余量不足",
        "无余量",
        "没有余量",
        "没有任何余量",
        "名额不足",
    ]) || msg.trim() == "已满"
    {
        (Full, "教学班已满")
    } else if has(&[
        "已选该",
        "已选此课",
        "已选本课",
        "已选过",
        "已经选过",
        "已经选了",
        "该课程已选",
        "重复选",
        "不能重复",
        "请勿重复",
        "已经选修",
        "已选修",
    ]) || msg.trim() == "已选"
    {
        (Duplicate, "重复选课提示，请核对已选课表")
    } else if has(&["已结束", "已经结束", "已过选课时间", "只可退课"]) {
        (Closed, "选课窗口已关闭")
    } else if has(&[
        "未到选课",
        "未到开放",
        "未开放",
        "未开始",
        "非选课时间",
        "不在选课时间",
        "选课时间未到",
        "没有到选课",
        "尚未开始",
        "还没开始",
    ]) {
        (NotOpenYet, "未到选课时间")
    } else if has(&["繁忙", "稍后", "系统异常", "系统错误", "请重试", "超时"]) {
        (Busy, "教务繁忙，结果待核实")
    } else {
        (ConflictOrError, "未确认提交成功，请核对已选课表")
    }
}

"use client";

import {
  ArrowRight,
  ChevronDown,
  CircleAlert,
  CircleCheck,
  CircleDashed,
  Eye,
  EyeOff,
  LockKeyhole,
  RefreshCw,
} from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState, useTransition } from "react";
import {
  bindJwxtPasswordAction,
  bindJwxtSessionAction,
  checkJwxtAction,
} from "@/app/actions/auth";
import { useAppSession } from "@/components/AppSessionProvider";
import { apiUrl } from "@/lib/api";
import { campusTime } from "@/lib/round";
import type { JwxtStatus } from "@/lib/types";
import styles from "./connect.module.css";

type Method = "login" | "cookie";

export function ConnectClient({ initialStatus }: { initialStatus: JwxtStatus | null }) {
  const router = useRouter();
  const { jwxtStatus, refresh: refreshSession } = useAppSession();
  const status = jwxtStatus ?? initialStatus;

  const [mode, setMode] = useState<Method>("login");
  const [studentNo, setStudentNo] = useState(status?.studentNo ?? "");
  const [password, setPassword] = useState("");
  const [visible, setVisible] = useState(false);
  const [manual, setManual] = useState(false);
  const [captcha, setCaptcha] = useState("");
  const [captchaKey, setCaptchaKey] = useState(0);
  const [captchaError, setCaptchaError] = useState(false);
  const [jsessionid, setJsessionid] = useState("");
  const [busyAction, setBusyAction] = useState<"check" | Method | null>(null);
  const [feedback, setFeedback] = useState<{ ok: boolean; message: string; forCheck: boolean } | null>(null);
  const [pending, startTransition] = useTransition();

  const busy = pending ? busyAction : null;

  function newCaptcha() {
    setCaptchaKey((k) => k + 1);
    setCaptcha("");
    setCaptchaError(false);
  }

  function chooseMode(next: Method) {
    if (next === mode) return;
    setMode(next);
    setVisible(false);
    setPassword("");
    setJsessionid("");
    setManual(false);
    setFeedback(null);
    newCaptcha();
  }

  function submit(action: Method | "check") {
    if (pending) return;
    const forCheck = action === "check";
    setBusyAction(action);
    setFeedback(null);
    startTransition(async () => {
      let res;
      if (forCheck) {
        res = await checkJwxtAction();
      } else if (action === "cookie") {
        res = await bindJwxtSessionAction({ studentNo: studentNo.trim(), jsessionid: jsessionid.trim() });
        if (res.ok) setJsessionid("");
      } else {
        res = await bindJwxtPasswordAction({
          studentNo: studentNo.trim(),
          password,
          captcha: manual ? captcha.trim() : "",
          autoCaptcha: !manual,
        });
        if (res.ok) {
          setPassword("");
          setVisible(false);
          setManual(false);
          newCaptcha();
        } else if (res.error && /验证码|OCR|captcha/i.test(res.error)) {
          setManual(true);
          newCaptcha();
        }
      }
      setFeedback({
        ok: Boolean(res.ok),
        message: res.ok ? res.message || "操作成功。" : res.error || "请求失败，请重试。",
        forCheck,
      });
      await refreshSession();
      router.refresh();
    });
  }

  const active = status?.status === "active";
  const expired = status?.status === "expired";
  const StatusIcon = active ? CircleCheck : expired ? CircleAlert : CircleDashed;
  const notice = feedback && (
    <p role={feedback.ok ? "status" : "alert"} className={feedback.ok ? "notice success" : "notice error"}>
      {feedback.message}
    </p>
  );

  return (
    <main className={`workspace ${styles.main}`}>
      <div className="page-heading">
        <div>
          <h1>教务连接</h1>
          <p>查看教务系统的登录状态，或重新连接账号。</p>
        </div>
        {active && (
          <Link className="btn" href="/courses">
            前往选课工作台
            <ArrowRight size={16} aria-hidden />
          </Link>
        )}
      </div>

      {!status ? (
        <div className={`glass-panel ${styles.loading}`} role="status">
          暂未绑定教务账号，请先完成登录连接。
        </div>
      ) : (
        <div className={`glass-panel ${styles.connection}`}>
          <section className={styles.status} aria-labelledby="connection-status">
            <div className={styles.summary} data-state={status.status}>
              <StatusIcon size={35} strokeWidth={1.8} aria-hidden />
              <div>
                <h2 id="connection-status">
                  {active
                    ? "教务已连接"
                    : status.status === "rebind_required"
                      ? "需重新绑定"
                      : expired
                        ? "会话已过期"
                        : "未连接教务"}
                </h2>
                <p>
                  {active
                    ? "系统正在自动维护会话"
                    : expired
                      ? "请重新连接后继续选课"
                      : "连接后即可同步个人课表"}
                </p>
              </div>
            </div>
            <dl>
              <div>
                <dt>教务学号</dt>
                <dd>{status.studentNo || "未绑定"}</dd>
              </div>
              <div>
                <dt>最近验证</dt>
                <dd>{status.lastVerifiedAt ? campusTime(status.lastVerifiedAt) : "暂无记录"}</dd>
              </div>
            </dl>
            {status.lastError && status.lastError !== feedback?.message && (
              <p className={styles.lastError}>{status.lastError}</p>
            )}
            {status.status !== "disconnected" && (
              <button type="button" className="btn" disabled={pending} onClick={() => submit("check")}>
                <RefreshCw size={16} aria-hidden />
                {busy === "check" ? "正在验证…" : "检查连接"}
              </button>
            )}
            {feedback?.forCheck && notice}
          </section>
          <section className={styles.credentials} aria-labelledby="credential-title">
            <h2 id="credential-title">{active ? "更新教务连接" : "连接教务系统"}</h2>
            <div className={`segmented ${styles.modes}`} role="group" aria-label="连接方式">
              <button
                data-active={mode === "login"}
                aria-pressed={mode === "login"}
                onClick={() => chooseMode("login")}
                disabled={pending}
              >
                账号登录
              </button>
              <button
                data-active={mode === "cookie"}
                aria-pressed={mode === "cookie"}
                onClick={() => chooseMode("cookie")}
                disabled={pending}
              >
                导入会话
              </button>
            </div>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                submit(mode);
              }}
            >
              <fieldset disabled={pending} className={styles.fields}>
                <label htmlFor="student-no">
                  学号{mode === "cookie" && <span>（选填）</span>}
                </label>
                <input
                  id="student-no"
                  className="field"
                  required={mode === "login"}
                  autoComplete="username"
                  inputMode="numeric"
                  placeholder="输入教务学号"
                  value={studentNo}
                  onChange={(e) => setStudentNo(e.target.value)}
                />
                {mode === "login" ? (
                  <>
                    <label htmlFor="campus-password">教务密码</label>
                    <div className={styles.password}>
                      <input
                        id="campus-password"
                        className="field"
                        required
                        autoComplete="current-password"
                        type={visible ? "text" : "password"}
                        placeholder="输入教务密码"
                        value={password}
                        onChange={(e) => setPassword(e.target.value)}
                      />
                      <button
                        type="button"
                        aria-label={visible ? "隐藏密码" : "显示密码"}
                        aria-pressed={visible}
                        onClick={() => setVisible(!visible)}
                      >
                        {visible ? <EyeOff size={18} aria-hidden /> : <Eye size={18} aria-hidden />}
                      </button>
                    </div>
                    <div className={styles.captchaHeader}>
                      <span>{manual ? "验证码" : "验证码自动识别"}</span>
                      <button
                        type="button"
                        aria-controls="manual-entry"
                        aria-expanded={manual}
                        onClick={() => {
                          setManual(!manual);
                          newCaptcha();
                        }}
                      >
                        {manual ? "改为自动识别" : "手动输入"}
                        <ChevronDown size={15} aria-hidden />
                      </button>
                    </div>
                    <div id="manual-entry" className={styles.captcha} hidden={!manual}>
                      {manual && (
                        <>
                          <input
                            className="field"
                            required={manual}
                            aria-label="验证码"
                            placeholder="请输入验证码"
                            autoComplete="off"
                            value={captcha}
                            onChange={(e) => setCaptcha(e.target.value)}
                          />
                          <button className="btn" type="button" onClick={newCaptcha} aria-label="刷新验证码">
                            {captchaError ? (
                              "重新加载"
                            ) : (
                              // eslint-disable-next-line @next/next/no-img-element
                              <img
                                key={captchaKey}
                                src={apiUrl(`/api/jwxt/captcha?t=${captchaKey}`)}
                                alt="教务验证码"
                                onError={() => setCaptchaError(true)}
                              />
                            )}
                            <RefreshCw size={15} aria-hidden />
                          </button>
                        </>
                      )}
                    </div>
                  </>
                ) : (
                  <>
                    <label htmlFor="session-id">JSESSIONID</label>
                    <input
                      id="session-id"
                      required
                      className="field"
                      type="password"
                      autoComplete="off"
                      placeholder="粘贴教务系统的会话值"
                      value={jsessionid}
                      onChange={(e) => setJsessionid(e.target.value)}
                    />
                    <p className={styles.hint}>导入会替换当前会话。请仅使用自己的会话值，切勿分享给他人。</p>
                  </>
                )}
                {!feedback?.forCheck && notice}
                <button className={`btn primary ${styles.submit}`} type="submit">
                  {mode === "login"
                    ? busy === "login"
                      ? "正在登录…"
                      : "登录并保持连接"
                    : busy === "cookie"
                      ? "正在验证…"
                      : "导入并验证"}
                </button>
              </fieldset>
            </form>
            <p className={styles.privacy}>
              <LockKeyhole size={14} aria-hidden />
              {mode === "login" ? "密码与教务会话均加密存储" : "教务会话加密存储"}
            </p>
          </section>
        </div>
      )}
    </main>
  );
}

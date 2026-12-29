"use client";

import { ArrowRight, ChevronDown, CircleCheck, CircleDashed, CircleAlert, Eye, EyeOff, LockKeyhole, RefreshCw } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { NavShell } from "@/components/NavShell";
import { apiFetch, apiUrl } from "@/lib/api";
import { campusTime } from "@/lib/round";
import type { JwxtStatus, User } from "@/lib/types";
import styles from "./connect.module.css";

type Method = "login" | "cookie";
type Result = { ok: boolean; message?: string };

export default function ConnectPage() {
  const router = useRouter();
  const [user, setUser] = useState<User | null>(null);
  const [engineOk, setEngineOk] = useState(false);
  const [status, setStatus] = useState<JwxtStatus | null>(null);
  const [mode, setMode] = useState<Method>("login");
  const [studentNo, setStudentNo] = useState("");
  const [password, setPassword] = useState("");
  const [visible, setVisible] = useState(false);
  const [manual, setManual] = useState(false);
  const [captcha, setCaptcha] = useState("");
  const [captchaKey, setCaptchaKey] = useState(0);
  const [jsessionid, setJsessionid] = useState("");
  const [busy, setBusy] = useState<"check" | Method | null>(null);
  const [feedback, setFeedback] = useState<{ ok: boolean; message: string; forCheck: boolean } | null>(null);
  const [loadError, setLoadError] = useState(false);

  const load = useCallback(async (signal?: AbortSignal, prefill = true) => {
    setLoadError(false);
    try {
      const me = await apiFetch<{ user: User }>("/api/auth/me", { signal });
      if (signal?.aborted) return;
      setUser(me.user);
      const [jw, eng] = await Promise.all([
        apiFetch<JwxtStatus>("/api/jwxt/status", { signal }),
        apiFetch<{ ok: boolean }>("/api/engine/health", { signal }).catch(() => ({ ok: false })),
      ]);
      if (signal?.aborted) return;
      setStatus(jw);
      setEngineOk(Boolean(eng.ok));
      if (prefill) setStudentNo(jw.studentNo || "");
    } catch (error) {
      if (signal?.aborted) return;
      if ((error as { status?: number }).status === 401) router.replace("/login");
      else setLoadError(true);
    }
  }, [router]);

  useEffect(() => {
    const controller = new AbortController();
    const initial = window.setTimeout(() => void load(controller.signal), 0);
    return () => {
      clearTimeout(initial);
      controller.abort();
    };
  }, [load]);

  function newCaptcha() {
    setCaptchaKey((k) => k + 1);
    setCaptcha("");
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

  async function submit(action: Method | "check") {
    if (busy) return;
    const forCheck = action === "check";
    setBusy(action);
    setFeedback(null);
    try {
      let res: Result;
      let success: string;
      if (forCheck) {
        res = await apiFetch<Result>("/api/jwxt/check", { method: "POST" });
        success = "验证通过，当前教务会话有效。";
      } else if (action === "cookie") {
        res = await apiFetch<Result>("/api/jwxt/session", {
          method: "POST", body: JSON.stringify({ studentNo: studentNo.trim(), jsessionid: jsessionid.trim() }),
        });
        setJsessionid("");
        success = "会话已导入，验证通过。";
      } else {
        res = await apiFetch<Result>("/api/jwxt/login", {
          method: "POST",
          body: JSON.stringify({
            studentNo: studentNo.trim(), password,
            captcha: manual ? captcha.trim() : "",
            autoCaptcha: !manual || !captcha.trim(),
          }),
        });
        setPassword("");
        setVisible(false);
        setManual(false);
        newCaptcha();
        success = "教务连接成功，后台将自动维护会话。";
      }
      const message = res.ok ? success : (res.message || "会话验证未通过，请重新连接。");
      setFeedback({ ok: res.ok, message, forCheck });
      await load(undefined, !forCheck);
    } catch (error) {
      const message = error instanceof Error ? error.message : "请求失败，请重试。";
      setFeedback({ ok: false, message, forCheck });
      if (action === "login") {
        if (/验证码|OCR|captcha/i.test(message)) setManual(true);
        newCaptcha();
      }
    } finally {
      setBusy(null);
    }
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
    <>
      <NavShell username={user?.username} role={user?.role} engineOk={engineOk} jwxtStatus={status?.status} />
      <main className={`workspace ${styles.main}`}>
        <div className="page-heading">
          <div><h1>教务连接</h1><p>查看教务系统的登录状态，或重新连接账号。</p></div>
          {active && <Link className="btn" href="/courses">前往选课工作台<ArrowRight size={16} aria-hidden /></Link>}
        </div>
        {loadError && (
          <div role="alert" className={`notice error ${styles.error}`}>暂时无法读取连接状态。
            <button className="btn small" disabled={!!busy} onClick={() => void load()}>重新加载</button>
          </div>
        )}
        {!status && !loadError && <div className={`glass-panel ${styles.loading}`} role="status">正在读取连接状态…</div>}
        {status && (
          <div className={`glass-panel ${styles.connection}`}>
            <section className={styles.status} aria-labelledby="connection-status">
              <div className={styles.summary} data-state={status.status}>
                <StatusIcon size={35} strokeWidth={1.8} aria-hidden />
                <div>
                  <h2 id="connection-status">{active ? "教务已连接" : expired ? "会话已过期" : "未连接教务"}</h2>
                  <p>{active ? "系统正在自动维护会话" : expired ? "请重新连接后继续选课" : "连接后即可同步个人课表"}</p>
                </div>
              </div>
              <dl>
                <div><dt>教务学号</dt><dd>{status.studentNo || "未绑定"}</dd></div>
                <div><dt>最近验证</dt><dd>{status.lastVerifiedAt ? campusTime(status.lastVerifiedAt) : "暂无记录"}</dd></div>
              </dl>
              {status.lastError && status.lastError !== feedback?.message &&
                <p className={styles.lastError}>{status.lastError}</p>}
              {status.status !== "disconnected" &&
                <button type="button" className="btn" disabled={!!busy} onClick={() => void submit("check")}>
                  <RefreshCw size={16} aria-hidden />{busy === "check" ? "正在验证…" : "检查连接"}
                </button>}
              {feedback?.forCheck && notice}
            </section>
            <section className={styles.credentials} aria-labelledby="credential-title">
              <h2 id="credential-title">{active ? "更新教务连接" : "连接教务系统"}</h2>
              <div className={`segmented ${styles.modes}`} role="group" aria-label="连接方式">
                <button data-active={mode === "login"} aria-pressed={mode === "login"} onClick={() => chooseMode("login")} disabled={!!busy}>账号登录</button>
                <button data-active={mode === "cookie"} aria-pressed={mode === "cookie"} onClick={() => chooseMode("cookie")} disabled={!!busy}>导入会话</button>
              </div>
              <form onSubmit={(e) => { e.preventDefault(); void submit(mode); }}>
                <fieldset disabled={!!busy} className={styles.fields}>
                  <label htmlFor="student-no">学号{mode === "cookie" && <span>（选填）</span>}</label>
                  <input id="student-no" className="field" required={mode === "login"} autoComplete="username" inputMode="numeric" placeholder="输入教务学号" value={studentNo} onChange={(e) => setStudentNo(e.target.value)} />
                  {mode === "login" ? (
                    <>
                      <label htmlFor="campus-password">教务密码</label>
                      <div className={styles.password}>
                        <input id="campus-password" className="field" required autoComplete="current-password" type={visible ? "text" : "password"} placeholder="输入教务密码" value={password} onChange={(e) => setPassword(e.target.value)} />
                        <button type="button" aria-label={visible ? "隐藏密码" : "显示密码"} aria-pressed={visible} onClick={() => setVisible(!visible)}>
                          {visible ? <EyeOff size={18} aria-hidden /> : <Eye size={18} aria-hidden />}
                        </button>
                      </div>
                      <div className={styles.captchaHeader}>
                        <span>{manual ? "验证码" : "验证码自动识别"}</span>
                        <button type="button" aria-controls="manual-entry" aria-expanded={manual} onClick={() => { setManual(!manual); newCaptcha(); }}>
                          {manual ? "改为自动识别" : "手动输入"}<ChevronDown size={15} aria-hidden />
                        </button>
                      </div>
                      <div id="manual-entry" className={styles.captcha} hidden={!manual}>
                        {manual && <>
                          <input className="field" aria-label="验证码" placeholder="留空自动识别" autoComplete="off" value={captcha} onChange={(e) => setCaptcha(e.target.value)} />
                          <button className="btn" type="button" onClick={newCaptcha} aria-label="刷新验证码">
                            {/* eslint-disable-next-line @next/next/no-img-element */}
                            <img key={captchaKey} src={apiUrl(`/api/jwxt/captcha?t=${captchaKey}`)} alt="教务验证码" />
                            <RefreshCw size={15} aria-hidden />
                          </button>
                        </>}
                      </div>
                    </>
                  ) : (
                    <>
                      <label htmlFor="session-id">JSESSIONID</label>
                      <input id="session-id" required className="field" type="password" autoComplete="off" placeholder="粘贴教务系统的会话值" value={jsessionid} onChange={(e) => setJsessionid(e.target.value)} />
                      <p className={styles.hint}>导入会替换当前会话。请仅使用自己的会话值，切勿分享给他人。</p>
                    </>
                  )}
                  {!feedback?.forCheck && notice}
                  <button className={`btn primary ${styles.submit}`} type="submit">
                    {mode === "login" ? (busy === "login" ? "正在登录…" : "登录并保持连接") : (busy === "cookie" ? "正在验证…" : "导入并验证")}
                  </button>
                </fieldset>
              </form>
              <p className={styles.privacy}><LockKeyhole size={14} aria-hidden />{mode === "login" ? "密码与教务会话均加密存储" : "教务会话加密存储"}</p>
            </section>
          </div>
        )}
      </main>
    </>
  );
}

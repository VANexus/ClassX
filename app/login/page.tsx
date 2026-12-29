"use client";

import { ArrowRight, ChevronDown, Eye, EyeOff, Gift, KeyRound, LoaderCircle, LockKeyhole, RefreshCw, ScanLine, ShieldCheck, UserRound } from "lucide-react";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { Appearance } from "@/components/Appearance";
import { Brand } from "@/components/NavShell";
import { apiFetch, apiUrl } from "@/lib/api";
import styles from "./login.module.css";

export default function LoginPage() {
  const router = useRouter();
  const [account, setAccount] = useState(true);
  const [studentNo, setStudentNo] = useState("");
  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [session, setSession] = useState("");
  const [sessionStudent, setSessionStudent] = useState("");
  const [manual, setManual] = useState(false);
  const [captcha, setCaptcha] = useState("");
  const [captchaKey, setCaptchaKey] = useState(0);
  const [captchaError, setCaptchaError] = useState(false);
  const [inviting, setInviting] = useState(false);
  const [inviteCode, setInviteCode] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  function refreshCaptcha() {
    setCaptcha("");
    setCaptchaError(false);
    setCaptchaKey(k => k + 1);
  }

  function changeMode(next: boolean) {
    if (next === account || loading) return;
    setError("");
    setAccount(next);
    setShowPassword(false);
    setPassword("");
    setSession("");
    setManual(false);
    refreshCaptcha();
  }

  async function login(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (loading) return;
    setLoading(true);
    setError("");
    const invite = inviting ? inviteCode.trim() : "";
    try {
      const body = account
        ? { studentNo: studentNo.trim(), password, captcha: manual ? captcha.trim() : "", inviteCode: invite, autoCaptcha: !manual }
        : { studentNo: sessionStudent.trim(), jsessionid: session.trim(), inviteCode: invite };
      await apiFetch(account ? "/api/auth/jwxt-login" : "/api/auth/jwxt-session", {
        method: "POST",
        body: JSON.stringify(body),
      });
      setPassword("");
      setSession("");
      router.replace("/");
    } catch (err) {
      const message = err instanceof Error ? err.message : "";
      const safeMessage = message.length <= 160 && !/[<>]/.test(message) && !/Failed to fetch|NetworkError|Load failed/i.test(message);
      setError(message && safeMessage ? message : "登录未完成，请检查网络连接后重试。");
      if (/邀请码/.test(message)) setInviting(true);
      if (account) {
        if (/验证码|OCR/i.test(message)) setManual(true);
        refreshCaptcha();
      }
      setLoading(false);
    }
  }

  return (
    <main className={`signin ${styles.screen}`}>
      <header className={styles.header}><Brand /><Appearance /></header>
      <section className={styles.panel} aria-labelledby="welcome">
        <div className={styles.mark} aria-hidden="true" />
        <h1 id="welcome">欢迎回来</h1>
        <p className={styles.description}>登录 XClass 选课助手</p>
        <div role="group" aria-label="登录方式" className={`segmented ${styles.modes}`}>
          <button type="button" data-active={account} aria-pressed={account} disabled={loading} onClick={() => changeMode(true)}>教务账号</button>
          <button type="button" data-active={!account} aria-pressed={!account} disabled={loading} onClick={() => changeMode(false)}>会话登录</button>
        </div>
        <form onSubmit={login} aria-busy={loading}>
          <fieldset disabled={loading} className={styles.fields}>
            {account ? (
              <>
                <label className={styles.control}>
                  <UserRound size={19} />
                  <input required value={studentNo} name="studentNo" inputMode="numeric" autoComplete="username" onChange={e => setStudentNo(e.target.value)} placeholder="学号" aria-label="学号" />
                </label>
                <div className={styles.control}>
                  <LockKeyhole size={18} />
                  <input required type={showPassword ? "text" : "password"} autoComplete="current-password" name="password" value={password}
                    onChange={e => setPassword(e.target.value)} aria-label="教务密码" placeholder="教务密码" />
                  <button type="button" aria-label={showPassword ? "隐藏密码" : "显示密码"} onClick={() => setShowPassword(value => !value)}>
                    {showPassword ? <EyeOff size={19} /> : <Eye size={19} />}
                  </button>
                </div>
                <div className={styles.verification}>
                  <span><ScanLine size={16} />{manual ? "手动输入验证码" : "验证码自动识别"}</span>
                  <button type="button" aria-expanded={manual} onClick={() => { setManual(!manual); refreshCaptcha(); }}>
                    {manual ? "恢复自动识别" : "手动输入"}
                  </button>
                </div>
                {manual && (
                  <div className={styles.captcha}>
                    <label className={styles.control}>
                      <input required aria-label="验证码" placeholder="验证码" value={captcha} onChange={e => setCaptcha(e.target.value)} autoComplete="off" />
                    </label>
                    <button type="button" onClick={refreshCaptcha} aria-label="刷新验证码">
                      {captchaError ? "重新加载" :
                        // eslint-disable-next-line @next/next/no-img-element
                        <img key={captchaKey} src={apiUrl(`/api/auth/captcha?t=${captchaKey}`)} alt="教务验证码" onError={() => setCaptchaError(true)} />}
                      <RefreshCw size={15} />
                    </button>
                  </div>
                )}
              </>
            ) : (
              <>
                <label className={styles.control}><KeyRound size={18} />
                  <input required type="password" autoComplete="off" aria-label="JSESSIONID" value={session} placeholder="粘贴 JSESSIONID" onChange={e => setSession(e.target.value)} />
                </label>
                <label className={styles.control}><UserRound size={19} />
                  <input inputMode="numeric" autoComplete="off" aria-label="会话学号" value={sessionStudent} placeholder="学号（选填）" onChange={e => setSessionStudent(e.target.value)} />
                </label>
                <p className={styles.sessionHelp}>仅使用本人的教务会话。无法自动识别时，请填写学号。</p>
              </>
            )}
            {inviting && <label className={styles.control}><Gift size={18} />
              <input value={inviteCode} aria-label="邀请码" autoComplete="off" placeholder="首次登录邀请码" onChange={e => setInviteCode(e.target.value)} />
            </label>}
            {error && <p role="alert" className="notice error">{error}</p>}
            <button className={`btn primary ${styles.login}`} type="submit" disabled={loading}>
              {loading ? <><LoaderCircle className={styles.busy} size={18} />正在登录…</> : <>登录<ArrowRight size={18} /></>}
            </button>
            <button type="button" className={styles.invite} aria-expanded={inviting} onClick={() => setInviting(!inviting)}>
              {inviting ? "不使用邀请码" : "首次登录？填写邀请码"}<ChevronDown size={15} />
            </button>
          </fieldset>
        </form>
      </section>
      <footer className={styles.footer}><ShieldCheck size={16} />登录凭据加密存储</footer>
    </main>
  );
}

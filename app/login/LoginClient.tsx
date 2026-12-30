"use client";

import {
  ArrowRight,
  ChevronDown,
  Eye,
  EyeOff,
  Gift,
  KeyRound,
  LoaderCircle,
  LockKeyhole,
  RefreshCw,
  ScanLine,
  ShieldCheck,
  UserRound,
} from "lucide-react";
import { useActionState, useState } from "react";
import {
  loginWithPasswordAction,
  loginWithSessionAction,
  type ActionState,
} from "@/app/actions/auth";
import { Appearance } from "@/components/Appearance";
import { Brand } from "@/components/NavShell";
import { apiUrl } from "@/lib/api";
import styles from "./login.module.css";

const initialState: ActionState = {};

export function LoginClient() {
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

  const [pwState, pwAction, pwPending] = useActionState(loginWithPasswordAction, initialState);
  const [sessState, sessAction, sessPending] = useActionState(loginWithSessionAction, initialState);

  const loading = account ? pwPending : sessPending;
  const error = account ? pwState.error : sessState.error;
  const attemptId = account ? pwState.attemptId ?? 0 : sessState.attemptId ?? 0;
  const showManual = manual || Boolean(error && /验证码|OCR/i.test(error));
  const showInvite = inviting || Boolean(error && /邀请码/.test(error));
  const effectiveCaptchaKey = captchaKey + (attemptId ? 1 : 0);

  function refreshCaptcha() {
    setCaptcha("");
    setCaptchaError(false);
    setCaptchaKey((k) => k + 1);
  }

  function changeMode(next: boolean) {
    if (next === account || loading) return;
    setAccount(next);
    setShowPassword(false);
    setPassword("");
    setSession("");
    setManual(false);
    refreshCaptcha();
  }

  return (
    <main className={`signin ${styles.screen}`}>
      <header className={styles.header}>
        <Brand />
        <Appearance />
      </header>
      <section className={styles.panel} aria-labelledby="welcome">
        <div className={styles.mark} aria-hidden="true" />
        <h1 id="welcome">欢迎回来</h1>
        <p className={styles.description}>登录 SOCL-X 智能选课中台</p>
        <div role="group" aria-label="登录方式" className={`segmented ${styles.modes}`}>
          <button
            type="button"
            data-active={account}
            aria-pressed={account}
            disabled={loading}
            onClick={() => changeMode(true)}
          >
            教务账号
          </button>
          <button
            type="button"
            data-active={!account}
            aria-pressed={!account}
            disabled={loading}
            onClick={() => changeMode(false)}
          >
            会话登录
          </button>
        </div>
        <form action={account ? pwAction : sessAction} aria-busy={loading}>
          <fieldset disabled={loading} className={styles.fields}>
            {account ? (
              <>
                <input type="hidden" name="autoCaptcha" value={showManual ? "false" : "true"} />
                <label className={styles.control}>
                  <UserRound size={19} />
                  <input
                    required
                    value={studentNo}
                    name="studentNo"
                    inputMode="numeric"
                    autoComplete="username"
                    onChange={(e) => setStudentNo(e.target.value)}
                    placeholder="学号"
                    aria-label="学号"
                  />
                </label>
                <div className={styles.control}>
                  <LockKeyhole size={18} />
                  <input
                    required
                    type={showPassword ? "text" : "password"}
                    autoComplete="current-password"
                    name="password"
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    aria-label="教务密码"
                    placeholder="教务密码"
                  />
                  <button
                    type="button"
                    aria-label={showPassword ? "隐藏密码" : "显示密码"}
                    onClick={() => setShowPassword((value) => !value)}
                  >
                    {showPassword ? <EyeOff size={19} /> : <Eye size={19} />}
                  </button>
                </div>
                <div className={styles.verification}>
                  <span>
                    <ScanLine size={16} />
                    {showManual ? "手动输入验证码" : "验证码自动识别"}
                  </span>
                  <button
                    type="button"
                    aria-expanded={showManual}
                    onClick={() => {
                      setManual(!showManual);
                      refreshCaptcha();
                    }}
                  >
                    {showManual ? "恢复自动识别" : "手动输入"}
                  </button>
                </div>
                {showManual && (
                  <div className={styles.captcha}>
                    <label className={styles.control}>
                      <input
                        required
                        name="captcha"
                        aria-label="验证码"
                        placeholder="验证码"
                        value={captcha}
                        onChange={(e) => setCaptcha(e.target.value)}
                        autoComplete="off"
                      />
                    </label>
                    <button type="button" onClick={refreshCaptcha} aria-label="刷新验证码">
                      {captchaError ? (
                        "重新加载"
                      ) : (
                        // eslint-disable-next-line @next/next/no-img-element
                        <img
                          key={`${effectiveCaptchaKey}-${attemptId}`}
                          src={apiUrl(`/api/auth/captcha?t=${effectiveCaptchaKey}-${attemptId}`)}
                          alt="教务验证码"
                          onError={() => setCaptchaError(true)}
                        />
                      )}
                      <RefreshCw size={15} />
                    </button>
                  </div>
                )}
              </>
            ) : (
              <>
                <label className={styles.control}>
                  <KeyRound size={18} />
                  <input
                    required
                    name="jsessionid"
                    type="password"
                    autoComplete="off"
                    aria-label="JSESSIONID"
                    value={session}
                    placeholder="粘贴 JSESSIONID"
                    onChange={(e) => setSession(e.target.value)}
                  />
                </label>
                <label className={styles.control}>
                  <UserRound size={19} />
                  <input
                    name="studentNo"
                    inputMode="numeric"
                    autoComplete="off"
                    aria-label="会话学号"
                    value={sessionStudent}
                    placeholder="学号（选填）"
                    onChange={(e) => setSessionStudent(e.target.value)}
                  />
                </label>
                <p className={styles.sessionHelp}>仅使用本人的教务会话。无法自动识别时，请填写学号。</p>
              </>
            )}
            {showInvite && (
              <label className={styles.control}>
                <Gift size={18} />
                <input
                  name="inviteCode"
                  value={inviteCode}
                  aria-label="邀请码"
                  autoComplete="off"
                  placeholder="首次登录邀请码"
                  onChange={(e) => setInviteCode(e.target.value)}
                />
              </label>
            )}
            {error && (
              <p role="alert" className="notice error">
                {error}
              </p>
            )}
            <button className={`btn primary ${styles.login}`} type="submit" disabled={loading}>
              {loading ? (
                <>
                  <LoaderCircle className={styles.busy} size={18} />
                  正在登录…
                </>
              ) : (
                <>
                  登录
                  <ArrowRight size={18} />
                </>
              )}
            </button>
            <button
              type="button"
              className={styles.invite}
              aria-expanded={showInvite}
              onClick={() => setInviting(!showInvite)}
            >
              {showInvite ? "不使用邀请码" : "首次登录？填写邀请码"}
              <ChevronDown size={15} />
            </button>
          </fieldset>
        </form>
      </section>
      <footer className={styles.footer}>
        <ShieldCheck size={16} />
        登录凭据加密存储
      </footer>
    </main>
  );
}

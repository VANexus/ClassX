"use client";

import {
  BookOpen,
  CalendarRange,
  ChevronDown,
  CircleUserRound,
  GraduationCap,
  Link2,
  ListChecks,
  LogOut,
  Settings2,
} from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useRef, useState, useTransition } from "react";
import { logoutAction } from "@/app/actions/auth";
import { useAppSession } from "./AppSessionProvider";
import { Appearance } from "./Appearance";
import styles from "./NavShell.module.css";

const items = [
  { href: "/", label: "任务中心", icon: ListChecks },
  { href: "/plan", label: "学业方案", icon: GraduationCap },
  { href: "/courses", label: "选课工作台", icon: CalendarRange },
  { href: "/connect", label: "教务连接", icon: Link2 },
  { href: "/admin", label: "管理中心", icon: Settings2, matchPrefix: "/admin" },
];

export function Brand() {
  return (
    <span className={styles.brand}>
      <BookOpen size={25} strokeWidth={2.2} aria-hidden />
      SOCL-X
    </span>
  );
}

export function NavShell({
  username,
  role,
  engineOk,
  jwxtStatus,
}: {
  username?: string;
  role?: string;
  engineOk?: boolean;
  jwxtStatus?: string;
}) {
  const session = useAppSession();
  const displayName = username ?? session.user?.username;
  const displayRole = role ?? session.user?.role;
  const displayEngine = engineOk ?? session.engineOk;
  const displayJwxt = jwxtStatus ?? session.jwxtStatus?.status;
  const pathname = usePathname();
  const menu = useRef<HTMLDetailsElement>(null);
  const [leaving, startLeaving] = useTransition();
  const [failed, setFailed] = useState(false);
  const [nowMs] = useState(() => Date.now());
  const connected = displayJwxt === "active";
  const status = connected
    ? "教务已连接"
    : displayJwxt === "rebind_required"
      ? "需重新绑定教务"
      : displayJwxt === "expired"
        ? "教务登录已过期"
        : displayJwxt
          ? "教务未连接"
          : "正在检查教务连接";

  useEffect(() => {
    function close(event: Event) {
      if (menu.current && !menu.current.contains(event.target as Node)) {
        menu.current.open = false;
      }
    }
    document.addEventListener("pointerdown", close);
    document.addEventListener("focusin", close);
    return () => {
      document.removeEventListener("pointerdown", close);
      document.removeEventListener("focusin", close);
    };
  }, []);

  function logout() {
    setFailed(false);
    startLeaving(async () => {
      try {
        await logoutAction();
      } catch {
        setFailed(true);
      }
    });
  }

  const links = items
    .filter((item) => !item.href.startsWith("/admin") || displayRole === "admin")
    .map(({ href, label, icon: Icon, matchPrefix }) => {
      const current = matchPrefix ? pathname.startsWith(matchPrefix) : pathname === href;
      return (
        <Link key={href} href={href} aria-current={current ? "page" : undefined}>
          <Icon size={18} strokeWidth={1.9} aria-hidden />
          {label}
        </Link>
      );
    });

  return (
    <>
      <header className={styles.bar}>
        <div className={styles.inner}>
          <Link href="/" aria-label="SOCL-X 任务中心">
            <Brand />
          </Link>
          <nav className={styles.nav} aria-label="主导航">
            {links}
          </nav>
          <div className={styles.tools}>
            <Appearance />
            <details
              ref={menu}
              className={styles.account}
              onKeyDown={(e) => {
                if (e.key === "Escape" && menu.current?.open) {
                  menu.current.open = false;
                  menu.current.querySelector("summary")?.focus();
                }
              }}
            >
              <summary title="账户与连接状态" aria-label="账户与连接状态">
                <CircleUserRound size={26} strokeWidth={1.6} />
                <span className={styles.dot} data-online={connected} />
                <ChevronDown size={14} />
              </summary>
              <div className={styles.pop}>
                <strong>{displayName || "我的账户"}</strong>
                <p>{displayRole === "admin" ? "管理员" : "学生"}</p>
                <Link href="/connect">
                  <i data-online={connected} />
                  {status}
                </Link>
                <p>
                  <i data-online={displayEngine} />
                  {displayEngine
                    ? "执行引擎在线"
                    : displayEngine === false
                      ? "执行引擎未就绪"
                      : "正在检测引擎…"}
                </p>
                <button type="button" onClick={logout} disabled={leaving}>
                  <LogOut size={16} />
                  {leaving ? "正在退出…" : "退出登录"}
                </button>
                {failed && <p role="alert">退出失败，请重试。</p>}
              </div>
            </details>
          </div>
        </div>
      </header>
      {(() => {
        const gs = session.settings;
        if (!gs) return null;
        const showAnnouncement =
          Boolean(gs.announcementText?.trim()) &&
          (!gs.announcementExpiresAt || gs.announcementExpiresAt > nowMs);
        const showFlags = Boolean(gs.dispatchPaused || gs.maintenanceMode);
        if (!showAnnouncement && !showFlags) return null;
        const levelColor =
          gs.announcementLevel === "critical"
            ? { bg: "rgba(220,38,38,0.12)", fg: "#991b1b", border: "rgba(220,38,38,0.32)" }
            : gs.announcementLevel === "warning"
              ? { bg: "rgba(217,119,6,0.12)", fg: "#92400e", border: "rgba(217,119,6,0.32)" }
              : { bg: "rgba(15,118,110,0.10)", fg: "var(--accent-ink)", border: "rgba(15,118,110,0.28)" };
        return (
          <div style={{ maxWidth: 1280, margin: "10px auto 0", padding: "0 20px", display: "grid", gap: 6 }}>
            {showFlags && (
              <div
                role="status"
                style={{
                  fontSize: 12.5,
                  fontWeight: 600,
                  padding: "7px 14px",
                  borderRadius: 10,
                  background: "rgba(217,119,6,0.12)",
                  color: "#92400e",
                  border: "1px solid rgba(217,119,6,0.32)",
                }}
              >
                {gs.maintenanceMode && "系统当前处于维护只读模式（普通用户暂不可修改任务/偏好/教务绑定）。 "}
                {gs.dispatchPaused && "全站自动开抢与捡漏巡检已临时暂停（熔断保护中）。"}
              </div>
            )}
            {showAnnouncement && (
              <div
                role="status"
                style={{
                  fontSize: 13,
                  padding: "8px 14px",
                  borderRadius: 10,
                  background: levelColor.bg,
                  color: levelColor.fg,
                  border: `1px solid ${levelColor.border}`,
                }}
              >
                {gs.announcementText}
              </div>
            )}
          </div>
        );
      })()}
      <nav className={styles.mobile} aria-label="移动导航">
        {links}
      </nav>
    </>
  );
}

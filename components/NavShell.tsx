"use client";

import { BookOpen, CalendarRange, ChevronDown, CircleUserRound, Link2, ListChecks, LogOut, Settings2 } from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { apiFetch } from "@/lib/api";
import { Appearance } from "./Appearance";
import styles from "./NavShell.module.css";

const items = [
  { href: "/", label: "任务中心", icon: ListChecks },
  { href: "/courses", label: "选课工作台", icon: CalendarRange },
  { href: "/connect", label: "教务连接", icon: Link2 },
  { href: "/admin", label: "管理中心", icon: Settings2 },
];

export function Brand() {
  return <span className={styles.brand}><BookOpen size={25} strokeWidth={2.2} aria-hidden />XClass</span>;
}

export function NavShell({ username, role, engineOk, jwxtStatus }: {
  username?: string; role?: string; engineOk?: boolean; jwxtStatus?: string;
}) {
  const pathname = usePathname();
  const router = useRouter();
  const menu = useRef<HTMLDetailsElement>(null);
  const [leaving, setLeaving] = useState(false);
  const [failed, setFailed] = useState(false);
  const connected = jwxtStatus === "active";
  const status = connected ? "教务已连接" : jwxtStatus === "expired" ? "教务登录已过期" : jwxtStatus ? "教务未连接" : "正在检查教务连接";

  useEffect(() => {
    function close(event: Event) {
      if (menu.current && !menu.current.contains(event.target as Node)) menu.current.open = false;
    }
    document.addEventListener("pointerdown", close);
    document.addEventListener("focusin", close);
    return () => {
      document.removeEventListener("pointerdown", close);
      document.removeEventListener("focusin", close);
    };
  }, []);

  async function logout() {
    setLeaving(true);
    setFailed(false);
    try {
      await apiFetch("/api/auth/logout", { method: "POST" });
      router.replace("/login");
    } catch (err) {
      if ((err as {status?:number}).status === 401) router.replace("/login");
      else { setFailed(true); setLeaving(false); }
    }
  }

  // Keep mobile navigation out of the blurred header's containing block.
  const links = items.filter(item => item.href !== "/admin" || role === "admin").map(({ href, label, icon: Icon }) => (
    <Link key={href} href={href} aria-current={pathname === href ? "page" : undefined}>
      <Icon size={18} strokeWidth={1.9} aria-hidden />{label}
    </Link>
  ));
  return (
    <>
      <header className={styles.bar}>
        <div className={styles.inner}>
          <Link href="/" aria-label="XClass 任务中心"><Brand /></Link>
          <nav className={styles.nav} aria-label="主导航">{links}</nav>
          <div className={styles.tools}>
            <Appearance />
            <details ref={menu} className={styles.account} onKeyDown={e => {
              if (e.key === "Escape" && menu.current?.open) {
                menu.current.open = false;
                menu.current.querySelector("summary")?.focus();
              }
            }}>
              <summary title="账户与连接状态" aria-label="账户与连接状态">
                <CircleUserRound size={26} strokeWidth={1.6} />
                <span className={styles.dot} data-online={connected} />
                <ChevronDown size={14} />
              </summary>
              <div className={styles.pop}>
                <strong>{username || "我的账户"}</strong>
                <p>{role === "admin" ? "管理员" : "学生"}</p>
                <Link href="/connect"><i data-online={connected} />{status}</Link>
                <p><i data-online={engineOk} />{engineOk ? "执行引擎在线" : "执行引擎未就绪"}</p>
                <button type="button" onClick={logout} disabled={leaving}><LogOut size={16} />{leaving ? "正在退出…" : "退出登录"}</button>
                {failed && <p role="alert">退出失败，请重试。</p>}
              </div>
            </details>
          </div>
        </div>
      </header>
      <nav className={styles.mobile} aria-label="移动导航">{links}</nav>
    </>
  );
}

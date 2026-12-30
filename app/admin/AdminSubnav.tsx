"use client";

import {
  Activity,
  FileClock,
  GraduationCap,
  LayoutDashboard,
  ShieldAlert,
  SlidersHorizontal,
  Tags,
  Ticket,
  Users,
} from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";

const adminNav = [
  { href: "/admin", label: "总览", icon: LayoutDashboard, exact: true },
  { href: "/admin/schedule", label: "全局与公告", icon: SlidersHorizontal, exact: false },
  { href: "/admin/jobs", label: "任务监控", icon: Activity, exact: false },
  { href: "/admin/curriculum", label: "培养方案", icon: GraduationCap, exact: false },
  { href: "/admin/reputation", label: "口碑 CMS", icon: ShieldAlert, exact: false },
  { href: "/admin/aliases", label: "别名映射", icon: Tags, exact: false },
  { href: "/admin/invites", label: "邀请码", icon: Ticket, exact: false },
  { href: "/admin/users", label: "用户管理", icon: Users, exact: false },
  { href: "/admin/audit", label: "审计日志", icon: FileClock, exact: false },
];

export function AdminSubnav() {
  const pathname = usePathname();
  return (
    <nav
      aria-label="管理子菜单"
      className="glass-panel"
      style={{
        display: "flex",
        flexWrap: "wrap",
        gap: 6,
        padding: 8,
        borderRadius: 16,
        marginBottom: 20,
      }}
    >
      {adminNav.map(({ href, label, icon: Icon, exact }) => {
        const active = exact ? pathname === href : pathname.startsWith(href);
        return (
          <Link
            key={href}
            href={href}
            className={active ? "btn small primary" : "btn small quiet"}
            aria-current={active ? "page" : undefined}
          >
            <Icon size={15} />
            {label}
          </Link>
        );
      })}
    </nav>
  );
}

import {
  KeyRound,
  ShieldAlert,
  SlidersHorizontal,
  Tags,
  Ticket,
  Users,
} from "lucide-react";
import Link from "next/link";
import { redirect } from "next/navigation";
import { Suspense } from "react";
import { NavShell } from "@/components/NavShell";
import { getSessionBundle } from "@/lib/server/data";
import styles from "./admin.module.css";

const adminNav = [
  { href: "/admin/schedule", label: "全局设置", icon: SlidersHorizontal },
  { href: "/admin/reputation", label: "口碑 CMS", icon: ShieldAlert },
  { href: "/admin/aliases", label: "别名映射", icon: Tags },
  { href: "/admin/invites", label: "邀请码", icon: Ticket },
  { href: "/admin/users", label: "用户管理", icon: Users },
];

async function AdminGuard({ children }: { children: React.ReactNode }) {
  const session = await getSessionBundle();
  if (!session) redirect("/login");
  if (session.user.role !== "admin") redirect("/");
  return <>{children}</>;
}

export default function AdminLayout({ children }: { children: React.ReactNode }) {
  return (
    <>
      <NavShell />
      <main className="workspace">
        <div className="page-heading">
          <div>
            <h1>管理中心</h1>
            <p>维护选课轮次、密文红黑榜 CMS、别名映射、邀请码与用户权限。</p>
          </div>
          <span
            style={{
              display: "inline-flex",
              alignItems: "center",
              gap: 6,
              fontSize: 12.5,
              color: "var(--accent-ink)",
              background: "var(--accent-soft)",
              padding: "6px 12px",
              borderRadius: 999,
              fontWeight: 600,
            }}
          >
            <KeyRound size={14} />口碑库全密文落盘
          </span>
        </div>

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
          {adminNav.map(({ href, label, icon: Icon }) => (
            <Link key={href} href={href} className="btn small quiet">
              <Icon size={15} />
              {label}
            </Link>
          ))}
        </nav>

        <Suspense
          fallback={
            <section className="glass-panel" style={{ padding: 28 }}>
              <p className="muted">正在校验管理员权限…</p>
            </section>
          }
        >
          <AdminGuard>
            <div className={styles.layout}>{children}</div>
          </AdminGuard>
        </Suspense>
      </main>
    </>
  );
}

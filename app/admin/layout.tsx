import { KeyRound } from "lucide-react";
import { redirect } from "next/navigation";
import { Suspense } from "react";
import { NavShell } from "@/components/NavShell";
import { getSessionBundle } from "@/lib/server/data";
import { AdminSubnav } from "./AdminSubnav";
import styles from "./admin.module.css";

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
            <p>全站总览、轮次与风控开关、跨用户任务监控、培养方案缓存、密文红黑榜 CMS 与统一审计。</p>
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

        <Suspense fallback={<div className="glass-panel" style={{ height: 48, marginBottom: 20, borderRadius: 16 }} />}>
          <AdminSubnav />
        </Suspense>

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

import { Suspense } from "react";
import { getAdminOverview } from "@/lib/server/data";
import { AdminOverviewClient } from "./AdminOverviewClient";

async function OverviewLoader() {
  const overview = await getAdminOverview();
  return <AdminOverviewClient initialOverview={overview} />;
}

export default function AdminOverviewPage() {
  return (
    <Suspense
      fallback={
        <section className="glass-panel" style={{ padding: 24 }}>
          <p className="muted">正在加载管理中心总览…</p>
        </section>
      }
    >
      <OverviewLoader />
    </Suspense>
  );
}

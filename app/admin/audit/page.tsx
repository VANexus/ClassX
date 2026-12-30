import { Suspense } from "react";
import { getAdminAudit } from "@/lib/server/data";
import { AuditClient } from "./AuditClient";

async function AuditLoader() {
  const data = await getAdminAudit({ limit: 150, offset: 0 });
  return <AuditClient initialLogs={data.logs ?? []} initialTotal={data.total ?? 0} />;
}

export default function AdminAuditPage() {
  return (
    <Suspense
      fallback={
        <section className="glass-panel" style={{ padding: 24 }}>
          <p className="muted">正在加载全站审计日志…</p>
        </section>
      }
    >
      <AuditLoader />
    </Suspense>
  );
}

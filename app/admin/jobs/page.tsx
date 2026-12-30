import { Suspense } from "react";
import { getAdminJobs } from "@/lib/server/data";
import { JobsAdminClient } from "./JobsAdminClient";

async function JobsLoader() {
  const data = await getAdminJobs({ limit: 100, offset: 0 });
  return <JobsAdminClient initialJobs={data.jobs ?? []} initialTotal={data.total ?? 0} />;
}

export default function AdminJobsPage() {
  return (
    <Suspense
      fallback={
        <section className="glass-panel" style={{ padding: 24 }}>
          <p className="muted">正在加载全局任务监控台…</p>
        </section>
      }
    >
      <JobsLoader />
    </Suspense>
  );
}

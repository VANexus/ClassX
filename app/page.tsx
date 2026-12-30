import { redirect } from "next/navigation";
import { Suspense } from "react";
import { NavShell } from "@/components/NavShell";
import { getJobsList, getSessionBundle } from "@/lib/server/data";
import { JobsDashboardClient } from "./JobsDashboardClient";

async function DashboardContent() {
  const [session, jobs] = await Promise.all([
    getSessionBundle(),
    getJobsList(true).catch(() => []),
  ]);
  if (!session) redirect("/login");
  return (
    <JobsDashboardClient
      initialJobs={jobs}
      initialSettings={session.settings}
      initialJwxtStatus={session.jwxtStatus}
    />
  );
}

export default function TerminalPage() {
  return (
    <>
      <NavShell />
      <Suspense
        fallback={
          <main className="workspace">
            <div className="glass-panel" style={{ padding: 28 }}>
              <p className="muted">正在加载任务中心…</p>
            </div>
          </main>
        }
      >
        <DashboardContent />
      </Suspense>
    </>
  );
}

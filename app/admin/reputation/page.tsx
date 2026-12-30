import { Suspense } from "react";
import {
  getAdminReputationAudit,
  getAdminReputationGaps,
  getAdminReputationPage,
} from "@/lib/server/data";
import { ReputationCmsClient } from "./ReputationCmsClient";

async function ReputationContent({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const sp = await searchParams;
  const str = (k: string, def = "") => (typeof sp[k] === "string" ? sp[k] : def);
  const query = {
    q: str("q"),
    tier: str("tier", "all"),
    status: str("status", "all"),
    campus: str("campus", "all"),
    board: str("board", "all"),
    manualOnly: str("manualOnly") === "true",
  };
  const page = Number(str("page", "1")) || 1;
  const [data, logs, gaps] = await Promise.all([
    getAdminReputationPage({ ...query, page, pageSize: 25 }),
    getAdminReputationAudit(60),
    getAdminReputationGaps().catch(() => null),
  ]);

  return (
    <ReputationCmsClient
      initialItems={data.items}
      initialTotal={data.total}
      initialPage={data.page}
      initialPageSize={data.pageSize}
      initialBoards={data.boards ?? []}
      initialCampuses={data.campuses ?? []}
      initialStats={data.stats}
      initialLogs={logs}
      initialGaps={gaps}
      initialDegraded={data.degraded}
      initialQuery={query}
    />
  );
}

export default function AdminReputationPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  return (
    <Suspense fallback={<section className="glass-panel" style={{ padding: 24 }}><p className="muted">正在解密口碑 CMS…</p></section>}>
      <ReputationContent searchParams={searchParams} />
    </Suspense>
  );
}

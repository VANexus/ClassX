import { Suspense } from "react";
import { getAdminCurriculum } from "@/lib/server/data";
import { CurriculumAdminClient } from "./CurriculumAdminClient";

async function CurriculumLoader() {
  const data = await getAdminCurriculum();
  return <CurriculumAdminClient initialData={data} />;
}

export default function AdminCurriculumPage() {
  return (
    <Suspense
      fallback={
        <section className="glass-panel" style={{ padding: 24 }}>
          <p className="muted">正在加载培养方案缓存中心…</p>
        </section>
      }
    >
      <CurriculumLoader />
    </Suspense>
  );
}

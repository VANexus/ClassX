import { redirect } from "next/navigation";
import { Suspense } from "react";
import { NavShell } from "@/components/NavShell";
import { getCurriculumPlan, getSessionBundle } from "@/lib/server/data";
import { PlanClient } from "./PlanClient";

async function PlanContent() {
  const session = await getSessionBundle();
  if (!session) redirect("/login");
  const { diagnostic, prefs, error } = await getCurriculumPlan(session.user.id);
  return (
    <PlanClient
      initialDiagnostic={diagnostic}
      initialPrefs={prefs}
      initialError={error}
    />
  );
}

export default function PlanPage() {
  return (
    <>
      <NavShell />
      <main className="workspace">
        <div className="page-heading">
          <div>
            <h1>学业与培养方案</h1>
            <p>三源合一诊断模块缺口与历史欠账，长周期缓存留档，不频繁打教务。</p>
          </div>
        </div>
        <Suspense
          fallback={
            <section className="glass-panel" style={{ padding: 28 }}>
              <p className="muted">正在加载培养方案与缓存快照…</p>
            </section>
          }
        >
          <PlanContent />
        </Suspense>
      </main>
    </>
  );
}

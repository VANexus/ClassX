import { redirect } from "next/navigation";
import { Suspense } from "react";
import { NavShell } from "@/components/NavShell";
import { getCoursesWithSignals, getSessionBundle } from "@/lib/server/data";
import { CoursesClient } from "./CoursesClient";
import styles from "./courses.module.css";

async function CoursesContent() {
  const session = await getSessionBundle();
  if (!session) redirect("/login");
  const { courses, syncedAt, hasPlan, reputationDegraded } = await getCoursesWithSignals();
  return (
    <CoursesClient
      initialCourses={courses}
      initialSyncedAt={syncedAt}
      initialHasPlan={hasPlan}
      initialReputationDegraded={reputationDegraded}
    />
  );
}

export default function CoursesPage() {
  return (
    <div className={styles.page}>
      <NavShell />
      <Suspense
        fallback={
          <main className={`workspace ${styles.workspace}`}>
            <div className="glass-panel" style={{ padding: 28 }}>
              <p className="muted">正在加载全校课程与口碑信号…</p>
            </div>
          </main>
        }
      >
        <CoursesContent />
      </Suspense>
    </div>
  );
}

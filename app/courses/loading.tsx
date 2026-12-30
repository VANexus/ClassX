import { NavShell } from "@/components/NavShell";
import styles from "./courses.module.css";

export default function CoursesLoading() {
  return (
    <div className={styles.page}>
      <NavShell />
      <main className={`workspace ${styles.workspace}`}>
        <div className="glass-panel" style={{ padding: 28 }}>
          <p className="muted">正在准备选课工作台…</p>
        </div>
      </main>
    </div>
  );
}

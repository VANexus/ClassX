import { NavShell } from "@/components/NavShell";

export default function PlanLoading() {
  return (
    <>
      <NavShell />
      <main className="workspace">
        <div className="page-heading">
          <div>
            <h1>学业与培养方案</h1>
            <p>正在读取培养方案与学业进度快照…</p>
          </div>
        </div>
        <section className="glass-panel" style={{ padding: 28 }}>
          <p className="muted">加载中…</p>
        </section>
      </main>
    </>
  );
}

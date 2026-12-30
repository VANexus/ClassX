import { NavShell } from "@/components/NavShell";

export default function RootLoading() {
  return (
    <>
      <NavShell />
      <main className="workspace">
        <div className="glass-panel" style={{ padding: 28 }}>
          <p className="muted">正在加载…</p>
        </div>
      </main>
    </>
  );
}

import { redirect } from "next/navigation";
import { Suspense } from "react";
import { NavShell } from "@/components/NavShell";
import { getSessionBundle } from "@/lib/server/data";
import { ConnectClient } from "./ConnectClient";

async function ConnectContent() {
  const session = await getSessionBundle();
  if (!session) redirect("/login");
  return <ConnectClient initialStatus={session.jwxtStatus} />;
}

export default function ConnectPage() {
  return (
    <>
      <NavShell />
      <Suspense
        fallback={
          <main className="workspace">
            <div className="glass-panel" style={{ padding: 28 }}>
              <p className="muted">正在读取教务连接状态…</p>
            </div>
          </main>
        }
      >
        <ConnectContent />
      </Suspense>
    </>
  );
}

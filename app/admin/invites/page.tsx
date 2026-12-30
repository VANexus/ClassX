import { Suspense } from "react";
import { getAdminInvites } from "@/lib/server/data";
import { InvitesClient } from "./InvitesClient";

async function InvitesContent() {
  const invites = await getAdminInvites();
  return <InvitesClient initialInvites={invites} />;
}

export default function AdminInvitesPage() {
  return (
    <Suspense fallback={<section className="glass-panel" style={{ padding: 24 }}><p className="muted">正在加载邀请码…</p></section>}>
      <InvitesContent />
    </Suspense>
  );
}

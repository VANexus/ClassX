import { Suspense } from "react";
import { getAdminUsers } from "@/lib/server/data";
import { UsersClient } from "./UsersClient";

async function UsersContent() {
  const users = await getAdminUsers();
  return <UsersClient initialUsers={users} />;
}

export default function AdminUsersPage() {
  return (
    <Suspense fallback={<section className="glass-panel" style={{ padding: 24 }}><p className="muted">正在加载用户列表…</p></section>}>
      <UsersContent />
    </Suspense>
  );
}

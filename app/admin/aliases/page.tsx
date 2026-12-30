import { Suspense } from "react";
import { getAdminAliases } from "@/lib/server/data";
import { AliasesClient } from "./AliasesClient";

async function AliasesContent() {
  const aliases = await getAdminAliases();
  return <AliasesClient initialAliases={aliases} />;
}

export default function AdminAliasesPage() {
  return (
    <Suspense fallback={<section className="glass-panel" style={{ padding: 24 }}><p className="muted">正在加载别名映射…</p></section>}>
      <AliasesContent />
    </Suspense>
  );
}

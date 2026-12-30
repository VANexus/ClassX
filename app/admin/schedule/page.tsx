import { Suspense } from "react";
import { getAdminScheduleData } from "@/lib/server/data";
import { ScheduleClient } from "./ScheduleClient";

async function ScheduleContent() {
  const { settings, ready } = await getAdminScheduleData();
  return <ScheduleClient initialSettings={settings} initialReady={ready} />;
}

export default function AdminSchedulePage() {
  return (
    <Suspense fallback={<section className="glass-panel" style={{ padding: 24 }}><p className="muted">正在读取全局设置…</p></section>}>
      <ScheduleContent />
    </Suspense>
  );
}

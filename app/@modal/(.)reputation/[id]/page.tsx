import { Suspense } from "react";
import { ReputationDetailView } from "@/components/ReputationDetailView";
import { ReputationModalShell } from "@/components/ReputationModalShell";
import { getReputationDetail } from "@/lib/server/data";

async function ModalContent({ id }: { id: string }) {
  const { detail, error } = await getReputationDetail(id);
  if (!detail) {
    return (
      <ReputationModalShell title="口碑详情">
        <p className="notice error">{error || "未找到该口碑记录或已被隐藏。"}</p>
      </ReputationModalShell>
    );
  }
  return (
    <ReputationModalShell
      title={detail.payload.courseName}
      subtitle={`任课教师：${detail.payload.teacherName || "未注明"}`}
    >
      <ReputationDetailView detail={detail} />
    </ReputationModalShell>
  );
}

export default async function InterceptedReputationPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return (
    <Suspense
      fallback={
        <ReputationModalShell title="正在解密口碑详情…">
          <p className="muted">请稍候…</p>
        </ReputationModalShell>
      }
    >
      <ModalContent id={id} />
    </Suspense>
  );
}

import { ArrowLeft } from "lucide-react";
import Link from "next/link";
import { Suspense } from "react";
import { NavShell } from "@/components/NavShell";
import { ReputationDetailView } from "@/components/ReputationDetailView";
import styles from "@/components/reputation.module.css";
import { getReputationDetail } from "@/lib/server/data";

async function DetailBody({ id }: { id: string }) {
  const { detail, error } = await getReputationDetail(id);
  if (!detail) {
    return (
      <section className={`glass-panel ${styles.standaloneCard}`}>
        <p className="notice error">{error || "未找到该口碑记录或已被隐藏。"}</p>
        <div style={{ marginTop: 16 }}>
          <Link className="btn" href="/courses">
            <ArrowLeft size={16} />返回选课工作台
          </Link>
        </div>
      </section>
    );
  }
  return (
    <section className={`glass-panel ${styles.standaloneCard}`}>
      <div className={styles.header}>
        <div className={styles.titleBlock}>
          <h1 style={{ fontSize: 24, margin: 0 }}>{detail.payload.courseName}</h1>
          <p className={styles.subtitle}>任课教师：{detail.payload.teacherName || "未注明"}</p>
        </div>
        <Link className="btn small" href="/courses">
          <ArrowLeft size={15} />返回选课
        </Link>
      </div>
      <ReputationDetailView detail={detail} />
    </section>
  );
}

export default async function ReputationDetailPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return (
    <>
      <NavShell />
      <main className="workspace">
        <Suspense
          fallback={
            <section className={`glass-panel ${styles.standaloneCard}`}>
              <p className="muted">正在加载口碑详情…</p>
            </section>
          }
        >
          <DetailBody id={id} />
        </Suspense>
      </main>
    </>
  );
}

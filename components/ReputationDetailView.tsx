import { AlertTriangle, CheckCircle2, Info, ShieldAlert } from "lucide-react";
import type { ReputationDetail } from "@/lib/types";
import styles from "./reputation.module.css";

const tierLabel: Record<ReputationDetail["tier"], string> = {
  red: "红榜推荐",
  neutral: "中性稳妥",
  black: "黑榜避雷",
  unrated: "暂无评分",
};

export function ReputationDetailView({ detail }: { detail: ReputationDetail }) {
  const { payload } = detail;
  const Icon =
    detail.tier === "red"
      ? CheckCircle2
      : detail.tier === "black"
        ? ShieldAlert
        : detail.tier === "neutral"
          ? AlertTriangle
          : Info;

  return (
    <div>
      <div className={styles.scoreRow}>
        <span className={styles.tierBadge} data-tier={detail.tier}>
          <Icon size={15} aria-hidden />
          {tierLabel[detail.tier]}
          {payload.score !== null && payload.score !== undefined ? ` · ${payload.score.toFixed(1)}` : ""}
        </span>
        {detail.lowSample && (
          <span className={styles.metaChip}>低样本参考（谨慎决策）</span>
        )}
        {payload.campus && <span className={styles.metaChip}>{payload.campus}</span>}
        {payload.board && <span className={styles.metaChip}>{payload.board}</span>}
        {detail.otherTeacherCount ? (
          <span className={styles.metaChip}>该教师另有 {detail.otherTeacherCount} 门口碑记录</span>
        ) : null}
      </div>

      {detail.teacherBlackWarning && detail.tier !== "black" && (
        <div className={styles.warnBanner} role="alert">
          提醒：该教师在其他课程中存在避雷记录（评分 ≤ 2.5），建议核对考核与给分要求。
        </div>
      )}

      <div className={styles.grid}>
        <div className={styles.card}>
          <h3>考勤点名情况</h3>
          <p>{payload.attendance || "未注明"}</p>
        </div>
        <div className={styles.card}>
          <h3>考试与考核方式</h3>
          <p>{payload.examMode || "未注明"}</p>
        </div>
        <div className={styles.card}>
          <h3>平时分与给分</h3>
          <p>{payload.grading || "未注明"}</p>
        </div>
      </div>

      {payload.statsSummary && (
        <div className={styles.reasonsBox}>
          <h3>评价样本统计</h3>
          <p>{payload.statsSummary}</p>
        </div>
      )}

      <div className={styles.reasonsBox}>
        <h3>好评 / 差评要点</h3>
        <p>{payload.reasons || "暂无详细文字评价"}</p>
      </div>

      {payload.notes && (
        <div className={styles.reasonsBox}>
          <h3>备注说明</h3>
          <p>{payload.notes}</p>
        </div>
      )}

      <div className={styles.footerNote}>
        <span>数据已在服务端全密文存储于 MongoDB，按需解密单条下发。</span>
        <span>更新时间：{new Date(detail.updatedAt).toLocaleDateString("zh-CN")}</span>
      </div>
    </div>
  );
}

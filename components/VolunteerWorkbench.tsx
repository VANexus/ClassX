"use client";

import {
  closestCenter,
  DndContext,
  type DragEndEvent,
  KeyboardSensor,
  PointerSensor,
  useSensor,
  useSensors,
} from "@dnd-kit/core";
import {
  arrayMove,
  SortableContext,
  sortableKeyboardCoordinates,
  useSortable,
  verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { useEffect, useRef, useState } from "react";
import {
  AlertTriangle, ArrowRight, CalendarClock, Check, ChevronDown, ChevronUp,
  GripVertical, Layers, Pencil, Trash2, X,
} from "lucide-react";
import type { ConflictPair, EnrolledCourse, GlobalSettings } from "@/lib/types";
import { campusTime, scheduleName, scheduleNote } from "@/lib/round";
import { parseCredits } from "@/lib/schedule";
import { canSubmitScheduledAction } from "@/lib/sessionState";
import type { VolunteerItem } from "./WeeklyTimetable";
import styles from "./VolunteerWorkbench.module.css";

type Props = {
  ticket: VolunteerItem[];
  setTicket: React.Dispatch<React.SetStateAction<VolunteerItem[]>>;
  enrolled: EnrolledCourse[];
  conflicts: ConflictPair[];
  settings: GlobalSettings | null;
  jobName: string;
  setJobName: (v: string) => void;
  editingDraftId?: string;
  mode: "scheduled" | "watch";
  setMode: (m: "scheduled" | "watch") => void;
  watchPolicy: "single_shot" | "continuous";
  setWatchPolicy: (p: "single_shot" | "continuous") => void;
  fallbackOnConflict: boolean;
  setFallbackOnConflict: (v: boolean) => void;
  watchIntervalMs: number;
  setWatchIntervalMs: (v: number) => void;
  busy: boolean;
  alreadySelected: boolean;
  saveError: string;
  clearError: () => void;
  onSave: (armNow: boolean) => Promise<boolean>;
  onTimetable: () => void;
  onBrowse: () => void;
};

const groupName = (item: VolunteerItem) => item.groupKey.trim() || item.courseName;
const timeText = (item: VolunteerItem) => item.scheduleRaw.replace(/<br\s*\/?>|[\r\n]+/gi, " / ") || "时间待定";

function Choice({ item, rank, index, total, setTicket }: {
  item: VolunteerItem;
  rank: number;
  index: number;
  total: number;
  setTicket: Props["setTicket"];
}) {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({ id: item.classId });
  const [editing, setEditing] = useState(false);
  const move = (offset: number) => setTicket(items => arrayMove(items, index, index + offset));
  const label = `${item.courseName} · ${item.teacher}`;
  return (
    <div ref={setNodeRef} className={styles.item} data-dragging={isDragging}
      style={{ transform: CSS.Transform.toString(transform), transition }}>
      <button type="button" {...attributes} {...listeners} className={styles.handle} aria-label={`拖动排序 · ${label}`}>
        <GripVertical size={18} />
      </button>
      <div className={styles.content}>
        <div className={styles.title}><span data-first={rank === 1}>{rank === 1 ? "首选" : `备选 ${rank-1}`}</span>
          <strong>{item.courseName}</strong>
        </div>
        <p>{[item.teacher, item.campus, timeText(item)].filter(Boolean).join(" · ")}</p>
        {editing ? <div className={styles.edit}>
          <input className="field" aria-label={`志愿组 · ${label}`} value={item.groupKey} placeholder={item.courseName}
            onChange={e => setTicket(items => items.map(it => it.classId === item.classId ? { ...it, groupKey: e.target.value } : it))}
            onKeyDown={e => { if (e.key === "Enter" && !e.nativeEvent.isComposing) setEditing(false); }} />
          <button type="button" onClick={() => setEditing(false)}>完成</button>
        </div> :
        <button className={styles.group} type="button" onClick={() => setEditing(true)} aria-label={`编辑志愿组 · ${label}`}>
          <Pencil size={12} /><span>分组 · {groupName(item)}</span>
        </button>}
      </div>
      <div className={styles.moves}>
        <button type="button" aria-label={`上移 · ${label}`} title="上移" onClick={() => move(-1)} disabled={index === 0}><ChevronUp size={17} /></button>
        <button type="button" aria-label={`下移 · ${label}`} title="下移" onClick={() => move(1)} disabled={index === total-1}><ChevronDown size={17} /></button>
        <button type="button" aria-label={`移除志愿 · ${label}`} title="移除志愿" onClick={() => setTicket(items => items.filter(it => it.classId !== item.classId))}><Trash2 size={16} /></button>
      </div>
    </div>
  );
}

function Conflicts({ pairs }: { pairs: ConflictPair[] }) {
  if (!pairs.length) return null;
  return (
    <div className={styles.conflicts}>
      <strong><AlertTriangle size={15} />发现 {pairs.length} 处时间冲突</strong>
      {pairs.map((pair, i) => <p key={i}>{pair.aName} 与 {pair.bName} · {pair.reason}</p>)}
    </div>
  );
}

export function VolunteerWorkbench({
  ticket, setTicket, enrolled, conflicts, settings, jobName, setJobName, editingDraftId, mode, setMode,
  watchPolicy, setWatchPolicy, fallbackOnConflict, setFallbackOnConflict, watchIntervalMs,
  setWatchIntervalMs, busy, alreadySelected, saveError, clearError, onSave, onTimetable, onBrowse,
}: Props) {
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 4 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );
  const dialog = useRef<HTMLDialogElement>(null);
  const [modalOpen, setModalOpen] = useState(false);
  const [checkedTime, setCheckedTime] = useState(0);
  const [clearing, setClearing] = useState(false);
  useEffect(() => {
    if (!modalOpen) return;
    const id = window.setInterval(() => setCheckedTime(Date.now()), 1000);
    return () => window.clearInterval(id);
  }, [modalOpen]);
  const handleDragEnd = ({ active, over }: DragEndEvent) => {
    if (!over || active.id === over.id) return;
    setTicket(items => {
      const from = items.findIndex(i => i.classId === active.id);
      const to = items.findIndex(i => i.classId === over.id);
      return from < 0 || to < 0 ? items : arrayMove(items, from, to);
    });
  };

  const ranks = new Map<string, number>();
  const positions = ticket.map(item => {
    const key = groupName(item);
    const rank = (ranks.get(key) ?? 0) + 1;
    ranks.set(key, rank);
    return rank;
  });

  const enrolledCredits = enrolled.reduce((acc, c) => acc + (c.creditsNum ?? parseCredits(c.credits)), 0);
  const plannedCredits = ticket.reduce((acc, c, i) => acc + (positions[i] === 1 ? (c.creditsNum ?? parseCredits(c.credits)) : 0), 0);

  const scheduled = mode === "scheduled";
  const canSchedule = canSubmitScheduledAction(settings?.fireAt ?? 0, checkedTime, false);
  const invalidInterval = !scheduled && (!Number.isInteger(watchIntervalMs) || watchIntervalMs < 500 || watchIntervalMs > 60000);
  const disabled = busy || !ticket.length || alreadySelected || invalidInterval;
  const review = () => {
    setCheckedTime(Date.now());
    setClearing(false);
    clearError();
    setModalOpen(true);
    dialog.current?.showModal();
  };
  const submit = async (activate: boolean) => {
    const freshNow = Date.now();
    setCheckedTime(freshNow);
    const stillValid = canSubmitScheduledAction(settings?.fireAt ?? 0, freshNow, busy);
    if (disabled || (activate && scheduled && !stillValid)) return;
    if (await onSave(activate)) {
      setModalOpen(false);
      dialog.current?.close();
    }
  };

  return (
    <div className={styles.root}>
      <div className={styles.schedule}>
        <CalendarClock size={22} />
        <div>
          <div className={styles.scheduleLine}>
            <span>{settings ? scheduleName(settings) : ""}开抢时间</span>
            <strong>{settings ? campusTime(settings.fireAt) : "正在核对…"}</strong>
          </div>
          {settings && <p>{scheduleNote(settings)}</p>}
        </div>
      </div>

      {!ticket.length ? (
        <div className={styles.empty}>
          <Layers size={33} strokeWidth={1.55} />
          <h2>还没有加入志愿</h2>
          <p>在课程列表点「加入志愿」。同一门课的不同教学班会自动排为备选。</p>
          <button type="button" className={`btn primary ${styles.browse}`} onClick={onBrowse}>去找课</button>
          <button type="button" className={styles.link} onClick={onTimetable}>查看已选课表 <ArrowRight size={15} /></button>
        </div>
      ) : (
        <>
          <div className={styles.heading}>
            <h2>{ranks.size} 个志愿组 · {ticket.length} 个教学班</h2>
            {clearing ? <div>
              <button type="button" onClick={() => setClearing(false)}>取消</button>
              <button type="button" onClick={() => { setTicket([]); setClearing(false); }}>确认清空</button>
            </div> : <button type="button" onClick={() => setClearing(true)}>清空</button>}
          </div>
          <p className={styles.hint}>
            学分估算：已选 {enrolledCredits.toFixed(1)} · 本次首选 +{plannedCredits.toFixed(1)} · 预计 {(enrolledCredits + plannedCredits).toFixed(1)}
          </p>
          <p className={styles.hint}>拖动或用箭头调整顺序。同组按顺序选一门，不同组独立执行。</p>
          <DndContext id="course-preferences" sensors={sensors} collisionDetection={closestCenter} onDragEnd={handleDragEnd}>
            <SortableContext items={ticket.map(t => t.classId)} strategy={verticalListSortingStrategy}>
              <div className={styles.items}>
                {ticket.map((item, index) => <Choice key={item.classId} item={item} index={index}
                  rank={positions[index]} total={ticket.length} setTicket={setTicket} />)}
              </div>
            </SortableContext>
          </DndContext>
          <Conflicts pairs={conflicts} />
          {!conflicts.length && <p className={styles.safe}><Check size={15} />已识别的时段未发现冲突</p>}
          <button type="button" className={`btn primary ${styles.review}`} disabled={busy || alreadySelected} onClick={review}>
            核对任务 <ArrowRight size={16} />
          </button>
        </>
      )}

      <dialog ref={dialog} aria-labelledby="review-title" className={styles.dialog}
        onClose={() => setModalOpen(false)}
        onCancel={e => { if (busy) e.preventDefault(); }}>
        <div className={styles.reviewHead}>
          <h2 id="review-title">{editingDraftId ? "更新草稿任务" : "核对选课任务"}</h2>
          <button type="button" aria-label="返回修改志愿" onClick={() => dialog.current?.close()} disabled={busy}><X size={19} /></button>
        </div>
        <div className={styles.body}>
          <label>任务名称
            <input className="field" value={jobName} placeholder="本轮选课志愿" onChange={e => setJobName(e.target.value)} disabled={busy} />
          </label>
          <div className="segmented" role="group" aria-label="执行方式">
            <button type="button" data-active={scheduled} aria-pressed={scheduled} disabled={busy}
              onClick={() => {setMode("scheduled");clearError();}}>定时开抢</button>
            <button type="button" data-active={!scheduled} aria-pressed={!scheduled} disabled={busy}
              onClick={() => {setMode("watch");clearError();}}>余量捡漏</button>
          </div>
          {scheduled ? <p>
            {canSchedule ? `${scheduleName(settings!)} · 北京时间 ${campusTime(settings!.fireAt)} 自动提交。`
              : settings?.fireAt ? "开抢时间已过，当前只能保存草稿。" : "开抢时间待定。先保存草稿，公布后到任务中心启用。"}
          </p> : <>
            <label>检查间隔（毫秒，500–60000）
              <input type="number" className="field" min={500} max={60000} step={1} value={watchIntervalMs || ""} onChange={e => setWatchIntervalMs(Number(e.target.value))} disabled={busy} />
            </label>
            <div className="segmented" role="group" aria-label="捡漏策略">
              <button type="button" data-active={watchPolicy === "single_shot"} aria-pressed={watchPolicy === "single_shot"} disabled={busy}
                onClick={() => setWatchPolicy("single_shot")}>单次触发</button>
              <button type="button" data-active={watchPolicy === "continuous"} aria-pressed={watchPolicy === "continuous"} disabled={busy}
                onClick={() => setWatchPolicy("continuous")}>持续捡漏</button>
            </div>
            <p>{invalidInterval ? "请输入 500 到 60000 之间的整数。" : watchPolicy === "continuous" ? "触发后未成功的志愿组会自动重新进入捡漏。" : "启用后开始检查余量，首次发现名额后执行一次。"}</p>
          </>}
          <label className="flex items-center gap-2 text-sm">
            <input type="checkbox" checked={fallbackOnConflict} onChange={e => setFallbackOnConflict(e.target.checked)} disabled={busy} />
            首选时间冲突时自动尝试同组下一个备选（默认仅满员替补）
          </label>
          <div>
            <h3>{ranks.size} 个志愿组 · {ticket.length} 个教学班</h3>
            <ol className={styles.summary}>
              {ticket.map((item,i) => <li key={item.classId}>
                <strong>{item.courseName} · {item.teacher}</strong>
                <span>{groupName(item)}组 · {positions[i] === 1 ? "首选" : `备选 ${positions[i]-1}`} · {timeText(item)}</span>
                <span>{item.campus || "校区未标明"} · 教学班 {item.classId}</span>
              </li>)}
            </ol>
          </div>
          <Conflicts pairs={conflicts} />
          {alreadySelected && <div className="notice error" role="alert">志愿中已有教务选中的教学班，请返回移除。</div>}
          {saveError && <div role="alert" className="notice error">{saveError}</div>}
        </div>
        <div className={styles.actions}>
          <button type="button" className="btn" onClick={() => dialog.current?.close()} disabled={busy}>返回修改</button>
          <button type="button" className={scheduled && !canSchedule ? "btn primary" : "btn"} disabled={disabled} onClick={() => submit(false)}>
            保存草稿
          </button>
          {(!scheduled || canSchedule) && <button type="button" className="btn primary" disabled={disabled} onClick={() => submit(true)}>
            {scheduled ? "确认并启用" : "开始捡漏"}
          </button>}
        </div>
      </dialog>
    </div>
  );
}

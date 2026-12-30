import { ChevronDown, ListFilter, Search, X } from "lucide-react";
import { useMemo, useState } from "react";
import { DAY_LABELS, type ParsedSlot } from "@/lib/schedule";
import type { Course } from "@/lib/types";
import styles from "./courses.module.css";

const common = [
  ["all", "全部"],
  ["专业选修课", "专业选修"],
  ["学科基础/专业必修", "专业课"],
  ["通识课", "通识课"],
] as const;

export const defaults = {
  q: "",
  category: "all",
  campus: "",
  day: "",
  period: "",
  sort: "relevance",
  teacher: "",
  credits: "",
  module: "",
  courseType: "",
  onlyAvailable: false,
  hideConflict: false,
  hideTicketConflict: false,
  onlyPlanGap: false,
  avoidBlack: false,
  onlyRed: false,
  noEarlyMorning: false,
};
export type Filters = typeof defaults;

export function matchesMeeting(slot: ParsedSlot, filters: Filters) {
  const start = Number(filters.period);
  return (
    (!filters.day || slot.day === Number(filters.day)) &&
    (!start || (slot.startPeriod <= start + 1 && slot.endPeriod >= start))
  );
}

function Select({
  label,
  value,
  onChange,
  children,
}: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  children: React.ReactNode;
}) {
  return (
    <label data-selected={!!value && value !== "relevance"}>
      <select aria-label={label} value={value} onChange={(e) => onChange(e.target.value)}>
        {children}
      </select>
      <ChevronDown size={14} />
    </label>
  );
}

export function CourseFilters({
  courses,
  counts,
  filters,
  update,
  hasPlan = false,
}: {
  courses: Course[];
  counts: Map<string, number>;
  filters: Filters;
  update: (patch: Partial<Filters>) => void;
  hasPlan?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const {
    q,
    category,
    campus,
    day,
    period,
    teacher,
    credits,
    module,
    courseType,
    sort,
    onlyAvailable,
    hideConflict,
    hideTicketConflict,
    onlyPlanGap,
    avoidBlack,
    onlyRed,
    noEarlyMorning,
  } = filters;

  const options = useMemo(() => {
    const values = (key: "credits" | "module" | "courseType" | "campus" | "category") =>
      [...new Set(courses.map((c) => c[key] || "").filter(Boolean))].sort((a, b) =>
        a.localeCompare(b, "zh-CN", { numeric: true }),
      );
    return {
      campuses: [...new Set(["佛山校区", "广州校区", ...values("campus")])],
      unknownCampus: courses.some((c) => !c.campus),
      more: [...new Set(["专业内计划课", "专业内跨年级课", ...values("category")])].filter(
        (cat) => !common.some(([key]) => key === cat),
      ),
      credits: values("credits"),
      modules: values("module"),
      types: values("courseType"),
    };
  }, [courses]);
  const extraCount = [teacher.trim(), credits, module, courseType].filter(Boolean).length;
  const other = common.some(([key]) => key === category) ? "" : category;
  return (
    <div className={styles.tools}>
      <div className={styles.searchLine}>
        <div className={styles.search}>
          <Search size={18} />
          <input
            type="search"
            value={q}
            aria-label="搜索课程、教师、课号、上课时间、教室或教学班 ID"
            placeholder="搜课程、教师或课号"
            onChange={(e) => update({ q: e.target.value })}
          />
          {q && (
            <button type="button" aria-label="清空搜索" onClick={() => update({ q: "" })}>
              <X size={16} />
            </button>
          )}
        </div>
        <button
          className="btn"
          type="button"
          aria-expanded={open}
          aria-controls="course-extras"
          data-active={!!extraCount || open}
          onClick={() => setOpen(!open)}
        >
          <ListFilter size={17} />
          筛选{extraCount > 0 && ` · ${extraCount}`}
        </button>
      </div>
      <div className={styles.categoryBar}>
        <div className={styles.categories} role="group" aria-label="课程分类">
          {common.map(([key, label], index) => (
            <button
              key={key}
              type="button"
              aria-pressed={category === key}
              onClick={() => update({ category: key })}
              title={key === "all" ? "全部类型" : key}
              aria-label={label}
              aria-describedby={`course-type-${index}`}
            >
              {label}
              <span>{counts.get(key) ?? 0}</span>
              <span hidden id={`course-type-${index}`}>
                {key === "all" ? "全部类型" : key}，{counts.get(key) ?? 0} 个教学班
              </span>
            </button>
          ))}
          <Select label="更多课程类型" value={other} onChange={(category) => update({ category: category || "all" })}>
            <option value="">更多</option>
            {options.more.map((cat) => (
              <option key={cat} value={cat}>
                {cat} · {counts.get(cat) ?? 0}
              </option>
            ))}
          </Select>
        </div>
        <div className={styles.quick} role="group" aria-label="余量、冲突与口碑筛选">
          <label>
            <input type="checkbox" checked={onlyAvailable} onChange={(e) => update({ onlyAvailable: e.target.checked })} />
            仅看有余量
          </label>
          <label>
            <input type="checkbox" checked={hideConflict} onChange={(e) => update({ hideConflict: e.target.checked })} />
            隐藏已选冲突
          </label>
          <label>
            <input type="checkbox" checked={hideTicketConflict} onChange={(e) => update({ hideTicketConflict: e.target.checked })} />
            排除志愿冲突
          </label>
          {hasPlan && (
            <label>
              <input type="checkbox" checked={onlyPlanGap} onChange={(e) => update({ onlyPlanGap: e.target.checked })} />
              仅看方案缺口
            </label>
          )}
          <label>
            <input type="checkbox" checked={onlyRed} onChange={(e) => update({ onlyRed: e.target.checked })} />
            仅看红榜
          </label>
          <label>
            <input type="checkbox" checked={avoidBlack} onChange={(e) => update({ avoidBlack: e.target.checked })} />
            避开黑榜
          </label>
          <label>
            <input type="checkbox" checked={noEarlyMorning} onChange={(e) => update({ noEarlyMorning: e.target.checked })} />
            禁早八
          </label>
        </div>
      </div>
      <div className={styles.refine}>
        <Select label="上课校区" value={campus} onChange={(campus) => update({ campus })}>
          <option value="">全部校区</option>
          {options.campuses.map((c) => (
            <option key={c}>{c}</option>
          ))}
          {options.unknownCampus && <option value="unknown">校区未标明</option>}
        </Select>
        <Select label="上课日" value={day} onChange={(day) => update({ day })}>
          <option value="">全周</option>
          {DAY_LABELS.map((d, i) => (
            <option key={d} value={i + 1}>
              {d}
            </option>
          ))}
        </Select>
        <Select label="上课节次" value={period} onChange={(period) => update({ period })}>
          <option value="">全部节次</option>
          {[1, 3, 5, 7, 9, 11].map((start) => (
            <option key={start} value={start}>
              {start}–{start + 1}节
            </option>
          ))}
        </Select>
        <Select label="排序方式" value={sort} onChange={(sort) => update({ sort })}>
          <option value="relevance">默认排序</option>
          <option value="reputation">口碑优先</option>
          <option value="planGap">缺口优先</option>
          <option value="seats">余量优先</option>
          <option value="name">课程名</option>
        </Select>
      </div>
      <div className={styles.extra} hidden={!open} id="course-extras">
        <div className={styles.fields}>
          <input
            className="field"
            type="search"
            aria-label="上课老师"
            placeholder="上课老师"
            value={teacher}
            onChange={(e) => update({ teacher: e.target.value })}
          />
          <Select label="学分" value={credits} onChange={(credits) => update({ credits })}>
            <option value="">全部学分</option>
            {options.credits.map((c) => (
              <option key={c} value={c}>
                {c} 学分
              </option>
            ))}
          </Select>
          <Select label="课程模块" value={module} onChange={(module) => update({ module })}>
            <option value="">全部模块</option>
            {options.modules.map((m) => (
              <option key={m}>{m}</option>
            ))}
          </Select>
          <Select label="课程类别" value={courseType} onChange={(courseType) => update({ courseType })}>
            <option value="">全部类别</option>
            {options.types.map((t) => (
              <option key={t}>{t}</option>
            ))}
          </Select>
        </div>
        <button type="button" className={styles.textButton} onClick={() => update(defaults)}>
          重置筛选
        </button>
      </div>
    </div>
  );
}

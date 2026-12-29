"use client";

import {
  CalendarClock, Check, Copy, RefreshCw, Search, SlidersHorizontal,
  Ticket, Trash2, Users, X,
} from "lucide-react";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";
import { NavShell } from "@/components/NavShell";
import { apiFetch } from "@/lib/api";
import { campusTime, roundName, scheduleName, scheduleNote } from "@/lib/round";
import type { GlobalSettings, JwxtStatus, User } from "@/lib/types";
import styles from "./admin.module.css";

type InviteCode = {
  code: string;
  maxUses: number;
  usedCount: number;
  expiresAt: number;
  note: string;
};

type AdminUser = User & { jwxtStatus: string; armedJobs: number };
type Confirmation = {
  title: string;
  description: string;
  action: string;
  danger?: boolean;
  run: () => Promise<void>;
};

const sections = [
  { id: "schedule", label: "全局设置", icon: SlidersHorizontal },
  { id: "invites", label: "邀请码", icon: Ticket },
  { id: "users", label: "用户管理", icon: Users },
] as const;

const datetime = (ms: number) =>
  ms ? new Date(ms + 8 * 3600000).toISOString().slice(0, 19) : "";

function ConfirmDialog({ confirmation, close }: { confirmation: Confirmation; close: () => void }) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const dialog = ref.current!;
    dialog.showModal();
    return () => dialog.close();
  }, []);
  return (
    <dialog ref={ref} className={styles.dialog} aria-labelledby="confirm-title" aria-describedby="confirm-description" onCancel={close}>
      <h2 id="confirm-title">{confirmation.title}</h2>
      <p id="confirm-description">{confirmation.description}</p>
      <div className={styles.actions}>
        <button className="btn" onClick={close}>取消</button>
        <button className={confirmation.danger ? "btn danger" : "btn primary"} onClick={() => {
          close();
          void confirmation.run();
        }}>{confirmation.action}</button>
      </div>
    </dialog>
  );
}

export default function AdminPage() {
  const router = useRouter();
  const [user, setUser] = useState<User | null>(null);
  const [engineOk, setEngineOk] = useState(false);
  const [jwxtStatus, setJwxtStatus] = useState<JwxtStatus | null>(null);
  const [invites, setInvites] = useState<InviteCode[]>([]);
  const [users, setUsers] = useState<AdminUser[]>([]);
  const [settings, setSettings] = useState<GlobalSettings | null>(null);
  const [roundChoice, setRoundChoice] = useState("4");
  const [manual, setManual] = useState(false);
  const [fireAtLocal, setFireAtLocal] = useState("");
  const [now, setNow] = useState(0);
  const [section, setSection] = useState<typeof sections[number]["id"]>("schedule");
  const [query, setQuery] = useState("");
  const [copyId, setCopyId] = useState("");
  const [confirmation, setConfirmation] = useState<Confirmation | null>(null);
  const [msg, setMsg] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState("");
  const [loading, setLoading] = useState(true);

  const resetSchedule = useCallback((gs: GlobalSettings) => {
    setRoundChoice(gs.autoNext ? "next" : String(gs.roundNumber ?? 4));
    setManual(gs.fireMode === "manual");
    setFireAtLocal(datetime(gs.fireAt));
  }, []);

  const load = useCallback(async (signal?: AbortSignal) => {
    setLoading(true);
    setErr("");
    try {
      const me = await apiFetch<{ user: User }>("/api/auth/me", { signal });
      if (signal?.aborted) return;
      if (me.user.role !== "admin") {
        router.replace("/");
        return;
      }
      setUser(me.user);
      const [jw, eng, inv, us, gs] = await Promise.all([
        apiFetch<JwxtStatus>("/api/jwxt/status", { signal }),
        apiFetch<{ ok: boolean }>("/api/engine/health", { signal }).catch(() => ({ ok: false })),
        apiFetch<{ invites: InviteCode[] }>("/api/admin/invites", { signal }),
        apiFetch<{ users: AdminUser[] }>("/api/admin/users", { signal }),
        apiFetch<GlobalSettings>("/api/settings/public", { signal }),
      ]);
      if (signal?.aborted) return;
      setJwxtStatus(jw);
      setEngineOk(Boolean(eng.ok));
      setInvites(inv.invites ?? []);
      setUsers(us.users ?? []);
      setSettings(gs);
      resetSchedule(gs);
      setNow(Date.now());
    } catch (error) {
      if (signal?.aborted) return;
      if ((error as { status?: number }).status === 401) router.replace("/login");
      else setErr("暂时无法加载管理数据，请重试。");
    } finally {
      if (!signal?.aborted) setLoading(false);
    }
  }, [resetSchedule, router]);

  useEffect(() => {
    const controller = new AbortController();
    const initial = window.setTimeout(() => void load(controller.signal), 0);
    return () => {
      clearTimeout(initial);
      controller.abort();
    };
  }, [load]);

  useEffect(() => {
    if (section !== "invites") return;
    const tick = setInterval(() => setNow(Date.now()), 30000);
    return () => clearInterval(tick);
  }, [section]);

  useEffect(() => {
    if (!copyId) return;
    const clear = window.setTimeout(() => setCopyId(""), 2500);
    return () => clearTimeout(clear);
  }, [copyId]);

  function clearFeedback() {
    setErr("");
    setMsg("");
    setCopyId("");
  }

  async function perform(action: string, run: () => Promise<string>) {
    if (busy) return;
    setBusy(action);
    clearFeedback();
    try {
      setMsg(await run());
    } catch (error) {
      setErr(error instanceof Error ? error.message : String(error));
    } finally {
      setBusy("");
    }
  }

  function reviewSettings(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!settings) return;
    const form = new FormData(e.currentTarget);
    const fireAt = manual ? Date.parse(fireAtLocal + "+08:00") : 0;
    clearFeedback();
    if (manual && (!Number.isFinite(fireAt) || fireAt <= Date.now())) {
      setErr("请选择未来的北京时间。");
      return;
    }
    const payload: GlobalSettings = {
      ...settings, fireAt, fireMode: manual ? "manual" : "auto",
      autoNext: !manual && roundChoice === "next",
      roundNumber: manual || roundChoice === "next" ? settings.roundNumber : Number(roundChoice),
      leadMs: Number(form.get("leadMs")),
      waveIntervalMs: Number(form.get("waveIntervalMs")),
      maxWaves: Number(form.get("maxWaves")),
    };
    const selection = manual ? campusTime(fireAt) + "（北京时间）"
      : payload.autoNext ? "自动识别下一轮" : "自动获取" + roundName(payload.roundNumber) + "时间";
    setConfirmation({
      title: "同步全员定时任务？",
      description: `将应用「${selection}」及本页的执行参数。切换轮次或开抢时间待定时，全员定时任务会转为草稿，需重新启用。个人定时任务不受影响。`,
      action: "确认同步",
      run: () => perform("save", async () => {
        const updated = await apiFetch<GlobalSettings>("/api/admin/settings", {
          method: "PUT", body: JSON.stringify(payload),
        });
        setSettings(updated);
        resetSchedule(updated);
        return updated.fireAt ? "已同步全员定时任务。" : `${scheduleName(updated)}时间待定，定时任务已保留为草稿。`;
      }),
    });
  }

  function syncCatalog() {
    void perform("sync", async () => {
      const res = await apiFetch<{ count: number; syncedAt: number }>("/api/courses/sync", { method: "POST" });
      setSettings((current) => current && { ...current, catalogSyncedAt: res.syncedAt });
      return `课程目录已更新，共 ${res.count} 个教学班。`;
    });
  }

  function createInvite(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = e.currentTarget;
    const fields = new FormData(form);
    void perform("create", async () => {
      const res = await apiFetch<{ invite: InviteCode }>("/api/admin/invites", {
        method: "POST", body: JSON.stringify({
          code: fields.get("code"), note: fields.get("note"),
          maxUses: Number(fields.get("maxUses")), expiresInHours: Number(fields.get("expiresInHours")),
        }),
      });
      setInvites((list) => [res.invite, ...list]);
      setNow(Date.now());
      form.reset();
      return "邀请码已生成，可在下方复制。";
    });
  }

  function removeInvite(code: string) {
    setConfirmation({
      title: "删除邀请码？", description: `删除后，其他人将无法再使用「${code}」加入。`,
      danger: true, action: "确认删除",
      run: () => perform("delete", async () => {
        await apiFetch(`/api/admin/invites/${encodeURIComponent(code)}`, { method: "DELETE" });
        setInvites((list) => list.filter((i) => i.code !== code));
        return "邀请码已删除。";
      }),
    });
  }

  function manageUser(person: AdminUser) {
    const name = person.displayName || person.username;
    const restoring = person.disabled;
    const action = restoring ? "unban" : "kick";
    setConfirmation({
      title: restoring ? "恢复登录权限？" : "停用用户？",
      description: restoring ? `「${name}」将可重新登录，已撤销的任务不会自动恢复。`
        : `「${name}」的登录会话将被清除，已启用的任务会被撤销。已选课程不受影响。`,
      action: restoring ? "确认恢复" : "确认停用",
      danger: !restoring,
      run: () => perform(action, async () => {
        await apiFetch(`/api/admin/users/${encodeURIComponent(person.id)}/${action}`, { method: "POST" });
        const data = await apiFetch<{ users: AdminUser[] }>("/api/admin/users");
        setUsers(data.users ?? []);
        return restoring ? `已恢复 ${name} 的登录权限。` : `已停用 ${name} 的账号。`;
      }),
    });
  }

  async function copyCode(code: string) {
    clearFeedback();
    try {
      await navigator.clipboard.writeText(code);
      setCopyId(code);
    } catch {
      setErr("复制失败，请选中邀请码手动复制。");
    }
  }

  const filteredUsers = users.filter((person) =>
    [person.username, person.displayName].some((text) => text?.toLowerCase().includes(query.trim().toLowerCase())),
  );

  return (
    <>
      <NavShell username={user?.username} role={user?.role} engineOk={engineOk} jwxtStatus={jwxtStatus?.status} />
      <main className={`workspace ${styles.main}`}>
        <div className="page-heading">
          <div><h1>管理中心</h1><p>设置全员选课时间，管理邀请码与用户权限。</p></div>
          {settings && <button className="btn" disabled={!!busy} onClick={syncCatalog}>
            <RefreshCw size={16} aria-hidden />{busy === "sync" ? "刷新中…" : "刷新全校课程目录"}
          </button>}
        </div>
        {loading && <div className={`glass-panel ${styles.empty}`} role="status">正在读取管理数据…</div>}
        {!loading && !settings && err && <div role="alert" className="notice error">{err} <button className="btn small" onClick={() => void load()}>重新加载</button></div>}

        {user?.role === "admin" && settings && (
          <div className={`glass-panel ${styles.console}`}>
            <nav className={styles.side} aria-label="管理功能">
              {sections.map(({ id, label, icon: Icon }) => (
                <button key={id} aria-pressed={section === id} disabled={!!busy} onClick={() => {
                  setSection(id);
                  setNow(Date.now());
                  clearFeedback();
                }}>
                  <Icon size={18} aria-hidden />{label}
                  {id !== "schedule" && <span>{id === "invites" ? invites.length : users.length}</span>}
                </button>
              ))}
              <div className={styles.updated}>课程目录上次更新<br />{settings.catalogSyncedAt ? campusTime(settings.catalogSyncedAt) : "暂无记录"}</div>
            </nav>
            <div className={styles.content}>
              {err && <div role="alert" className="notice error">{err}</div>}
              {msg && <div role="status" className="notice success">{msg}</div>}
              <section hidden={section !== "schedule"}>
                <h2>全员开抢时间</h2>
                <div className={styles.current}>
                  <CalendarClock aria-hidden size={24} />
                  <div>
                    <strong>{scheduleName(settings)} · {campusTime(settings.fireAt)}</strong>
                    <p>{scheduleNote(settings)}</p>
                  </div>
                </div>
                <form onSubmit={reviewSettings} onReset={() => { resetSchedule(settings); clearFeedback(); }}>
                  <fieldset className={styles.fields} disabled={!!busy}>
                    <label>时间来源
                      <select className="field" value={manual ? "manual" : "auto"} onChange={(e) => setManual(e.target.value === "manual")}>
                        <option value="auto">自动获取教务时间</option><option value="manual">管理员手动设置</option>
                      </select>
                    </label>
                    {manual ? (
                      <label>统一开抢时间（北京时间）
                        <input type="datetime-local" required step="1" className="field" value={fireAtLocal} onChange={(e) => setFireAtLocal(e.target.value)} />
                      </label>
                    ) : (
                      <label>目标轮次
                        <select className="field" value={roundChoice} onChange={(e) => setRoundChoice(e.target.value)}>
                          <option value="next">自动识别下一轮（第二至第五轮）</option>
                          {[2, 3, 4, 5].map((n) => <option key={n} value={n}>{roundName(n)}</option>)}
                        </select>
                      </label>
                    )}
                  </fieldset>
                  <p className={styles.help}>{manual ? "手动设置后，教务同步不会覆盖开抢时间。" :
                    "每 5 分钟核对一次教务时间。自动识别会选择本学期最近的未来选课窗口。"}</p>
                  <h3>执行参数</h3>
                  <fieldset className={`${styles.fields} ${styles.engine}`} disabled={!!busy}>
                    <label>提前补偿（毫秒）<input className="field" type="number" required name="leadMs" defaultValue={settings.leadMs} /></label>
                    <label>波次间隔（毫秒）<input className="field" type="number" min={1} required name="waveIntervalMs" defaultValue={settings.waveIntervalMs} /></label>
                    <label>最大波次<input className="field" type="number" min={1} required name="maxWaves" defaultValue={settings.maxWaves} /></label>
                  </fieldset>
                  <div className={styles.footer}>
                    <p>仅影响全员定时任务，个人定时任务保持不变。</p>
                    <div className={styles.actions}>
                      <button className="btn quiet" type="reset" disabled={!!busy}>还原</button>
                      <button className="btn primary" type="submit" disabled={!!busy}>{busy === "save" ? "正在同步…" : "保存并同步"}</button>
                    </div>
                  </div>
                </form>
              </section>

              <section hidden={section !== "invites"}>
                <h2>签发邀请码</h2>
                <form onSubmit={createInvite}>
                  <fieldset className={styles.fields} disabled={!!busy}>
                    <label>自定义邀请码<input className="field" name="code" placeholder="留空随机生成" autoComplete="off" /></label>
                    <label>有效期
                      <select name="expiresInHours" className="field" defaultValue="168">
                        <option value={24}>24 小时</option><option value={72}>3 天</option>
                        <option value={168}>7 天</option><option value={720}>30 天</option><option value={0}>永不过期</option>
                      </select>
                    </label>
                    <label>使用上限<input name="maxUses" className="field" type="number" min="0" defaultValue={0} required aria-describedby="usage-rule" /><small id="usage-rule">填 0 表示不限次数</small></label>
                    <label>备注<input className="field" name="note" placeholder="选填" /></label>
                  </fieldset>
                  <div className={styles.actions}><button type="submit" className="btn primary" disabled={!!busy}>{busy === "create" ? "生成中…" : "签发邀请码"}</button></div>
                </form>
                <h3>已签发邀请码 · {invites.length}</h3>
                {!invites.length && <p className={styles.empty}>还没有邀请码，可在上方签发。</p>}
                <ul className={styles.list}>
                  {invites.map((invite) => {
                    const expired = invite.expiresAt > 0 && invite.expiresAt <= now;
                    const full = invite.maxUses > 0 && invite.usedCount >= invite.maxUses;
                    return (
                      <li key={invite.code}>
                        <div>
                          <strong><code>{invite.code}</code></strong>
                          <span className={expired || full ? styles.warn : styles.ok}>{expired ? "已过期" : full ? "已用完" : "有效"}</span>
                          <p>已用 {invite.usedCount} / {invite.maxUses || "不限"} · {invite.expiresAt ? campusTime(invite.expiresAt) + " 到期" : "永不过期"}</p>
                          {invite.note && <p>{invite.note}</p>}
                        </div>
                        <div className={styles.actions}>
                          <button className="btn small" onClick={() => void copyCode(invite.code)} disabled={!!busy}>
                            {copyId === invite.code ? <><Check size={15} aria-hidden />已复制</> : <><Copy size={15} aria-hidden />复制</>}
                          </button>
                          <button className="btn small danger" onClick={() => removeInvite(invite.code)} disabled={!!busy}><Trash2 size={15} aria-hidden />删除</button>
                        </div>
                      </li>
                    );
                  })}
                </ul>
              </section>

              <section hidden={section !== "users"}>
                <div className={styles.listHeading}>
                  <h2>用户管理</h2>
                  <div className={styles.search}>
                    <Search size={16} aria-hidden />
                    <input className="field" aria-label="搜索用户" placeholder="搜索姓名或账号" value={query} onChange={(e) => setQuery(e.target.value)} />
                    {query && <button onClick={() => setQuery("")} aria-label="清空搜索"><X aria-hidden size={15} /></button>}
                  </div>
                </div>
                {!filteredUsers.length && <p className={styles.empty}>{query.trim() ? "没有匹配的用户，换个关键词试试。" : "暂无用户。"}</p>}
                <ul className={styles.list}>
                  {filteredUsers.map((person) => (
                    <li key={person.id}>
                      <div>
                        <strong>{person.displayName || person.username}</strong>
                        <span>{person.role === "admin" ? "管理员" : "普通用户"}{person.id === user.id && " · 我"}</span>
                        <p>{person.displayName && person.username + " · "}{person.jwxtStatus === "active" ? "教务在线" : person.jwxtStatus === "expired" ? "教务会话过期" : "未连接教务"} · {person.armedJobs} 个已启用任务</p>
                      </div>
                      <div className={styles.actions}>
                        {person.disabled && <span className={styles.warn}>已停用</span>}
                        {person.id !== user.id && <button className={person.disabled ? "btn small" : "btn small danger"} disabled={!!busy} onClick={() => manageUser(person)}>{person.disabled ? "恢复登录" : "停用"}</button>}
                      </div>
                    </li>
                  ))}
                </ul>
              </section>
            </div>
          </div>
        )}
      </main>
      {confirmation && <ConfirmDialog confirmation={confirmation} close={() => setConfirmation(null)} />}
    </>
  );
}

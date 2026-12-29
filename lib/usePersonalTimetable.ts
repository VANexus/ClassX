"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { apiFetch, apiUrl } from "./api";
import type { PersonalTimetable } from "./types";

export function usePersonalTimetable(userId?: string) {
  const [snapshot, setSnapshot] = useState<{ owner: string; data: PersonalTimetable } | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const pending = useRef<AbortController | null>(null);

  const refresh = useCallback(async () => {
    if (!userId) return;
    pending.current?.abort();
    const operation = new AbortController();
    pending.current = operation;
    setLoading(true);
    try {
      const result = await apiFetch<PersonalTimetable>("/api/timetable", { signal: operation.signal });
      if (operation.signal.aborted) return;
      setSnapshot({ owner: userId, data: result });
      setError("");
    } catch (e) {
      if (operation.signal.aborted) return;
      const status = (e as { status?: number }).status;
      if (status === 401 || status === 409) setSnapshot(null);
      setError(status === 401 ? "登录已过期，请重新登录" :
        status && e instanceof Error ? e.message : "课表同步失败，请检查网络后重试");
    } finally {
      if (!operation.signal.aborted) setLoading(false);
    }
  }, [userId]);

  useEffect(() => {
    if (!userId) return;
    let timer = window.setTimeout(refresh, 0);
    const stream = new EventSource(apiUrl("/api/stream"), { withCredentials: true });
    let opened = false;
    const schedule = () => {
      window.clearTimeout(timer);
      timer = window.setTimeout(refresh, 800);
    };
    stream.onopen = () => {
      if (opened) schedule();
      opened = true;
    };
    stream.onmessage = ({ data }) => {
      try {
        const { type, payload } = JSON.parse(data);
        if (type === "group_completed" ||
            (type === "job_finished" && ["partial", "succeeded"].includes(payload?.status)) ||
            (type === "session_heartbeat" && payload?.relogin)) schedule();
      } catch { /* Ignore malformed telemetry. */ }
    };
    return () => {
      window.clearTimeout(timer);
      pending.current?.abort();
      stream.close();
    };
  }, [userId, refresh]);

  const data = snapshot && snapshot.owner === userId ? snapshot.data : null;
  return { data, loading, error, refresh };
}

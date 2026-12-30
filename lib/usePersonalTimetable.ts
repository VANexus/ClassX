"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useAppSession } from "@/components/AppSessionProvider";
import { apiFetch } from "./api";
import type { PersonalTimetable } from "./types";

// Reuses the root AppSessionProvider SSE stream instead of opening a second EventSource.
export function usePersonalTimetable(userId?: string) {
  const { events } = useAppSession();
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
      setError(
        status === 401
          ? "登录已过期，请重新登录"
          : status && e instanceof Error
            ? e.message
            : "课表同步失败，请检查网络后重试",
      );
    } finally {
      if (!operation.signal.aborted) setLoading(false);
    }
  }, [userId]);

  useEffect(() => {
    if (!userId) return;
    const timer = window.setTimeout(() => void refresh(), 0);
    return () => {
      window.clearTimeout(timer);
      pending.current?.abort();
    };
  }, [userId, refresh]);

  const latestRelevant = events.find(
    (e) =>
      e.type === "group_completed" ||
      e.type === "session_expired" ||
      (e.type === "job_finished" && ["partial", "succeeded"].includes(String(e.payload?.status ?? ""))) ||
      (e.type === "session_heartbeat" && Boolean(e.payload?.relogin)),
  );
  const lastMarker = useRef("");
  useEffect(() => {
    if (!userId || !latestRelevant) return;
    const marker = `${latestRelevant.id ?? latestRelevant.atUnixMs}:${latestRelevant.type}`;
    if (marker === lastMarker.current) return;
    lastMarker.current = marker;
    const timer = window.setTimeout(() => void refresh(), 300);
    return () => window.clearTimeout(timer);
  }, [userId, latestRelevant, refresh]);

  const data = snapshot && snapshot.owner === userId ? snapshot.data : null;
  return { data, loading, error, refresh };
}

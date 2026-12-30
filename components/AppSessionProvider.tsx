"use client";

import { usePathname, useRouter } from "next/navigation";
import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { apiFetch, apiUrl, setUnauthorizedHandler } from "@/lib/api";
import type { GlobalSettings, JwxtStatus, TelemetryEvent, User } from "@/lib/types";

type AppSessionValue = {
  user: User | null;
  jwxtStatus: JwxtStatus | null;
  engineOk: boolean | undefined;
  settings: GlobalSettings | null;
  clockOffsetMs: number;
  events: TelemetryEvent[];
  sseConnected: boolean;
  loading: boolean;
  refresh: () => Promise<void>;
  setSettings: (gs: GlobalSettings) => void;
};

const AppSessionContext = createContext<AppSessionValue>({
  user: null,
  jwxtStatus: null,
  engineOk: undefined,
  settings: null,
  clockOffsetMs: 0,
  events: [],
  sseConnected: false,
  loading: true,
  refresh: async () => {},
  setSettings: () => {},
});

export function AppSessionProvider({ children }: { children: ReactNode }) {
  const router = useRouter();
  const pathname = usePathname();
  const isLoginRoute = pathname === "/login";

  const [user, setUser] = useState<User | null>(null);
  const [jwxtStatus, setJwxtStatus] = useState<JwxtStatus | null>(null);
  const [engineOk, setEngineOk] = useState<boolean | undefined>(undefined);
  const [settings, setSettings] = useState<GlobalSettings | null>(null);
  const [clockOffsetMs, setClockOffsetMs] = useState(0);
  const [events, setEvents] = useState<TelemetryEvent[]>([]);
  const [sseConnected, setSseConnected] = useState(false);
  const [loading, setLoading] = useState(true);
  const reqRef = useRef(0);
  const lastEventIdRef = useRef("");
  const currentUserIdRef = useRef("");

  const clearUserState = useCallback(() => {
    currentUserIdRef.current = "";
    lastEventIdRef.current = "";
    setUser(null);
    setJwxtStatus(null);
    setEvents([]);
    setClockOffsetMs(0);
    setSseConnected(false);
  }, []);

  const redirectLogin = useCallback(() => {
    clearUserState();
    if (pathname !== "/login") {
      router.replace("/login");
    }
  }, [clearUserState, pathname, router]);

  useEffect(() => {
    setUnauthorizedHandler(redirectLogin);
    return () => setUnauthorizedHandler(null);
  }, [redirectLogin]);

  const refresh = useCallback(async () => {
    if (isLoginRoute) {
      setLoading(false);
      return;
    }
    const seq = ++reqRef.current;
    try {
      const me = await apiFetch<{ user: User }>("/api/auth/me");
      if (seq !== reqRef.current) return;
      if (currentUserIdRef.current && currentUserIdRef.current !== me.user.id) {
        // User identity changed inside this tab: clear prior user's events, cursor, and clock offset.
        lastEventIdRef.current = "";
        setEvents([]);
        setClockOffsetMs(0);
        setJwxtStatus(null);
      }
      currentUserIdRef.current = me.user.id;
      setUser(me.user);
      const [jw, eng, gs] = await Promise.all([
        apiFetch<JwxtStatus>("/api/jwxt/status").catch(() => null),
        apiFetch<{ ok: boolean }>("/api/engine/health").catch(() => ({ ok: false })),
        apiFetch<GlobalSettings>("/api/settings/public").catch(() => null),
      ]);
      if (seq !== reqRef.current) return;
      if (jw) setJwxtStatus(jw);
      setEngineOk(Boolean(eng?.ok));
      if (gs) setSettings(gs);
    } catch (err) {
      if (seq !== reqRef.current) return;
      if ((err as { status?: number }).status === 401) {
        redirectLogin();
      }
    } finally {
      if (seq === reqRef.current) setLoading(false);
    }
  }, [isLoginRoute, redirectLogin]);

  useEffect(() => {
    const timer = window.setTimeout(() => void refresh(), 0);
    return () => window.clearTimeout(timer);
  }, [refresh]);

  // Single shared resumable SSE stream per browser tab, keyed strictly by user.id.
  const activeUserId = user?.id ?? "";
  useEffect(() => {
    if (!activeUserId || isLoginRoute) return;
    let active = true;
    const url = lastEventIdRef.current
      ? apiUrl(`/api/stream?lastEventId=${encodeURIComponent(lastEventIdRef.current)}`)
      : apiUrl("/api/stream");
    const es = new EventSource(url, { withCredentials: true });
    es.onopen = () => {
      if (active) setSseConnected(true);
    };
    es.onerror = () => {
      if (active) setSseConnected(false);
    };
    es.onmessage = (msg) => {
      if (!active) return;
      if (msg.lastEventId) lastEventIdRef.current = msg.lastEventId;
      try {
        const parsed = JSON.parse(msg.data) as TelemetryEvent;
        if (parsed.type === "connected") {
          setSseConnected(true);
          return;
        }
        setEvents((prev) => [parsed, ...prev].slice(0, 120));
        if (parsed.type === "clock_sample" && typeof parsed.payload?.server_offset_ms === "number") {
          setClockOffsetMs(parsed.payload.server_offset_ms);
        }
        if (parsed.type === "session_heartbeat" || parsed.type === "session_expired") {
          const st = parsed.payload?.status;
          if (typeof st === "string") {
            setJwxtStatus((prev) => prev ? {
              ...prev,
              status: st as JwxtStatus["status"],
              lastVerifiedAt: typeof parsed.payload?.verifiedAt === "number" ? parsed.payload.verifiedAt : prev.lastVerifiedAt,
              lastError: typeof parsed.payload?.message === "string" ? parsed.payload.message : "",
            } : prev);
          }
        }
      } catch {
        // Ignore malformed telemetry payload.
      }
    };
    return () => {
      active = false;
      es.close();
      setSseConnected(false);
    };
  }, [activeUserId, isLoginRoute]);

  return (
    <AppSessionContext.Provider
      value={{
        user,
        jwxtStatus,
        engineOk,
        settings,
        clockOffsetMs,
        events,
        sseConnected,
        loading,
        refresh,
        setSettings,
      }}
    >
      {children}
    </AppSessionContext.Provider>
  );
}

export function useAppSession() {
  return useContext(AppSessionContext);
}

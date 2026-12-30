import "server-only";
import { cookies } from "next/headers";
import setCookie from "set-cookie-parser";

export class GoAPIError extends Error {
  constructor(
    message: string,
    public readonly status: number,
    public readonly retryAfterSeconds?: number,
  ) {
    super(message);
    this.name = "GoAPIError";
  }
}

export function goApiBase(): string {
  return (process.env.GO_API_BASE ?? "http://127.0.0.1:8080").replace(/\/+$/, "");
}

async function buildCookieHeader(): Promise<string> {
  const store = await cookies();
  return store
    .getAll()
    .map((c) => `${c.name}=${c.value}`)
    .join("; ");
}

export async function forwardSetCookies(res: Response): Promise<void> {
  const raw = res.headers.getSetCookie?.() ?? [];
  if (raw.length === 0) return;
  const parsed = setCookie.parse(raw, { decodeValues: false });
  const store = await cookies();
	for (const ck of parsed) {
		if ((ck.maxAge !== undefined && ck.maxAge <= 0) || (ck.expires && ck.expires.getTime() <= Date.now())) {
			store.delete({ name: ck.name, path: ck.path || "/" });
		} else {
      store.set(ck.name, ck.value, {
        path: ck.path || "/",
        httpOnly: ck.httpOnly,
        secure: ck.secure,
        sameSite: ck.sameSite?.toLowerCase() as "lax" | "strict" | "none" | undefined,
        maxAge: ck.maxAge,
        expires: ck.expires,
      });
    }
  }
}

export async function goServerFetch<T = unknown>(
  path: string,
  options: RequestInit & { forwardCookies?: boolean } = {},
): Promise<T> {
  const { forwardCookies = false, headers: customHeaders, body, ...rest } = options;
  const cookieHeader = await buildCookieHeader();
  const isFormData = typeof FormData !== "undefined" && body instanceof FormData;
  const headers: Record<string, string> = {};
  if (!isFormData) {
    headers["Content-Type"] = "application/json";
  }
  if (cookieHeader) {
    headers["Cookie"] = cookieHeader;
  }
  if (customHeaders) {
    new Headers(customHeaders).forEach((v, k) => {
      headers[k] = v;
    });
  }

  const res = await fetch(`${goApiBase()}${path}`, {
    ...rest,
    body,
    headers,
    cache: "no-store",
  });

  if (forwardCookies) {
    await forwardSetCookies(res);
  }

  const text = await res.text();
  let data: unknown = null;
  try {
    data = text ? JSON.parse(text) : null;
  } catch {
    data = { message: text };
  }

  if (!res.ok) {
    const obj = data as { error?: string; message?: string; retryAfterSeconds?: number } | null;
    throw new GoAPIError(
      obj?.error ?? obj?.message ?? `HTTP ${res.status}`,
      res.status,
      obj?.retryAfterSeconds,
    );
  }
  return data as T;
}

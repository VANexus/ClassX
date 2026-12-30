// Pure deterministic helpers mirroring specs/quint/hub_frontend.qnt.

export function resolveProxyRoute(pathname: string, hasSessionCookie: boolean): string {
  if (pathname === "/login" || pathname.startsWith("/login/")) {
    return pathname;
  }
  return hasSessionCookie ? pathname : "/login";
}

export function canApplyCmsImport(tokenValid: boolean, submitting: boolean): boolean {
  return tokenValid && !submitting;
}

export function mergeRecommendationPreview<T extends { classId: string; groupKey?: string }>(
  realTicket: T[],
  previewItems: T[],
): T[] {
  const realIds = new Set(realTicket.map((t) => t.classId));
  const overlays = previewItems.filter((it) => !realIds.has(it.classId));
  return [...realTicket, ...overlays];
}

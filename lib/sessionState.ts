// Pure, deterministic frontend state transitions mirroring specs/quint/frontend_state.qnt.

export type SessionSlice = {
  userId: string;
  sseBoundUserId: string;
  eventsOwnerId: string;
  eventCount: number;
  lastEventId: string;
  clockOffsetMs: number;
  jwxtStatus: "disconnected" | "expired" | "active" | "rebind_required";
};

export function reconcileSessionUser(prev: SessionSlice, nextUserId: string): SessionSlice {
  if (prev.userId === nextUserId) {
    return prev;
  }
  return {
    userId: nextUserId,
    sseBoundUserId: nextUserId,
    eventsOwnerId: "",
    eventCount: 0,
    lastEventId: "",
    clockOffsetMs: 0,
    jwxtStatus: nextUserId ? "expired" : "disconnected",
  };
}

export type DraftTransition = {
  editingDraftId: string;
  origin: "empty" | "storage" | "draft";
  shouldPersistToStorage: boolean;
};

export function resolveCoursesDraftTransition(
  prevDraftId: string,
  nextDraftParam: string,
  hasStorageTicket: boolean,
): DraftTransition {
  if (nextDraftParam) {
    return {
      editingDraftId: nextDraftParam,
      origin: "draft",
      shouldPersistToStorage: false,
    };
  }
  if (prevDraftId && !nextDraftParam) {
    return {
      editingDraftId: "",
      origin: hasStorageTicket ? "storage" : "empty",
      shouldPersistToStorage: false,
    };
  }
  return {
    editingDraftId: "",
    origin: hasStorageTicket ? "storage" : "empty",
    shouldPersistToStorage: true,
  };
}

export function canSubmitScheduledAction(fireAt: number, campusNow: number, acting: boolean): boolean {
  if (acting) return false;
  return fireAt > 0 && campusNow >= 0 && fireAt > campusNow;
}

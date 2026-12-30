import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import {
  canSubmitScheduledAction,
  reconcileSessionUser,
  resolveCoursesDraftTransition,
} from "../lib/sessionState.ts";

function itfInt(raw) {
  if (raw && typeof raw === "object" && "#bigint" in raw) return Number(raw["#bigint"]);
  return Number(raw ?? 0);
}

test("frontend_state ITF traces conform to pure session/draft/modal helpers", () => {
  const dir = path.join(process.cwd(), "specs", "itf");
  const files = fs.readdirSync(dir).filter((f) => f.startsWith("frontend_state_") && f.endsWith(".itf.json"));
  assert.ok(files.length > 0, "expected frontend_state_*.itf.json traces");

  for (const file of files) {
    const doc = JSON.parse(fs.readFileSync(path.join(dir, file), "utf8"));
    for (let i = 0; i < doc.states.length; i++) {
      const st = doc.states[i];
      const currentUser = st.currentUser ?? "";
      const sseBoundUser = st.sseBoundUser ?? "";
      const eventsOwner = st.eventsOwner ?? "";
      const eventCount = itfInt(st.eventCount);
      assert.equal(sseBoundUser, currentUser, `${file}[${i}]: sseBoundUser != currentUser`);
      if (eventCount > 0) {
        assert.equal(eventsOwner, currentUser, `${file}[${i}]: cross-user event leak`);
        assert.notEqual(currentUser, "", `${file}[${i}]: events present while logged out`);
      }
      if (st.connectViewStatus === "active") {
        assert.equal(st.sharedJwxtStatus, "active", `${file}[${i}]: /connect desynced from AppSessionProvider`);
      }
      assert.equal(st.sessionStorageHasDraft, false, `${file}[${i}]: server draft leaked into sessionStorage`);
      assert.equal(st.expiredSubmitOccurred, false, `${file}[${i}]: expired submit occurred`);
      assert.equal(st.doubleSubmitOccurred, false, `${file}[${i}]: double submit occurred`);
    }
  }
});

test("reconcileSessionUser clears events/cursor/clock on switch or logout", () => {
  const u1 = {
    userId: "u1",
    sseBoundUserId: "u1",
    eventsOwnerId: "u1",
    eventCount: 5,
    lastEventId: "123-0",
    clockOffsetMs: -420,
    jwxtStatus: "active",
  };
  const same = reconcileSessionUser(u1, "u1");
  assert.equal(same, u1);

  const u2 = reconcileSessionUser(u1, "u2");
  assert.equal(u2.eventCount, 0);
  assert.equal(u2.lastEventId, "");
  assert.equal(u2.clockOffsetMs, 0);
  assert.equal(u2.sseBoundUserId, "u2");

  const loggedOut = reconcileSessionUser(u2, "");
  assert.equal(loggedOut.jwxtStatus, "disconnected");
  assert.equal(loggedOut.sseBoundUserId, "");
});

test("draft transition never leaks server draft to sessionStorage and modal guard blocks stale/double submit", () => {
  const enter = resolveCoursesDraftTransition("", "d1", true);
  assert.equal(enter.shouldPersistToStorage, false);
  assert.equal(enter.origin, "draft");

  const leave = resolveCoursesDraftTransition("d1", "", false);
  assert.equal(leave.shouldPersistToStorage, false);
  assert.equal(leave.origin, "empty");

  assert.equal(canSubmitScheduledAction(100, 99, false), true);
  assert.equal(canSubmitScheduledAction(100, 100, false), false);
  assert.equal(canSubmitScheduledAction(100, 80, true), false);
});

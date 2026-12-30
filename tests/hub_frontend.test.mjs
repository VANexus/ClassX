import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import {
  canApplyCmsImport,
  mergeRecommendationPreview,
  resolveProxyRoute,
} from "../lib/hubState.ts";

function itfInt(raw) {
  if (raw && typeof raw === "object" && "#bigint" in raw) return Number(raw["#bigint"]);
  return Number(raw ?? 0);
}

test("hub_frontend ITF traces satisfy proxy, updateTag, modal, preview, and CMS import invariants", () => {
  const dir = path.join(process.cwd(), "specs", "itf");
  const files = fs.readdirSync(dir).filter((f) => f.startsWith("hub_frontend_") && f.endsWith(".itf.json"));
  assert.ok(files.length > 0, "expected hub_frontend_*.itf.json traces");

  for (const file of files) {
    const doc = JSON.parse(fs.readFileSync(path.join(dir, file), "utf8"));
    for (let i = 0; i < doc.states.length; i++) {
      const st = doc.states[i];
      assert.equal(st.redirectLoopOccurred, false, `${file}[${i}]: proxy redirect loop`);
      assert.equal(st.ticketLostOnModal, false, `${file}[${i}]: ticket lost during @modal open/close`);
      assert.equal(st.previewPollutedTicket, false, `${file}[${i}]: recommendation preview polluted ticket`);
      assert.equal(st.doubleImportOccurred, false, `${file}[${i}]: double CMS import`);
      assert.ok(itfInt(st.clientRev) <= itfInt(st.serverRev), `${file}[${i}]: clientRev > serverRev`);
      assert.equal(Boolean(st.importSubmitting && st.importTokenValid), false, `${file}[${i}]: submitting with still-valid token`);
      if (st.route === "/login") {
        assert.equal(st.modalOpen, false, `${file}[${i}]: modal remained open on /login`);
      }
    }
  }
});

test("hubState pure helpers preserve safety properties", () => {
  assert.equal(resolveProxyRoute("/login", true), "/login");
  assert.equal(resolveProxyRoute("/login", false), "/login");
  assert.equal(resolveProxyRoute("/courses", false), "/login");
  assert.equal(resolveProxyRoute("/plan", true), "/plan");

  assert.equal(canApplyCmsImport(true, false), true);
  assert.equal(canApplyCmsImport(true, true), false);
  assert.equal(canApplyCmsImport(false, false), false);

  const ticket = [{ classId: "A", groupKey: "G1" }];
  const merged = mergeRecommendationPreview(ticket, [
    { classId: "A", groupKey: "preview:A" },
    { classId: "B", groupKey: "preview:B" },
  ]);
  assert.equal(ticket.length, 1);
  assert.equal(merged.length, 2);
});

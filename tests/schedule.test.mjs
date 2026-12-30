import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import { parseScheduleSlots, parseCredits, slotsOverlap } from "../lib/schedule.ts";

const fixturesPath = path.join(import.meta.dirname, "fixtures", "schedule_vectors.json");
const vectors = JSON.parse(fs.readFileSync(fixturesPath, "utf8"));

function maskToWeeks(mask) {
  const out = [];
  for (let w = 1; w <= 30; w++) {
    if ((mask & (1 << w)) !== 0) out.push(w);
  }
  return out;
}

test("shared schedule fixtures match Go conflict parser", () => {
  for (const v of vectors) {
    const slots = parseScheduleSlots(v.raw);
    assert.equal(slots.length, v.expected.length, `slot count mismatch for ${v.name}`);
    v.expected.forEach((exp, i) => {
      assert.equal(slots[i].day, exp.day, `${v.name}[${i}].day`);
      assert.equal(slots[i].startPeriod, exp.startPeriod, `${v.name}[${i}].startPeriod`);
      assert.equal(slots[i].endPeriod, exp.endPeriod, `${v.name}[${i}].endPeriod`);
      assert.deepEqual(maskToWeeks(slots[i].weekMask), exp.weeks, `${v.name}[${i}].weeks`);
    });
  }
});

test("slotsOverlap and parseCredits", () => {
  const odd = parseScheduleSlots("1-16单周 星期一 3-4节");
  const even = parseScheduleSlots("1-16双周 星期一 3-4节");
  const p14 = parseScheduleSlots("1-16周 星期一 13-15节");
  assert.equal(slotsOverlap(odd, even), false);
  assert.equal(slotsOverlap(odd, parseScheduleSlots("1,3周 星期一 3-4节")), true);
  assert.equal(p14.length, 1);
  assert.equal(parseCredits("2.5"), 2.5);
  assert.equal(parseCredits(""), 0);
});

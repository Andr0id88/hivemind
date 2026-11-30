// How far a plan has come and how long a background task has run, as words.
import { test } from "node:test";
import assert from "node:assert/strict";
import { elapsed, planLine, visible } from "../src/lib/progress.ts";

test("a plan line says done of total and the task now", () => {
  assert.equal(planLine({ done: 7, total: 10, current: "Task 8: novabot options" }), "7 of 10 · Task 8: novabot options");
  assert.equal(planLine({ done: 10, total: 10 }), "10 of 10 · all tasks done");
});

test("elapsed counts seconds, then minutes, then hours", () => {
  const t = Date.parse("2026-10-01T10:00:00Z");
  assert.equal(elapsed("2026-10-01T10:00:00Z", t + 40_000), "0m40s");
  assert.equal(elapsed("2026-10-01T10:00:00Z", t + 252_000), "4m12s");
  assert.equal(elapsed("2026-10-01T10:00:00Z", t + 3_780_000), "1h03m");
  assert.equal(elapsed("2026-10-01T10:00:00Z", t - 5_000), "0m00s"); // a clock a little ahead
});

test("at most max rows, and how many more", () => {
  assert.deepEqual(visible([1, 2, 3], 4), { rows: [1, 2, 3], more: 0 });
  assert.deepEqual(visible([1, 2, 3, 4, 5, 6], 4), { rows: [1, 2, 3, 4], more: 2 });
});

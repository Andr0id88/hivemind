// The Learn line's account of what the sweep's checks threw out.
import { test } from "node:test";
import assert from "node:assert/strict";
import { droppedLine } from "../src/lib/dropreasons.ts";

test("the count, then each reason, most first", () => {
  assert.equal(droppedLine(3, { slug: 1, evidence: 2 }), "3 dropped (evidence 2, slug 1)");
  assert.equal(droppedLine(1, { "low-confidence": 1 }), "1 dropped (low-confidence 1)");
});

test("ties read in name order; a zero is left out", () => {
  assert.equal(droppedLine(2, { type: 1, empty: 1, slug: 0 }), "2 dropped (empty 1, type 1)");
});

test("drops from before reasons were kept are counted as earlier", () => {
  assert.equal(droppedLine(5, { evidence: 2 }), "5 dropped (evidence 2, earlier 3)");
  assert.equal(droppedLine(4, undefined), "4 dropped");
  assert.equal(droppedLine(4, null), "4 dropped");
});

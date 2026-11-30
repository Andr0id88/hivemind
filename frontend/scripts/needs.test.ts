// Unit tests for which waiting agent Ctrl Space j goes to next.
import { test } from "node:test";
import assert from "node:assert/strict";
import { needsOrder, nextNeed } from "../src/lib/needs.ts";

const it = (session: string, state: string, since: string) => ({ agent: "claude", session, state, since });
const items = [
  it("w", "working", "2026-10-03T10:00:00Z"),
  it("i-new", "idle", "2026-10-03T10:05:00Z"),
  it("p-new", "permission", "2026-10-03T10:04:00Z"),
  it("i-old", "idle", "2026-10-03T10:01:00Z"),
  it("p-old", "permission", "2026-10-03T10:02:00Z"),
  it("r", "ready", "2026-10-03T09:00:00Z"),
];

test("permission first, then finished turns, the longest waiting first; others are not waiting", () => {
  assert.deepEqual(needsOrder(items).map((i) => i.session), ["p-old", "p-new", "i-old", "i-new"]);
});

test("from elsewhere, the first one", () => {
  assert.equal(nextNeed(items, "w")?.session, "p-old");
  assert.equal(nextNeed(items, "")?.session, "p-old");
});

test("from a waiting one, the one after it, wrapping around", () => {
  assert.equal(nextNeed(items, "p-old")?.session, "p-new");
  assert.equal(nextNeed(items, "i-old")?.session, "i-new");
  assert.equal(nextNeed(items, "i-new")?.session, "p-old");
});

test("one waiting: it, also from itself; none waiting: nothing", () => {
  const one = [it("a", "idle", "2026-10-03T10:00:00Z"), it("b", "working", "2026-10-03T10:00:00Z")];
  assert.equal(nextNeed(one, "b")?.session, "a");
  assert.equal(nextNeed(one, "a")?.session, "a");
  assert.equal(nextNeed([it("b", "working", "2026-10-03T10:00:00Z")], ""), null);
});

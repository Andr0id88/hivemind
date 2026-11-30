// Unit tests for what agent activity makes the background do.
import { test } from "node:test";
import assert from "node:assert/strict";
import { Activity } from "../src/lib/activity.ts";

const agents = (claude: number, codex = 0) => [
  { id: "claude", today: { tokens: claude } }, { id: "codex", today: { tokens: codex } }];
const item = (session: string, state: string, agent = "claude") => ({ agent, session, state });

test("the first status is a baseline, then rising tokens spark by how much", () => {
  const a = new Activity();
  assert.deepEqual(a.status(agents(5_000_000, 10)), []);
  const small = a.status(agents(5_000_100, 10));
  assert.equal(small.length, 1);
  assert.equal(small[0].kind, "spark");
  assert.equal(small[0].agent, "claude");
  const big = a.status(agents(6_000_100, 10));
  assert.ok(big[0].kind === "spark" && small[0].kind === "spark" && big[0].strength > small[0].strength);
  assert.ok(big[0].kind === "spark" && big[0].strength <= 1);
  assert.deepEqual(a.status(agents(6_000_100, 10)), [], "no change, no spark");
});

test("a new day's lower count is a new baseline, not a spark", () => {
  const a = new Activity();
  a.status(agents(9_000_000));
  assert.deepEqual(a.status(agents(200)), []);
  assert.equal(a.status(agents(5_000)).length, 1);
});

test("a finished turn rings once; already idle sessions do not", () => {
  const a = new Activity();
  assert.deepEqual(a.inbox([item("s1", "working"), item("s2", "idle")]), []);
  assert.deepEqual(a.inbox([item("s1", "idle"), item("s2", "idle")]), [{ kind: "ring", agent: "claude", session: "s1" }]);
  assert.deepEqual(a.inbox([item("s1", "idle"), item("s2", "idle")]), []);
});

test("waiting for permission glows until answered or gone, also when first seen", () => {
  const a = new Activity();
  assert.deepEqual(a.inbox([item("s1", "permission", "codex")]), [{ kind: "wait", session: "s1", agent: "codex", on: true }]);
  assert.deepEqual(a.inbox([item("s1", "permission", "codex")]), []);
  assert.deepEqual(a.inbox([item("s1", "working", "codex")]), [{ kind: "wait", session: "s1", agent: "codex", on: false }]);
  a.inbox([item("s1", "permission", "codex")]);
  assert.deepEqual(a.inbox([]), [{ kind: "wait", session: "s1", agent: "codex", on: false }]);
});

test("working sessions are counted per agent", () => {
  const a = new Activity();
  a.inbox([item("s1", "working"), item("s2", "working"), item("s3", "working", "codex"), item("s4", "idle", "codex")]);
  assert.deepEqual(a.working(), { claude: 2, codex: 1 });
});

test("the sessions waiting now, for a background that starts later", () => {
  const a = new Activity();
  a.inbox([item("s1", "permission"), item("s2", "working"), item("s3", "permission", "codex")]);
  assert.deepEqual(a.waiting(), [{ session: "s1", agent: "claude" }, { session: "s3", agent: "codex" }]);
});

test("the running sessions with their project, for a background that gives each one a node", () => {
  const a = new Activity();
  a.inbox([{ ...item("s1", "working"), project: "/home/u/repo/hivemind" }, item("s2", "idle", "codex")]);
  assert.deepEqual(a.sessions(), [
    { session: "s1", agent: "claude", state: "working", project: "/home/u/repo/hivemind" },
    { session: "s2", agent: "codex", state: "idle", project: "" },
  ]);
});

// The Activity view's arithmetic: where a period starts, which timeline step
// a command is, and how many rows a refresh found above the ones shown.
import { test } from "node:test";
import assert from "node:assert/strict";
import { asked, dirOf, projectOf, newAbove, nearestStep, since, total } from "../src/lib/cmdview.ts";

test("today starts at local midnight; the others count days back; all is no limit", () => {
  const now = new Date(2026, 9, 4, 15, 30).getTime();
  assert.equal(since("today", now), new Date(2026, 9, 4).toISOString());
  assert.equal(since("7d", now), new Date(now - 7 * 864e5).toISOString());
  assert.equal(since("30d", now), new Date(now - 30 * 864e5).toISOString());
  assert.equal(since("all", now), "0001-01-01T00:00:00Z");
});

test("the step is the tool call nearest the command's time, not a prompt beside it", () => {
  const steps = [
    { at: "2026-10-04T10:00:00Z", kind: "prompt" },
    { at: "2026-10-04T10:00:05Z", kind: "tool" },
    { at: "2026-10-04T10:00:09Z", kind: "turn" },
    { at: "2026-10-04T10:00:10Z", kind: "tool" },
  ];
  assert.equal(nearestStep(steps, "2026-10-04T10:00:09.500Z"), 3);
  assert.equal(nearestStep(steps, "2026-10-04T10:00:00Z"), 1);
  assert.equal(nearestStep([{ at: "2026-10-04T10:00:00Z", kind: "prompt" }], "2026-10-04T10:00:00Z"), -1);
  assert.equal(nearestStep([], "2026-10-04T10:00:00Z"), -1);
});

test("new rows are those above the first one shown", () => {
  const r = (k: string) => ({ agent: "claude", key: k });
  assert.equal(newAbove([r("b"), r("a")], [r("d"), r("c"), r("b"), r("a")]), 2);
  assert.equal(newAbove([r("b"), r("a")], [r("b"), r("a")]), 0);
  assert.equal(newAbove([], [r("a")]), 0);
  // The first one shown is gone (a reread): nothing to say.
  assert.equal(newAbove([r("x")], [r("b"), r("a")]), 0);
});

test("All asks for commands and file writes; Commands for commands alone; the rest as they are", () => {
  assert.deepEqual(asked(""), { status: "", writes: true });
  assert.deepEqual(asked("commands"), { status: "", writes: false });
  assert.deepEqual(asked("failed"), { status: "failed", writes: false });
  assert.deepEqual(asked("writes"), { status: "writes", writes: false });
});

test("the total shown is the count of what is asked for", () => {
  const c = { total: 10, failed: 2, blocked: 1, risky: 3, writes: 4 };
  assert.equal(total("", c), 14);
  assert.equal(total("commands", c), 10);
  assert.equal(total("failed", c), 2);
  assert.equal(total("writes", c), 4);
});

test("a written file's directory", () => {
  assert.equal(dirOf("/repo/x/main.go"), "/repo/x");
  assert.equal(dirOf("/main.go"), "/");
  assert.equal(dirOf("main.go"), "");
});

test("a file's project is the deepest known one it is in, else its own directory", () => {
  const dirs = ["/home/a/repo", "/home/a/repo/web", "/home/a/repository"];
  assert.equal(projectOf("/home/a/repo/web/src/x.ts", dirs), "/home/a/repo/web");
  assert.equal(projectOf("/home/a/repo/go.mod", dirs), "/home/a/repo");
  assert.equal(projectOf("/home/a/repository2/x", dirs), "/home/a/repository2");
  assert.equal(projectOf("/etc/hosts", []), "/etc");
});

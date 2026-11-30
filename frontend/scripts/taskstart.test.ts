// A task is made, then its agent is started: when only the second fails,
// the task is kept for a retry, never made a second time.
import { test } from "node:test";
import assert from "node:assert/strict";
import { startTask } from "../src/lib/taskstart.ts";

test("both work: the task, started", async () => {
  const r = await startTask(async () => ({ id: "t1" }), async () => {});
  assert.deepEqual(r, { task: { id: "t1" }, launchError: null });
});

test("the agent does not start: the task is kept, with why", async () => {
  let made = 0;
  // A backend error is an object with a message, not an Error: it comes
  // back as it was, for the view to word.
  const err = { message: "no tmux" };
  const r = await startTask(async () => { made++; return { id: "t1" }; }, async () => { throw err; });
  assert.equal(made, 1);
  assert.deepEqual(r.task, { id: "t1" });
  assert.equal(r.launchError, err);
});

test("the task is not made: that error is the caller's, nothing was started", async () => {
  let launched = 0;
  await assert.rejects(startTask(async () => { throw new Error("dirty repo"); }, async () => { launched++; }), /dirty repo/);
  assert.equal(launched, 0);
});

// Where a piece of work stands, from its task and its board item (either
// may be missing): the Work view's groups.
import { test } from "node:test";
import assert from "node:assert/strict";
import { STAGES, stageOf } from "../src/lib/workstage.ts";

const task = (live: string, state = "open") => ({ live, state });
const item = (state: string) => ({ state });

test("closed work is done, whoever started it", () => {
  assert.equal(stageOf(task("stopped", "merged")), "done");
  assert.equal(stageOf(task("idle", "discarded"), item("running")), "done");
  assert.equal(stageOf(undefined, item("failed")), "done");
  assert.equal(stageOf(undefined, item("done")), "done");
});

test("a board item without a task yet is queued, or starting", () => {
  assert.equal(stageOf(undefined, item("queued")), "queued");
  assert.equal(stageOf(undefined, item("running")), "running");
});

test("an agent asking permission needs you, whatever the board says", () => {
  assert.equal(stageOf(task("permission")), "needs");
  assert.equal(stageOf(task("permission"), item("review")), "needs");
});

test("the board's review and ready stages", () => {
  assert.equal(stageOf(task("stopped"), item("review")), "review");
  assert.equal(stageOf(task("stopped"), item("ready")), "needs");
  assert.equal(stageOf({...task("stopped"),checkReady:true}, item("ready")), "ready");
  assert.equal(stageOf({...task("working"),checkReady:true}), "running");
});

test("a turn that ended needs you; a working agent runs; no agent is stopped", () => {
  assert.equal(stageOf(task("idle")), "needs");
  assert.equal(stageOf(task("working")), "running");
  assert.equal(stageOf(task("pending")), "running");
  assert.equal(stageOf(task("ready")), "running");
  assert.equal(stageOf(task("stopped")), "stopped");
  assert.equal(stageOf(task("idle"), item("running")), "needs");
});

test("the groups in the order shown", () => {
  assert.deepEqual(STAGES.map((s) => s.id), ["needs", "running", "review", "ready", "stopped", "queued", "done"]);
});

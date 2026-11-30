import { test } from "node:test";
import assert from "node:assert/strict";
import { busy, screenMotion } from "../src/lib/hive/screen.ts";
import { Hive } from "../src/lib/hive/sim.ts";

test("five connected workers have rain; standby remains distinct from work", () => {
  const states = ["working", "pending", "idle", "ready", "permission"];
  const profiles = states.map(s => screenMotion(s, true));
  assert.ok(profiles.every(p => p.speed > 0));
  assert.deepEqual(profiles[0], profiles[1], "tool-running agents are busy too");
  assert.ok(profiles[2].speed < profiles[0].speed && profiles[2].opacity < profiles[0].opacity);
  assert.ok(profiles[4].speed < profiles[2].speed);
  for (const state of states) assert.equal(screenMotion(state, false).speed, 0);
});

test("pending tool work sends signals while standby does not", () => {
  const h = new Hive(() => .5); h.heartbeat = false;
  h.sync(["pending", "idle", "ready"].map((state, i) => ({ session: String(i), agent: "codex", project: "test", state })));
  const slots = new Set<number>();
  for (let i = 0; i < 300; i++) { h.step(.1); for (const l of h.lights) slots.add(l.slot); }
  assert.deepEqual([...slots], [0]);
  assert.equal(busy("permission"), false);
});

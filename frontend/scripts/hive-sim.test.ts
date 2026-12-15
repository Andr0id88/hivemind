// Unit tests for the live hive's life (no canvas here).
import { test } from "node:test";
import assert from "node:assert/strict";
import { Hive, LEVELS, type Level, type Session } from "../src/lib/hive/sim.ts";

function seeded(seed = 5) {
  return () => { seed |= 0; seed = (seed + 0x6d2b79f5) | 0; let t = Math.imul(seed ^ (seed >>> 15), 1 | seed); t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t; return ((t ^ (t >>> 14)) >>> 0) / 4294967296; };
}
const s = (session: string, state = "working", agent = "claude", project = "hivemind"): Session => ({ session, agent, project, state });
const make = (level: Level = "normal", heartbeat = false) => { const h = new Hive(seeded()); h.level = level; h.heartbeat = heartbeat; return h; };
const run = (h: Hive, seconds: number, sessions?: Session[], each?: () => void) => {
  for (let t = 0; t < seconds; t += 1 / 30) { if (sessions) h.sync(sessions); h.step(1 / 30); each?.(); }
};

test("overflow changes request a redraw even when all visible workers are idle", () => {
  const h = make("off", false), sessions = Array.from({length: 15}, (_, i) => s(String(i), "idle"));
  h.sync(sessions.slice(0, 12));
  assert.equal(h.sync(sessions), true);
  assert.equal(h.overflow, 3);
  assert.equal(h.sync(sessions), false);
  assert.equal(h.sync(sessions.slice(0, 12)), true);
  assert.equal(h.overflow, 0);
});

test("each session gets a node, in slot order, kept while it lives", () => {
  const h = make();
  assert.equal(h.sync([s("a"), s("b")]), true);
  assert.deepEqual(h.nodes.map((n) => [n.session, n.slot]), [["a", 0], ["b", 1]]);
  run(h, 2, [s("b"), s("a")]);
  assert.deepEqual(h.nodes.map((n) => [n.session, n.slot]), [["a", 0], ["b", 1]]);
});

test("a node rises in and sinks away; a freed slot goes to the next session", () => {
  const h = make();
  h.sync([s("a"), s("b")]);
  assert.equal(h.nodes[0].spawn, 0);
  assert.equal(h.step(0.6), true, "rising moves the layout");
  run(h, 1);
  assert.ok(h.nodes.every((n) => n.spawn === 1));
  assert.equal(h.step(1 / 30), false, "risen: nothing moves");
  h.sync([s("b"), s("c")]);
  assert.ok(h.nodes.find((n) => n.session === "a")!.leaving);
  assert.equal(h.nodes.find((n) => n.session === "c")!.slot, 2, "a's slot is still taken while it sinks");
  run(h, 1.2, [s("b"), s("c")]);
  assert.equal(h.nodes.find((n) => n.session === "a"), undefined);
  h.sync([s("b"), s("c"), s("d")]);
  assert.equal(h.nodes.find((n) => n.session === "d")!.slot, 3, "a's slot is kept for it a minute");
  run(h, 61, [s("b"), s("c"), s("d")]);
  h.sync([s("b"), s("c"), s("d"), s("e")]);
  assert.equal(h.nodes.find((n) => n.session === "e")!.slot, 0, "then the next session gets it");
});

test("a session that flaps keeps its node and slot", () => {
  const h = make();
  run(h, 2, [s("a"), s("b")]);
  h.sync([s("b")]);
  h.step(0.2);
  h.sync([s("a"), s("b")]);
  const a = h.nodes.filter((n) => n.session === "a");
  assert.equal(a.length, 1);
  assert.equal(a[0].slot, 0);
  assert.equal(a[0].leaving, false);
});

test("only working sessions send light in their agent's colour, along their own cables", () => {
  const h = make("normal", false);
  run(h, 30, [s("a", "idle")]);
  assert.equal(h.sent, 0);
  const w = make("normal", false);
  const agents = new Set<string>(), slots = new Set<number>();
  run(w, 30, [s("a", "idle"), s("b", "working", "codex")], () => w.lights.forEach((l) => { agents.add(l.agent); slots.add(l.slot); }));
  assert.ok(w.sent > 0);
  assert.deepEqual([...agents], ["codex"]);
  assert.deepEqual([...slots], [1]);
});

test("the heartbeat belongs to the core and never implies work on an idle cable", () => {
  for (const level of ["calm", "normal", "lively"] as Level[]) {
    const h = make(level, true);
    run(h, 30, [s("one", "idle"), s("two", "permission")]);
    assert.equal(h.sent, 0);
    assert.ok(h.animating);
  }
});

test("a light runs to the end of its cable and flashes the node", () => {
  const h = make();
  run(h, 2, [s("a", "working")]);
  let flashed = false;
  run(h, 10, [s("a", "working")], () => { flashed ||= h.nodes[0].flash > 0; });
  assert.ok(flashed);
  assert.ok(h.lights.every((l) => l.d < l.len));
});

test("a token jump bursts along that agent's cables, brighter and faster; no node, no burst", () => {
  const h = make();
  run(h, 2, [s("a", "idle", "codex"), s("b", "idle", "claude")]);
  h.apply({ kind: "spark", agent: "copilot", strength: 1 });
  assert.equal(h.lights.length, 0);
  h.apply({ kind: "spark", agent: "codex", strength: 1 });
  assert.equal(h.lights.length, 1);
  const l = h.lights[0];
  assert.equal(l.slot, 0);
  assert.equal(l.agent, "codex");
  assert.equal(l.strength, 1);
  assert.ok(l.speed > 320 * LEVELS.normal.speed);
});

test("a finished turn flashes its node", () => {
  const h = make();
  run(h, 2, [s("a", "idle")]);
  h.apply({ kind: "ring", agent: "claude", session: "a" });
  assert.equal(h.nodes[0].flash, 1);
  assert.equal(h.nodes[0].agent, "claude");
});

test("a session that ends takes its light with it", () => {
  const h = make();
  run(h, 4, [s("a", "working")]);
  h.apply({ kind: "spark", agent: "claude", strength: 1 });
  assert.ok(h.lights.length > 0);
  run(h, 2, []);
  assert.equal(h.nodes.length, 0);
  assert.equal(h.lights.length, 0);
});

test("off: nodes come and go at once, nothing moves", () => {
  const h = make("off", true);
  assert.equal(h.sync([s("a"), s("b")]), true);
  assert.ok(h.nodes.every((n) => n.spawn === 1));
  h.apply({ kind: "spark", agent: "claude", strength: 1 });
  h.apply({ kind: "ring", agent: "claude", session: "a" });
  assert.equal(h.step(1), false);
  assert.equal(h.lights.length + h.sent, 0);
  assert.equal(h.nodes[0].flash, 0);
  assert.equal(h.sync([s("b")]), true);
  assert.deepEqual(h.nodes.map((n) => n.session), ["b"]);
  assert.equal(h.sync([s("b")]), false, "nothing changed");
  assert.equal(h.sync([s("b", "permission")]), true, "a state change is drawn too");
});

test("switching off mid-rise or mid-sink leaves nothing half-way", () => {
  const h = make("calm");
  h.sync([s("a"), s("b")]);
  h.step(0.3);
  h.sync([s("a")]);
  h.step(0.3);
  h.level = "off";
  h.step(0.1);
  assert.deepEqual(h.nodes.map((n) => [n.session, n.spawn]), [["a", 1]]);
  h.level = "calm";
  run(h, 1, [s("a"), s("c")]);
  assert.ok(h.nodes.every((n) => n.spawn > 0));
});

test("beyond twelve sessions the rest are counted for the hub", () => {
  const h = make();
  h.sync(Array.from({ length: 14 }, (_, i) => s(`s${i}`)));
  assert.equal(h.nodes.length, 12);
  assert.equal(h.overflow, 2);
});

test("the logo's shine comes and goes", () => {
  const h = make("lively");
  let seen = false;
  run(h, 20, [], () => { seen ||= h.shine > 0; });
  assert.ok(seen);
  assert.equal(h.shine === -1 || h.shine >= 0, true);
});

test("a session gone for a whole inbox read comes back to its own slot", () => {
  const h = make();
  run(h, 2, [s("a"), s("b")]);
  h.sync([s("b")]);
  run(h, 5);
  assert.equal(h.nodes.find((n) => n.session === "a"), undefined, "a sank away");
  h.sync([s("b"), s("c")]);
  assert.notEqual(h.nodes.find((n) => n.session === "c")!.slot, 0, "a's slot is kept for it a while");
  h.sync([s("a"), s("b"), s("c")]);
  assert.equal(h.nodes.find((n) => n.session === "a")!.slot, 0);
});

test("a slot kept for a session that left is given out after a minute", () => {
  const h = make();
  run(h, 2, [s("a"), s("b")]);
  h.sync([s("b")]);
  run(h, 65);
  h.sync([s("b"), s("c")]);
  assert.equal(h.nodes.find((n) => n.session === "c")!.slot, 0);
});

test("when every other slot is taken, a kept slot is given out", () => {
  const h = make();
  run(h, 2, Array.from({ length: 12 }, (_, i) => s(`s${i}`)));
  h.sync(Array.from({ length: 11 }, (_, i) => s(`s${i + 1}`)));
  run(h, 2);
  h.sync([...Array.from({ length: 11 }, (_, i) => s(`s${i + 1}`)), s("new")]);
  assert.equal(h.nodes.find((n) => n.session === "new")!.slot, 0);
});

test("a frame is needed only while something moves", () => {
  const h = make("calm", false);
  run(h, 4, [s("a", "idle")]);
  assert.equal(h.animating, true, "connected idle workers retain standby rain");
  h.apply({ kind: "ring", agent: "claude", session: "a" });
  assert.equal(h.animating, true, "a flash fades");
  run(h, 2, [s("a", "idle")]);
  assert.equal(h.animating, true, "standby continues after the flash");
  h.sync([s("a", "permission")]);
  assert.equal(h.animating, true, "a waiting node breathes");
  h.sync([s("a", "idle"), s("b", "idle")]);
  assert.equal(h.animating, true, "a node rises");
  const n = make("normal", false);
  run(n, 4, [s("a", "working")]);
  assert.equal(n.animating, true, "a working screen flickers above calm");
  const off = make("off", true);
  off.sync([s("a", "permission")]);
  assert.equal(off.animating, false, "off never animates");
});

test("the living core keeps breathing while idle, but respects heartbeat and motion switches", () => {
  for (const level of ["calm", "normal", "lively"] as Level[]) {
    const h = make(level, true);
    run(h, 4);
    assert.equal(h.animating, true, `${level}: the core breathes even without workers`);
    h.heartbeat = false;
    assert.equal(h.animating, false, `${level}: disabled idle heartbeat lets the renderer rest`);
    h.sync([s("worker")]);
    run(h, 4);
    assert.equal(h.animating, true, `${level}: a working terminal and its core remain alive`);
    h.level = "off";
    h.heartbeat = true;
    h.step(0);
    assert.equal(h.animating, false, "reduced motion wins over both working nodes and heartbeat");
  }
});

test("ambiguous token changes illuminate the shared hub, never a guessed session", () => {
  for (const extra of [0, 11]) {
    const h = make();
    run(h, 3, [s("one", "idle"), ...Array.from({length:extra}, (_, i) => s(String(i), "idle", "codex")), s("two","idle")]);
    h.apply({kind:"spark", agent:"claude", strength:1});
    assert.equal(h.lights.length, 0);
    assert.equal(h.sharedAge, 0);
    h.step(.05);
    assert.ok(h.sharedAge > 0);
    h.level = "off"; h.step(0);
    assert.equal(h.animating, false);
    h.level = "normal";
    assert.ok(h.sharedAge > 2, "no replay when motion resumes");
  }
});

test("an identified burst returns on the same worker and clears both cables", () => {
  const h = make();
  run(h, 2, [s("only", "idle")]);
  h.apply({kind:"spark", agent:"claude", strength:1});
  const out = h.lights[0].tube;
  let reply = false;
  run(h, 3, undefined, () => {
    for (const light of h.lights) {
      assert.equal(light.slot, 0);
      if (light.reverse) { reply = true; assert.notEqual(light.tube, out); }
    }
  });
  assert.ok(reply);
  assert.equal(h.lights.length, 0);
});

test("standby screens slow down without slowing live activity", () => {
  const h = make("normal", true);
  run(h, 3, [s("one","idle")]);
  assert.ok(h.fps > 0 && h.fps < LEVELS.normal.fps);
  h.sync([s("one")]);
  assert.equal(h.fps, LEVELS.normal.fps);
  h.level = "off";
  assert.equal(h.fps, 0);
});

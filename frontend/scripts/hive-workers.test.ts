import { test } from "node:test";
import assert from "node:assert/strict";
import { Activity } from "../src/lib/activity.ts";
import { Hive } from "../src/lib/hive/sim.ts";

const screen = (id: string, project = "/example/app", agent = "codex") => ({
  id,
  agent,
  project,
  pane: { id: "%" + id, session: "test", window: "@" + id, socket: "workspace" },
});
const turn = (session: string, state = "working", project = "/example/app") => ({
  session,
  state,
  project,
  agent: "codex",
  discovery: "codex-daemon" as const,
});

test("two open Codex tabs keep both slots across prompts, permission and idle", () => {
  const a = new Activity();
  const hive = new Hive(() => 0.5);
  const screens = [screen("1"), screen("2", "/other/app")];
  a.inbox([], screens);
  hive.sync(a.sessions());
  for (let i = 0; i < 15; i++) hive.step(0.1);
  const seats = () => hive.nodes.map((n) => [n.project, n.slot, n.spawn, n.leaving]);
  const original = [
    ["/example/app", 0, 1, false],
    ["/other/app", 1, 1, false],
  ];
  assert.deepEqual(seats(), original);
  for (const state of ["working", "permission", "working", "standby"]) {
    a.inbox(state === "standby" ? [] : [turn("thread", state, "/other/app")], screens.slice().reverse());
    hive.sync(a.sessions());
    assert.deepEqual(seats(), original);
    assert.deepEqual(
      hive.nodes.map((n) => n.state),
      ["standby", state]
    );
  }
  a.inbox([], screens.slice(1));
  hive.sync(a.sessions());
  for (let i = 0; i < 12; i++) hive.step(0.1);
  assert.deepEqual(seats(), original.slice(1));
  hive.apply({ kind: "spark", agent: "codex", strength: 1 });
  assert.equal(hive.lights.length, 0, "a token total cannot prove an unlinked idle terminal worked");
  assert.equal(hive.sharedAge, 0);
});

test("same-project Codex activity counts once without assigning threads to panes", () => {
  const a = new Activity();
  const tabs = [screen("1"), screen("2")];
  a.inbox([turn("A")], tabs);
  const seats = a.sessions().map((n) => n.session);
  assert.equal(new Set(seats).size, 2);
  assert.deepEqual(
    a
      .sessions()
      .map((n) => n.state)
      .sort(),
    ["standby", "working"]
  );
  a.inbox([turn("B", "permission"), turn("A")], tabs.slice().reverse());
  assert.deepEqual(
    a.sessions().map((n) => n.session),
    seats
  );
  assert.deepEqual(
    a
      .sessions()
      .map((n) => n.state)
      .sort(),
    ["permission", "working"]
  );
  assert.deepEqual(a.waiting(), [{ agent: "codex", session: "B" }]);
  assert.deepEqual(a.working(), { codex: 1 });
  a.inbox([{ ...turn("B", "pending"), stale: true }], tabs);
  assert.deepEqual(
    a.sessions().map((n) => n.state),
    ["standby", "standby"]
  );
  a.inbox([turn("A"), turn("B")], []);
  assert.equal(a.sessions().length, 2, "independent active conversations remain visible");
});

test("directly identified sessions stay distinct and no extra worker claims their screen", () => {
  const a = new Activity();
  const known = screen("1", "/example/app", "claude");
  const item = { session: "real", state: "working", agent: known.agent, pane: known.pane, project: known.project };
  a.inbox([item], [known, screen("2", known.project, "claude")]);
  assert.equal(a.sessions().length, 2);
  assert.equal(a.sessions().find((n) => n.state === "working")?.session, "real");
  assert.deepEqual(a.inbox([{ ...item, state: "idle" }], []), [{ kind: "ring", agent: "claude", session: "real" }]);
  assert.equal(a.sessions().length, 1);
  a.inbox([{ ...item, pane: { ...item.pane, socket: "outside" } }], [known]);
  assert.equal(a.sessions().length, 2, "different tmux servers may reuse pane IDs");
});

test("stale daemon rows never keep closed terminals on screen", () => {
  const a = new Activity();
  const stale = { ...turn("old", "pending"), stale: true };
  a.inbox([stale, turn("fresh")], [screen("1")]);
  assert.deepEqual(
    a.sessions().map((n) => n.state),
    ["working"]
  );
  a.inbox([stale], []);
  assert.deepEqual(a.sessions(), []);
});

test("a daemon completion flashes the hub without attributing it to a particular pane", () => {
  const a = new Activity(),
    hive = new Hive();
  const tabs = [screen("1"), screen("2")];
  a.inbox([turn("root")], tabs);
  hive.sync(a.sessions());
  const pulses = a.inbox([turn("root", "idle")], tabs);
  for (const pulse of pulses) hive.apply(pulse);
  assert.equal(hive.sharedAge, 0);
  assert.ok(hive.nodes.every((n) => n.flash === 0));
});

test("approval and working sessions displace standby workers at capacity, preserving other slots", () => {
  for (const level of ["normal", "off"] as const) {
    const a = new Activity(),
      hive = new Hive();
    hive.level = level;
    const tabs = Array.from({ length: 14 }, (_, i) => screen(String(i), "/example/" + i));
    const sync = () => hive.sync(a.sessions());
    a.inbox([], tabs);
    sync();
    const slots = new Map(hive.nodes.map((n) => [n.project, n.slot]));
    const working = turn("run", "working", tabs[12].project);
    const approval = turn("ask", "permission", tabs[13].project);
    a.inbox([working, approval], tabs);
    sync();
    for (let i = 0; i < 25; i++) hive.step(0.1);
    sync();
    assert.equal(hive.nodes.length, 12);
    assert.equal(hive.overflow, 2);
    assert.ok(hive.nodes.some((n) => n.state === "permission" && !n.leaving));
    assert.ok(hive.nodes.some((n) => n.state === "working" && !n.leaving));
    for (const node of hive.nodes.filter((n) => n.state === "standby")) assert.equal(node.slot, slots.get(node.project));
    a.inbox([approval, working], tabs.slice().reverse());
    assert.equal(sync(), false, "reordered input does not evict equally important workers");
  }
});

test("a permission request remains visible even if twelve other projects are busy", () => {
  const hive = new Hive();
  hive.level = "off";
  const busy = Array.from({ length: 12 }, (_, i) => turn(String(i)));
  hive.sync(busy);
  hive.sync([...busy, turn("next", "permission")]);
  assert.ok(hive.nodes.some((n) => n.state === "permission"));
  assert.equal(hive.overflow, 1);
});

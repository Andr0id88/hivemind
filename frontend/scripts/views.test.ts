// The sidebar's view list from views.order and views.hidden: the same rules
// as SettingsService.Views in Go.
import { test } from "node:test";
import assert from "node:assert/strict";
import { VIEWS, views, viewHidden, setViewHidden } from "../src/lib/viewlist.ts";

const ids = (o: string[], h: string[]) => views(o, h).map((v) => v.id);

test("no settings: the built-in order", () => {
  assert.deepEqual(ids([], []), VIEWS.map((v) => v.id));
});

test("order first, the rest after in built-in order, unknown dropped, hidden removed", () => {
  assert.deepEqual(ids(["hive", "nosuch", "overview"], ["brain", "sessions"]),
    ["hive", "overview", "terminals", "sessions", "brain"]);
});

test("a view the saved order does not name still shows (added in a later release)", () => {
  const all = VIEWS.map((v) => v.id);
  assert.deepEqual(ids(all.slice(0, -1), []), all);
});

test("a repeated id counts once", () => {
  assert.equal(ids(["hive", "hive"], []).filter((v) => v === "hive").length, 1);
});

test("the view at start: a named one, the last one used, or the Overview", async () => {
  const { startView } = await import("../src/lib/viewlist.ts");
  assert.equal(startView("overview", "hive"), "overview");
  assert.equal(startView("brain", "hive"), "brain");
  assert.equal(startView("last", "hive"), "hive");
  assert.equal(startView("last", "settings"), "settings");
  assert.equal(startView("last", ""), "overview");
  assert.equal(startView("last", "nosuch"), "overview");
  assert.equal(startView("nosuch", "hive"), "overview");
  // The Board is part of Work now: where it was asked for, Work opens.
  assert.equal(startView("board", ""), "tasks");
  assert.equal(startView("last", "board"), "tasks");
});

test("Merged hubs retain stable destination IDs", () => {
  assert.equal(VIEWS.some((v) => (v.id as string) === "board"), false);
  assert.equal(VIEWS.some((v) => v.id === "tasks"), false);
  assert.equal(VIEWS.find(v => v.id === "hive")?.name, "Work");
  assert.equal(VIEWS.find(v => v.id === "brain")?.name, "Knowledge");
  assert.equal(VIEWS.some(v => v.id === "config"), false);
});

test('legacy Work ordering, visibility and startup remain reachable without rewriting preferences', async () => {
 assert.deepEqual(ids(['analytics','tasks','hive'],[]).slice(0,2),['overview','hive']);
 assert.equal(ids([],['hive']).includes('hive'),true);
 assert.equal(ids([],['tasks']).includes('hive'),true);
 assert.equal(ids([],['hive','tasks']).includes('hive'),false);
 assert.equal(viewHidden('hive',setViewHidden('hive',[],true)),true);
 assert.deepEqual(setViewHidden('hive',['hive','tasks','brain'],false),['brain']);
 const {startView}=await import('../src/lib/viewlist.ts');
 assert.equal(startView('last','tasks'),'tasks');
});

test('merged views preserve visible legacy sections and keep deep links', async()=>{
 const {startView}=await import('../src/lib/viewlist.ts');
 for(const [hub,alias] of [['overview','analytics'],['sessions','commands'],['brain','config']]) {
  assert.equal(startView('last',alias),alias);
  assert.equal(ids([alias,hub],[])[0],hub);
  assert.equal(ids([],[hub]).includes(hub),true);
  assert.equal(ids([],[alias]).includes(hub),true);
  assert.equal(ids([],[hub,alias]).includes(hub),false);
  assert.equal(viewHidden(hub,setViewHidden(hub,[],true)),true);
  assert.deepEqual(setViewHidden(hub,[hub,alias,'unrelated'],false),['unrelated']);
 }
});

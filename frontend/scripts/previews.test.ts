// Compile the actual rune module for Node and replace only its RPC/navigation
// imports. The state transitions are the same ones used by the viewer.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import ts from "typescript";
import { compileModule } from "svelte/compiler";

let instance = 0;
async function viewer() {
  const source = readFileSync(new URL("../src/lib/previews.svelte.ts", import.meta.url), "utf8")
    .replace('import { errText, service } from "./api/rpc";', `
      export const fixture = { set: null, error: null, sets: [], positions: {}, calls: [] };
      const errText = e => e.message;
      const service = () => async (method, seen, value, on) => {
        fixture.calls.push([method, seen, value]);
        if (fixture.error) throw fixture.error;
        if (method === "Latest" && fixture.latestGate) await fixture.latestGate;
        if (method === "Pick" && fixture.pickGate) await fixture.pickGate;
        if (method === "Pick" && fixture.pickError) throw fixture.pickError;
        if (method === "Pick") return on ? [value] : [];
        if (method === "Latest") return fixture.set?.id === seen ? null : fixture.set;
        if (method === "Picks" && fixture.picksError) throw fixture.picksError;
        if (method === "Picks") return [];
        if (method === "History") { const result = { sets: fixture.sets, problems: [], pendingReviews: fixture.pendingReviews }; if (fixture.historyGate) await fixture.historyGate; return result; }
        if (method === "Open") return fixture.sets.find(s => s.id === seen);
        if (method === "Position") return fixture.positions[seen] ?? null;
        if (method === "Remember") { fixture.positions[seen] = value; return; }
        return null;
      };
    `)
    .replace('import { nav } from "./nav.svelte";', 'export const nav = { preview: false, previewFullscreen: false };');
  const js = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } }).outputText;
  const compiled = compileModule(js, { filename: "previews.svelte.js", generate: "server" }).js.code
    .replace("'svelte/internal/server'", JSON.stringify(import.meta.resolve("svelte/internal/server")));
  return import(`data:text/javascript;base64,${Buffer.from(compiled + `\n// instance ${instance++}`).toString("base64")}`);
}

test("a saved preview loads quietly at startup and can be reopened explicitly", async () => {
  const { fixture, previews, nav } = await viewer();
  fixture.set = { id: "saved", created: new Date(Date.now() - 60000).toISOString(), pick: false, items: [{ kind: "image", name: "scene.png" }] };
  await previews.refresh();
  assert.equal(previews.set.id, "saved");
  assert.equal(previews.mode, "large");
  assert.equal(previews.pending, false);
  assert.equal(nav.preview, false);
  previews.show("viewer");
  assert.equal(nav.preview, true);
  previews.close();
  await previews.refresh();
  assert.equal(previews.pending, false);
  assert.equal(nav.preview, false);
});

test("a new publication requests opening once, including on the first poll", async () => {
  const { fixture, previews } = await viewer();
  fixture.set = { id: "fresh", created: new Date(Date.now() + 1).toISOString(), pick: false, items: [{ kind: "image", name: "scene.png" }] };
  await previews.refresh();
  assert.equal(previews.pending, true);
  previews.close();
  await previews.refresh();
  assert.equal(previews.pending, false);
  fixture.set = { id: "another", created: new Date(Date.now() + 1).toISOString(), pick: false, items: [{ kind: "image", name: "scene.png" }] };
  await previews.refresh();
  assert.equal(previews.pending, true);
  const restarted = await viewer();
  restarted.fixture.set = { ...fixture.set, created: new Date(Date.now() - 1000).toISOString() };
  await restarted.previews.refresh();
  assert.equal(restarted.previews.pending, false);
});

test("a polling error does not make an old preview new on retry", async () => {
  const { fixture, previews } = await viewer();
  fixture.error = new Error("temporary failure");
  await previews.refresh();
  assert.equal(previews.pollError, "temporary failure");
  fixture.error = null;
  fixture.set = { id: "old", created: new Date(Date.now() - 60000).toISOString(), pick: false, items: [{ kind: "image", name: "scene.png" }] };
  await previews.refresh();
  assert.equal(previews.pollError, "");
  assert.equal(previews.pending, false);
});


test("a multi-item preview opens as a grid and navigates back without closing", async () => {
  const { fixture, previews, nav } = await viewer();
  fixture.set = { id: "set", created: new Date(Date.now() + 1).toISOString(), pick: false,
    items: [{ kind: "image", name: "scene.png" }, { kind: "doc", name: "notes.md" }] };
  await previews.refresh();
  previews.show("viewer");
  assert.equal(previews.mode, "grid");
  previews.open(1);
  assert.equal(previews.mode, "large");
  previews.step(1);
  assert.equal(previews.index, 0);
  previews.back();
  assert.equal(previews.mode, "grid");
  assert.equal(nav.preview, true);
  previews.close();
});


test("incoming publication leaves the open document and position unchanged until chosen", async () => {
  const { fixture, previews, nav } = await viewer();
  fixture.set = { id: "first", created: new Date(Date.now() + 1).toISOString(), pick: true,
    items: [{ kind: "image", name: "a.png" }, { kind: "doc", name: "report.md" }] };
  await previews.refresh();
  previews.show("viewer"); previews.open(1);
  fixture.set = { id: "second", created: new Date(Date.now() + 2).toISOString(), pick: true,
    items: [{ kind: "image", name: "b.png" }] };
  await previews.refresh();
  assert.equal(previews.set.id, "first");
  assert.equal(previews.index, 1);
  assert.equal(previews.mode, "large");
  assert.equal(nav.preview, true);
  assert.equal(previews.incoming.id, "second");
  assert.equal(previews.pending, false);
  await previews.viewIncoming();
  assert.equal(previews.set.id, "second");
  assert.equal(previews.incoming, null);
  assert.equal(fixture.calls.filter(c => c[0] === "Close").length, 0);
});

test("history browsing restores position after restart without completing another review", async () => {
  const { fixture, previews } = await viewer();
  const old = { id: "older", created: "2025-01-01", pick: true,
    items: [{ kind: "image", name: "one.png" }, { kind: "doc", name: "notes.md" }] };
  fixture.sets = [old];
  fixture.positions.older = { index: 1, mode: "large" };
  await previews.select("older");
  assert.equal(previews.index, 1);
  assert.equal(previews.mode, "large");
  await previews.togglePick();
  previews.close();
  await Promise.resolve();
  assert.equal(fixture.calls.some(c => ["Pick", "Close"].includes(c[0])), false);
  assert.deepEqual(fixture.positions.older, { index: 1, mode: "large" });
  const restarted = await viewer();
  restarted.fixture.sets = fixture.sets;
  restarted.fixture.positions = fixture.positions;
  await restarted.previews.select("older");
  assert.equal(restarted.previews.index, 1);
});

test("closing an active published picking review still releases its waiter", async () => {
  const { fixture, previews } = await viewer();
  fixture.set = { id: "waiting", created: new Date(Date.now() + 1).toISOString(), pick: true,
    items: [{ kind: "image", name: "scene.png" }] };
  await previews.refresh(); previews.show("viewer"); previews.close();
  await Promise.resolve();
  assert.deepEqual(fixture.calls.filter(c => c[0] === "Close").map(c => c[1]), ["waiting"]);
});

test("a pre-startup latest review can still pick and release its CLI waiter", async () => {
  const { fixture, previews } = await viewer();
  fixture.set = { id: "waiting-before-start", created: "2025-01-01", pick: true, items: [{ kind: "image", name: "scene.png" }] };
  await previews.refresh(); previews.show("viewer"); await previews.togglePick(); previews.close();
  await new Promise(resolve=>setTimeout(resolve,0));
  assert.equal(previews.pending,false);
  assert.equal(fixture.calls.some(c=>c[0]==="Pick"&&c[1]===fixture.set.id),true);
  assert.equal(fixture.calls.some(c=>c[0]==="Close"&&c[1]===fixture.set.id),true);
});

test("browsing history retains an explicit route back to the unfinished review", async () => {
  const { fixture, previews } = await viewer();
  fixture.set = { id: "active-review", created: new Date(Date.now()+1).toISOString(), pick: true, items: [{ kind: "image", name: "scene.png" }] };
  fixture.sets = [fixture.set,{...fixture.set,id:"old-review"}];
  await previews.refresh(); previews.show("viewer");
  await previews.select("old-review"); previews.close();
  await Promise.resolve();
  assert.equal(fixture.calls.some(c=>c[0]==="Close"),false);
  await previews.resumeReview("active-review");
  assert.equal(previews.set.id,"active-review");
  assert.equal(previews.reviewing,true);
  previews.close(); await new Promise(resolve=>setTimeout(resolve,0));
  assert.deepEqual(fixture.calls.filter(c=>c[0]==="Close").map(c=>c[1]),["active-review"]);
});

const preview=(id,created=new Date(Date.now()+1000).toISOString())=>({id,created,pick:true,items:[{kind:'image',name:'a.png'}]});
const settle=()=>new Promise(r=>setImmediate(r));
test('explicit history selection wins over earlier delayed polling',async()=>{
 const {fixture,previews}=await viewer();let release;
 fixture.latestGate=new Promise(r=>release=r);fixture.set=preview('latest');fixture.sets=[preview('selected','2025-01-01')];
 const polling=previews.refresh();const selection=previews.select('selected');release();
 await Promise.all([polling,selection]);
 assert.equal(previews.set.id,'selected');
});
test('queued picks survive closing and moving to another preview',async()=>{
 const {fixture,previews}=await viewer();let release;
 fixture.set=preview('waiting');await previews.refresh();previews.show("viewer");
 fixture.pickGate=new Promise(r=>release=r);const a=previews.togglePick();await settle();const b=previews.togglePick();
 previews.close();previews.present(preview('next'));release();await Promise.all([a,b]);await settle();
 assert.equal(fixture.calls.filter(c=>c[0]==='Pick'&&c[1]==='waiting').length,2,'queued toggle dropped');
 assert(fixture.calls.some(c=>c[0]==='Close'&&c[1]==='waiting'));
});

test("history restores unfinished reviews after restart without reopening completed picks", async () => {
 const {fixture,previews,nav}=await viewer();
 fixture.set=preview('completed','2025-01-01');fixture.sets=[fixture.set,preview('unfinished','2025-01-01')];fixture.pendingReviews=['unfinished'];
 await previews.refresh();previews.show("viewer");await previews.refreshHistory();
 assert.equal(previews.reviewing,false);
 assert.deepEqual(previews.reviews.map(s=>s.id),['unfinished']);
 nav.previewFullscreen=true;
 await previews.resumeReview('unfinished');
 assert.equal(nav.previewFullscreen,true,'changing sets keeps fullscreen');
 assert.equal(previews.reviewing,true);
 previews.close();await settle();
 assert.deepEqual(fixture.calls.filter(c=>c[0]==='Close').map(c=>c[1]),['unfinished']);
});

test("polling cannot erase an action error and selected items are persisted before close", async () => {
 const {fixture,previews}=await viewer();
 fixture.set={...preview('reading'),items:[{kind:'image',name:'one.png'},{kind:'doc',name:'report.md'}]};
 await previews.refresh();previews.show("viewer");previews.open(1);await previews.remember();
 assert.deepEqual(fixture.positions.reading,{index:1,mode:'large'});
 previews.error='Could not finish preview review';await previews.refresh();
 assert.equal(previews.error,'Could not finish preview review');
});

test("an earlier history snapshot cannot discard a newly presented review", async () => {
 const {fixture,previews}=await viewer();let release;
 fixture.sets=[];fixture.pendingReviews=[];fixture.historyGate=new Promise(r=>release=r);
 const reading=previews.refreshHistory();previews.present(preview('new-review'));
 release();await reading;
 assert.equal(previews.reviewing,true);
 assert.deepEqual(previews.reviews.map(s=>s.id),['new-review']);
});


test("Back to library preserves picks and the unfinished review without completing it", async () => {
  const {fixture,previews,nav}=await viewer();
  fixture.set=preview("reading");fixture.sets=[fixture.set];
  await previews.refresh();previews.show("viewer");await previews.togglePick();
  previews.back();await settle();
  assert.equal(previews.screen,"library");assert.equal(nav.preview,true);
  assert.deepEqual(previews.picks,[0]);
  assert.equal(fixture.calls.some(c=>c[0]==="Close"),false);
  previews.close();await settle();
  assert.equal(fixture.calls.some(c=>c[0]==="Close"),false);
  previews.show();assert.equal(previews.screen,"library");
  await previews.resumeReview("reading");assert.equal(previews.screen,"viewer");
  previews.close();await settle();
  assert.deepEqual(fixture.calls.filter(c=>c[0]==="Close").map(c=>c[1]),["reading"]);
});

test("a publication arriving in an empty open library waits for explicit selection",async()=>{
  const {fixture,previews}=await viewer();
  previews.show();await settle();fixture.set=preview("new");await previews.refresh();
  assert.equal(previews.screen,"library");assert.equal(previews.set,null);
  assert.equal(previews.incoming.id,"new");
  await previews.viewIncoming();assert.equal(previews.screen,"viewer");
  assert.equal(previews.set.id,"new");
});

test('item views persist independently by immutable item name, with delayed callbacks scoped to their set',async()=>{
 const {fixture,previews}=await viewer();
 const a={...preview('set-a'),items:[{kind:'image',name:'a.png'},{kind:'doc',name:'notes.md'}]};
 const b={...preview('set-b'),items:[{kind:'image',name:'a.png'}]};
 fixture.sets=[a,b];await previews.select('set-a');
 previews.updateView('set-a','a.png',{image:{zoom:2,x:.7,y:.4}});
 previews.updateView('set-a','notes.md',{scrollTop:720,readingScale:1.2});
 previews.toggleThumbnails();await previews.remember();
 await previews.select('set-b');
 previews.updateView('set-a','a.png',{image:{zoom:8,x:0,y:0}});
 assert.deepEqual(previews.views,{});
 await previews.select('set-a');
 assert.deepEqual(previews.views['a.png'],{image:{zoom:2,x:.7,y:.4}});
 assert.deepEqual(previews.views['notes.md'],{scrollTop:720,readingScale:1.2});
 assert.equal(previews.thumbnails,true);
 const restarted=await viewer();restarted.fixture.sets=fixture.sets;restarted.fixture.positions=fixture.positions;
 await restarted.previews.select('set-a');assert.deepEqual(restarted.previews.views,previews.views);
});

test('comparison is explicit, image-only and never sends review completion',async()=>{
 const {fixture,previews}=await viewer();
 fixture.set={...preview('compare'),items:[{kind:'image',name:'a.png'},{kind:'image',name:'b.png'},{kind:'doc',name:'notes.md'}]};
 await previews.refresh();previews.show('viewer');previews.open(0);
 previews.compare(0);assert.equal(previews.compareIndex,null);
 previews.compare(2);assert.equal(previews.compareIndex,null);
 previews.compare(1);assert.equal(previews.compareIndex,1);
 await previews.togglePick(1);assert.deepEqual(previews.picks,[1]);
 previews.compare(null);assert.equal(previews.compareIndex,null);
 previews.browse();await settle();assert.equal(fixture.calls.some(c=>c[0]==='Close'),false);
});

test("type-filtered history opens a matching immutable item while All restores the saved position", async () => {
  const { fixture, previews } = await viewer();
  const set = { id: "mixed", pick: true, items: [{ kind: "image", name: "cover.png" }, { kind: "doc", name: "one.md" }, { kind: "doc", name: "two.md" }] };
  fixture.sets = [set];
  fixture.positions.mixed = { index: 0, mode: "grid", views: { "two.md": { scrollTop: 450 } } };
  await previews.select("mixed", "doc");
  assert.equal(previews.index, 1);
  assert.equal(previews.mode, "large");
  assert.equal(previews.set.items.length, 3);
  assert.deepEqual(previews.views["two.md"], { scrollTop: 450 });
  assert.equal(previews.reviewing, false);
  previews.open(2); await previews.remember();
  await previews.select("mixed", "doc");
  assert.equal(previews.index, 2, "remembered matching document retained");
  await previews.select("mixed", "image");
  assert.equal(previews.index, 0);
  assert.equal(previews.mode, "large");
  previews.open(2); await previews.remember();
  await previews.select("mixed");
  assert.equal(previews.index, 2, "All does not force a preferred kind");
  assert.equal(fixture.calls.some(([method]) => method === "Pick" || method === "Close"), false);
});

test("a failed selection read retries the same new publication", async () => {
  const {fixture,previews}=await viewer();
  fixture.set=preview("waiting");
  fixture.picksError=new Error("picks unavailable");
  await previews.refresh();
  assert.match(previews.pollError,/picks unavailable/);
  assert.equal(previews.set,null);
  fixture.picksError=null;
  await previews.refresh();
  assert.equal(previews.set?.id,"waiting");
  assert.equal(previews.pending,true);
  assert.equal(previews.pollError,"");
});

test("a failed queued pick cannot complete an older review or affect its replacement", async () => {
  const {fixture,previews,nav}=await viewer();
  previews.present(preview("waiting"));
  let release;
  fixture.pickGate=new Promise(r=>release=r);
  fixture.pickError=new Error("write failed");
  const pick=previews.togglePick();
  const closed=previews.close();
  previews.present(preview("another"));
  release();
  await Promise.all([pick,closed]);
  assert.equal(nav.preview,true);
  assert.equal(previews.set.id,"another");
  assert.equal(previews.error,"");
  assert(!fixture.calls.some(c=>c[0]==="Close"));
  await previews.close();
  assert.deepEqual(fixture.calls.filter(c=>c[0]==="Close").map(c=>c[1]),["another"]);
});

test("a publication during a history read refreshes the library and pending reviews", async () => {
  const { fixture, previews, nav } = await viewer();
  nav.preview = true;
  let release;
  fixture.historyGate = new Promise(resolve => release = resolve);
  fixture.pendingReviews = [];
  const reading = previews.refreshHistory();
  fixture.set = preview("waiting");
  fixture.sets = [fixture.set];
  fixture.pendingReviews = ["waiting"];
  await previews.refresh();
  release();
  await reading;
  await settle();
  assert.equal(previews.incoming.id, "waiting");
  assert.deepEqual(previews.history.map(s => s.id), ["waiting"]);
  assert.deepEqual(previews.reviews.map(s => s.id), ["waiting"]);
  assert.equal(previews.historyLoading, false);
});

test("opening a newly arrived set from the library clears its banner and stays read-only", async () => {
  const { fixture, previews, nav } = await viewer();
  nav.preview = true;
  fixture.set = preview("arrived");
  fixture.sets = [fixture.set];
  fixture.pendingReviews = ["arrived"];
  await previews.refresh();
  await previews.select("arrived");
  assert.equal(previews.incoming, null);
  assert.equal(previews.reviewing, false);
  assert.deepEqual(previews.reviews.map(s => s.id), ["arrived"]);
  await previews.close();
  assert(!fixture.calls.some(c => c[0] === "Close"));
});

test("a later automatic opening supersedes an older unread banner", async () => {
  const { fixture, previews, nav } = await viewer();
  nav.preview = true;
  fixture.set = preview("earlier");
  await previews.refresh();
  previews.dismiss();
  fixture.set = preview("now");
  await previews.refresh();
  assert.equal(previews.set.id, "now");
  assert.equal(previews.incoming, null);
});

test("a quiet startup preview cannot overwrite another window's reading position", async () => {
  const { fixture, previews } = await viewer();
  const set = { ...preview("shared", "2025-01-01"), pick: false,
    items: [{ kind: "image", name: "one.png" }, { kind: "doc", name: "notes.md" }] };
  fixture.set = set;
  fixture.sets = [set];
  await previews.refresh();
  const saved = { index: 1, mode: "large", views: { "notes.md": { scrollTop: 480 } } };
  fixture.positions.shared = saved;
  previews.show();
  await previews.select("shared");
  assert.equal(previews.index, 1);
  assert.deepEqual(previews.views, saved.views);
  fixture.positions.shared = { index: 0, mode: "grid" };
  previews.browse();
  await previews.close();
  await settle();
  assert.deepEqual(fixture.positions.shared, { index: 0, mode: "grid" });
  assert.equal(fixture.calls.some(([method]) => method === "Remember"), false);
});

test("switching previews flushes a pending scroll once, before reopening the same set", async () => {
  const { fixture, previews } = await viewer();
  fixture.sets = [{ ...preview("reading"), pick: false, items: [{ kind: "doc", name: "log.txt" }] }];
  await previews.select("reading");
  previews.updateView("reading", "log.txt", { scrollTop: 180 });
  previews.browse();
  await previews.select("reading");
  assert.equal(previews.views["log.txt"].scrollTop, 180);
  assert.equal(fixture.calls.filter(([method]) => method === "Remember").length, 1);
});

test("a restored scroll event leaves a newer position alone", async () => {
  const { fixture, previews } = await viewer();
  fixture.sets = [{ ...preview("reading"), pick: false, items: [{ kind: "doc", name: "log.txt" }] }];
  fixture.positions.reading = { index: 0, mode: "large", views: { "log.txt": { scrollTop: 150, readingScale: 1 } } };
  await previews.select("reading");
  previews.updateView("reading", "log.txt", { scrollTop: 150, readingScale: 1 });
  fixture.positions.reading.views = { "log.txt": { scrollTop: 240 } };
  await previews.close();
  await settle();
  assert.equal(fixture.positions.reading.views["log.txt"].scrollTop, 240);
});

test("closing retries a failed save for the current preview", async () => {
  const { fixture, previews } = await viewer();
  fixture.sets = [{ ...preview("saving"), pick: false }];
  await previews.select("saving");
  await previews.refreshHistory();
  fixture.error = new Error("temporary write failure");
  previews.toggleThumbnails();
  await settle();
  assert.match(previews.error, /temporary write failure/);
  fixture.error = null;
  await previews.close();
  await settle();
  assert.equal(fixture.positions.saving?.thumbnails, true);
});

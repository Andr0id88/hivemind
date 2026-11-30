import {test} from 'node:test';
import assert from 'node:assert/strict';
import {Sim, visible, Walk, fit, zoomAt, toScreen, toWorld, type Graph} from '../src/lib/graph/model.ts';

const node = (path: string, folder = 'a', extra: any = {}) => ({path, name: path, title: path, type: 'project', folder, index: false, problems: [], ...extra});
const g: Graph = {
 nodes: [node('a1'), node('a2'), node('a3'), node('b1', 'b'), node('b2', 'b'), node('a/MEMORY.md', 'a', {index: true})],
 edges: [{from: 'a1', to: 'a2', kind: 'link'}, {from: 'a2', to: 'a3', kind: 'link'}, {from: 'b1', to: 'b2', kind: 'link'}, {from: 'a/MEMORY.md', to: 'a1', kind: 'index'}],
 broken: [],
};
const run = (s: Sim) => { for (let i = 0; i < 800 && !s.settled(); i++) s.step(); return s; };
const d = (s: Sim, i: number, j: number) => Math.hypot(s.pos[i * 2] - s.pos[j * 2], s.pos[i * 2 + 1] - s.pos[j * 2 + 1]);

test('the same seed lays out the same way, and it settles', () => {
 const a = run(new Sim(g, 3)), b = run(new Sim(g, 3));
 assert.deepEqual([...a.pos], [...b.pos]);
 assert.ok(a.settled());
});
test('linked notes sit closer than unlinked clusters', () => {
 const s = run(new Sim(g, 3));
 assert.ok(d(s, 0, 1) < d(s, 0, 3), `linked ${d(s, 0, 1)} vs other cluster ${d(s, 0, 3)}`);
});
test('positions of notes that still exist are kept on a refetch', () => {
 const s = run(new Sim(g, 3));
 const prev = new Map(g.nodes.map((n, i) => [n.path, [s.pos[i * 2], s.pos[i * 2 + 1]] as [number, number]]));
 const g2: Graph = {...g, nodes: [...g.nodes.slice(1), node('new')], edges: g.edges.filter((e) => e.from !== 'a1' && e.to !== 'a1')};
 const t = new Sim(g2, 3, prev);
 assert.deepEqual([t.pos[0], t.pos[1]], prev.get('a2'));
});
test('scopes: project, neighbourhood by depth, index links off; near without a note is all', () => {
 const ids = (v: {nodes: Set<number>}) => [...v.nodes].sort((x, y) => x - y);
 assert.deepEqual(ids(visible(g, {kind: 'project', folder: 'b'}, true)), [3, 4]);
 assert.deepEqual(ids(visible(g, {kind: 'near', path: 'a1', depth: 1}, true)), [0, 1, 5]);
 assert.deepEqual(ids(visible(g, {kind: 'near', path: 'a1', depth: 2}, true)), [0, 1, 2, 5]);
 assert.deepEqual(ids(visible(g, {kind: 'near', path: 'a1', depth: 1}, false)), [0, 1]);
 assert.equal(visible(g, {kind: 'all'}, false).edges.length, 3);
 assert.equal(visible(g, {kind: 'near', path: '', depth: 1}, true).nodes.size, 6);
});
test('walking links: j/k wrap, Enter follows and remembers, Backspace returns', () => {
 const w = new Walk(g);
 assert.equal(w.follow(), false); // nothing selected: no-op
 assert.equal(w.back(), false);
 w.select(1); // a2: its link a3 (→) first, then the backlink from a1 (←)
 assert.deepEqual(w.list().map((x) => `${x.dir} ${g.nodes[x.node].path}`), ['to a3', 'from a1']);
 w.next(); w.next(); assert.equal(w.cursor, 0); // wraps
 w.prev(); assert.equal(w.cursor, 1);
 assert.equal(w.follow(), true); assert.equal(w.selected, 0); // a1
 assert.equal(w.back(), true); assert.equal(w.selected, 1);
 assert.equal(w.back(), false);
});
test('camera: fit centres the bounds; zoom about a point keeps it under the pointer', () => {
 const cam = fit({x0: -10, y0: -10, x1: 10, y1: 10}, 200, 100, 0);
 assert.deepEqual(toScreen(cam, 0, 0), [100, 50]);
 const before = toWorld(cam, 30, 70);
 const z = zoomAt(cam, 2, 30, 70);
 const after = toWorld(z, 30, 70);
 assert.ok(Math.abs(before[0] - after[0]) < 1e-9 && Math.abs(before[1] - after[1]) < 1e-9);
 assert.equal(z.k, cam.k * 2);
});

// A bigger synthetic vault, shaped like the real one: clusters with a hub.
function vault(seed: number): Graph {
 const nodes: any[] = [], edges: any[] = [];
 let s = seed; const r = () => (s = (s * 16807) % 2147483647) / 2147483647;
 for (let f = 0; f < 12; f++) {
  nodes.push(node(`f${f}/MEMORY.md`, `f${f}`, {index: true}));
  for (let k = 0; k < 20; k++) { const p = `f${f}/n${k}`; nodes.push(node(p, `f${f}`)); edges.push({from: `f${f}/MEMORY.md`, to: p, kind: 'index'});
   if (r() < .6) edges.push({from: p, to: `f${(f + (r() < .8 ? 0 : 1)) % 12}/n${(r() * 20) | 0}`, kind: 'link'}); }
 }
 return {nodes, edges: edges.filter((e) => e.from !== e.to), broken: []};
}
test('the same vault read again is the same graph: nothing to rebuild', async () => {
 const {graphKey} = await import('../src/lib/graph/model.ts');
 const a = vault(5), b = vault(5);
 assert.equal(graphKey(a), graphKey(b));
 b.edges.push({from: 'f0/n1', to: 'f0/n2', kind: 'link'});
 assert.notEqual(graphKey(a), graphKey(b));
});
test('a settled layout barely moves when the vault is read again', () => {
 const g = vault(5);
 const s = new Sim(g, 3); for (let i = 0; i < 3000 && !s.settled(); i++) s.step();
 const prev = new Map(g.nodes.map((n, i) => [n.path, [s.pos[i * 2], s.pos[i * 2 + 1]] as [number, number]]));
 const t = new Sim(g, 3, prev); for (let i = 0; i < 3000 && !t.settled(); i++) t.step();
 let moved = 0; g.nodes.forEach((n, i) => { const p = prev.get(n.path)!; moved += Math.hypot(t.pos[i * 2] - p[0], t.pos[i * 2 + 1] - p[1]); });
 assert.ok(moved / g.nodes.length < 5, `mean move ${moved / g.nodes.length}`);
});
test('the walk keeps its history and cursor across a re-read, by path', () => {
 const w = new Walk(g); w.select(0); w.select(1); w.next();
 const w2 = Walk.carry(w, g, {...g});
 assert.equal(w2.selected, 1); assert.equal(w2.cursor, 1);
 assert.equal(w2.back(), true); assert.equal(w2.selected, 0);
});

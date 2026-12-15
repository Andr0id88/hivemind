// Physical clearance, attachment, and viewport invariants for the live hive.
import { test } from "node:test";
import assert from "node:assert/strict";
import { SLOTS, NODE_BOX, NODE_OUTLINE, NODE_RISE, HUB_BOX, tubes, hubConnector, nodeConnector, raisedTube, lengthOf, cut, fit, extent, toScreen, type Pt } from "../src/lib/hive/layout.ts";

function samples(route: Pt[]): Pt[] {
  const out: Pt[] = [];
  for (let i = 1; i < route.length; i++) for (let j = 0; j < 10; j++) {
    const a = route[i - 1], b = route[i], t = j / 10;
    out.push([a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t]);
  }
  return out;
}
function hitsNode([x, y]: Pt, [nx, ny]: Pt, pad = 0): boolean {
  x -= nx; y -= ny;
  let inside = false;
  for (let i = 0, j = NODE_OUTLINE.length - 1; i < NODE_OUTLINE.length; j = i++) {
    const [ax, ay] = NODE_OUTLINE[j], [bx, by] = NODE_OUTLINE[i], dx = bx - ax, dy = by - ay;
    if ((ay > y) !== (by > y) && x < ax + dx * (y - ay) / dy) inside = !inside;
    const t = Math.max(0, Math.min(1, ((x - ax) * dx + (y - ay) * dy) / (dx * dx + dy * dy)));
    if (Math.hypot(x - ax - t * dx, y - ay - t * dy) < pad) return true;
  }
  return inside;
}
const near = (a: Pt, b: Pt, epsilon = 1e-7) => assert.ok(Math.hypot(a[0] - b[0], a[1] - b[1]) < epsilon, `${a} != ${b}`);

test("twelve stable slots with no overlapping casings", () => {
  assert.equal(SLOTS.length, 12);
  for (let i = 0; i < 12; i++) for (let j = i + 1; j < 12; j++) {
    const [a, b] = [SLOTS[i].node, SLOTS[j].node];
    assert.ok(!(Math.abs(a[0] - b[0]) < 164 && Math.abs(a[1] - b[1]) < 140), `workers ${i} and ${j} overlap`);
  }
});

test("all 48 cables clear every unrelated worker casing", () => {
  for (let i = 0; i < 12; i++) for (const route of tubes(i)) for (const p of samples(route))
    for (let j = 0; j < 12; j++) if (j !== i)
      assert.ok(!hitsNode(p, SLOTS[j].node, 3), `cable ${i} intersects worker ${j}`);
});

test("signals and physical cables share finite cached paths", () => {
  for (let slot = 0; slot < 12; slot++) {
    assert.equal(tubes(slot), tubes(slot));
    assert.equal(tubes(slot).length, 4);
    for (const route of tubes(slot)) {
      assert.ok(route.every(p => p.every(Number.isFinite)));
      const length = lengthOf(route); assert.ok(length > 20);
      near(cut(route, length - 7, length).at(-1)!, route.at(-1)!);
    }
  }
});

test("every visible connector gets four distinct cables seated inside its tails", () => {
  for (let slot = 0; slot < 12; slot++) {
    const hub = hubConnector(slot), node = nodeConnector(slot), position = SLOTS[slot].node;
    const starts = new Set<string>(), ends = new Set<string>();
    for (const route of tubes(slot)) {
      const start = route[0], end = route.at(-1)!;
      starts.add(JSON.stringify(start)); ends.add(JSON.stringify(end));
      if (hub) assert.ok(hub.tails.some(t => Math.abs(Math.hypot(start[0] - t[0], start[1] - t[1]) - 6) < .02));
      else assert.ok(start[0] > HUB_BOX[0] && start[0] < HUB_BOX[2] && start[1] > HUB_BOX[1] && start[1] < HUB_BOX[3]);
      if (node) assert.ok(node.tails.some(t => Math.abs(Math.hypot(end[0] - position[0] - t[0], end[1] - position[1] - t[1]) - 4) < .02));
      else assert.ok(hitsNode(end, position), `rear cable ${slot} ends inside its casing`);
    }
    assert.equal(starts.size, 4); assert.equal(ends.size, 4);
  }
});

test("cables approach the plug tails along their outward direction", () => {
  for (let slot = 0; slot < 12; slot++) for (const route of tubes(slot)) {
    const hd = hubConnector(slot), nd = nodeConnector(slot), end = route.at(-1)!, before = route.at(-2)!;
    for (const [d, dx, dy] of [[hd, route[1][0] - route[0][0], route[1][1] - route[0][1]], [nd, before[0] - end[0], before[1] - end[1]]] as const) {
      if (d) assert.ok((dx * d.outward[0] + dy * d.outward[1]) / Math.hypot(dx, dy) > .90, `slot ${slot} has a kink at its plug`);
    }
  }
});

test("rising cables keep the hub end fixed and follow the worker's full travel", () => {
  for (let slot = 0; slot < 12; slot++) for (const route of tubes(slot)) {
    assert.equal(raisedTube(route, 0), route);
    const moved = raisedTube(route, NODE_RISE);
    near(moved[0], route[0]); near(moved.at(-1)!, [route.at(-1)![0], route.at(-1)![1] + NODE_RISE]);
    assert.ok(moved.every(p => p.every(Number.isFinite)));
  }
});

test("lengths and cuts of a polyline", () => {
  assert.equal(lengthOf([[0, 0], [3, 4]]), 5);
  assert.deepEqual(cut([[0, 0], [10, 0], [10, 10]], 5, 15), [[5, 0], [10, 0], [10, 5]]);
  assert.deepEqual(cut([[0, 0], [10, 0]], 0, 0), []);
});

test("all casings and their rise/sink travel fit every supported viewport", () => {
  for (const [w, h] of [[360, 540], [760, 720], [1440, 980], [2366, 1273]]) for (const slots of [[], [0], [9], Array.from({ length: 6 }, (_, i) => i), Array.from({ length: 12 }, (_, i) => i)]) {
    const f = fit(slots, w, h), [x0, y0, x1, y1] = extent(slots);
    for (const p of [toScreen(f, [x0, y0]), toScreen(f, [x1, y1])]) assert.ok(p[0] >= 24 - 1e-8 && p[0] <= w - 24 + 1e-8 && p[1] >= 24 - 1e-8 && p[1] <= h - 24 + 1e-8, `${w}x${h}: ${p}`);
    for (const slot of slots) assert.ok(toScreen(f, [0, SLOTS[slot].node[1] + NODE_BOX.down + NODE_RISE])[1] <= h - 24 + 1e-8);
  }
});

test("twelve agents leave a quiet column on the left", () => {
  const slots = Array.from({ length: 12 }, (_, i) => i), f = fit(slots, 1210, 980);
  assert.ok(toScreen(f, [extent(slots)[0], 0])[0] >= 1210 * .40);
});

test("small populations are not magnified beyond the artwork scale", () => {
  assert.ok(fit([0], 2366, 1273).k <= Math.min(2366 / 1500, 1273 / 940) * 1.1 + 1e-9);
});

test("tiny and zero-sized viewports give finite positive fits", () => {
  for (const [w, h] of [[0, 0], [1, 1], [120, 80]]) {
    const f = fit([0, 1, 2], w, h); assert.ok(Number.isFinite(f.k) && f.k > 0 && Number.isFinite(f.cx) && Number.isFinite(f.cy));
  }
});

test("the bottom worker's cables clear the wordmark", () => {
  for (const route of tubes(9)) for (const [x,y] of samples(route)) {
    if (y > 151 && y < 211) assert.ok(x < -133, "cable runs over the lettering");
  }
});

test("compact terminals scale the workers to the full artwork area", () => {
  const slots = [0, 1];
  // A 450px compact terminal and a 750px wide one each have 450px for art.
  const compact = fit(slots, 450, 800);
  const wide = fit(slots, 750, 800);
  assert.ok(Math.abs(compact.k - wide.k) < 1e-8);
  assert.ok(Math.abs(wide.k - 0.55) < 1e-8, "desktop proportions stay unchanged");
});

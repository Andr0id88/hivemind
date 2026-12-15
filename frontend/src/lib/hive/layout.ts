// Shared geometry for the physical artwork, cables, and travelling signals.
// All coordinates are relative to the hub; sprite crops preserve generated alpha.
export type Pt = [number, number];
export type Transform = [number, number, number, number, number, number];
export interface Connector { right: boolean; matrix: Transform; tails: Pt[]; outward: Pt }
export interface Fit { k: number; cx: number; cy: number }
export const SCREEN: Pt = [0, -63];
export const NODE_RISE = 60;
export const NODE_BOX = { left: 82, right: 82, up: 111, down: 53 };
export const WORDMARK_BOX = { x: -130, y: 154.59375, w: 260, h: 52.8125 };
// Mini-hub lockup, padded into a 1024 × 208 drawing surface.
export const WORDMARK_CROP: [number, number, number, number] = [65, 186, 1939, 348];
export const HUB_BOX: [number, number, number, number] = [-190, -170, 190, 125];
export const HUB_CROP: [number, number, number, number] = [62, 103, 1269, 985];
export const NODE_CROP: [number, number, number, number] = [54, 84, 1156, 1106];
export const NODE_OUTLINE: Pt[] = [[0, -111], [71, -77], [75, -38], [82, -16], [82, 23], [0, 53], [-80, 20], [-80, -17], [-74, -35], [-71, -78]];
export const HUB_OUTLINE: Pt[] = [[0, -170], [164, -100], [176, -12], [190, 11], [188, 68], [28, 125], [-28, 125], [-188, 61], [-189, 8], [-174, -35], [-165, -98]];
// Stable slots prevent existing agents changing sockets as others come and go.
// The outer ring is tighter horizontally to leave the terminal's left side clear.
export const SLOTS: { node: Pt }[] = ([
  [-100, -252], [255, -176], [337, 65], [239, 301], [-302, 186], [-314, -89],
  [169, -380], [513, -92], [442, 267], [-158, 378], [-512, 50], [-330, -330],
] as Pt[]).map(node => ({ node }));
const TUBES = [-10.5, -3.5, 3.5, 10.5];
const tubeCache = new Map<number, Pt[][]>();
/** Four routes whose endpoints and tangents meet the physical plug tails. */
export function tubes(slot: number): Pt[][] {
  let cached = tubeCache.get(slot);
  if (!cached) { cached = buildTubes(slot); tubeCache.set(slot, cached); }
  return cached;
}

export function nodeConnector(slot: number): Connector | null {
  const n = SLOTS[slot].node;
  if (n[1] > 120) return null;
  const right = n[0] < 0;
  const points: Pt[] = right ? [[634, 1021], [810, 948], [986, 872], [1161, 794]] : [[135, 765], [290, 841], [461, 921], [629, 998]];
  const matrix: Transform = right ? [0.058, -0.010, 0, 0.050, 12 - 143 * 0.058, 9 + 143 * 0.010 - 616 * 0.050] : [0.058, 0.012, 0, 0.050, -68 - 255 * 0.058, -24 - 255 * 0.012 - 313 * 0.050];
  const transform = ([x, y]: Pt): Pt => [matrix[0] * x + matrix[4], matrix[1] * x + matrix[3] * y + matrix[5]];
  const tails = points.map(transform);
  const outward: Pt = right ? [0.773, 0.635] : [-0.837, 0.548];
  return { right, matrix, tails, outward };
}
export function hubConnector(slot: number): Connector | null {
  const right = [2, 3, 7, 8].includes(slot);
  const anchors: Record<number, Pt> = { 2: [104, 39], 3: [35, 76], 4: [-90, 12], 5: [-158, -24], 7: [104, -3], 8: [35, 34], 9: [-90, 54], 10: [-158, 18] };
  const anchor = anchors[slot]; if (!anchor) return null;
  const raw: Pt[] = right ? [[634, 1021], [810, 948], [986, 872], [1161, 794]] : [[135, 765], [290, 841], [461, 921], [629, 998]];
  const matrix: Transform = right ? [.065, -.014, 0, .055, anchor[0] - 143 * .065, anchor[1] + 143 * .014 - 616 * .055] : [.065, .016, 0, .055, anchor[0] - 255 * .065, anchor[1] - 255 * .016 - 313 * .055];
  const tails = raw.map(([x, y]): Pt => [matrix[0] * x + matrix[4], matrix[1] * x + matrix[3] * y + matrix[5]]);
  const outward: Pt = right ? [.782, .623] : [-.824, .567];
  return { right, matrix, tails, outward };
}
function buildTubes(slot: number): Pt[][] {
  const spec = SLOTS[slot], hd = hubConnector(slot), nd = nodeConnector(slot);

  return TUBES.map((o, i) => {
    const hdIndex = [2, 5, 7, 10].includes(slot) ? 3 - i : i;
    const htail = hd?.tails[hdIndex];
    const hdir: Pt = hd?.outward ?? (slot === 0 ? [-.12, -.993] : slot === 6 ? [.2, -.98] : slot === 11 ? [-.7, -.714] : [.66, -.75]);
    const start: Pt = htail ? [htail[0] - hdir[0] * 6, htail[1] - hdir[1] * 6] : slot === 0 ? [-19 + o, -138] : slot === 6 ? [25 + o, -142] : slot === 11 ? [-94 + o, -86] : [91 + o, -96];
    const ntail = nd?.tails[i];
    const ndir: Pt = nd?.outward ?? [0, -1];
    const end: Pt = ntail ? [spec.node[0] + ntail[0] - ndir[0] * 4, spec.node[1] + ntail[1] - ndir[1] * 4] : [spec.node[0] + o, spec.node[1] - 37];
    const distance = Math.hypot(end[0] - start[0], end[1] - start[1]);
    const reach = slot === 5 ? 72 : Math.min(78, distance * .38);
    const a: Pt = [start[0] + hdir[0] * reach, start[1] + hdir[1] * reach];
    const b: Pt = [end[0] + ndir[0] * Math.min(52, distance * .32), end[1] + ndir[1] * Math.min(52, distance * .32)];
    const result: Pt[] = [];
    const cubic = (s: Pt, c1: Pt, c2: Pt, e: Pt) => { for (let j = result.length ? 1 : 0; j <= 32; j++) { const t = j / 32, u = 1 - t; result.push([u * u * u * s[0] + 3 * u * u * t * c1[0] + 3 * u * t * t * c2[0] + t * t * t * e[0], u * u * u * s[1] + 3 * u * u * t * c1[1] + 3 * u * t * t * c2[1] + t * t * t * e[1]]); } };
    if (slot === 9) {
      // Leave a clear lane beside the classic wordmark.
      const via: Pt = [-163 + o, 194];
      cubic(start, [start[0] - 63, start[1] + 47], [via[0], 135], via);
      cubic(via, [via[0], 236], b, end);
    } else if (slot === 7) {
      const via: Pt = [330, -79 + o];
      cubic(start, [start[0] + 78, start[1] + 50], [via[0] - 80, via[1]], via);
      cubic(via, [via[0] + 80, via[1]], b, end);
    } else if (slot === 10) {
      const via: Pt = [-340, 25 + o];
      cubic(start, [start[0] - 70, start[1] + 32], [via[0] + 75, via[1]], via);
      cubic(via, [via[0] - 65, via[1]], b, end);
    } else cubic(start, a, b, end);
    return result;
  });
}

export const lengthOf = (p: Pt[]) => p.slice(1).reduce((t, q, i) => t + Math.hypot(q[0] - p[i][0], q[1] - p[i][1]), 0);

/** The part of a polyline between two distances along it; [] if none. */
export function cut(p: Pt[], d0: number, d1: number): Pt[] {
  const out: Pt[] = [];
  let acc = 0;
  for (let i = 1; i < p.length; i++) {
    const a = p[i - 1], b = p[i], l = Math.hypot(b[0] - a[0], b[1] - a[1]);
    const s = Math.max(d0, acc), e = Math.min(d1, acc + l);
    if (e > s) {
      const at = (t: number): Pt => [a[0] + ((b[0] - a[0]) * (t - acc)) / l, a[1] + ((b[1] - a[1]) * (t - acc)) / l];
      if (!out.length) out.push(at(s));
      out.push(at(e));
    }
    acc += l;
  }
  return out;
}


/** Shift only the node end as its casing rises/sinks; standing routes stay cached. */
export function raisedTube(route: Pt[], rise: number): Pt[] {
  if (!rise) return route;
  const total = lengthOf(route), span = Math.min(100, total);
  let distance = 0;
  return route.map(([x, y], i) => {
    if (i) distance += Math.hypot(x - route[i - 1][0], y - route[i - 1][1]);
    const t = Math.max(0, (distance - total + span) / span);
    return [x, y + rise * t * t * (3 - 2 * t)];
  });
}

/** Full casing bounds, including travel while workers leave or arrive. */
export function extent(slots: number[]): [number, number, number, number] {
  let [x0, y0, x1, y1] = HUB_BOX;
  y1 = Math.max(y1, WORDMARK_BOX.y + WORDMARK_BOX.h);
  for (const i of slots) {
    const [x, y] = SLOTS[i].node;
    x0 = Math.min(x0, x - NODE_BOX.left); x1 = Math.max(x1, x + NODE_BOX.right);
    y0 = Math.min(y0, y - NODE_BOX.up); y1 = Math.max(y1, y + NODE_BOX.down + NODE_RISE);
  }
  return [x0, y0, x1, y1];
}

/** Reserve a quiet text column; keep the entire scene inside the viewport. */
export function fit(slots: number[], w: number, h: number): Fit {
  const [x0, y0, x1, y1] = extent(slots);
  const left = w < 600 ? 0 : w * .40;
  // The reference scene uses 900px of a 1500px desktop. Compact terminals
  // already give up the reading column, so use that space for the workers.
  const width = w - left;
  const margin = Math.max(24, Math.min(h, width) * .04);
  const scale = Math.min(width / 900, h / 940) * 1.1;
  const k = Math.max(.02, Math.min((width - 2 * margin) / (x1 - x0), (h - 2 * margin) / (y1 - y0), scale));
  return { k, cx: (left + w - (x0 + x1) * k) / 2, cy: (h - (y0 + y1) * k) / 2 };
}
export const toScreen = (f: Fit, [x, y]: Pt): Pt => [f.cx + x * f.k, f.cy + y * f.k];

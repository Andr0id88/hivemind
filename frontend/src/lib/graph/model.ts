import { clusters, type Cluster } from "./clusters.ts";
// The brain graph without the window: its layout (a force simulation that
// settles), which notes a scope shows, walking a note's links by keyboard,
// and the camera. Pure, so scripts/graph-model.test.ts can drive it.

export interface GNode { path: string; name: string; title: string; type: string; folder: string; index: boolean; problems: string[] | null }
export interface GEdge { from: string; to: string; kind: "link" | "index" | string }
export interface Graph { nodes: GNode[]; edges: GEdge[]; broken: { from: string; link: string }[] | null }

export type Scope = { kind: "all" } | { kind: "project"; folder: string } | { kind: "near"; path: string; depth: number };

/** Edges as node index pairs, for the drawing and the simulation. */
export function indexEdges(g: Graph): { a: number; b: number; kind: string }[] {
  const ix = new Map(g.nodes.map((n, i) => [n.path, i]));
  const out: { a: number; b: number; kind: string }[] = [];
  for (const e of g.edges) {
    const a = ix.get(e.from), b = ix.get(e.to);
    if (a !== undefined && b !== undefined) out.push({ a, b, kind: e.kind });
  }
  return out;
}

// A small, seedable random: the same vault lays out the same way.
function random(seed: number) {
  let s = seed % 2147483647 || 1;
  return () => (s = (s * 16807) % 2147483647) / 2147483647;
}

const REACH = 500; // how far a note pushes the others away

/** Notes relax inside stable folder islands around a reserved central hive.
 * Cross-folder edges are drawn but cannot pull islands into an unreadable ball.
 * The same seed is deterministic; a refetch starts at the surviving positions. */
export class Sim {
  pos: Float64Array;
  private vel: Float64Array;
  private edges: { a: number; b: number; w: number }[];
  private folder: Int32Array;
  readonly clusters: Cluster[];
  private homes: Float64Array;
  private hubs: Set<number>;
  private pinned = new Set<number>();
  private alpha = 1;
  private energy = Infinity;
  private steps = 0;

  constructor(g: Graph, seed = 7, prev?: Map<string, [number, number]>) {
    const n = g.nodes.length, rnd = random(seed);
    this.clusters = clusters(g);
    this.folder = new Int32Array(n);
    this.homes = new Float64Array(n * 2);
    this.hubs = new Set(this.clusters.map(c => c.hub).filter(i => i >= 0));
    this.pos = new Float64Array(n * 2);
    this.vel = new Float64Array(n * 2);
    this.clusters.forEach((c, f) => c.nodes.forEach((i, j) => {
      this.folder[i] = f;
      const a = j * 2.399963 + rnd() * .15;
      const r = i === c.hub ? 0 : 45 + Math.sqrt((j + 1) / c.nodes.length) * (c.radius - 45);
      this.homes[i * 2] = c.x + Math.cos(a) * r;
      this.homes[i * 2 + 1] = c.y + Math.sin(a) * r;
      const kept = prev?.get(g.nodes[i].path);
      this.pos[i * 2] = kept?.[0] ?? this.homes[i * 2];
      this.pos[i * 2 + 1] = kept?.[1] ?? this.homes[i * 2 + 1];
    }));
    this.edges = indexEdges(g).map((e) => ({ a: e.a, b: e.b, w: e.kind === "index" ? 0.35 : 1 }));
    if (prev && g.nodes.every((x) => prev.has(x.path))) this.alpha = 0.1; // a re-read: already at rest
  }

  /** One step; returns the movement energy. */
  step(): number {
    const n = this.pos.length / 2, p = this.pos, v = this.vel;
    const fx = new Float64Array(n), fy = new Float64Array(n);
    for (let i = 0; i < n; i++) {
      for (let j = i + 1; j < n; j++) {
        if (this.folder[i] !== this.folder[j]) continue;
        const dx = p[i * 2] - p[j * 2], dy = p[i * 2 + 1] - p[j * 2 + 1], d2 = dx * dx + dy * dy + 25;
        // Repulsion has a range: summed over every pair it outgrows the
        // pull to the centre, and the layout would spread for ever.
        // It fades to nothing at the edge: a hard cut would make notes
        // crossing it jitter for ever.
        if (d2 > REACH * REACH) continue;
        const f = (160 / d2) * (1 - d2 / (REACH * REACH));
        fx[i] += dx * f; fy[i] += dy * f; fx[j] -= dx * f; fy[j] -= dy * f;
      }
    }
    for (const { a, b, w } of this.edges) {
      if (this.folder[a] !== this.folder[b]) continue; // cross-folder links never collapse islands
      const dx = p[b * 2] - p[a * 2], dy = p[b * 2 + 1] - p[a * 2 + 1], d = Math.hypot(dx, dy) || 1, f = ((d - 45) / d) * 0.012 * w;
      fx[a] += dx * f; fy[a] += dy * f; fx[b] -= dx * f; fy[b] -= dy * f;
    }
    let energy = 0;
    for (let i = 0; i < n; i++) {
      if (this.pinned.has(i)) { v[i * 2] = v[i * 2 + 1] = 0; continue; }
      const f = this.folder[i];
      const anchor = this.hubs.has(i) ? 3 : .3;
      fx[i] += (this.homes[i * 2] - p[i * 2]) * anchor;
      fy[i] += (this.homes[i * 2 + 1] - p[i * 2 + 1]) * anchor;
      // Leave room for the larger index module at the centre of its island.
      const c = this.clusters[f], dx = p[i * 2] - c.x, dy = p[i * 2 + 1] - c.y, d = Math.hypot(dx, dy) || 1;
      if (!this.hubs.has(i) && d < 62) { fx[i] += dx / d * (62 - d) * .3; fy[i] += dy / d * (62 - d) * .3; }
      v[i * 2] = (v[i * 2] + fx[i] * this.alpha) * 0.6;
      v[i * 2 + 1] = (v[i * 2 + 1] + fy[i] * this.alpha) * 0.6;
      const vx = Math.max(-20, Math.min(20, v[i * 2])), vy = Math.max(-20, Math.min(20, v[i * 2 + 1]));
      p[i * 2] += vx; p[i * 2 + 1] += vy;
      energy += vx * vx + vy * vy;
    }
    // Cools to a floor, not to nothing: it stops when the notes are still,
    // where the forces balance, so reading the vault again (which warms it)
    // finds it at rest instead of releasing what was left over.
    this.alpha = Math.max(0.1, this.alpha * 0.985);
    this.energy = energy / Math.max(1, n);
    this.steps++;
    return this.energy;
  }

  settled(): boolean { return (this.alpha <= 0.1 && this.energy < 0.02) || this.steps > 2500; }
  /** Moves a note (dragged) and holds it there; the rest follows. */
  pin(i: number, x: number, y: number) { this.pinned.add(i); this.pos[i * 2] = x; this.pos[i * 2 + 1] = y; this.wake(0.3); }
  unpin(i: number) { this.pinned.delete(i); }
  wake(alpha = 0.5) { this.alpha = Math.max(this.alpha, alpha); this.energy = Infinity; this.steps = 0; }
}

/** What makes two reads of the vault the same graph: its notes and links.
 *  The same key means nothing to rebuild. */
export function graphKey(g: Graph): string {
  const ns = g.nodes.map((n) => `${n.path}\x01${n.name}\x01${n.title}\x01${n.folder}\x01${n.type}\x01${n.index ? 1 : 0}\x01${(n.problems ?? []).join(",")}`).sort();
  const es = g.edges.map((e) => `${e.from}\x01${e.to}\x01${e.kind}`).sort();
  const bs = (g.broken ?? []).map((b) => `${b.from}\x01${b.link}`).sort();
  return `${ns.join("\x02")}\x03${es.join("\x02")}\x03${bs.join("\x02")}`;
}

/** The notes and edges a scope shows. near walks depth links from path
 *  (both ways); with no such note it shows everything. */
export function visible(g: Graph, scope: Scope, indexLinks: boolean): { nodes: Set<number>; edges: number[] } {
  const es = indexEdges(g).map((e, k) => ({ ...e, k })).filter((e) => indexLinks || e.kind !== "index");
  let nodes: Set<number>;
  const start = scope.kind === "near" ? g.nodes.findIndex((x) => x.path === scope.path) : -1;
  if (scope.kind === "project") {
    nodes = new Set(g.nodes.flatMap((x, i) => (x.folder === scope.folder ? [i] : [])));
  } else if (scope.kind === "near" && start >= 0) {
    nodes = new Set([start]);
    let edge = [start];
    for (let d = 0; d < scope.depth; d++) {
      const next: number[] = [];
      for (const e of es) {
        for (const [x, y] of [[e.a, e.b], [e.b, e.a]]) if (edge.includes(x) && !nodes.has(y)) { nodes.add(y); next.push(y); }
      }
      edge = next;
    }
  } else {
    nodes = new Set(g.nodes.map((_, i) => i));
  }
  return { nodes, edges: es.filter((e) => nodes.has(e.a) && nodes.has(e.b)).map((e) => e.k) };
}

export interface Step { node: number; dir: "to" | "from"; kind: string }

/** Walking the vault by keyboard: the selected note, a cursor in its links
 *  (→ first, then ←), Enter to follow one, Backspace to go back. */
export class Walk {
  selected = -1;
  cursor = 0;
  private history: number[] = [];
  private edges: { a: number; b: number; kind: string }[];
  private paths: string[];
  private shown: Set<number> | null = null;
  private indexes = true;
  scope(nodes: Set<number>, indexes: boolean) { this.shown = nodes; this.indexes = indexes; this.cursor = Math.min(this.cursor, Math.max(0, this.list().length - 1)); }
  constructor(g: Graph) { this.edges = indexEdges(g); this.paths = g.nodes.map((n) => n.path); }

  /** The same walk on a newer read of the vault: selection, cursor and
   *  history carried over by path; notes that are gone drop out. */
  static carry(old: Walk, _was: Graph, now: Graph): Walk {
    const w = new Walk(now), ix = new Map(now.nodes.map((n, i) => [n.path, i]));
    const at = (i: number) => ix.get(old.paths[i]) ?? -1;
    w.history = old.history.map(at).filter((i) => i >= 0);
    w.selected = old.selected >= 0 ? at(old.selected) : -1;
    w.cursor = w.selected >= 0 ? Math.min(old.cursor, Math.max(0, w.list().length - 1)) : 0;
    return w;
  }

  list(): Step[] {
    if (this.selected < 0) return [];
    const s = this.selected;
    const allowed = this.edges.filter(e => (this.indexes || e.kind !== "index") && (!this.shown || (this.shown.has(e.a) && this.shown.has(e.b))));
    const to = allowed.filter((e) => e.a === s).map((e) => ({ node: e.b, dir: "to" as const, kind: e.kind }));
    const from = allowed.filter((e) => e.b === s).map((e) => ({ node: e.a, dir: "from" as const, kind: e.kind }));
    return [...to, ...from];
  }
  /** Selects a note (a click or a search); remember is false when going back. */
  select(i: number, remember = true) {
    if (remember && this.selected >= 0 && this.selected !== i) this.history.push(this.selected);
    this.selected = i; this.cursor = 0;
  }
  next() { const n = this.list().length; if (n) this.cursor = (this.cursor + 1) % n; }
  prev() { const n = this.list().length; if (n) this.cursor = (this.cursor - 1 + n) % n; }
  follow(): boolean { const l = this.list(); if (!l.length) return false; this.select(l[this.cursor].node); return true; }
  back(): boolean { const p = this.history.pop(); if (p === undefined) return false; this.select(p, false); return true; }
  clear() { this.selected = -1; this.cursor = 0; }
}

/** The camera: screen = world × k + t. */
export interface Cam { k: number; tx: number; ty: number }

export function fit(b: { x0: number; y0: number; x1: number; y1: number }, w: number, h: number, pad: number): Cam {
  const k = Math.max(.01, Math.min(4, (Math.max(1, w - pad * 2)) / Math.max(1, b.x1 - b.x0), Math.max(1, h - pad * 2) / Math.max(1, b.y1 - b.y0)));
  return { k, tx: w / 2 - ((b.x0 + b.x1) / 2) * k, ty: h / 2 - ((b.y0 + b.y1) / 2) * k };
}
export const toScreen = (c: Cam, x: number, y: number): [number, number] => [x * c.k + c.tx, y * c.k + c.ty];
export const toWorld = (c: Cam, sx: number, sy: number): [number, number] => [(sx - c.tx) / c.k, (sy - c.ty) / c.k];
/** Zooms by f about a screen point, which stays over the same spot. */
export function zoomAt(c: Cam, f: number, px: number, py: number): Cam {
  const [wx, wy] = toWorld(c, px, py), k = Math.max(.025, Math.min(12, c.k * f));
  return { k, tx: px - wx * k, ty: py - wy * k };
}
/** The bounds of the given notes (all when none). */
export function bounds(pos: Float64Array, only?: Set<number>): { x0: number; y0: number; x1: number; y1: number } {
  let x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity;
  for (let i = 0; i < pos.length / 2; i++) {
    if (only && !only.has(i)) continue;
    x0 = Math.min(x0, pos[i * 2]); x1 = Math.max(x1, pos[i * 2]); y0 = Math.min(y0, pos[i * 2 + 1]); y1 = Math.max(y1, pos[i * 2 + 1]);
  }
  return Number.isFinite(x0) ? { x0, y0, x1, y1 } : { x0: -1, y0: -1, x1: 1, y1: 1 };
}

import type { Graph } from "./model.ts";

export interface Cluster { folder: string; nodes: number[]; hub: number; x: number; y: number; radius: number }

/** Folder islands around a reserved vault core. Structural spokes are not
 * note links: folders without MEMORY.md still have an island, not a fake note. */
export function clusters(g: Graph): Cluster[] {
  const byFolder = new Map<string, number[]>();
  g.nodes.forEach((n, i) => { const ns = byFolder.get(n.folder) ?? []; ns.push(i); byFolder.set(n.folder, ns); });
  const out = [...byFolder].sort(([a, an], [b, bn]) => bn.length - an.length || a.localeCompare(b)).map(([folder, nodes]) => ({
    folder, nodes, hub: nodes.find(i => g.nodes[i].index) ?? -1, x: 0, y: 0, radius: 65 + Math.sqrt(nodes.length) * 25,
  }));
  let start = 0, ring = 0, radius = 0, previousRadius = 0;
  while (start < out.length) {
    const maxR = Math.max(95, out[start].radius);
    radius = ring === 0 ? Math.max(370, maxR + 220) : radius + previousRadius + maxR + 85;
    const capacity = Math.max(3, Math.floor(Math.PI / Math.asin(Math.min(.9, (maxR + 35) / radius))));
    const count = Math.min(capacity, out.length - start);
    for (let j = 0; j < count; j++) {
      const a = -Math.PI * .75 + (j + (ring % 2) * .5) * Math.PI * 2 / count;
      // Wide screens deserve a wide atlas; local islands remain round.
      out[start + j].x = Math.cos(a) * radius * 1.85;
      out[start + j].y = Math.sin(a) * radius;
    }
    start += count; ring++; previousRadius = maxR;
  }
  return out;
}

export interface LabelBox { x: number; y: number; w: number; h: number }
export function overlaps(a: LabelBox, b: LabelBox): boolean {
  return a.x < b.x + b.w && a.x + a.w > b.x && a.y < b.y + b.h && a.y + a.h > b.y;
}
/** First candidate spot that is free, so a label pushed out of its usual
 * place (an island right under the core) moves rather than disappearing. */
export function placeLabel(boxes: LabelBox[], candidates: LabelBox[]): LabelBox | null {
  return candidates.find(b => !boxes.some(a => overlaps(a, b))) ?? null;
}

// The live hive's life, without a canvas: a node for each running session,
// rising in and sinking away; light along its cables while it works, a
// heartbeat in the hive's own blue, bursts, flashes. render.ts draws it.
import type { Pulse } from "../activity.ts";
import { SLOTS, lengthOf, tubes } from "./layout.ts";
import { busy } from "./screen.ts";

export type Level = "off" | "calm" | "normal" | "lively";

/** Per level: frames a second, light brightness, halo size and strength,
 *  screen flicker, seconds between heartbeats and between a working
 *  session's pulses, seconds between logo shines and how strong one is, and
 *  pulse speed. Off still has a brightness: it draws one still frame. */
export interface LevelParams { fps: number; glow: number; halo: number; flicker: number; beat: number; flow: number; shine: [number, number]; shineA: number; speed: number }
export const LEVELS: Record<Level, LevelParams> = {
  off: { fps: 0, glow: 0.5, halo: 0.35, flicker: 0, beat: Infinity, flow: Infinity, shine: [Infinity, Infinity], shineA: 0, speed: 0 },
  calm: { fps: 12, glow: 0.5, halo: 0.35, flicker: 0, beat: 9, flow: 3.4, shine: [22, 30], shineA: 0.35, speed: 0.8 },
  normal: { fps: 20, glow: 0.8, halo: 0.7, flicker: 0.5, beat: 4, flow: 1.6, shine: [10, 14], shineA: 0.7, speed: 1 },
  lively: { fps: 30, glow: 1, halo: 1, flicker: 1, beat: 2, flow: 0.7, shine: [6, 9], shineA: 1, speed: 1.15 },
};

export interface Session { session: string; agent: string; project: string; state: string }
/** spawn: 0 under the floor to 1 standing; flash: 1 just flashed, fading. */
export interface HiveNode extends Session { slot: number; spawn: number; leaving: boolean; flash: number; }
/** Light on its way along a tube, d of len picture pixels; agent "" is the hive's own blue. */
export interface Light { slot: number; tube: number; d: number; len: number; speed: number; agent: string; strength: number; reverse: boolean }

/** Lights at once, at most: a burst of activity stays light. */
export const MAX_LIGHTS = 48;

// At capacity, prefer requests for permission, then work in progress.
// Keep existing workers on ties so that inbox reordering never moves them.
function visibleWorkers(live: Map<string, Session>, nodes: HiveNode[]) {
  if (live.size <= SLOTS.length) return live;
  const present = new Set(nodes.filter(n => !n.leaving).map(n => n.session));
  const priority = (s: Session) => s.state === "permission" ? 2 : busy(s.state) ? 1 : 0;
  const ranked = [...live.entries()].sort(([idA, a], [idB, b]) =>
    priority(b) - priority(a) || Number(present.has(idB)) - Number(present.has(idA))
  );
  return new Map(ranked.slice(0, SLOTS.length));
}

export class Hive {
  level: Level = "calm";
  heartbeat = true;
  nodes: HiveNode[] = [];
  lights: Light[] = [];
  /** Sessions beyond the twelve slots: the hub shows +N. */
  overflow = 0;
  /** Lights sent, for the tests. */
  sent = 0;
  /** The logo's shine: 0..1 while one sweeps, -1 between. */
  shine = -1;
  private rng: () => number;
  /** Seconds since activity that cannot be assigned to one visible worker. */
  sharedAge = Infinity;
  private sharedAgents = new Set<string>();
  private shineIn = 2;
  private due = new Map<string, number>();
  /** Slots of sessions that left, kept for them a minute: one that drops out
   *  of an inbox read and comes back stands where it stood. */
  private away = new Map<string, { slot: number; for: number }>();

  constructor(rng: () => number = Math.random) {
    this.rng = rng;
  }

  /** Off, or Reduce motion: nodes come and go at once, nothing moves. */
  get still(): boolean { return this.level === "off"; }

  /** Whether anything moves, so a frame of light is worth drawing: light in
   *  flight, the logo's shine, a node rising, sinking, flashing or waiting,
   *  connected worker displays, or the core's enabled heartbeat. */
  get animating(): boolean {
    if (this.still) return false;
    return this.heartbeat || this.sharedAge < 2 || this.lights.length > 0 || this.shine >= 0 || this.nodes.length > 0;
  }

  get fps(): number {
    const active = this.sharedAge < 2 || this.lights.length > 0 ||
      this.nodes.some(n => busy(n.state) || n.flash > 0 || n.leaving || n.spawn < 1);
    const fps = LEVELS[this.level].fps;
    return active ? fps : Math.min(fps, 7);
  }

  /** Takes the running sessions. True when something drawn changed. */
  sync(sessions: Session[]): boolean {
    let changed = false;
    const live = new Map(sessions.map((s) => [s.session, s]));
    // Totals include sessions outside the twelve visible sockets.
    this.sharedAgents.clear();
    const agents = new Set<string>();
    for (const {agent} of live.values()) {
      if (agents.has(agent)) this.sharedAgents.add(agent);
      agents.add(agent);
    }
    const visible = visibleWorkers(live, this.nodes);
    for (const n of this.nodes) {
      const s = visible.get(n.session);
      if (!s) { if (!n.leaving) { n.leaving = true; changed = true; } continue; }
      if (n.leaving) { n.leaving = false; changed = true; } // it flapped: it keeps its node
      if (n.state !== s.state || n.project !== s.project || n.agent !== s.agent) changed = true;
      n.state = s.state; n.project = s.project; n.agent = s.agent;
    }
    if (this.still) changed = this.settle() || changed;
    const used = new Set(this.nodes.map((n) => n.slot));
    const previousOverflow = this.overflow;
    this.overflow = live.size - visible.size;
    for (const s of visible.values()) {
      if (this.nodes.some((n) => n.session === s.session)) continue;
      const kept = this.away.get(s.session);
      this.away.delete(s.session);
      // Its own slot if it still has one; else the lowest free one not kept
      // for another; else any free one.
      const reserved = new Set([...this.away.values()].map((a) => a.slot));
      const free = (skip: Set<number>) => { let i = 0; while (i < SLOTS.length && (used.has(i) || skip.has(i))) i++; return i; };
      let slot = kept && !used.has(kept.slot) ? kept.slot : free(reserved);
      if (slot >= SLOTS.length) slot = free(new Set());
      if (slot >= SLOTS.length) continue; // a departing worker still holds the socket
      used.add(slot);
      this.nodes.push({ ...s, slot, spawn: this.still ? 1 : 0, leaving: false, flash: 0 });
      changed = true;
    }
    return changed || previousOverflow !== this.overflow;
  }

  // Still: leaving nodes go, rising ones stand, nothing glows from before.
  private settle(): boolean {
    const before = this.nodes.length, rising = this.nodes.some((n) => n.spawn < 1 && !n.leaving);
    for (const n of this.nodes) if (n.leaving) this.away.set(n.session, { slot: n.slot, for: 0 });
    this.nodes = this.nodes.filter((n) => !n.leaving);
    for (const n of this.nodes) { n.spawn = 1; n.flash = 0; }
    this.lights = [];
    this.sharedAge = Infinity;
    this.shine = -1;
    return before !== this.nodes.length || rising;
  }

  /** Agent totals can identify a cable only when there is one matching session. */
  apply(p: Pulse) {
    if (this.still) return;
    if (p.kind === "spark") {
      if (this.sharedAgents.has(p.agent)) { this.sharedAge = 0; return; }
      const n = this.nodes.find(n => n.agent === p.agent && !n.leaving && n.spawn >= 1);
      if (!n) return;
      // A standalone screen provides no proof that this token change was its work.
      if (n.state === "standby") { this.sharedAge = 0; return; }
      this.send(n.slot, p.agent, p.strength, 320 * LEVELS[this.level].speed * (1.4 + p.strength * 0.6));
    } else if (p.kind === "ring") {
      const n = this.nodes.find((x) => x.session === p.session && x.agent === p.agent && !x.leaving);
      if (n) n.flash = 1;
      else this.sharedAge = 0; // anonymous daemon worker or a session beyond the visible sockets
    }
  }

  private send(slot: number, agent: string, strength: number, speed: number) {
    if (this.lights.length >= MAX_LIGHTS) return;
    const tube = 1;
    this.lights.push({ slot, tube, d: 0, len: lengthOf(tubes(slot)[tube]), speed, agent, strength, reverse: false });
    this.sent++;
  }

  /** Advances dt seconds. True when the layout moved (draw the scene again). */
  step(dt: number): boolean {
    if (this.still) return this.settle();
    const L = LEVELS[this.level], r = this.rng;
    let moved = false;
    for (const n of this.nodes) {
      if (n.leaving) { n.spawn -= dt / 0.9; moved = true; }
      else if (n.spawn < 1) { n.spawn = Math.min(1, n.spawn + dt / 1.2); moved = true; }
    }
    for (const [k, a] of this.away) { a.for += dt; if (a.for > 60) this.away.delete(k); }
    if (this.nodes.some((n) => n.leaving && n.spawn <= 0)) {
      for (const n of this.nodes) if (n.leaving && n.spawn <= 0) this.away.set(n.session, { slot: n.slot, for: 0 });
      this.nodes = this.nodes.filter((n) => !(n.leaving && n.spawn <= 0));
      for (const k of [...this.due.keys()]) if (!this.nodes.some((n) => n.session === k)) this.due.delete(k);
    }
    // Light only runs in the cables of a standing node.
    const standing = new Set(this.nodes.filter((n) => !n.leaving).map((n) => n.slot));
    this.lights = this.lights.filter((l) => standing.has(l.slot));
    const ready = this.nodes.filter((n) => !n.leaving && n.spawn >= 1);
    this.sharedAge += dt;
    for (const n of ready) {
      if (!busy(n.state)) continue;
      const left = (this.due.get(n.session) ?? r() * L.flow) - dt;
      if (left <= 0) this.send(n.slot, n.agent, 0.7, 320 * L.speed);
      this.due.set(n.session, left <= 0 ? L.flow * (0.7 + r() * 0.6) : left);
    }
    for (const l of this.lights) {
      // Short cables need enough frames for the tapered tail to be visible.
      l.d += Math.min(l.speed, l.len * 1.45 * L.speed) * dt;
      if (l.d >= l.len && !l.reverse) {
        const n = this.nodes.find((x) => x.slot === l.slot && !x.leaving);
        if (n && n.flash < 0.7) n.flash = 0.7;
        // Reuse this light for a short reply on a neighbouring fibre.
        l.reverse = true;
        l.tube = 2;
        l.d = 0;
        l.len = lengthOf(tubes(l.slot)[l.tube]);
      }
    }
    this.lights = this.lights.filter((l) => l.d < l.len);
    for (const n of this.nodes) n.flash = Math.max(0, n.flash - dt * 1.6);
    this.shineIn -= dt;
    if (this.shineIn <= 0) {
      this.shine = Math.min(1, -this.shineIn / 1.4);
      if (this.shineIn < -1.4) { this.shineIn = L.shine[0] + r() * (L.shine[1] - L.shine[0]); this.shine = -1; }
    }
    return moved;
  }
}

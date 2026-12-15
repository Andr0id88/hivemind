// What the agents are doing, as the terminal background shows it: a spark
// when an agent's tokens rise, a ring when a turn ends, a glow while a
// session waits for permission. Fed the Overview's status and the inbox;
// each call says what changed since the last.

import type { UnlinkedTerminal } from "./api/terminal-thumbnail";
import { hiveWorkers, type Conversation } from "./hive/workers.ts";

export type Pulse =
  | { kind: "spark"; agent: string; strength: number } // 0..1, by how many tokens
  | { kind: "ring"; agent: string; session: string }
  | { kind: "wait"; session: string; agent: string; on: boolean };

export class Activity {
  private tokens: Map<string, number> | null = null;
  private states = new Map<string, Conversation>();
  private terminals: readonly UnlinkedTerminal[] = [];
  private seen = false;

  status(agents: { id: string; today: { tokens: number } }[]): Pulse[] {
    const first = this.tokens === null;
    const before = this.tokens ?? new Map<string, number>();
    this.tokens = new Map(agents.map((a) => [a.id, a.today.tokens]));
    if (first) return [];
    const out: Pulse[] = [];
    for (const a of agents) {
      const was = before.get(a.id);
      // A lower count is a new day: the baseline, not activity.
      if (was === undefined || a.today.tokens <= was) continue;
      // Log scale: 10 tokens is a flicker, a million is the brightest.
      const strength = Math.min(1, Math.max(0.15, Math.log10(a.today.tokens - was) / 6));
      out.push({ kind: "spark", agent: a.id, strength });
    }
    return out;
  }

  inbox(items: Conversation[], terminals: readonly UnlinkedTerminal[] = []): Pulse[] {
    this.terminals = terminals;
    const out: Pulse[] = [];
    const now = new Map(items.map((i) => [i.session, i]));
    for (const i of items) {
      const was = this.states.get(i.session);
      if (i.state === "permission" && was?.state !== "permission") out.push({ kind: "wait", session: i.session, agent: i.agent, on: true });
      if (was?.state === "permission" && i.state !== "permission") out.push({ kind: "wait", session: i.session, agent: i.agent, on: false });
      if (this.seen && was?.state === "working" && i.state === "idle") out.push({ kind: "ring", agent: i.agent, session: i.session });
    }
    for (const [session, was] of this.states) {
      if (!now.has(session) && was.state === "permission") out.push({ kind: "wait", session, agent: was.agent, on: false });
    }
    this.states = now;
    this.seen = true;
    return out;
  }

  /** The sessions waiting for permission now. */
  waiting(): { session: string; agent: string }[] {
    return [...this.states.values()].filter((i) => i.state === "permission").map((i) => ({ session: i.session, agent: i.agent }));
  }

  /** The backdrop also shows physical terminals without a current turn. */
  sessions() {
    return hiveWorkers(this.states.values(), this.terminals);
  }

  /** Working sessions per agent: how often each one sends a spark across. */
  working(): Record<string, number> {
    const out: Record<string, number> = {};
    for (const i of this.states.values()) if (i.state === "working") out[i.agent] = (out[i.agent] ?? 0) + 1;
    return out;
  }
}

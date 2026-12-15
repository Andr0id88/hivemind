import type { Pane } from "../api/overview";
import type { UnlinkedTerminal } from "../api/terminal-thumbnail";
import type { Session } from "./sim.ts";

export interface Conversation {
  session: string;
  agent: string;
  state: string;
  project?: string;
  pane?: Pane;
  discovery?: "codex-daemon";
  stale?: boolean;
}

const paneKey = (pane: Pane) => JSON.stringify([pane.socket ?? "", pane.id]);

/** Build display workers only. Never use these keys to open a terminal or identify a conversation. */
export function hiveWorkers(items: Iterable<Conversation>, terminals: readonly UnlinkedTerminal[]): Session[] {
  const workers: Session[] = [];
  const claimed = new Set<string>();
  // The shared Codex daemon reports active threads but cannot identify their
  // terminals. Count activity and open screens per full project path. Anonymous
  // slots survive a turn ending, a thread switch and changes in inbox order.
  const projects = new Map<string, { screens: number; states: string[] }>();
  function group(path: string) {
    const key = path.replace(/\/+$/, "") || path;
    let entry = projects.get(key);
    if (!entry) {
      entry = { screens: 0, states: [] };
      projects.set(key, entry);
    }
    return entry;
  }

  for (const { session, agent, state, project = "", pane, discovery, stale } of items) {
    if (pane) claimed.add(paneKey(pane));
    if (!pane && discovery === "codex-daemon") {
      // Only a current turn can add a worker. Screens survive failed reads
      // independently, and a confirmed close must retire the last worker.
      if (!stale) group(project).states.push(state);
    } else {
      workers.push({ session, agent, state, project });
    }
  }
  for (const { id, agent, project, pane } of terminals) {
    // A pane can become linked between the two reads of the discovery cache.
    const key = paneKey(pane);
    if (claimed.has(key)) continue;
    claimed.add(key);
    if (agent === "codex") group(project).screens++;
    else workers.push({ session: "terminal:" + id, agent, project, state: "standby" });
  }
  for (const [project, { screens, states }] of projects) {
    for (let i = 0; i < Math.max(screens, states.length); i++) {
      workers.push({ session: `codex-project:${i}:${project}`, agent: "codex", project, state: states[i] ?? "standby" });
    }
  }
  return workers;
}

// Everything the keyboard and the palette can do, by id. A view registers
// its own commands while it is shown; the shell registers the global ones.
import { readRecent, recentFirst } from "../recency";
const RECENT = "hivemind.recent-commands";

export interface Command {
  id: string;
  title: string;
  group: string;
  run: (ctx: { list: HTMLElement | null }) => void | Promise<void>;
  /** Shown in the palette; list movement and the like are keys only. */
  palette?: boolean;
  description?: string;
  keywords?: string;
  settingKey?: string;
  settingGroup?: string;
  label?: () => string;
  status?: () => string;
  available?: () => boolean;
}

class Registry {
  all = $state<Command[]>([]);
  recent = $state<string[]>(readRecent(RECENT));
  // Effect teardown can read an older reactive snapshot during a tab change.
  // Keep registration ownership outside that snapshot, then publish the list.
  private entries = new Map<string, { command: Command; owner: symbol }>();

  /** Adds commands; the returned function removes them again. */
  add(...cs: Command[]): () => void {
    const owner = Symbol();
    for (const command of cs) {
      const wrapped: Command = { ...command, run: async ctx => {
        await command.run(ctx);
        if (command.palette === false) return;
        this.recent = recentFirst(this.recent, command.id);
        try { localStorage.setItem(RECENT, JSON.stringify(this.recent)); } catch { /* usable without storage */ }
      } };
      this.entries.set(command.id, { command: wrapped, owner });
    }
    this.publish();
    return () => {
      for (const command of cs) if (this.entries.get(command.id)?.owner === owner) this.entries.delete(command.id);
      this.publish();
    };
  }

  private publish() { this.all = [...this.entries.values()].map(e => e.command); }

  get(id: string) {
    return this.all.find((c) => c.id === id);
  }
}

export const commands = new Registry();

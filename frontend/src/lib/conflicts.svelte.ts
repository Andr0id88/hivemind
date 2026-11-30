// Which open tasks change the same files: read with every inbox change and
// on a slow poll, shared by Work and the Overview.
import { Events } from "@wailsio/runtime";
import { service, errText } from "./api/rpc";

export interface ConflictRef { id: string; worktree: string; agent: string; title: string; branch: string }
export interface Conflict { a: ConflictRef; b: ConflictRef; file: string; overlap: boolean; lines: string; differentBases?: boolean; message: string }

const C = service("ConflictService");

class Conflicts {
  all = $state<Conflict[]>([]);
  error = $state('');
  private reading = false;

  async refresh() {
    if (this.reading) return;
    this.reading = true;
    try { this.all = await C<Conflict[] | null>('Find') ?? []; this.error = ''; }
    catch (e) { this.error = errText(e); }
    finally { this.reading = false; }
  }

  constructor() {
    const load = () => this.refresh();
    // A burst of events is one check, a second after the last of them.
    let soon: ReturnType<typeof setTimeout> | undefined;
    const later = () => {
      clearTimeout(soon);
      soon = setTimeout(load, 1000);
    };
    load();
    Events.On("inbox:changed", later);
    Events.On("board:changed", later);
    setInterval(load, 30000);
  }

  /** Conflicts the task with this id is in. */
  ofTask(id: string): Conflict[] {
    return this.all.filter((c) => c.a.id === id || c.b.id === id);
  }

  /** Conflicts of the task working in this directory. */
  ofWorktree(dir: string): Conflict[] {
    return this.all.filter((c) => c.a.worktree === dir || c.b.worktree === dir);
  }
}

export const conflicts = new Conflicts();

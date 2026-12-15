// Fetches each terminal's output after the backend says there is some. The
// notice carries no bytes (see TerminalEvent in internal/services): the bytes
// come from a service call, one at a time per terminal, from the last entry
// taken, so nothing is written twice or out of order.

export interface Entry {
  seq: number;
  replay?: boolean;
  data: string;
  done: boolean;
  error: string;
}
// A second reader can be restoring saved output, or following the same
// live session in another window that already answered a terminal query.
export type Delivery = "live" | "history" | "duplicate";
export interface Batch {
  entries: Entry[] | null;
  missed: boolean;
}

type State = {
  after: number;
  retry?: ReturnType<typeof setTimeout>;
  running: Promise<void> | null;
  again: boolean;
  dropped: boolean;
};

export class Feed {
  private s = new Map<string, State>();

  private fetch: (id: string, after: number) => Promise<Batch>;
  private deliver: (id: string, e: Entry, delivery: Delivery) => void;
  private gap: (id: string) => void;
  private retryMs: number;

  constructor(
    fetch: (id: string, after: number) => Promise<Batch>,
    deliver: (id: string, e: Entry, delivery: Delivery) => void,
    gap: (id: string) => void,
    retryMs = 1000,
  ) {
    this.fetch = fetch;
    this.deliver = deliver;
    this.gap = gap;
    this.retryMs = retryMs;
  }

  /** Every new tab fetches from the start, including output before it opened. */
  ready(id: string) {
    if (!this.s.has(id)) this.s.set(id, { after: 0, running: null, again: false, dropped: false });
    this.want(id);
  }

  /** The backend has output for id. */
  want(id: string) {
    const st = this.s.get(id);
    if (!st) return;
    clearTimeout(st.retry);
    if (st.running) {
      st.again = true;
      return;
    }
    st.running = this.run(id, st);
  }

  /** The terminal is gone: stop fetching for it. */
  drop(id: string) {
    const st = this.s.get(id);
    if (!st) return;
    st.dropped = true;
    clearTimeout(st.retry);
    this.s.delete(id);
  }

  /** Resolves when no fetch for id is running (for tests). */
  async idle(id: string) {
    for (let st = this.s.get(id); st?.running; st = this.s.get(id)) await st.running;
  }

  private async run(id: string, st: State) {
    try {
      do {
        st.again = false;
        const b = await this.fetch(id, st.after);
        if (st.dropped) return;
        if (b.missed) this.gap(id);
        const initial = st.after === 0;
        for (const e of b.entries ?? []) {
          if (e.seq <= st.after) continue;
          st.after = e.seq;
          this.deliver(id, e, !e.replay ? "live" : initial ? "history" : "duplicate");
        }
      } while (st.again && !st.dropped);
    } catch {
      if (!st.dropped) st.retry = setTimeout(() => this.want(id), this.retryMs);
    } finally {
      st.running = null;
    }
  }
}

// Each terminal owns its own input order and last acknowledged size. Output
// stays independent so a slow write cannot block the program's response.
type Size = { cols: number; rows: number };

export class TerminalIO {
  private write: (text: string) => Promise<void>;
  private size: (cols: number, rows: number) => Promise<void>;
  private fail: (kind: "input" | "resize", error: unknown) => void;
  private preparing = Promise.resolve();
  private tail = Promise.resolve(true);
  private closed = false;
  private paused = false;
  private generation = 0;
  private pending?: Size;
  private applied?: Size;
  private resizing = false;

  constructor(write: TerminalIO["write"], size: TerminalIO["size"], fail: TerminalIO["fail"]) {
    this.write = write;
    this.size = size;
    this.fail = fail;
  }

  get accepting() { return !this.closed && !this.paused; }

  // Reserve keyboard order before starting an asynchronous clipboard read.
  // Preparing a paste needn't wait for an earlier PTY acknowledgement.
  prepare(action: (current: () => boolean) => void | Promise<void>): Promise<void> {
    if (!this.accepting) return Promise.resolve();
    const generation = this.generation;
    const current = () => this.accepting && generation === this.generation;
    this.preparing = this.preparing.then(async () => {
      if (!current()) return;
      try {
        await action(current);
      } catch (e) {
        if (current()) this.pause(e);
      }
    });
    return this.preparing;
  }

  private pause(error: unknown) {
    this.generation++;
    this.paused = true;
    this.preparing = Promise.resolve();
    this.fail("input", error);
  }

  type(text: string): Promise<boolean> {
    if (!this.accepting) return Promise.resolve(false);
    const generation = this.generation;
    // Keep Enter behind the prompt. A lost acknowledgement is ambiguous,
    // so never replay a write or submit the rest of a failed command.
    this.tail = this.tail.then(async () => {
      if (this.closed || generation !== this.generation) return false;
      try {
        await this.write(text);
        return !this.closed;
      } catch (e) {
        if (!this.closed && generation === this.generation) this.pause(e);
        return false;
      }
    });
    return this.tail;
  }

  resume() {
    this.paused = false;
  }

  async resize(cols: number, rows: number) {
    if (this.closed) return;
    this.pending = { cols, rows };
    if (this.resizing) return;
    this.resizing = true;
    try {
      while (this.pending && !this.closed) {
        const next: Size = this.pending;
        this.pending = undefined;
        if (this.applied?.cols === next.cols && this.applied.rows === next.rows) continue;
        try {
          await this.size(next.cols, next.rows);
          this.applied = next;
        } catch (e) {
          this.applied = undefined;
          if (!this.closed) this.fail("resize", e);
        }
      }
    } finally {
      this.resizing = false;
    }
  }

  dispose() {
    this.closed = true;
  }
}

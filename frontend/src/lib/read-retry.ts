/** One keyboard action retries visible failed reads. It never replays mutations. */
export class ReadRetries {
  private reads = new Map<symbol, () => Promise<void>>();
  private unregister: (() => void) | undefined;
  private pending: Promise<void> | undefined;
  private register: (run: () => Promise<void>) => () => void;
  constructor(register: (run: () => Promise<void>) => () => void) { this.register = register; }

  add(read: () => Promise<void>): () => void {
    const owner = Symbol();
    this.reads.set(owner, read);
    this.sync();
    return () => { this.reads.delete(owner); this.sync(); };
  }

  private sync() {
    this.unregister?.();
    this.unregister = this.reads.size ? this.register(() => this.run()) : undefined;
  }

  run(): Promise<void> {
    if (this.pending) return this.pending;
    this.pending = Promise.allSettled([...this.reads.values()].map(read => Promise.resolve().then(read))).then(() => {}).finally(() => { this.pending = undefined; });
    return this.pending;
  }
}

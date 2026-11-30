// One at a time: while a call is on its way, the next press does nothing,
// so Enter twice does not send the same thing twice.

/** fn, guarded: a call while one is pending returns false and does not run.
 *  busy hears true when a call starts and false when it ends, failed or not. */
export function single(fn: () => Promise<unknown>, busy: (b: boolean) => void = () => {}): () => Promise<boolean> {
  let pending = false;
  return async () => {
    if (pending) return false;
    pending = true;
    busy(true);
    try { await fn(); return true; } finally { pending = false; busy(false); }
  };
}

export interface ContextSnapshot {
  tokens?: number; limit?: number; model?: string; at: string; source?: string;
  stale: boolean; reason?: string; error?: string;
}
export function contextView(value: ContextSnapshot | undefined, now: number) {
  const used = value?.tokens;
  const known = typeof used === 'number' && Number.isFinite(used) && used >= 0;
  const capacity = value?.limit;
  const bounded = known && typeof capacity === 'number' && Number.isFinite(capacity) && capacity > 0;
  const timestamp = value?.at ? Date.parse(value.at) : NaN;
  const stale = !!value?.stale || (known && Number.isFinite(timestamp) && now - timestamp > 600000);
  const pct = bounded ? 100 * used / capacity : null;
  return {known, bounded, stale, pct, high: bounded && !stale && !value?.error && pct! >= 80};
}

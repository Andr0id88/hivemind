// How far a plan has come, from its SDD ledger, and the background tasks a
// session runs, as words for the Overview's Running now.
export interface Plan { done: number; total: number; current?: string }
export interface BgTask { kind: string; label: string; since: string; activity: string; calls?: number }

export function planLine(p: Plan): string {
  return `${p.done} of ${p.total} · ${p.current || "all tasks done"}`;
}

export function elapsed(since: string, now: number): string {
  const s = Math.max(0, Math.floor((now - Date.parse(since)) / 1000));
  const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60);
  if (h > 0) return `${h}h${String(m).padStart(2, "0")}m`;
  return `${m}m${String(s % 60).padStart(2, "0")}s`;
}

export function visible<T>(rows: T[], max: number): { rows: T[]; more: number } {
  return { rows: rows.slice(0, max), more: Math.max(0, rows.length - max) };
}

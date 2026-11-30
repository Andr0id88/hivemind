// The Activity view's arithmetic, kept pure so the node tests can import it.

export type Period = "today" | "7d" | "30d" | "all";

/** Where a period starts, as the backend reads a time: Go's zero time for all. */
export function since(p: Period, now: number): string {
  if (p === "all") return "0001-01-01T00:00:00Z";
  if (p === "today") { const d = new Date(now); d.setHours(0, 0, 0, 0); return d.toISOString(); }
  return new Date(now - (p === "7d" ? 7 : 30) * 864e5).toISOString();
}

/** The tool step nearest a command's time, or -1 when the session has none. */
export function nearestStep(steps: { at: string; kind: string }[], at: string): number {
  const t = Date.parse(at);
  let best = -1, gap = Infinity;
  steps.forEach((s, i) => {
    const d = Math.abs(Date.parse(s.at) - t);
    if (s.kind === "tool" && d < gap) { best = i; gap = d; }
  });
  return best;
}

type Id = { agent: string; key: string; kind?: string };
/** How many of the rows a refresh brought sit above the first one shown. */
export function newAbove(shown: Id[], fresh: Id[]): number {
  if (!shown.length) return 0;
  const i = fresh.findIndex((r) => r.agent === shown[0].agent && r.key === shown[0].key && r.kind === shown[0].kind);
  return Math.max(0, i);
}

/** What the view shows: all of it, commands only, a command status, or
 *  the files written. */
export type Shown = "" | "commands" | "failed" | "blocked" | "risky" | "writes";

/** A Shown as the backend asks it: All is the commands with the writes. */
export function asked(s: Shown): { status: "" | "failed" | "blocked" | "risky" | "writes"; writes: boolean } {
  if (s === "") return { status: "", writes: true };
  if (s === "commands") return { status: "", writes: false };
  return { status: s, writes: false };
}

type Counts = { total: number; failed: number; blocked: number; risky: number; writes: number };
/** How many rows there are for what is shown. */
export function total(s: Shown, c: Counts): number {
  return s === "" ? c.total + c.writes : s === "commands" ? c.total : c[s];
}

/** The directory a file is in: "" for a bare name. */
export function dirOf(path: string): string {
  const i = path.lastIndexOf("/");
  return i < 0 ? "" : i === 0 ? "/" : path.slice(0, i);
}

/** The project a file belongs to: the deepest of dirs it is under, else
 *  the directory it is in. */
export function projectOf(path: string, dirs: string[]): string {
  let best = "";
  for (const d of dirs) if (path.startsWith(d.replace(/\/+$/, "") + "/") && d.length > best.length) best = d;
  return best || dirOf(path);
}

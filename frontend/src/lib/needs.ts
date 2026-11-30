// Which waiting agent Ctrl Space j goes to: permission requests first (they
// block the agent), then finished turns, the longest waiting first; from
// one of them, the one after it, round again at the end.
type Item = { session: string; state: string; since: string };

export function needsOrder<T extends Item>(items: T[]): T[] {
  const rank = (s: string) => (s === "permission" ? 0 : s === "failed" ? 1 : 2);
  return items
    .filter((i) => i.state === "permission" || i.state === "failed" || i.state === "idle")
    .sort((a, b) => rank(a.state) - rank(b.state) || Date.parse(a.since) - Date.parse(b.since));
}

/** The next waiting agent after the session in the current pane ("" or one
 *  not waiting: the first); null when none waits. */
export function nextNeed<T extends Item>(items: T[], current: string): T | null {
  const order = needsOrder(items);
  if (!order.length) return null;
  const at = order.findIndex((i) => i.session === current);
  return order[(at + 1) % order.length];
}

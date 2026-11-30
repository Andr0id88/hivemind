// fzf-style matching for short names: every query character in order, with
// bonuses for word starts and runs, so "ana30" finds "Analytics: last 30 days".
// null when it does not match.
export function fuzzy(query: string, text: string): number | null {
  const q = query.toLowerCase().replace(/\s+/g, "");
  if (!q) return 0;
  const t = text.toLowerCase();
  let score = 0, ti = 0, run = 0;
  for (const c of q) {
    const at = t.indexOf(c, ti);
    if (at < 0) return null;
    const start = at === 0 || /[\s:./_-]/.test(t[at - 1]);
    run = at === ti ? run + 1 : 0;
    score += 1 + (start ? 3 : 0) + run * 2 - Math.min(3, at - ti) * 0.2;
    ti = at + 1;
  }
  return score - t.length * 0.01;
}

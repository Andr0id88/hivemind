// The session picker's rows: favourites and your work, with the short and
// automated ones (reviews, briefs, Codex's own runs) collapsed until asked
// for. A typed query searches them all, short ones last.
export function visibleSessions<T extends { short?: boolean }>(rows: T[], query: string, showShort: boolean): { rows: T[]; hidden: number } {
  const long = rows.filter((x) => !x.short), short = rows.filter((x) => x.short);
  if (query.trim() || showShort) return { rows: [...long, ...short], hidden: 0 };
  return { rows: long, hidden: short.length };
}

/** Where the row with key agent/id is now, or the first row. */
export function indexOfKey(rows: { agent: string; id: string }[], key: string): number {
  return Math.max(0, rows.findIndex((x) => `${x.agent}/${x.id}` === key));
}

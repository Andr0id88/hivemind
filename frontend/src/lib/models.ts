// The model picker's rows: the agent's default, the models it offers, and a
// name typed that it does not list.

export type ModelChoice = { name: string; recent: boolean };
export type ModelRow = { kind: "default" } | { kind: "model"; name: string; recent: boolean } | { kind: "custom"; name: string };

/** What the Go side accepts as a model: never a flag, nothing a shell reads. */
export function modelName(s: string): boolean {
  return /^[A-Za-z0-9][A-Za-z0-9._:/[\]-]*$/.test(s);
}

/** How well a query matches a name, null for not at all: keys/fuzzy's. */
export type Match = (query: string, text: string) => number | null;

/** current is the default's model ("" when the agent's own); it keeps the
 *  default row in view while the query matches it. */
export function modelRows(query: string, choices: ModelChoice[], current: string, match: Match): ModelRow[] {
  const q = query.trim();
  const rows: ModelRow[] = [];
  if (!q || match(q, "default") !== null || (current && match(q, current) !== null)) rows.push({ kind: "default" });
  const scored = choices.map((c, i) => ({ c, i, s: q ? match(q, c.name) : 0 }))
    .filter((x): x is { c: ModelChoice; i: number; s: number } => x.s !== null);
  if (q) scored.sort((a, b) => b.s - a.s || a.i - b.i);
  for (const { c } of scored) rows.push({ kind: "model", name: c.name, recent: c.recent });
  if (q && modelName(q) && !choices.some((c) => c.name === q)) rows.push({ kind: "custom", name: q });
  return rows;
}

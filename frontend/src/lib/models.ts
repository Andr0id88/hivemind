// The model picker's rows: the agent's default, the models it offers, and a
// name typed that it does not list.

export type ModelDetails = {
  label: string; provider?: string; description?: string; context?: number; output?: number;
};
export type ModelChoice = { name: string; recent: boolean; details?: ModelDetails };
export type ModelRow = { kind: "default" } | ({ kind: "model" } & ModelChoice) | { kind: "custom"; name: string };

/** What the Go side accepts as a model: never a flag, nothing a shell reads. */
export function modelName(s: string): boolean {
  return /^[A-Za-z0-9][A-Za-z0-9._:/[\]-]*$/.test(s);
}

/** How well a query matches a name, null for not at all: keys/fuzzy's. */
export type Match = (query: string, text: string) => number | null;

/** current is the default's model ("" when the agent's own); it keeps the
 *  default row in view while the query matches it. */
export function modelRows(query: string, choices: ModelChoice[], current: string, match: Match, qualified = false): ModelRow[] {
  const q = query.trim();
  const rows: ModelRow[] = [];
  if (!q || match(q, "default") !== null || (current && match(q, current) !== null)) rows.push({ kind: "default" });
  const scored = choices.map((c, i) => {
    const d = c.details;
    const text = d ? [c.name, d.label, d.provider, d.description].filter(Boolean).join(" ") : c.name;
    return { c, i, s: q ? match(q, text) : 0 };
  })
    .filter((x): x is { c: ModelChoice; i: number; s: number } => x.s !== null);
  if (q) scored.sort((a, b) => b.s - a.s || a.i - b.i);
  for (const { c } of scored) rows.push({ ...c, kind: "model" });
  const valid = !qualified || /^[^/]+\/[^/].*$/.test(q);
  if (q && valid && modelName(q) && !choices.some((c) => c.name === q)) rows.push({ kind: "custom", name: q });
  return rows;
}

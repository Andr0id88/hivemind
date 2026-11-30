/** Bounded, unique IDs only: never store command arguments or terminal text. */
export function recentFirst(ids: readonly string[], id: string, limit = 24): string[] {
  return [id, ...ids.filter(x => x !== id)].slice(0, limit);
}

export function readRecent(key: string): string[] {
  try {
    const value: unknown = JSON.parse(localStorage.getItem(key) ?? "[]");
    return Array.isArray(value) ? [...new Set(value.filter((x): x is string => typeof x === "string"))].slice(0, 24) : [];
  } catch { return []; }
}

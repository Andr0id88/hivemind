// Starred project folders: quick starts in New terminal and Choose project.

interface Key { key: string; code: string; ctrlKey: boolean; altKey: boolean; metaKey: boolean; shiftKey: boolean; isComposing: boolean }

/** Alt 1–9 is favourite 0–8. The physical digit counts too, for layouts
 *  where Alt and a digit print another character. */
export function favDigit(e: Key): number | null {
  if (!e.altKey || e.ctrlKey || e.metaKey || e.isComposing) return null;
  const d = /^[1-9]$/.test(e.key) ? e.key : /^Digit[1-9]$/.test(e.code) ? e.code.slice(5) : "";
  return d ? Number(d) - 1 : null;
}

/** Ctrl S stars or unstars a project folder. */
export function starKey(e: Key): boolean {
  return e.ctrlKey && !e.altKey && !e.metaKey && !e.shiftKey && !e.isComposing && e.key.toLowerCase() === "s";
}

/** Favourites in the order they were starred, then the other folders; a
 *  query keeps the matches of each, best first. */
export function projectRows(favs: string[], dirs: string[], query: string, score: (q: string, t: string) => number | null): string[] {
  const rank = (list: string[]) => list.map((dir) => ({ dir, s: score(query, dir) })).filter((x) => x.s !== null)
    .sort((a, b) => (query.trim() ? b.s! - a.s! : 0)).map((x) => x.dir);
  const starred = new Set(favs);
  return [...rank(favs), ...rank(dirs.filter((d) => !starred.has(d)))];
}

/** A folder's short name for a chip: its last part. */
export const folderName = (dir: string): string => dir.replace(/\/+$/, "").split("/").pop() || "/";

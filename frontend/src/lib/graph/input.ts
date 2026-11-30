// The brain graph's keyboard, and when its light flows. Pure, so
// scripts/graph-input.test.ts can check that the graph never takes a key
// that belongs to the app (the second key of g o, the leader, chords).

export type GraphAction = "search" | "next" | "prev" | "follow" | "back" | "open" | "fit" | "zoomIn" | "zoomOut" | "scope" | "index" | "problems" | "clear";

const ACTIONS: Record<string, GraphAction> = {
  "/": "search", j: "next", ArrowDown: "next", k: "prev", ArrowUp: "prev", Enter: "follow", Backspace: "back",
  o: "open", f: "fit", "+": "zoomIn", "=": "zoomIn", "-": "zoomOut", s: "scope", i: "index", p: "problems", Escape: "clear",
};

interface Key { key: string; ctrlKey: boolean; altKey: boolean; metaKey: boolean }

/** The graph's action for a key, or null when the key is the app's: a
 *  chord, or the next key of a sequence the app has started (pending is
 *  "g" after g, non-empty while the leader's menu is open). */
export function graphAction(e: Key, pending: string): GraphAction | null {
  if (pending || e.ctrlKey || e.altKey || e.metaKey) return null;
  return ACTIONS[e.key] ?? null;
}

/** Whether the graph's search field keeps a key to itself: Enter (select
 *  the match) and Escape (leave the field). Chords go on to the app. */
export function searchSwallows(e: Key): boolean {
  return !e.ctrlKey && !e.altKey && !e.metaKey && (e.key === "Enter" || e.key === "Escape");
}

/** How long the light keeps flowing after the last input. */
export const FLOW_AWAKE_MS = 20_000;

/** Whether light should flow now: not while hidden or under reduced motion,
 *  and only for a while after the last mouse or key input, so a graph left
 *  open costs nothing. */
export function flowAwake(lastInput: number, now: number, hidden: boolean, reduced: boolean): boolean {
  return !hidden && !reduced && now - lastInput <= FLOW_AWAKE_MS;
}

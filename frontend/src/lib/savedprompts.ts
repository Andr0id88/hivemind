// The saved prompts picker and form, without the window: ordering,
// filtering, the values a form starts with, where Paste goes.
import { fuzzy } from "./keys/fuzzy.ts";
import type { PromptView } from "./api/prompts";

export type { Target } from "./api/prompts";

/** Favourites first, then recently used, then by name; broken files last. */
export function order(ps: PromptView[]): PromptView[] {
  return [...ps].sort((a, b) =>
    Number(!!a.broken) - Number(!!b.broken) || Number(!!b.fav) - Number(!!a.fav) ||
    (b.used || "").localeCompare(a.used || "") || a.name.localeCompare(b.name));
}

export function matches(p: PromptView, query: string): number | null {
  return fuzzy(query, `${p.name} ${p.text}`);
}

/** Each blank's starting value: what was typed last time, else its default. */
export function startValues(p: PromptView): Record<string, string> {
  const out: Record<string, string> = {};
  for (const b of p.blanks ?? []) out[b.name] = p.last?.[b.name]?.trim() || b.default;
  return out;
}

/** Where Paste goes, or why it cannot: it needs an agent in focus, and one
 *  is only in focus in the Terminals view; elsewhere the last tab used is
 *  out of sight. */
export function pasteTarget(here: { agent: string; pane: string; tab: string } | null, view = "terminals"): { pane: string; tab: string } | string {
  if (view !== "terminals" || !here?.agent) return "Focus a pane running an agent, then paste";
  return { pane: here.pane, tab: here.pane ? "" : here.tab };
}

/** A search hit holds only the start of its prompt; the session has all of
 *  it. The whole text when the session still has it, else the hit's. */
export function fullPrompt(hit: { at: string; text: string }, list: { at: string; text: string }[] | null): string {
  const matches = list?.filter(p => p.at === hit.at) ?? [];
  if (matches.length < 2) return matches[0]?.text ?? hit.text;
  // A timestamp can cover multiple prompts. Never guess when masking or
  // a shared prefix prevents us from identifying the selected result.
  const shortened = hit.text.endsWith("…");
  const prefix = shortened ? hit.text.slice(0, -1) : hit.text;
  const candidates = new Set(matches.map(p => p.text).filter(text =>
    shortened ? text.startsWith(prefix) : text === prefix));
  if (candidates.size !== 1) throw Error("Several prompts share the same time. Open the session to choose the text.");
  return [...candidates][0];
}

/** Where focus starts in the fill-in form: the first blank, or with none the
 *  launch button, so Enter launches (a target button would only switch). */
export function formFocus(blankCount: number): string {
  return blankCount > 0 ? ".form input" : "button.go";
}

/** Back from editing prompt id: the prompt as it is now in rows (null when
 *  it is gone), its place there, and the form's values: what was typed for
 *  each blank it still has, the start value for a blank that is new. */
export function afterEdit(rows: PromptView[], id: string, typed: Record<string, string>): { prompt: PromptView | null; index: number; values: Record<string, string> } {
  const index = rows.findIndex((p) => p.id === id);
  const prompt = index < 0 ? null : rows[index];
  const values: Record<string, string> = {};
  if (prompt) {
    const start = startValues(prompt);
    for (const b of prompt.blanks ?? []) values[b.name] = Object.hasOwn(typed, b.name) && typed[b.name] ? typed[b.name] : start[b.name];
  }
  return { prompt, index, values };
}

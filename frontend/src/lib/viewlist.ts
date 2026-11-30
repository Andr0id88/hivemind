// The sidebar's views: the built-in list, and the one the settings make of
// it (the same rules as SettingsService.Views in Go). Pure, so the node
// tests can import it.
import type { View } from "./nav.svelte";

export const VIEWS: { id: Exclude<View, "settings">; name: string }[] = [
  { id: "overview", name: "Overview" },
  { id: "hive", name: "Work" },
  { id: "terminals", name: "Terminals" },
  { id: "sessions", name: "Sessions" },
  { id: "brain", name: "Knowledge" },
];

/** views.order first (unknown ids dropped), then any view it does not name
 *  in the built-in order, so one added later still shows; less views.hidden. */
export function views(order: string[], hidden: string[]): typeof VIEWS {
  const out: typeof VIEWS = [];
  for (const oldID of [...(order ?? []), ...VIEWS.map((v) => v.id)]) {
    const id = viewID(oldID);
    const v = VIEWS.find((x) => x.id === id);
    if (v && !out.includes(v) && !viewHidden(id, hidden ?? [])) out.push(v);
  }
  return out;
}

/** The view to open at start, from startup.view and startup.last: an
 *  unknown one is the Overview. */
export function startView(setting: string, last: string): View {
  const known = (id: string): id is View => id === "settings" || id === "tasks" || id === "analytics" || id === "commands" || id === "config" || VIEWS.some((v) => v.id === id);
  let want = setting === "last" ? last : setting;
  if (want === "board") want = "tasks"; // the Board is part of Work now
  return known(want) ? want : "overview";
}

/** Stable legacy destinations remain callable while the sidebar has one hub. */
export const viewID = (id: string) => id === 'tasks' || id === 'board' ? 'hive' : id === 'analytics' ? 'overview' : id === 'commands' ? 'sessions' : id === 'config' ? 'brain' : id;
const aliasesFor = (id: string): string[] => ({hive:['hive','tasks','board'],overview:['overview','analytics'],sessions:['sessions','commands'],brain:['brain','config']}[id] ?? [id]);
export function viewHidden(id: string, hidden: string[]): boolean {
  if (id === 'hive') return hidden.includes('hive') && (hidden.includes('tasks') || hidden.includes('board'));
  return aliasesFor(id).every(alias => hidden.includes(alias));
}
export function setViewHidden(id: string, hidden: string[], hide: boolean): string[] {
  const aliases = aliasesFor(viewID(id));
  const rest = hidden.filter(v => !aliases.includes(v));
  return hide ? [...rest, ...aliases] : rest;
}

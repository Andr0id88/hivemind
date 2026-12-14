// The Settings view's pure decisions: what counts as changed, how a value
// reads, one key as config.toml text, search grouping and highlighting,
// sections, and what undo does. No runes and no backend, so node tests it.
import type { Def, Source, Val } from "./settings.svelte";
import { agentName, isManual } from "./agents.ts";

/** A value counts as changed only when the Settings view saved it. */
export const isChanged = (source: Source): boolean => source === "ui";

/** Whether a row shows as changed; the Views row also owns the hidden views (views.hidden has no row). */
export const rowKeys = (d: Def): string[] => d.key === "views.order" ? [d.key, "views.hidden"] : [d.key];
export const rowChanged = (d: Def, sourceOf: (key: string) => Source): boolean =>
  rowKeys(d).some(k => isChanged(sourceOf(k)));

/** The key whose row shows a setting: views.hidden is edited on the Views row. */
export const rowKey = (key: string): string => (key === "views.hidden" ? "views.order" : key);

/** Per group: how many rows were changed here, and whether config.toml pins any. */
export function groupStatus(rows: Def[], sourceOf: (key: string) => Source): Map<string, { changed: number; locked: boolean }> {
  const out = new Map<string, { changed: number; locked: boolean }>();
  for (const d of rows) {
    const s = out.get(d.group) ?? { changed: 0, locked: false };
    const locked = rowKeys(d).some(k => sourceOf(k) === "toml");
    if (rowChanged(d, sourceOf)) s.changed++;
    if (locked) s.locked = true;
    out.set(d.group, s);
  }
  return out;
}

const percent = (d: Def) => d.key === "ui.scale" || d.key.endsWith("_opacity");

/** A value as the controls show it: choice labels, On/Off, percentages. */
export function formatValue(def: Def, value: unknown): string {
  if (def.key === "bug_hunt.model" && !value) return "First available local model";
  if (def.kind === "enum") return choiceLabel(def, value);
  if (def.kind === "bool") return value ? "On" : "Off";
  if (def.kind === "list") return Array.isArray(value) && value.length ? value.join(", ") : "None";
  if ((def.kind === "float" || def.kind === "int") && typeof value === "number") {
    if (percent(def)) return `${Math.round(value * 100)} %`;
    if (Number.isInteger(value) && Math.abs(value) >= 1000) return String(value).replace(/\B(?=(\d{3})+(?!\d))/g, " ");
    return String(value);
  }
  if (value === "" || value === undefined || value === null) return def.placeholder || "Built-in";
  return def.choices?.find((c) => c.value === value)?.label ?? String(value);
}

/** An enum value's label, also for a legacy value the list no longer offers. */
export function choiceLabel(def: Def, value: unknown): string {
  return [...(def.choices ?? []), ...(def.legacy ?? [])].find((c) => c.value === value)?.label ?? String(value ?? "");
}

/** The choices a dropdown offers: the current ones, plus a saved legacy value so it still shows. */
export function choicesFor(def: Def, value: unknown): { value: string; label: string }[] {
  const out = (def.choices ?? []).map((c) => ({ value: c.value, label: String(c.label) }));
  const old = def.legacy?.find((c) => c.value === value);
  return old && !out.some((c) => c.value === old.value) ? [...out, { value: old.value, label: String(old.label) }] : out;
}

const tomlValue = (v: unknown): string =>
  Array.isArray(v) ? `[${v.map(tomlValue).join(", ")}]` : typeof v === "string" ? JSON.stringify(v) : String(v);

/** One setting as config.toml text, for pasting into dotfiles; "" for keys config.toml does not take. */
export function tomlSnippet(def: Def, value: unknown): string {
  const path = def.toml || def.key;
  if (path === "-") return "";
  const parts = path.split(".");
  const key = parts.pop()!;
  return `${parts.length ? `[${parts.join(".")}]\n` : ""}${key} = ${tomlValue(value)}\n`;
}

/** Text split into literal, case-insensitive hits; the segments join back to the text. */
export function highlight(text: string, words: string[]): { text: string; hit: boolean }[] {
  if (!text) return [];
  const lower = text.toLowerCase();
  const marks = new Array<boolean>(text.length).fill(false);
  for (const w of words.map((w) => w.toLowerCase()).filter(Boolean)) {
    for (let i = lower.indexOf(w); i !== -1; i = lower.indexOf(w, i + 1)) marks.fill(true, i, i + w.length);
  }
  const out: { text: string; hit: boolean }[] = [];
  for (let i = 0; i < text.length; i++) {
    const last = out[out.length - 1];
    if (last && last.hit === marks[i]) last.text += text[i];
    else out.push({ text: text[i], hit: marks[i] });
  }
  return out;
}

/** The card a setting sits in within its group's page. */
export function sectionFor(def: Def, group: string): string {
  const k = def.key;
  if (group === "Agents") return k.startsWith("council.") || k === "pair.opens" ? "Pair & council" : k === "prompts.dir" ? "Saved prompts" : "Agent defaults";
  if (group === "Notifications") return k.startsWith("notify.quiet") ? "Quiet hours" : k.startsWith("notify.quota") ? "Usage warnings" : "Activity";
  if (group === "Sidebar") return k === "sidebar.theme" ? "Theme" : k === "sidebar.accent" || k === "sidebar.glow" ? "Colour & light" : "Layout & navigation";
  if (group === "Appearance") return k === "ui.workspace_background" || k === "ui.reduce_motion" ? "Artwork & motion" : "Typography & layout";
  if (group === "Terminals") {
    if (/wallpaper|^terminal\.background/.test(k)) return "Background";
    if (/font|scrollback|copy_on_select|cursor_blink/.test(k)) return "Text and history";
    if (/line_background|blend_neutral/.test(k)) return "Coloured lines";
    if (/hive_|terminal\.motion/.test(k)) return "Hive art";
    return "Interaction";
  }
  if (group === "Startup") return k === "startup.recovery" ? "Workspace recovery" : "Views";
  if (group === "Knowledge") return k === "brain.vault" ? "Memory vault" : "Session sweep";
  if (group === "About") return "Updates";
  return group;
}

const READING_ORDER: Record<string, string[]> = {
  Terminals: ["Text and history", "Background", "Coloured lines", "Hive art", "Interaction"],
};

/** Section titles in the page's reading order; groups without one keep schema order. */
export function orderSections(titles: string[], group: string): string[] {
  const order = READING_ORDER[group];
  if (!order) return titles;
  const at = (t: string) => (order.includes(t) ? order.indexOf(t) : order.length);
  return [...titles].sort((a, b) => at(a) - at(b));
}

export const matchesSetting = (d: Def, words: string[]) => {
  const text = settingKeywords(d);
  return words.every((w) => text.includes(w));
}

/** Matching rows, grouped by category and section, in schema order. */
export function searchGroups(rows: Def[], words: string[], section: (d: Def) => string): { group: string; section: string; rows: Def[] }[] {
  const out: { group: string; section: string; rows: Def[] }[] = [];
  for (const d of rows) {
    if (!matchesSetting(d, words)) continue;
    const s = section(d);
    const g = out.find((x) => x.group === d.group && x.section === s);
    if (g) g.rows.push(d); else out.push({ group: d.group, section: s, rows: [d] });
  }
  return out;
}

/** Undo of one change: back to what was saved before, or to the default. */
export function undoAction(before: Val | undefined): { kind: "reset" } | { kind: "set"; value: unknown } {
  return !before || before.source === "default" ? { kind: "reset" } : { kind: "set", value: before.value };
}

/** Many or long choices wrap in a segmented control; they get a dropdown. */
export function useSelect(def: Def): boolean {
  const c = def.choices ?? [];
  return c.length > 3 || c.reduce((n, x) => n + String(x.label).length, 0) > 28;
}

/** A members list's choices. council.leave_out offers no manual agent (those
 *  join through council.include), but one it already lists stays offered,
 *  unticked, so it can be ticked back out of the list. */
export function memberChoices(d: Def, value: string[]): { value: string; label: string }[] {
  const choices = (d.choices ?? []).map((c) => ({ value: c.value, label: String(c.label) }));
  if (d.key !== "council.leave_out") return choices;
  const kept = value.filter((v) => isManual(v) && !choices.some((c) => c.value === v));
  return [...choices, ...kept.map((v) => ({ value: v, label: agentName(v) }))];
}

const names: Record<string, string> = {
  Startup: "Workspace",
  About: "About & updates", Health: "Installation health", Approvals: "Command approvals",
};
export const groupName = (group: string) => names[group] ?? group;

export function settingKeywords(d: Def) {
  return [d.label, d.key, d.toml, d.group, groupName(d.group), sectionFor(d, d.group), d.help,
    d.key === "views.order" ? "views.hidden" : "", d.choices?.map(c => c.label + " " + c.value).join(" ")].join(" ").toLowerCase();
}

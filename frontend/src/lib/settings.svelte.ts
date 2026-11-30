// How Hivemind looks and behaves, as the backend merged it: defaults <
// what the Settings view saved < config.toml (internal/settings). One store
// for the window; a local copy only makes the first paint right before the
// backend has answered.
import { Events } from "@wailsio/runtime";
import { errText, service } from "./api/rpc";
import { rowKey, undoAction } from "./settings-model";
import { resolveDefaultAgent } from "./default-agent";

export type Kind = "bool" | "int" | "float" | "enum" | "string" | "list";
export interface Choice { value: string; label: string }
export interface Def {
  key: string; group: string; label: string; help?: string; kind: Kind; default: unknown;
  min?: number; max?: number; step?: number; choices?: Choice[]; pattern?: string; suggest?: string[]; toml: string; noRow?: boolean; when?: string;
  /** Enum values still accepted when saved earlier, but no longer offered. */
  legacy?: Choice[];
  /** What an empty string value means. */
  placeholder?: string;
}
export type Source = "default" | "ui" | "toml";
export interface Val { value: unknown; source: Source }
interface State { values: Record<string, Val>; problems: string[]; path: string }

const S = service("SettingsService");
const CACHE = "hivemind.settings";

function cached(): Record<string, Val> {
  try { return JSON.parse(localStorage.getItem(CACHE) ?? "{}") ?? {}; } catch { return {}; }
}

class Settings {
  defs = $state<Def[]>([]);
  values = $state<Record<string, Val>>(cached());
  problems = $state<string[]>([]);
  path = $state("");
  loadError = $state("");
  schemaError = $state("");
  /** Why the last change to a key was not saved, by key. */
  errors = $state<Record<string, string>>({});
  /** Resolves once the backend has answered the first time. */
  ready: Promise<void>;
  private listeners = new Set<() => void>();

  constructor() {
    this.ready = this.reload();
    Events.On("settings:changed", () => void this.load());
    // A config.toml edited while the window was elsewhere shows on return;
    // the backend is told, for notifications that wait for an unfocused window.
    // Focus notification is advisory; failure must not interrupt editing or steal focus.
    addEventListener("focus", () => { void this.load(); void S("Focus", true).catch(() => {}); });
    addEventListener("blur", () => void S("Focus", false).catch(() => {}));
    if (document.hasFocus()) void S("Focus", true).catch(() => {});
  }

  async schema() {
    try { this.defs = (await S<Def[]>("Schema")) ?? []; this.schemaError = ""; }
    catch(e) { this.schemaError = errText(e); }
  }
  async reload() { await Promise.all([this.schema(), this.load()]); }

  async load() {
    try {
      const st = await S<State>("All");
      this.values = st.values;
      this.loadError = "";
      this.problems = st.problems ?? [];
      this.path = st.path;
      try { localStorage.setItem(CACHE, JSON.stringify(st.values)); } catch { /* first paint falls back to defaults */ }
      for (const f of this.listeners) f();
    } catch(e) { this.loadError = errText(e); /* Keep cached appearance while reporting the unavailable service. */ }
  }

  get<T>(key: string, fallback: T): T {
    const v = this.values[key];
    return v === undefined || v.value === null || v.value === undefined ? fallback : (v.value as T);
  }

  source(key: string): Source { return this.values[key]?.source ?? "default"; }

  def(key: string): Def | undefined { return this.defs.find((d) => d.key === key); }

  /** Whether a setting's row applies now: its when ("key=a|b") holds. */
  applies(d: Def): boolean {
    if (!d.when) return true;
    const [key, values] = d.when.split("=");
    return values.split("|").includes(String(this.get<unknown>(key, "")));
  }

  /** The last change made in Settings that undo can take back; only saved changes are recorded. */
  lastChange = $state<{ key: string; kind: "set" | "reset"; before: Val | undefined; at: number } | null>(null);

  /** Saves a value; it shows at once and is taken back if the save fails. */
  async set(key: string, value: unknown, opts: { record?: boolean } = {}) {
    const before = this.values[key];
    this.values = { ...this.values, [key]: { value, source: "ui" } };
    for (const f of this.listeners) f();
    try {
      await S("Set", key, value);
      delete this.errors[key];
      if (opts.record) this.lastChange = { key, kind: "set", before, at: Date.now() };
    } catch (e) {
      this.errors[key] = errText(e);
      if (before) this.values = { ...this.values, [key]: before };
      for (const f of this.listeners) f();
    }
  }

  async reset(key: string, opts: { record?: boolean } = {}): Promise<boolean> {
    const before = this.values[key];
    let ok = true;
    try { await S("Reset", key); delete this.errors[key]; } catch (e) { this.errors[key] = errText(e); ok = false; }
    if (ok && opts.record) this.lastChange = { key, kind: "reset", before, at: Date.now() };
    await this.load();
    return ok;
  }

  /** Resets each key; returns the keys whose reset failed (their errors are on their rows). */
  async resetMany(keys: string[]): Promise<string[]> {
    const failed: string[] = [];
    for (const k of keys) if (!(await this.reset(k))) failed.push(k);
    return failed;
  }

  /** Takes back the last recorded change; returns what to tell the user ("" when nothing to undo). */
  async undo(): Promise<string> {
    const c = this.lastChange;
    if (!c) return "";
    this.lastChange = null;
    if (Date.now() - c.at > 6000) return ""; // the toast offering it is gone
    const label = this.def(rowKey(c.key))?.label || c.key;
    if (this.source(c.key) === "toml") return `Cannot undo: ${label} is set in config.toml.`;
    const a = undoAction(c.before);
    if (a.kind === "reset") await this.reset(c.key); else await this.set(c.key, a.value);
    return this.errors[c.key] ? `Could not undo ${label}: ${this.errors[c.key]}` : `Undid ${label}.`;
  }

  toml(): Promise<string> { return S<string>("TOML"); }

  /** Called after every change, for what reads settings in script (xterm). */
  onChange(f: () => void): () => void {
    this.listeners.add(f);
    return () => this.listeners.delete(f);
  }
}

export const settings = new Settings();

/** The installed agents' ids, from the overview's binary probe; null until
 *  the probe has answered. App updates it on each status read. */
let installedAgents = $state<string[] | null>(null);
export function setInstalledAgents(agents: readonly { id: string; found: boolean; probed: boolean }[] | null | undefined): void {
  if (!agents?.length || agents.some((a) => !a.probed)) return;
  const ids = agents.filter((a) => a.found).map((a) => a.id);
  if (installedAgents?.join() !== ids.join()) installedAgents = ids;
}

/** The agent new work starts with: defaults.agent; its empty value means the
 *  first installed agent (Claude Code, Codex, Copilot, Gemini), and Claude
 *  Code while that is unknown. An explicit choice always wins. */
export function defaultAgent(): string {
  return resolveDefaultAgent(settings.get<string>("defaults.agent", ""), installedAgents);
}

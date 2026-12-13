// How Hivemind looks and behaves, as the backend merged it: defaults <
// what the Settings view saved < config.toml (internal/settings). One store
// for the window; a local copy only makes the first paint right before the
// backend has answered.
import { Events } from "@wailsio/runtime";
import { errText, service } from "./api/rpc";
import { sidebarMaterial, sidebarScene } from "./sidebar-theme-kind";
import { rowKey, rowKeys, undoAction } from "./settings-model";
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
export interface Val { value: unknown; source: Source; invalid?: boolean }
interface State { values: Record<string, Val>; problems: string[]; path: string; configError?: string }
interface WriteResult { ok: boolean; before?: Val; after?: Val }

const S = service("SettingsService");
const CACHE = "hivemind.settings";

function cached(): Record<string, Val> {
  try {
    const values = JSON.parse(localStorage.getItem(CACHE) ?? "{}") ?? {};
    // An older build may have cached retired artwork. Use the default
    // until the settings service resolves the saved choice.
    const theme = values["sidebar.theme"]?.value;
    if (theme && theme !== "leaves" && !sidebarMaterial(theme) && !sidebarScene(theme)) delete values["sidebar.theme"];
    return values;
  } catch { return {}; }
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

  /** A run can send code upstream. Never select its provider from the display cache. */
  async bugHuntModel(): Promise<string> {
    const key = "bug_hunt.model";
    while (this.pending.has(key)) {
      await this.pending.get(key);
      if (!this.pending.has(key) && this.errors[key]) throw new Error(this.errors[key]);
    }
    const state = await S<State>("All");
    if (state.configError) throw new Error(state.configError);
    const model = state.values[key];
    if (model?.invalid) throw new Error("Choose a valid Bug hunt model in Settings.");
    const value = model?.value;
    if (typeof value !== "string") throw new Error("Model preference is missing.");
    const problem = state.problems?.find(p => p.startsWith("bug_hunt.model:"));
    if (problem) throw new Error(problem);
    return value;
  }

  // Focus and settings:changed can overlap. An older reply must never replace
  // a newer snapshot in the UI or in the cache used for the next first paint.
  private requested = 0;
  private applied = 0;
  async load() {
    const request = ++this.requested;
    try {
      const st = await S<State>("All");
      if (request < this.applied) return;
      this.applied = request;
      const visible = { ...st.values };
      for (const key of this.pending.keys()) {
        if (this.values[key]) visible[key] = this.values[key];
      }
      this.values = visible;
      this.loadError = "";
      this.problems = st.problems ?? [];
      this.path = st.path;
      try { localStorage.setItem(CACHE, JSON.stringify(st.values)); } catch { /* first paint falls back to defaults */ }
      for (const f of this.listeners) f();
    } catch(e) {
      if (request < this.applied) return;
      this.applied = request;
      this.loadError = errText(e);
    }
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
  lastChange = $state<{ key: string; kind: "set" | "reset"; before: Val | undefined; extra?: [string, Val][]; at: number } | null>(null);

  // Serialize changes to each key. The next save and Undo need the last
  // confirmed value, which may differ from the choice already on screen.
  private pending = new Map<string, Promise<WriteResult>>();
  private write(key: string, next: Val | undefined, record = false): Promise<WriteResult> {
    const initial = this.values[key];
    const previous = this.pending.get(key);
    const task: Promise<WriteResult> = Promise.resolve(previous).then(async last => {
      const before = last ? last.after : initial;
      let ok = false;
      try {
        if (next) await S("Set", key, next.value);
        else await S("Reset", key);
        ok = true;
        delete this.errors[key];
        if (record) this.lastChange = { key, kind: next ? "set" : "reset", before, at: Date.now() };
      } catch (e) { this.errors[key] = errText(e); }
      const after = ok ? next : before;
      if (this.pending.get(key) === task) {
        this.pending.delete(key);
        // Invalidate reads started before the write finished, including
        // the event sent by the service just before it returns.
        this.applied = ++this.requested;
        if (!ok) {
          if (before) this.values = { ...this.values, [key]: before };
          else delete this.values[key];
          for (const f of this.listeners) f();
        }
        await this.load();
      }
      return { ok, before, after };
    });
    this.pending.set(key, task);
    if (next) {
      this.values = { ...this.values, [key]: next };
      for (const f of this.listeners) f();
    }
    return task;
  }

  async set(key: string, value: unknown, opts: { record?: boolean } = {}) {
    await this.write(key, { value, source: "ui" }, opts.record);
  }

  async reset(key: string, opts: { record?: boolean } = {}): Promise<boolean> {
    return (await this.write(key, undefined, opts.record)).ok;
  }

  /** Views combines two independently pinned values. Undo only successful resets. */
  async resetRow(def: Def) {
    const saved: [string, Val][] = [];
    for (const key of rowKeys(def)) {
      if (this.source(key) !== "ui") continue;
      const { ok, before } = await this.write(key, undefined);
      if (ok && before?.source === "ui") saved.push([key, before]);
    }
    if (saved.length) {
      const [[key, before], ...extra] = saved;
      this.lastChange = { key, before, extra, kind: "reset", at: Date.now() };
    }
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
    const restore: [string, Val | undefined][] = [[c.key, c.before], ...(c.extra ?? [])];
    if (restore.some(([key]) => this.source(key) === "toml")) return `Cannot undo: ${label} is set in config.toml.`;
    for (const [key, before] of restore) {
      const a = undoAction(before);
      if (a.kind === "reset") await this.reset(key); else await this.set(key, a.value);
      if (this.errors[key]) return `Could not undo ${label}: ${this.errors[key]}`;
    }
    return `Undid ${label}.`;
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

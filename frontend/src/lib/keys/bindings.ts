// The one table of keyboard shortcuts. The dispatcher binds from it, the
// palette shows it beside each command, and ? lists it, so none of them can
// drift from the others. ~/.config/hivemind/config.toml can override any
// entry under [keys]: "go.sessions" = "g p", a list, or "" to unbind.

export interface Binding {
  command: string;
  keys: string[]; // sequences: "g o" is g then o; "ctrl+k" a chord
  group: string;
  // "global": anywhere outside a text field and a terminal; "list": when a
  // list has focus; "view": while the view that registers the command is
  // shown, so two views may use the same key. Ctrl chords also work from
  // inside a text field.
  scope: "global" | "list" | "view" | "preview";
  title?: string;
}

// Dialog shortcuts share settings with global actions, but are dispatched
// only by the active viewer. The same key can have different uses by mode.
const previewKeys: [string, string, string[]][] = [
  ["help", "Show shortcuts", ["?"]],
  ["find", "Search", ["/"]],
  ["panel", "Thumbnails or document contents", ["t"]],
  ["first", "First item or document start", ["home", "g g"]],
  ["last", "Last item or document end", ["end", "G"]],
  ["copy", "Copy source path", ["y"]],
  ["folder", "Open source folder", ["o"]],
  ["info", "File information", ["i"]],
  ["focus", "Focus mode", ["m"]],
  ["width", "Fit image to width", ["w"]],
  ["zoomToggle", "Switch between fit and actual size", ["z"]],
  ["compare", "Compare images", ["c"]],
  ["paneA", "Focus image A", ["a"]],
  ["paneB", "Focus image B", ["b"]],
  ["sync", "Link or unlink pan and zoom", ["s"]],
  ["wipe", "Toggle before and after slider", ["v"]],
  ["textLarger", "Increase text size", ["+", "="]],
  ["textSmaller", "Reduce text size", ["-"]],
  ["textReset", "Reset text size", ["0"]],
  ["nextMatch", "Next match", ["n"]],
  ["prevMatch", "Previous match", ["N"]],
  ["halfDown", "Half page down", ["ctrl+d"]],
  ["halfUp", "Half page up", ["ctrl+u"]],
  ["lines", "Line numbers", ["#"]],
];
const BASE_BINDINGS: Binding[] = [
  ...previewKeys.map(([name, title, keys]): Binding => ({
    command: "preview." + name, title, keys, scope: "preview", group: "Inside Previews",
  })),
  { command: "voice.open", keys: ["leader v"], group: "Workspace", scope: "global" },
  { command: "project.choose", keys: ["leader d"], group: "Workspace", scope: "global" },
  { command: "team.start", keys: ["leader r"], group: "Workspace", scope: "global" },
  { command: "sessions.open", keys: ["leader s"], group: "Workspace", scope: "global" },
  { command: "prompts.saved", keys: ["leader p"], group: "Workspace", scope: "global" },
  { command: "terminal.switch", keys: ["leader t"], group: "Workspace", scope: "global" },
  { command: "agents.working", keys: ["leader w"], group: "Workspace", scope: "global" },
  { command: "urls.open", keys: ["leader u"], group: "Workspace", scope: "global" },
  { command: "needs.next", keys: ["leader j"], group: "Workspace", scope: "global" },
  { command: "palette.open", keys: ["ctrl+k", ":", "leader space"], group: "Anywhere", scope: "global" },
  { command: "prompts.open", keys: ["ctrl+p", "ctrl+f", "leader P"], group: "Anywhere", scope: "global" },
  { command: "help.show", keys: ["?", "leader ?"], group: "Anywhere", scope: "global" },
  { command: "view.filter", keys: ["/", "leader /"], group: "Anywhere", scope: "global" },
  { command: "view.input", keys: ["g i"], group: "Anywhere", scope: "global" },
  { command: "issues.menu", keys: ["leader i"], group: "Workspace", scope: "global" },
  { command: "preview.show", keys: ["g p", "g v"], group: "Anywhere", scope: "global" },
  { command: "view.retry", keys: ["alt+r"], group: "App", scope: "view" },
  { command: "settings.undo", keys: ["u"], group: "Settings", scope: "view" },
  { command: "go.overview", keys: ["g o"], group: "Go to", scope: "global" },
  { command: "go.sessions", keys: ["g s"], group: "Go to", scope: "global" },
  { command: "go.commands", keys: ["g x"], group: "Go to", scope: "global" },
  { command: "go.terminals", keys: ["g t"], group: "Go to", scope: "global" },
  { command: "go.tasks", keys: ["g w"], group: "Go to", scope: "global" },
  { command: "go.board", keys: ["g b"], group: "Go to", scope: "global" },
  { command: "go.analytics", keys: ["g a"], group: "Go to", scope: "global" },
  { command: "go.brain", keys: ["g m"], group: "Go to", scope: "global" },
  { command: "session.files", keys: ["g f"], group: "Go to", scope: "global" },
  { command: "go.config", keys: ["g c"], group: "Go to", scope: "global" },
  { command: "go.hive", keys: ["g h"], group: "Go to", scope: "global" },
  { command: "inbox.show", keys: ["g u"], group: "Go to", scope: "global" },
  { command: "needs.open", keys: ["g y"], group: "Go to", scope: "global" },
  { command: "settings.open", keys: ["ctrl+,", "g ,"], group: "Go to", scope: "global" },
  { command: "sidebar.toggle", keys: ["ctrl+shift+b"], group: "Anywhere", scope: "global" },
  { command: "keys.hints", keys: ["ctrl+space", "space", "alt+g"], group: "Anywhere", scope: "global" },
  { command: "ui.zoom.in", keys: ["ctrl+plus", "ctrl+shift+plus", "ctrl+="], group: "Anywhere", scope: "global" },
  { command: "ui.zoom.out", keys: ["ctrl+-"], group: "Anywhere", scope: "global" },
  { command: "ui.zoom.reset", keys: ["ctrl+0"], group: "Anywhere", scope: "global" },
  { command: "list.down", keys: ["j", "arrowdown"], group: "In a list", scope: "list" },
  { command: "list.up", keys: ["k", "arrowup"], group: "In a list", scope: "list" },
  { command: "list.first", keys: ["g g", "home"], group: "In a list", scope: "list" },
  { command: "list.last", keys: ["G", "end"], group: "In a list", scope: "list" },
  { command: "list.open", keys: ["enter", "l"], group: "In a list", scope: "list" },
  // Terminals, from anywhere; from inside a terminal Ctrl Space, then the key.
  { command: "terminal.next", keys: ["g ]"], group: "Terminals", scope: "global" },
  { command: "terminal.prev", keys: ["g ["], group: "Terminals", scope: "global" },
  { command: "terminal.close", keys: ["g q"], group: "Terminals", scope: "global" },
  { command: "terminal.new", keys: ["g n"], group: "Terminals", scope: "global" },
  { command: "terminal.continue", keys: ["g e"], group: "Terminals", scope: "global" },
  { command: "bug.hunt", keys: ["leader b"], group: "Workspace", scope: "global" },
  { command: "agent.menu", keys: ["leader a"], group: "Workspace", scope: "global" },
  { command: "terminal.fullscreen", keys: ["leader ctrl+f"], group: "Terminals", scope: "global" },
  // While their view is shown.
  { command: "session.resume", keys: ["r"], group: "A session", scope: "view" },
  { command: "session.jump", keys: ["p"], group: "A session", scope: "view" },
  { command: "session.copy", keys: ["y"], group: "A session", scope: "view" },
  { command: "session.continue", keys: ["c"], group: "A session", scope: "view" },
  { command: "tabs.next", keys: ["]"], group: "Tabs in a view", scope: "view" },
  { command: "tabs.prev", keys: ["["], group: "Tabs in a view", scope: "view" },
  { command: "issues.new", keys: ["n"], group: "Issues", scope: "view" },
  { command: "issues.refresh", keys: ["r"], group: "Issues", scope: "view" },
  { command: "board.toggle", keys: ["s"], group: "Work", scope: "view" },
  { command: "work.copy", keys: ["y"], group: "Work", scope: "view" },
  { command: "work.pane", keys: ["o"], group: "Work", scope: "view" },
  { command: "commands.copy", keys: ["y"], group: "Commands", scope: "view" },
  { command: "commands.session", keys: ["o"], group: "Commands", scope: "view" },
  { command: "commands.dir", keys: ["d"], group: "Commands", scope: "view" },
  { command: "commands.only-session", keys: ["s"], group: "Commands", scope: "view" },
  { command: "navigation.menu", keys: ["leader m"], group: "Go to", scope: "global" },
];

// Preserve navigation aliases, but S/T open pickers, A opens Agent, B starts Bug hunt, and V is voice.
// The main menu teaches just the daily actions; aliases live in advanced help.
const pickerNavigation = new Set(["go.sessions", "go.terminals", "go.analytics", "go.tasks", "go.board", "inbox.show", "preview.show", "view.input", "go.brain"]);
export const DEFAULT_BINDINGS: Binding[] = BASE_BINDINGS.map((b) => ({
  ...b,
  keys: [...b.keys, ...(b.scope === "global" && !pickerNavigation.has(b.command) ? b.keys.filter((k) => k.startsWith("g ")).map((k) => `leader ${k.slice(2)}`) : [])],
}));

export const LEADER_ACTIONS: Record<string, string> = {
  "voice.open": "Voice typing", "sessions.open": "Sessions", "terminal.switch": "Terminals", "terminal.new": "New terminal",
  "agent.menu": "Agent", "bug.hunt": "Bug hunt", "prompts.saved": "Prompts", "agents.working": "Working agents", "needs.next": "Next one needing you",
  "palette.open": "Commands",
  "team.start": "Team roles",
  "project.choose": "Project",
  "issues.menu": "Issues",
  "urls.open": "URLs",
  "navigation.menu": "Navigate",
};

/** Only primary actions, using the same winners and overrides as dispatch. */
export function leaderCompletions(bindings: Binding[]) {
  const all = completions(bindings.filter((b) => b.scope === "global"), "leader");
  return Object.keys(LEADER_ACTIONS).flatMap((command) => {
    const options = all.filter((c) => c.command === command);
    // The agent menu keeps E as a compatibility alias, with A advertised.
    const choice = options.find((c) => c.key === "a") ?? options[0];
    return choice ? [choice] : [];
  });
}

/** A key event as a chord name: "ctrl+shift+f", "g", "G", "?", "enter". */
export function chord(e: KeyboardEvent): string {
  const k = e.key === " " ? "space" : e.key.length === 1 ? e.key : e.key.toLowerCase();
  // A printed character already carries its shift ("G", "?"); a named key
  // or a ctrl chord says it.
  const mods = [e.ctrlKey && "ctrl", e.altKey && "alt", e.metaKey && "meta", e.shiftKey && (k.length > 1 || e.ctrlKey || e.altKey) && "shift"].filter(Boolean);
  // "+" with a modifier is "plus": a chord is written with + between its parts.
  const key = e.ctrlKey || e.altKey ? (k === "+" ? "plus" : k.toLowerCase()) : k;
  return [...mods, key].join("+");
}

const NAMED = new Set(["space", "plus", "enter", "escape", "tab", "backspace", "delete", "insert", "home", "end", "pageup", "pagedown",
  "arrowup", "arrowdown", "arrowleft", "arrowright", ...Array.from({ length: 12 }, (_, i) => `f${i + 1}`)]);
const ALIAS: Record<string, string> = { control: "ctrl", option: "alt", cmd: "meta", super: "meta", esc: "escape", return: "enter",
  down: "arrowdown", up: "arrowup", left: "arrowleft", right: "arrowright" };

/** One chord as chord() would name it ("Ctrl+K" → "ctrl+k", "shift+g" → "G"),
 *  or null when no key press can produce it. */
export function normalize(ch: string): string | null {
  const mods = new Set<string>();
  let key = "";
  for (const raw of ch.split("+")) {
    const p = raw.trim();
    const l = ALIAS[p.toLowerCase()] ?? p.toLowerCase();
    if (["ctrl", "alt", "meta", "shift"].includes(l)) mods.add(l);
    else if (key || !p) return null;
    else key = p;
  }
  if (!key) return null;
  if (key.length === 1) {
    if (mods.has("ctrl") || mods.has("alt") || mods.has("meta")) key = key.toLowerCase();
    else if (mods.has("shift")) { key = key.toUpperCase(); mods.delete("shift"); } // a printed character carries its shift
  } else {
    key = ALIAS[key.toLowerCase()] ?? key.toLowerCase();
    if (!NAMED.has(key)) return null;
  }
  return [...["ctrl", "alt", "meta", "shift"].filter((m) => mods.has(m)), key].join("+");
}

function normalizeSeq(seq: string): string | null {
  if (seq.trim() === "+") return "+";
  const parts = seq.replace(/\s*\+\s*/g, "+").trim().split(/\s+/).filter(Boolean);
  const chords = parts.map((c, i) => i === 0 && c.toLowerCase() === "leader" && parts.length > 1 ? "leader" : normalize(c));
  return chords.length && chords.every((c) => c !== null) ? chords.join(" ") : null;
}

/** The overrides with the Settings view's leader key (keyboard.leader) in
 *  place of Ctrl Space. A "keys.hints" under [keys] in config.toml wins. */
export function withLeader(overrides: Record<string, string[]>, leader: string): Record<string, string[]> {
  if ("keys.hints" in overrides || !leader || leader === "ctrl+space") return overrides;
  const def = DEFAULT_BINDINGS.find((b) => b.command === "keys.hints")?.keys ?? [];
  return { ...overrides, "keys.hints": def.map((k) => (k === "ctrl+space" ? leader : k)) };
}

/** The table with the user's overrides applied, and what was wrong with
 *  them. registered are the commands that exist without a default key (the
 *  palette's): [keys] may give them one. */
export function effective(overrides: Record<string, string[]>, registered: string[] = []): { bindings: Binding[]; problems: string[] } {
  const problems: string[] = [];
  const known = new Set(DEFAULT_BINDINGS.map((b) => b.command));
  const extra = registered.filter((id) => !known.has(id) && id in overrides);
  for (const id of Object.keys(overrides)) if (!known.has(id) && !registered.includes(id)) problems.push(`[keys] "${id}" is not a command; see the list under ?`);
  const table = [...DEFAULT_BINDINGS, ...extra.map((command) => ({ command, keys: [] as string[], group: "Your keys", scope: "global" as const }))];
  const bindings = table.map((b) => {
    if (!(b.command in overrides)) return b;
    const keys: string[] = [];
    for (const raw of overrides[b.command]) {
      const n = normalizeSeq(raw);
      if (n && b.scope === "preview" && /(?:^| )(?:leader|escape|tab|shift\+tab|enter|space|(?:ctrl|meta)\+(?:shift\+)?f|[qQpPfF]|arrow(?:down|up|left|right)|shift\+arrow(?:down|up|left|right)|pageup|pagedown)(?: |$)/.test(n)) {
        problems.push(`[keys] "${b.command}" cannot use reserved dialog key "${raw}"`);
      } else if (n) keys.push(n);
      else problems.push(`[keys] "${b.command}" = "${raw}": not a key this app can see (write e.g. "ctrl+k", "g o", "G", "enter")`);
    }
    return { ...b, keys };
  });
  // Keep explicit existing assignments ahead of newly introduced defaults:
  // Leader M was Memory's automatic alias, and G P may already be customized.
  // Explicit overrides of these commands follow normal conflict reporting.
  for (const command of ["navigation.menu", "preview.show"]) {
    if (!(command in overrides)) {
      const at = bindings.findIndex(b => b.command === command);
      if (at >= 0) bindings.push(...bindings.splice(at, 1));
    }
  }
  // The dispatcher takes the first binding in table order whose sequence
  // matches, across scopes, and runs a sequence as soon as it is complete:
  // a clash, or a sequence that is the start of a longer one, is said.
  const all = bindings.flatMap((b) => b.keys.map((k) => ({ k, command: b.command, scope: b.scope })));
  const said = new Set<string>();
  for (const [i, a] of all.entries()) for (const b of all.slice(i + 1)) {
    if ((a.scope === "preview") !== (b.scope === "preview")) continue;
    if (a.command === b.command || (a.scope === "view" && b.scope === "view")) continue;
    const msg = a.k === b.k ? `"${a.k}" is bound to both ${a.command} and ${b.command}; ${a.command} wins`
      : b.k.startsWith(a.k + " ") ? `"${a.k}" (${a.command}) runs before "${b.k}" (${b.command}) can be typed`
      : a.k.startsWith(b.k + " ") ? `"${b.k}" (${b.command}) runs before "${a.k}" (${a.command}) can be typed` : "";
    if (msg && !said.has(msg)) { said.add(msg); problems.push(msg); }
  }
  return { bindings, problems };
}

/** The keys that can follow a prefix ("g"), each with the command it runs:
 *  the first binding in table order wins, as when the sequence is typed. */
export function completions(bindings: Binding[], prefix: string): { key: string; command: string }[] {
  const out: { key: string; command: string }[] = [];
  for (const b of bindings.filter(b => b.scope !== "preview")) for (const k of b.keys) {
    const rest = k.startsWith(prefix + " ") ? k.slice(prefix.length + 1) : "";
    if (rest && !rest.includes(" ") && !out.some((c) => c.key === rest)) out.push({ key: rest, command: b.command });
  }
  return out;
}

/** How a sequence is shown: "g o" → "g o", "ctrl+k" → "Ctrl K". */
export function label(seq: string): string {
  // A letter in a chord is the key's own (Ctrl P); one in a sequence is typed (g o).
  if (seq === "+") return "+";
  return seq.split(" ").map((c) => c.split("+").map((p, _, all) => (p.length === 1 ? (all.length > 1 ? p.toUpperCase() : p) : p[0].toUpperCase() + p.slice(1)).replace("Arrowdown", "↓").replace("Arrowup", "↑")).join(" ")).join(" then ");
}

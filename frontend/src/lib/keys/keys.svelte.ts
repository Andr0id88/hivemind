// The one keydown listener. It never acts inside a terminal (the program
// and tmux own normal input there). The leader deliberately hands the next
// key to the app, including from a terminal or text field.
import { errText } from "../api/rpc";
import { userConfig } from "../userconfig.svelte";
import { nav, note } from "../nav.svelte";
import { previews } from "../previews.svelte";
import { DEFAULT_BINDINGS, chord, effective, withLeader, type Binding } from "./bindings";
import { settings } from "../settings.svelte";
import { commands, type Command } from "./commands.svelte";
import { listOf } from "./listof";
import { changeSelect } from "./menu";

// A pause this long after a prefix opens the hints: what can follow. Typed
// quickly, "g o" never shows them.
const HINT_MS = 400;

/** Shortcuts and the palette report failures in the status bar. Dialogs
 * with their own error UI can still await command.run directly. */
export async function runCommand(command: Command | undefined, list: HTMLElement | null = null) {
  try {
    await command?.run({ list });
  } catch (e) {
    note(`Could not run command: ${errText(e)}`, 4000);
  }
}

class Keys {
  bindings = $state<Binding[]>(DEFAULT_BINDINGS);
  problems = $state<string[]>([]);
  loadError = $state("");
  configPath = $state("");
  /** The first key of a sequence while it waits for the next ("g"). */
  pending = $state("");
  /** The hints for pending are shown: they stay until a key or Esc, and
   *  take that key even in a terminal or a text field. */
  hints = $state(false);
  /** True while an overlay with its own keys is open. */
  modal = $state(false);
  private timer: ReturnType<typeof setTimeout> | undefined;

  async load() {
    try {
      const c = await userConfig();
      // Commands registered by now (the global ones) may be given a key too.
      await settings.ready;
      const e = effective(withLeader(c.keys ?? {}, settings.get("keyboard.leader", "ctrl+space")), commands.all.map((x) => x.id));
      this.bindings = e.bindings;
      this.problems = [...(c.error ? [`${c.path}: ${c.error}`] : []), ...e.problems];
      this.configPath = c.path;
      this.loadError = "";
    } catch(e) { this.loadError = errText(e); /* Keep default shortcuts usable while reporting the failed custom-configuration read. */ }
  }

  keysFor(command: string): string[] {
    return this.bindings.find((b) => b.command === command)?.keys ?? [];
  }

  reset() {
    this.pending = "";
    this.hints = false;
    clearTimeout(this.timer);
  }

  /** The leader menu at once; typed g sequences still use their own prefix. */
  openHints(prefix = "leader") {
    clearTimeout(this.timer);
    this.pending = prefix;
    this.hints = true;
  }

  handle = (e: KeyboardEvent) => {
    if (e.defaultPrevented || ["Shift", "Control", "Alt", "Meta"].includes(e.key)) return;
    const target = e.target as HTMLElement | null;
    const c = chord(e);
    if (this.hints && !this.modal) {
      // The hints take the next key wherever focus is: a terminal or a text
      // field does not get it (the terminal's own key filter lets it pass).
      e.preventDefault();
      e.stopPropagation();
      // Holding the leader must not select a command or leak repeats into
      // a terminal. Space after releasing the leader opens the palette.
      if (e.repeat) return;
      if (c === "escape" || (c !== "space" && this.keysFor("keys.hints").includes(c))) { this.reset(); return; }
      const seq = `${this.pending} ${c}`;
      const b = this.bindings.find((x) => x.scope === "global" && x.keys.includes(seq));
      const command = b && commands.get(b.command);
      if (command) { this.reset(); void runCommand(command); }
      return;
    }
    // Dropdown navigation takes priority over Ctrl K's palette command,
    // including in dialogs and settings with onchange persistence.
    if (changeSelect(e)) { this.reset(); return; }
    if (!this.modal && this.keysFor("keys.hints").includes(c)) {
      // Space is a leader on a list row or view background. Native controls
      // keep Space for typing, activation, toggling and terminal input.
      const control = target?.closest?.(".xterm, input, textarea, select, [contenteditable], button, a, summary, [role=button], [role=checkbox], [role=radio], [role=switch], [role=slider]");
      if (c !== "space" || !control || listOf(target)) {
        e.preventDefault();
        e.stopPropagation();
        if (!e.repeat) this.openHints();
        return;
      }
    }
    // Inside the preview its own Escape handling takes precedence. If focus
    // escaped to the background, complete the review through the same close path.
    if (nav.preview && c === "escape") {
      e.preventDefault();
      previews.close();
      return;
    }
    if (target?.closest?.(".xterm")) {
      if (c === "ctrl+shift+f") { e.preventDefault(); void runCommand(commands.get("palette.open")); }
      else if (this.keysFor("sidebar.toggle").includes(c)) { e.preventDefault(); void runCommand(commands.get("sidebar.toggle")); }
      return;
    }
    if (this.modal) {
      // The overlay handles its own keys; Esc closes it wherever focus went.
      if (c === "escape") { e.preventDefault(); nav.palette = false; nav.help = false; nav.urls = false; nav.newTerminal = false; nav.continueTerminal = false; nav.picker = null; nav.projectPicker = false; nav.issuesMenu = false; nav.navigationMenu = false; }
      return;
    }
    const typing = !!target?.closest?.("input, textarea, select, [contenteditable]");
    if (typing && !/^(ctrl|alt|meta)\+/.test(c)) {
      if (c === "escape") target!.blur();
      return;
    }
    if (c === "escape") { this.reset(); (document.activeElement as HTMLElement | null)?.blur?.(); return; }

    // List keys act when focus is on a list's item -- not on another button
    // inside the list (a run's Cancel), where Enter must press that button.
    // With nothing focused, the letter keys may enter the view's main list;
    // Enter never does, and arrows, Home and End keep scrolling the page.
    const list = listOf(target);
    const idle = !target || target === document.body || target.tagName === "MAIN";
    const entering = (b: Binding) => idle && b.command !== "list.open" && !!mainList();
    const usable = this.bindings
      .filter((b) => b.command !== "keys.hints") // handled above, with Space's context checked
      .filter((b) => b.scope === "global" || (b.scope === "view" && !!commands.get(b.command)) || (b.scope === "list" && (list || entering(b))))
      .map((b) => (b.scope === "list" && !list ? { ...b, keys: b.keys.filter((k) => !["arrowdown", "arrowup", "home", "end"].includes(k)) } : b));
    const seq = this.pending ? `${this.pending} ${c}` : c;
    const exact = usable.find((b) => b.keys.includes(seq));
    const longer = usable.some((b) => b.keys.some((k) => k.startsWith(seq + " ")));
    if (longer && !exact) {
      e.preventDefault();
      this.pending = seq;
      clearTimeout(this.timer);
      // A pause opens the hints, which then wait for the next key or Esc.
      this.timer = setTimeout(() => { this.hints = true; }, HINT_MS);
      return;
    }
    const wasPending = this.pending;
    this.reset();
    if (exact) {
      const cmd = commands.get(exact.command);
      if (!cmd) return;
      e.preventDefault();
      void runCommand(cmd, exact.scope === "list" ? list ?? mainList() : list);
    } else if (wasPending) {
      // "g x" with no such binding: try x on its own.
      this.handle(e);
    }
  };
}

/** The list j and k move in when no list has focus: the view's main one. */
export function mainList(): HTMLElement | null {
  return document.querySelector("main [data-list]");
}

export const keys = new Keys();

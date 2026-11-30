// Open terminals and their xterm instances. xterm lives here, not in the
// view: the view is destroyed whenever another view is shown, and a shell
// cannot survive that, so the view borrows the terminal and gives it back.
import { terminalURLText } from "./urls";
import { openWebURL } from "./api/browser";
import { note } from "./nav.svelte";
import { orderRecoveredTabs } from "./recovery-order";
import { cycle } from "./cycle";
import { AGENTS } from "./agents";
import { osc52Clipboard, osc52Text } from "./osc52";
import { Events } from "@wailsio/runtime";
import { errText, service } from "./api/rpc";
import { Terminal as XTerm } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import { WebLinksAddon } from "@xterm/addon-web-links";
import { WebglAddon } from "@xterm/addon-webgl";
import { setNeutralBlend, patchDomNeutralBackgrounds } from "./neutralbg";
import { patchRenderer, setLineAlpha, setLineFit } from "./linebg";
import { settings as conf } from "./settings.svelte";
import { TERMINAL_DEFAULTS, type TerminalSettings } from "./userconfig.svelte";
import { chord } from "./keys/bindings";
import { termSize } from "./termzoom";
import { keys } from "./keys/keys.svelte";
import { Feed, type Entry } from "./termfeed";

const T = service("TerminalService");
const P = service("PasteService");

/** An image pasted into a terminal, shown as a chip until the prompt is sent. */
export interface PastedImage { path: string; url: string }

const IMAGE = /^image\/(png|jpeg|gif|webp)$/;

function toBase64(buf: ArrayBuffer): string {
  let bin = "";
  const b = new Uint8Array(buf);
  for (let i = 0; i < b.length; i += 0x8000) bin += String.fromCharCode(...b.subarray(i, i + 0x8000));
  return btoa(bin);
}

function mimeOf(path: string): string {
  const ext = path.split(".").pop()?.toLowerCase();
  return ext === "jpg" ? "image/jpeg" : `image/${ext}`;
}

export interface OpenRequest { kind: string; dir: string; name?: string; resume?: string; prompt?: string; model?: string; codexReview?: boolean; codexReasoning?:string;codexPermission?: string; permissionRevision?:string; permissionReviewDir?:string }

export type Where = "window" | "right" | "down" | "tab";
export interface PaneInfo { id: string; window: number; index: number; windowName: string; active: boolean; windowActive: boolean; dir: string; command: string; agent: string; session: string }

export interface Tab { id: string; title: string; dir: string; kind: string; status: "running" | "ended" | "error"; error: string }

function encode(text: string): string {
  let bin = "";
  for (const b of new TextEncoder().encode(text)) bin += String.fromCharCode(b);
  return btoa(bin);
}

function decode(data: string): Uint8Array {
  const bin = atob(data);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

// The theme's terminal tokens, as xterm wants them.
function palette() {
  const st = getComputedStyle(document.documentElement);
  const v = (n: string) => st.getPropertyValue(`--${n}`).trim();
  const ansi = ["black", "red", "green", "yellow", "blue", "magenta", "cyan", "white"];
  const colours: Record<string, string> = {};
  ansi.forEach((name, i) => {
    colours[name] = v(`ansi-${i}`);
    colours["bright" + name[0].toUpperCase() + name.slice(1)] = v(`ansi-${i + 8}`);
  });
  return {
    // See-through over any backdrop; with none, the surface under it is term-bg too.
    background: conf.get<string>("terminal.background", "live") !== "none" ? v("term-clear") : v("term-bg"),
    foreground: v("term-fg"), cursor: v("term-cursor"), cursorAccent: v("term-bg"),
    selectionBackground: v("term-selection"), ...colours,
  };
}

// Ctrl+click opens a link, as in Ghostty: a plain click is for selecting,
// and must never send the user to a browser. Explicit activation uses Firefox.
export function openLink(e: MouseEvent, uri: string) {
  if (!(e.ctrlKey || e.metaKey) || !/^https?:\/\//i.test(uri)) return;
  void openWebURL(uri).catch(e => note(errText(e), 5000));
}

function copy(text: string) {
  if (text) void navigator.clipboard.writeText(text).catch(() => {});
}

import { recentFirst } from "./recency";

class Terminals {
  tabs = $state<Tab[]>([]);
  private activeID = $state("");
  // Pane IDs belong to this running workspace; do not persist them across restarts.
  recentTargets = $state<string[]>([]);
  get active() { return this.activeID; }
  set active(id: string) {
    this.activeID = id;
    if (id) this.rememberTarget(`tab/${id}`);
  }
  private rememberTarget(key: string) { this.recentTargets = recentFirst(this.recentTargets, key); }
  private terms = new Map<string, { term: XTerm; fit: FitAddon; gl: boolean }>();
  /** The terminal settings, read when a terminal is made and on each change. */
  private get settings(): TerminalSettings {
    const d = TERMINAL_DEFAULTS;
    return {
      fontFamily: conf.get("terminal.font_family", d.fontFamily) || d.fontFamily, fontSize: conf.get("terminal.font_size", d.fontSize),
      scrollback: conf.get("terminal.scrollback", d.scrollback), copyOnSelect: conf.get("terminal.copy_on_select", d.copyOnSelect),
    };
  }
  // The line alpha and fit last handed to the renderer.
  private lines = "";
  // Which renderer each terminal drew with, as state so the view sees the
  // switch to WebGL that happens after the first paint.
  private renderers = $state<Record<string, "webgl" | "dom">>({});
  /** Each terminal's Ctrl + / Ctrl − zoom, in px from the font size setting. Not saved. */
  zoom = $state<Record<string, number>>({});
  /** The size a terminal was just zoomed to, shown for a moment. */
  zoomed = $state<{ id: string; size: number } | null>(null);
  private zoomTimer: ReturnType<typeof setTimeout> | undefined;
  /** Images pasted into each terminal since its last Enter. */
  pasted = $state<Record<string, PastedImage[]>>({});
  /** Why the last image paste failed, for the view. */
  pasteError = $state("");
  outputErrors = $state<Record<string,string>>({});
  async retryOutput(id: string) { this.feed.want(id); await this.feed.idle(id); }
  // Output is fetched, not pushed: the event only names the terminal. A
  // notice can arrive before Open has returned -- a program that fails at
  // once sends everything in that gap -- so a terminal is fetched from the
  // start once its tab exists (feed.ready).
  private feed = new Feed(async (id, after) => {
    try { const result = await T<import("./termfeed").Batch>("Output", id, after); delete this.outputErrors[id]; return result; }
    catch(e) { this.outputErrors[id] = errText(e); throw e; }
  }, (id, e) => this.take(id, e),
    (id) => this.terms.get(id)?.term.write("\r\n\x1b[2m[earlier output dropped]\x1b[0m\r\n"));

  constructor() {
    // A changed font or scrollback reaches open terminals, not only new ones.
    conf.onChange(() => this.restyle());
    Events.On("terminal:ready", (ev: { data: { sessionId: string } }) => this.feed.want(ev.data.sessionId));
  }

  private take(id: string, c: Entry) {
    const t = this.terms.get(id);
    if (!t) return;
    if (c.data) t.term.write(decode(c.data));
    if (!c.done) return;
    const tab = this.tabs.find((x) => x.id === id);
    if (tab) {
      tab.status = c.error ? "error" : "ended";
      tab.error = c.error;
    }
    t.term.write(c.error ? `\r\n\x1b[31m${c.error}\x1b[0m\r\n` : "\r\n\x1b[2m[session ended]\x1b[0m\r\n");
  }

  /** The tab attached to the tmux workspace, opening it (in dir) if needed. */
  async workspace(dir = ""): Promise<Tab> {
    const s: { id: string; title: string; dir: string } = await T("OpenWorkspace", dir);
    let tab = this.tabs.find((t) => t.id === s.id);
    if (!tab) {
      tab = { id: s.id, title: "Workspace", dir: s.dir, kind: "workspace", status: "running", error: "" };
      this.make(s.id);
      this.tabs.unshift(tab);
      this.feed.ready(s.id);
    }
    this.active = s.id;
    return tab;
  }

  /** Opens an agent or shell in the workspace, or in a tab of its own. */
  async place(req: OpenRequest, where: Where): Promise<void> {
    if (where === "tab") {
      await this.open(req);
      return;
    }
    await this.workspace(req.dir);
    // The session exists a moment after the attach starts.
    for (let i = 0; ; i++) {
      try {
        await T("Place", { resume: "", prompt: "", ...req }, where);
        return;
      } catch (e) {
        if (i >= 20 || !errText(e).includes("not open")) throw e;
        await new Promise((r) => setTimeout(r, 100));
      }
    }
  }

  async panes(): Promise<PaneInfo[] | null> {
    const panes = await T<PaneInfo[] | null>("WorkspacePanes");
    const current = this.isWorkspace(this.active) && panes?.find(p => p.active && p.windowActive);
    if (current) this.rememberTarget(`pane/${current.id}`);
    return panes;
  }

  /** The active pane's repository and agent, for launch and handoff menus. */
  /** The active terminal: a workspace pane (pane is its id) or a tab (tab). */
  async context(): Promise<{ dir: string; agent: string; session: string; pane: string; tab: string } | null> {
    const tab = this.tabs.find((t) => t.id === this.active);
    if (!tab) return null;
    if (this.isWorkspace(tab.id)) {
      const pane = (await this.panes())?.find((p) => p.active && p.windowActive);
      if (pane) return { dir: pane.dir, agent: pane.agent, session: pane.session, pane: pane.id, tab: "" };
    }
    return { dir: tab.dir, agent: AGENTS.some((a) => a.id === tab.kind) ? tab.kind : "", session: "", pane: "", tab: tab.id };
  }

  async selectPane(id: string): Promise<void> {
    await T("SelectPane", id);
    this.rememberTarget(`pane/${id}`);
  }

  async renameWindow(id: string, name: string): Promise<void> {
    await T("RenameWindow", id, name);
  }

  async openFile(path: string, line = 1, dir = ""): Promise<boolean> {
    const context = await this.context();
    const result = await T<{ terminal?: {id:string;title:string;dir:string}; reused:boolean }>("OpenFile", path, line, dir, context?.pane ?? "", context?.tab ?? "");
    const s = result.terminal;
    if (s) {
      this.make(s.id);
      this.tabs.push({id:s.id,title:s.title,dir:s.dir,kind:"editor",status:"running",error:""});
      this.active = s.id;
      this.feed.ready(s.id);
    }
    return !!s;
  }

  /** Whether id is a live workspace tab: a detached one (prefix d) is not. */
  isWorkspace(id: string): boolean {
    const t = this.tabs.find((t) => t.id === id);
    return t?.kind === "workspace" && t.status === "running";
  }

  async open(req: OpenRequest): Promise<Tab> {
    const s: { id: string; title: string; dir: string } = await T("Open", { resume: "", prompt: "", ...req });
    const tab: Tab = { id: s.id, title: s.title, dir: s.dir, kind: req.kind, status: "running", error: "" };
    this.make(s.id);
    this.tabs.push(tab);
    this.active = s.id;
    this.feed.ready(s.id);
    return tab;
  }

  /** Adopt terminals already opened by recovery; never start them a second time. */
  recover(restored: { id: string; title: string; dir: string; kind: string; savedTab: string }[], ui: { active: string; tabs: string[] | null }) {
    for (const t of restored) {
      if (this.tabs.some(tab => tab.id === t.id)) continue;
      this.make(t.id);
      this.tabs.push({ id: t.id, title: t.title, dir: t.dir, kind: t.kind, status: "running", error: "" });
      this.feed.ready(t.id);
    }
    const ordered = orderRecoveredTabs(this.tabs, restored, ui, this.active);
    this.tabs = ordered.tabs;
    this.active = ordered.active;
  }

  private make(id: string) {
    const s = this.settings;
    const term = new XTerm({
      fontFamily: s.fontFamily, fontSize: s.fontSize, scrollback: s.scrollback, theme: palette(),
      // Transparency must be enabled before open; the palette can then
      // switch between the illustration and an opaque background live.
      cursorBlink: true, allowProposedApi: true, allowTransparency: true,
      // OSC 8 links (Claude Code and ls --hyperlink write them) follow the same
      // rule as plain URLs; xterm's default would confirm() and window.open.
      linkHandler: { activate: openLink, allowNonHttpProtocols: false },
    });
    const fit = new FitAddon();
    term.loadAddon(fit);
    term.loadAddon(new WebLinksAddon(openLink));
    // OSC 52: tmux's y, and anything else in the terminal copying to the
    // clipboard. The app writes it (wl-copy or xclip): the WebView may not,
    // with no user gesture behind it. Only the terminal with the keyboard,
    // in a focused window, may write it, and each write says so: output in
    // a background terminal cannot replace the clipboard unseen.
    term.parser.registerOscHandler(52, (data) => {
      const focused = document.hasFocus() && !!term.textarea && document.activeElement === term.textarea;
      const name = this.tabs.find((t) => t.id === id)?.title || "a terminal";
      const text = osc52Text(data);
      const { write, notice } = osc52Clipboard(text, focused, name);
      if (write) void P("ToClipboard", text ?? "").then(() => note(notice), (e) => note(`Clipboard copy from ${name} failed: ${errText(e)}`, 5000));
      else if (notice) note(notice, 4000);
      return true;
    });
    // Keys the window keeps from the program, as Ghostty does: Ctrl Shift F
    // opens search; Ctrl Space opens the app leader. Alt C / Alt V
    // (a common Ghostty binding) and Ctrl Shift C / V copy
    // and paste. Everything else -- tmux's C-a included -- goes to the program.
    term.attachCustomKeyEventHandler((e) => {
      if (e.type !== "keydown") return true;
      const k = e.key.toLowerCase();
      if (e.ctrlKey && e.shiftKey && k === "f") return false;
      if (keys.keysFor("sidebar.toggle").includes(chord(e))) return false; // the window's, as Ctrl Shift F
      if (keys.hints || keys.keysFor("keys.hints").filter((c) => c !== "space").includes(chord(e))) return false; // leader and its next key; plain Space belongs to the program
      // Ctrl + / Ctrl − / Ctrl 0 zoom this terminal alone, as in Ghostty.
      const c = chord(e);
      const dir = keys.keysFor("ui.zoom.in").includes(c) ? 1 : keys.keysFor("ui.zoom.out").includes(c) ? -1 : keys.keysFor("ui.zoom.reset").includes(c) ? 0 : null;
      if (dir !== null) { e.preventDefault(); this.zoomBy(id, dir); return false; }
      const copyKey = (e.altKey && !e.ctrlKey && k === "c") || (e.ctrlKey && e.shiftKey && k === "c");
      const pasteKey = (e.altKey && !e.ctrlKey && k === "v") || (e.ctrlKey && e.shiftKey && k === "v");
      if (copyKey) { copy(term.getSelection()); e.preventDefault(); return false; }
      if (pasteKey) {
        e.preventDefault();
        void this.pasteClipboard(id, term);
        return false;
      }
      return true;
    });
    // Copy on select, as many terminals offer.
    term.onSelectionChange(() => { if (this.settings.copyOnSelect && term.hasSelection()) copy(term.getSelection()); });
    term.onData((d) => {
      // Enter sends the prompt, and the images with it.
      // A typed Enter, not the \r a multi-line paste carries.
      if (d === "\r" && this.pasted[id]?.length) this.dropChips(id);
      void T("Send", id, encode(d)).catch(() => {});
    });
    term.onResize(({ cols, rows }) => void T("Resize", id, cols, rows).catch(() => {}));
    this.terms.set(id, { term, fit, gl: false });
  }

  /** Shows the next (1) or previous (-1) terminal tab; false with none open. */
  step(dir: 1 | -1): boolean {
    const next = cycle(this.tabs.map((t) => t.id), this.active, dir);
    if (next === undefined) return false;
    this.active = next;
    return true;
  }

  /** Puts the keyboard in the terminal on show; false when none is open. */
  urlText(scrollback = false): string {
    const term = this.terms.get(this.active)?.term;
    return term ? terminalURLText(term.buffer.active, term.rows, scrollback) : "";
  }

  focusActive(): boolean {
    const t = this.terms.get(this.active);
    if (!t?.term.element?.isConnected) return false;
    t.term.focus();
    return true;
  }

  attach(id: string, host: HTMLElement) {
    const t = this.terms.get(id);
    if (!t) return;
    if (!t.term.element) {
      this.syncLines();
      t.term.open(host);
      patchDomNeutralBackgrounds(t.term);
      // A paste carrying image data (the desktop's paste, or a browser's) is
      // saved and its path pasted instead; text pastes are xterm's own.
      (t.term.element as HTMLElement | undefined)?.addEventListener("paste", (e: ClipboardEvent) => {
        const items = [...(e.clipboardData?.items ?? [])];
        // Copied text often carries a picture of itself; the text is meant.
        if (items.some((i) => i.type === "text/plain")) return;
        const file = items.find((i) => IMAGE.test(i.type))?.getAsFile();
        if (!file) return;
        e.preventDefault();
        e.stopImmediatePropagation();
        void this.pasteFiles(id, [file]);
      }, true);
      // The GPU renderer once the terminal is in the page: sharper text and
      // fast output. Without WebGL, or when the context is lost, xterm's own
      // renderer carries on.
      try {
        const gl = new WebglAddon();
        gl.onContextLoss(() => { gl.dispose(); patchDomNeutralBackgrounds(t.term); t.gl = false; this.renderers[id] = "dom"; });
        t.term.loadAddon(gl);
        patchRenderer(gl);
        this.syncLines();
        t.gl = true;
      } catch { t.gl = false; }
      this.renderers[id] = t.gl ? "webgl" : "dom";
      // A web font measured before it loaded gives the wrong cell size: measure
      // again once it has.
      void document.fonts.load(`${this.settings.fontSize}px ${this.settings.fontFamily.split(",")[0]}`).then(() => {
        // xterm measures again only when an option changes value, so the
        // family goes away and comes back; the GPU glyph cache is dropped too.
        const family = this.settings.fontFamily;
        t.term.options.fontFamily = "monospace";
        t.term.options.fontFamily = family;
        t.term.clearTextureAtlas();
        this.fit(id);
      }, () => {});
    } else if (t.term.element.parentElement !== host) host.appendChild(t.term.element);
    this.fit(id);
    t.term.focus();
  }

  /** What runs in a terminal: a tab's agent, or the workspace's active pane's. */
  private async agentIn(id: string): Promise<string> {
    const tab = this.tabs.find((t) => t.id === id);
    if (tab?.kind !== "workspace") return tab?.kind ?? "";
    try {
      const ps = (await this.panes()) ?? [];
      return ps.find((p) => p.active && p.windowActive)?.agent ?? "";
    } catch { return ""; }
  }

  /** Pastes a saved image's path the way the agent takes one: Claude Code and
   *  Codex attach a pasted image path; Copilot CLI attaches an @-mentioned file. */
  private async deliver(id: string, path: string, url: string) {
    const who = await this.agentIn(id);
    // The tab may have closed while the pane was looked up.
    const t = this.terms.get(id);
    if (!t) { if (url.startsWith("blob:")) URL.revokeObjectURL(url); return; }
    if (who === "copilot") t.term.paste(`@${path} `);
    else {
      // The paste is the path alone (Claude Code and Codex attach a paste
      // that is exactly an image path); a typed space then keeps the next
      // image's path apart from it.
      t.term.paste(path);
      void T("Send", id, encode(" ")).catch(() => {});
    }
    this.pasted[id] = [...(this.pasted[id] ?? []), { path, url }];
    t.term.focus();
  }

  /** Images from a drop or a paste event: saved, then pasted as paths. */
  async pasteFiles(id: string, files: File[]) {
    const problems: string[] = [];
    for (const f of files) {
      if (!IMAGE.test(f.type)) { problems.push(`${f.name}: not an image an agent can read (PNG, JPEG, GIF or WebP)`); continue; }
      try {
        const saved = await P<{ path: string }>("Save", toBase64(await f.arrayBuffer()));
        await this.deliver(id, saved.path, URL.createObjectURL(f));
      } catch (e) { problems.push(`${f.name}: ${errText(e)}`); }
    }
    this.pasteError = problems.join("; ");
  }

  /** Ctrl Shift V / Alt V: the clipboard's image if it has one, else its text. */
  private async pasteClipboard(id: string, term: XTerm) {
    try {
      const got = await P<{ path: string; data?: string; text?: string; read?: boolean }>("FromClipboard");
      if (got.path) {
        await this.deliver(id, got.path, got.data ? `data:${mimeOf(got.path)};base64,${got.data}` : "");
        this.pasteError = "";
        return;
      }
      // Read by the app (wl-paste or xclip): the desktop window's WebView
      // may refuse to read a clipboard another program owns, as tmux's copy.
      if (got.read) {
        if (got.text) term.paste(got.text);
        this.pasteError = "";
        return;
      }
    } catch (e) { this.pasteError = errText(e); return; }
    navigator.clipboard.readText().then(
      (t) => { if (t) term.paste(t); this.pasteError = ""; },
      (e) => { this.pasteError = `Could not read the clipboard: ${errText(e)} (install xclip or wl-clipboard)`; },
    );
  }

  /** Forgets a terminal's chips; the files stay until they expire or are cleared. */
  dropChips(id: string) {
    for (const p of this.pasted[id] ?? []) if (p.url.startsWith("blob:")) URL.revokeObjectURL(p.url);
    this.pasted[id] = [];
  }

  /** Deletes every pasted image. */
  async clearPasted(): Promise<number> {
    for (const id of Object.keys(this.pasted)) this.dropChips(id);
    return P<number>("Clear");
  }

  /** Which renderer a terminal uses, for the status line and for tests. */
  renderer(id: string): "webgl" | "dom" | "" {
    return this.renderers[id] ?? "";
  }

  /** A terminal's font size: the setting plus its own zoom. */
  private size(id: string): number {
    return termSize(this.settings.fontSize, this.zoom[id] ?? 0);
  }

  /** Zooms one terminal by 1px (dir 1 or -1), or back to the setting (0). */
  zoomBy(id: string, dir: 1 | -1 | 0) {
    const base = this.settings.fontSize;
    const next = dir === 0 ? base : termSize(base, (this.zoom[id] ?? 0) + dir);
    this.zoom[id] = next - base;
    if (this.zoom[id] === 0) delete this.zoom[id];
    this.zoomed = { id, size: next };
    clearTimeout(this.zoomTimer);
    this.zoomTimer = setTimeout(() => (this.zoomed = null), 1200);
    this.restyle();
  }

  // How agent-painted lines are drawn. They let a backdrop through; with
  // none there is nothing to see.
  private syncLines() {
    const alpha = conf.get<string>("terminal.background", "live") !== "none" ? conf.get("terminal.line_background_opacity", 0.45) : 1;
    const fit = conf.get("terminal.line_background_fit", true);
    const blend = conf.get<string>("terminal.background", "live") !== "none" && getComputedStyle(document.documentElement).colorScheme !== "light" && conf.get("terminal.blend_neutral_backgrounds", true);
    if (`${alpha} ${fit} ${blend}` === this.lines) return;
    this.lines = `${alpha} ${fit} ${blend}`;
    setNeutralBlend(blend);
    setLineAlpha(alpha);
    setLineFit(fit);
    for (const t of this.terms.values()) {
      // WebGL skips background geometry when cells are unchanged. Invalidate
      // its cached paint so appearance changes work even at an idle prompt.
      t.term.clearTextureAtlas();
      t.term.refresh(0, t.term.rows - 1);
    }
  }

  private restyle() {
    const s = this.settings;
    const colours = palette();
    this.syncLines();
    for (const [id, t] of this.terms) {
      const o = t.term.options;
      if (o.theme?.background !== colours.background) o.theme = colours;
      if (o.fontFamily === s.fontFamily && o.fontSize === this.size(id) && o.scrollback === s.scrollback) continue;
      o.fontFamily = s.fontFamily;
      o.fontSize = this.size(id);
      o.scrollback = s.scrollback;
      this.fit(id);
    }
  }

  /** Types text into a terminal, as if from the keyboard. */
  type(id: string, text: string) {
    void T("Send", id, encode(text)).catch(() => {});
  }

  fit(id: string) {
    const t = this.terms.get(id);
    const host = t?.term.element?.parentElement;
    // Minimized/detached views have no usable dimensions. Sending their
    // transient size to tmux can move its status line into scrollback.
    if (!t || !host?.isConnected || document.hidden || host.clientWidth <= 0 || host.clientHeight <= 0) return;
    const following = this.atBottom(id);
    try { t.fit.fit(); } catch { /* not laid out yet */ }
    if (following) t.term.scrollToBottom();
    void T("Resize", id, t.term.cols, t.term.rows).catch(() => {});
  }

  atBottom(id: string): boolean {
    const b = this.terms.get(id)?.term.buffer.active;
    return !!b && b.viewportY >= b.baseY;
  }

  /** Flush output queued while hidden before restoring the live viewport. */
  restoreLive(id: string, stillValid: () => boolean) {
    const t = this.terms.get(id);
    if (!t) return;
    t.term.write("", () => {
      if (!stillValid() || document.hidden || !t.term.element?.isConnected) return;
      t.term.scrollToBottom();
      t.term.refresh(0, t.term.rows - 1);
    });
  }

  /** A close waiting for the user to confirm it: what still runs there. */
  closing = $state<{ id: string; what: string } | null>(null);

  /** Closes a tab, first asking when terminal.confirm_close says to: always,
   *  or when something runs in it. A workspace tab only detaches, so it is
   *  never asked about. */
  async requestClose(id: string) {
    const ask = conf.get<string>("terminal.confirm_close", "running");
    const tab = this.tabs.find((t) => t.id === id);
    if (ask === "never" || !tab || tab.kind === "workspace" || tab.status !== "running") { this.close(id); return; }
    let what = "";
    try { what = await T<string>("Busy", id); } catch { /* closed meanwhile: nothing to ask about */ }
    if (what || ask === "always") { this.active = id; this.closing = { id, what }; return; }
    this.close(id);
  }

  close(id: string) {
    void T("Close", id).catch(() => {});
    this.forgetClosed(id);
  }

  // Backend already closed the PTY after a reviewed restart confirmation.
  forgetClosed(id: string) {
    if (this.closing?.id === id) this.closing = null;
    this.dropChips(id);
    delete this.pasted[id];
    delete this.zoom[id];
    this.terms.get(id)?.term.dispose();
    this.terms.delete(id);
    this.feed.drop(id);
    const i = this.tabs.findIndex((t) => t.id === id);
    if (i >= 0) this.tabs.splice(i, 1);
    if (this.active === id) this.active = this.tabs.at(Math.max(0, i - 1))?.id ?? "";
  }
}

export const terminals = new Terminals();

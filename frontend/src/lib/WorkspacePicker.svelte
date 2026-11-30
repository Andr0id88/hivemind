<script lang="ts">
  import { terminalTargets, currentTarget, orderedTargets } from "./terminal-targets";
  import { inbox } from "./inbox.svelte";
  import { project } from "./project.svelte";
  import { tick, untrack } from "svelte";
  import { listSessions, getSession, jumpToPane, favouriteSession, type SessionRow } from "./api/overview";
  import { visibleSessions, indexOfKey } from "./sessionlist";
  import { terminals, type Tab, type PaneInfo } from "./terminals.svelte";
  import { nav } from "./nav.svelte";
  import { go } from "./keys/global";
  import { fuzzy } from "./keys/fuzzy";
  import { menuStep } from "./keys/menu";
  import { agentName } from "./agents";
  import { asOf, base } from "./format";
  import { errText } from "./api/rpc";
  import Dot from "./ui/Dot.svelte";
  import Dialog from "./ui/Dialog.svelte";
  import Notice from "./ui/Notice.svelte";
  import Button from "./ui/Button.svelte";
  import { validWindowName } from "./window-name";

  let { now }: { now: number } = $props();
  interface Row { key: string; title: string; project: string; agent: string; action: string; session?: SessionRow; tab?: Tab; pane?: PaneInfo; current?: boolean; recent?: boolean }
  let sessions = $state<SessionRow[]>([]);
  let panes = $state<PaneInfo[]>([]);
  let query = $state("");
  let recent = $state<string[]>([]);
  let selected = $state(0);
  let loading = $state(false);
  let busy = $state(false);
  let error = $state("");
  let restoreFocus = $state(true);
  let showShort = $state(false); // the short and automated sessions, collapsed until asked for
  let list: HTMLDivElement | undefined = $state();
  let renaming = $state<PaneInfo | null>(null);
  let name = $state("");
  let nameInput: HTMLInputElement | undefined = $state();

  const mode = $derived(nav.picker);
  const shown = $derived(visibleSessions(sessions, query, showShort));
  const entries = $derived<Row[]>(mode === "sessions"
    ? shown.rows.map((s) => ({ key: `${s.agent}/${s.id}`, title: s.title || "Untitled session", project: s.project, agent: s.agent,
      action: !s.live ? "Resume" : s.live.stale ? "Not verified" : s.live.pane?.socket ? "Switch" : s.live.pane ? "Jump to tmux" : s.live.discovery === 'codex-daemon' ? "Active · unmapped" : "Running elsewhere", session: s }))
    : orderedTargets(terminalTargets(terminals.tabs, panes), terminals.active, terminals.tabs, recent).map(target => {
      const current = currentTarget(target, terminals.active, terminals.tabs);
      return target.pane
        ? { key: target.key, title: target.pane.windowName || target.pane.command || "Workspace pane", project: target.pane.dir, agent: target.pane.agent,
            action: current ? "Current" : "Switch", pane: target.pane, current, recent: recent.includes(target.key) }
        : { key: target.key, title: target.tab.title, project: target.tab.dir, agent: target.tab.kind,
            action: current ? "Current" : "Switch", tab: target.tab, current, recent: recent.includes(target.key) };
    }));
  const section = (r: Row) => r.current ? "Current pane" : r.recent ? "Recently used" : "Other terminals";
  function attention(r: Row): string {
    const live = r.pane?.session ? inbox.find(r.agent, r.pane.session) : r.session ? inbox.find(r.agent, r.session.id) : undefined;
    if (live?.state === "permission") return live.exact ? "Needs approval" : "May need approval";
    return live?.state === "idle" ? "Ready for input" : "";
  }
  const rows = $derived.by(() => {
    const scored = entries.map((r) => ({ r, score: fuzzy(query, `${r.title} ${r.project} ${agentName(r.agent)}`) })).filter((r) => r.score !== null);
    // A query searches every session, the short ones after the rest.
    if (query.trim()) scored.sort((a, b) => Number(!!a.r.session?.short) - Number(!!b.r.session?.short) || b.score! - a.score!);
    return scored.map((r) => r.r);
  });

  $effect(() => {
    const picker = mode;
    if (picker !== "sessions" && picker !== "terminals") return;
    let cancelled = false;
    untrack(() => {
      query = ""; selected = 0; error = ""; busy = false; renaming = null; restoreFocus = true; recent = [...terminals.recentTargets]; showShort = false;
      sessions = []; panes = []; loading = true;
      const load = picker === "sessions" ? listSessions("", 500, project.dir).then((s) => { if (!cancelled) sessions = s ?? []; })
        : terminals.tabs.some((t) => terminals.isWorkspace(t.id)) ? terminals.panes().then((p) => { if (!cancelled) { panes = p ?? []; recent = [...terminals.recentTargets]; } }) : Promise.resolve();
      void load.catch((e) => { if (!cancelled) error = errText(e); }).finally(() => { if (!cancelled) loading = false; });
    });
    return () => { cancelled = true; };
  });
  $effect(() => { void query; selected = 0; });

  async function open(row: Row | undefined) {
    if (!row || busy || loading) return;
    busy = true; error = "";
    try {
      if (row.session) {
        // Check again at activation; a stopped session may now be running.
        const s = await getSession(row.session.agent, row.session.id);
        if (s.live?.stale) throw new Error("Live state could not be verified. Resume remains blocked until discovery succeeds.");
        if (s.live && !s.live.pane) throw new Error(s.live.discovery === 'codex-daemon' ? "Codex reports this conversation active, but its terminal cannot be matched. Open its existing terminal to continue." : "This session is running outside tmux. Open its existing terminal to continue.");
        if (s.live?.pane) {
          if (s.live.pane.socket) await terminals.workspace(s.project);
          await jumpToPane(s.agent, s.id);
          if (!s.live.pane.socket) { nav.picker = null; return; }
        } else {
          await terminals.place({ kind: s.agent, dir: s.project, resume: s.id }, "window");
        }
      } else if (row.pane) {
        await terminals.workspace(row.project);
        await terminals.selectPane(row.pane.id);
      } else if (row.tab) {
        terminals.active = row.tab.id;
      }
      restoreFocus = false;
      go("terminals");
    } catch (e) { error = errText(e); }
    finally { busy = false; }
  }

  // The row that shows the short and automated sessions: after the others.
  const more = $derived(mode === "sessions" && !query.trim() ? shown.hidden : 0);
  const last = $derived(rows.length - 1 + (more ? 1 : 0));

  // Ctrl F: a favourite stays at the top of every list; the selection stays on it.
  async function fav(row: Row | undefined) {
    const s = row?.session;
    if (!s || busy) return;
    try {
      await favouriteSession(s.agent, s.id, !s.fav);
      sessions = (await listSessions("", 500, project.dir)) ?? [];
      selected = indexOfKey(rows.map((r) => r.session ?? { agent: "", id: "" }), row.key);
    } catch (e) { error = errText(e); }
  }

  async function rename() {
    const pane = rows[selected]?.pane;
    if (!pane || busy) return;
    renaming = pane; name = pane.windowName; error = "";
    await tick(); nameInput?.focus(); nameInput?.select();
  }
  async function finishRename() {
    renaming = null; error = "";
    await tick(); list?.querySelector<HTMLButtonElement>(`[data-row="${selected}"]`)?.focus();
  }
  async function saveName() {
    if (!renaming || busy) return;
    if (!validWindowName(name)) { error = "Use 1–80 characters without control characters."; return; }
    busy = true; error = "";
    try {
      await terminals.renameWindow(renaming.id, name.trim());
      panes = await terminals.panes() ?? [];
      busy = false;
      await finishRename();
    } catch (e) { error = errText(e); }
    finally { busy = false; }
  }

  function key(e: KeyboardEvent): boolean {
    if (e.isComposing || busy) return false;
    if (renaming) {
      if (e.key === "Escape") { e.preventDefault(); void finishRename(); return true; }
      return false;
    }
    if (mode === "terminals" && e.ctrlKey && !e.altKey && e.key.toLowerCase() === "r") {
      e.preventDefault(); e.stopPropagation(); void rename(); return true;
    }
    if (mode === "sessions" && e.ctrlKey && !e.altKey && e.key.toLowerCase() === "f") {
      e.preventDefault(); e.stopPropagation();
      void fav(rows[selected]);
      return true;
    }
    const step = e.key === "ArrowDown" ? 1 : e.key === "ArrowUp" ? -1 : menuStep(e);
    if (step !== null) {
      e.preventDefault(); e.stopPropagation();
      selected = Math.max(0, Math.min(last, selected + step));
      queueMicrotask(() => {
        const row = list?.querySelector<HTMLButtonElement>(`[data-row="${selected}"]`);
        row?.scrollIntoView({ block: "nearest" });
        if ((e.target as HTMLElement).closest("button")) row?.focus();
      });
      return true;
    }
    if (e.key === "Enter" && !(e.target as HTMLElement).closest("button")) {
      e.preventDefault(); e.stopPropagation();
      if (!e.repeat) { if (more && selected === rows.length) showShort = true; else void open(rows[selected]); }
      return true;
    }
    return false;
  }

</script>

{#if mode === "sessions" || mode === "terminals"}
  <Dialog title={renaming ? "Rename tmux window" : mode === "sessions" ? "Open a session" : "Switch terminal"} onclose={() => { if (renaming) void finishRename(); else nav.picker = null; }} {busy} {restoreFocus} onkey={key}>
    {#if renaming}
      <form onsubmit={e => { e.preventDefault(); void saveName(); }}>
        <label class="rename">Window name<input bind:this={nameInput} bind:value={name} maxlength="80" disabled={busy} aria-label="Window name" /></label>
        <p class="empty">Renames the window containing pane {renaming.id}. Duplicate names stay separate.</p>
        <div class="rename-actions"><Button type="submit" variant="primary" disabled={busy}>{busy ? "Renaming…" : "Save name"}</Button><Button disabled={busy} onclick={() => { void finishRename(); }}>Cancel</Button></div>
      </form>
    {:else}
    <input class="search" bind:value={query} disabled={busy} data-autofocus aria-label={mode === "sessions" ? "Find a session" : "Find a terminal"}
      placeholder={mode === "sessions" ? "Search by title, project or agent…" : "Search terminals and workspace panes…"} spellcheck="false" />
    <div class="results" bind:this={list}>
      {#each rows as r, i (r.key)}
        {#if mode === "terminals" && !query.trim() && (i === 0 || section(r) !== section(rows[i-1]))}<div class="section">{section(r)}</div>{/if}
        {@const status = attention(r)}
        <button type="button" class="menu-row" class:active={selected === i} disabled={busy || loading} data-row={i} onfocus={() => (selected = i)} onclick={() => open(r)}>
          <Dot agent={r.agent} />
          <span class="body"><span class="title">{#if r.session?.fav}<span class="fav" aria-label="Favourite">★</span> {/if}{r.title}</span><span class="meta">{agentName(r.agent)} · {base(r.project) || "Home"}{#if r.pane} · window {r.pane.window}, pane {r.pane.index}{:else if r.session} · {asOf(r.session.last, now)}{/if}</span></span>
          <span class="indicators">{#if r.current}<span class="current-badge">✓ Current</span>{/if}
            {#if status}<span class="attention">◇ {status}</span>{:else if !r.current}<span class="action">{r.action}</span>{/if}
          </span>
        </button>
      {:else}
        <p class="empty">{loading ? "Loading…" : error ? "" : query.trim() ? "No matches. Try fewer words." : mode === "sessions" ? "No sessions yet." : "No terminals open. Choose New terminal from the workspace menu."}</p>
      {/each}
      {#if more}
        <button type="button" class="more menu-row" class:active={selected === rows.length} data-row={rows.length} disabled={busy || loading}
          onfocus={() => (selected = rows.length)} onclick={() => (showShort = true)}>
          <span class="body"><span class="title">Short and automated ({more})</span><span class="meta">Reviews, briefs and Codex's own runs; Enter shows them</span></span>
        </button>
      {/if}
    </div>
    <footer><span><kbd>↑</kbd> <kbd>↓</kbd> choose · <kbd>Enter</kbd> open{#if mode === "sessions"} · <kbd>Ctrl F</kbd> favourite{/if} · <kbd>Esc</kbd> cancel</span>
      {#if mode === "sessions"}<button type="button" class="browse" disabled={busy} onclick={() => { restoreFocus = false; go("sessions"); }}>Browse history</button>{/if}
      {#if mode === "terminals"}<Button size="sm" disabled={busy || !rows[selected]?.pane} onclick={rename}>Rename window <kbd>Ctrl R</kbd></Button>{/if}
    </footer>
    {/if}
    {#if error}<Notice>{error}</Notice>{/if}
  </Dialog>
{/if}

<style>
  .rename { display:grid;gap:var(--sp-4);color:var(--text-dim);font-size:var(--fs-sm); }
  .rename-actions { display:flex;gap:var(--sp-4);justify-content:flex-end;flex-wrap:wrap; }
  .section { color: var(--text-faint); font-size: var(--fs-2xs); text-transform: uppercase; letter-spacing: .1em; padding: var(--sp-3) var(--sp-6); }
  .indicators { display: flex; flex-direction: column; align-items: flex-end; gap: var(--sp-2); flex: none; }
  .current-badge { color: var(--text-keycap); border: 1px solid var(--border-input-dialog); border-radius: var(--r-sm); padding: var(--sp-1) var(--sp-3); font-size: var(--fs-xs); white-space: nowrap; }
  .attention { color: var(--warn); font-size: var(--fs-xs); }
  .fav { color: var(--accent); }
  .results button.more .title { color: var(--text-dim); }
  .search { width: 100%; }
  .results { max-height: 45vh; overflow-y: auto; margin: var(--sp-8) 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .results button { font: inherit; text-align: left; border: 0; background: none; color: var(--text-dim); min-height: var(--menu-row-h); padding: var(--sp-6); border-radius: var(--r-md); display: flex; align-items: center; gap: var(--sp-5); cursor: pointer; width: 100%; }
  .results button.active { background: var(--surface-menu-selected); color: var(--text); }
  .results button:hover:not(.active) { background: var(--bg-menu-hover); }
  .results button:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .results button:disabled { opacity: 0.6; cursor: default; }
  .body { flex: 1; min-width: 0; }
  .title, .meta { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .title { font-size: var(--fs-lg); }
  .meta, .action, footer { font-size: var(--fs-xs); color: var(--text-faint); }
  .meta { margin-top: var(--sp-2); }
  .action { flex: none; }
  .empty { color: var(--text-faint); padding: var(--sp-6); margin: 0; }
  footer { border-top: 1px solid var(--border-soft); padding-top: var(--sp-6); display: flex; justify-content: space-between; gap: var(--sp-4); flex-wrap: wrap; }
  .browse { font: inherit; border: 0; padding: 0; background: none; color: var(--accent); cursor: pointer; }
</style>

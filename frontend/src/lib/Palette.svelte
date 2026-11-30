<script lang="ts">
  import FileReferences from "./FileReferences.svelte";
  import { searchContent, getSession, type SearchContent, type Hit } from "./api/overview";
  import { untrack } from "svelte";
  import { paletteRows } from "./keys/palette";
  import { terminals } from "./terminals.svelte";
  import { listPrompts, type PromptView } from "./api/prompts";
 import { promptCommands } from "./prompt-commands";
 import { fullPrompt } from "./savedprompts";
  import { searchNotes, type NoteView } from "./api/brain";
  import { asOf, base } from "./format";
  import { commands, type Command } from "./keys/commands.svelte";

  import { keys } from "./keys/keys.svelte";
  import { nav, openSession, note } from "./nav.svelte";
  import { errText } from "./api/rpc";
  import Dot from "./ui/Dot.svelte";
  import { popup } from "./popups.svelte";

  let { now }: { now: number } = $props();

  let query = $state("");
 let content = $state<SearchContent>("both");
 let saved = $state<PromptView[]>([]), savedError = $state("");
 const namedPrompts = $derived(promptCommands(saved, id => { nav.savedPromptID = id; nav.savedPrompts = true; }));
 $effect(() => {
  if (!nav.palette || nav.paletteMode !== "commands") return;
  let active = true; savedError = "";
  void listPrompts().then(p => { if (active) saved = p.prompts ?? []; }, e => { if (active) { saved = []; savedError = errText(e); } });
  return () => { active = false; };
 });
  let hits = $state<Hit[]>([]);
  let notes = $state<NoteView[]>([]);
  let active = $state(0);
  let input: HTMLInputElement | undefined = $state();
  let list: HTMLUListElement | undefined = $state();

  // Two modes in one box: commands (Ctrl K), fuzzy-matched like fzf, or
  // every prompt and vault note that matches (Ctrl P). Tab flips between them.
  const prompts = $derived(nav.paletteMode === "prompts");
  let recent = $state<string[]>([]);
  const suggestions = $derived(prompts ? [] : paletteRows([...commands.all, ...namedPrompts], query, recent, nav.view));
  const cmds = $derived(suggestions.map(r => r.command));
  const origin = $derived(nav.view === "terminals" ? terminals.tabs.find(t => t.id === terminals.active)?.title : "");
  const rows = $derived<({ kind: "cmd"; c: Command } | { kind: "note"; n: NoteView } | { kind: "hit"; h: Hit })[]>([
    ...cmds.map((c) => ({ kind: "cmd" as const, c })),
    ...notes.map((n) => ({ kind: "note" as const, n })),
    ...hits.map((h) => ({ kind: "hit" as const, h })),
  ]);

  // Whatever had focus before -- often a terminal -- gets it back when the
  // palette closes, or the next keystrokes go nowhere. A command that moves
  // focus itself (going to a view) keeps the focus it chose.
  let returnTo: HTMLElement | null = null;
  $effect(() => {
    if (nav.palette) {
      returnTo = document.activeElement as HTMLElement | null;
      active = 0; recent = untrack(() => [...commands.recent]);
      queueMicrotask(() => { input?.focus(); input?.select(); });
    } else if (returnTo) {
      const el = returnTo;
      returnTo = null;
      queueMicrotask(() => { if (el.isConnected) el.focus(); });
    }
  });

  // Every change -- a keystroke, Tab to commands, closing -- makes the
  // search in flight stale, so a late reply cannot fill the wrong mode.
  let seq = 0;
  let failed = $state("");
  $effect(() => {
    const q = query, mode = content;
    const mine = ++seq;
    if (!nav.palette || !prompts) { hits = []; notes = []; failed = ""; return; }
    const t = setTimeout(async () => {
      try {
        const [r, n] = q.trim()
          ? await Promise.all([searchContent(q, "", 60, "", mode).then((x) => x ?? []), searchNotes(q, 6).then((x) => x ?? [], () => [])])
          : [[], []];
        if (mine === seq) { hits = r; notes = n; failed = ""; }
      } catch (e) {
        if (mine === seq) { hits = []; notes = []; failed = errText(e); }
      }
    }, 60);
    return () => clearTimeout(t);
  });

  // A command that moves focus itself (going to a view) keeps it; after any
  // other (a theme), focus goes back where it was -- often a terminal.
  async function run(i: number) {
    const r = rows[i];
    if (!r) return;
    if (r.kind === "hit") { openSession(r.h.agent, r.h.session); return; }
    if (r.kind === "note") { nav.palette = false; nav.brainNote = r.n.path; nav.view = "brain"; return; }
    const back = returnTo;
    returnTo = null;
    nav.palette = false;
    try { await r.c.run({ list: null }); } catch (e) { note(`Could not run command: ${errText(e)}`, 4000); }
    setTimeout(() => {
      const a = document.activeElement;
      if ((!a || a === document.body) && back?.isConnected) back.focus();
    }, 20);
  }

  // The rows change on every keystroke; the highlight starts at the top again.
  $effect(() => { void query; active = 0; });

  function key(e: KeyboardEvent) {
    if (e.isComposing) return;
    if (e.key === "Escape") { nav.palette = false; e.preventDefault(); }
    else if (e.key === "s" && e.ctrlKey && rows[active]?.kind === "hit") {
      e.preventDefault();
      const h = (rows[active] as { kind: "hit"; h: Hit }).h;
      nav.palette = false;
      void (h.kind === "answer" ? Promise.resolve(h.prompt || h.text) : getSession(h.agent, h.session).then((d) => fullPrompt(h, d.promptList), () => h.text))
        .then((text) => { nav.promptEditor = { id: "", text }; });
    }
    else if (e.key === "Tab" && e.target === input && !e.shiftKey && !e.ctrlKey && !e.altKey) { nav.paletteMode = prompts ? "commands" : "prompts"; active = 0; e.preventDefault(); }
    else if (e.target !== input) return;
    else if (e.key === "ArrowDown" || (e.ctrlKey && (e.key === "j" || e.key === "n"))) { active = Math.max(0, Math.min(active + 1, rows.length - 1)); scroll(); e.preventDefault(); }
    else if (e.key === "ArrowUp" || (e.ctrlKey && (e.key === "k" || e.key === "p"))) { active = Math.max(active - 1, 0); scroll(); e.preventDefault(); }
    else if (e.key === "Enter") { if (!e.repeat) void run(active); e.preventDefault(); }
  }

  function scroll() {
    queueMicrotask(() => list?.querySelector(`[data-row="${active}"]`)?.scrollIntoView({ block: "nearest" }));
  }

  const shortcut = (id: string) => keys.keysFor(id).find((k) => k.startsWith("leader ")) ?? keys.keysFor(id)[0] ?? "";

</script>

{#if nav.palette}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="scrim" onclick={() => (nav.palette = false)}>
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <div use:popup class="box popup-surface" role="dialog" aria-label={prompts ? "Search conversations" : "Commands"} aria-modal="true" tabindex="-1" onkeydown={key} onclick={(e) => e.stopPropagation()}>
      {#if !prompts}<header><div><h2>Commands</h2>{#if origin}<p>From {origin}</p>{/if}</div><kbd aria-hidden="true">Esc</kbd></header>{/if}
      {#if prompts}<div class="content-filter" aria-label="Search content">{#each ["prompts", "answers", "both"] as mode}<button type="button" aria-pressed={content === mode} onclick={() => { content = mode as SearchContent; active = 0; }}>{mode === "both" ? "Both" : mode === "answers" ? "Answers" : "Prompts"}</button>{/each}<span>Shift Tab from search to filters</span></div>{/if}
      {#if !prompts && savedError}<p role="alert" class="none">Could not load saved prompts: {savedError}</p>{/if}
      <input bind:this={input} bind:value={query} aria-label={prompts ? "Search conversations and notes" : "Find a command"} placeholder={prompts ? "Search conversations and notes…" : "Run a command…"} spellcheck="false" />
      <ul bind:this={list}>
        {#each cmds as c, i (c.id)}
          {#if i === 0 || suggestions[i].section !== suggestions[i-1].section}<li class="sect">{suggestions[i].section}</li>{/if}
          <li class:on={i === active} data-row={i}>
            <button class="menu-row cmd" tabindex="-1" onfocus={() => (active = i)} onclick={() => run(i)}>
              <span class="command"><span class="p">{c.label?.() ?? c.title}</span><span class="description">{c.description ?? c.group}</span></span>
              {#if shortcut(c.id)}<kbd>{shortcut(c.id)}</kbd>{:else if c.status}<span class="m">{c.status()}</span>{/if}
            </button>
          </li>
        {/each}
        {#if notes.length}<li class="sect">Notes in the vault</li>{/if}
        {#each notes as n, j (n.path)}
          {@const i = cmds.length + j}
          <li class:on={i === active} data-row={i}>
            <button class="menu-row" tabindex="-1" onfocus={() => (active = i)} onclick={() => run(i)}>
              <span class="g">{n.type || "note"}</span>
              <span class="p">{n.title}</span>
              <span class="m">{n.path}</span>
              <span></span>
            </button>
          </li>
        {/each}
        {#if hits.length}<li class="sect">Conversation matches</li>{/if}
        {#each hits as h, j (h.agent + h.session + h.at + j)}
          {@const i = cmds.length + notes.length + j}
          <li class:on={i === active} data-row={i}>
            <button class="menu-row" tabindex="-1" onfocus={() => (active = i)} onclick={() => run(i)}>
              <Dot agent={h.agent} />
              <span class="p">{h.kind === "answer" ? "Answer: " : ""}{h.text.split("\n")[0]}{#if h.kind === "answer"}<small>To: {h.prompt || "Prompt unavailable"}</small>{/if}</span>
              <span class="m">{h.title ? h.title + " · " : ""}{base(h.project)}</span>
              <span class="w" class:live={!!h.live}>{h.live ? "● live" : asOf(h.at, now)}</span>
            </button>
            <FileReferences text={h.text} dir={h.project} />
          </li>
        {/each}
        {#if failed}<li class="none" role="alert">Search failed: {failed}</li>
        {:else if !rows.length}<li class="none">{query ? (prompts ? "No message or note matches." : "No command matches.") : prompts ? "Type to search your conversations." : "Type to find a command."}</li>{/if}
      </ul>
      <div class="foot">
        <span><kbd>↑</kbd> <kbd>↓</kbd> Move · <kbd>Enter</kbd> {prompts ? "Open" : "Run"}</span>
        <span><kbd>Tab</kbd> {prompts ? "Commands" : "Search"} · <kbd>Esc</kbd> Close</span>
        {#if prompts}<span><kbd>Ctrl S</kbd> Save as prompt · <code>'exact ^prefix !not</code></span>{/if}
      </div>
    </div>
  </div>
{/if}

<style>
 .content-filter { display:flex; flex-wrap:wrap; gap:var(--sp-3); padding:var(--sp-4) var(--sp-8); align-items:center; }
 .content-filter button { font:inherit; color:var(--text-dim); background:var(--bg-raised); border:1px solid var(--border); border-radius:var(--r-sm); padding:var(--sp-3) var(--sp-5); cursor:pointer; }
 .content-filter button[aria-pressed="true"] { color:var(--accent); background:var(--accent-soft); }
 .content-filter button:focus-visible { outline:2px solid var(--accent); }
 .content-filter span, .p small { font-size:var(--fs-xs); color:var(--text-faint); }
 .p small { display:block; overflow:hidden; text-overflow:ellipsis; }

  .scrim { position: fixed; inset: 0; background: var(--scrim); display: flex; justify-content: center; align-items: flex-start; padding: 15vh var(--sp-8) var(--sp-8); z-index: 50; }
  .box { position: relative; isolation: isolate; width: min(calc(680px * var(--ui-scale)), calc(100vw - calc(32px * var(--ui-scale)))); background: var(--surface-dialog); border: 1px solid var(--border-dialog); border-radius: var(--r-xl); box-shadow: var(--shadow-dialog); max-height: calc(85vh - var(--sp-8)); display: flex; flex-direction: column; overflow: hidden; }
  header { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-6); padding: var(--sp-12) var(--sp-12) var(--sp-4); }
  h2 { margin: 0; font-size: var(--fs-dialog-title); font-weight: 550; }
  header p { margin: var(--sp-2) 0 0; color: var(--text-faint); font-size: var(--fs-xs); }
  .command { display: flex; flex-direction: column; min-width: 0; gap: var(--sp-2); }
  .description { font-size: var(--fs-xs); color: var(--text-faint); overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
  li button.cmd { grid-template-columns: minmax(0, 1fr) auto; }
  input { width: 100%; font-size: var(--fs-lg); background: transparent; border: 0; border-bottom: 1px solid var(--border-soft); border-radius: 0; padding: var(--sp-10) var(--sp-12); flex-shrink: 0; }
  input:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  ul { list-style: none; margin: 0; padding: var(--sp-5); min-height: 0; max-height: 55vh; overflow-y: auto; }
  li.none { color: var(--text-faint); padding: var(--sp-7); }
  li.sect { color: var(--text-faint); font-size: var(--fs-2xs); text-transform: uppercase; letter-spacing: 0.08em; padding: var(--sp-3) var(--sp-5) var(--sp-1); }
  li button { all: unset; box-sizing: border-box; width: 100%; cursor: pointer; display: grid; grid-template-columns: auto minmax(0, 1fr) auto auto; gap: var(--sp-5); align-items: center; min-height: var(--menu-row-h); font-size: var(--fs-lg); padding: var(--sp-6); border-radius: var(--r-md); }
  li.on button { background: var(--surface-menu-selected); }
  li.on .g { color: var(--accent); }
  li button:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .g { color: var(--text-faint); font-size: var(--fs-xs); min-width: calc(72px * var(--ui-scale)); }
  .p { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .m { color: var(--text-faint); font-size: var(--fs-xs); white-space: nowrap; max-width: calc(220px * var(--ui-scale)); overflow: hidden; text-overflow: ellipsis; }
  .w { color: var(--text-faint); font-size: var(--fs-xs); white-space: nowrap; }
  .w.live { color: var(--ok); }
  .foot { border-top: 1px solid var(--border-soft); padding: var(--sp-6) var(--sp-10); display: flex; justify-content: space-between; gap: var(--sp-2) var(--sp-8); flex-wrap: wrap; flex-shrink: 0; color: var(--text-faint); font-size: var(--fs-xs); line-height: 1.8; }
  .foot kbd { margin: 0 var(--sp-1); }
  code { font: var(--fs-xs) var(--mono); }
</style>

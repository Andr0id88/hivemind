<script lang="ts">
  import FileReferences from "./FileReferences.svelte";
  import { searchContent, getSession, type SearchContent, type Hit } from "./api/overview";
  import Icon from "./ui/Icon.svelte";
  import { settings } from "./settings.svelte";
  import { formatValue, groupName } from "./settings-model";
  import { groupIcons, requirement } from "./settings-navigation";
  import { label } from "./keys/bindings";
  import { tick, untrack } from "svelte";
  import { paletteRows } from "./keys/palette";
  import { terminals } from "./terminals.svelte";
  import { listPrompts, type PromptView } from "./api/prompts";
  import { promptCommands } from "./prompt-commands";
  import { fullPrompt } from "./savedprompts";
  import { searchNotes, type NoteView } from "./api/brain";
  import { asOf, base } from "./format";
  import { commands, type Command } from "./keys/commands.svelte";

  import { keys, runCommand } from "./keys/keys.svelte";
  import { nav, openSession } from "./nav.svelte";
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
    let live = true;
    saved = []; savedError = "";
    void listPrompts().then(p => { if (live) saved = p.prompts ?? []; }, e => { if (live) savedError = errText(e); });
    return () => { live = false; };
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
  const filters = ["All", "Actions", "Settings", "Saved prompts"];
  let filter = $state("All");
  const category = (c: Command) => c.id.startsWith("prompt.saved.") ? "Saved prompts" :
    c.settingGroup || c.id === "settings.open" ? "Settings" : "Actions";
  const suggestions = $derived.by(() => {
    if (!nav.palette || prompts) return [];
    const all = [...commands.all, ...namedPrompts].filter(c => c.id !== "palette.open" && (filter === "All" || category(c) === filter));
    return paletteRows(all, query, recent, nav.view, filter);
  });
  const cmds = $derived(suggestions.map(r => r.command));
  const origin = $derived(nav.view === "terminals" ? terminals.tabs.find(t => t.id === terminals.active)?.title : "");
  const rows = $derived<({ kind: "cmd"; c: Command } | { kind: "note"; n: NoteView } | { kind: "hit"; h: Hit })[]>([
    ...cmds.map((c) => ({ kind: "cmd" as const, c })),
    ...notes.map((n) => ({ kind: "note" as const, n })),
    ...hits.map((h) => ({ kind: "hit" as const, h })),
  ]);

  const current = $derived(rows[active]);
  // A hit may hold only an excerpt. Keep the result available for retry,
  // and discard a late reply after the user moves on or closes search.
  let readingPrompt = $state(false), promptError = $state("");
  let promptRequest = 0;
  $effect(() => {
    void current;
    promptRequest++;
    readingPrompt = false;
    promptError = "";
  });

  async function editPrompt(h: Hit) {
    if (readingPrompt) return;
    const request = ++promptRequest;
    readingPrompt = true;
    promptError = "";
    try {
      const text = h.kind === "answer" ? h.prompt || h.text :
        fullPrompt(h, (await getSession(h.agent, h.session)).promptList);
      if (request !== promptRequest) return;
      nav.palette = false;
      await tick();
      nav.promptEditor = { id: "", text };
    } catch (e) {
      if (request === promptRequest) promptError = errText(e);
    } finally {
      if (request === promptRequest) readingPrompt = false;
    }
  }
  const selected = $derived(current?.kind === "cmd" ? current.c : undefined);
  const def = $derived(selected?.settingKey ? settings.def(selected.settingKey) : undefined);
  const source = $derived(def ? settings.source(def.key) : "");
  const action = $derived(def ? "Open setting" : selected && category(selected) === "Saved prompts" ? "Review prompt" :
    selected && category(selected) === "Actions" && selected.group !== "Go to" ? "Run command" : "Open");
  const icons: Record<string,string> = { "Go to":"overview", "Saved prompts":"sessions", "Work":"tasks", "Workspace":"folder", "Terminal":"terminals", "Terminals":"terminals", "Settings":"settings", "Knowledge":"brain" };
  function symbol(c: Command) {
    return c.settingKey ? groupIcons[settings.def(c.settingKey)?.group ?? ""] ?? "settings" : icons[c.group] ?? "commands";
  }
  function hover(e: MouseEvent, i: number) {
    if (e.movementX || e.movementY) active = i;
  }

  function setMode(search: boolean) {
    nav.paletteMode = search ? "prompts" : "commands";
    active = 0; input?.focus();
  }
  function selectFilter(index: number) {
    filter = filters[index]; active = 0; input?.focus();
  }

  // Whatever had focus before -- often a terminal -- gets it back when the
  // palette closes, or the next keystrokes go nowhere. A command that moves
  // focus itself (going to a view) keeps the focus it chose.
  let returnTo: HTMLElement | null = null;
  $effect(() => {
    if (nav.palette) {
      returnTo = document.activeElement as HTMLElement | null;
      query = ""; filter = "All"; active = 0; recent = untrack(() => [...commands.recent]);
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
  let pending = $state(false);
  $effect(() => {
    const q = query.trim(), mode = content;
    const mine = ++seq;
    hits = []; notes = []; failed = ""; pending = false;
    if (!nav.palette || !prompts || !q) return;
    pending = true;
    const t = setTimeout(async () => {
      const [messages, vault] = await Promise.allSettled([searchContent(q, "", 60, "", mode), searchNotes(q, 6)]);
      if (mine !== seq) return;
      const errors: string[] = [];
      if (messages.status === "fulfilled") hits = messages.value ?? [];
      else errors.push("Conversation search failed: " + errText(messages.reason));
      if (vault.status === "fulfilled") notes = vault.value ?? [];
      else errors.push("Note search failed: " + errText(vault.reason));
      failed = errors.join(" · ");
      pending = false;
    }, 60);
    return () => { clearTimeout(t); seq++; };
  });

  // Finish closing before dispatch. A new dialog needs the original control
  // as its return target and Voice typing reads the focused field directly.
  async function run(i: number) {
    const r = rows[i];
    if (!r) return;
    if (r.kind === "hit") { openSession(r.h.agent, r.h.session); return; }
    if (r.kind === "note") { nav.palette = false; nav.brainNote = r.n.path; nav.view = "brain"; return; }
    nav.palette = false;
    await tick();
    await runCommand(r.c);
  }

  // The rows change on every keystroke; the highlight starts at the top again.
  $effect(() => { void query; void filter; void prompts; void content; active = 0; if (list) list.scrollTop = 0; });

  function move(to: number) {
    active = Math.max(0, Math.min(to, rows.length - 1));
    scroll();
  }

  function key(e: KeyboardEvent) {
    if (e.isComposing) return;
    if (e.key === "Tab" && e.target !== input) {
      const box = input?.closest('[role="dialog"]');
      // At narrow widths the preview action stays mounted but cannot take focus.
      const items = [...(box?.querySelectorAll<HTMLElement>('button:not([tabindex="-1"]):not(:disabled),input') ?? [])]
        .filter(item => item.getClientRects().length > 0);
      if (items.length && e.target === items[e.shiftKey ? 0 : items.length - 1]) {
        e.preventDefault(); items[e.shiftKey ? items.length - 1 : 0].focus();
      }
    }
    if (e.key === "Escape") { nav.palette = false; e.preventDefault(); }
    else if (!prompts && e.altKey && /^[1-4]$/.test(e.key)) {
      e.preventDefault(); selectFilter(Number(e.key) - 1);
    }
    else if (e.key === "s" && e.ctrlKey && current?.kind === "hit") {
      e.preventDefault();
      if (!e.repeat) void editPrompt(current.h);
    }
    else if (e.key === "Tab" && e.target === input && !e.shiftKey && !e.ctrlKey && !e.altKey) { setMode(!prompts); e.preventDefault(); }
    else if (e.target !== input) return;
    else if (e.key === "ArrowDown" || (e.ctrlKey && (e.key === "j" || e.key === "n"))) { move(active + 1); e.preventDefault(); }
    else if (e.key === "ArrowUp" || (e.ctrlKey && (e.key === "k" || e.key === "p"))) { move(active - 1); e.preventDefault(); }
    else if (e.key === "PageDown" || e.key === "PageUp") { move(active + (e.key === "PageDown" ? 6 : -6)); e.preventDefault(); }
    else if (e.key === "Enter") { if (!e.repeat) void run(active); e.preventDefault(); }
  }

  function scroll() {
    void tick().then(() => list?.querySelector(`[data-row="${active}"]`)?.scrollIntoView({ block: "nearest" }));
  }

  function shortcut(id: string) {
    const bindings = keys.keysFor(id);
    if (!bindings.length) return "";
    return label(bindings.find(k => k.startsWith("leader ")) ?? bindings[0] ?? "").replace(" then ", " ");
  }

</script>

{#if nav.palette}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="scrim" onclick={() => (nav.palette = false)}>
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <div use:popup class="box popup-surface" role="dialog" aria-label={prompts ? "Search conversations" : "Commands"} aria-modal="true" tabindex="-1" onkeydown={key} onclick={(e) => e.stopPropagation()}>
      <header>
        <div class="modes">
          <button aria-pressed={!prompts} onclick={() => setMode(false)}><Icon name="commands"/> Commands</button>
          <button aria-pressed={prompts} onclick={() => setMode(true)}><Icon name="sessions"/> Conversations</button>
        </div>
        {#if origin}<span class="origin">{origin}</span>{/if}
        <button class="close" aria-label="Close" onclick={() => nav.palette = false}>Esc</button>
      </header>
      <div class="filters" aria-label={prompts ? "Search content" : "Filter commands"}>
        {#if prompts}
          {#each ["prompts", "answers", "both"] as mode}
            <button aria-pressed={content === mode} onclick={() => content = mode as SearchContent}>{mode === "both" ? "Both" : mode === "answers" ? "Answers" : "Prompts"}</button>
          {/each}
        {:else}
          {#each filters as f, i}
            <button aria-pressed={filter === f} title={`Alt + ${i+1}`} onclick={() => selectFilter(i)}>{f}</button>
          {/each}
        {/if}
      </div>
      <div class="search">
        <Icon name="search"/>
        <input bind:this={input} bind:value={query} aria-controls="palette-results" aria-describedby="palette-status"
          aria-label={prompts ? "Search conversations and notes" : "Find a command"}
          placeholder={prompts ? "Search conversations and notes…" : filter === "All" ? "Run a command…" : `Search ${filter.toLowerCase()}…`} spellcheck="false" />
        {#if query}<button aria-label="Clear search" onclick={() => { query = ""; input?.focus(); }}>×</button>{/if}
        <span class="count">{pending ? "…" : rows.length}</span>
      </div>
      <span id="palette-status" class="sr" aria-live="polite">
        {#if current}{active + 1} of {rows.length}. {selected?.label?.() ?? selected?.title ?? (current.kind === "note" ? current.n.title : current.kind === "hit" ? current.h.text : "")}{/if}
      </span>
      {#if !prompts && savedError}<p role="alert">Could not load saved prompts: {savedError}</p>{/if}
      {#if !prompts && filter !== "Actions" && (settings.schemaError || settings.loadError)}
        <p role="alert">Could not refresh settings. {settings.schemaError || settings.loadError}</p>
      {/if}
      {#if failed}<p role="alert">{failed}</p>{/if}
      {#if promptError}<p role="alert">Could not load the full prompt. Press Ctrl S to retry. {promptError}</p>{/if}
      <div class="results" class:empty={!rows.length}>
        <ul bind:this={list} id="palette-results" aria-label="Results">
          {#each cmds as c, i (c.id)}
            {#if i === 0 || suggestions[i].section !== suggestions[i-1].section}<li class="sect">{suggestions[i].section}</li>{/if}
            <li class:on={i === active} data-row={i}>
              <button class="entry" tabindex="-1" onfocus={() => active = i} onmousemove={e => hover(e, i)} onclick={() => run(i)}>
                <span class="glyph"><Icon name={symbol(c)} /></span>
                <span class="copy"><strong>{c.label?.() ?? c.title}</strong><small>{c.settingKey ? c.description : c.group}</small></span>
                {#if shortcut(c.id)}<kbd>{shortcut(c.id)}</kbd>{:else if c.status}<small>{c.status()}</small>{/if}
              </button>
            </li>
          {/each}
          {#if notes.length}<li class="sect">Notes in the vault</li>{/if}
          {#each notes as n, i (n.path)}
            <li class:on={i === active} data-row={i}>
              <button class="entry" tabindex="-1" onfocus={() => active = i} onmousemove={e => hover(e, i)} onclick={() => run(i)}>
                <span class="glyph"><Icon name="brain"/></span><span class="copy"><strong>{n.title}</strong><small>{n.path}</small></span>
              </button>
            </li>
          {/each}
          {#if hits.length}<li class="sect">Conversation matches</li>{/if}
          {#each hits as h, j (h.agent + h.session + h.at + j)}
            {@const i = notes.length + j}
            <li class:on={i === active} data-row={i}>
              <button class="entry" tabindex="-1" onfocus={() => active = i} onmousemove={e => hover(e, i)} onclick={() => run(i)}>
                <Dot agent={h.agent}/>
                <span class="copy"><strong>{h.kind === "answer" ? "Answer: " : ""}{h.text.split("\n")[0]}</strong>
                  {#if h.kind === "answer"}<small>To: {h.prompt || "Prompt unavailable"}</small>{/if}
                  <small>{h.title ? h.title + " · " : ""}{base(h.project)}</small>
                </span>
                <small>{h.live ? "Live" : asOf(h.at, now)}</small>
              </button>
              <FileReferences text={h.text} dir={h.project} />
            </li>
          {/each}
          {#if !rows.length}
            <li class="none" role="status">
              <Icon name="search"/>
              {#if pending}Searching conversations and notes…
              {:else if failed}Search incomplete
              {:else if prompts && !query.trim()}Type to search your conversations and notes.
              {:else if filter === "Saved prompts" && !query.trim()}No saved prompts available.
              {:else}No matches. Try a shorter search or another filter.{/if}
            </li>
          {/if}
        </ul>
        {#if current}
          {#key current}
          <aside aria-label="Selection details">
            {#if selected}
              <div class="category"><Icon name={symbol(selected)}/>{def ? `Settings / ${groupName(def.group)}` : selected.group}</div>
              <h2>{selected.label?.() ?? selected.title}</h2>
              {#if def}
                <p>{def.help ?? "Open this control in Settings."}</p>
                <dl>
                  <dt>Current</dt><dd>{formatValue(def, settings.get(def.key, def.default))}</dd>
                  <dt>Default</dt><dd>{formatValue(def, def.default)}</dd>
                  <dt>Source</dt><dd>{source === "toml" ? "config.toml" : source === "ui" ? "Saved here" : "Built-in"}</dd>
                </dl>
                <code>{def.toml && def.toml !== "-" ? def.toml : def.key}</code>
                {#if !settings.applies(def)}<p class="warning">{requirement(def, settings.defs)?.text}</p>{/if}
              {:else}
                <p>{selected.description ?? (selected.group === "Go to" ? "Open this view in the current workspace." : "")}</p>
                {#if selected.status}<p>{selected.status()}</p>{/if}
                {#if keys.keysFor(selected.id).length}
                  <div class="keys">{#each keys.keysFor(selected.id) as seq}<kbd>{label(seq)}</kbd>{/each}</div>
                {/if}
                {#if selected.id.startsWith("prompt.saved.")}
                  <p class="excerpt">{saved.find(p => "prompt.saved." + p.id === selected?.id)?.text}</p>
                {/if}
              {/if}
            {:else if current.kind === "note"}
              <div class="category"><Icon name="brain"/>Vault note</div>
              <h2>{current.n.title}</h2><code>{current.n.path}</code>
            {:else if current.kind === "hit"}
              <div class="category">{current.h.agent} · {current.h.kind === "answer" ? "Answer" : "Prompt"}</div>
              <h2>{current.h.title || base(current.h.project)}</h2><p class="excerpt">{current.h.text}</p>
            {/if}
            <button class="execute" onclick={() => run(active)}>{action}<kbd>Enter</kbd></button>
          </aside>
          {/key}
        {/if}
      </div>
      <footer>
        <span><kbd>↑</kbd><kbd>↓</kbd> Move</span>
        <span><kbd>Tab</kbd> {prompts ? "Commands" : "Conversations"}</span>
        {#if prompts && current?.kind === "hit"}<span><kbd>Ctrl S</kbd> {readingPrompt ? "Reading prompt…" : "Save prompt"}</span>
        {:else if !prompts}<span class="alt"><kbd>Alt 1–4</kbd> Filter</span>{/if}
        <span class="compact"><kbd>Enter</kbd> {action}</span>
      </footer>
    </div>
  </div>
{/if}
<style>
  .scrim {
    position: fixed; inset: 0; z-index: 50; display: grid; place-items: center;
    background: var(--scrim); padding: 0;
  }
  .box {
    position: relative; isolation: isolate; display: flex; flex-direction: column;
    width: min(calc(1020px * var(--ui-scale)), 96vw); height: min(calc(650px * var(--ui-scale)), 92dvh);
    min-width: 0; min-height: 0; overflow: hidden;
    border-radius: var(--r-xl); border: 1px solid var(--border-dialog);
    background: var(--surface-dialog); box-shadow: var(--shadow-dialog); color: var(--text);
  }
  button { font: inherit; cursor: pointer; padding: 0; color: inherit; background: none; border: none; border-radius: var(--r-md); }
  button:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  button:hover { color: var(--accent); }
  header, .modes, .modes button, .search, .filters, .entry, .category, .keys, .execute, footer, footer span {
    display: flex; align-items: center; gap: var(--sp-4);
  }
  header, .filters, footer { flex: none; padding: var(--sp-6) var(--sp-10); }
  header { gap: var(--sp-8); }
  .modes { gap: var(--sp-10); min-width: 0; }
  .modes button { font-size: var(--fs-md); font-weight: 550; padding-block: var(--sp-3); color: var(--text-dim); }
  .modes button[aria-pressed=true], .modes button:hover, .search :global(svg), .category, .on .glyph { color: var(--accent); }
  .origin { color: var(--text-faint); font-size: var(--fs-sm); }
  .close, kbd { font: var(--fs-xs) var(--mono); padding: var(--sp-1) var(--sp-3); border: 1px solid var(--control-border); border-bottom-width: 2px; border-radius: var(--r-sm); color: var(--text-keycap); background: var(--bg-panel); }
  .close { margin-left: auto; padding: var(--sp-2) var(--sp-4); }
  .search { margin: 0 var(--sp-10); background: var(--bg-input); border: 1px solid var(--control-border); border-radius: var(--r-lg); padding: var(--sp-2) var(--sp-7); gap: var(--sp-6); flex: none; }
  .search:focus-within { border-color: var(--accent); box-shadow: var(--shadow-selected-tile); }
  .search input { border: 0; flex: 1; min-width: 0; padding: var(--sp-5) 0; background: transparent; color: var(--text); font: var(--fs-lg) var(--font); outline: none; box-shadow: none; }
  .count { font: var(--fs-xs) var(--mono); color: var(--text-dim); }
  .search button { font-size: var(--fs-lg); padding: 0 var(--sp-3); }
  .filters { order: 1; overflow: auto; scrollbar-width: thin; }
  .filters button { font-size: var(--fs-sm); color: var(--text-dim); padding: var(--sp-3) var(--sp-6); white-space: nowrap; }
  .filters button[aria-pressed=true] { background: var(--accent-soft); color: var(--accent); }
  .filters button:hover { background: var(--bg-hover); }
  .results { order: 2; display: grid; grid-template-columns: minmax(0, 1.55fr) minmax(0, 1fr); border-block: 1px solid var(--control-border); flex: 1; min-height: 0; }
  .results.empty { grid-template-columns: minmax(0,1fr); }
  ul { list-style: none; overflow: auto; margin: 0; min-width: 0; padding: var(--sp-4); scroll-padding: var(--sp-4); }
  .sect { color: var(--text-faint); font-size: var(--fs-xs); letter-spacing: .08em; text-transform: uppercase; font-weight: 600; padding: var(--sp-5) var(--sp-6) var(--sp-3); }
  .entry { width: 100%; text-align: left; padding: var(--sp-5) var(--sp-6); gap: var(--sp-6); }
  .glyph { padding: var(--sp-4); display: grid; place-items: center; border-radius: var(--r-md); color: var(--text-dim); background: var(--control-surface); border: 1px solid var(--border-soft); flex: none; }
  .on .entry { background: var(--surface-menu-selected); box-shadow: var(--shadow-menu-selected); color: var(--text); }
  .copy { flex: 1; min-width: 0; display: grid; gap: var(--sp-1); }
  .origin, strong, small, .entry kbd { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
  strong { font-size: var(--fs-md); font-weight: 520; }
  small { color: var(--text-dim); font-size: var(--fs-xs); }
  .entry kbd { max-width: 38%; }
  aside { overflow: auto; background: var(--control-surface); padding: var(--sp-12); border-left: 1px solid var(--control-border); display: flex; flex-direction: column; gap: var(--sp-8); overflow-wrap: anywhere; }
  aside > * { flex: none; }
  .category { font-size: var(--fs-sm); }
  h2 { margin: 0; font-size: var(--fs-dialog-title); font-weight: 600; line-height: 1.3; }
  p { color: var(--text-dim); font-size: var(--fs-md); line-height: 1.55; margin: 0; }
  p:empty { display: none; }
  .excerpt { white-space: pre-wrap; }
  .warning, p[role=alert] { color: var(--warn); }
  p[role=alert] { margin: var(--sp-3) var(--sp-10); font-size: var(--fs-sm); max-height: 12vh; overflow: auto; overflow-wrap: anywhere; }
  .keys { flex-wrap: wrap; }
  dl { display: grid; grid-template-columns: auto 1fr; gap: var(--sp-5); border-block: 1px solid var(--border-soft); margin: 0; padding-block: var(--sp-7); font-size: var(--fs-sm); }
  dt, code { color: var(--text-dim); }
  code { font: var(--fs-sm) var(--mono); }
  dd { margin: 0; text-align: right; }
  .execute { justify-content: space-between; margin-top: auto; color: var(--accent); background: var(--accent-soft); padding: var(--sp-6) var(--sp-7); font-size: var(--fs-md); font-weight: 550; }
  .execute:hover { outline: 1px solid var(--accent); }
  .none { height: 100%; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: var(--sp-8); font-size: var(--fs-md); color: var(--text-dim); }
  footer { order: 3; gap: var(--sp-10); color: var(--text-dim); font-size: var(--fs-xs); flex-wrap: wrap; }
  footer span { gap: var(--sp-3); }
  .compact { display: none; }
  .sr { position: absolute; width: 1px; height: 1px; clip-path: inset(50%); overflow: hidden; }
  @media (max-width: 820px), (max-height: 470px) {
    .results { grid-template-columns: minmax(0,1fr); }
    aside, .alt, .origin { display: none; }
    .compact { display: flex; }
    .box { height: 95dvh; }
    header, .filters, footer { padding: var(--sp-3) var(--sp-5); gap: var(--sp-3); }
    .search { margin: 0 var(--sp-5); }
    .modes { gap: var(--sp-5); overflow-x: auto; }
    .modes button { font-size: var(--fs-sm); }
    .entry { padding: var(--sp-4); gap: var(--sp-4); }
    .filters button { padding: var(--sp-2) var(--sp-4); }
  }
  @media (max-width: 530px), (max-height: 430px) {
    .filters { flex-wrap: wrap; gap: var(--sp-1); }
    .filters button { font-size: var(--fs-xs); padding: var(--sp-2) var(--sp-3); }
    .glyph, .entry kbd, .modes :global(svg), .count, footer span:not(.compact) { display: none; }
    .search input { font-size: var(--fs-md); padding-block: var(--sp-3); }
    .sect { padding-block: var(--sp-2); }
  }
</style>

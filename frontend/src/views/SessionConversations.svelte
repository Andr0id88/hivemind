<script lang="ts">
  import ReadFailure from "../lib/ui/ReadFailure.svelte";
  let retryReads = $state(0), actionError = $state("");
  import FileReferences from "../lib/FileReferences.svelte";
  import { project } from "../lib/project.svelte";
  import EmptyState from "../lib/ui/EmptyState.svelte";
  import { AGENTS } from "../lib/agents";
  import { listSessions, searchContent, type SearchContent, favouriteSession, type Hit, type SessionRow } from "../lib/api/overview";
  import { visibleSessions } from "../lib/sessionlist";
  import ViewHeader from "../lib/ui/ViewHeader.svelte";
  import AgentIcon from "../lib/ui/AgentIcon.svelte";
  import { asOf, base, plural } from "../lib/format";
  import { errText } from "../lib/api/rpc";
  import Notice from "../lib/ui/Notice.svelte";
  import { fresh } from "../lib/fresh.svelte";
  import { nav } from "../lib/nav.svelte";
  import SessionPreview from "../lib/SessionPreview.svelte";

  let { now, embedded = false }: { now: number; embedded?: boolean } = $props();

  const filters = nav.sessionFilters;
  let sessions = $state<SessionRow[]>([]);
  let hits = $state<Hit[]>([]);
  let highlight = $state("");
  let loaded = $state(false);
  let error = $state("");
  let input: HTMLInputElement | undefined = $state();
  const listed = $derived(visibleSessions(sessions, "", filters.showShort));
  let listEl: HTMLUListElement | undefined = $state();

  // A favourite stays at the top of every session list (f on a row, or its star).
  async function fav(s: SessionRow) {
    const mine=seq, scope=project.dir, agent=filters.agent;
    try {
      await favouriteSession(s.agent, s.id, !s.fav);
      const next=(await listSessions(agent,300,scope))??[];
      if(mine!==seq||scope!==project.dir||agent!==filters.agent)return;
      sessions=next;
      queueMicrotask(() => listEl?.querySelector<HTMLElement>(`[data-key="${CSS.escape(s.agent + "/" + s.id)}"]`)?.focus());
    } catch (e) { if(mine===seq)actionError = errText(e); }
  }
  function favKey(e: KeyboardEvent) {
    if (e.key.toLowerCase() !== "f" || e.altKey || e.metaKey || (e.shiftKey && !e.ctrlKey)) return;
    const k = (e.target as HTMLElement).closest<HTMLElement>("[data-key]")?.dataset.key;
    const s = k && sessions.find((x) => x.agent + "/" + x.id === k);
    if (!s) return;
    e.preventDefault(); e.stopPropagation();
    void fav(s);
  }

  const agents = [{ id: "", name: "All" }, ...AGENTS];

  // Debounced: every keystroke asks the backend, but only the last answer
  // is drawn.
  let seq = 0;
  $effect(() => {
    const [q, a, scope, mode] = [filters.query, filters.agent, project.dir, filters.content];
    void retryReads; void fresh.rev; // and again when a scan read something new
    const mine = ++seq;
    loaded = false;
    const t = setTimeout(async () => {
      try {
        if (q.trim() === "") {
          const r = (await listSessions(a, 300, scope)) ?? [];
          if (mine === seq) { sessions = r; hits = []; }
        } else {
          const r = (await searchContent(q, a, 150, scope, mode)) ?? [];
          if (mine === seq) hits = r;
        }
        if (mine === seq) { error = ""; loaded = true; }
      } catch (e) {
        // Results from the previous query or filter would read as this one's.
        if (mine === seq) { error = errText(e); loaded = true; sessions = []; hits = []; }
      }
    }, 80);
    return () => clearTimeout(t);
  });

  let lastScope = project.dir;
  $effect(() => { const scope = project.dir; if (scope !== lastScope) { lastScope = scope; nav.session = null; sessions = []; hits = []; } });
  $effect(() => {
    if (!nav.session && loaded && !filters.query.trim() && listed.rows[0]) {
      select(listed.rows[0].agent, listed.rows[0].id);
    }
  });

  function filterAgent(id: string) {
    filters.agent = id;
    if (id && nav.session?.agent !== id) {
      // Never leave another agent's Resume action beside the filtered list.
      loaded = false;
      sessions = []; hits = []; nav.session = null;
    }
  }

  function select(a: string, id: string, text = "") {
    nav.session = { agent: a, id };
    highlight = text;
  }

  function isSel(a: string, id: string) {
    return nav.session?.agent === a && nav.session?.id === id;
  }
</script>

<div class="sessions-view">
{#if !embedded}<div class="sessions-header"><ViewHeader title="Sessions" sub="Find, read and resume your agent conversations." help="Search prompts and final answers with fuzzy words, 'exact, ^prefix or !not. Use J/K to move through sessions and Enter to select one; the session panel contains resume and handoff actions." /></div>{/if}
<div class="split">
  <div class="list">
    <div class="bar">
      <div class="collection-head"><div><h2>Conversations</h2><p>Find the thinking behind the work.</p></div><span>{loaded && !error ? (filters.query.trim() ? plural(hits.length, "match", "matches") : plural(listed.rows.length, "session")) : error ? "Unavailable" : "Reading…"}</span></div>
      <div class="search-field"><input aria-label="Search conversations" data-filter bind:this={input} bind:value={filters.query} placeholder="Search conversations… fuzzy, 'exact, ^prefix, !not" spellcheck="false" />{#if filters.query}<button class="clear" onclick={()=>{filters.query="";input?.focus();}} aria-label="Clear conversation search">×</button>{/if}</div>
      <div class="chips" aria-label="Search content">
 {#each ["prompts", "answers", "both"] as mode}<button aria-pressed={filters.content === mode} onclick={() => filters.content = mode as SearchContent}>{mode === "both" ? "Both" : mode === "answers" ? "Answers" : "Prompts"}</button>{/each}
 </div>
 <div class="chips" aria-label="Filter by agent">
        {#each agents as a (a.id)}
          <button aria-pressed={filters.agent === a.id} class:on={filters.agent === a.id} onclick={() => filterAgent(a.id)}>
            {#if a.id}<AgentIcon agent={a.id} />{/if}{a.name}
          </button>
        {/each}
      </div>
      <label class="short"><input type="checkbox" bind:checked={filters.showShort} /> Include short and automated{#if listed.hidden} ({listed.hidden} hidden){/if}</label>
    </div>

    {#if actionError}<Notice>{actionError}</Notice>{/if}
    {#if error}<div class="lerr"><ReadFailure what={filters.query ? "session search" : "sessions"} {error} retry={()=>{retryReads++;}} /></div>{/if}
    <ul data-list aria-label="Sessions" bind:this={listEl}>
      {#if !loaded && filters.query.trim()}
        <li class="none" role="status">Searching conversations…</li>
      {:else if filters.query.trim() === ""}
        {#each listed.rows as s (s.agent + s.id)}
          <li class="row">
            <button data-item data-key={s.agent + "/" + s.id} class:sel={isSel(s.agent, s.id)} onclick={() => select(s.agent, s.id)} onkeydown={favKey}>
              <span class="c"><AgentIcon agent={s.agent} framed /></span>
              <div class="body">
                <div class="t">{#if s.fav}<span class="star" aria-label="Favourite">★</span> {/if}{s.title || "(untitled)"}</div>
                <div class="m" title={s.project}>{base(s.project)} · {plural(s.prompts, "prompt")}</div>
              </div>
              <span class="when" class:live={!!s.live}>{s.live ? (s.live.pane ? "● tmux" : "● running") : asOf(s.last, now)}</span>
            </button>
            <button type="button" class="favbtn" class:on={s.fav} tabindex="-1" aria-pressed={!!s.fav} title={s.fav ? "Favourite: always at the top (f)" : "Make a favourite (f)"} onclick={() => fav(s)}>{s.fav ? "★" : "☆"}</button>
          </li>
        {:else}
          <li class="none">{#if error}{:else if loaded}{#if filters.agent}<EmptyState compact title="No sessions from this agent" description="Try another agent or browse every conversation." action="Show all agents" onaction={() => (filters.agent = "")} />{:else}<EmptyState compact title="Start your first conversation" description="Sessions from your agents appear here automatically." action="New terminal" command="terminal.new" primary onaction={() => (nav.newTerminal = true)} />{/if}{:else}Reading sessions…{/if}</li>
        {/each}
      {:else}
        {#each hits as h, i (h.agent + h.session + h.at + i)}
          <li>
            <button data-item class:sel={isSel(h.agent, h.session)} onclick={() => select(h.agent, h.session, h.text)}>
              <span class="c"><AgentIcon agent={h.agent} framed /></span>
              <div class="body">
                <div class="m">{h.kind === "answer" ? "Answer" : "Prompt"}</div><div class="t prompt">{h.text}</div>{#if h.kind === "answer"}<div class="m">To: {h.prompt || "Prompt unavailable"}</div>{/if}
                <div class="m">{h.title || base(h.project)} · {base(h.project)}</div>
              </div>
              <span class="when" class:live={!!h.live}>{h.live ? "● live" : asOf(h.at, now)}</span>
            </button>
            <FileReferences text={h.text} dir={h.project} />
          </li>
        {:else}
          <li class="none">{#if !error}<EmptyState compact title="No matching messages" description="Try fewer words, or clear the search and agent filter." action="Clear filters" onaction={() => { filters.query = ""; filters.agent = ""; input?.focus(); }} />{/if}</li>
        {/each}
      {/if}
    </ul>
  </div>

  <div class="detail" class:empty={!nav.session}>
    {#if nav.session}
      <SessionPreview agent={nav.session.agent} id={nav.session.id} {now} {highlight} />
    {:else}
      <EmptyState title="Your conversation, in detail" description="Choose a session to read its prompts, inspect file changes or continue with an agent." action="Find a session" command="view.filter" onaction={() => input?.focus()} />
    {/if}
  </div>
</div>

</div>

<style>
  .sessions-view { display:flex; flex-direction:column; min-width:0; min-height:0; flex:1; container-type:inline-size; }
  .collection-head{display:flex;align-items:start;justify-content:space-between;gap:var(--sp-4)}
  h2{margin:0;font-size:var(--fs-sm);font-weight:600}
  .collection-head p{margin:var(--sp-2) 0 0;color:var(--text-faint);font-size:var(--fs-xs)}
  .collection-head>span{font:var(--fs-xs) var(--mono);color:var(--text-dim);white-space:nowrap}
  .search-field{display:flex;gap:var(--sp-2);align-items:center}.search-field>input{width:100%}.clear{flex:none;padding:var(--sp-2) var(--sp-3);background:var(--surface-button);color:var(--text-dim);border:1px solid var(--border);border-radius:var(--r-md);cursor:pointer}.clear:focus-visible{outline:2px solid var(--accent)}
  .chips :global(.agent-icon){width:calc(14px * var(--ui-scale));height:calc(14px * var(--ui-scale))}
  .star { color: var(--accent); }
  li.row { display: flex; align-items: center; }
  li.row > button[data-item] { flex: 1; min-width: 0; }
  .favbtn { all: unset; cursor: pointer; padding: 0 var(--sp-3); color: var(--text-faint); opacity: 0; }
  li.row:hover .favbtn, li.row:focus-within .favbtn, .favbtn.on { opacity: 1; }
  .favbtn.on { color: var(--accent); }
  .short { display: inline-flex; align-items: center; gap: var(--sp-2); color: var(--text-faint); font-size: var(--fs-xs); margin-right: var(--sp-4); }
  .sessions-header { flex: none; padding: var(--sp-12) var(--sp-12) 0; }
  /* In a narrow i3 tile the list gives up width before the preview does. */
  .split { min-width:0; flex: 1; display: grid; grid-template-columns: minmax(calc(240px * var(--ui-scale)), min(calc(440px * var(--ui-scale)), 42%)) minmax(0, 1fr); min-height: 0; gap:var(--sp-6); padding:var(--sp-6) var(--sp-12) var(--sp-12); }
  .list { min-width:0; display: flex; flex-direction: column; min-height: 0; border:1px solid var(--border-soft); border-radius:var(--r-lg); background:var(--surface-panel); overflow:hidden; }
  .bar { padding: var(--sp-6); border-bottom: 1px solid var(--border-soft); display: flex; flex-direction: column; gap: var(--sp-4); }
  input { min-width:0; font-size: var(--fs-md); padding: var(--sp-3) var(--sp-5); }
  .chips { display: flex; gap: var(--sp-3); flex-wrap: wrap; }
  .chips button { font: inherit; font-size: var(--fs-xs); color: var(--text-dim); background: transparent; border: 1px solid var(--border-soft); border-radius: var(--r-pill); padding: var(--sp-1) var(--sp-4); cursor: pointer; display: flex; gap: var(--sp-2); align-items: center; }
  .chips button[aria-pressed="true"], .chips button.on { background: var(--bg-active); color: var(--text); border-color: var(--border); }
  ul { list-style: none; margin: 0; padding: var(--sp-2) var(--sp-3); overflow-y: auto; flex: 1; }
  li.none { color: var(--text-faint); padding: var(--sp-6); }
  li button { all: unset; box-sizing: border-box; width: 100%; cursor: pointer; padding: var(--sp-5) var(--sp-4); border-radius: var(--r-md);
    display: grid; grid-template-columns: calc(28px * var(--ui-scale)) minmax(0, 1fr) auto; gap: var(--sp-4); align-items: start; border:1px solid transparent; }
  li button:hover { background: var(--bg-hover); }
  li button.sel { background: var(--surface-selected); box-shadow: var(--shadow-selected); }
  li button:focus-visible { outline: 2px solid var(--accent); }
  .c { display: flex; padding-top: var(--sp-2); }
  .body { min-width: 0; }
  .t { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .t.prompt { white-space: normal; display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; color: var(--text-dim); }
  .m { color: var(--text-faint); font-size: var(--fs-xs); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .when { color: var(--text-faint); font-size: var(--fs-xs); white-space: nowrap; }
  .when.live { color: var(--ok); }
  .lerr { padding: var(--sp-4) var(--sp-6) 0; }
  .detail { min-width: 0; min-height: 0; background: var(--surface-panel); border:1px solid var(--border-soft); border-radius:var(--r-lg); overflow:hidden; }
  .detail.empty { background: transparent; }
  @container (max-width: 800px) {
    .sessions-header { padding:var(--sp-6) var(--sp-6) 0; }
    .split { display:flex; flex-direction:column; overflow-y:auto; padding:var(--sp-6); }
    .list { flex:none; border-right:0; border-bottom:1px solid var(--border-soft); }
    ul { max-height:35vh; flex:none; }
    .detail { flex:none; min-height:25vh; }
    .when { display:none; }
    li button { grid-template-columns:calc(28px * var(--ui-scale)) minmax(0,1fr); }
  }
</style>

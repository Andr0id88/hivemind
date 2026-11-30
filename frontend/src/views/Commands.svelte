<script lang="ts">
  import Select from '../lib/ui/Select.svelte';
  import ReadFailure from "../lib/ui/ReadFailure.svelte";
  let retryReads = $state(0);
  import OpenFile from "../lib/OpenFile.svelte";
  import FileReferences from "../lib/FileReferences.svelte";
  import { project } from "../lib/project.svelte";
  import EmptyState from "../lib/ui/EmptyState.svelte";
  // Activity: what the agents ran and which files they changed, where, and
  // what to look at. Every shell command and file write from their
  // transcripts, masked, with a period, project and status to narrow it,
  // and a row shown in full beside the list with what happened around it.
  // Read from the local cache only.
  import { onMount, untrack } from "svelte";
  import { AGENTS, agentName } from "../lib/agents";
  import { searchCommands, type CommandQuery, type CommandResults, type CommandRow } from "../lib/api/commands";
  import { fileWriters, recentDirs, type Writer } from "../lib/api/overview";
  import { errText } from "../lib/api/rpc";
  import { asked, newAbove, projectOf, since, total as totalOf, type Shown } from "../lib/cmdview";
  import { tail } from "../lib/format";
  import { commands } from "../lib/keys/commands.svelte";
  import { nav, note, openSession } from "../lib/nav.svelte";
  import { single } from "../lib/single";
  import Badge from "../lib/ui/Badge.svelte";
  import Button from "../lib/ui/Button.svelte";
  import AgentIcon from "../lib/ui/AgentIcon.svelte";
  import Notice from "../lib/ui/Notice.svelte";
  import Page from "../lib/ui/Page.svelte";
  import Placeholder from "../lib/ui/Placeholder.svelte";
  import Segmented from "../lib/ui/Segmented.svelte";

  let {embedded = false}:{embedded?:boolean}=$props();
  const PAGE = 200;
  const f = nav.commands;
  let lastScope = project.dir;
  if (project.dir) f.dir = project.dir;
  $effect(() => { const scope = project.dir; if (scope !== lastScope) { lastScope = scope; f.dir = scope; f.session = ""; sel = null; } });

  let res = $state<CommandResults | null>(null);
  let rows = $state<CommandRow[]>([]);
  let error = $state("");
  let more = $state(false); // a page past the first is shown
  let incoming = $state<CommandRow[] | null>(null); // a refresh held back: the list is in use
  let sel = $state<CommandRow | null>(null);
  let around = $state<CommandRow[] | null>(null);
  let dirs = $state<string[]>([]);
  let listEl = $state<HTMLElement>();
  let gen = 0;
  let asking = $state(false); // this query's answer is on its way: what shows is the last one's

  const id = (r: CommandRow) => `${r.agent}\u0000${r.kind}\u0000${r.key}`;
  const query = (): CommandQuery => ({ text: f.text, terms: null, agent: f.agent, risky: false, limit: PAGE,
    since: since(f.period, Date.now()), dir: f.dir, session: f.session, ...asked(f.status) });

  // A new query: a new generation at once, so an answer still on its way
  // for the old one is dropped, never drawn under the new one.
  $effect(() => {
    void [f.text, f.agent, f.status, f.period, f.dir, f.session, retryReads];
    const mine = ++gen;
    untrack(() => { incoming = null; asking = true; });
    const timer = setTimeout(async () => {
      try {
        const r = await searchCommands(query());
        if (mine !== gen) return;
        res = r; rows = r.rows ?? []; more = false; error = "";
      } catch (e) { if (mine === gen) { error = errText(e); res = null; rows = []; } }
      finally { if (mine === gen) asking = false; }
    }, 200);
    return () => clearTimeout(timer);
  });

  // Now and then, the newest page again. While a row has the keyboard or
  // older pages are shown, it waits behind "N new" instead of moving the
  // list under you.
  onMount(() => {
    // Directory suggestions are optional: the editable directory filter remains usable.
    recentDirs().then((d) => (dirs = d), () => {});
    const t = setInterval(async () => {
      const mine = gen;
      try {
        const r = await searchCommands(query());
        if (mine !== gen || !res) return;
        error = "";
        const fresh = r.rows ?? [];
        const inUse = more || !!listEl?.contains(document.activeElement);
        if (inUse) { incoming = newAbove(rows, fresh) ? fresh : null; res = { ...res, counts: r.counts }; }
        else { res = r; rows = fresh; incoming = null; }
      } catch(e) { if (mine === gen) error = errText(e); /* Retain the selected rows with a visible stale-data warning. */ }
    }, 20000);
    return () => clearInterval(t);
  });

  function showIncoming() {
    if (!incoming) return;
    rows = incoming; incoming = null; more = false;
    listEl?.scrollIntoView({ block: "start" });
  }

  let loading = $state(false);
  const loadMore = single(async () => {
    const last = rows[rows.length - 1];
    if (!last) return;
    const mine = gen;
    try {
      const r = await searchCommands({ ...query(), before: { at: last.at, agent: last.agent, kind: last.kind, key: last.key } });
      if (mine === gen) { rows = [...rows, ...(r.rows ?? [])]; more = true; }
    } catch (e) { if (mine === gen) error = errText(e); }
  }, (v) => (loading = v));

  // The row shown in full, what happened just before and after it in its
  // session, and for a file, every session that wrote it.
  let writers = $state<Writer[] | null>(null);
  let writersError=$state(""), aroundError=$state(""), retryDetail=$state(0);
  $effect(() => {
    const s = sel; void retryDetail;
    let active=true;
    around = null; writers = null; aroundError=""; writersError="";
    if (!s) return;
    if (s.kind === "w") fileWriters(s.text).then((w) => { if (active && sel === s) writers = w ?? []; }, (e) => { if (active && sel === s) writersError = errText(e); });
    searchCommands({ text: "", terms: null, agent: s.agent, risky: false, limit: 2000, session: s.session, since: since("all", 0), writes: true }).then((r) => {
      if (!active || sel !== s) return;
      const all = r.rows ?? [];
      const i = all.findIndex((x) => id(x) === id(s));
      around = i < 0 ? [] : all.slice(Math.max(0, i - 5), i + 6);
    }, (e) => { if (active && sel === s) aroundError = errText(e); });
    return ()=>{active=false;};
  });

  const total = $derived(res ? totalOf(f.status, res.counts) : 0);
  const when = (iso: string) => {
    const d = new Date(iso);
    return `${d.toLocaleDateString([], { day: "numeric", month: "short" })} ${d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", hourCycle: "h23" })}`;
  };
  const clock = (iso: string) => new Date(iso).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit", hourCycle: "h23" });
  const glyph = (r: CommandRow) => (r.kind === "w" ? "✎" : r.blocked ? "⊘" : r.failed == null ? "" : r.failed ? (r.exit != null && r.exit > 0 ? `✗ ${r.exit}` : "✗") : "✓");
  const said = (r: CommandRow) => (r.kind === "w" ? "file written" : r.blocked ? "never ran" : r.failed == null ? "outcome not known" : r.failed ? `failed${r.exit != null ? `, exit ${r.exit}` : ""}` : "succeeded");

  // y, o, d and s act on the row with the keyboard, or else the one shown.
  function current(): CommandRow | null {
    const el = document.activeElement as HTMLElement | null;
    const i = el && listEl?.contains(el) ? Number(el.dataset.i) : NaN;
    return Number.isInteger(i) ? rows[i] ?? sel : sel;
  }
  async function copy(r: CommandRow | null) {
    if (!r) return;
    try { await navigator.clipboard.writeText(r.text); note(r.kind === "w" ? "Path copied" : "Command copied, as masked here"); } catch { note(r.text, 6000); }
  }
  const open = (r: CommandRow | null) => { if (r) openSession(r.agent, r.session, r.at); };
  // A command's directory is where it ran; a file's, the project it is in.
  const where = (r: CommandRow) => (r.kind === "w" ? projectOf(r.text, dirs) : r.dir);
  const toDir = (r: CommandRow | null) => { const d = r && where(r); if (d) { f.dir = d; note(`Only ${tail(d, 40)}`); } };
  const toSession = (r: CommandRow | null) => { if (r) { f.session = r.session; f.agent = r.agent; f.period = "all"; note("Only this session"); } };
  $effect(() => untrack(() => commands.add(
    { id: "commands.copy", title: "Copy the command or path", group: "Activity", run: () => copy(current()) },
    { id: "commands.session", title: "Open it in its session's timeline", group: "Activity", run: () => open(current()) },
    { id: "commands.dir", title: "Only activity in its directory", group: "Activity", run: () => toDir(current()) },
    { id: "commands.only-session", title: "Only activity from its session", group: "Activity", run: () => toSession(current()) },
  )));

  const statuses: { value: Shown; label: string }[] = [
    { value: "", label: "All" }, { value: "commands", label: "Commands" }, { value: "failed", label: "Failed" },
    { value: "blocked", label: "Never ran" }, { value: "risky", label: "Risky" }, { value: "writes", label: "Files changed" },
  ];
  function clearFilters() { project.dir = ""; f.text = ""; f.agent = ""; f.status = ""; f.dir = ""; f.session = ""; f.period = "all"; sel = null; }
  const dirOptions = $derived(f.dir && !dirs.includes(f.dir) ? [f.dir, ...dirs] : dirs);
</script>

<Page {embedded} title="Activity" sub="Commands and file changes across your agents." help="What your agents ran and which files they changed, where, and how it ended. Enter shows a row in full with what happened around it. Secrets are masked, and nothing leaves this machine.">
  <div class="activity-heading"><div><h2>Recorded activity</h2><p>Trace commands, outcomes and file changes back to their conversation.</p></div><span>Local history</span></div>
  <div class="filters">
  <div class="bar">
    <input class="q" bind:value={f.text} placeholder="kubectl delete, &quot;git push&quot;, main.go…" aria-label="Search commands and files" spellcheck="false" data-filter />
    <Segmented label="Period" bind:value={f.period} options={[{ value: "today", label: "Today" }, { value: "7d", label: "7 days" }, { value: "30d", label: "30 days" }, { value: "all", label: "All" }]} />
  </div>
  <div class="bar">
    <div class="chips" role="group" aria-label="Agent">
      <button class:on={f.agent === ""} aria-pressed={f.agent === ""} onclick={() => (f.agent = "")}>All agents</button>
      {#each AGENTS as a (a.id)}<button class:on={f.agent === a.id} aria-pressed={f.agent === a.id} onclick={() => (f.agent = f.agent === a.id ? "" : a.id)}><AgentIcon agent={a.id} /> {a.name}</button>{/each}
    </div>
    <Select class="dir" bind:value={f.dir} onchange={() => (project.dir = f.dir)} aria-label="Project" options={[{value: "", label: "All projects"}, ...(dirOptions).map(d => ({value: d, label: String(tail(d, 48))}))]} />
    {#if f.session}<button class="pill" onclick={() => (f.session = "")} title="Show every session again">Session {f.session.slice(0, 8)} <span aria-hidden="true">×</span></button>{/if}
  </div>

  </div>
  <div class="sum" class:asking role="group" aria-label="Status" aria-busy={asking}>
    {#each statuses as s (s.value)}
      <button class="stat {s.value}" class:on={f.status === s.value} aria-pressed={f.status === s.value} onclick={() => (f.status = s.value)}>
        <span>{s.label}</span><span class="n">{res ? totalOf(s.value, res.counts) : "–"}</span>
      </button>
    {/each}
    {#if asking && res}<span class="reading" role="status">Reading…</span>{/if}
  </div>
  {#if res && f.status === "risky"}
    <details class="pats">
      <summary>Risky means a match for {res.own ? "your [commands] risky patterns in config.toml" : "the built-in patterns: rm -rf, kubectl writes, git push --force, sudo, helm and talosctl changes…"}. A heuristic, not a proof of safety.</summary>
      <ul class="mono">{#each res.patterns ?? [] as p}<li>{p}</li>{/each}</ul>
      {#if !res.own}<p>Set <span class="mono">risky = ['…']</span> under <span class="mono">[commands]</span> in config.toml to use your own instead.</p>{/if}
    </details>
  {/if}
  {#if error}<ReadFailure what="activity" {error} retry={()=>{retryReads++;}} retained={!!res} />{/if}

  <div class="split" class:open={!!sel}>
    <div class="col">
      {#if incoming}<button class="incoming" onclick={showIncoming}>{newAbove(rows, incoming)} new · show</button>{/if}
      {#if !res}
        {#if !error}<Placeholder>Reading the activity…</Placeholder>{/if}
      {:else if !rows.length}
        <EmptyState title={f.text || f.agent || f.status || f.dir || f.session ? "No matching activity" : "No activity in this period"} description="Commands and file writes appear here as agents work. Broaden the filters to search your complete history." action="Show all activity" onaction={clearFilters} />
      {:else}
        <ol class="list" class:asking data-list aria-label="Activity" aria-busy={asking} bind:this={listEl}>
          {#each rows as r, i (id(r))}
            <li class:risky={!!r.risky} class:failed={!!r.failed} class:blocked={r.blocked} class:write={r.kind === "w"}>
              <button class="row" class:sel={sel && id(sel) === id(r)} data-item data-i={i} onclick={() => (sel = r)} title={r.text}>
                <span class="t">{when(r.at)}</span>
                <span class="a"><AgentIcon agent={r.agent} /> {agentName(r.agent)}</span>
                <span class="d mono" title={where(r)}>{tail(where(r), 30)}</span>
                <span class="s" aria-label={said(r)}>{glyph(r)}</span>
                {#if r.kind === "w"}
                  <span class="c mono">{r.text.slice(where(r).length + 1) || r.text} <span class="tool">{r.tool}</span></span>
                {:else}
                  <span class="c mono"><span class="prompt" aria-hidden="true">&gt;</span> {r.text}</span>
                {/if}
                {#if r.risky}<Badge tone="warn" title={r.risky}>risky</Badge>{/if}
              </button>
            </li>
          {/each}
        </ol>
        <div class="foot">
          <span>{rows.length < total ? `${rows.length} of ${total}` : rows.length} {f.status === "writes" ? (total === 1 ? "file write" : "file writes") : f.status === "" ? (total === 1 ? "row" : "rows") : total === 1 ? "command" : "commands"}</span>
          {#if rows.length < total}<Button size="sm" onclick={loadMore} disabled={loading}>{loading ? "Loading…" : "Load more"}</Button>{/if}
        </div>
      {/if}
    </div>

    {#if sel}
      <aside class="detail" aria-label={sel.kind === "w" ? "The file write" : "The command"}>
        <div class="dhead">
          <span class="a"><AgentIcon agent={sel.agent} /> {agentName(sel.agent)}</span>
          <span class="t">{new Date(sel.at).toLocaleString()}</span>
          <button class="x" onclick={() => (sel = null)} aria-label="Close" title="Close">×</button>
        </div>
        <pre class="full mono">{sel.text}</pre>
        {#if sel.kind === "w"}<OpenFile path={sel.text} dir={sel.dir} />{:else}<FileReferences text={sel.text} dir={sel.dir} />{/if}
        <dl>
          {#if sel.kind === "w"}
            <dt>Written by</dt><dd>{sel.tool || "–"}</dd>
          {:else}
            <dt>Where</dt><dd class="mono">{sel.dir || "not known"}</dd>
            <dt>Ended</dt><dd class:bad={sel.failed || sel.blocked}>{said(sel)}</dd>
            {#if sel.risky}<dt>Risky</dt><dd class="mono">{sel.risky}</dd>{/if}
            <dt>Tool</dt><dd>{sel.tool || "–"}</dd>
          {/if}
        </dl>
        <div class="acts">
          <Button size="sm" onclick={() => copy(sel)}>Copy <kbd>y</kbd></Button>
          <Button size="sm" onclick={() => open(sel)}>In its session <kbd>o</kbd></Button>
          <Button size="sm" onclick={() => toDir(sel)}>This directory <kbd>d</kbd></Button>
          <Button size="sm" onclick={() => toSession(sel)}>This session <kbd>s</kbd></Button>
        </div>
        {#if sel.kind === "w"}
          <h3>Sessions that wrote this file</h3>
          {#if writersError}<ReadFailure what="file writers" error={writersError} retry={()=>{retryDetail++;}} />
          {:else if !writers}
            <Placeholder>Reading…</Placeholder>
          {:else}
            <ol class="around">
              {#each writers as w (w.agent + w.session)}
                <li class:me={w.agent === sel.agent && w.session === sel.session}>
                  <button class="wr" onclick={() => openSession(w.agent, w.session, w.last)} title="Open the session at its last write to this file">
                    <span class="t">{when(w.last)}</span>
                    <span class="a"><AgentIcon agent={w.agent} /> {agentName(w.agent)}</span>
                    <span class="c">{w.title || w.session.slice(0, 8)} · {w.writes} {w.writes === 1 ? "write" : "writes"}</span>
                  </button>
                </li>
              {/each}
            </ol>
          {/if}
        {/if}
        <h3>Around it in the session</h3>
        {#if aroundError}<ReadFailure what="surrounding activity" error={aroundError} retry={()=>{retryDetail++;}} />
        {:else if !around}
          <Placeholder>Reading…</Placeholder>
        {:else if around.length < 2}
          <p class="faint">Nothing else happened in this session.</p>
        {:else}
          <ol class="around">
            {#each around as a (id(a))}
              <li class:me={id(a) === id(sel)}>
                <button onclick={() => (sel = a)} title={a.text}>
                  <span class="t">{clock(a.at)}</span>
                  <span class="s" aria-label={said(a)}>{glyph(a)}</span>
                  <span class="c mono">{a.kind === "w" ? a.text.slice(where(a).length + 1) || a.text : a.text}</span>
                </button>
              </li>
            {/each}
          </ol>
        {/if}
      </aside>
    {/if}
  </div>
</Page>

<style>
  .activity-heading{display:flex;justify-content:space-between;align-items:start;gap:var(--sp-5)}
  .activity-heading h2{margin:0;font-size:var(--fs-md);font-weight:600}.activity-heading p{margin:var(--sp-2) 0 0;color:var(--text-faint);font-size:var(--fs-xs)}.activity-heading>span{color:var(--text-faint);font:var(--fs-xs) var(--mono);white-space:nowrap}
  .filters{display:flex;flex-direction:column;gap:var(--sp-5);padding:var(--sp-6);border:1px solid var(--border-soft);background:var(--surface-panel);border-radius:var(--r-lg)}
  .a :global(.agent-icon),.chips :global(.agent-icon){width:calc(14px * var(--ui-scale));height:calc(14px * var(--ui-scale))}

  .bar { display: flex; gap: var(--sp-5); align-items: center; flex-wrap: wrap; }
  .q { flex: 1; min-width:min(100%,calc(260px * var(--ui-scale))); font-family: var(--mono); }
  .chips { display: flex; gap: var(--sp-2); flex-wrap: wrap; }
  .chips button, .pill { font: inherit; font-size: var(--fs-xs); color: var(--text-dim); background: var(--bg-raised); border: 1px solid var(--border-soft); border-radius: var(--r-pill);
    padding: var(--sp-1) var(--sp-5); cursor: pointer; display: inline-flex; align-items: center; gap: var(--sp-2); }
  .chips button.on, .pill { color: var(--text); border-color: var(--border); background: var(--surface-selected); }
  .chips button:focus-visible, .pill:focus-visible { outline: 2px solid var(--accent); }
  .filters :global(.select-control.dir) { max-width: calc(320px * var(--ui-scale)); font-family: var(--mono); font-size: var(--fs-xs); }
  .sum { display:grid;grid-template-columns:repeat(6,minmax(0,1fr));gap:var(--sp-3); }
  .stat { font: inherit; font-size: var(--fs-sm); color: var(--text-dim); background: transparent; border: 1px solid transparent; border-radius: var(--r-md);
    padding: var(--sp-3) var(--sp-5); cursor: pointer; display:flex;flex-direction:column-reverse;align-items:start;gap:var(--sp-2);background:var(--surface-panel);border-color:var(--border-soft); }
  .stat .n { font: var(--fs-xl) var(--mono); color:var(--text); font-variant-numeric: tabular-nums; }
  .stat:hover { background: var(--bg-hover); }
  .stat.failed .n { color: var(--error); }
  .stat.risky .n { color: var(--warn); }
  .stat.on { border-color: var(--border); color: var(--text); background: var(--surface-selected); }
  .stat:focus-visible { outline: 2px solid var(--accent); }
  .sum.asking .n, .list.asking { opacity: .55; transition: opacity .2s ease .3s; }
  .reading { align-self: center; color: var(--text-faint); font-size: var(--fs-xs); }
  .pats { color: var(--text-faint); font-size: var(--fs-xs); overflow-wrap: anywhere; }
  .pats summary { cursor: pointer; }
  .pats summary:focus-visible { outline: 2px solid var(--accent); }
  .pats ul { margin: var(--sp-3) 0; padding-left: var(--sp-7); }
  .pats p { margin: 0; }
  .split { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--sp-7); align-items: start; }
  .split.open { grid-template-columns: minmax(0, 1fr) minmax(calc(300px * var(--ui-scale)), 38%); }
  .col { min-width: 0; display: flex; flex-direction: column; gap: var(--sp-3); }
  .incoming { align-self: center; font: inherit; font-size: var(--fs-xs); color: var(--text); background: var(--surface-selected); border: 1px solid var(--accent); border-radius: var(--r-pill); padding: var(--sp-1) var(--sp-6); cursor: pointer; }
  .list { list-style:none;margin:0;padding:var(--sp-2);border:1px solid var(--border-soft);border-radius:var(--r-lg);background:var(--surface-panel); }
  .list li { border-bottom: 1px solid var(--border-soft); border-left: 2px solid transparent; }
  .list li.risky { border-left-color: var(--warn); }
  .row { all: unset; box-sizing: border-box; width: 100%; cursor: pointer; display: grid; grid-template-columns: 7.5em 8.5em 14em 2.5em minmax(0, 1fr) auto;
    gap: var(--sp-4); align-items: baseline; padding: var(--sp-5) var(--sp-4); font-size: var(--fs-sm); }
  .split.open .row { grid-template-columns: 7.5em 2.5em minmax(0, 1fr) auto; }
  .split.open .row .a, .split.open .row .d { display: none; }
  .row:hover { background: var(--bg-hover); }
  .row.sel { background: var(--surface-selected); box-shadow: var(--shadow-selected); }
  .row:focus-visible { outline: 2px solid var(--accent); }
  .t { color: var(--text-faint); font-size: var(--fs-xs); font-variant-numeric: tabular-nums; }
  .a { color: var(--text-dim); font-size: var(--fs-xs); display: inline-flex; gap: var(--sp-2); align-items: center; }
  .d { color: var(--text-faint); font-size: var(--fs-xs); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .s { color: var(--ok); font-size: var(--fs-xs); }
  .failed .s { color: var(--error); }
  .blocked .s, .blocked .c { color: var(--text-faint); }
  .prompt { color: var(--accent); margin-right: var(--sp-2); }
  .write .s { color: var(--accent); }
  .write .c { color: var(--text-dim); }
  .tool { color: var(--text-faint); font-family: var(--font); font-size: var(--fs-xs); margin-left: var(--sp-3); }
  .stat.writes .n { color: var(--accent); }
  .around button.wr { grid-template-columns: 7.5em 7.5em minmax(0, 1fr); }
  .c { color: var(--text); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .foot { display: flex; gap: var(--sp-5); align-items: center; color: var(--text-faint); font-size: var(--fs-xs); }
  .detail { position: sticky; top: 0; min-width: 0; background: var(--surface-panel); border: 1px solid var(--border-soft); border-radius: var(--r-lg); padding: var(--sp-6);
    display: flex; flex-direction: column; gap: var(--sp-5); max-height: calc(100vh - var(--sp-12) * 2); overflow-y: auto; }
  .dhead { display: flex; gap: var(--sp-5); align-items: center; }
  .dhead .t { flex: 1; }
  .x { all: unset; cursor: pointer; color: var(--text-dim); padding: 0 var(--sp-2); font-size: var(--fs-lg); }
  .x:focus-visible { outline: 2px solid var(--accent); }
  .full { margin: 0; white-space: pre-wrap; overflow-wrap: anywhere; font-size: var(--fs-sm); background: var(--bg); border: 1px solid var(--border-soft); border-radius: var(--r-md); padding: var(--sp-4); }
  dl { margin: 0; display: grid; grid-template-columns: auto minmax(0, 1fr); gap: var(--sp-2) var(--sp-5); font-size: var(--fs-sm); }
  dt { color: var(--text-faint); }
  dd { margin: 0; overflow-wrap: anywhere; }
  dd.bad { color: var(--error); }
  .acts { display: flex; gap: var(--sp-3); flex-wrap: wrap; }
  h3 { margin: 0; font-size: var(--fs-sm); color: var(--text-dim); font-weight: 600; }
  .faint { margin: 0; color: var(--text-faint); font-size: var(--fs-sm); }
  .around { list-style: none; margin: 0; padding: 0; }
  .around button { all: unset; box-sizing: border-box; width: 100%; cursor: pointer; display: grid; grid-template-columns: 5.5em 2.5em minmax(0, 1fr); gap: var(--sp-3);
    align-items: baseline; padding: var(--sp-1) var(--sp-3); font-size: var(--fs-xs); border-radius: var(--r-sm); }
  .around button:hover { background: var(--bg-hover); }
  .around button:focus-visible { outline: 2px solid var(--accent); }
  .around li.me button { background: var(--surface-selected); }
  @media (max-width: 1000px) {
    .sum{grid-template-columns:repeat(3,minmax(0,1fr))}.activity-heading{flex-wrap:wrap}
    .row { grid-template-columns: 6.5em 2.5em minmax(0, 1fr) auto; }
    .row .a, .row .d { display: none; }
    .split.open { grid-template-columns: minmax(0, 1fr); }
    .detail { position: static; max-height: none; order: -1; }
  }
</style>

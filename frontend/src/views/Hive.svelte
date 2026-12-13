<script lang="ts">
  import Select from '../lib/ui/Select.svelte';
  import ReadFailure from "../lib/ui/ReadFailure.svelte";
  let routeError = $state("");
  import EmptyState from "../lib/ui/EmptyState.svelte";
  import { onMount, tick, untrack } from "svelte";
  import AgentIcon from "../lib/ui/AgentIcon.svelte";
  import { project } from "../lib/project.svelte";
  import { agentName, headlessMode, headlessOptions } from "../lib/agents";
  import { cancelRun, listRuns, routeNow, startAuto, startRun, type Decision, type Run } from "../lib/api/hive";
  import { recentDirs } from "../lib/api/overview";
  import { errText } from "../lib/api/rpc";
  import { dur, tail } from "../lib/format";
  import Badge from "../lib/ui/Badge.svelte";
  import Button from "../lib/ui/Button.svelte";
  import Code from "../lib/ui/Code.svelte";
  import Dot from "../lib/ui/Dot.svelte";
  import Notice from "../lib/ui/Notice.svelte";
  import Page from "../lib/ui/Page.svelte";
  import Panel from "../lib/ui/Panel.svelte";
  import Placeholder from "../lib/ui/Placeholder.svelte";
  import Tabs from "../lib/ui/Tabs.svelte";
  import Council from "./Council.svelte";
  import Pipelines from "./Pipelines.svelte";

  let { embedded = false, active = true }: { embedded?: boolean; active?: boolean } = $props();
  let visitedPipeline=$state(false), visitedCouncil=$state(false);
  $effect(()=>{if(active&&nav.hiveMode==='pipeline')visitedPipeline=true;if(active&&nav.hiveMode==='council')visitedCouncil=true;});
  const toolInfo=$derived(nav.hiveMode==='pipeline'?{eyebrow:'Staged collaboration',title:'Build confidence, one step at a time',text:'Pass a question, plan or diff through distinct roles. Inspect each handoff before continuing.'}:nav.hiveMode==='council'?{eyebrow:'Independent perspectives',title:'Compare answers before you decide',text:'Ask the same question across agents, then read their answers alongside a shared synthesis.'}:{eyebrow:'Focused investigation',title:'Focused repository investigation',text:'Ask an agent to investigate a repository. Choose the provider or let available capacity guide the choice.'});


  const tiers: Record<string, "ok" | "warn" | "neutral"> = { room: "ok", low: "warn", exhausted: "warn" };

  import { nav } from "../lib/nav.svelte";

  let agent = $state("auto");
  let decision = $state<Decision | null>(null);

  // What auto would pick, refreshed while it is the choice.
  $effect(() => {
    if (!active || nav.hiveMode!=="run" || agent !== "auto") return;
    let stop = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const tick = async () => {
      let d: Decision | null = null;
      try { d = await routeNow(); if (!stop) routeError = ""; } catch(e) { d = null; if (!stop) routeError = errText(e); }
      if (stop) return;
      decision = d;
      timer = setTimeout(tick, 10000);
    };
    tick();
    return () => { stop = true; clearTimeout(timer); };
  });
  // What will actually run: auto's current pick, or nothing until it has one.
  const runsAs = $derived(agent === "auto" ? decision?.agent ?? "" : agent);
  let dir = $state(project.dir);
  let prompt = $state("");
  let primaryInput:HTMLTextAreaElement|undefined=$state();
  let dirs = $state<string[]>([]);
  let runs = $state<Run[]>([]);
  let open = $state<Record<string, boolean>>({});
  let error = $state("");
  let now = $state(Date.now());
  let loaded = $state(false);
  let listError = $state("");

  // A failed read keeps the last list and says so beside it (not in the
  // form's error, which belongs to Run); the poll tries again until it reads.
  let requested = 0, applied = 0;
  async function refresh() {
    const request = ++requested;
    try {
      const next = await listRuns(50);
      if (request <= applied) return;
      runs = next ?? [];
      listError = "";
    } catch (e) {
      if (request <= applied) return;
      listError = errText(e);
    }
    applied = request;
    loaded = true;
    now = Date.now();
  }

  onMount(() => {
    // Optional autocomplete only; the repository field remains editable when it fails.
    recentDirs().then((d) => { dirs = d; if (!dir && d.length) dir = d[0]; }, () => {});
    const t = setInterval(() => { if (!active||nav.hiveMode!=="run"||document.hidden)return; if (listError || runs.some((r) => r.status === "running")) refresh(); else now = Date.now(); }, 1500);
    return () => clearInterval(t);
  });

  // Keep a just-started hunt visible even if the next history read fails.
  $effect(() => {
    const run = nav.pendingRun;
    if (!run || !active || nav.hiveMode !== "run") return;
    nav.pendingRun = null;
    // A reply to a list started before this run could hide it and stop polling.
    applied = requested;
    open[run.id] = true;
    runs = [run, ...untrack(() => runs.filter(r => r.id !== run.id))];
    void tick().then(() => {
      if (active && nav.hiveMode === "run") document.getElementById("run-" + run.id)?.focus();
    });
  });

  $effect(() => { if (active && nav.hiveMode === "run") untrack(refresh); });

  // A run spends quota: a second Ctrl Enter while the first is starting
  // must not start it twice.
  let starting = $state(false);
  async function run() {
    if (starting || !prompt.trim() || !dir || !runsAs) return;
    starting = true;
    error = "";
    try {
      const r = agent === "auto" ? await startAuto(dir, prompt, runsAs) : await startRun(agent, dir, prompt);
      open[r.id] = true;
      prompt = "";
      await refresh();
    } catch (e) { error = errText(e); } finally { starting = false; }
  }

  async function cancel(id: string) {
    try { await cancelRun(id); } catch (e) { error = errText(e); }
    await refresh();
  }

  // Runs are often seconds long; minutes alone would read "0m" for all of them.
  function elapsed(r: Run) {
    const ms = Math.max(0, (r.ended ? Date.parse(r.ended) : now) - Date.parse(r.started));
    return ms < 60000 ? `${Math.round(ms / 1000)}s` : dur(ms);
  }
</script>

<Page {embedded} title="Tools" sub="Ask, compare and review with your agents." help={nav.hiveMode === "pipeline" ? "Plan, implement and verify in stages, or request a second opinion or diff review. Automated steps are read-only; an implementation handoff opens an interactive agent with its normal permissions. Runs use agent quota." : nav.hiveMode === "council" ? "Ask several agents the same question, then compare their answers. Council runs are headless and read-only; each uses its agent's quota." : "Send a prompt to one agent, headless and read-only. Every run spends that agent's quota."}>
  <header class="tools-heading"><span>{toolInfo.eyebrow}</span><h3>{toolInfo.title}</h3><p>{toolInfo.text}</p></header>
  <Tabs registerShortcuts={!embedded&&active} label="Workspace tools" bind:value={nav.hiveMode} items={[{ id: "run", label: "Single run" }, { id: "pipeline", label: "Pipelines" }, { id: "council", label: "Council" }]} />

  {#if routeError && agent === "auto" && nav.hiveMode === "run"}<ReadFailure what="automatic agent routing" error={routeError} retry={async()=>{try{decision=await routeNow();routeError="";}catch(e){routeError=errText(e);}}} />{/if}
  {#if visitedPipeline}<div class="tool-content" hidden={nav.hiveMode!=='pipeline'}><Pipelines {dir} {dirs} active={active&&nav.hiveMode==='pipeline'}/></div>{/if}
  {#if visitedCouncil}<div class="tool-content" hidden={nav.hiveMode!=='council'}><Council {dir} {dirs} active={active&&nav.hiveMode==='council'}/></div>{/if}
  <div class="tool-content" hidden={nav.hiveMode!=='run'}>
    <form class="ask" onsubmit={(e) => { e.preventDefault(); run(); }}>
      <Panel title="Prepare a run" hint="The prompt and repository stay here while you explore other Work sections.">
        <div class="stack">
          <div class="row">
            <label class="field">Agent<Select bind:value={agent} aria-label="Agent" options={[{value: "auto", label: "Auto: most room left"}, ...headlessOptions()]} /></label>
            <label class="field directory">Repository<input class="dir" bind:value={dir} list="hive-dirs" placeholder="directory" aria-label="Directory" spellcheck="false" /></label>
            <datalist id="hive-dirs">{#each dirs as d}<option value={d}></option>{/each}</datalist>
          </div>
          <label class="field-label" for="single-run-prompt">Your question</label>
          <textarea id="single-run-prompt" data-primary-input bind:this={primaryInput} bind:value={prompt} rows="4" placeholder="What should it look at?" aria-label="Prompt"
            onkeydown={(e) => { if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) { e.preventDefault(); run(); } }}></textarea>
          {#if agent === "auto" && decision}
            <div class="route">
              <div class="pick">{#if decision.agent}<Dot agent={decision.agent} />{/if}{decision.why}</div>
              <ol>
                {#each decision.candidates ?? [] as c (c.agent)}
                  <li><Dot agent={c.agent} size={6} gap />{c.name}: {c.note} <Badge tone={tiers[c.tierName] ?? "neutral"}>{c.tierName}</Badge></li>
                {/each}
              </ol>
            </div>
          {/if}
          <div class="row">
            <span class="mode">Read-only investigation · Uses the selected agent’s quota</span>
            <Button variant="primary" type="submit" class="go" disabled={starting || !prompt.trim() || !dir || !runsAs}>Run read-only <kbd>Ctrl ↵</kbd></Button>
          </div>
          <details class="execution"><summary>Execution details</summary><code>{runsAs?headlessMode(runsAs):'Working out which agent…'}</code></details>
          {#if error}<Notice>{error}</Notice>{/if}
        </div>
      </Panel>
    </form>

    {#if listError}<ReadFailure what="tool run history" error={listError} retry={refresh} retained={runs.length>0} />{/if}
    <div class="results-heading"><h3>Run history</h3><span>{loaded?runs.length+' recent runs':'Reading history…'}</span></div>
    <section class="runs" data-list aria-label="Runs">
      {#each runs as r (r.id)}
        <article class="run" class:running={r.status === "running"}>
          <button id={"run-" + r.id} class="head" data-item onclick={() => (open[r.id] = !open[r.id])} aria-expanded={!!open[r.id]}>
            <AgentIcon agent={r.agent} />
            <span class="p">{r.prompt.split("\n")[0]}</span>
            <span class="st {r.status}">{r.status === "running" ? "● running" : r.status}</span>
            <span class="t">{elapsed(r)}</span>
          </button>
          {#if open[r.id]}
            <div class="body">
              <div class="meta">{agentName(r.agent)} · <span title={r.dir}>{tail(r.dir)}</span>{r.why && r.why !== "manual" ? ` · ${r.why}` : ""}</div>
              {#if r.status === "running"}
                <div class="row"><Placeholder>Waiting for {agentName(r.agent)}…</Placeholder><Button onclick={() => cancel(r.id)}>Cancel</Button></div>
              {/if}
              {#if r.output}<Code text={r.output} max={420} />{/if}
              {#if r.error}<Code text={r.error} error max={420} />{/if}
            </div>
          {/if}
        </article>
      {:else}
        {#if !listError}{#if loaded}<EmptyState title="No runs yet" description="Ask one agent a question and read its answer here. Runs are read-only and use agent quota." action="Write a question" onaction={() => primaryInput?.focus()} />{:else}<Placeholder>Reading history…</Placeholder>{/if}{/if}
      {/each}
    </section>
  </div>
</Page>

<style>
  .tool-content{display:grid;gap:var(--sp-8);min-width:0}.tool-content[hidden]{display:none}.tools-heading{display:grid;gap:var(--sp-3)}.tools-heading>span{font:var(--fs-2xs) var(--mono);text-transform:uppercase;letter-spacing:.1em;color:var(--accent)}.tools-heading h3{margin:0;font-size:var(--fs-xl);font-weight:500}.tools-heading p{margin:0;color:var(--text-dim);font-size:var(--fs-sm);max-width:80ch;line-height:1.6}.field{display:grid;gap:var(--sp-3);font-size:var(--fs-xs);color:var(--text-dim);min-width:0}.field.directory{flex:1;min-width:min(100%,300px)}.field-label{font-size:var(--fs-xs);color:var(--text-dim)}.execution{color:var(--text-faint);font-size:var(--fs-xs)}.execution summary{cursor:pointer}.execution code{display:block;padding:var(--sp-4) 0;overflow-wrap:anywhere}.results-heading{display:flex;justify-content:space-between;align-items:center;gap:var(--sp-4)}.results-heading h3{margin:0;font-size:var(--fs-md);font-weight:500}.results-heading span{font-size:var(--fs-xs);color:var(--text-faint)}
  @media(max-width:600px){.tools-heading h3{font-size:var(--fs-lg)}.field{width:100%}.row :global(.go){margin-left:0}.head{grid-template-columns:var(--sp-10) minmax(0,1fr) auto}.head .st{grid-column:2;grid-row:2}.head .t{grid-column:3;grid-row:1}.body{padding:var(--sp-6)}}

  .stack { display: flex; flex-direction: column; gap: var(--sp-4); }
  .row { display: flex; gap: var(--sp-4); align-items: center; flex-wrap: wrap; }
  .dir { flex: 1; min-width: 0; width:100%; }
  .row :global(.go) { margin-left: auto; }
  .mode { color: var(--text-faint); font-size: var(--fs-xs); }
  .route { background: var(--bg); border: 1px solid var(--border-soft); border-radius: var(--r-md); padding: var(--sp-4) var(--sp-5); font-size: var(--fs-sm); color: var(--text-dim); }
  .route .pick { color: var(--text); display: flex; gap: var(--sp-3); align-items: baseline; }
  .route ol { list-style: none; margin: var(--sp-3) 0 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .route li { color: var(--text-faint); font-size: var(--fs-xs); }
  code { font: var(--fs-xs) var(--mono); }
  .runs { display: flex; flex-direction: column; gap: var(--sp-3); }
  .run { background: var(--surface-panel); border: 1px solid var(--border-soft); border-radius: var(--r-lg); }
  .run.running { border-color: var(--border); }
  .head { all: unset; box-sizing: border-box; width: 100%; cursor: pointer; display: grid; grid-template-columns: var(--sp-10) minmax(0, 1fr) auto auto; gap: var(--sp-5); align-items: center; padding: var(--sp-4) var(--sp-6); }
  .head:focus-visible { outline: 2px solid var(--accent); }
  .p { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .st { font-size: var(--fs-xs); color: var(--text-faint); }
  .st.running { color: var(--ok); }
  .st.failed { color: var(--error); }
  .st.cancelled { color: var(--warn); }
  .t { font-size: var(--fs-xs); color: var(--text-faint); font-variant-numeric: tabular-nums; }
  .body { padding: 0 var(--sp-6) var(--sp-6) var(--sp-15); }
  .meta { color: var(--text-faint); font-size: var(--fs-xs); margin-bottom: var(--sp-3); word-break: break-all; }
</style>

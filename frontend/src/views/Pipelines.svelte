<script lang="ts">
  import Select from '../lib/ui/Select.svelte';
  import ReadFailure from "../lib/ui/ReadFailure.svelte";
  import EmptyState from "../lib/ui/EmptyState.svelte";
  import { onMount, untrack } from "svelte";
  import { agentName, headlessOptions } from "../lib/agents";
  import { continuePipeline, handover, kinds, listPipelines, startPipeline, type Kind, type Pipeline } from "../lib/api/pipeline";
  import { errText } from "../lib/api/rpc";
  import { nav } from "../lib/nav.svelte";
  import { terminals } from "../lib/terminals.svelte";
  import Button from "../lib/ui/Button.svelte";
  import Code from "../lib/ui/Code.svelte";
  import Dot from "../lib/ui/Dot.svelte";
  import Notice from "../lib/ui/Notice.svelte";
  import Panel from "../lib/ui/Panel.svelte";
  import Placeholder from "../lib/ui/Placeholder.svelte";

  let { dir, dirs, active = true }: { dir: string; dirs: string[]; active?: boolean } = $props();

  let kind = $state<Kind>("second-opinion");
  let goal = $state("");
  let primaryInput:HTMLTextAreaElement|undefined=$state();
  let where = $state("");
  let agents = $state<Record<string, string>>({ answer: "claude", review: "codex", plan: "claude", implement: "codex", verify: "copilot" });
  let list = $state<Pipeline[]>([]);
  let open = $state<Record<string, boolean>>({});
  let error = $state("");
  let starting = $state(false);
  let loaded = $state(false);
  let listError = $state("");

  // The Hive directory seeds the field once; after that it is the user's.
  let seeded = false;
  $effect(() => { if (!seeded && dir) { where = dir; seeded = true; } });
  const k = $derived(kinds.find((x) => x.id === kind)!);

  // A failed read keeps the last list and says so; the poll tries again until it reads.
  async function refresh() {
    try { list = (await listPipelines(30)) ?? []; listError = ""; } catch (e) { listError = errText(e); }
    loaded = true;
  }
  onMount(() => {
    const t = setInterval(() => { if (!active||document.hidden)return; if (listError || list.some((p) => p.status === "running")) refresh(); }, 1500);
    return () => clearInterval(t);
  });

  $effect(()=>{if(active)untrack(refresh);});

  async function start() {
    if (starting) return;
    starting = true; error = "";
    try {
      const roles = Object.fromEntries(k.roles.map((r) => [r.role, agents[r.role]]));
      const p = await startPipeline(kind, where, goal, roles);
      open[p.id] = true; goal = "";
      await refresh();
    } catch (e) { error = errText(e); } finally { starting = false; }
  }

  async function openTerminal(p: Pipeline) {
    try {
      const h = await handover(p.id);
      await terminals.place({ kind: h.agent, dir: h.dir, prompt: h.prompt }, "window");
      nav.view = "terminals";
    } catch (e) { error = errText(e); }
  }

  async function done(p: Pipeline) {
    try { await continuePipeline(p.id); } catch (e) { error = errText(e); }
    await refresh();
  }
</script>

<form onsubmit={(e) => { e.preventDefault(); start(); }}>
  <Panel title="Prepare a pipeline" hint="Choose the workflow, then assign a distinct responsibility to each agent.">
    <div class="stack">
      <div class="row">
        <label class="field">Workflow<Select bind:value={kind} aria-label="Pipeline" options={[...(kinds).map(x => ({value: x.id, label: String(x.name)}))]} /></label>
        <label class="field directory">Repository<input class="dir" bind:value={where} list="pl-dirs" placeholder="directory" aria-label="Directory" spellcheck="false" /></label>
        <datalist id="pl-dirs">{#each dirs as d}<option value={d}></option>{/each}</datalist>
      </div>
      <div class="roles">
        {#each k.roles as r,i (r.role)}
          <label><span class="role-caption"><b>{String(i+1).padStart(2,'0')}</b>{r.label}</span>
            <Select aria-label={`${r.role} agent`} bind:value={agents[r.role]} options={headlessOptions()} />
          </label>
        {/each}
      </div>
      <label class="field-label" for="pipeline-goal">Goal or review context</label>
      <textarea id="pipeline-goal" data-primary-input bind:this={primaryInput} bind:value={goal} rows="4" placeholder={k.goal} aria-label="Goal" title="Ctrl Enter starts it"
        onkeydown={(e) => { if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) { e.preventDefault(); (e.currentTarget as HTMLTextAreaElement).form?.requestSubmit(); } }}></textarea>
      <div class="row">
        <span class="mode">{kind === "plan-implement-verify" ? "Plan and verify run read-only; the implement step waits for you in a terminal." : "Every step runs read-only."} Each step spends that agent's quota.</span>
        <Button variant="primary" type="submit" class="go" disabled={starting || !where || (kind !== "review-diff" && !goal.trim())}>Start pipeline</Button>
      </div>
      {#if error}<Notice>{error}</Notice>{/if}
    </div>
  </Panel>
</form>

{#if listError}<ReadFailure what="pipeline history" error={listError} retry={refresh} retained={list.length>0} />{/if}
<div class="results-heading"><h3>Pipeline history</h3><span>{loaded?list.length+' recent pipelines':'Reading history…'}</span></div>
<section class="list" data-list aria-label="Pipelines">
  {#each list as p (p.id)}
    <article class="pl">
      <button class="head" data-item onclick={() => (open[p.id] = !open[p.id])} aria-expanded={!!open[p.id]}>
        <span class="k">{kinds.find((x) => x.id === p.kind)?.name}</span>
        <span class="g">{p.goal || p.dir}</span>
        <span class="st {p.status}">{p.status === "waiting" ? "● your turn" : p.status === "running" ? "● running" : p.status}</span>
      </button>
      <ol class="steps">
        {#each p.steps as s, i (i)}
          <li class={s.status}>
            <Dot agent={s.agent} />
            <b>{s.name}</b> · {agentName(s.agent)} · <i>{s.status}</i>
            {#if s.status === "waiting"}
              <span class="acts">
                <Button size="sm" variant="primary" onclick={() => openTerminal(p)}>Open in terminal</Button>
                <Button size="sm" onclick={() => done(p)}>Implementation done: verify</Button>
              </span>
            {/if}
            {#if s.note && s.status !== "done"}<div class="note">{s.note}</div>{/if}
            {#if open[p.id] && s.report}
              {@const r = s.report}
              {@const prose = [["Goal", r.goal], ["Done", r.done], ["Verified", r.verified], ["Open questions", r.open]].filter(([, t]) => t)}
              {@const lists = [["Files", r.files], ["Commands", r.commands]].filter(([, x]) => x?.length) as [string, string[]][]}
              <div class="out">
                {#if r.body}<Code text={r.body} />{/if}
                {#if prose.length || lists.length}
                  <dl class="ho" aria-label="Handoff">
                    {#each prose as [label, text]}<dt>{label}</dt><dd class:open={label === "Open questions"}>{text}</dd>{/each}
                    {#each lists as [label, items]}<dt>{label}</dt><dd><ul class="mono">{#each items as x}<li>{x}</li>{/each}</ul></dd>{/each}
                  </dl>
                {/if}
                {#if s.output}<details class="raw"><summary>What the agent wrote</summary><Code text={s.output} /></details>{/if}
              </div>
            {:else if open[p.id] && s.output}<div class="out"><Code text={s.output} /></div>{/if}
            {#if open[p.id] && s.handoff}<div class="note mono">{s.handoff}</div>{/if}
          </li>
        {/each}
      </ol>
      {#if p.status === "failed" && p.note}<div class="pad"><Notice>{p.note}</Notice></div>{/if}
    </article>
  {:else}
    {#if !listError}{#if loaded}<EmptyState title="No pipelines yet" description="Hand an answer, plan or diff through successive review stages. Check the selected mode before starting." action="Prepare a pipeline" onaction={() => primaryInput?.focus()} />{:else}<Placeholder>Reading history…</Placeholder>{/if}{/if}
  {/each}
</section>

<style>
 .field{display:grid;gap:var(--sp-3);font-size:var(--fs-xs);color:var(--text-dim);min-width:0}.field.directory{flex:1;min-width:min(100%,300px)}.field input{width:100%;min-width:0}.roles label{flex:1;padding:var(--sp-6);border:1px solid var(--border-soft);background:var(--bg);border-radius:var(--r-md);min-width:min(100%,180px)}.role-caption{display:flex;align-items:center;gap:var(--sp-4);margin-bottom:var(--sp-3)}.role-caption b{font:var(--fs-xs) var(--mono);color:var(--accent)}

 .field-label{font-size:var(--fs-xs);color:var(--text-dim)}.results-heading{display:flex;justify-content:space-between;align-items:center;gap:var(--sp-4)}.results-heading h3{margin:0;font-size:var(--fs-md);font-weight:500}.results-heading span{font-size:var(--fs-xs);color:var(--text-faint)}
 @media(max-width:600px){.head{grid-template-columns:minmax(0,1fr) auto}.head .k,.head .who{grid-column:1/-1}.acts{display:flex;flex-wrap:wrap;margin-left:0}.row :global(.go){margin-left:0}.sh{flex-wrap:wrap}.ho{grid-template-columns:minmax(0,1fr)}.out{margin-left:0}}

  .stack { display: flex; flex-direction: column; gap: var(--sp-4); }
  .row { display: flex; gap: var(--sp-4); align-items: center; flex-wrap: wrap; }
  .dir { flex: 1; min-width: min(100%, calc(240px * var(--ui-scale))); }
  .row :global(.go) { margin-left: auto; }
  .roles { display: flex; gap: var(--sp-7); flex-wrap: wrap; }
  .roles label { display: flex; flex-direction: column; gap: var(--sp-1); color: var(--text-faint); font-size: var(--fs-xs); }
  .mode { color: var(--text-faint); font-size: var(--fs-xs); }
  .list { display: flex; flex-direction: column; gap: var(--sp-3); }
  .pl { background: var(--bg-panel); border: 1px solid var(--border-soft); border-radius: var(--r-lg); }
  .head { all: unset; box-sizing: border-box; width: 100%; cursor: pointer; display: grid; grid-template-columns: auto minmax(0, 1fr) auto; gap: var(--sp-5); align-items: center; padding: var(--sp-4) var(--sp-6); }
  .head:focus-visible { outline: 2px solid var(--accent); }
  .k { color: var(--text-dim); font-size: var(--fs-sm); }
  .g { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .st { font-size: var(--fs-xs); color: var(--text-faint); }
  .st.running { color: var(--ok); }
  .st.waiting { color: var(--accent); }
  .st.failed { color: var(--error); }
  .steps { list-style: none; margin: 0; padding: 0 var(--sp-6) var(--sp-5) var(--sp-6); display: flex; flex-direction: column; gap: var(--sp-3); }
  .steps li { font-size: var(--fs-sm); color: var(--text-dim); }
  .steps li b { color: var(--text); font-weight: 600; }
  .steps li i { font-style: normal; color: var(--text-faint); }
  .steps li.running i { color: var(--ok); }
  .steps li.waiting i { color: var(--accent); }
  .steps li.failed i { color: var(--error); }
  .acts { display: inline-flex; gap: var(--sp-3); margin-left: var(--sp-5); }
  .note { color: var(--text-faint); font-size: var(--fs-xs); margin: var(--sp-1) 0 0 var(--sp-7); word-break: break-all; }
  .out { margin-left: var(--sp-7); }
  .ho { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: var(--sp-2) var(--sp-5); margin: var(--sp-3) 0 0; padding: var(--sp-3) var(--sp-5); border-left: 2px solid var(--border); }
  .ho dt { color: var(--text-faint); font-size: var(--fs-xs); text-transform: uppercase; letter-spacing: 0.04em; padding-top: var(--sp-1); }
  .ho dd { margin: 0; color: var(--text); white-space: pre-wrap; overflow-wrap: anywhere; max-height: calc(360px * var(--ui-scale)); overflow: auto; }
  .ho dd.open { color: var(--warn); }
  .raw { margin-top: var(--sp-3); }
  .raw summary { cursor: pointer; color: var(--text-faint); font-size: var(--fs-xs); }
  .raw summary:focus-visible { outline: 2px solid var(--accent); }
  .ho ul { margin: 0; padding: 0; list-style: none; font-size: var(--fs-xs); color: var(--text-dim); }
  .pad { padding: 0 var(--sp-6) var(--sp-5); }
</style>

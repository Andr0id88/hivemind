<script lang="ts">
  import ReadFailure from "../lib/ui/ReadFailure.svelte";
  import EmptyState from "../lib/ui/EmptyState.svelte";
  import { onMount, untrack } from "svelte";
  import { agentName } from "../lib/agents";
  import { askCouncil, cancelCouncil, councilPlan, listCouncils, type Council, type Plan } from "../lib/api/council";
  import { errText } from "../lib/api/rpc";
  import Button from "../lib/ui/Button.svelte";
  import Code from "../lib/ui/Code.svelte";
  import AgentIcon from "../lib/ui/AgentIcon.svelte";
  import Dot from "../lib/ui/Dot.svelte";
  import Notice from "../lib/ui/Notice.svelte";
  import Panel from "../lib/ui/Panel.svelte";
  import Placeholder from "../lib/ui/Placeholder.svelte";

  let { dir, dirs, active = true }: { dir: string; dirs: string[]; active?: boolean } = $props();

  let question = $state("");
  let primaryInput:HTMLTextAreaElement|undefined=$state();
  let where = $state("");
  let plan = $state<Plan | null>(null);
  let list = $state<Council[]>([]);
  let open = $state<Record<string, boolean>>({});
  let error = $state(""), planError = $state("");
  let listError = $state("");
  let loaded = $state(false);
  let asking = $state(false);

  let seeded = false;
  $effect(() => { if (!seeded && dir) { where = dir; seeded = true; } });

  const busy = (c: Council) => c.status === "answering" || c.status === "synthesizing";
  const names = (ids: string[]) => ids.map(agentName).join(ids.length > 2 ? ", " : " and ").replace(/, ([^,]+)$/, " and $1");

  async function refresh() {
    try { list = (await listCouncils(20)) ?? []; listError = ""; } catch (e) { listError = errText(e); }
    loaded = true;
  }
  async function replan() {
    try { plan = await councilPlan(); planError = ""; } catch (e) { planError = errText(e); }
  }
  // Fast while a council runs, slow otherwise: one started from the CLI
  // shows up too. The plan (who has room) is read again now and then.
  onMount(() => {

    let tick = 0;
    const t = setInterval(() => { if (!active||document.hidden)return; tick++; if (listError || list.some(busy) || tick % 4 === 0) refresh(); if (tick % 20 === 0) replan(); }, 1500);
    return () => clearInterval(t);
  });

  $effect(()=>{if(active)untrack(()=>{void refresh();void replan();});});

  async function ask() {
    if (asking || !ready || !where || !question.trim()) return;
    asking = true; error = "";
    try {
      const c = await askCouncil(question, where, plan!);
      open[c.id] = true; question = "";
      await refresh();
    } catch (e) { error = errText(e); } finally { asking = false; replan(); }
  }

  async function stop(c: Council) {
    try { await cancelCouncil(c.id); } catch (e) { error = errText(e); }
    await refresh();
  }

  const ready = $derived(!!plan && (plan.agents?.length ?? 0) >= 2 && !!plan.synth);
</script>

<form onsubmit={(e) => { e.preventDefault(); ask(); }}>
  <Panel title="Prepare a council" hint="A shared question, independent answers and a final comparison. You decide what to act on.">
    <div class="stack">
      <div class="row">
        <label class="field directory">Repository<input class="dir" bind:value={where} list="cn-dirs" placeholder="directory" aria-label="Directory" spellcheck="false" /></label>
        <datalist id="cn-dirs">{#each dirs as d}<option value={d}></option>{/each}</datalist>
      </div>
      {#if plan?.agents?.length}<div class="council-roster" aria-label="Council participants">{#each plan.agents as participant}<div><AgentIcon agent={participant}/><span>{agentName(participant)}<small>Independent answer</small></span></div>{/each}{#if plan.synth}<div class="synthesizer"><AgentIcon agent={plan.synth}/><span>{agentName(plan.synth)}<small>Compare &amp; synthesize</small></span></div>{/if}</div>{/if}
      <label class="field-label" for="council-question">Question for every agent</label>
      <textarea id="council-question" data-primary-input bind:this={primaryInput} bind:value={question} rows="4" placeholder="A design choice or a theory about a bug: every agent answers it" aria-label="Question"
        onkeydown={(e) => { if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) { e.preventDefault(); ask(); } }}></textarea>
      <div class="row">
        <span class="mode">
          {#if !plan}Reading which agents are installed…
          {:else if (plan.agents?.length ?? 0) < 2}A council needs two agents or more installed{plan.agents?.length ? `; only ${names(plan.agents)} is` : ""}.
          {:else if !plan.synth}No agent can write the synthesis: {plan.why}.
          {:else}Asks {names(plan.agents ?? [])} at once, then {agentName(plan.synth)} compares the answers ({plan.why}).
            <b>{plan.runs} runs</b>, all read-only; each spends that agent's quota.{/if}
        </span>
        <Button variant="primary" type="submit" class="go" disabled={asking || !ready || !where || !question.trim()} title="Ctrl Enter">Ask the council</Button>
      </div>
      {#if error}<Notice>{error}</Notice>{/if}
    </div>
  </Panel>
</form>

{#if planError}<ReadFailure what="council routing" error={planError} retry={replan} />{/if}
{#if listError}<ReadFailure what="council history" error={listError} retry={refresh} retained={list.length>0} />{/if}
<div class="results-heading"><h3>Council history</h3><span>{loaded?list.length+' recent councils':'Reading history…'}</span></div>
<section class="list" data-list aria-label="Councils">
  {#each list as c (c.id)}
    <article class="cn">
      <button class="head" data-item onclick={() => (open[c.id] = !open[c.id])} aria-expanded={!!open[c.id]}>
        <span class="who">{#each c.seats as s (s.agent)}<Dot agent={s.agent} />{/each}</span>
        <span class="q">{c.question}</span>
        <span class="st {c.status}">{c.status === "answering" ? `● answering ${c.seats.filter((s) => s.status !== "running").length}/${c.seats.length}` : c.status === "synthesizing" ? "● comparing" : c.status}</span>
      </button>
      {#if open[c.id]}
        <div class="body">
          {#if busy(c)}<div class="acts"><Button size="sm" onclick={() => stop(c)}>Stop the council</Button></div>{/if}
          {#if c.synthesis.runId}
            <div class="synth">
              <div class="sh"><Dot agent={c.synthesis.agent} /> <b>Synthesis</b> · {agentName(c.synthesis.agent)} · <i class={c.synthesis.status}>{c.synthesis.status}</i></div>
              {#if c.synthesis.output}<Code text={c.synthesis.output} max={480} />{:else if c.synthesis.error}<Code text={c.synthesis.error} error />{:else}<Placeholder>Comparing the answers…</Placeholder>{/if}
            </div>
          {:else if c.note}<Notice>No synthesis: {c.note}</Notice>{/if}
          <div class="lbl">Answers</div>
          <div class="seats">
            {#each c.seats as s (s.agent)}
              <div class="seat">
                <div class="sh"><Dot agent={s.agent} /> <b>{agentName(s.agent)}</b> · <i class={s.status}>{s.status}</i></div>
                {#if s.output}<Code text={s.output} max={420} />{:else if s.error}<Code text={s.error} error />{:else}<Placeholder>{s.status === "running" ? "Thinking…" : "No answer"}</Placeholder>{/if}
              </div>
            {/each}
          </div>
        </div>
      {/if}
    </article>
  {:else}
    {#if !listError}{#if loaded}<EmptyState title="No councils yet" description="Ask several agents the same question, then compare their answers and synthesis. Each run uses agent quota." action="Write a question" onaction={() => primaryInput?.focus()} />{:else}<Placeholder>Reading history…</Placeholder>{/if}{/if}
  {/each}
</section>

<style>
 .field{display:grid;gap:var(--sp-3);font-size:var(--fs-xs);color:var(--text-dim);min-width:0}.field.directory{flex:1}.field input{width:100%;min-width:0}.council-roster{display:flex;flex-wrap:wrap;gap:var(--sp-5);margin:var(--sp-3) 0}.council-roster>div{display:flex;align-items:center;gap:var(--sp-5);flex:1;min-width:min(100%,180px);padding:var(--sp-6);border:1px solid var(--border-soft);border-radius:var(--r-md);background:var(--bg);font-size:var(--fs-sm)}.council-roster small{display:block;color:var(--text-faint);font-size:var(--fs-xs);margin-top:var(--sp-2)}.council-roster :global(svg){width:var(--sp-12);height:var(--sp-12);flex:none}.council-roster .synthesizer{border-color:var(--border)}

 .field-label{font-size:var(--fs-xs);color:var(--text-dim)}.results-heading{display:flex;justify-content:space-between;align-items:center;gap:var(--sp-4)}.results-heading h3{margin:0;font-size:var(--fs-md);font-weight:500}.results-heading span{font-size:var(--fs-xs);color:var(--text-faint)}
 @media(max-width:600px){.head{grid-template-columns:minmax(0,1fr) auto}.head .k,.head .who{grid-column:1/-1}.acts{display:flex;flex-wrap:wrap;margin-left:0}.row :global(.go){margin-left:0}.sh{flex-wrap:wrap}.ho{grid-template-columns:minmax(0,1fr)}.out{margin-left:0}}

  .stack { display: flex; flex-direction: column; gap: var(--sp-4); }
  .row { display: flex; gap: var(--sp-4); align-items: center; flex-wrap: wrap; }
  .dir { flex: 1; min-width: min(100%, calc(240px * var(--ui-scale))); }
  .row :global(.go) { margin-left: auto; }
  .mode { color: var(--text-faint); font-size: var(--fs-xs); }
  .mode b { color: var(--text-dim); font-weight: 600; }
  .list { display: flex; flex-direction: column; gap: var(--sp-3); }
  .cn { background: var(--bg-panel); border: 1px solid var(--border-soft); border-radius: var(--r-lg); }
  .head { all: unset; box-sizing: border-box; width: 100%; cursor: pointer; display: grid; grid-template-columns: auto minmax(0, 1fr) auto; gap: var(--sp-5); align-items: center; padding: var(--sp-4) var(--sp-6); }
  .head:focus-visible { outline: 2px solid var(--accent); }
  .who { display: inline-flex; gap: var(--sp-2); }
  .q { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .st { font-size: var(--fs-xs); color: var(--text-faint); }
  .st.answering, .st.synthesizing { color: var(--ok); }
  .st.failed { color: var(--error); }
  .body { padding: 0 var(--sp-6) var(--sp-6); display: flex; flex-direction: column; gap: var(--sp-5); }
  .acts { display: flex; gap: var(--sp-3); }
  .seats { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%,calc(300px * var(--ui-scale))), 1fr)); gap: var(--sp-5); }
  .seat, .synth { min-width: 0; display: flex; flex-direction: column; gap: var(--sp-3); }
  .synth { border-left: 2px solid var(--accent); padding-left: var(--sp-5); }
  .lbl { color: var(--text-faint); font-size: var(--fs-xs); text-transform: uppercase; letter-spacing: 0.04em; margin-bottom: calc(-1 * var(--sp-3)); }
  .sh { font-size: var(--fs-sm); color: var(--text-dim); display: flex; align-items: center; gap: var(--sp-2); }
  .sh b { color: var(--text); font-weight: 600; }
  .sh i { font-style: normal; color: var(--text-faint); }
  .sh i.running { color: var(--ok); }
  .sh i.failed, .sh i.cancelled { color: var(--error); }
</style>

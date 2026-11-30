<script lang="ts">
  import { agentName } from "./agents";
  import { errText } from "./api/rpc";
  import { ago, base } from "./format";
  import { elapsed, planLine, visible } from "./progress";
  import { inbox, type InboxItem } from "./inbox.svelte";
  import { conflicts } from "./conflicts.svelte";
  import { settings } from "./settings.svelte";
  import ContextGauge from "./ContextGauge.svelte";
  import Dot from "./ui/Dot.svelte";
  import Notice from "./ui/Notice.svelte";
  import Panel from "./ui/Panel.svelte";

  let { now, items = inbox.all }: { now: number; items?: InboxItem[] } = $props();
  const waiting = $derived(items.filter(i => i.state === "idle" || i.state === "permission"));
  let error = $state("");
  // [notify] waiting in config.toml decides it whatever this says.
  const forced = $derived(settings.source("notify.waiting") === "toml");

  async function show(i: InboxItem) {
    error = "";
    try { await inbox.show(i); } catch (e) { error = errText(e); }
  }
</script>

{#if items.length}
  <Panel>
    {#snippet head()}
      <div class="head">
        <h3>Running now {#if waiting.length}<span class="n">{waiting.length} need{waiting.length === 1 ? "s" : ""} you</span>{/if}</h3>
        {#if forced}
          <span class="toggle" title="[notify] waiting in config.toml">desktop notification when one starts waiting: {inbox.notify ? "on" : "off"} in config.toml</span>
        {:else}
          <label class="toggle"><input type="checkbox" checked={inbox.notify} onchange={(e) => inbox.setNotify((e.target as HTMLInputElement).checked)} /> desktop notification when one starts waiting</label>
        {/if}
      </div>
    {/snippet}
    <ul data-list aria-label="Running agents, those that need you first">
      {#each items as i (i.agent + i.session)}
        {@const needs = i.state === "idle" || i.state === "permission"}
        <li class:needs>
          <button data-item onclick={() => show(i)} title={i.project}>
            <Dot agent={i.agent} />
            <span class="who">{agentName(i.agent)}</span>
            <span class="what" class:ask={i.state === "permission"} class:busy={!needs}>{inbox.line(i, ago(i.since, now).replace(" ago", ""))}{#if i.state === "permission" && !i.exact}<em> · a guess: no output for a while</em>{/if}</span>
            <span class="where">{i.title || base(i.project)}</span>
            <span class="when">{ago(i.since, now)}</span>
            <span class="go">{i.pane ? "go to pane" : "open"}</span>
          </button>
          <div class="context-row"><ContextGauge value={i.context} agent={i.agent} {now} /></div>
          {#if i.plan || i.running?.length}
            {@const v = visible(i.running ?? [], 4)}
            <div class="bg">
              {#if i.plan}
                <div class="plan">
                  <span class="lbl">Plan</span>
                  <span class="track" role="progressbar" aria-label="Plan tasks done" aria-valuemin="0" aria-valuemax={i.plan.total} aria-valuenow={i.plan.done}>
                    <i style="width: {Math.round((100 * i.plan.done) / i.plan.total)}%; background: var(--agent-{i.agent})"></i>
                  </span>
                  <span class="pl">{planLine(i.plan)}</span>
                </div>
              {/if}
              {#each v.rows as r (r.kind + r.since + r.label)}
                <button data-item class="task" onclick={() => show(i)} title={r.label}>
                  <span class="lbl">↳</span>
                  <span class="tl">{r.label}</span>
                  <span class="el">{elapsed(r.since, now)}</span>
                  <span class="ta">{r.activity}{#if r.calls} · {r.calls} call{r.calls === 1 ? "" : "s"}{/if}</span>
                </button>
              {/each}
              {#if v.more}<div class="more">+ {v.more} more</div>{/if}
            </div>
          {/if}
        </li>
      {/each}
    </ul>
    {#each conflicts.all.filter((c) => items.some((i) => conflicts.ofWorktree(i.project).includes(c))) as c (c.a.id + c.b.id + c.file)}
      <Notice kind="warn">⚠ {c.message}</Notice>
    {/each}
    {#if error}<Notice>{error}</Notice>{/if}
  </Panel>
{/if}

<style>
  .context-row {padding:0 var(--sp-6) var(--sp-3);min-width:0;}
  .head { display: flex; justify-content: space-between; align-items: baseline; gap: var(--sp-6); flex-wrap: wrap; margin-bottom: var(--sp-3); }
  .head h3 { margin: 0; font-size: var(--fs-lg); font-weight: 600; }
  .n { color: var(--on-accent); background: var(--accent-fill); border-radius: var(--r-pill); padding: 0 var(--sp-3); font-size: var(--fs-xs); margin-left: var(--sp-2); }
  .toggle { color: var(--text-faint); font-size: var(--fs-xs); display: flex; gap: var(--sp-3); align-items: center; }
  ul { list-style: none; margin: 0; padding: 0; container-type: inline-size; }
  li + li { border-top: 1px solid var(--border-soft); }
  button { all: unset; box-sizing: border-box; width: 100%; cursor: pointer; display: grid; grid-template-columns: calc(8px * var(--ui-scale)) auto minmax(0, 1fr) minmax(0, calc(220px * var(--ui-scale))) auto auto;
    gap: var(--sp-5); align-items: center; padding: var(--sp-3) var(--sp-2); border-radius: var(--r-md); font-size: var(--fs-sm); }
  button:hover { background: var(--bg-hover); }
  button:focus-visible { outline: 2px solid var(--accent); }
  .who { color: var(--text); font-weight: 600; }
  .what { color: var(--text-dim); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .what.ask { color: var(--warn); }
  .what.busy { color: var(--text-faint); }
  li:not(.needs) .who { font-weight: 500; color: var(--text-dim); }
  .what em { color: var(--text-faint); font-style: normal; }
  .where { color: var(--text-faint); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .when { color: var(--text-faint); font-size: var(--fs-xs); white-space: nowrap; }
  .go { color: var(--accent); font-size: var(--fs-xs); white-space: nowrap; }
  .bg { padding: 0 var(--sp-2) var(--sp-3) calc(var(--sp-2) + var(--sp-4) + var(--sp-5)); /* under the row's name: its padding, dot and gap */ display: flex; flex-direction: column; gap: var(--sp-1); font-size: var(--fs-xs); color: var(--text-faint); }
  .plan { display: grid; grid-template-columns: auto minmax(calc(80px * var(--ui-scale)), calc(140px * var(--ui-scale))) minmax(0, 1fr); gap: var(--sp-4); align-items: center; }
  .track { height: var(--sp-2); border-radius: var(--r-pill); background: var(--bg-raised); overflow: hidden; }
  .track i { display: block; height: 100%; }
  .pl, .tl, .ta { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .pl { color: var(--text-dim); }
  button.task { grid-template-columns: auto minmax(0, calc(280px * var(--ui-scale))) calc(56px * var(--ui-scale)) minmax(0, 1fr); padding: var(--sp-1) var(--sp-2); font-size: var(--fs-xs); }
  .tl { color: var(--text-dim); }
  .el { font-variant-numeric: tabular-nums; }
  .more { padding-left: var(--sp-6); }
  @container (max-width: 640px) {
    li > button { grid-template-columns: calc(8px * var(--ui-scale)) auto minmax(0,1fr) auto auto; }
    .where { display: none; }
  }
  @container (max-width: 480px) {
    li > button { grid-template-columns: calc(8px * var(--ui-scale)) minmax(0,1fr) auto; }
    .who { grid-column:2; overflow-wrap:anywhere; }
    .go { grid-column:3; grid-row:1; }
    .what { grid-column:2 / -1; grid-row:2; }
    .when { grid-column:2 / -1; grid-row:3; }
  }
</style>

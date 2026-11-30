<script lang="ts">
  import type { Agent, Window } from "./api/overview";
  import Badge from "./ui/Badge.svelte";
  import { asOf, clock, dur, exact, human, plural, resetText } from "./format";

  // scanned: the first scan has finished. Until then "no quota" would be a
  // claim about files not yet read.
  let { agent, now, tapEnabled, scanned = true, projectName = "" }: { agent: Agent; now: number; tapEnabled: boolean; scanned?: boolean; projectName?: string } = $props();

  const windows = $derived((agent.windows ?? []).map(w => {
    const observed=Date.parse(w.observedAt), reset=Date.parse(w.resetsAt??'');
    const state:Window['state']=w.unlimited?w.state:w.state==='reset'||(Number.isFinite(reset)&&reset<=now)?'reset':w.state==='unknown'||!Number.isFinite(observed)||!Number.isFinite(w.usedPct)||w.usedPct<0?'unknown':w.state==='stale'||now-observed>300000?'stale':'live';
    return {...w,state};
  }));
  const limited = $derived(windows.filter((w) => !w.unlimited));
  const unlimited = $derived(windows.filter((w) => w.unlimited));

  // The card's freshness is its freshest window's.
  const newest = $derived(
    windows.reduce<Window | null>((a, w) => (!a || w.observedAt > a.observedAt ? w : a), null),
  );

  function hot(w: Window): boolean {
    return w.state === "live" && w.pace >= 0 && w.usedPct / 100 > w.pace;
  }
</script>

<div class="card" style="--agent: var(--agent-{agent.id})">
  <div class="head">
    <span class="name">{agent.name}</span>
    {#if !agent.probed}
      <Badge>checking…</Badge>
    {:else if !agent.found}
      <Badge>not installed</Badge>
    {:else if newest?.state === "live"}
      <Badge tone="ok">● live · {Math.max(0, Math.round((now - Date.parse(newest.observedAt)) / 60000))} min ago</Badge>
    {:else if newest?.state === "unknown"}
      <Badge>quota unknown</Badge>
    {:else if newest}
      <Badge tone="warn">◷ as of {asOf(newest.observedAt, now)}</Badge>
    {/if}
    {#if agent.plan}<span class="plan">{agent.plan}</span>{/if}
  </div>

  <div class="sub">Account quota · all projects</div>
 {#if agent.formatWarning}<details class="format-warning"><summary>Local readings may be incomplete</summary><p>{agent.formatWarning}</p><p>Check Installation health for source diagnostics. Existing totals remain visible.</p></details>{/if}

  {#if windows.length === 0}
    <div class="empty">
      {#if !scanned}
        Reading {agent.name}'s files…
      {:else if agent.quotaReason}
        {agent.quotaReason}. Its turns and tokens below are what is recorded.
      {:else if agent.formatWarning}
        No readable quota available. Review the local format warning above.
      {:else if agent.id === "claude" && !tapEnabled}
        No quota yet. Claude Code only reports it to the statusline:
        run <code>hive tap enable</code> to record it.
      {:else}
        No quota observed yet. Availability depends on the provider and local source.
      {/if}
    </div>
  {/if}

  {#each limited as w (w.name)}
    <div class="g">
      <div class="g-top">
        {#if w.state === "reset"}
          <span><b>—</b>{w.label} window</span>
          <span>Window reset; awaiting a new reading</span>
        {:else if w.state === "unknown"}
          <span><b>Unknown</b>{w.label} window</span><span>No valid observation</span>
        {:else}
          <span><b>{Math.round(w.usedPct)}%</b>{w.label}{w.limit > 0 || w.name.includes(" · ") ? "" : " window"}</span>
          <span>
            {#if w.limit > 0}{w.used} / {w.limit} · {/if}{w.resetsAt ? resetText(w.resetsAt, now) : ""}
          </span>
        {/if}
      </div>
      <div class="bar">
        {#if w.state !== "reset" && w.state !== "unknown"}
          <div class="fill" class:hot={hot(w)} class:stale={w.state === "stale"} style="width:{Math.min(100, w.usedPct)}%"></div>
        {/if}
        {#if w.pace >= 0 && w.state === "live"}<div class="pace" style="left:{w.pace * 100}%"></div>{/if}
      </div>
    </div>
    {#if w.forecast.enough && w.forecast.exhausts && w.state === "live"}
      {#if w.forecast.beforeReset && w.resetsAt}
        <div class="fc warn">
          ⚠ At this pace you hit the limit at <b>{clock(w.forecast.exhausts)}</b>,
          {dur(Date.parse(w.resetsAt) - Date.parse(w.forecast.exhausts))} before it resets
        </div>
      {:else}
        <div class="fc ok">✓ At this pace the {w.label} window lasts until it resets</div>
      {/if}
    {:else if w.state === "stale"}
      <div class="fc">{#if agent.formatWarning}Last readable observation {asOf(w.observedAt, now)}. Later local records may be incomplete.{:else}Last observed {asOf(w.observedAt, now)}. This is not a live account query.{/if}</div>
    {/if}
  {/each}

  {#if unlimited.length}
    <div class="unl">
      {#each unlimited as w (w.name)}
        <span><b>∞</b> {w.label} <em>{w.used} used</em></span>
      {/each}
    </div>
    {#if unlimited[0].resetsAt}<div class="sub">{resetText(unlimited[0].resetsAt, now, "counts reset")}</div>{/if}
  {/if}

  <div class="foot">
    <span title="{exact(agent.today.tokens)} tokens today">
      today{projectName ? ` · ${projectName}` : ""}: {human(agent.today.tokens)} tokens
      {#if agent.today.tokens > 0} · {Math.round(agent.today.cacheReadPct)}% cache hits{/if}
      · {plural(agent.today.sessions, "session")}
      {#if agent.quotaReason} · {plural(agent.today.turns ?? 0, "turn")}{/if}
    </span>
    {#if !agent.quotaReason}<span>via {agent.quotaFrom}</span>{/if}
  </div>
  {#if agent.error}<div class="err" title={agent.error}>scan error: {agent.error}</div>{/if}
</div>

<style>
 .format-warning { border:1px solid var(--warn);border-radius:var(--r-md);padding:var(--sp-5);margin-block:var(--sp-5);color:var(--text-dim);font-size:var(--fs-sm);overflow-wrap:anywhere; }
 .format-warning summary { cursor:pointer;color:var(--warn);min-height:var(--control-h);display:list-item; }
 .format-warning summary:focus-visible { outline:2px solid var(--accent);outline-offset:var(--sp-2); }
 .format-warning p { margin-bottom:0; }
  .card { background: var(--surface-panel); border: 1px solid var(--panel-border); box-shadow: var(--shadow-panel);
    border-radius: var(--r-lg); padding: var(--sp-9); display: flex; flex-direction: column; min-width: 0; }
  .head { display: flex; align-items: center; flex-wrap: wrap; gap: var(--sp-4); margin-bottom: var(--sp-6); }
  .name { font-weight: 600; font-size: var(--fs-lg); display: inline-flex; align-items: center; gap: var(--sp-4); }
  .name::before { content: ""; width: var(--sp-3); height: var(--sp-3); background: var(--agent); border-radius: var(--r-pill); }
  .plan { margin-left: auto; color: var(--text-faint); font: var(--fs-xs) var(--mono); text-transform: capitalize; }
  .empty { color: var(--text-dim); font-size: var(--fs-sm); padding: var(--sp-5) 0; }
  code { font: var(--fs-xs) var(--mono); background: var(--bg-raised); padding: 0 var(--sp-2); border-radius: var(--r-sm); }
  .g { margin: var(--sp-4) 0 var(--sp-5); }
  .g-top { display: flex; justify-content: space-between; gap: var(--sp-4); font-size: var(--fs-sm); color: var(--text-dim); margin-bottom: var(--sp-2); }
  .g-top > span:last-child { text-align: right; }
  .g-top b { color: var(--text); font-size: var(--fs-num); font-weight: 600; margin-right: var(--sp-2); font-variant-numeric: tabular-nums; }
  .bar { position: relative; height: var(--sp-3); background: var(--track); border-radius: var(--r-md); }
  .fill { position: absolute; inset: 0 auto 0 0; border-radius: var(--r-md); background: var(--agent); }
  .fill.hot { background: linear-gradient(90deg, var(--agent) 70%, var(--warn)); }
  .fill.stale { opacity: 0.45; background-image: repeating-linear-gradient(45deg, transparent 0 4px, var(--stripe) 4px 8px); }
  .pace { position: absolute; top: -3px; bottom: -3px; width: 2px; background: var(--text); border-radius: var(--r-sm); opacity: 0.85; }
  .fc { font-size: var(--fs-sm); padding: var(--sp-3) var(--sp-4); border-radius: var(--r-md); background: var(--bg-raised); color: var(--text-dim); margin-bottom: var(--sp-2); }
  .fc.warn { color: var(--warn); background: var(--warn-soft); }
  .fc.ok { color: var(--ok); background: var(--ok-soft); }
  .unl { display: flex; flex-wrap: wrap; gap: var(--sp-3) var(--sp-8); margin-top: var(--sp-4); color: var(--text-dim); font-size: var(--fs-sm); }
  .unl b { color: var(--text); font-size: var(--fs-xl); }
  .unl em { font-style: normal; color: var(--text-faint); }
  .sub { color: var(--text-faint); font-size: var(--fs-xs); margin-top: var(--sp-2); }
  .foot { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: flex-end; gap: var(--sp-3); margin-top: auto; padding-top: var(--sp-6); color: var(--text-faint); font-size: var(--fs-xs); }
  .foot > span:last-child { white-space: nowrap; }
  .err { color: var(--error); font-size: var(--fs-xs); margin-top: var(--sp-2); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>

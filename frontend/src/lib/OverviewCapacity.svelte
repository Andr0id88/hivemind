<script lang="ts">
  import type { Agent, Window, State } from './api/overview';
  import AgentIcon from './ui/AgentIcon.svelte';
  import Button from './ui/Button.svelte';
  import { ago, human, resetText } from './format';
  let { agents, now, scanned, tapEnabled, onhealth }: { agents:Agent[]; now:number; scanned:boolean; tapEnabled:boolean; onhealth:()=>void } = $props();
  // Advance freshness even if a later scan fails. A passed reset never means zero usage.
  function state(w:Window):State {
    if (w.state==='unknown' || !Number.isFinite(Date.parse(w.observedAt)) || (!w.unlimited && (!Number.isFinite(w.usedPct) || w.usedPct<0))) return 'unknown';
    if (w.state==='reset' || (w.resetsAt && Date.parse(w.resetsAt)<=now)) return 'reset';
    return w.state==='stale' || now-Date.parse(w.observedAt)>300000 ? 'stale' : 'live';
  }
  const issues=$derived(agents.filter(a=>a.formatWarning || a.error));
  function empty(a:Agent) {
    if (!a.probed) return 'Checking installation';
    if (!scanned) return 'Reading local sources';
    if (!a.found) return 'CLI not found';
    return a.quotaReason || 'Quota unavailable';
  }
</script>

<section class="capacity" aria-label="Agent capacity">
 <div class="section-head"><h3>Agent capacity</h3><span>Account quota · all projects</span></div>
 <div class="cards">
  {#each agents as a (a.id)}
   <article aria-label={`${a.name} capacity`}>
    <header><AgentIcon agent={a.id}/><strong>{a.name}</strong>{#if a.plan}<span>{a.plan}</span>{/if}</header>
    {#if !a.windows?.length}<p class="unavailable">{empty(a)}</p>{/if}
    {#each a.windows ?? [] as w (w.name)}
     {@const s=state(w)}
     <div class="window" class:stale={s==='stale'}>
      <div class="value"><span>{w.label}</span><strong>{s==='unknown'||s==='reset'?'Unknown':w.unlimited?'Unlimited':`${Math.round(w.usedPct)}% used`}</strong></div>
      {#if s!=='unknown'&&s!=='reset'&&!w.unlimited}
       <div class="track" aria-hidden="true"><i style:width={`${Math.max(0,Math.min(100,w.usedPct))}%`}></i></div>
      {/if}
      <p class="freshness">{#if s==='reset'}Window reset; awaiting a new reading{:else if s==='unknown'}No valid observation{:else}{s==='stale'?'Stale':'Observed'} · {ago(w.observedAt,now)}{#if w.resetsAt}{' · '}{resetText(w.resetsAt,now)}{/if}{/if}</p>
      {#if s==='live'&&w.forecast.enough&&w.forecast.beforeReset}<p class="pace">Recorded pace may reach the limit before reset.</p>{/if}
     </div>
    {/each}
    <footer>{a.quotaReason ? 'Local sessions' : a.quotaFrom || 'Local source'}{#if a.formatWarning || a.error}<span class="source-warning">{' · '}source needs attention</span>{/if}</footer>
   </article>
  {/each}
 </div>
 <details class="sources">
  <summary>{#if issues.length}<span class="source-warning">Source diagnostics for {issues.map(a=>a.name).join(', ')}.</span>{/if} Data sources & limitations</summary>
  <div class="source-details">
   <p>Quota is a provider observation, not a live account query. Unknown is not zero. A reset invalidates the old percentage. Local usage history and account quota come from different records.</p>
   {#each agents as a (a.id)}
    <div><strong>{a.name}</strong>
     {#if a.error}<p role="alert">Scan failed: {a.error}</p>{/if}
     {#if a.formatWarning}<p>{a.formatWarning}</p>{/if}
     {#if !a.windows?.length}<p>{#if !scanned}The first scan is not complete.{:else if a.quotaReason}{a.quotaReason}; only its recorded usage is shown.{:else if a.id==='claude'&&!tapEnabled}Claude quota requires its optional statusline tap. Review installation health to configure it.{:else}No quota observation is available from {a.quotaFrom || 'the local source'}. Provider versions and session formats differ; a new session may not supply quota.{/if}</p>{/if}
     <p>{human(a.today.tokens)} recorded tokens today. {a.skipped ? `${a.skipped} source files skipped.` : ''}</p>
    </div>
   {/each}
   <Button size="sm" onclick={onhealth}>Installation health</Button>
  </div>
 </details>
</section>

<style>
 .capacity{min-width:0}.section-head{display:flex;align-items:baseline;justify-content:space-between;flex-wrap:wrap;gap:var(--sp-3);margin-bottom:var(--sp-5)}h3{margin:0;font-size:var(--fs-lg);font-weight:550;color:var(--text-section)}.section-head>span{font-size:var(--fs-xs);color:var(--text-dim)}.cards{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,calc(230px * var(--ui-scale))),1fr));gap:var(--sp-5)}article{border:1px solid var(--panel-border);background:var(--surface-panel);border-radius:var(--r-lg);padding:var(--sp-6);min-width:0;display:flex;flex-direction:column;gap:var(--sp-5)}header{display:flex;align-items:center;gap:var(--sp-3);flex-wrap:wrap}header strong{font-size:var(--fs-md)}header>span{color:var(--text-faint);font-size:var(--fs-xs);margin-left:auto}.value{display:flex;justify-content:space-between;gap:var(--sp-3);font-size:var(--fs-sm);flex-wrap:wrap}.value>span{color:var(--text-dim)}.value strong{font-weight:500}.track{height:var(--sp-2);background:var(--track);border-radius:var(--r-pill);overflow:hidden;margin-top:var(--sp-3)}.track i{display:block;height:100%;background:var(--accent)}.stale .track i{opacity:.45}.freshness,footer{color:var(--text-faint);font-size:var(--fs-xs);line-height:1.6}p{margin:0;overflow-wrap:anywhere}.freshness{margin-top:var(--sp-2)}footer{margin-top:auto}.unavailable{font-size:var(--fs-sm);color:var(--text-dim)}.pace,.source-warning{color:var(--warn)}.pace{font-size:var(--fs-xs);margin-top:var(--sp-2)}.sources{margin-top:var(--sp-5);border-top:1px solid var(--border-soft);font-size:var(--fs-sm);color:var(--text-dim)}summary{cursor:pointer;min-height:var(--control-h);padding-block:var(--sp-3);overflow-wrap:anywhere}summary:focus-visible{outline:2px solid var(--accent);outline-offset:2px}.source-details{display:grid;gap:var(--sp-5);line-height:1.6;padding:var(--sp-4);justify-items:start}.source-details [role=alert]{color:var(--error)}
</style>

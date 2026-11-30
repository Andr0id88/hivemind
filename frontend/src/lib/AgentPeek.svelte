<script lang="ts">
  import { onMount } from 'svelte';
  import type { Agent } from './api/overview';
  import { agentReset } from './agent-reset';
  import { sidebarQuota } from './sidebar-summary';
  import { asOf, human } from './format';
  import AgentIcon from './ui/AgentIcon.svelte';
  import { popup } from './popups.svelte';
  let { id, agents, now, scanned, anchor, combined=false, activity, onenter, onleave }: {
    id:string; agents:Agent[]; now:number; scanned:boolean; anchor:HTMLElement; combined?:boolean;
    activity:(id:string)=>string; onenter:()=>void; onleave:()=>void;
  }=$props();
  let surface:HTMLDivElement|undefined=$state(), left=$state(0), top=$state(0), placed=$state(false);
  const reading=(agent:Agent, index:number)=>{
    const w=agent.windows![index], observed=Date.parse(w.observedAt);
    const state=w.state==='live'&&(!Number.isFinite(observed)||now-observed>300000)?(!Number.isFinite(observed)?'unknown':'stale'):w.state;
    return sidebarQuota({...agent,windows:[{...w,name:w.name.split(' · ')[0],state}]},now,scanned);
  };
  const windowIndexes=(agent:Agent)=>{
    const indexes=(agent.windows??[]).map((_,index)=>index);
    if(!combined)return indexes;
    const primary=indexes.filter(index=>!agent.windows![index].name.includes(' · '));
    return primary.length?[primary.find(index=>!agent.windows![index].unlimited)??primary[0]]:indexes.slice(0,1);
  };
  onMount(()=>{
    const place=()=>{
      if(!surface||!anchor.isConnected)return;
      const a=anchor.getBoundingClientRect(), r=surface.getBoundingClientRect(), gap=8;
      const edge=anchor.closest('aside')?.getBoundingClientRect().right??a.right;
      const right=edge+gap, before=a.left-r.width-gap;
      left=right+r.width<=innerWidth-gap?right:before>=gap?before:Math.max(gap,Math.min(a.left,innerWidth-r.width-gap));
      const beside=right+r.width<=innerWidth-gap||before>=gap;
      top=Math.max(gap,Math.min(beside?a.top:a.bottom+gap,innerHeight-r.height-gap));
      placed=true;
    };
    const observer=new ResizeObserver(place);if(surface)observer.observe(surface);place();window.addEventListener('resize',place);
    return()=>{observer.disconnect();window.removeEventListener('resize',place);};
  });
</script>

<!-- Read-only hover information. Click/Enter on its trigger opens the real view. -->
<div bind:this={surface} use:popup {id} role="tooltip" class="agent-peek" class:placed style:left={`${left}px`} style:top={`${top}px`} onpointerenter={onenter} onpointerleave={onleave}>
  {#if combined}<header class="combined"><strong>Agent capacity</strong><span>Primary account limits · all projects</span></header>{/if}
  {#each agents as a (a.id)}
    <section aria-label={`${a.name} preview`}>
      <header><AgentIcon agent={a.id} framed/><strong>{a.name}</strong><span class="activity">{activity(a.id)}</span></header>
      {#if !combined}<p class="scope">Account quota · all projects{#if a.plan} · {a.plan}{/if}</p>{/if}
      {#if !a.windows?.length}<p class="empty">{sidebarQuota(a,now,scanned).text}</p>{/if}
      {#each windowIndexes(a) as index (a.windows![index].name)}
        {@const w=a.windows![index]}
        {@const q=reading(a,index)}
        {@const reset=agentReset(w,now,!!a.error||!Number.isFinite(Date.parse(w.observedAt))||now-Date.parse(w.observedAt)>300000)}
        {@const note=q.percent!==null&&!q.stale?'':q.note}
        <div class="window" class:stale={q.stale}>
          <div class="value"><span>{w.label||w.name}</span><strong>{q.unlimited?'Unlimited':q.percent===null?q.value:`${Math.round(w.usedPct)}% used`}</strong></div>
          {#if q.percent!==null}<div class="track" aria-hidden="true"><i style:width={`${q.percent}%`}></i></div>{/if}
          <div class="reset"><span>{reset.text}</span>{#if reset.iso}<time datetime={reset.iso} title="Local time">{reset.at}</time>{/if}</div>
          <div class="observation">{#if note}<span>{note}</span>{/if}{#if !combined&&q.percent!==null&&Number.isFinite(Date.parse(w.observedAt))}<span>Observed {asOf(w.observedAt,now)}</span>{/if}</div>
        </div>
      {/each}
      {#if a.error}<p class="warning">Usage could not be refreshed.</p>{:else if a.formatWarning}<p class="warning">Local readings may be incomplete.</p>{/if}
      {#if !combined}<p class="today">Recorded today · {human(a.today.tokens)} tokens · {a.today.sessions} {a.today.sessions===1?'session':'sessions'}{#if a.quotaReason} · {a.today.turns??0} {(a.today.turns??0)===1?'turn':'turns'}{/if}</p>{/if}
    </section>
  {/each}
  <footer>{combined?'Open Agents for all limits and usage history':'Click the agent row for full usage details'}<span>Enter on the row opens · Esc closes preview</span></footer>
</div>
<style>
 .agent-peek{position:fixed;z-index:80;width:min(calc(360px * var(--ui-scale)),calc(100vw - 16px));max-height:calc(100dvh - 16px);overflow:auto;box-sizing:border-box;background:var(--surface-dialog);border:1px solid var(--border-dialog);border-radius:var(--r-lg);box-shadow:var(--shadow-dialog);padding:var(--sp-7);color:var(--text);visibility:hidden;display:grid;gap:var(--sp-5)}
 .reset{display:flex;justify-content:space-between;flex-wrap:wrap;gap:var(--sp-2) var(--sp-4);margin-top:var(--sp-3);font-size:var(--fs-xs);line-height:1.6;color:var(--text)}.reset time{color:var(--text-dim);font-variant-numeric:tabular-nums;white-space:nowrap}
 .placed{visibility:visible}section{min-width:0}section+section{border-top:1px solid var(--border-soft);padding-top:var(--sp-5)}header{display:flex;align-items:center;gap:var(--sp-4);flex-wrap:wrap}header strong{font-size:var(--fs-md);font-weight:600}.activity{margin-left:auto;color:var(--text-dim);font-size:var(--fs-xs)}.scope,.today,.observation,.combined span{font-size:var(--fs-xs);color:var(--text-dim);line-height:1.6}.scope{margin-top:var(--sp-3)}p{margin:0;overflow-wrap:anywhere}.window{margin-top:var(--sp-6)}.value{display:flex;justify-content:space-between;gap:var(--sp-4);font-size:var(--fs-sm)}.value strong{font-weight:550;white-space:nowrap}.value>span{color:var(--text-dim);overflow-wrap:anywhere}.track{height:var(--sp-2);margin-top:var(--sp-3);border-radius:var(--r-pill);background:var(--track);overflow:hidden}.track i{display:block;height:100%;background:var(--accent)}.stale .track i{opacity:.45}.observation{display:flex;justify-content:space-between;flex-wrap:wrap;gap:var(--sp-2);margin-top:var(--sp-2)}.today{margin-top:var(--sp-6)}.warning{color:var(--warn);font-size:var(--fs-xs);margin-top:var(--sp-4)}.empty{font-size:var(--fs-sm);color:var(--text-dim);margin-top:var(--sp-4)}footer{display:grid;gap:var(--sp-2);border-top:1px solid var(--border-soft);padding-top:var(--sp-4);font-size:var(--fs-xs);color:var(--accent)}footer span{color:var(--text-faint)}.combined{display:grid;gap:var(--sp-2)}
</style>

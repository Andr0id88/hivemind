<script lang="ts">
 import { untrack } from 'svelte';
 import { agentName } from './agents';
 import { inbox, type InboxItem } from './inbox.svelte';
 import { conflicts } from './conflicts.svelte';
 import { errText } from './api/rpc';
 import { base, ago } from './format';
 import { planLine, elapsed } from './progress';
 import { nav } from './nav.svelte';
 import AgentIcon from './ui/AgentIcon.svelte';
 import ContextGauge from './ContextGauge.svelte';
 import TerminalThumbnail from './TerminalThumbnail.svelte';
 import OverviewTerminals from './OverviewTerminals.svelte';
 import {inProject} from './project.svelte';
 import Panel from './ui/Panel.svelte';
 import Button from './ui/Button.svelte';
 import Notice from './ui/Notice.svelte';
 import ReadFailure from './ui/ReadFailure.svelte';
 import Placeholder from './ui/Placeholder.svelte';
 let {items,now,initialMode='list'}:{items:InboxItem[];now:number;initialMode?:'list'|'focus'|'grid'}=$props();
 let mode=$state(untrack(()=>initialMode)),selected=$state('');
 let error=$state(''), opening=$state(''), previews=$state(true), paused=$state(false);
 const key=(i:InboxItem)=>JSON.stringify([i.agent,i.session]);
 const displayItems=$derived(mode==='list'&&previews?items.filter(i=>i.pane):items);
 const conversations=$derived(mode==='list'&&previews?items.filter(i=>!i.pane):[]);
 const current=$derived(items.find(i=>key(i)===selected)??items[0]);
 async function show(i:InboxItem){if(opening)return;error='';opening=i.agent+i.session;try{await inbox.show(i)}catch(e){error=errText(e)}finally{opening=''}}
 const needsAttention=(item:InboxItem)=>!item.stale && ['permission','idle','failed'].includes(item.state);
 function stateLabel(i:InboxItem){
  if(i.stale)return 'Not verified';
  if(i.state==='permission')return i.exact?'Permission requested':'May need attention';
  if(i.state==='idle')return 'Waiting for you';
  if(i.state==='working')return 'Working';
  if(i.state==='pending')return 'Starting';
  if(i.state==='failed')return 'Failed';
  return 'Ready';
 }
</script>
{#snippet card(item:InboxItem,large=false)}
 <div class="card-layout" class:with-screen={previews&&!!item.pane}><div class="session-summary">
 <div class="identity">
  <AgentIcon agent={item.agent} framed/><strong>{agentName(item.agent)}</strong>
  <h4>{item.title || base(item.project) || 'Untitled session'}</h4>
  <span class="project" title={item.project}>{base(item.project) || 'Project unknown'}</span>
  <span class="state" class:attention={needsAttention(item)}>{stateLabel(item)}</span>
 </div>
 <div class="work"><p>{item.activity || item.why || inbox.line(item,ago(item.since,now).replace(' ago',''))}</p>
  {#if item.state==='permission'&&!item.exact}<p class="source">Inferred from inactivity. Inspect the terminal to confirm.</p>{/if}
  {#if item.discovery==='codex-daemon'}<p class="source">{item.stale?'Last observed through Codex; current activity is not verified.':'Active conversation reported by Codex.'} Terminal mapping unavailable.</p>{/if}
  {#if item.plan}<p class="source">Reported plan: {planLine(item.plan)}. Completion is not a check result.</p>{/if}
  {#if item.running?.length}<details class="background"><summary>{item.running.length} background {item.running.length===1?'activity':'activities'}</summary>{#each item.running as task}<p>{task.label} · {task.activity} · {elapsed(task.since,now)}</p>{/each}</details>{/if}
 </div>
 <div class="actions">{#if !previews||!item.pane}<Button data-item size="sm" disabled={!!opening} onclick={()=>show(item)}>{opening===item.agent+item.session?'Opening…':item.pane?'Open terminal':'Open session'}</Button>{/if}<ContextGauge compact value={item.context ? {...item.context,stale:item.context.stale||!!inbox.error||!!item.stale,error:inbox.error||item.context.error} : undefined} agent={item.agent} {now}/></div>
 </div>
 <div class="session-capture"> {#if previews&&item.pane}<TerminalThumbnail presentation="overview" agent={item.agent} session={item.session} identity={JSON.stringify([item.pid,item.pane])} enabled={!!item.pane&&!inbox.error&&!item.stale} {paused} {large} title={item.title||agentName(item.agent)} onopen={item.pane?()=>show(item):undefined}/>{/if}
</div></div>
{/snippet}
<Panel>
 {#snippet head()}<div class="heading"><div><h3>Live sessions</h3><p>{items.length} {items.length===1?'session':'sessions'} in this scope</p></div><div class="controls"><div class="modes" role="group" aria-label="Session layout"><Button size="sm" aria-pressed={mode==='list'} onclick={()=>mode='list'}>List</Button><Button size="sm" aria-pressed={mode==='focus'} onclick={()=>mode='focus'}>Focus</Button><Button size="sm" aria-pressed={mode==='grid'} onclick={()=>mode='grid'}>Grid</Button></div><Button size="sm" variant="ghost" onclick={()=>previews=!previews}>{previews?'Hide previews':'Show previews'}</Button>{#if previews}<Button size="sm" variant="ghost" onclick={()=>paused=!paused}>{paused?'Resume previews':'Pause previews'}</Button>{/if}<Button size="sm" onclick={()=>nav.newTerminal=true}>New terminal</Button></div></div>{/snippet}
 {#if inbox.error}<ReadFailure what="live sessions" error={inbox.error} retry={()=>inbox.refresh()} retained={items.length>0}/>{/if}
 {#if inbox.discovery?.error}<ReadFailure what="Codex discovery" error={inbox.discovery.error} retry={()=>inbox.refresh()} retained={items.some(i=>i.discovery==='codex-daemon')}/>{/if}

 {#if conflicts.error}<ReadFailure what="worktree conflicts" error={conflicts.error} retry={()=>conflicts.refresh()} retained={conflicts.all.length>0}/>{/if}
 {#if error}<Notice>{error}</Notice>{/if}
 {#if !inbox.loaded}<Placeholder>Reading live sessions…</Placeholder>
 {:else if !items.length && !inbox.error && !inbox.discovery?.error && !inbox.terminalError && !inbox.terminals.some(t=>inProject(t.project))}<Placeholder>No running agents in this scope. Open a terminal to begin.</Placeholder>{/if}
 <div class="running-layout">
 {#if mode==='focus' && current}
  <div class="focus-layout">
   <ul class="roster" aria-label="Running agents, those that need you first">
    {#each items as item (key(item))}<li><button class:selected={key(current)===key(item)} aria-pressed={key(current)===key(item)} onclick={()=>selected=key(item)}><span class="roster-head"><AgentIcon agent={item.agent}/><strong>{agentName(item.agent)}</strong><span>{stateLabel(item)}</span></span><span class="roster-title">{item.title||base(item.project)||'Untitled session'}</span><small>{base(item.project)||'Project unknown'}</small></button></li>{/each}
   </ul>
   <section class="inspector" aria-label="Selected session">{@render card(current,true)}</section>
  </div>
 {:else}
  <ul class="grid" class:list={mode==='list'} aria-label="Running agents, those that need you first" data-list>
   {#each displayItems as item (key(item))}<li class:attention={needsAttention(item)}>{@render card(item)}</li>{/each}
  </ul>
 {/if}
 </div>
 <OverviewTerminals {previews} {paused} {mode}/>
 {#if conversations.length}
 <section class="conversations" aria-label="Conversations without a terminal link">
  <div class="conversation-heading"><h3>Conversation activity</h3><span>Terminal links are unavailable for these sessions.</span></div>
  <ul>{#each conversations as item (key(item))}<li><AgentIcon agent={item.agent}/><div><strong>{item.title||agentName(item.agent)}</strong><span>{agentName(item.agent)} · {base(item.project)} · {stateLabel(item)}</span>
   {#if item.stale}<span>Last observed activity; discovery unavailable.</span>{/if}
   {#if item.state==='permission'&&!item.exact}<span>Inferred from inactivity. Inspect the session to confirm.</span>{/if}
   {#if item.plan||item.running?.length||item.activity||item.why}<details class="background"><summary>Activity details</summary><p>{item.activity||item.why}</p>{#if item.plan}<p>Reported plan: {planLine(item.plan)}. Completion is not a check result.</p>{/if}{#each item.running??[] as task}<p>{task.label} · {task.activity} · {elapsed(task.since,now)}</p>{/each}</details>{/if}
  </div><ContextGauge compact value={item.context ? {...item.context,stale:item.context.stale||!!inbox.error||!!item.stale,error:inbox.error||item.context.error} : undefined} agent={item.agent} {now}/><Button size="sm" disabled={!!opening} onclick={()=>show(item)}>Open session</Button></li>{/each}</ul>
 </section>{/if}
 {#if inbox.discovery?.limited}<details class="discovery-note"><summary>About conversation and terminal matching</summary><p>Codex reports active conversations separately from its terminal screens. Idle conversations are not reported. A terminal is only linked to a conversation when its identity can be verified.</p></details>{/if}
 {#each conflicts.all.filter(c=>items.some(i=>conflicts.ofWorktree(i.project).includes(c))) as c (c.a.id+c.b.id+c.file)}<Notice kind="warn">{c.message}</Notice>{/each}
</Panel>
<style>
 .conversations{margin-top:var(--sp-8);border-top:1px solid var(--border-soft);padding-top:var(--sp-6)}.conversation-heading{display:flex;gap:var(--sp-5);align-items:baseline;flex-wrap:wrap;margin-bottom:var(--sp-5)}.conversation-heading span{color:var(--text-dim);font-size:var(--fs-xs)}.conversations ul{display:grid;gap:var(--sp-3)}.conversations li{display:flex;align-items:center;flex-wrap:wrap;gap:var(--sp-6);padding:var(--sp-5);border:1px solid var(--border-soft);border-radius:var(--r-md)}.conversations li>div{flex:1;min-width:min(100%,160px)}.conversations strong{display:block;font-size:var(--fs-sm)}.conversations li span{display:block;font-size:var(--fs-xs);color:var(--text-dim);margin-top:var(--sp-2)}
 .grid.list .identity{display:grid;grid-template-columns:auto minmax(0,1fr);column-gap:var(--sp-4);row-gap:var(--sp-4)}
 .grid.list .identity :global(.agent-icon){width:calc(29px * var(--ui-scale));height:calc(29px * var(--ui-scale))}
 .grid.list .identity strong{color:var(--text-dim);overflow-wrap:anywhere}
 .grid.list .identity h4,.grid.list .identity .project,.grid.list .identity .state{grid-column:1/-1;order:0}
 .grid.list .identity h4{font-size:var(--fs-num);font-weight:600;line-height:1.25;margin:var(--sp-2) 0 0}
 .grid.list .identity .project{font-family:var(--mono);color:var(--accent)}
 .grid.list .identity .state{margin:var(--sp-3) 0 0;justify-self:start;display:flex;align-items:center;gap:var(--sp-3);max-width:100%;overflow-wrap:anywhere}
 .grid.list .identity .state::before{content:"";flex:none;width:var(--sp-3);height:var(--sp-3);border-radius:50%;background:currentColor}
 .grid.list .actions{border-top:1px solid var(--border-soft);padding-top:var(--sp-5)}
 .grid.list{grid-template-columns:repeat(auto-fit,minmax(min(100%,960px),1fr))}
 .card-layout,.session-summary{display:flex;flex-direction:column;gap:var(--sp-4);min-width:0}.session-summary{height:100%}.session-capture{min-width:0}.session-capture:empty{display:none}
 .grid.list>li{border-color:var(--control-border);border-radius:var(--sp-8);padding:var(--sp-4) var(--sp-6);background:var(--control-surface)}
 @container(min-width:680px){.list .card-layout.with-screen{display:grid;grid-template-columns:max(24%,calc(170px * var(--ui-scale))) minmax(0,1fr);gap:var(--sp-6)}.list .session-summary{padding-right:var(--sp-5);border-right:1px solid var(--border-soft)}}


 .discovery-note{font-size:var(--fs-xs);color:var(--text-dim);line-height:1.6;margin:0 0 var(--sp-4)}.heading{display:flex;justify-content:space-between;align-items:start;gap:var(--sp-4);flex-wrap:wrap}.heading p{font-size:var(--fs-xs);color:var(--text-faint);margin:var(--sp-2) 0 var(--sp-4)}.controls,.modes{display:flex;gap:var(--sp-2);flex-wrap:wrap}.modes :global([aria-pressed=true]){border-color:var(--accent);background:var(--bg-hover)}.running-layout{container-type:inline-size}ul{list-style:none;margin:0;padding:0}.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,calc(480px * var(--ui-scale))),1fr));gap:var(--sp-5)}.grid>li,.inspector{display:flex;flex-direction:column;gap:var(--sp-4);padding:var(--sp-5);min-width:0;border:1px solid var(--border-soft);border-radius:var(--r-md);background:var(--bg-panel)}.grid>li.attention{border-left:3px solid var(--warn)}.focus-layout{display:grid;grid-template-columns:minmax(0,calc(280px * var(--ui-scale))) minmax(0,1fr);gap:var(--sp-5)}.roster{display:flex;flex-direction:column;gap:var(--sp-2)}.roster button{display:flex;flex-direction:column;gap:var(--sp-3);width:100%;text-align:left;background:var(--surface-panel);border:1px solid var(--border-soft);border-radius:var(--r-md);color:var(--text);padding:var(--sp-4);font:inherit;cursor:pointer}.roster button:hover{background:var(--bg-hover)}.roster button.selected{border-color:var(--accent);background:var(--bg-hover)}.roster button:focus-visible{outline:2px solid var(--accent);outline-offset:2px}.roster-head{display:flex;align-items:center;gap:var(--sp-2);font-size:var(--fs-xs);flex-wrap:wrap}.roster-head>span{margin-left:auto;color:var(--text-dim)}.roster-title{font-size:var(--fs-sm);overflow-wrap:anywhere}.roster small{font-size:var(--fs-xs);color:var(--text-faint);overflow-wrap:anywhere}.identity{display:flex;align-items:center;gap:var(--sp-3);flex-wrap:wrap;font-size:var(--fs-sm)}.identity strong{font-weight:550}.state{margin-left:auto;font-size:var(--fs-xs);color:var(--text-dim);padding:var(--sp-1) var(--sp-3);border:1px solid var(--border-soft);border-radius:var(--r-pill)}.state.attention{color:var(--warn)}.project{order:1;color:var(--text-faint);font-size:var(--fs-xs);overflow-wrap:anywhere;width:100%}h4{order:2;width:100%;font-size:var(--fs-md);font-weight:500;margin:0 0 var(--sp-2);overflow-wrap:anywhere}.work p{margin:0;color:var(--text-dim);font-size:var(--fs-sm);line-height:1.6;overflow-wrap:anywhere}.work .source{font-size:var(--fs-xs);color:var(--text-faint);margin-top:var(--sp-3)}.actions{display:flex;gap:var(--sp-3);align-items:center;justify-content:space-between;min-width:0;flex-wrap:wrap;margin-top:auto}.background{font-size:var(--fs-xs);color:var(--text-dim);margin-top:var(--sp-3)}summary{cursor:pointer;min-height:var(--control-h-sm)}summary:focus-visible{outline:2px solid var(--accent);outline-offset:2px}@container(max-width:700px){.focus-layout{grid-template-columns:1fr}.roster{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,220px),1fr))}}@container(max-width:400px){.grid>li,.inspector{padding:var(--sp-3)}.state{margin-left:0}}
</style>

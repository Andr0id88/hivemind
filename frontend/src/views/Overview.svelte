<script lang="ts">
 import { onMount } from 'svelte';
 import { Events } from '@wailsio/runtime';
 import Analytics from './Analytics.svelte';
 import ControlHeader from '../lib/ui/ControlHeader.svelte';
 import Tabs from '../lib/ui/Tabs.svelte';
 import Panel from '../lib/ui/Panel.svelte';
 import Button from '../lib/ui/Button.svelte';
 import ReadFailure from '../lib/ui/ReadFailure.svelte';
 import Placeholder from '../lib/ui/Placeholder.svelte';
 import EmptyState from '../lib/ui/EmptyState.svelte';
 import Notice from '../lib/ui/Notice.svelte';
 import OverviewRunning from '../lib/OverviewRunning.svelte';
 import OverviewCapacity from '../lib/OverviewCapacity.svelte';
 import DailyChart from '../lib/DailyChart.svelte';
 import WeeklyBudgets from '../lib/WeeklyBudgets.svelte';
 import AgentIcon from '../lib/ui/AgentIcon.svelte';
 import { health } from '../lib/api/installhealth';
 import { getStatus, type Status } from '../lib/api/overview';
 import { listTasks, type Task } from '../lib/api/tasks';
 import { inbox } from '../lib/inbox.svelte';
 import { needsOrder } from '../lib/needs';
 import { nav, openSession } from '../lib/nav.svelte';
 import { project, inProject } from '../lib/project.svelte';
 import { go } from '../lib/keys/global';
 import { errText } from '../lib/api/rpc';
 import { ago, base } from '../lib/format';
 let {status,now,statusError='',retryStatus=()=>{}}:{status:Status|null;now:number;statusError?:string;retryStatus?:()=>void|Promise<unknown>}=$props();
 let scoped=$state<{dir:string;status:Status}|null>(null), error=$state(''), retryReads=$state(0);
 let initialSetup=$state(false),healthError=$state('');
 let tasks=$state<Task[]|null>(null),taskError=$state(''),actionError=$state(''),opening=$state(false);
 const overview=$derived(project.dir?(scoped?.dir===project.dir?scoped.status:null):status);
 const running=$derived(needsFirst(inbox.all.filter(i=>inProject(i.project))));
 const waiting=$derived(needsOrder(inbox.attention.filter(i=>inProject(i.project))));
 const scopedTasks=$derived((tasks??[]).filter(t=>inProject(t.repo)));
 const checked=$derived(taskError?[]:scopedTasks.filter(t=>t.state==='open'&&t.checkReady));
 const outcomes=$derived(scopedTasks.filter(t=>t.state==='merged'||t.state==='discarded').slice(0,4));
 const showHealth=()=>{nav.settingsGroup='Health';go('settings')};
 function needsFirst<T extends {state:string}>(items:T[]){return [...items].sort((a,b)=>Number(b.state==='permission'||b.state==='idle')-Number(a.state==='permission'||a.state==='idle'))}
 function openTask(t:Task){nav.workTask=t.id;nav.workTab='tasks';go('tasks')}
 function tab(){return nav.overviewTab}
 function setTab(value:string){nav.overviewTab=value==='usage'?'usage':'live';nav.view=value==='usage'?'analytics':'overview'}
 async function showNext(){if(opening||!waiting[0])return;opening=true;actionError='';try{await inbox.show(waiting[0])}catch(e){actionError=errText(e)}finally{opening=false}}
 let reloadTasks:()=>Promise<void>=async()=>{};
 onMount(()=>{
  let cancelled=false,reading=false;
  health.get().then(v=>{if(!cancelled)initialSetup=!!v?.initialSetup}).catch(e=>{if(!cancelled)healthError=errText(e)});
  reloadTasks=async()=>{if(reading)return;reading=true;try{const rows=await listTasks();if(!cancelled){tasks=rows??[];taskError=''}}catch(e){if(!cancelled)taskError=errText(e)}finally{reading=false}};
  void reloadTasks();
  const off=[Events.On('board:changed',()=>void reloadTasks()),Events.On('inbox:changed',()=>void reloadTasks())];
  const timer=setInterval(()=>void reloadTasks(),30000);
  return()=>{cancelled=true;clearInterval(timer);off.forEach(f=>f())};
 });
 $effect(()=>{
  const dir=project.dir;void status;void retryReads;
  let cancelled=false;error='';
  if(dir)getStatus(dir).then(value=>{if(!cancelled)scoped={dir,status:value}}).catch(e=>{if(!cancelled)error=errText(e)});
  else scoped=null;
  return()=>{cancelled=true};
 });
</script>
<div class="content control-center">
 <ControlHeader title="Overview" section="Control center" description="Live control of your agents. Monitor their work and jump into any terminal." scope/>
 <Tabs label="Overview" items={[{id:'live',label:'Live'},{id:'usage',label:'Usage & history'}]} bind:value={tab,setTab}/>
 {#if nav.overviewTab==='usage'}
  <div role="tabpanel" tabindex="0" aria-label="Usage & history" class="usage"><Analytics embedded/>
   {#if overview?.daily?.length}<Panel title="Daily recorded usage" hint="Last 14 days in the selected project scope."><DailyChart days={overview.daily} agents={overview.agents}/></Panel>{/if}
   {#if error||statusError}<ReadFailure what="daily history" error={error||statusError} retry={()=>{retryReads++;return retryStatus()}} retained={!!overview}/>{/if}
  </div>
 {:else}
  <div role="tabpanel" tabindex="0" aria-label="Live" class="live">
   <div class="overview-columns"><div class="primary">
   {#if waiting.length||checked.length||!inbox.loaded||inbox.error||inbox.discovery?.error}
   <div class="attention-strip">
     <Panel title="Your next action">
      {#if actionError}<Notice>{actionError}</Notice>{/if}
      <div class="next-action">
      {#if waiting.length}
       {@const item=waiting[0]}
       <div class="action-copy"><p class="action-title">{item.state==='permission'?(item.exact?'Permission requested':'Inspect a possible request'):item.state==='failed'?'Review failed work':'Continue the conversation'}</p><p class="task-name">{item.title || base(item.project)}</p><p class="muted">{item.state==='idle'?'Waiting for input; work still needs review.':item.why || 'Open the source to review what happened.'}{waiting.length>1?` · ${waiting.length-1} more waiting in this scope.`:''}</p></div>
       <Button onclick={showNext} disabled={opening}>{opening?'Opening…':item.state==='failed'?'Review work':item.pane?'Open terminal':'Open session'}</Button>
      {:else if !inbox.loaded}<Placeholder>Reading requests…</Placeholder>
      {:else if inbox.error||inbox.discovery?.error}<p class="muted">Live requests could not be fully refreshed. Review the read failure beside Live sessions.</p>
      {:else if checked.length}<div class="action-copy"><p class="action-title">Recorded checks passed</p><p class="task-name">{checked[0].title}</p><p class="muted">Review the current diff and check evidence before integrating.</p></div><Button onclick={()=>openTask(checked[0])}>Review checks & diff</Button>
      {:else}<p class="muted">No waiting requests were reported in this scope.</p>{/if}
      {#if checked.length && waiting.length}<div class="checks"><p class="muted">{checked.length} {checked.length===1?'task has':'tasks have'} passing recorded checks.</p><Button size="sm" onclick={()=>openTask(checked[0])}>Review checked work</Button></div>{/if}
      </div>
     </Panel>
   </div>
   {/if}
   <OverviewRunning items={running} {now}/>
   <div class="outcome-section">
     <Panel title="Task outcomes">
      {#if taskError}<ReadFailure what="task evidence" error={taskError} retry={()=>reloadTasks()} retained={tasks!==null}/>{/if}
      {#if !tasks&&!taskError}<Placeholder>Reading recorded outcomes…</Placeholder>
      {:else if !outcomes.length&&!taskError}<p class="muted">No merged or discarded tasks recorded in this scope.</p>{/if}
      {#each outcomes as t (t.id)}<button class="outcome" onclick={()=>openTask(t)}><span>{t.title}</span><small>{t.state==='merged'?'Merged':'Discarded'}{t.integrationSha?` · ${t.integrationSha.slice(0,8)}`:''}</small></button>{/each}
     </Panel>

   </div>
   {#if initialSetup}<EmptyState compact title="Check what Hivemind found" description="No session files are indexed yet. Review available agents and data sources." action="Installation health" onaction={showHealth}/>{:else if healthError}<Notice>Could not read install health: {healthError} <button class="text-button" onclick={showHealth}>Installation health</button></Notice>{/if}
   {#if statusError}<ReadFailure what="account status" error={statusError} retry={retryStatus} retained={!!status}/>{/if}
   {#if error}<ReadFailure what="project history" {error} retry={()=>{retryReads++}} retained={!!overview}/>{/if}
   <WeeklyBudgets warningsOnly refresh={status}/>
   </div>
   <aside class="control-column" aria-label="Workspace controls">
    <Panel title="Mission control" hint={project.dir?base(project.dir):'All projects'}>
     <div class="mission-agents" aria-label="Agent activity">{#each (status?.agents??[]).filter(a=>a.found) as a (a.id)}{@const sessions=running.filter(i=>i.agent===a.id)}{@const uncertain=!!inbox.error||!inbox.loaded||sessions.some(i=>i.stale)||(a.id==='codex'&&(!inbox.discovery||!!inbox.discovery.error||inbox.discovery.stale))}<div><AgentIcon agent={a.id}/><strong>{a.name}</strong><span class:working={!uncertain&&sessions.some(i=>i.state==='working')}>{uncertain?'Not verified':sessions.length?`${sessions.length} active`:'No active session reported'}</span></div>{/each}</div>
     <div class="quick-actions"><Button onclick={()=>nav.newTerminal=true}>New terminal</Button><Button onclick={()=>go('hive')}>Open Work</Button><Button onclick={()=>go('sessions')}>Browse sessions</Button><Button onclick={showHealth}>Installation health</Button></div>
     {#if inbox.loaded&&!inbox.error&&!inbox.discovery?.error&&!waiting.length}<p class="muted">No waiting requests were reported in this scope.</p>{/if}
     <p class="source-status">{status?.scanning?'Scanning local sources…':status?.lastScan?`Last scan ${ago(status.lastScan,now)}`:'Scan time unavailable'}</p>
    </Panel>
    {#if status}<OverviewCapacity agents={status.agents} {now} scanned={!!status.lastScan&&!status.scanning} tapEnabled={status.tapEnabled} onhealth={showHealth}/>{:else if !statusError}<Placeholder>Reading account sources…</Placeholder>{/if}
   {#if overview?.recent?.length}
    <section class="recent" aria-label="Recent sessions"><div class="section-head"><h3>Recent sessions</h3><Button size="sm" variant="ghost" onclick={()=>go('sessions')}>Browse sessions</Button></div><div class="sessions" data-list>
     {#each overview.recent as s (s.agent+s.id)}<button data-item onclick={()=>openSession(s.agent,s.id)}><AgentIcon agent={s.agent}/><span>{base(s.project)||'Project unknown'}<small>{s.model || s.agent}</small></span><time datetime={s.last}>{ago(s.last,now)}</time></button>{/each}
    </div></section>
   {/if}
   </aside></div>
  </div>
 {/if}
</div>
<style>
 .mission-agents{display:flex;flex-direction:column;margin-block:var(--sp-6)}.mission-agents>div{display:flex;align-items:center;gap:var(--sp-5);padding-block:var(--sp-6);border-bottom:1px solid var(--border-soft);min-width:0}.mission-agents strong{font-size:var(--fs-sm);font-weight:550}.mission-agents span{margin-left:auto;color:var(--text-dim);font-size:var(--fs-xs);text-align:right}.mission-agents .working{color:var(--accent)}
 .overview-columns{display:grid;grid-template-columns:minmax(0,1fr) minmax(calc(320px * var(--ui-scale)),24%);gap:var(--sp-8);align-items:start;min-width:0}
 .primary,.control-column{display:flex;flex-direction:column;gap:var(--sp-6);min-width:0}
 .quick-actions{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:var(--sp-3);margin-top:var(--sp-4)}
 .source-status{font-size:var(--fs-xs);color:var(--text-faint);margin:var(--sp-4) 0 0}
 .control-column .sessions{grid-template-columns:minmax(0,1fr)}
 .control-column .recent{padding:var(--sp-5);border:1px solid var(--border-soft);border-radius:var(--r-lg);background:var(--surface-panel)}
 @container workspace (max-width:1100px){.overview-columns{grid-template-columns:minmax(0,1fr)}.control-column{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,calc(var(--sp-20) * 8)),1fr))}}

 .content{flex:1;width:100%;max-width:none;box-sizing:border-box;min-width:0;overflow-y:auto;padding:var(--sp-10);display:flex;flex-direction:column;gap:var(--sp-7);background:var(--surface-workspace)}.usage{display:flex;flex-direction:column;gap:var(--sp-7)}.live{display:flex;flex-direction:column;gap:var(--sp-8);min-width:0}.attention-strip{min-width:0}.attention-strip :global(.panel){border-left:2px solid var(--accent)}.action-title{color:var(--warn);font-size:var(--fs-sm);margin:var(--sp-4) 0}.task-name{font-size:var(--fs-md);font-weight:500;overflow-wrap:anywhere;margin:var(--sp-2) 0}.muted{margin:var(--sp-3) 0;font-size:var(--fs-sm);line-height:1.6;color:var(--text-dim);overflow-wrap:anywhere}.next-action{display:flex;gap:var(--sp-6);align-items:center;flex-wrap:wrap}.action-copy{flex:1;min-width:min(100%,240px)}.checks{border-left:1px solid var(--border-soft);padding-left:var(--sp-5)}.outcome{display:flex;flex-direction:column;gap:var(--sp-2);width:100%;padding:var(--sp-4) 0;text-align:left;border:0;border-bottom:1px solid var(--border-soft);background:none;color:var(--text);font:var(--fs-sm) var(--font);cursor:pointer;overflow-wrap:anywhere}.outcome small{color:var(--text-faint);font-size:var(--fs-xs)}.outcome:hover,.sessions button:hover{background:var(--bg-hover)}button:focus-visible{outline:2px solid var(--accent);outline-offset:2px}.text-button{color:var(--accent);font:inherit;background:none;border:0;cursor:pointer}.section-head{display:flex;justify-content:space-between;align-items:center;gap:var(--sp-3);flex-wrap:wrap;margin-bottom:var(--sp-4)}h3{margin:0;font-size:var(--fs-lg);font-weight:550;color:var(--text-section)}.sessions{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,calc(260px * var(--ui-scale))),1fr));gap:var(--sp-3)}.sessions button{display:flex;align-items:center;gap:var(--sp-3);background:var(--surface-panel);border:1px solid var(--border-soft);border-radius:var(--r-md);padding:var(--sp-4);color:var(--text);font:var(--fs-sm) var(--font);text-align:left;cursor:pointer;min-width:0}.sessions button>span{min-width:0;overflow-wrap:anywhere}.sessions small{display:block;color:var(--text-faint);font-size:var(--fs-xs);margin-top:var(--sp-1)}time{margin-left:auto;color:var(--text-faint);font-size:var(--fs-xs);white-space:nowrap}[role=tabpanel]{min-width:0}@media(max-width:700px){.content{padding:var(--sp-6)}}
</style>

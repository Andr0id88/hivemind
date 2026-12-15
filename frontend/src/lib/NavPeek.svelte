<script lang="ts">
  import { onMount, tick } from 'svelte';
  import type { Status, SessionRow } from './api/overview';
  import { listSessions } from './api/overview';
  import { listTasks, type Task } from './api/tasks';
  import { getBoard, type Board } from './api/board';
  import { brainStatus, brainHealth, searchNotes, type BrainStatus, type Problem, type NoteView } from './api/brain';
  import { errText } from './api/rpc';
  import { base, ago } from './format';
  import { agentName } from './agents';
  import { sidebarQuota } from './sidebar-summary';
  import { nav, openSession } from './nav.svelte';
  import { go } from './keys/global';
  import { inbox, type InboxItem } from './inbox.svelte';
  import { project, inProject } from './project.svelte';
  import { previewItemLabel } from './preview-library';
  import { previews } from './previews.svelte';
  import { terminals } from './terminals.svelte';
  import { popup } from './popups.svelte';
  import AgentIcon from './ui/AgentIcon.svelte';
  import Icon from './ui/Icon.svelte';
  import TerminalThumbnail from './TerminalThumbnail.svelte';
  import {jumpUnlinkedTerminal,type UnlinkedTerminal} from './api/terminal-thumbnail';

  let { id, view, now, status, anchor, onenter, onleave, onfocus, onblur, onclose, onopenview, onpreview }: {
    id:string; view:string; now:number; status:Status|null; anchor:HTMLElement;
    onenter:()=>void; onleave:()=>void; onfocus:()=>void; onblur:()=>void;
    onclose:()=>void; onopenview:()=>void; onpreview:(id:string)=>Promise<void>;
  }=$props();
  let surface:HTMLDivElement|undefined=$state(),left=$state(0),top=$state(0),placed=$state(false);
  let loading=$state(true),errors=$state<Record<string,string>>({}),brokenImages=$state<Record<string,boolean>>({});
  let tasks=$state<Task[]|null>(null),board=$state<Board|null>(null),sessions=$state<SessionRow[]|null>(null);
  let memory=$state<BrainStatus|null>(null),health=$state<Problem[]|null>(null),notes=$state<NoteView[]|null>(null);
  let terminal=$state<Awaited<ReturnType<typeof terminals.context>>>(null);
  const titles:Record<string,string>={needs:'Needs you',overview:'Overview',hive:'Work',tasks:'Work',terminals:'Terminals',previews:'Previews',sessions:'Sessions',brain:'Knowledge',config:'Knowledge',settings:'Settings'};
  const title=$derived(titles[view]??view);
  const scope=$derived(project.dir?base(project.dir):'All projects');
  const live=$derived(inbox.all.filter(i=>inProject(i.project)));
  const terminalTargets=$derived(inbox.terminals.filter(t=>inProject(t.project)));
  const waiting=$derived(inbox.waiting.filter(i=>inProject(i.project)));
  const attention=$derived(inbox.waiting);
  const currentTasks=$derived((tasks??[]).filter(t=>inProject(t.repo)&&t.state==='open'));
  const queued=$derived((board?.items??[]).filter(t=>inProject(t.repo)&&t.state==='queued'));
  const terminalItem=$derived.by(()=>{
    if(!terminal?.pane)return undefined;
    // context().pane belongs to this app's workspace. In the live map only
    // workspace panes carry a socket; default-server panes must not collide.
    // Codex may not export a session ID, so use one exact pane match instead.
    const current=terminal,candidates=inbox.all.filter(i=>i.pane?.id===current.pane&&!!i.pane.socket&&(!current.agent||i.agent===current.agent)&&(!current.session||i.session===current.session));
    return candidates.length===1?candidates[0]:undefined;
  });
  const previewSets=$derived(previews.history.slice(0,4));
  let opening=$state(''),actionError=$state('');
  const sessionTitle=(item:InboxItem)=>item.title||base(item.project)||agentName(item.agent);
  const paneUnique=(item:InboxItem)=>!!item.pane&&inbox.all.filter(other=>other.pane?.id===item.pane?.id&&other.pane?.socket===item.pane?.socket).length===1;
  const location=(item:InboxItem)=>item.stale?'Not verified · Open session details':item.discovery==='codex-daemon'?'Codex daemon · Terminal mapping unavailable':!item.pane?'Outside tmux · Open session details':!paneUnique(item)?'Terminal mapping is ambiguous · Open session details':item.pane.socket?'Workspace terminal':'External tmux terminal';
  async function activate(key:string,action:()=>void|Promise<void>){
    if(opening)return;opening=key;actionError='';
    try{await action();onclose()}catch(e){actionError=errText(e)}finally{opening=''}
  }
  const showSession=(item:InboxItem)=>activate(item.agent+item.session,()=>item.source==='board'||paneUnique(item)?inbox.show(item):openSession(item.agent,item.session));
  const showTask=(id:string)=>activate(id,()=>{nav.workTask=id;nav.workTab='tasks';go('tasks')});
  const terminalTitle=(t:UnlinkedTerminal)=>`${agentName(t.agent)} terminal ${t.pane.id}`;
  const showTerminal=(t:UnlinkedTerminal)=>activate(t.id,async()=>{await jumpUnlinkedTerminal(t.id);await terminals.workspace();go('terminals')});
  const showNote=(path:string)=>activate(path,()=>{nav.brainNote=path;go('brain')});
  function keydown(e:KeyboardEvent){
    // A nonmodal panel joins its trigger's tab sequence without trapping focus.
    if(e.key!=='Tab'||!surface)return;
    const buttons=[...surface.querySelectorAll<HTMLElement>('button:not(:disabled),a[href]')];
    if((e.shiftKey&&document.activeElement===buttons[0])||(!e.shiftKey&&document.activeElement===buttons.at(-1))){
      e.preventDefault();e.stopPropagation();
      const next=[...anchor.closest('aside')!.querySelectorAll<HTMLElement>('button:not(:disabled),a[href]')];
      const target=e.shiftKey?anchor:next[next.indexOf(anchor)+1]??document.querySelector<HTMLElement>('main');
      onclose();target?.focus({preventScroll:true});
    }
  }

  // Only the visible destination is read. A rapid hover/scope change cannot
  // publish an old response into the next destination's preview.
  $effect(()=>{
    const destination=view,dir=project.dir;
    let cancelled=false;loading=true;errors={};tasks=null;board=null;sessions=null;memory=null;health=null;notes=null;terminal=null;
    async function read<T>(name:string,work:()=>Promise<T>,accept:(value:T)=>void){
      try{const value=await work();if(!cancelled)accept(value);}catch(e){if(!cancelled)errors={...errors,[name]:errText(e)};}
    }
    let reads:Promise<unknown>[]=[];
    if(destination==='hive'||destination==='tasks')reads=[read('Tasks',listTasks,v=>tasks=v??[]),read('Queue',getBoard,v=>board=v)];
    else if(destination==='sessions')reads=[read('Sessions',()=>listSessions('',6,dir),v=>sessions=v??[])];
    else if(destination==='brain'||destination==='config')reads=[read('Memory status',brainStatus,v=>memory=v),read('Memory health',brainHealth,v=>health=v??[]),read('Recent notes',()=>searchNotes('',3),v=>notes=v??[])];
    else if(destination==='previews')reads=[previews.refreshHistory()];
    else if(destination==='terminals')reads=[read('Active terminal',()=>terminals.context(),v=>terminal=v)];
    void Promise.all(reads).finally(()=>{if(!cancelled)loading=false});
    return()=>{cancelled=true};
  });
  let reposition=()=>{};
  $effect(()=>{void anchor;void view;let alive=true;void tick().then(()=>{if(alive)reposition()});return()=>{alive=false};});
  onMount(()=>{
    const place=()=>{
      if(!surface||!anchor.isConnected)return;
      const a=anchor.getBoundingClientRect(),r=surface.getBoundingClientRect(),gap=8;
      const edge=anchor.closest('aside')?.getBoundingClientRect().right??a.right,right=edge+gap,before=a.left-r.width-gap;
      left=right+r.width<=innerWidth-gap?right:before>=gap?before:Math.max(gap,Math.min(a.left,innerWidth-r.width-gap));
      top=Math.max(gap,Math.min(a.top,innerHeight-r.height-gap));placed=true;
    };
    reposition=place;
    const observer=new ResizeObserver(place);if(surface)observer.observe(surface);place();window.addEventListener('resize',place);
    return()=>{reposition=()=>{};observer.disconnect();window.removeEventListener('resize',place)};
  });
</script>

<div bind:this={surface} use:popup {id} role="dialog" aria-label={`${title} preview`} aria-modal="false" aria-busy={!!opening} tabindex="-1" class="agent-peek nav-peek" class:placed style:left={`${left}px`} style:top={`${top}px`} onpointerenter={onenter} onpointerleave={onleave} onfocusin={onfocus} onfocusout={e=>{if(!surface?.contains(e.relatedTarget as Node))onblur()}} onkeydown={keydown}>
  <header><Icon name={view==='previews'?'folder':view==='needs'?'bell':view} framed/><div><strong>{title}</strong><span>{view==='brain'||view==='config'?'Shared local memory':view==='previews'?'Recent saved previews':view==='terminals'?'Your existing terminal workspace':view==='settings'?'Personal app preferences':view==='needs'?'All projects':scope}</span></div></header>
  {#if actionError}<p class="warning" role="alert">{actionError}</p>{/if}
  {#if loading}<p class="muted">Reading {title.toLowerCase()}…</p>{/if}
  {#each Object.entries(errors) as [source,message]}<p class="warning" title={message}>{source} unavailable. Open the view to review or retry.</p>{/each}

  {#if ['needs','overview','terminals'].includes(view)&&inbox.discovery?.error}<p class="warning">Codex discovery unavailable. Activity and requests may be incomplete; open Overview to retry.</p>{/if}
  {#if view==='needs'}
    {#if inbox.error}<p class="warning">Could not refresh attention. Showing last known state.</p>{:else if !inbox.loaded}<p class="muted">Reading attention…</p>{/if}
    <div class="rows">{#each attention as item (item.agent+item.session)}<button class="row action-row" aria-disabled={!!opening} onclick={()=>showSession(item)} aria-label={`Open ${sessionTitle(item)}`}><AgentIcon agent={item.agent}/><div><strong>{sessionTitle(item)}</strong><span>{item.state==='failed'?'Recorded work failure':item.state==='permission'?(item.exact?'Permission requested':'May need permission'):'Idle · Turn ended, verification unknown'}</span><span>{item.why} · {base(item.project)}</span></div></button>{:else}{#if inbox.loaded&&!inbox.error&&!inbox.discovery?.error}<p class="muted">Nobody is waiting.</p>{/if}{/each}</div>
  {:else if view==='overview'}
    <div class="stats"><div><b>{inbox.loaded?live.length:'…'}</b><span>running</span></div><div><b class:attention={waiting.length>0}>{inbox.loaded?waiting.length:'…'}</b><span>needs you</span></div><div><b>{inbox.loaded?new Set(live.map(i=>i.project)).size:'…'}</b><span>projects</span></div></div>
    {#if inbox.error}<p class="warning">Session refresh failed. Showing last known activity.</p>{/if}
    <div class="rows">{#each [...waiting,...live.filter(i=>!waiting.some(w=>w.agent===i.agent&&w.session===i.session))].slice(0,3) as item (item.agent+item.session)}<button class="row action-row" aria-disabled={!!opening} onclick={()=>showSession(item)} aria-label={`Open ${sessionTitle(item)}`}><AgentIcon agent={item.agent}/><div><strong>{sessionTitle(item)}</strong><span>{item.stale?'Not verified · Last known activity':item.state==='permission'?(item.exact?'Permission requested':'May need attention'):item.state==='idle'?'Waiting for you':item.activity||item.state}</span></div></button>{:else}{#if inbox.loaded&&!inbox.error&&!inbox.discovery?.error}<p class="muted">No running sessions in this scope.</p>{/if}{/each}</div>
    {#if status}<div class="mini-capacity">{#each status.agents as agent (agent.id)}{@const q=sidebarQuota(agent,now,!!status.lastScan)}<span title={`${agentName(agent.id)}: ${q.text}. ${q.note}`}><AgentIcon agent={agent.id}/>{q.short}</span>{/each}</div>{/if}
  {:else if view==='hive'||view==='tasks'}
    <div class="stats"><div><b>{tasks===null?'…':currentTasks.filter(t=>t.live==='working').length}</b><span>working</span></div><div><b>{tasks===null?'…':currentTasks.filter(t=>t.checkReady).length}</b><span>checks ready</span></div><div><b>{board===null?'…':queued.length}</b><span>queued</span></div></div>
    <div class="rows">{#each currentTasks.slice(0,3) as task (task.id)}<button class="row action-row" aria-disabled={!!opening} onclick={()=>showTask(task.id)} aria-label={`Open task ${task.title}`}><AgentIcon agent={task.agent}/><div><strong>{task.title}</strong><span>{task.checkReady?'Recorded checks passed':task.live==='stopped'?'Agent stopped':task.activity||task.live} · {base(task.repo)}</span></div></button>{:else}{#if tasks!==null}<p class="muted">No open tasks in this scope.</p>{/if}{/each}</div>
    {#if board}<p class="muted">Queue {board.started?'running':'paused'} · {board.concurrency} concurrent slots. Integration remains a separate decision.</p>{/if}
  {:else if view==='terminals'}
    {#if inbox.error}<p class="warning">Session refresh failed. Showing last known activity.</p>{/if}
    {#if inbox.terminalError}<p class="warning">Terminal list unavailable. Showing last known screens; open Overview to retry.</p>{/if}
    {#each terminalTargets as target (target.id)}
      <section class="terminal-entry" aria-label={terminalTitle(target)}>
        <button class="row action-row" aria-disabled={!!opening} onclick={()=>showTerminal(target)} aria-label={`Open ${terminalTitle(target)}`}><AgentIcon agent={target.agent}/><div><strong>{terminalTitle(target)}</strong><span>Conversation link unavailable · {base(target.project)}{terminal?.pane===target.pane.id?' · Active pane':''}</span></div></button>
        <TerminalThumbnail agent={target.agent} target={target.id} enabled={!inbox.terminalError} paused={!!opening} title={terminalTitle(target)} onopen={()=>showTerminal(target)}/>
      </section>
    {/each}
    <div class="rows terminal-rows">{#each live as item (item.agent+item.session)}
      <section class="terminal-entry" aria-label={sessionTitle(item)}>
        <button class="row action-row" aria-disabled={!!opening} onclick={()=>showSession(item)} aria-label={`Open ${sessionTitle(item)}`}><AgentIcon agent={item.agent}/><div><strong>{sessionTitle(item)}</strong><span>{location(item)} · {base(item.project)}{terminalItem===item?' · Active pane':''}</span></div></button>
        {#if paneUnique(item)}<TerminalThumbnail agent={item.agent} session={item.session} identity={JSON.stringify([item.pid,item.pane])} enabled={!inbox.error} paused={!!opening} title={sessionTitle(item)} onopen={()=>showSession(item)}/>{/if}
      </section>
    {:else}{#if inbox.loaded&&!inbox.error&&!inbox.discovery?.error}<p class="muted">No running agent sessions in this scope.</p>{/if}{/each}</div>
    {#if terminal&&!terminalItem&&!terminalTargets.some(t=>t.pane.id===terminal?.pane)}<p class="muted">{terminal.agent?'The active terminal has no unique session mapping.':'The active terminal is a shell.'} Open Terminals to return to it.</p>
    {:else if !terminal&&!loading&&!errors['Active terminal']}<p class="muted">No terminal is attached in this window.</p>{/if}
    <p class="muted">Choose a session to open it. Hovering only reads snapshots.</p>
  {:else if view==='previews'}
    {#if previews.historyError}<p class="warning">Preview history could not be refreshed.</p>{/if}
    {#if previews.historyProblems.length}<p class="warning">Some preview records could not be read.</p>{/if}
    <div class="preview-grid">{#each previewSets as set (set.id)}
      {@const item=set.items.find(i=>i.kind==='image')??set.items[0]}
      <button class="preview-card" aria-disabled={!!opening} onclick={()=>activate(set.id,()=>onpreview(set.id))} aria-label={`Open preview ${set.title}`}>
      {#if item}{@const index=set.items.indexOf(item)}
        {#if item.kind==='image'}{#await previews.thumbnail(set,index)}<div class="thumb-empty">Reading image…</div>{:then src}{#if brokenImages[set.id]}<div class="thumb-empty">Image unavailable</div>{:else}<img {src} alt={`Preview of ${set.title}`} onerror={()=>brokenImages={...brokenImages,[set.id]:true}} />{/if}{:catch}<div class="thumb-empty">Image unavailable</div>{/await}
        {:else}{#await previews.excerpt(set,index)}<div class="doc-mini">Reading document…</div>{:then excerpt}<div class="doc-mini"><span>{previewItemLabel(item).toUpperCase()}</span>{excerpt||'No excerpt available'}</div>{:catch}<div class="doc-mini">Excerpt unavailable</div>{/await}{/if}
      {:else}<div class="thumb-empty">No items</div>{/if}
      <strong>{set.title}</strong><span>{set.items.length} {set.items.length===1?'item':'items'} · {ago(set.created,now)}</span>
    </button>{:else}{#if !loading&&!previews.historyError}<p class="muted">No saved previews yet.</p>{/if}{/each}</div>
  {:else if view==='sessions'}
    <div class="rows">{#each sessions??[] as session (session.agent+session.id)}<button class="row action-row" aria-disabled={!!opening} onclick={()=>activate(session.agent+session.id,()=>openSession(session.agent,session.id))} aria-label={`Open session ${session.title||base(session.project)||'Untitled session'}`}><AgentIcon agent={session.agent}/><div><strong>{session.title||base(session.project)||'Untitled session'}</strong><span>{base(session.project)} · {session.live?.stale?'Not verified · Last known session':session.live?'Running':ago(session.last,now)} · {session.prompts} prompts</span></div></button>{:else}{#if sessions!==null}<p class="muted">No recorded conversations in this scope.</p>{/if}{/each}</div><p class="muted">Search conversations, prompts and command/file activity.</p>
  {:else if view==='brain'||view==='config'}
    <div class="knowledge-links" aria-label="Knowledge sections">{#each [{id:'memories',label:'Memories',icon:'brain'},{id:'instructions',label:'Instructions',icon:'review'},{id:'skills',label:'Skills',icon:'hive'},{id:'prompts',label:'Prompts',icon:'commands'}] as item}<button onclick={()=>activate(item.id,()=>{if(item.id==='memories')go('brain');else{nav.configTab=item.id==='prompts'?'prompts':'library';go('config');nav.knowledgeTab=item.id as 'instructions'|'skills'|'prompts';}})}><Icon name={item.icon}/>{item.label}</button>{/each}</div>
    <div class="knowledge-summary"><span>{memory?`${memory.notes} notes in shared memory`:errors['Memory status']?'Memory count unavailable':'Reading shared memory…'}</span>{#if health?.length}<span class="attention">{health.length} health {health.length===1?'finding':'findings'}</span>{/if}</div>
    <section class="recent-notes" aria-label="Recently changed notes"><h4>Recently changed</h4>{#each notes??[] as item (item.path)}<button class="row action-row note-row" aria-disabled={!!opening} onclick={()=>showNote(item.path)} aria-label={`Open note ${item.title||item.name}`}><Icon name="sessions"/><div><strong>{item.title||item.name}</strong>{#if item.description}<p>{item.description}</p>{/if}<span>{item.type||'Memory'} · {ago(item.modified,now)}</span></div></button>{:else}{#if notes!==null}<p class="muted">No saved notes yet.</p>{/if}{/each}</section>
  {:else if view==='settings'}
    <div class="settings-grid">{#each [{group:"Appearance",label:"Appearance & motion"},{group:"Sidebar",label:"Sidebar & views"},{group:"Terminals",label:"Terminals"},{group:"Agents",label:"Agents & permissions"},{group:"About",label:"Updates"},{group:"Health",label:"Installation health"}] as item}<button onclick={()=>activate(item.group,()=>{nav.settingsGroup=item.group;go("settings")})}>{item.label}</button>{/each}</div><p class="muted">Adjust the app, inspect installation health and check for updates.</p>
  {/if}
  <footer><button class="open-view" aria-disabled={!!opening} onclick={()=>{if(!opening)onopenview()}}>Open {title}<span aria-hidden="true">→</span></button><span>Tab to explore · Enter opens · Esc returns to the sidebar</span></footer>
</div>
<style>
 .nav-peek{position:fixed;z-index:80;width:min(calc(380px * var(--ui-scale)),calc(100vw - 16px));max-height:calc(100dvh - 16px);overflow:auto;box-sizing:border-box;background:var(--surface-dialog);border:1px solid var(--border-dialog);border-radius:var(--r-lg);box-shadow:var(--shadow-dialog);padding:var(--sp-6);color:var(--text);visibility:hidden;display:grid;gap:var(--sp-5)}.placed{visibility:visible}header{display:flex;align-items:center;gap:var(--sp-4)}header strong{font-size:var(--fs-md);font-weight:600}header span{display:block;color:var(--text-faint);font-size:var(--fs-xs);margin-top:var(--sp-1)}p{margin:0;overflow-wrap:anywhere}.muted,.warning{font-size:var(--fs-xs);line-height:1.6;color:var(--text-dim)}.warning{color:var(--warn)}.stats{display:flex;gap:var(--sp-7);padding:var(--sp-4) 0;border-block:1px solid var(--border-soft)}.stats>div{display:grid;gap:var(--sp-1)}.stats b{font-size:var(--fs-xl);font-weight:400}.stats span{font-size:var(--fs-xs);color:var(--text-faint)}.stats .attention{color:var(--warn)}.rows{display:grid;gap:var(--sp-4)}.row{display:flex;align-items:center;gap:var(--sp-3);min-width:0}.row>div{min-width:0}.row strong{display:block;font-size:var(--fs-sm);font-weight:500;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.row span{display:block;font-size:var(--fs-xs);color:var(--text-faint);overflow-wrap:anywhere;margin-top:var(--sp-1)}.mini-capacity{display:flex;gap:var(--sp-4);flex-wrap:wrap}.mini-capacity>span{display:flex;align-items:center;gap:var(--sp-2);font-size:var(--fs-2xs);color:var(--text-faint)}.preview-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:var(--sp-3)}.preview-card{min-width:0;background:var(--surface-panel);border:1px solid var(--border-soft);border-radius:var(--r-md);overflow:hidden}.preview-card img,.thumb-empty,.doc-mini{display:block;width:100%;height:calc(100px * var(--ui-scale));object-fit:contain;background:var(--bg);font-size:var(--fs-2xs);color:var(--text-dim)}.thumb-empty{display:grid;place-content:center}.doc-mini{padding:var(--sp-3);overflow:hidden;white-space:pre-line;line-height:1.6}.doc-mini span{display:block;color:var(--accent);font:var(--fs-2xs) var(--mono);margin-bottom:var(--sp-2)}.preview-card>strong,.preview-card>span{display:block;padding:var(--sp-2) var(--sp-3);font-size:var(--fs-xs);overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.preview-card>span{font-size:var(--fs-2xs);color:var(--text-faint);padding-top:0;padding-bottom:var(--sp-3)}.settings-grid{display:grid;grid-template-columns:1fr 1fr;gap:var(--sp-3)}.settings-grid button{background:var(--surface-panel);border:1px solid var(--border-soft);border-radius:var(--r-md);padding:var(--sp-4);font-size:var(--fs-xs);color:var(--text-dim)}.action-row,.preview-card,.open-view,.settings-grid button{font:inherit;color:inherit;text-align:left;cursor:pointer}.action-row{border:1px solid transparent;background:transparent;border-radius:var(--r-md);padding:var(--sp-2);width:100%}.action-row:hover,.preview-card:hover{background:var(--bg-hover);border-color:var(--accent)}.action-row:focus-visible,.preview-card:focus-visible,.open-view:focus-visible,.settings-grid button:focus-visible{outline:2px solid var(--accent);outline-offset:2px}.preview-card{padding:0}.terminal-entry{display:grid;gap:var(--sp-2)}.open-view{display:flex;justify-content:space-between;gap:var(--sp-3);border:0;background:transparent;padding:var(--sp-2);color:var(--accent)}.open-view:hover{background:var(--bg-hover)}footer{display:grid;gap:var(--sp-2);border-top:1px solid var(--border-soft);padding-top:var(--sp-4);font-size:var(--fs-xs);color:var(--accent)}footer span{color:var(--text-faint);font-size:var(--fs-2xs)}
 .knowledge-links{display:grid;grid-template-columns:1fr 1fr;gap:var(--sp-3)}.knowledge-links button{display:flex;align-items:center;gap:var(--sp-4);padding:var(--sp-5);border:1px solid var(--border-soft);border-radius:var(--r-md);background:var(--surface-panel);color:var(--text);font:var(--fs-sm) var(--font);cursor:pointer}.knowledge-links button:hover{border-color:var(--accent)}.knowledge-links button:focus-visible{outline:2px solid var(--accent);outline-offset:2px}.knowledge-links :global(.icon){color:var(--accent)}.knowledge-summary{display:flex;gap:var(--sp-4);flex-wrap:wrap;font-size:var(--fs-xs);color:var(--text-dim);padding-bottom:var(--sp-4);border-bottom:1px solid var(--border-soft)}.knowledge-summary .attention{color:var(--warn)}.recent-notes{display:grid;gap:var(--sp-3)}.recent-notes h4{margin:0 0 var(--sp-2);font-size:var(--fs-xs);color:var(--text-dim);font-weight:500}.note-row{align-items:start;padding:var(--sp-4)}.note-row>div{flex:1}.note-row :global(.icon){margin-top:var(--sp-2);color:var(--text-faint);flex:none}.note-row p{font-size:var(--fs-xs);line-height:1.5;color:var(--text-dim);display:-webkit-box;line-clamp:2;-webkit-line-clamp:2;-webkit-box-orient:vertical;overflow:hidden}
</style>

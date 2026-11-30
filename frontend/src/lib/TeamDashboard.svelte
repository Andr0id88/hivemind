<script lang="ts">
  import ReadFailure from "./ui/ReadFailure.svelte";
  let readError = $state(""), rolesError = $state("");
  import { onMount, tick } from "svelte";
  import AgentIcon from "./ui/AgentIcon.svelte";
  import { regionKey, editable } from "./keys/regions";
  import { base } from "./format";
  import { listTeams, previewTeamReport, teamRoles, markReportRead, openTeamPane, teamServer, type TeamHistory, type TeamRole } from "./api/team";
  import { errText } from "./api/rpc";
  import { project, inProject } from "./project.svelte";
  import { previews } from "./previews.svelte";
  import { nav } from "./nav.svelte";
  import { inbox } from "./inbox.svelte";
  import { terminals, type PaneInfo } from "./terminals.svelte";
  import { agentName } from "./agents";
  import { go } from "./keys/global";
  import { keys } from "./keys/keys.svelte";
  import { label } from "./keys/bindings";
  import { ago } from "./format";
  import Button from "./ui/Button.svelte";
  import Badge from "./ui/Badge.svelte";
  import EmptyState from "./ui/EmptyState.svelte";
  import Notice from "./ui/Notice.svelte";
  import Placeholder from "./ui/Placeholder.svelte";
  let { reviewOnly = false, now }: { reviewOnly?: boolean; now: number } = $props();
  let teams = $state<TeamHistory[]>([]), roles = $state<TeamRole[]>([]), panes = $state<PaneInfo[]>([]), server = $state("");
  let error = $state(""), warnings = $state<string[]>([]), loaded = $state(false), hasSnapshot = $state(false), selected = $state(""), reportName = $state("");
  let openedHash = $state(""), reading = $state(false), busy = $state(false);
  let refreshing=false, generation=0;
  const unread = (t:TeamHistory) => t.reports.filter(r=>r.hash&&r.size&&!r.reviewed&&r.name!=="plan.md").length;
  let query=$state(''), unreadOnly=$state(false), listElement:HTMLDivElement|undefined=$state(), detailElement:HTMLElement|undefined=$state();
  const scoped=$derived(teams.filter(t=>inProject(t.dir)));
  const shown = $derived(scoped.filter(t=>(!(reviewOnly||unreadOnly)||unread(t)>0)&&(!query.trim()||[t.goal,t.dir,...t.members.map(m=>agentName(m.agent)+' '+name(m.role))].join(' ').toLowerCase().includes(query.trim().toLowerCase()))));
  const unreadCount=$derived(scoped.reduce((sum,t)=>sum+unread(t),0));
  const openPanes=$derived(scoped.reduce((sum,t)=>sum+(t.server===server?t.members.filter(m=>panes.some(p=>p.id===m.pane)).length:0),0));
  function key(e:KeyboardEvent){if(e.defaultPrevented||editable(e.target)||e.isComposing)return;if(e.key==='Escape'&&detailElement?.contains(document.activeElement)){e.preventDefault();e.stopPropagation();closeDetail();return;}regionKey(e,listElement,detailElement);}
  function closeDetail(){const previous=selected;select('');void tick().then(()=>listElement?.querySelector<HTMLButtonElement>(`[data-team="${CSS.escape(previous)}"]`)?.focus());}

  const team = $derived(shown.find(t=>t.id===selected));
  $effect(()=>{void project.dir;generation++;selected="";reportName="";openedHash="";reading=false;});
  async function refresh() {
    if(refreshing)return;refreshing=true;
    try {
      const [h,p,s]=await Promise.all([listTeams(),terminals.panes(),teamServer()]);
      teams=h.teams;warnings=h.warnings;panes=p??[];server=s;readError="";hasSnapshot=true;
    }catch(e){readError=errText(e);}finally{loaded=true;refreshing=false;}
  }
  async function loadRoles(){try{roles=await teamRoles();rolesError="";}catch(e){rolesError=errText(e);}}
  onMount(()=>{
    void refresh();void loadRoles();
    const visible=()=>{if(!window.document.hidden)void refresh();};
    window.document.addEventListener('visibilitychange',visible);
    const timer=setInterval(visible,5000);
    return()=>{clearInterval(timer);window.document.removeEventListener('visibilitychange',visible);generation++;};
  });
  const name=(id:string)=>roles.find(r=>r.id===id)?.name??id;
  function select(id:string){generation++;selected=id;reportName="";openedHash="";reading=false;}
  function paneState(t:TeamHistory,pane?:string){
    if(t.server!==server||!panes.some(p=>p.id===pane))return 'Pane closed';
    const i=inbox.all.find(i=>i.pane?.id===pane&&!!i.pane?.socket);
    return i?.state==='permission'?'Needs input':i?.state==='working'||i?.state==='pending'?'Working':i?'Idle':'Pane open · status unknown';
  }
  async function open(t:TeamHistory,role:string){
    if(busy)return;busy=true;error="";
    try{const dir=await openTeamPane(t.id,role);await terminals.workspace(dir);go('terminals');}catch(e){error=errText(e);}finally{busy=false;}
  }
  async function read(t:TeamHistory,file:string){
    if(busy || reading)return;
    const mine=++generation;reportName=file;openedHash="";reading=true;error="";
    try{
      const snapshot=await previewTeamReport(t.id,file);
      if(mine===generation){openedHash=snapshot.hash;previews.present(snapshot);}
    }catch(e){if(mine===generation)error=errText(e);}finally{if(mine===generation)reading=false;}
  }
  async function mark(){
    if(!team||!openedHash||busy)return;busy=true;error="";
    try{await markReportRead(team.id,reportName,openedHash);await refresh();}catch(e){error=errText(e);}finally{busy=false;}
  }
</script>
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<section class="team-dashboard" onkeydown={key} aria-label={reviewOnly ? 'Team reports awaiting review' : 'Teams'}>
  <div class="heading"><div><span class="eyebrow">{reviewOnly?'Shared evidence':'Agent collaboration'}</span><h3>{reviewOnly ? 'Team reports' : 'Your teams'}</h3><p>{reviewOnly ? 'New and updated specialist reports and lead outcomes. Marking a report read does not approve the code.' : 'Give specialists a shared goal. Keep their roles, results and handoffs in one place.'}</p></div>{#if !reviewOnly}<Button variant="primary" onclick={()=>nav.startTeam=true}>Start a team <kbd>{label(keys.keysFor('team.start')[0]??'')}</kbd></Button>{/if}</div>
  {#if hasSnapshot&&!reviewOnly}<div class="team-summary" aria-label="Team summary"><div><strong>{scoped.length}</strong><span>Saved teams</span></div><div><strong>{openPanes}</strong><span>Open member panes</span></div><div><strong>{unreadCount}</strong><span>Unread reports</span></div><p>{readError?'Last known team history; refresh unavailable.':'Team history stays here when panes close.'}</p></div>{/if}
  {#if scoped.length}<div class="team-controls"><input type="search" aria-label="Find a team" placeholder="Find a goal, project or specialist…" bind:value={query}/>{#if !reviewOnly}<button class="unread-filter" aria-pressed={unreadOnly} onclick={()=>unreadOnly=!unreadOnly}>Unread reports <span>{unreadCount}</span></button>{/if}</div>{/if}
  {#if error}<Notice>{error}</Notice>{/if}
  {#if readError}<ReadFailure what="teams" error={readError} retry={refresh} retained={teams.length>0} />{/if}
  {#if rolesError}<ReadFailure what="team roles" error={rolesError} retry={loadRoles} />{/if}
  {#each warnings as w}<Notice kind="warn">{w}</Notice>{/each}
  {#if !loaded}<Placeholder>Reading teams…</Placeholder>
  {:else if !shown.length && readError}
    <!-- An unavailable history is not evidence that no teams exist. -->
  {:else if !shown.length&&(query.trim()||unreadOnly)}<EmptyState title="No teams match this view" description="Try a different goal, project or specialist, or show every saved team." action="Clear filters" onaction={()=>{query='';unreadOnly=false;}}/>
  {:else if !shown.length}<EmptyState title={reviewOnly?'No unread team reports':'No teams in this scope'} description={reviewOnly?'Reports return here when their contents change. Missing reports remain visible on the Teams tab.':'Start a team to give each specialist a pane and shared task. Teams from previous launches appear here too.'} action={reviewOnly?'Browse teams':'Start a team'} command={reviewOnly?'':'team.start'} onaction={()=>{if(reviewOnly)nav.workTab='teams';else nav.startTeam=true;}} />
  {:else}
    <div class="split" class:open={!!team}>
      <div class="teams" data-list aria-label="Saved teams" bind:this={listElement}>
        {#each shown as t(t.id)}<button data-item data-team={t.id} class:selected={t.id===selected} aria-current={t.id===selected} onclick={()=>select(t.id)}><span class="team-card-meta"><span title={t.dir}>{base(t.dir)}</span><span>{ago(t.created,now)}</span></span><strong>{t.goal.split('\n')[0]}</strong><span class="roster">{#each t.members as m}<span title={name(m.role)+': '+agentName(m.agent)}><AgentIcon agent={m.agent}/></span>{/each}<span>{t.members.length} roles</span></span><span class="team-card-footer"><span>{unread(t)} unread reports</span><span>{t.server===server?t.members.filter(m=>panes.some(p=>p.id===m.pane)).length:0} open panes</span></span>{#if t.warning}<Badge tone="warn">Launch needs attention</Badge>{/if}</button>{/each}
      </div>
      {#if team}<aside class="detail" aria-label="Team details" tabindex="-1" bind:this={detailElement}>
        <div class="heading"><h3>{team.goal}</h3><Button size="sm" variant="ghost" onclick={closeDetail}>Close</Button></div>
        <p class="path">{team.dir}</p>{#if team.warning}<Notice kind="warn">{team.warning}</Notice>{/if}
        <h4>Specialists</h4><div class="members">{#each team.members as m}<div class="member"><AgentIcon agent={m.agent}/><div><strong>{name(m.role)}</strong><span>{agentName(m.agent)} · {paneState(team,m.pane)}</span></div><Button size="sm" disabled={busy||team.server!==server||!panes.some(p=>p.id===m.pane)} onclick={()=>open(team,m.role)}>Open pane</Button></div>{/each}</div>
        <h4>Reports &amp; handoffs</h4><p class="report-help">Open the saved document to inspect its contents. Marking a version read records your review of that document.</p><div class="reports" aria-label="Team reports">{#each team.reports as r}<button class="report" disabled={busy||reading||!r.hash||!r.size} onclick={()=>read(team,r.name)}><span>{r.name}</span><small class:unread={!!r.hash&&!!r.size&&!r.reviewed}>{r.error?'Unreadable':!r.hash||!r.size?'Pending':r.reviewed?'Read':'New'}<span aria-hidden="true"> ↗</span></small></button>{#if r.error}<Notice>{r.name}: {r.error}</Notice>{/if}{:else}<p class="hint">No reports recorded yet.</p>{/each}</div>
        {#if reading}<Placeholder>Opening report…</Placeholder>{:else if openedHash}
          <div class="heading"><h3>{reportName}</h3><Button size="sm" onclick={mark} disabled={busy}>Mark this version read</Button></div>
          <p class="hint">Opened in document preview. Select a report to reopen it. <kbd>F</kbd> fullscreen · <kbd>J / K</kbd> scroll.</p>
        {/if}
      </aside>{/if}
    </div>
  {/if}
</section>
<style>
 .eyebrow{font:var(--fs-2xs) var(--mono);text-transform:uppercase;letter-spacing:.1em;color:var(--accent)}.heading h3{margin-top:var(--sp-2);font-weight:500}.team-summary{display:flex;gap:var(--sp-12);align-items:center;flex-wrap:wrap;background:var(--surface-panel);border:1px solid var(--border-soft);border-radius:var(--r-lg);padding:var(--sp-8)}.team-summary>div{display:grid;gap:var(--sp-2)}.team-summary strong{font:var(--fs-xl) var(--font);font-variant-numeric:tabular-nums}.team-summary span{font-size:var(--fs-xs);color:var(--text-dim)}.team-summary p{font-size:var(--fs-xs);margin:0 0 0 auto;color:var(--text-faint)}.team-controls{display:flex;gap:var(--sp-5);flex-wrap:wrap}.team-controls input{flex:1;min-width:min(100%,280px)}.unread-filter{border:1px solid var(--border);background:var(--surface-button);border-radius:var(--r-md);color:var(--text-dim);font:var(--fs-xs) var(--font);padding:var(--sp-3) var(--sp-5);cursor:pointer}.unread-filter[aria-pressed=true]{color:var(--accent);background:var(--surface-selected)}.unread-filter span{margin-left:var(--sp-5)}.team-card-meta,.team-card-footer{display:flex;justify-content:space-between;gap:var(--sp-4);flex-wrap:wrap}.team-card-footer{border-top:1px solid var(--border-soft);padding-top:var(--sp-4)}.roster{display:flex;gap:var(--sp-3);align-items:center;flex-wrap:wrap}.roster :global(svg){width:var(--sp-8);height:var(--sp-8)}.member>div{flex:1;min-width:0}.member> :global(svg){width:var(--sp-10);height:var(--sp-10);flex:none}.detail h3{overflow-wrap:anywhere}.detail h4{font:var(--fs-xs) var(--mono);text-transform:uppercase;letter-spacing:.06em;color:var(--accent);margin:var(--sp-10) 0 var(--sp-5)}.detail .report-help{font-size:var(--fs-xs);margin:0 0 var(--sp-5)}.reports .report{display:flex;justify-content:space-between;align-items:center;gap:var(--sp-4);width:100%;background:var(--surface-button);color:var(--text);padding:var(--sp-5);border:1px solid var(--border-soft);border-radius:var(--r-md);font:var(--fs-xs) var(--font);text-align:left;cursor:pointer}.report small{color:var(--text-faint);font-size:var(--fs-2xs)}.report small.unread{color:var(--accent)}.report:disabled{cursor:default}.report:focus-visible,.unread-filter:focus-visible{outline:2px solid var(--accent);outline-offset:2px}
 @media(max-width:600px){.team-summary{gap:var(--sp-6);padding:var(--sp-6)}.team-summary p{flex-basis:100%;margin:0}.member{flex-wrap:wrap}.member>div{min-width:50%}.team-card-meta,.team-card-footer{font-size:var(--fs-2xs)}}

 .team-dashboard { display:grid;gap:var(--sp-6);min-width:0; } .heading { display:flex;align-items:start;justify-content:space-between;gap:var(--sp-6);flex-wrap:wrap; }
 h3 { margin:0;color:var(--text-section);font-size:var(--fs-lg); } p { color:var(--text-dim);font-size:var(--fs-sm);line-height:1.65; } .heading p { margin:var(--sp-3) 0 0; }
 .split { display:grid;gap:var(--sp-8); } .split.open { grid-template-columns:minmax(0,1fr) minmax(0,1.3fr); }
 .teams { display:grid;align-content:start;gap:var(--sp-4); } .teams button { display:grid;gap:var(--sp-4);font:inherit;text-align:left;min-width:0;padding:var(--sp-8);color:var(--text);background:var(--surface-panel);border:1px solid var(--panel-border);border-radius:var(--r-lg);cursor:pointer; }
 .teams button.selected { background:var(--surface-selected);border-color:var(--border); } .teams button:focus-visible { outline:2px solid var(--accent); }
 .teams span,.member span,.hint { color:var(--text-faint);font-size:var(--fs-xs);overflow-wrap:anywhere; } strong { font-size:var(--fs-sm); } .detail { min-width:0;padding:var(--sp-8);background:var(--surface-panel);border:1px solid var(--panel-border);border-radius:var(--r-lg); }
 .path { font:var(--fs-xs) var(--mono);overflow-wrap:anywhere; } .members { display:grid;gap:var(--sp-3); } .member { display:flex;align-items:center;justify-content:space-between;gap:var(--sp-4);padding-block:var(--sp-4);border-bottom:1px solid var(--border-soft); } .member div { display:grid;gap:var(--sp-2); }
 .reports { display:flex;flex-wrap:wrap;gap:var(--sp-3);margin-block:var(--sp-8); }
 @media(max-width:1100px){.split.open{grid-template-columns:minmax(0,1fr);}}
</style>

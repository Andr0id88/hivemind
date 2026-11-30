<script lang="ts">
  import {feedbackMotion} from './ui/feedback-motion';
  import Select from './ui/Select.svelte';
  import IssueLaunchPlan from './IssueLaunchPlan.svelte';
  import IssueBatchPlan from './IssueBatchPlan.svelte';
  import {resumeIssueTask,issueWorkCounts,type IssueWorkCounts} from './api/issues';
  import IssueLabelImport from './IssueLabelImport.svelte';
  import ReadFailure from "./ui/ReadFailure.svelte";
  import { onDestroy, onMount, untrack } from 'svelte';
  import { Browser } from '@wailsio/runtime';
  import { listIssues, createIssue, issueDetail, listIssueDrafts, startIssueDraft, cancelIssueDraft, removeIssueDraft, type IssueDraft, type Issue, type IssueProject, type IssueBoard } from './api/issues';
  import type {Task} from './api/tasks';
  import { errText } from './api/rpc';
  import { project } from './project.svelte';
  import { nav } from './nav.svelte';
  import { settings, defaultAgent } from './settings.svelte';
  import { terminals } from './terminals.svelte';
  import { agentName, headlessOptions } from './agents';
  import { commands } from './keys/commands.svelte';
  import { keys } from './keys/keys.svelte';
  import { label } from './keys/bindings';
  import { ago } from './format';
  import Button from './ui/Button.svelte';
  import Dialog from './ui/Dialog.svelte';
  import EmptyState from './ui/EmptyState.svelte';
  import Notice from './ui/Notice.svelte';
  import Placeholder from './ui/Placeholder.svelte';
  import PreviewDoc from './PreviewDoc.svelte';
  import TaskDetail from './TaskDetail.svelte';
  import IssueSessions from './IssueSessions.svelte';
  import { taskStatus,taskStage,canInspect,linkedTasks,issueStages,issueView,type IssueFilter,type IssueView } from './issue-workflow';
  import { regionKey,editable,controls,direction } from './keys/regions';
  import { openTaskTerminal } from './task-terminal';
  let { tasks, now, onchanged, ontask }: { tasks:Task[]; now:number; onchanged:()=>void; ontask:(task:Task)=>void } = $props();
  let batchSelection=$state<string[]>([]),batchRows=$state<{project:IssueProject;issue:Issue}[]|null>(null),workCounts=$state<IssueWorkCounts|null>(null),countsError=$state(''),countGeneration=0;
  async function refreshCounts(){const mine=++countGeneration;try{const result=await issueWorkCounts(project.dir);if(mine===countGeneration){workCounts=result;countsError='';}}catch(e){if(mine===countGeneration){workCounts=null;countsError=errText(e);}}}
  function toggleBatch(url:string){batchSelection=batchSelection.includes(url)?batchSelection.filter(u=>u!==url):batchSelection.length<20?[...batchSelection,url]:batchSelection;}
  let board = $state<IssueBoard|null>(null), loading=$state(false), error=$state(''), note=$state('');
  let query=$state(''), issueState=$state('open'), reviewOnly=$state(false);
  let layout=$state<'list'|'board'>('list'), filter=$state<IssueFilter>('all'),width=$state(48),scroll=$state(0),viewError=$state('');
  let issueList:HTMLDivElement|undefined=$state(),inspector:HTMLElement|undefined=$state();
  let inspectTab=$state<'description'|'work'>('description'),attempt=$state(''),groupSnapshot=$state<Record<string,string>>({});
  let viewReady=$state(false);
  let remembered:IssueView=issueView(null),viewScope='';
  const viewKey=(scope:string)=>'hivemind.issues.view.v1:'+encodeURIComponent(scope||'*');
  function loadView(){viewScope=project.dir;try{remembered=issueView(JSON.parse(localStorage.getItem(viewKey(viewScope))??'null'));viewError='';}catch{remembered=issueView(null);viewError='Saved view could not be read. Using defaults.';}
    layout=remembered.layout;filter=remembered.filter;issueState=remembered.state;query=remembered.query;width=remembered.width;scroll=remembered.scroll;viewReady=true;
  }
  function resetView(){remembered=issueView(null);layout='list';filter='all';query='';issueState='open';width=48;scroll=0;void refresh();}
  $effect(()=>{if(!viewReady||viewScope!==project.dir)return;const value=issueView({layout,filter,state:issueState,query,selected:selected?.issue.url??'',width,scroll});
    untrack(()=>{try{localStorage.setItem(viewKey(viewScope),JSON.stringify(value));}catch{viewError='View preferences could not be saved on this device.';}});
  });
  let searchInput:HTMLInputElement|undefined=$state();
  let documentPane:HTMLDivElement|undefined=$state();
  let selected=$state<{project:IssueProject;issue:Issue}|null>(null), detail=$state<(Issue & {html:string})|null>(null), detailLoading=$state(false), detailError=$state('');
  let compose=$state(false), repo=$state(''), title=$state(''), body=$state(''), formError=$state('');
  let agent=$state(defaultAgent()), busy=$state(false), fullscreen=$state(false);
  let unstarted=$state<{task:Task;why:string}|null>(null), started=$state<Task|null>(null);
  let drafts=$state<IssueDraft[]>([]), draftError=$state(''), draftID=$state(''), ai=$state(false), brief=$state('');
  let draftBusy=$state(''), draftGeneration=0, destroyed=false;
  let generation=0, opening=0;
  let detailReveal=$state('');
  const shortcut=(id:string)=>label(keys.keysFor(id)[0]??'');
  const projects=$derived(board?.projects??[]);
  const composeProjects=$derived([...projects,...drafts.filter(d=>!projects.some(p=>p.name===d.repository.name)).map(d=>({...d.repository,issues:[],limited:false}))].filter((p,i,a)=>a.findIndex(x=>x.name===p.name)===i));
  const allRows=$derived(projects.flatMap(p=>p.issues.map(issue=>({project:p,issue}))));
  const linked=(i:Issue)=>linkedTasks(tasks,i.url)[0];
  const attempts=$derived(selected?linkedTasks(tasks,selected.issue.url):[]);
  const selectedTask=$derived(attempts.find(t=>t.id===attempt)??(started&&tasks.find(t=>t.id===started?.id))??started??attempts[0]);
  const rows=$derived(allRows.filter(r=>filter==='drafts'?false:filter==='input'?linked(r.issue)?.state==='open'&&linked(r.issue)?.live==='permission':filter==='working'?linked(r.issue)?.state==='open'&&linked(r.issue)?.live==='working':filter==='inspect'?linkedTasks(tasks,r.issue.url).some(canInspect):filter==='integrated'?linked(r.issue)?.state==='merged':true));
  const counts=$derived(workCounts?[{label:'queued',n:workCounts.queued},{label:'running',n:workCounts.running},{label:'need input',n:workCounts.input},{label:'to review',n:workCounts.review},{label:'integrated locally',n:workCounts.integrated},{label:'stopped',n:workCounts.stopped}]:[]);
  const stage=(i:Issue)=>i.state==='closed'?'closed':taskStage(linked(i));
  const groupedStage=(i:Issue)=>groupSnapshot[i.url]??stage(i);
  const columns=issueStages;
  const taskLabel=taskStatus;

  async function refresh(){
    const mine=++generation, scope=project.dir;loading=true;error='';void refreshDrafts();void refreshCounts();
    try{const result=await listIssues(scope,issueState,query);if(mine===generation){board=result;batchSelection=batchSelection.filter(url=>result.projects.some(p=>p.issues.some(i=>i.url===url)));groupSnapshot=Object.fromEntries(result.projects.flatMap(p=>p.issues.map(i=>[i.url,stage(i)])));
      const target=result.projects.flatMap(p=>p.issues.map(i=>({p,i}))).find(r=>r.i.url===(selected?.issue.url||remembered.selected));
      if(target)void show(target.p,target.i,true);else if(selected)close();
      const savedScroll=scroll;setTimeout(()=>{if(mine===generation&&issueList)issueList.scrollTop=savedScroll;},0);
    }}
    catch(e){if(mine===generation){board=null;error=errText(e);}}
    finally{if(mine===generation)loading=false;}
  }
  $effect(()=>{void project.dir;untrack(()=>{board=null;drafts=[];batchSelection=[];batchRows=null;close();loadView();void refresh();});});
  $effect(()=>{nav.issueDialog=compose||fullscreen||!!batchRows;});
  $effect(()=>{
    const intent=nav.issueIntent;
    if(!intent||loading||!board)return;
    untrack(()=>{
      nav.issueIntent='';close();reviewOnly=intent==='review';filter=intent==='review'?'inspect':'all';
      if(intent==='create')newIssue();
      else if(intent==='find')setTimeout(()=>searchInput?.focus(),0);
      else if(intent==='start'){note='Choose an issue to start a dedicated task, or open its existing agent.';setTimeout(()=>searchInput?.focus(),0);}
    });
  });
  $effect(()=>{
    const target=nav.issueTarget, draft=nav.issueDraftTarget;
    if(target)untrack(()=>{filter='all';nav.issueTarget=null;void show(target.project,target.issue);});
    else if(draft)untrack(()=>{nav.issueDraftTarget=null;if(!drafts.some(d=>d.id===draft.id))drafts=[draft,...drafts];reviewDraft(draft);});
  });
  onDestroy(()=>{destroyed=true;generation++;opening++;draftGeneration++;countGeneration++;nav.issueDialog=false;});
  // Escape also closes during the brief interval before dialog autofocus,
  // or if focus was lost while an asynchronous operation disabled a control.
  onMount(()=>{
    const escape=(e:KeyboardEvent)=>{if(e.key==='Escape'&&compose){e.preventDefault();close();}};
    window.addEventListener('keydown',escape);
    const timer=setInterval(()=>{if(!document.hidden){void refreshDrafts();void refreshCounts();}},3000);
    return()=>{clearInterval(timer);window.removeEventListener('keydown',escape);};
  });
  $effect(()=>untrack(()=>commands.add(
    {id:'issues.new',title:'Create a GitHub issue',group:'Issues',run:()=>newIssue()},
    {id:'issues.refresh',title:'Refresh GitHub issues',group:'Issues',run:()=>refresh()},
  )));
  function close(){if(busy)return;opening++;detailReveal='';selected=null;detail=null;detailError='';compose=false;fullscreen=false;started=null;unstarted=null;}
  function newIssue(){if(busy||loading||!projects.length)return;formError='';repo=projects.some(p=>p.name===repo)?repo:projects[0].name;draftID='';ai=false;compose=true;}
  async function show(p:IssueProject,i:Issue,force=false){
    const same=selected?.issue.url===i.url;if(same&&!force)return;
    const mine=++opening;detailReveal='';if(!same){inspectTab='description';attempt='';}selected={project:p,issue:i};detail=null;detailError='';detailLoading=true;started=null;unstarted=null;fullscreen=false;
    try{const value=await issueDetail(p,i);if(mine===opening){detail=value;if(!force&&!same)detailReveal=i.url+':'+mine;}}catch(e){if(mine===opening)detailError=errText(e);}finally{if(mine===opening)detailLoading=false;}
  }
  async function create(){
    const p=composeProjects.find(p=>p.name===repo);if(busy||!p||!title.trim())return;
    busy=true;formError='';
    try{const i=await createIssue(p,title,body);title='';body='';note=`Created ${p.name} #${i.number}`;if(draftID){try{await removeIssueDraft(draftID);}catch(e){note+=' · Draft cleanup failed: '+errText(e);}draftID='';}await refresh();compose=false;await show(p,i);}
    catch(e){formError=errText(e);}finally{busy=false;}
  }
  async function refreshDrafts(){
    const mine=++draftGeneration;
    try{const result=await listIssueDrafts(project.dir);if(mine===draftGeneration&&!destroyed){drafts=result;draftError='';}}
    catch(e){if(mine===draftGeneration&&!destroyed)draftError=errText(e);}
  }
  async function draftWithAgent(){
    const p=composeProjects.find(p=>p.name===repo);if(busy||!p||!brief.trim())return;
    busy=true;formError='';
    const context=[brief,title&&`Existing title: ${title}`,body&&`Existing description:\n${body}`].filter(Boolean).join('\n\n');
    try{await startIssueDraft(p,agent,context);compose=false;note='Agent is preparing a local draft. Review it below when ready.';await refreshDrafts();}
    catch(e){formError=errText(e);}finally{busy=false;}
  }
  function reviewDraft(d:IssueDraft){
    if(busy)return;draftID=d.id;repo=d.repository.name;title=d.title;body=d.body;
    brief=d.brief??'';ai=false;formError='';compose=true;
  }
  async function manageDraft(d:IssueDraft,stop=false){
    if(draftBusy)return;draftBusy=d.id;draftError='';
    try{if(stop)await cancelIssueDraft(d.id);else await removeIssueDraft(d.id);await refreshDrafts();}
    catch(e){draftError=errText(e);}finally{draftBusy='';}
  }
  async function launch(t:Task){const fresh=await resumeIssueTask(t.id);onchanged();try{await terminals.workspace(fresh.repo);}catch(e){throw new Error('Task started, but its terminal could not be attached: '+errText(e)+'. Open Terminals to inspect it.');}}
  async function retry(){const pending=unstarted;if(busy||!pending)return;busy=true;try{await launch(pending.task);unstarted=null;onchanged();}catch(e){unstarted={task:pending.task,why:errText(e)};}finally{busy=false;}}
  function documentKeys(e:KeyboardEvent){
    if(editable(e.target)||e.isComposing||e.ctrlKey||e.altKey||e.metaKey)return false;
    if(e.key==='f'){e.preventDefault();fullscreen=!fullscreen;return true;}
    // The dialog also forwards orphaned keys from window when focus is lost.
    const el=documentPane?.querySelector<HTMLElement>('[aria-label="Document"]');
    if(el&&['j','k','PageDown','PageUp'].includes(e.key)){e.preventDefault();el.scrollTop+=e.key==='j'?72:e.key==='k'?-72:e.key==='PageDown'?el.clientHeight*.85:-el.clientHeight*.85;return true;}
    if(e.key==='q'){e.preventDefault();close();return true;}return false;
  }
  async function terminal(t:Task){try{await openTaskTerminal(t);}catch(e){detailError=errText(e);}}
  function focusList(){issueList?.querySelector<HTMLElement>('[aria-current="true"]')?.focus();}
  function keysInView(e:KeyboardEvent){
    if(compose||fullscreen||e.defaultPrevented||e.isComposing||e.altKey||e.metaKey)return;
    if(e.key==='Escape'){e.preventDefault();e.stopPropagation();focusList();return;}
    if(editable(e.target))return;
    if((e.target as Element)?.closest?.('[aria-label="Document"]')){if(documentKeys(e))e.stopPropagation();return;}
    if(e.key==='f'&&!e.ctrlKey&&selected){e.preventDefault();e.stopPropagation();fullscreen=true;return;}
    if(e.key==='/'&&!e.ctrlKey){e.preventDefault();e.stopPropagation();searchInput?.focus();return;}
    if(layout==='board'&&issueList?.contains(document.activeElement)){
      const move=direction(e),col=(document.activeElement as HTMLElement)?.closest('.column');
      if(col&&(move==='left'||move==='right')){const groups=[...issueList.querySelectorAll('.column')];const next=groups[groups.indexOf(col)+(move==='left'?-1:1)];const button=next?.querySelector<HTMLElement>('.issue');if(button){e.preventDefault();e.stopPropagation();button.focus();}return;}
    }
    regionKey(e,issueList,inspector);
  }
  async function browse(url:string){try{await Browser.OpenURL(url);}catch{window.open(url,'_blank','noopener');}}
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<section class="issues" aria-label="GitHub issue board" onkeydown={keysInView}>
  <header class="issue-heading"><div><span class="eyebrow">Issue intake</span><h3>From idea to reviewed work</h3><p>Explore GitHub issues, prepare a brief and choose what starts next.</p></div><div class="toolbar"><Button onclick={()=>nav.issuesMenu=true}>Issues menu <kbd>{shortcut('issues.menu')}</kbd></Button><Button variant="primary" onclick={newIssue} disabled={loading||!projects.length}>New issue <kbd>{shortcut('issues.new')}</kbd></Button></div></header>
  <div class="issue-progress" aria-label="Local issue work"><div class="progress-scope"><strong>Local work</strong><small>{project.dir||'All projects'}</small></div>{#each counts as count}<div><strong>{count.n}</strong><small>{count.label}</small></div>{/each}{#if !workCounts}<span class="hint">{countsError?'Counts unavailable':'Reading local work…'}</span>{/if}</div>
  <p class="hint">Local counts cover recorded work in this scope, independently of the GitHub search.</p>
  <div class="issue-controls">
   <div class="toolbar"><form class="search" onsubmit={e=>{e.preventDefault();void refresh();}}><input bind:this={searchInput} data-filter aria-label="Search GitHub issues" placeholder="Search title, #number or label on GitHub…" bind:value={query} /><Button type="submit" disabled={loading}>Search</Button></form>
    <Select aria-label="Issue view" bind:value={filter} options={[{value: "all", label: "All issue work"}, {value: "input", label: "Needs input"}, {value: "working", label: "Working"}, {value: "inspect", label: "To inspect"}, {value: "integrated", label: "Integrated locally"}, {value: "drafts", label: "Draft inbox (" + String(drafts.length ?? '') + ")"}]} />
    <Button onclick={refresh} disabled={loading}>Refresh <kbd>{shortcut('issues.refresh')}</kbd></Button>
   </div>
   <div class="toolbar between"><div class="toolbar"><div class="layout-switch" aria-label="Issue layout"><Button size="sm" variant={layout==='list'?'primary':'default'} onclick={()=>layout='list'}>List</Button><Button size="sm" variant={layout==='board'?'primary':'default'} onclick={()=>layout='board'}>Board</Button></div><span class="hint">{rows.length} loaded issues{#if board} · Updated {ago(board.updated,now)}{/if}</span></div>
    <details class="view-options"><summary>View options</summary><div><p class="hint">Saved on this device for {project.dir||'All projects'}. Selection, filters and scroll are remembered.</p><label>GitHub state<Select aria-label="Issue state" bind:value={issueState} onchange={()=>refresh()} options={[{value: "open", label: "Open issues"}, {value: "closed", label: "Closed issues"}, {value: "all", label: "All issues"}]} /></label><label>Inspector width: {width}%<input aria-label="Inspector width" type="range" min="35" max="65" bind:value={width} /></label><Button size="sm" onclick={resetView}>Reset saved view</Button></div></details>
   </div>
  </div>
  {#if batchSelection.length}<div class="batch-actions" aria-label="Selected issues"><div><strong>{batchSelection.length} selected</strong><span>Review scope and dependencies before starting. Up to 20 issues.</span></div><Button variant="primary" onclick={()=>{batchRows=allRows.filter(r=>batchSelection.includes(r.issue.url));}}>Review selected issues ({batchSelection.length}/20)</Button><Button onclick={()=>batchSelection=[]}>Clear selection</Button></div>{/if}
  {#if countsError}<ReadFailure what="local issue counts" error={countsError} retry={refreshCounts}/>{/if}
  {#if viewError}<Notice>{viewError}</Notice>{/if}
  <div class="issue-import"><IssueLabelImport {projects} onchoose={(p,i)=>show(p,i)} /></div>
  {#if error}<ReadFailure what="GitHub issues" {error} retry={refresh} />{/if}{#if note}<Notice kind="ok">{note}</Notice>{/if}
  {#if draftError}<ReadFailure what="local issue drafts" error={draftError} retry={refreshDrafts} />{/if}
  {#if filter==='drafts'}<section class="drafts" aria-label="Local issue drafts"><h3>Draft inbox <span>{drafts.length}</span></h3><p class="hint">Local only. Review and edit before publishing to GitHub.</p>
    {#each drafts as d(d.id)}<article class="draft"><div><span class="ref">{d.repository.name} · {d.agent?agentName(d.agent):'Agent session / CLI'} · {d.status}</span><strong>{d.title||d.brief?.slice(0,120)||'Issue draft'}</strong>{#if d.error}<p class="hint">{d.error}</p>{/if}
      {#if d.status==='failed'||d.status==='cancelled'}<details><summary>Brief and agent output</summary><pre>{d.brief}{'\n\n'}{d.output??'No output available.'}</pre></details>{/if}
    </div><div class="actions">{#if d.status==='running'}<Button size="sm" disabled={!!draftBusy} onclick={()=>manageDraft(d,true)}>Stop drafting</Button>{:else}<Button size="sm" variant="primary" onclick={()=>reviewDraft(d)}>{d.status==='ready'?'Review draft':'Edit manually'}</Button><Button size="sm" disabled={!!draftBusy} onclick={()=>manageDraft(d)}>Remove draft</Button>{/if}</div></article>{:else}<p class="hint">No local drafts in this scope. Create an issue to capture an idea.</p>{/each}
  </section>{/if}
  {#each board?.warnings??[] as warning}<Notice kind="warn">{warning}</Notice>{/each}
  {#each projects as p}{#if p.error}<Notice kind="warn">{p.name}: {p.error}. Check <code>gh auth status</code>, then refresh.</Notice>{/if}{#if p.limited}<Notice kind="info">{p.name}: showing the first 100 matching issues. Search to narrow the results.</Notice>{/if}{/each}
  {#if loading}<Placeholder>Reading GitHub issues…</Placeholder>{/if}
  {#if !loading&&!projects.length&&!error}<EmptyState title="Choose a repository" description="Start an agent in a GitHub repository, or choose a project with a GitHub origin remote. The board uses your existing GitHub CLI login." action="Choose project" command="project.choose" onaction={()=>nav.projectPicker=true} />
  {:else if filter!=='drafts'&&!loading&&!rows.length&&!error&&!projects.some(p=>p.error)}<EmptyState title="No matching issues" description="Change the search or issue state, or create an issue for this repository." action="New issue" command="issues.new" onaction={newIssue} />{/if}
  {#if filter!=='drafts'}<div class="issue-workspace" class:columns={layout==='board'} style:--inspector-width={`${width}%`}>
    <div class="board" class:list-mode={layout==='list'} data-list aria-label="Issues" bind:this={issueList} onscroll={()=>{if(issueList)scroll=issueList.scrollTop;}}>
      {#each columns.filter(c=>rows.some(r=>groupedStage(r.issue)===c.id)) as col}<section class="column"><h3>{col.label} <span>{rows.filter(r=>groupedStage(r.issue)===col.id).length}</span></h3>
        {#each rows.filter(r=>groupedStage(r.issue)===col.id) as row(row.issue.url)}{@const t=linked(row.issue)}<div class="batch-pick"><label><input type="checkbox" aria-label={`Select ${row.project.name} issue #${row.issue.number} for batch`} checked={batchSelection.includes(row.issue.url)} disabled={row.issue.state!=='open'||t?.state==='open'||(!batchSelection.includes(row.issue.url)&&batchSelection.length>=20)} onchange={()=>toggleBatch(row.issue.url)}/> Select #{row.issue.number}</label></div><button class="issue" class:sel={selected?.issue.url===row.issue.url} aria-current={selected?.issue.url===row.issue.url} data-item onfocus={()=>{void show(row.project,row.issue);}} onclick={()=>{void show(row.project,row.issue);setTimeout(()=>controls(inspector)[0]?.focus(),0);}}><span class="issue-meta"><span class="ref">{row.project.name} · #{row.issue.number}</span>{#if t}<span class="assignment" class:attention={t.live==='permission'&&t.state==='open'}>{taskLabel(t)}</span>{/if}</span><strong>{row.issue.title}</strong><span class="issue-meta"><span class="hint">{t?agentName(t.agent):'No local task'}</span><span class="labels">{(row.issue.labels??[]).slice(0,3).map(l=>l.name).join(' · ')}</span></span></button>{/each}
      </section>{/each}
    </div>
    <aside use:feedbackMotion={{kind:'reveal',key:detailReveal}} class="inspector" aria-label="Issue inspector" bind:this={inspector}>
      {#if selected&&!fullscreen}{@render issueInspector()}{:else if !selected}<div class="inspector-empty"><h3>Select an issue</h3><p class="hint">Read the description, inspect local work or link an existing session.</p><p class="hint"><kbd>j k</kbd> select · <kbd>l</kbd> inspector · <kbd>/</kbd> search</p></div>{/if}
    </aside>
  </div><div class="toolbar hint"><kbd>j k</kbd> select <kbd>h l</kbd> list / inspector <kbd>↵</kbd> inspect <kbd>/</kbd> search</div>{/if}

</section>

{#if batchRows}<IssueBatchPlan rows={batchRows} onclose={()=>{batchRows=null;batchSelection=[];setTimeout(()=>searchInput?.focus(),0);}} onchanged={()=>{onchanged();void refreshCounts();}}/>{/if}

{#if compose}<Dialog title={draftID?"Review issue draft":"Create GitHub issue"} onclose={close} {busy} onkey={e=>{if(e.ctrlKey&&e.key==='Enter'){e.preventDefault();void create();return true;}return false;}}>
  <form onsubmit={e=>{e.preventDefault();void create();}}><fieldset disabled={busy}>
    <label>Repository<Select aria-label="Issue repository" bind:value={repo} options={[...(composeProjects).map(p => ({value: p.name, label: String(p.name)}))]} /></label>
    <div class="actions"><Button onclick={()=>ai=!ai}>{ai?'Hide drafting help':'Draft with an agent'}</Button><span class="hint">Or ask any agent session to run <code>hive issue draft --help</code>.</span></div>
    {#if ai}<div class="draft-assist"><label>What should the issue cover?<textarea aria-label="Issue brief" rows="3" maxlength="16000" bind:value={brief} placeholder="Describe the bug or idea. The agent can inspect this repository and propose acceptance criteria."></textarea></label><label>Drafting agent<Select aria-label="Drafting agent" bind:value={agent} options={headlessOptions()} /></label><p class="hint">Uses agent quota in read-only mode. Includes the title and description below as context. The result goes to your local draft inbox.</p><Button onclick={draftWithAgent} disabled={busy||!brief.trim()}>Start drafting</Button></div>{/if}
    <label>Title<input data-autofocus aria-label="Issue title" maxlength="256" bind:value={title} required /></label>
    <label>Description<textarea aria-label="Issue description" rows="8" bind:value={body} placeholder="What needs to change? How will you know it works?"></textarea></label>
    <p class="hint">Creates an issue on github.com/{repo}. <kbd>Ctrl Enter</kbd> submits.</p>
    {#if formError}<Notice>{formError}</Notice>{/if}
    <div class="actions"><Button type="submit" variant="primary" disabled={busy||!title.trim()}>Create issue on GitHub</Button><Button onclick={close}>Cancel</Button></div>
  </fieldset></form>
</Dialog>{/if}

{#snippet issueInspector()}
  {#if selected}{@const t=selectedTask}
  <div class="viewer" class:fullscreen bind:this={documentPane}><p class="ref">{selected.project.name} · #{selected.issue.number}</p><h3 class="issue-title">{detail?.title??selected.issue.title}</h3>
    <div class="toolbar"><span class="hint">{detail?.state??selected.issue.state} · GitHub assignees: {(detail?.assignees??[]).map(a=>a.login).join(', ')||'none'}</span><Button size="sm" onclick={()=>browse(selected!.issue.url)}>Open on GitHub</Button><Button size="sm" onclick={()=>fullscreen=!fullscreen}>{fullscreen?'Exit fullscreen':'Fullscreen'} <kbd>f</kbd></Button></div>
    {#if detailError}<Notice>{detailError}</Notice>{/if}
    <div class="inspector-tabs" aria-label="Issue sections"><Button size="sm" variant={inspectTab==='description'?'primary':'default'} onclick={()=>inspectTab='description'}>Description</Button><Button size="sm" variant={inspectTab==='work'?'primary':'default'} onclick={()=>inspectTab='work'}>Local work {attempts.length||''}</Button></div>
    {#if inspectTab==='description'}
    {#if t?.state==='open'&&t.live==='permission'}<div class="next-action"><strong>Waiting for your response</strong><p class="hint">{t.why}</p><Button onclick={()=>terminal(t)}>Open terminal →</Button></div>{/if}
    {#if detailLoading}<Placeholder>Reading issue…</Placeholder>{:else if detail}<PreviewDoc html={detail.html||'<p>No description provided.</p>'} />{/if}
    {/if}
    {#if unstarted&&t?.state==='open'}<Notice kind="warn">Task created; the agent did not start: {unstarted.why}</Notice><Button onclick={retry} disabled={busy}>Retry starting {agentName(unstarted.task.agent)}</Button>{/if}
    {#if inspectTab==='work'}
    {#if attempts.length>1}<label>Task attempt<Select aria-label="Task attempt" bind:value={attempt} options={[{value: "", label: "Latest active attempt"}, ...(attempts).map(a => ({value: a.id, label: String(agentName(a.agent) ?? '') + " · " + String(taskStatus(a) ?? '') + " · " + String(ago(a.created,now))}))]} /></label>{/if}
    {#if t}<div class="task-work"><h3>Local issue work</h3><p class="hint">Base checkpoint: <code>{t.baseCommit}</code> · integration destination: <b>{t.base}</b>. Agent activity is not a recorded test result.</p><TaskDetail task={t} {now} {onchanged} onnote={text=>note=text} /><Button onclick={()=>{close();ontask(t);}}>Open task in Work</Button>{#if t.state==='merged'}<p class="hint">Integrated locally. Push, PR creation and closing the GitHub issue are separate actions.</p><Button onclick={()=>{close();nav.rebuild=true;}}>Rebuild &amp; reload</Button>{/if}</div>{/if}
    <IssueSessions project={selected.project} issue={selected.issue} />
    {/if}
    {#if detail?.state==='open'&&!started&&linked(detail)?.state!=='open'}<IssueLaunchPlan issue={detail} project={selected.project} onstarted={result=>{if(result.task){started=result.task;inspectTab='work';if(result.error&&result.item.launchFailed)unstarted={task:result.task,why:result.error};else if(result.error)note=result.error;setTimeout(()=>inspector?.focus(),0);}else if(result.error)note=result.error;onchanged();}} onqueued={item=>{note=`Queued ${item.title}: held until explicitly started or released.`;onchanged();}} />{/if}
    <p class="hint"><kbd>h</kbd> list · <kbd>Tab</kbd> controls · <kbd>F</kbd> fullscreen. Focus the document for J / K scrolling. Local merges leave the GitHub issue open for you to close.</p>
  </div>
  {/if}
{/snippet}
{#if selected&&fullscreen}<Dialog title={`${selected.project.name} #${selected.issue.number}`} onclose={()=>fullscreen=false} {busy} wide fullscreen onkey={documentKeys}>{@render issueInspector()}</Dialog>{/if}

<style>
 .issue-heading{display:flex;justify-content:space-between;align-items:center;gap:var(--sp-8);flex-wrap:wrap}.issue-heading h3{margin:var(--sp-2) 0;font-size:var(--fs-xl);font-weight:500}.issue-heading p{margin:var(--sp-3) 0 0;color:var(--text-dim);font-size:var(--fs-sm)}.eyebrow{font:var(--fs-2xs) var(--mono);text-transform:uppercase;letter-spacing:.1em;color:var(--accent)}
 .issue-progress{display:flex;align-items:center;gap:var(--sp-10);flex-wrap:wrap;padding:var(--sp-8);border:1px solid var(--border-soft);border-radius:var(--r-lg);background:var(--surface-panel)}.issue-progress>div{display:grid;gap:var(--sp-2)}.issue-progress strong{font:var(--fs-xl) var(--font);font-variant-numeric:tabular-nums}.issue-progress small{font-size:var(--fs-xs);color:var(--text-faint)}.issue-progress .progress-scope{margin-right:auto;min-width:0;max-width:100%}.progress-scope strong{font-size:var(--fs-sm)}.progress-scope small{overflow-wrap:anywhere}.issue-controls{display:grid;gap:var(--sp-5)}.layout-switch{display:flex;gap:var(--sp-2)}.batch-actions{display:flex;align-items:center;gap:var(--sp-5);flex-wrap:wrap;padding:var(--sp-6);border:1px solid var(--border);border-radius:var(--r-md);background:var(--surface-selected)}.batch-actions>div{display:grid;gap:var(--sp-2);margin-right:auto}.batch-actions span{font-size:var(--fs-xs);color:var(--text-dim)}.issue-import:empty{display:none}
 @media(max-width:600px){.issue-progress{gap:var(--sp-6);padding:var(--sp-6);display:grid;grid-template-columns:repeat(3,minmax(0,1fr))}.issue-progress .progress-scope{grid-column:1/-1}.issue-heading{gap:var(--sp-5)}.issue-heading h3{font-size:var(--fs-lg)}}

 .batch-pick{font-size:var(--fs-xs);color:var(--text-dim);padding:var(--sp-2) var(--sp-3)}.batch-pick label{display:flex;align-items:center;gap:var(--sp-3)}
 .between,.issue-meta{justify-content:space-between}.issue-meta{display:flex;gap:var(--sp-5);align-items:center;flex-wrap:wrap}.issue-workspace{--inspector-width:48%;display:grid;grid-template-columns:minmax(0,1fr) minmax(0,var(--inspector-width));height:max(calc(360px * var(--ui-scale)),calc(100dvh - 470px * var(--ui-scale)));border:1px solid var(--border);border-radius:var(--r-lg);overflow:hidden;background:var(--bg-panel)}.issue-workspace.columns{grid-template-columns:1fr;height:auto;max-height:none}.inspector{min-width:0;overflow:auto;border-left:1px solid var(--border-dialog-divider);padding:var(--sp-12);background:var(--surface-panel)}.inspector-empty{display:grid;gap:var(--sp-8);padding:var(--sp-12)}.inspector-tabs{display:flex;gap:var(--sp-4);padding:var(--sp-5) 0;border-bottom:1px solid var(--border-soft)}.next-action{display:grid;gap:var(--sp-5);padding:var(--sp-8);background:var(--warn-soft);border:1px solid var(--sidebar-attention-border);border-radius:var(--r-lg)}.next-action strong,.assignment.attention{color:var(--warn)}.view-options{font-size:var(--fs-xs);color:var(--text-dim)}.view-options summary{cursor:pointer;padding:var(--sp-4)}.view-options>div{display:grid;gap:var(--sp-6);padding:var(--sp-8);border:1px solid var(--border);border-radius:var(--r-lg);background:var(--bg-panel)}
 .board.list-mode{display:block;overflow:auto;min-height:0}.list-mode .column{border:0;padding:0}.list-mode .column>h3{padding:var(--sp-6) var(--sp-8);margin:0;background:var(--surface-sidebar);font-size:var(--fs-xs);font-weight:500}.list-mode .issue{margin:0;border:0;border-bottom:1px solid var(--border-soft);border-radius:0;box-shadow:none;background:none;padding:var(--sp-7) var(--sp-8)}.list-mode .issue.sel{background:var(--surface-menu-selected);box-shadow:var(--shadow-menu-selected)}.columns .inspector{border-left:0;border-top:1px solid var(--border);max-height:calc(600px * var(--ui-scale))}.columns .board{padding:var(--sp-8)}
 @media(max-width:950px){.issue-workspace{grid-template-columns:1fr;height:auto;max-height:none}.board.list-mode{max-height:calc(340px * var(--ui-scale))}.inspector{border-left:0;border-top:1px solid var(--border);max-height:calc(550px * var(--ui-scale));padding:var(--sp-8)}}

 .drafts{border:1px solid var(--panel-border);background:var(--surface-panel);border-radius:var(--r-lg);padding:var(--sp-8)}.draft{display:flex;justify-content:space-between;gap:var(--sp-6);flex-wrap:wrap;padding-top:var(--sp-6);margin-top:var(--sp-6);border-top:1px solid var(--border-soft)}.draft>div:first-child{flex:1;min-width:0}.draft strong{display:block;font-size:var(--fs-sm);overflow-wrap:anywhere}.draft pre{white-space:pre-wrap;overflow-wrap:anywhere;max-height:calc(220px * var(--ui-scale));overflow:auto;font-size:var(--fs-xs)}.draft summary{font-size:var(--fs-xs);color:var(--text-dim);cursor:pointer}.draft-assist{display:grid;gap:var(--sp-5);padding:var(--sp-6);border:1px solid var(--border);border-radius:var(--r-lg)}
 .task-work{display:grid;gap:var(--sp-5);border-top:1px solid var(--border-soft);padding-top:var(--sp-6)}
 .issues{display:grid;gap:var(--sp-6);min-width:0}.toolbar,.actions{display:flex;align-items:center;flex-wrap:wrap;gap:var(--sp-4)}.search{display:flex;gap:var(--sp-4);flex:1;min-width:0}.search input{width:100%;min-width:0}
 .hint,.ref,.labels{color:var(--text-faint);font-size:var(--fs-xs);line-height:1.7;overflow-wrap:anywhere}.hint{margin:0}.board{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,calc(240px * var(--ui-scale))),1fr));gap:var(--sp-6);align-items:start}.column{min-width:0;border-top:1px solid var(--border);padding-top:var(--sp-5)}h3{margin:0 0 var(--sp-3);font-size:var(--fs-lg);color:var(--text-section)}h3 span{margin-left:var(--sp-3);font-size:var(--fs-xs);color:var(--text-faint)}
 .issue{display:grid;gap:var(--sp-4);text-align:left;width:100%;margin-top:var(--sp-5);padding:var(--sp-8);background:var(--surface-panel);border:1px solid var(--panel-border);box-shadow:var(--shadow-panel);border-radius:var(--r-lg);color:var(--text);font:inherit;cursor:pointer}.issue strong{font-size:var(--fs-sm);line-height:1.6;overflow-wrap:anywhere}.issue:hover{border-color:var(--border)}.issue:focus-visible{outline:2px solid var(--accent);outline-offset:2px}.assignment{font-size:var(--fs-xs);color:var(--accent)}.ref{font-family:var(--mono)}.labels:empty{display:none}
 fieldset{border:0;padding:0;margin:0;display:grid;gap:var(--sp-8);min-width:0}label{display:grid;gap:var(--sp-3);font-size:var(--fs-sm);color:var(--text-dim)}input,textarea{max-width:100%;min-width:0}textarea{resize:vertical}.viewer{display:flex;flex-direction:column;gap:var(--sp-6);min-height:0}.viewer.fullscreen{flex:1}.issue-title{font-size:var(--fs-xl);overflow-wrap:anywhere}
 @media(max-width:700px){.search{flex-basis:100%}}
</style>

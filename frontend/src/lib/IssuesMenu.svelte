<script lang="ts">
  import { tick, untrack } from 'svelte';
  import { nav } from './nav.svelte';
  import { project, inProject } from './project.svelte';
  import { commands } from './keys/commands.svelte';
  import { go } from './keys/global';
  import { keys } from './keys/keys.svelte';
  import { label } from './keys/bindings';
  import { regionKey,editable } from './keys/regions';
  import { taskStatus,canInspect } from './issue-workflow';
  import { openTaskTerminal } from './task-terminal';
  import { agentName } from './agents';
  import { base, ago, clock, plural } from './format';
  import { errText } from './api/rpc';
  import { listIssues, listIssueDrafts, type IssueBoard, type IssueProject, type Issue, type IssueDraft } from './api/issues';
  import { listTasks, taskDiff, taskReviews, type Task, type TaskDiff, type ReviewView } from './api/tasks';
  import Dialog from './ui/Dialog.svelte';
  import Icon from './ui/Icon.svelte';
  import Button from './ui/Button.svelte';
  import Notice from './ui/Notice.svelte';

  const actions = [
    {key:'s',id:'issues.start',title:'Start or resume work',description:'Pick an issue and continue with an agent',icon:'terminals',preview:'Continue issue work',help:'Linked work in this project. Items needing your input come first.'},
    {key:'b',id:'work.issues',title:'Open issue board',description:'Issues and their linked work',icon:'board',preview:'Recent issues',help:'A quick view of the project before opening the full board.'},
    {key:'f',id:'issues.find',title:'Find an issue',description:'Search this repository',icon:'search',preview:'Find an issue',help:'Recent issues to recognize quickly. Open search to narrow the full list.'},
    {key:'n',id:'issues.create',title:'Create an issue',description:'Capture an idea or a bug',icon:'issueNew',preview:'Your local drafts',help:'Pick up an unfinished idea, or create a new issue.'},
    {key:'r',id:'issues.review',title:'Review work',description:'Inspect changes and integrate locally',icon:'review',preview:'Work to inspect',help:'Agent activity and saved reviews. Completion does not imply tests passed.'},
  ];
  let search=$state(''),actionError=$state('');
  let integrationFocus=$state('');
  let selected=$state('s'), tasks=$state<Task[]|null>(null), drafts=$state<IssueDraft[]|null>(null), board=$state<IssueBoard|null>(null);
  let taskError=$state(''), draftError=$state(''), issueError=$state('');
  let tasksLoading=$state(false), draftsLoading=$state(false), issuesLoading=$state(false);
  let taskTime=$state(''), draftTime=$state(''), issueTime=$state('');
  let now=$state(Date.now());
  let list:HTMLDivElement|undefined=$state(), panel:HTMLElement|undefined=$state();
  type Inspection={loading:boolean;diff:TaskDiff|null;reviews:ReviewView[];error:string;fetched:string};
  let inspections=$state<Record<string,Inspection>>({});
  let epoch=0,taskRequest=0,draftRequest=0,issueRequest=0,searchFocusRequest=0;
  const current=$derived(actions.find(a=>a.key===selected)!);
  const issueTasks=$derived((tasks??[]).filter(t=>t.issueUrl && (inProject(t.repo)||inProject(t.worktree))));
  const active=$derived(issueTasks.filter(t=>t.state==='open').sort((a,b)=>Number(b.live==='permission')-Number(a.live==='permission') || Date.parse(b.created)-Date.parse(a.created)));
  const reviewable=$derived(issueTasks.filter(t=>canInspect(t)).sort((a,b)=>Number(a.state==='merged')-Number(b.state==='merged') || Date.parse(b.created)-Date.parse(a.created)));
  const rows=$derived((board?.projects??[]).flatMap(p=>(p.issues??[]).map(issue=>({project:p,issue}))).sort((a,b)=>Date.parse(b.issue.updatedAt)-Date.parse(a.issue.updatedAt)));
  const shownTasks=$derived((selected==='r'?reviewable:active).slice(0,4));
  const loading=$derived(selected==='n'?draftsLoading:selected==='b'||selected==='f'?issuesLoading:tasksLoading);
  const error=$derived(selected==='n'?draftError:selected==='b'||selected==='f'?issueError:taskError);
  const refreshed=$derived(selected==='n'?draftTime:selected==='b'||selected==='f'?issueTime:taskTime);
  const status=taskStatus;
  const matches=$derived(rows.filter(r=>selected!=='f'||(`${r.issue.number} ${r.issue.title} ${(r.issue.labels??[]).map(l=>l.name).join(' ')}`).toLowerCase().includes(search.toLowerCase())));
  async function terminal(t:Task){actionError='';try{await openTaskTerminal(t);}catch(e){actionError=errText(e);}}
  const issueNumber=(t:Task)=>t.issueUrl?.match(/\/issues\/(\d+)\/?$/)?.[1];
  const excerpt=(text:string,n=170)=>{const compact=text.replace(/\s+/g,' ').trim();return compact.length>n?compact.slice(0,n)+'…':compact;};

  async function loadTasks() {
    if(tasksLoading)return;const mine=++taskRequest,visit=epoch;tasksLoading=true;
    try{const value=await listTasks();if(visit===epoch&&mine===taskRequest){tasks=value??[];taskError='';taskTime=new Date().toISOString();}}
    catch(e){if(visit===epoch&&mine===taskRequest)taskError=errText(e);}
    finally{if(visit===epoch&&mine===taskRequest)tasksLoading=false;}
  }
  async function loadDrafts() {
    if(draftsLoading)return;const mine=++draftRequest,visit=epoch,scope=project.dir;draftsLoading=true;
    try{const value=await listIssueDrafts(scope);if(visit===epoch&&mine===draftRequest){drafts=value??[];draftError='';draftTime=new Date().toISOString();}}
    catch(e){if(visit===epoch&&mine===draftRequest)draftError=errText(e);}
    finally{if(visit===epoch&&mine===draftRequest)draftsLoading=false;}
  }
  async function loadIssues() {
    if(issuesLoading)return;const mine=++issueRequest,visit=epoch,scope=project.dir;issuesLoading=true;
    try{const value=await listIssues(scope,'open','');if(visit===epoch&&mine===issueRequest){board=value;issueError='';issueTime=value.updated;}}
    catch(e){if(visit===epoch&&mine===issueRequest)issueError=errText(e);}
    finally{if(visit===epoch&&mine===issueRequest)issuesLoading=false;}
  }
  function refresh(){if(selected==='n')void loadDrafts();else if(selected==='b'||selected==='f')void loadIssues();else void loadTasks();}
  $effect(()=>{
    const open=nav.issuesMenu;void project.dir;
    if(!open)return;
    untrack(()=>{
      epoch++;selected='s';search='';actionError='';tasks=null;drafts=null;board=null;inspections={};
      taskError='';draftError='';issueError='';taskTime='';draftTime='';issueTime='';
      tasksLoading=false;draftsLoading=false;issuesLoading=false;now=Date.now();void loadTasks();
    });
    const timer=setInterval(()=>{if(!document.hidden){now=Date.now();if(selected==='s'||selected==='r')void loadTasks();else if(selected==='n')void loadDrafts();}},5000);
    return()=>{epoch++;clearInterval(timer);};
  });
  $effect(()=>{
    if(!nav.issuesMenu)return;
    if((selected==='b'||selected==='f')&&!board&&!issuesLoading&&!issueError)untrack(()=>{void loadIssues();});
    if(selected==='n'&&!drafts&&!draftsLoading&&!draftError)untrack(()=>{void loadDrafts();});
  });
  function choose(id:string){nav.issueTarget=null;nav.issueDraftTarget=null;nav.issueIntent='';nav.issuesMenu=false;void commands.get(id)?.run({list:null});}
  function openTask(t:Task){nav.issueTarget=null;nav.issueDraftTarget=null;nav.issueIntent='';nav.workTab=selected==='r'?'review':'tasks';nav.workTask=t.id;go('tasks');}
  function openIntegration(t:Task){integrationFocus=t.id;nav.issueTarget=null;nav.issueDraftTarget=null;nav.issueIntent='';nav.workTab='tasks';nav.workTask=t.id;go('tasks');}
  $effect(()=>{
    const id=integrationFocus;if(!id)return;
    if(nav.issuesMenu||nav.view!=='hive'){integrationFocus='';return;}
    if(nav.workSelection!==`t:${id}`)return;
    void tick().then(()=>{if(integrationFocus!==id||nav.issuesMenu||nav.view!=='hive'||nav.workSelection!==`t:${id}`)return;document.querySelector<HTMLElement>('main [aria-label="Local integration evidence"]')?.focus();integrationFocus='';});
  });
  function openIssue(p:IssueProject,i:Issue){nav.issueDraftTarget=null;nav.issueIntent='';nav.issueTarget={project:p,issue:i};nav.workTab='issues';go('tasks');}
  function openDraft(d:IssueDraft){nav.issueTarget=null;nav.issueIntent='';nav.issueDraftTarget=d;nav.workTab='issues';go('tasks');}
  async function inspect(t:Task,retry=false){
    if(inspections[t.id]&&!retry)return;
    const visit=epoch;inspections[t.id]={loading:true,diff:null,reviews:[],error:'',fetched:''};
    const [diff,reviews]=await Promise.allSettled([t.state==='open'?taskDiff(t.id):Promise.resolve(null),taskReviews(t.id)]);
    if(visit!==epoch)return;
    inspections[t.id]={loading:false,fetched:new Date().toISOString(),diff:diff.status==='fulfilled'?diff.value:null,reviews:reviews.status==='fulfilled'?reviews.value??[]:[],error:[diff,reviews].filter(r=>r.status==='rejected').map(r=>errText((r as PromiseRejectedResult).reason)).join(' · ')};
  }
  function key(e:KeyboardEvent):boolean {
    if(e.isComposing||e.altKey||e.metaKey)return false;
    if(e.key==='Escape'&&panel?.contains(document.activeElement)){
      searchFocusRequest++;
      e.preventDefault();list?.querySelector<HTMLElement>('.current')?.focus();return true;
    }
    if(editable(e.target))return false;
    if(regionKey(e,list,panel))return true;
    if(e.ctrlKey)return false;
    if(e.key==='/'){
      e.preventDefault();selected='f';
      const request=++searchFocusRequest,visit=epoch,from=document.activeElement;
      void tick().then(()=>{if(request===searchFocusRequest&&visit===epoch&&nav.issuesMenu&&selected==='f'&&document.activeElement===from)panel?.querySelector('input')?.focus();});
      return true;
    }
    const a=actions.find(a=>a.key===e.key.toLowerCase());
    if(a){e.preventDefault();choose(a.id);return true;}return false;
  }

</script>

{#if nav.issuesMenu}
  <Dialog title="Issues" onclose={()=>nav.issuesMenu=false} onkey={key} wide flush centered height="calc(700px * var(--ui-scale))">
    {#snippet heading()}<div class="heading"><span class="mark"><Icon name="board" /></span><div><span class="eyebrow">Workspace</span><h2>Issues</h2></div></div>{/snippet}
    <div class="scope"><Icon name="folder" /><strong title={project.dir}>{project.dir?base(project.dir):'All projects'}</strong><span>{project.dir?'Selected project':'Across your issue work'}</span><Button size="sm" onclick={()=>{nav.workTab='attention';go('tasks');}}>Needs me →</Button></div>
    <div class="split">
      <div class="actions" bind:this={list} aria-label="Issue actions">
        {#each actions as a,i}<button class="action" class:primary={i===0} class:current={selected===a.key} aria-current={selected===a.key} data-autofocus={i===0?true:undefined} aria-label={a.title} aria-controls="issue-menu-preview" onfocus={()=>selected=a.key} onmousemove={e=>{if((e.movementX||e.movementY)&&!panel?.contains(document.activeElement))selected=a.key;}} onclick={()=>choose(a.id)}><span class="glyph"><Icon name={a.icon} /></span><span class="copy"><strong>{a.title}</strong><small>{a.key==='s'&&tasks!==null?`${active.filter(t=>t.live==='permission').length} need input · ${active.filter(t=>t.live==='working').length} working`:a.key==='r'&&tasks!==null?`${reviewable.length} tasks to inspect`:a.description}</small></span><kbd>{a.key}</kbd></button>{/each}
      </div>
      <section class="side" id="issue-menu-preview" aria-label="Issue preview" bind:this={panel}>
        <div class="side-top"><span class="eyebrow">Project preview</span><Button size="sm" disabled={loading} onclick={refresh}>{loading?'Refreshing…':'Refresh'}</Button></div>
        <h3>{current.preview}</h3><p class="sub">{current.help}</p>
        {#if actionError}<Notice>{actionError}</Notice>{/if}
        {#if selected==='f'}<label class="preview-search">Search loaded issues<input aria-label="Find in issue preview" placeholder="Title, #number or label…" bind:value={search} /></label><Button size="sm" onclick={()=>choose('issues.find')}>Search on GitHub →</Button>{/if}
        {#if error}<Notice>{error}{refreshed?' Showing the last successful result.':''}</Notice>{/if}
        {#if selected==='s'||selected==='r'}
          {#if tasks!==null}<div class="stats"><span><i class="dot working"></i><b>{active.filter(t=>t.live==='working').length}</b> working</span><span><i class="dot attention"></i><b>{active.filter(t=>t.live==='permission').length}</b> need input</span><span><b>{active.filter(t=>t.live==='stopped').length}</b> stopped</span></div>{/if}
          {#each shownTasks as t,i (t.id)}
            {#if selected==='s'&&(i===0||t.live==='permission'!== (shownTasks[i-1].live==='permission'))}<p class="group-label">{t.live==='permission'?'Needs your input':'Other local work'}</p>{/if}<article class="preview-card" class:attention={t.live==='permission'&&t.state==='open'}>
            <div class="meta"><span>{issueNumber(t)?`#${issueNumber(t)} · `:''}{agentName(t.agent)}</span><span class="state"><i class="dot" class:working={t.live==='working'} class:attention={t.live==='permission'}></i>{status(t)}</span></div>
            <h4>{t.title.replace(/^#\d+\s*/, '')}</h4>{#if t.activity || t.why && t.why!==status(t)}<p>{t.activity||t.why}</p>{/if}
            <div class="card-foot"><span title={t.repo}>{base(t.repo)}</span>{#if selected==='s'&&t.state==='open'&&t.live!=='stopped'}<Button size="sm" onclick={()=>terminal(t)}>Open terminal →</Button>{/if}<Button size="sm" onclick={()=>openTask(t)}>{selected==='r'?'Inspect task':'Open task'} →</Button></div>
            {#if selected==='r'}{@const detail=inspections[t.id]}<details class="inspection" ontoggle={e=>{if(e.currentTarget.open)void inspect(t);}}><summary>Changes & saved reviews</summary>
              {#if detail?.loading}<p>Reading changes…</p>{:else if detail}
                {#if detail.error}<Notice>{detail.error}</Notice><Button size="sm" onclick={()=>inspect(t,true)}>Retry details</Button>{/if}
                {#if detail.diff}<p>{plural(detail.diff.files?.length??0,'changed file')} · {plural(detail.diff.commits?.length??0,'commit')}{detail.diff.dirty?' · Uncommitted changes':''}{detail.diff.truncated?' · Diff truncated':''}</p><p>Into {t.base}</p>{/if}
                {#if t.state==='merged'}<p>The task was integrated locally. Its working diff is no longer available after cleanup.</p><Button size="sm" onclick={()=>openIntegration(t)}>View integration evidence</Button>{/if}
                {#each detail.reviews.slice(0,2) as review}<div class="saved-review"><strong>{agentName(review.reviewer)} · {review.status}</strong><p>{excerpt(review.error||review.output||'No review output yet.',250)}</p></div>{:else}{#if !detail.error}<p>No saved reviews.</p>{/if}{/each}
                <div class="card-foot"><span>Details read {clock(detail.fetched)}</span><Button size="sm" onclick={()=>inspect(t,true)}>Refresh details</Button></div>
              {/if}
            </details>{/if}</article>
          {:else}{#if !error}<p class="empty">{tasks===null?'Reading local issue work…':selected==='r'?'No linked work to inspect in this scope.':'No active issue tasks here. Choose an issue to start working.'}</p>{/if}{/each}
          {#if (selected==='r'?reviewable:active).length>4}<button class="text-link" onclick={()=>choose(selected==='r'?'issues.review':'issues.start')}>See all linked work →</button>{/if}
        {:else if selected==='n'}
          {#each (drafts??[]).slice(0,4) as draft (draft.id)}<article class="preview-card"><div class="meta"><span>{draft.repository.name}</span><span>{draft.status}</span></div><h4>{draft.title||'Untitled draft'}</h4><p>{excerpt(draft.error||draft.body||draft.brief||'No description yet.')}</p><div class="card-foot"><span>Local draft · {ago(draft.created,now)}</span><Button size="sm" onclick={()=>openDraft(draft)}>Open draft →</Button></div></article>
          {:else}{#if !error}<p class="empty">{drafts===null?'Reading local drafts…':'No local drafts in this scope. Capture an idea with Create an issue.'}</p>{/if}{/each}
          {#if (drafts?.length??0)>4}<button class="text-link" onclick={()=>choose('work.issues')}>See all drafts →</button>{/if}
        {:else}
          {#each board?.warnings??[] as warning}<Notice kind="warn">{warning}</Notice>{/each}
          {#each board?.projects??[] as p}{#if p.error}<Notice>{p.name}: {p.error}</Notice>{/if}{#if p.limited}<p class="muted">{p.name}: showing a limited issue list.</p>{/if}{/each}
          {#each matches.slice(0,4) as row (row.issue.url)}<button class="issue-row" onclick={()=>openIssue(row.project,row.issue)}><span class="meta"><span>{row.project.name} · #{row.issue.number}</span><span>{ago(row.issue.updatedAt,now)}</span></span><strong>{row.issue.title}</strong>{#if selected==='b'}<span class="excerpt">{excerpt(row.issue.body)||'No description provided.'}</span>{/if}<span class="tags">{#each (row.issue.labels??[]).slice(0,3) as tag}<span>{tag.name}</span>{/each}</span></button>
          {:else}{#if !error&&!board?.warnings?.length&&!board?.projects?.some(p=>p.error)}<p class="empty">{!board?'Reading GitHub issues…':!board.projects?.length?'Choose a project to see its GitHub issues.':search?'No loaded issues match this search.':'No open issues found in this scope.'}</p>{/if}{/each}
          {#if rows.length>4}<button class="text-link" onclick={()=>choose(current.id)}>See all issues →</button>{/if}
        {/if}
        {#if refreshed}<p class="updated">{error?'Last successful refresh':'Refreshed'} {clock(refreshed)}{selected==='b'||selected==='f'?' · GitHub':' · Local work'}</p>{/if}
      </section>
    </div>
    <footer class="footer"><span><kbd>j k</kbd> select <kbd>h l</kbd> actions / preview <kbd>↵</kbd> open</span><span>{label(keys.keysFor('issues.menu')[0]??'leader i')}</span></footer>
  </Dialog>
{/if}

<style>
  .preview-search{display:grid;gap:var(--sp-3);font-size:var(--fs-xs);color:var(--text-dim);margin-bottom:var(--sp-5)}.preview-search input{min-width:0;width:100%}.group-label{font-size:var(--fs-2xs);letter-spacing:.1em;text-transform:uppercase;color:var(--text-faint);margin:var(--sp-8) 0 var(--sp-5)}
  .heading{display:flex;align-items:center;gap:var(--sp-7)}.mark{width:calc(43px * var(--ui-scale));height:calc(43px * var(--ui-scale));display:grid;place-items:center;background:var(--surface-sidebar);border:1px solid var(--border);border-radius:var(--r-lg);box-shadow:var(--shadow-control);color:var(--accent)}
  .eyebrow{font-size:var(--fs-2xs);letter-spacing:.12em;text-transform:uppercase;color:var(--text-faint)}h2{font-size:var(--fs-xl);letter-spacing:-.035em;font-weight:550;margin:var(--sp-2) 0 0}.scope{display:flex;align-items:center;flex-wrap:wrap;gap:var(--sp-5);padding:0 var(--sp-12) var(--sp-10);font-size:var(--fs-xs);color:var(--text-dim)}.scope strong{font-weight:500;color:var(--text);overflow-wrap:anywhere}.scope>span{border-left:1px solid var(--border-dialog-divider);padding-left:var(--sp-5);color:var(--text-faint)}
  .scope,.footer{flex-shrink:0}
  /* Preview content must not move the action rows under a stationary pointer. */
  .split{flex:1;min-height:0;display:grid;grid-template-columns:minmax(280px,.8fr) minmax(0,1.2fr);border-top:1px solid var(--border-soft)}.actions{padding:var(--sp-8) var(--sp-7);overflow-y:auto;scrollbar-gutter:stable}.action{width:100%;display:flex;align-items:center;gap:var(--sp-7);text-align:left;border:1px solid transparent;background:none;color:var(--text);border-radius:var(--r-lg);padding:var(--sp-8) var(--sp-6);cursor:pointer;font:inherit;min-height:var(--menu-row-h);transition:background .15s,border-color .15s}.action+.action{border-top-color:var(--border-soft)}.action .glyph{width:calc(34px * var(--ui-scale));height:calc(34px * var(--ui-scale));display:grid;place-items:center;color:var(--text-dim);flex:none}.copy{flex:1;min-width:0}.action strong{display:block;font-weight:500;font-size:var(--fs-sm)}.action small{display:block;color:var(--text-faint);font-size:var(--fs-xs);line-height:1.55;margin-top:var(--sp-2)}.primary{margin-bottom:var(--sp-5);border-color:var(--border-soft)}.primary .glyph{color:var(--accent);background:var(--accent-soft);border:1px solid var(--border);border-radius:var(--r-md)}.action.current{background:var(--surface-menu-selected);border-color:var(--border);box-shadow:var(--shadow-menu-selected)}.action.current small{color:var(--text-dim)}.action:hover{background:var(--bg-menu-hover)}.action:focus-visible,.issue-row:focus-visible,.text-link:focus-visible{outline:2px solid var(--accent);outline-offset:2px}.action kbd{flex:none}
  .side{padding:var(--sp-12);border-left:1px solid var(--border-dialog-divider);background:var(--surface-panel);min-width:0;min-height:0;overflow-y:auto;scrollbar-gutter:stable}.side-top{display:flex;justify-content:space-between;gap:var(--sp-4);align-items:center}.side h3{font-weight:500;font-size:var(--fs-num);letter-spacing:-.025em;margin:var(--sp-7) 0 var(--sp-4)}.sub{font-size:var(--fs-sm);color:var(--text-dim);line-height:1.6;margin:0 0 var(--sp-10)}.stats{display:flex;flex-wrap:wrap;gap:var(--sp-9);padding-bottom:var(--sp-9);border-bottom:1px solid var(--border-soft);margin-bottom:var(--sp-10)}.stats span{font-size:var(--fs-xs);color:var(--text-faint);display:flex;align-items:center;gap:var(--sp-3)}.stats b{font-size:var(--fs-num);font-weight:500;color:var(--text)}.dot{width:5px;height:5px;border-radius:50%;display:inline-block;flex:none;background:var(--text-faint)}.dot.working{background:var(--ok)}.dot.attention{background:var(--warn)}
  .preview-card{background:var(--bg-dialog);border:1px solid var(--border-soft);border-radius:var(--r-lg);padding:var(--sp-7);margin-bottom:var(--sp-5)}.preview-card.attention{border-color:var(--sidebar-attention-border);background:var(--warn-soft)}.meta{display:flex;flex-wrap:wrap;gap:var(--sp-4);justify-content:space-between;font-size:var(--fs-xs);color:var(--text-faint);margin-bottom:var(--sp-4);overflow-wrap:anywhere}.state{display:flex;align-items:center;gap:var(--sp-3);color:var(--text-dim)}.attention .state{color:var(--warn)}h4{font-size:var(--fs-sm);font-weight:500;line-height:1.5;margin:0 0 var(--sp-3);overflow-wrap:anywhere}.preview-card p{font-size:var(--fs-xs);line-height:1.6;color:var(--text-dim);margin:var(--sp-3) 0;overflow-wrap:anywhere}.card-foot{display:flex;flex-wrap:wrap;justify-content:space-between;align-items:center;gap:var(--sp-5);margin-top:var(--sp-6);font-size:var(--fs-xs);color:var(--text-faint)}.inspection{margin-top:var(--sp-6);border-top:1px solid var(--border-soft);padding-top:var(--sp-3)}summary{cursor:pointer;min-height:var(--control-h);align-content:center;font-size:var(--fs-xs);color:var(--accent)}.saved-review{margin-top:var(--sp-5);font-size:var(--fs-xs)}.saved-review strong{font-weight:500}
  .issue-row{display:block;width:100%;background:transparent;border:0;border-bottom:1px solid var(--border-soft);text-align:left;padding:var(--sp-7) 0;cursor:pointer;color:var(--text);font:inherit}.issue-row:hover{background:var(--bg-hover)}.issue-row>strong{font-size:var(--fs-sm);font-weight:500;display:block;line-height:1.6;overflow-wrap:anywhere}.excerpt{display:block;font-size:var(--fs-xs);line-height:1.6;color:var(--text-dim);margin-top:var(--sp-3);overflow-wrap:anywhere}.tags{display:flex;flex-wrap:wrap;gap:var(--sp-3);margin-top:var(--sp-5)}.tags:empty{display:none}.tags>span{font-size:var(--fs-2xs);color:var(--text-dim);border:1px solid var(--border-soft);border-radius:var(--r-sm);padding:var(--sp-2) var(--sp-3)}.updated,.muted{font-size:var(--fs-xs);color:var(--text-faint);margin-top:var(--sp-9);line-height:1.6}.empty{border:1px dashed var(--border);padding:var(--sp-8);line-height:1.7;color:var(--text-dim);font-size:var(--fs-sm);border-radius:var(--r-md)}.text-link{border:0;background:none;color:var(--accent);font:var(--fs-sm) var(--font);padding:var(--sp-4) 0;cursor:pointer;min-height:var(--control-h)}
  .footer{padding:var(--sp-7) var(--sp-12);border-top:1px solid var(--border-dialog-divider);background:var(--bg-panel);display:flex;flex-wrap:wrap;justify-content:space-between;gap:var(--sp-6);color:var(--text-faint);font-size:var(--fs-xs)}.footer>span{display:flex;align-items:center;gap:var(--sp-3)}
  @media(max-width:820px){.split{display:block;overflow-y:auto;scrollbar-gutter:stable}.actions,.side{overflow:visible;scrollbar-gutter:auto}.side{border-left:0;border-top:1px solid var(--border-dialog-divider);min-height:0;padding:var(--sp-10)}.actions{padding:var(--sp-6)}.action{padding:var(--sp-6)}.scope{padding:0 var(--sp-10) var(--sp-8)}.footer{padding:var(--sp-6) var(--sp-10)}}
  @media(prefers-reduced-motion:reduce){.action{transition:none}}
</style>

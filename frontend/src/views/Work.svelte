<script lang="ts">
  import Select from '../lib/ui/Select.svelte';
  import ReviewReservation from "../lib/ReviewReservation.svelte";
  import QueuedIssue from "../lib/QueuedIssue.svelte";
  import ReadFailure from "../lib/ui/ReadFailure.svelte";
  let readError = $state("");
  import { project, inProject } from "../lib/project.svelte";
  import EmptyState from "../lib/ui/EmptyState.svelte";
  // Work: everything the agents are doing in worktrees, in one place. Tasks
  // started by hand and those the board queued and started, grouped by where
  // they stand, with the selected one in full beside the list. Start now
  // makes a task at once; Queue leaves it to the board, which starts a few
  // at a time while it runs.
  import { Events } from "@wailsio/runtime";
  import { onMount, untrack, tick } from "svelte";
  import {workspaceRows,within,type WorkspaceRow} from "../lib/workspace";
 import {fresh} from "../lib/fresh.svelte";
 import AgentIcon from "../lib/ui/AgentIcon.svelte";
 import Dialog from "../lib/ui/Dialog.svelte";
  import { regionKey, editable } from "../lib/keys/regions";
  import IssueBoard from "../lib/IssueBoard.svelte";
  import TeamDashboard from "../lib/TeamDashboard.svelte";
  import Tabs from "../lib/ui/Tabs.svelte";
  import { nav } from "../lib/nav.svelte";
  import TaskDetail from "../lib/TaskDetail.svelte";
  import TrackRecord from "../lib/TrackRecord.svelte";
  import { AGENTS, agentName } from "../lib/agents";
  import { addToBoard, getBoard, removeFromBoard, setBoardConcurrency, setBoardStarted, type Board } from "../lib/api/board";
  import { recentDirs } from "../lib/api/overview";
  import { errText } from "../lib/api/rpc";
  import { listTasks, startTask, type Task } from "../lib/api/tasks";
  import { conflicts } from "../lib/conflicts.svelte";
  import { ago, tail, base } from "../lib/format";
  import { inbox, type InboxItem } from "../lib/inbox.svelte";
  import { commands } from "../lib/keys/commands.svelte";
  import { note as statusNote } from "../lib/nav.svelte";
  import { defaultAgent } from "../lib/settings.svelte";
  import { single } from "../lib/single";
  import { startTask as makeAndLaunch } from "../lib/taskstart";
  import { terminals } from "../lib/terminals.svelte";

  import Badge from "../lib/ui/Badge.svelte";
  import Button from "../lib/ui/Button.svelte";
  import Dot from "../lib/ui/Dot.svelte";
  import Notice from "../lib/ui/Notice.svelte";
  import Page from "../lib/ui/Page.svelte";

  import Placeholder from "../lib/ui/Placeholder.svelte";
  import Segmented from "../lib/ui/Segmented.svelte";

  let { now, embedded = false }: { now: number; embedded?: boolean } = $props();

  let tasks = $state<Task[]>([]);
  let board = $state<Board | null>(null);
  let loaded = $state(false);
  let error = $state("");
  let note = $state("");
  let dirs = $state<string[]>([]);
  let dir = $state(project.dir);
  let agent = $state(defaultAgent()); // "" is Auto: the board picks
  let prompt = $state("");
  let concurrency = $state(2);
  let savingConcurrency = false;
  let detail = $state<TaskDetail>();
  let showRecord=$state(false),queueControls=$state(false),composing=$state(false),query=$state(''),filter=$state('all'),allAttention=$state(false),inspectorClosed=$state(false);
  const landing=$derived(['tasks','overview','attention'].includes(nav.workTab));
  const active=$derived(nav.workTab!=='tools');
  const showingWork=$derived(landing||nav.workTab==='review');
  let promptInput:HTMLTextAreaElement|undefined=$state();
  let composerScope=project.dir;
  $effect(()=>{const scope=project.dir;if(scope!==composerScope)untrack(()=>{if(!prompt.trim()&&!composing&&scope)dir=scope;composerScope=scope;});});
  export function openComposer(){nav.workTab='tasks';composing=true;void tick().then(()=>promptInput?.focus());}
  $effect(()=>{if(nav.workCompose>0)untrack(()=>{nav.workCompose=0;openComposer();});});
  // A task made whose agent did not start: started again from here, never
  // made a second time.
  let unstarted = $state<{ task: Task; why: string } | null>(null);

  // Both lists at once; an older answer never replaces a newer one.
  let workList:HTMLDivElement|undefined=$state(), workPanel:HTMLElement|undefined=$state();
  function workKeys(e:KeyboardEvent){
    if(e.defaultPrevented||e.isComposing)return;
    if(e.key==='Escape'&&workPanel?.contains(document.activeElement)){e.preventDefault();e.stopPropagation();closeInspector();return;}
    if(editable(e.target))return;
    if((e.key==='l'||e.key==='ArrowRight')&&inspectorClosed&&sel){e.preventDefault();e.stopPropagation();inspectorClosed=false;void tick().then(()=>workPanel?.focus());return;}
    regionKey(e,workList,inspectorClosed?undefined:workPanel);
  }
  function select(key:string){nav.workSelection=key;inspectorClosed=false;}
  function closeInspector(){inspectorClosed=true;void tick().then(()=>{const row=[...(workList?.querySelectorAll<HTMLElement>('[data-key]')??[])].find(el=>el.dataset.key===nav.workSelection);(row??workList)?.focus();});}
  let seq = 0,alive=true;
  async function refresh() {
    const mine = ++seq;
    try {
      const [t, b] = await Promise.all([listTasks(), getBoard()]);
      if (!alive || mine !== seq) return;
      tasks = t ?? []; board = b; readError = "";
      if (!savingConcurrency) concurrency = b.concurrency;
      openRequestedTask();
      openRequestedBoard();
    } catch (e) { if (alive && mine === seq) readError = errText(e); }
    if(alive&&mine===seq)loaded = true;
  }
  onMount(() => {
    // Repository autocomplete is optional; the directory field accepts an explicit path.
    recentDirs().then((d) => { dirs = d; if (!dir && d.length) dir = d[0]; }, () => {});
    refresh();
    const off = Events.On("board:changed", ()=>{if(active)void refresh();});
    const visible = () => { if (!document.hidden && active && nav.workTab !== "teams") void refresh(); };
    const t = setInterval(visible, 5000);
    document.addEventListener("visibilitychange", visible);
    return () => { alive=false;seq++;off?.(); clearInterval(t); document.removeEventListener("visibilitychange", visible); };
  });
  // A change in what an agent does shows on its task at once.
  $effect(() => { void inbox.all;void fresh.rev;if(active)untrack(refresh); });
  // Only a user choice starts a write. Keep the latest selection through
  // polls, and serialize rapid changes so an older write cannot win.
  async function chooseConcurrency(value: number) {
    if (!board || value === concurrency) return;
    concurrency = value;
    if (savingConcurrency) return;
    savingConcurrency = true;
    try {
      for (;;) {
        const requested = concurrency;
        try {
          await setBoardConcurrency(requested);
        } catch (e) {
          if (requested === concurrency) {
            error = errText(e);
            concurrency = board.concurrency;
            break;
          }
        }
        if (requested === concurrency) break;
      }
    } finally {
      savingConcurrency = false;
      if (alive) void refresh();
    }
  }

  type Entry=WorkspaceRow;
  const entries=$derived(workspaceRows(tasks,board?.items??[],project.dir));
  const sel=$derived(entries.find(e=>e.key===nav.workSelection)??null);
  const currentEntries=$derived(entries.filter(e=>e.task?(e.task.state==='open'||e.task.state==='archived'&&e.task.live!=='stopped'):e.item?.state!=='done'));
  const integrated=$derived(entries.filter(e=>e.task?.state==='merged'));
  const matches=(e:Entry)=>!query.trim()||[e.task?.title,e.task?.prompt,e.task?.branch,e.task?.repo,e.item?.prompt,e.item?.title,e.item?.repo,e.state,agentName(e.task?.agent??e.item?.agent??'')].join(' ').toLowerCase().includes(query.trim().toLowerCase());
  const visibleEntries=$derived(entries.filter(e=>matches(e)&&(filter==='archived'&&nav.workTab!=='review'?e.task?.state==='archived':e.task?.state!=='archived'||e.task.live!=='stopped')&&(nav.workTab==='review'?(e.task?.state==='open'&&(e.inspect||e.item?.state==='review'||['idle','ready','stopped'].includes(e.task.live))):(filter==='all'||filter==='archived'?true:filter==='needs'?e.attention:filter==='queued'?e.queued:filter==='inspect'?e.inspect:e.task?.state==='merged'))));
  const belongs=(i:InboxItem)=>inProject(i.project)||tasks.some(t=>t.worktree&&t.agent===i.agent&&within(i.project,t.worktree)&&inProject(t.repo));
  const waiting=$derived(inbox.all.filter(i=>i.state==='permission'&&belongs(i)));
  const other=$derived(project.dir?inbox.waiting.filter(i=>!belongs(i)):[]);
  const unmatchedNeeds=$derived(currentEntries.filter(e=>e.attention&&(!e.task||!waiting.some(i=>i.agent===e.task!.agent&&within(i.project,e.task!.worktree)))));
  const held=$derived(currentEntries.filter(e=>e.queued&&e.item?.held));
  async function showRequest(i:InboxItem){try{error='';await inbox.show(i);}catch(e){error=errText(e);}}
  const label=(e:Entry)=>e.task?.title??e.item?.title??e.item?.prompt??'Work record';
  const evidence=(e:Entry)=>e.task?.state==='archived'?'Files and branch retained':e.task?.state==='merged'?'Integrated locally':e.task?.state==='discarded'?'Discarded':!e.task?(e.item?.held?'No agent started':e.item?.note||'Queue record'):e.task.checkReady?'Required command passed':e.task.checkReason||'Checks unknown';
  $effect(()=>{const selected=nav.workSelection;if(selected)untrack(()=>inspectorClosed=false);});

  function openRequestedTask(){
    const id=nav.workTask;if(!id)return;
    const task=tasks.find(t=>t.id===id);
    if(task){if(!inProject(task.repo)&&!inProject(task.worktree))project.dir=task.repo;select(`t:${id}`);if(task.state==='archived'){filter='archived';query='';nav.workTab='tasks';}}
    else note="That task is no longer available. Refresh the work list.";
    nav.workTask='';
  }
  $effect(()=>{
    const id=nav.workTask;if(!id||!active)return;
    // A just-started queue item may precede the next task-list response.
    // Resolve missing IDs only after a fresh successful read, keeping the
    // request pending through read errors instead of losing the deep link.
    untrack(()=>{if(tasks.some(t=>t.id===id))openRequestedTask();else void refresh();});
  });
  function openRequestedBoard() {
    const id = nav.workBoard;
    if (!id) return;
      const item = board?.items?.find(i => i.id === id);
      if (item) {
        if (!inProject(item.repo)) project.dir = item.repo;
        select(item.taskId && tasks.some(t => t.id === item.taskId) ? `t:${item.taskId}` : `b:${id}`);
        setTimeout(() => workPanel?.focus(), 0);
      } else note = "That work record is no longer available. Refresh the work list.";
      nav.workBoard = "";
  }
  // Resolve a requested record from a fresh successful read. A failed read
  // leaves the request pending for the normal refresh/retry.
  $effect(() => {
    if (nav.workBoard && active) untrack(refresh);
  });


  // Start now: a task at once, its agent in a workspace window of its own.
  const launch = (t: Task) => terminals.place({ kind: t.agent, dir: t.worktree, prompt: t.prompt }, "window");
  const started = (t: Task) => `Started ${t.branch} in ${tail(t.worktree)}; ${agentName(t.agent)} is in a new workspace window`;
  let busy = $state(false);
  const startNow = single(async () => {
    if (!prompt.trim() || !dir || !agent) return;
    error = ""; note = ""; unstarted = null;
    const sent = prompt;
    try {
      const { task: t, launchError } = await makeAndLaunch(() => startTask(dir, agent, sent), launch);
      // The task holds the prompt now, either way: left in the box, a second
      // Start would make a second branch.
      if (prompt === sent) prompt = "";
      if (launchError) unstarted = { task: t, why: errText(launchError) };
      else note = started(t);
      nav.workSelection = `t:${t.id}`;
      await refresh();
    } catch (e) { error = errText(e); }
  }, (v) => (busy = v));
  // Queue: the board starts it, a few at a time, while it runs.
  const queue = single(async () => {
    if (!prompt.trim() || !dir) return;
    error = ""; note = "";
    const sent = prompt;
    try {
      const it = await addToBoard(sent, dir, agent);
      if (prompt === sent) prompt = "";
      note = board?.started ? "Queued: the board starts it when a slot is free" : "Queued: press Start on the board to run the queue";
      nav.workSelection = `b:${it.id}`;
      await refresh();
    } catch (e) { error = errText(e); }
  }, (v) => (busy = v));
  const retryLaunch = single(async () => {
    const u = unstarted;
    if (!u) return;
    try { await launch(u.task); unstarted = null; note = started(u.task); await refresh(); }
    catch (e) { unstarted = { task: u.task, why: errText(e) }; }
  }, (v) => (busy = v));

  // Start, queue and retry are one composer operation. Separate single()
  // wrappers alone cannot stop Ctrl+Enter racing a pending Queue request.
  function submit(action: "start" | "queue" | "retry") {
    if (busy) return;
    return (action === "start" ? startNow : action === "queue" ? queue : retryLaunch)();
  }

  async function toggleBoard() {
    if (!board || readError) return;
    try { await setBoardStarted(!board.started); await refresh(); } catch (e) { error = errText(e); }
  }
  async function remove(id: string) {
    try { await removeFromBoard(id); if (nav.workSelection === `b:${id}`) nav.workSelection = ""; await refresh(); } catch (e) { error = errText(e); }
  }

  // The row with the keyboard, else the one shown.
  function current(): Entry | null {
    const el = document.activeElement as HTMLElement | null;
    const k = el?.closest<HTMLElement>("[data-key]")?.dataset.key;
    return (k && entries.find((e) => e.key === k)) || sel;
  }
  async function copyBranch() {
    const t = current()?.task;
    if (!t) return;
    try { await navigator.clipboard.writeText(t.branch); statusNote(`Copied ${t.branch}`); } catch { statusNote(t.branch, 6000); }
  }
  function toPane() {
    const e = current();
    if (!e?.task) return;
    if (nav.workSelection !== e.key) { nav.workSelection = e.key; setTimeout(() => detail?.show(), 0); } else void detail?.show();
  }
  $effect(() => { const taskTab = landing; if (!showingWork) return; return untrack(() => commands.add(
    ...(taskTab ? [{ id: "board.toggle", title: "Start or pause the board", group: "Work", run: () => { void toggleBoard(); } }] : []),
    { id: "work.copy", title: "Copy the task's branch", group: "Work", run: () => copyBranch() },
    { id: "work.pane", title: "Go to the task's agent", group: "Work", run: () => toPane() },
  )); });

  const status=(e:Entry)=>e.queued&&e.item?.held?'Held in queue':e.state;
</script>

<Page {embedded} title="Work" sub="Plan tasks and inspect results in isolated worktrees.">
 {#snippet actions()}{#if !embedded}<Tabs label="Work sections" bind:value={nav.workTab} items={[{id:'tasks',label:'Work'},{id:'issues',label:'Issues'},{id:'review',label:'Review'},{id:'teams',label:'Teams'}]}/><Button onclick={openComposer}>New task</Button>{/if}{/snippet}
 {#if readError}<ReadFailure what="work records" error={readError} retry={refresh} retained={!!board}/>{/if}
 {#if error}<Notice>{error}</Notice>{/if}
 {#if note&&!composing}<Notice kind="info">{note}</Notice>{/if}
 {#if nav.workTab==='issues'}<IssueBoard {tasks} {now} onchanged={refresh} ontask={t=>{select(`t:${t.id}`);filter=t.state==='archived'?'archived':'all';query='';if(project.dir&&!inProject(t.repo)&&!inProject(t.worktree))project.dir=t.repo;nav.workTab='tasks';void refresh();}}/>{/if}
 {#if nav.workTab==='teams'}<TeamDashboard {now}/>{/if}
 {#if nav.workTab==='review'}<header class="review-intro"><span class="eyebrow">Review desk</span><h3>Evidence before integration</h3><p class="hint">Inspect task changes, required checks and independent findings. Team reports are collected below.</p><div class="review-steps" aria-label="Review workflow"><span><b>01</b> Inspect the diff</span><span><b>02</b> Read checks &amp; findings</span><span><b>03</b> Decide what moves forward</span></div></header>{/if}
 <div class="work-content" hidden={!showingWork}>
  {#if landing}
   <div class="scopebar">
    {#if loaded&&board}<div class="summary" aria-label="Work summary"><div><strong>{currentEntries.filter(e=>e.working).length}</strong><span>Working</span></div><div><strong>{inbox.error||!inbox.loaded?'?':waiting.length+unmatchedNeeds.length}</strong><span>Needs attention</span></div><div><strong>{currentEntries.filter(e=>e.inspect).length}</strong><span>To inspect</span></div><div><strong>{held.length}</strong><span>Held in queue</span></div></div>{/if}
    <div class="queue-status"><span>{board?(board.started?'Queue running':'Queue paused'):'Queue unavailable'}{board?` · ${board.concurrency} concurrent slots`:''}</span><button class="textbutton" onclick={()=>queueControls=!queueControls} aria-expanded={queueControls}>Queue controls</button></div>
   </div>
   {#if queueControls}<section class="queue-controls" aria-label="Queue controls"><span class="hint">Queue controls apply to all projects. Starting the queue runs released work; held issues still need an explicit start or release.</span><Segmented label="At a time" bind:value={() => concurrency, chooseConcurrency} options={[1,2,3,4].map(n=>({value:n,label:`${n} at a time`}))}/><Button onclick={toggleBoard} disabled={!board||!!readError}>{board?.started?'Pause queue':'Run queue'} <kbd>s</kbd></Button></section>{/if}
   {#if board?.stopped}<Notice kind="warn">The queue stopped: {board.stopped}. Inspect the problem before starting it again.</Notice>{/if}
   {#if inbox.error}<ReadFailure what="live requests" error={inbox.error} retry={()=>inbox.refresh()} retained={waiting.length>0}/>{/if}
   {#if waiting.length || other.length}
    <section class="attention" aria-label="Work attention">
     {#if waiting.length}
      <div><h3>Needs your attention</h3><p class="hint">Opening a request does not approve it.</p></div>
      <div class="requests">
       {#each waiting.slice(0,allAttention?undefined:3) as i(i.agent+i.session)}
        <button class="attention-row" onclick={()=>showRequest(i)}><AgentIcon agent={i.agent}/><span><strong>{agentName(i.agent)} · {i.title||base(i.project)}</strong><small>{i.exact?'Needs input':'May need input'} · {i.why} · {ago(i.since,now)}</small></span><span>Open →</span></button>
       {/each}
       {#if waiting.length>3}<Button size="sm" onclick={()=>allAttention=!allAttention}>{allAttention?'Show fewer requests':'Show all attention'}</Button>{/if}
      </div>
     {/if}
     {#if other.length}
      <div class="other-attention">
       <p>{other.length} {other.length===1?'request in another project':'requests in other projects'}</p>
       <Button size="sm" onclick={()=>project.dir=''}>Show all projects</Button>
      </div>
     {/if}
    </section>
   {/if}
  {/if}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="split" class:open={!!sel&&!inspectorClosed} onkeydown={workKeys}>
   <div class="col">
    <section class="work-list-panel" aria-label="Project work">
     <header><div><h3>{nav.workTab==='review'?'Work to inspect':'Project work'}</h3><p>{nav.workTab==='review'?'Finished or stopped tasks that still need a decision.':'Planned, active and reviewable work together.'}</p></div><input type="search" data-filter aria-label="Find work" placeholder="Find a task or issue…" bind:value={query}/></header>
     {#if nav.workTab!=='review'}<div class="filters" aria-label="Filter work">{#each [{id:'all',label:'All work'},{id:'needs',label:'Needs attention'},{id:'queued',label:'Queued'},{id:'inspect',label:'To inspect'},{id:'integrated',label:'Integrated'},{id:'archived',label:'Archived'}] as f}<button aria-pressed={filter===f.id} onclick={()=>filter=f.id} >{f.label}</button>{/each}</div>{/if}
     {#if !loaded}<Placeholder>Reading the work…</Placeholder>{:else if readError&&!board}<!-- Failed reads are not empty work. -->{:else}
      <div class="list" data-list aria-label="Work" tabindex="-1" bind:this={workList}>
       {#each visibleEntries as e(e.key)}
        <button class="wrow" class:sel={nav.workSelection===e.key&&!inspectorClosed} data-item data-key={e.key} aria-label={label(e)} aria-current={nav.workSelection===e.key} onfocus={()=>{if(nav.workSelection!==e.key)select(e.key);}} onclick={()=>select(e.key)} title={e.task?.prompt??e.item?.prompt}>
         {#if e.task?.agent||e.item?.agent}<AgentIcon agent={e.task?.agent??e.item?.agent??''}/>{:else}<span class="auto" aria-hidden="true">○</span>{/if}
         <span class="row-copy"><strong>{label(e)}</strong><small>{base(e.task?.repo??e.item?.repo??'')} · {e.task?.branch??(e.item?.issueUrl?'Reviewed issue':'Queue entry')}{#if e.task&&conflicts.ofTask(e.task.id).length}<span class="conflict"> · Worktree conflict</span>{/if}</small></span>
         <span class="row-state" class:attention-state={e.attention}><span>{status(e)}</span><small>{evidence(e)}</small></span><span aria-hidden="true">›</span>
        </button>
       {:else}{#if nav.workTab==='review'&&!query.trim()}<EmptyState title="No task changes waiting" description="Tasks appear here when an agent finishes a turn, stops, or a review is underway." action="Browse work" onaction={()=>nav.workTab='tasks'}/>{:else if entries.length}<EmptyState title="No matching work" description="Change the search or filter to show more records." action="Clear filters" onaction={()=>{query='';filter='all';}}/>{:else}<EmptyState title="Your next task starts here" description="Describe a task or choose an issue. Each task gets its own branch and worktree." action="New task" onaction={openComposer}/>{/if}{/each}
      </div>
     {/if}
     <footer><span>Queue starts only released work.</span><span><kbd>j</kbd> <kbd>k</kbd> select · <kbd>l</kbd> inspect</span></footer>
    </section>
    {#if landing}<section class="integration"><div><h3>Integration is a separate decision</h3><p>Inspect current changes and required checks before integrating. Local integration does not publish a PR or release.</p></div><Button size="sm" onclick={()=>{filter='integrated';query='';}}>{integrated.length} integration {integrated.length===1?'record':'records'}</Button></section>{/if}
   </div>
   {#if sel}<aside class="side" aria-label="The selected work" tabindex="-1" bind:this={workPanel} hidden={inspectorClosed}><header class="inspector-caption"><span>Selected work</span><button class="x" onclick={closeInspector} aria-label="Close inspector" title="Close inspector (Escape)">×</button></header>
        {#if sel.task}
          {#if sel.item?.checkReason}<Notice kind="warn">{sel.item.checkReason}</Notice>{/if}
          {#if sel.item?.note}<Notice kind="info">Board: {sel.item.note}</Notice>{/if}
          {#if sel.item?.reviewStarting}<ReviewReservation id={sel.item.id} taskId={sel.task.id} onchanged={refresh}/>{/if}
          <TaskDetail active={showingWork&&!inspectorClosed} bind:this={detail} task={sel.task} {now} onarchive={archived=>{nav.workTab='tasks';filter=archived?'archived':'all';query='';}} onchanged={refresh} onnote={(t) => (note = t)} />
        {:else if sel.item}
          {@const i = sel.item}
          <div class="qh"><Dot agent={i.agent} /> <b>{i.agent ? agentName(i.agent) : "Auto"}{i.pinned ? " (pinned)" : ""}</b> <Badge>{status(sel)}</Badge></div>
          <pre class="full">{i.prompt}</pre>
          <div class="meta">in <span class="mono" title={i.repo}>{tail(i.repo, 60)}</span> · queued {ago(i.created, now)}</div>
          {#if i.issueUrl}<QueuedIssue item={i} items={board?.items??[]} onchanged={()=>{const switching=!!nav.workTask;void refresh().then(()=>{if(switching)workPanel?.focus();});}}/>{/if}
          {#if i.note}<Notice kind={i.state === "failed" ? "error" : "info"}>{i.note}</Notice>{/if}
          {#if i.state === "queued" || i.state === "failed" || i.state === "done"}
            <div><Button size="sm" onclick={() => remove(i.id)}>Remove from the board</Button></div>
          {/if}
          {#if i.state === "queued" && !board?.started}<p class="hint">The board is paused: Start runs released queue entries, {concurrency} workers or reviews at a time. Held issues need an explicit start or release.</p>{/if}
        {/if}
   </aside>{/if}
  </div>
  {#if nav.workTab==='review'}<div class="review-reports"><TeamDashboard {now} reviewOnly/></div>{/if}
  {#if landing&&!project.dir}<details class="track-record" bind:open={showRecord}><summary>Agent track record</summary>{#if showRecord&&active}<TrackRecord/>{/if}</details>{/if}
 </div>
</Page>
{#if composing}<Dialog title="New task" busy={busy} onclose={()=>composing=false}>
  <form onsubmit={(e) => { e.preventDefault(); void submit(agent ? "start" : "queue"); }}>

      <div class="stack">
        <div class="row">
          <Select bind:value={agent} aria-label="Agent" options={[{value: "", label: "Auto: most room when it runs (queue only)"}, ...(AGENTS).map(a => ({value: a.id, label: String(a.name)}))]} />
          <input class="dir" bind:value={dir} list="work-dirs" placeholder="repository" aria-label="Repository" spellcheck="false" />
          <datalist id="work-dirs">{#each dirs as d}<option value={d}></option>{/each}</datalist>
        </div>
        <textarea bind:this={promptInput} data-autofocus data-primary-input data-filter bind:value={prompt} rows="3" placeholder="What should it do?" aria-label="Prompt"
          onkeydown={(e) => { if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) { e.preventDefault(); void submit(agent ? "start" : "queue"); } }}></textarea>
        <div class="row">
          <span class="hint">Starts from the repository's current branch, at its last commit: changes not committed there are not in the task.
            The agent runs interactively and asks before it acts, as usual.</span>
          <Button onclick={()=>submit("queue")} disabled={busy || !prompt.trim() || !dir}>Queue</Button>
          <Button variant="primary" type="submit" disabled={busy || !prompt.trim() || !dir || !agent} title={agent ? "" : "Auto picks an agent when the board starts it: Queue it, or pick an agent"}>Start now <kbd>Ctrl ↵</kbd></Button>
        </div>
        {#if error}<Notice>{error}</Notice>{/if}
        {#if unstarted}
          <Notice kind="warn">
            <span>Task <span class="mono">{unstarted.task.branch}</span> was made in <span class="mono">{tail(unstarted.task.worktree)}</span>, but {agentName(unstarted.task.agent)} did not start: {unstarted.why}</span>
            <Button size="sm" onclick={()=>submit("retry")} disabled={busy}>Retry start</Button>
          </Notice>
        {/if}
        {#if note}<Notice kind="ok">{note}</Notice>{/if}
      </div>

  </form>
</Dialog>{/if}
<style>
 .review-intro{display:grid;gap:var(--sp-3)}.review-intro h3{font-size:var(--fs-xl);font-weight:500}.eyebrow{font:var(--fs-2xs) var(--mono);letter-spacing:.1em;text-transform:uppercase;color:var(--accent)}.review-steps{display:flex;flex-wrap:wrap;gap:var(--sp-8);padding:var(--sp-6) 0;border-bottom:1px solid var(--border-soft);font-size:var(--fs-xs);color:var(--text-dim)}.review-steps span{display:flex;gap:var(--sp-3)}.review-steps b{font:var(--fs-xs) var(--mono);color:var(--accent)}.review-reports{padding-top:var(--sp-10);margin-top:var(--sp-10);border-top:1px solid var(--border-soft)}

 .work-content{display:grid;grid-template-columns:minmax(0,1fr);gap:var(--sp-7);min-width:0}.work-content[hidden],.side[hidden]{display:none}
 .scopebar,.queue-status{display:flex;align-items:center;gap:var(--sp-6);flex-wrap:wrap}.scopebar{justify-content:space-between}.queue-status{font-size:var(--fs-xs);color:var(--text-dim)}
 .textbutton{border:0;background:none;color:var(--accent);font:inherit;cursor:pointer;padding:var(--sp-2)}.textbutton:focus-visible,.x:focus-visible{outline:2px solid var(--accent);outline-offset:2px}
 .queue-controls{display:flex;flex-wrap:wrap;align-items:center;gap:var(--sp-6);padding:var(--sp-6);border:1px solid var(--border-soft);border-radius:var(--r-lg)}.queue-controls>.hint{flex-basis:100%}
 .summary{display:flex;flex-wrap:wrap;gap:var(--sp-10)}.summary>div{display:flex;align-items:center;gap:var(--sp-4);padding-right:var(--sp-10);border-right:1px solid var(--border-soft)}.summary>div:last-child{border-right:0}.summary strong{font-size:var(--fs-num);font-weight:550}.summary span{font-size:var(--fs-sm);color:var(--text-dim)}
 h3{margin:0;font-size:var(--fs-md);font-weight:500}p{margin:var(--sp-3) 0 0;font-size:var(--fs-xs);line-height:1.65;color:var(--text-dim);overflow-wrap:anywhere}.hint{font-size:var(--fs-xs);color:var(--text-dim);line-height:1.65}
 .attention{display:flex;flex-wrap:wrap;align-items:center;gap:var(--sp-6) var(--sp-12);min-width:0;padding:var(--sp-5) var(--sp-8);border:1px solid var(--border);border-left:3px solid var(--warn);border-radius:var(--r-lg);background:var(--surface-attention)}
 .attention h3{color:var(--warn)}
 .attention p{margin:0}
 .other-attention{display:flex;align-items:center;flex-wrap:wrap;gap:var(--sp-5)}
 .requests{flex:1 1 auto;min-width:0;max-width:100%}
 .attention-row{display:flex;align-items:center;gap:var(--sp-5);max-width:100%;padding:var(--sp-2);text-align:left;color:var(--text);font:inherit;background:none;border:0;border-radius:var(--r-sm);cursor:pointer}
 .attention-row:hover{background:var(--bg-hover)}
 .attention-row>span:nth-child(2){min-width:0;overflow-wrap:anywhere}
 .attention-row strong{font-weight:550;font-size:var(--fs-sm)}
 .attention-row small{display:block;font-size:var(--fs-xs);color:var(--text-dim);margin-top:var(--sp-2)}
 .attention-row>span:last-child{font-size:var(--fs-xs);color:var(--accent)}
 .attention-row:focus-visible{outline:2px solid var(--accent)}
 .split{display:grid;grid-template-columns:minmax(0,1fr);gap:var(--sp-10);align-items:start}.split.open{grid-template-columns:minmax(0,1fr) minmax(calc(360px * var(--ui-scale)),40%)}.col{min-width:0}.work-list-panel{border:1px solid var(--border);border-radius:var(--r-lg);background:var(--bg-panel);overflow:hidden}.work-list-panel>header{display:flex;justify-content:space-between;align-items:center;gap:var(--sp-6);padding:var(--sp-9) var(--sp-10);border-bottom:1px solid var(--border-soft)}header input{width:35%;min-width:0;font-size:var(--fs-xs)}
 .filters{display:flex;flex-wrap:wrap;gap:var(--sp-3);padding:var(--sp-5) var(--sp-10);border-bottom:1px solid var(--border-soft)}.filters button{font:inherit;font-size:var(--fs-xs);border:1px solid transparent;border-radius:var(--r-sm);background:transparent;color:var(--text-dim);padding:var(--sp-3) var(--sp-4);cursor:pointer}.filters button[aria-pressed=true]{background:var(--bg-active);border-color:var(--border);color:var(--accent)}.filters button:focus-visible{outline:2px solid var(--accent)}
 .list{min-width:0}.wrow{font:inherit;display:grid;grid-template-columns:calc(24px * var(--ui-scale)) minmax(0,1fr) minmax(0,30%) auto;gap:var(--sp-6);align-items:center;width:100%;padding:var(--sp-10);text-align:left;border:0;border-bottom:1px solid var(--border-soft);background:transparent;color:var(--text);cursor:pointer}.wrow:hover{background:var(--bg-hover)}.wrow.sel{background:var(--surface-menu-selected);box-shadow:var(--shadow-menu-selected)}.wrow:focus-visible{outline:2px solid var(--accent);outline-offset:-2px}.row-copy{min-width:0}.row-copy strong{font-weight:450;font-size:var(--fs-sm);overflow-wrap:anywhere}.row-copy small{display:block;margin-top:var(--sp-4);font-size:var(--fs-xs);color:var(--text-dim);overflow-wrap:anywhere}.row-state{font-size:var(--fs-xs);color:var(--text-dim);text-align:right;overflow-wrap:anywhere}.row-state small{display:block;font-size:var(--fs-2xs);margin-top:var(--sp-3);color:var(--text-faint)}.attention-state,.conflict{color:var(--warn)}.auto{color:var(--text-faint)}
 footer{padding:var(--sp-6) var(--sp-10);display:flex;justify-content:space-between;gap:var(--sp-5);flex-wrap:wrap;color:var(--text-faint);font-size:var(--fs-2xs)}.integration{display:flex;justify-content:space-between;align-items:center;gap:var(--sp-8);border:1px solid var(--border-soft);border-radius:var(--r-lg);padding:var(--sp-10);margin-top:var(--sp-8)}.integration>div{flex:1;min-width:0}
 .side{position:sticky;top:0;min-width:0;background:var(--bg-panel);border:1px solid var(--border);border-radius:var(--r-lg);padding:var(--sp-8);display:flex;flex-direction:column;gap:var(--sp-5);max-height:calc(100dvh - var(--sp-12) * 2);overflow:auto}.inspector-caption{display:flex;justify-content:space-between;align-items:center;color:var(--text-faint);font-size:var(--fs-2xs);text-transform:uppercase;letter-spacing:.08em}.x{background:none;border:0;font:inherit;font-size:var(--fs-lg);color:var(--text-dim);cursor:pointer;padding:var(--sp-2)}
 .qh{display:flex;gap:var(--sp-3);flex-wrap:wrap;align-items:center}.full{margin:0;white-space:pre-wrap;overflow-wrap:anywhere;font:var(--fs-sm) var(--font);background:var(--bg);border:1px solid var(--border-soft);border-radius:var(--r-md);padding:var(--sp-4)}.meta{color:var(--text-dim);font-size:var(--fs-xs);overflow-wrap:anywhere}.stack{display:grid;gap:var(--sp-6)}.row{display:flex;gap:var(--sp-4);align-items:center;flex-wrap:wrap}.dir{flex:1;min-width:min(100%,calc(240px * var(--ui-scale)))}.stack textarea{width:100%;min-width:0}.stack .row .hint{flex-basis:100%}.track-record summary{font-size:var(--fs-xs);color:var(--text-dim);cursor:pointer}
 @container workspace (max-width:1050px){.split.open{grid-template-columns:minmax(0,1fr)}.side{position:static;max-height:none}.summary{gap:var(--sp-8)}.summary>div{border-right:0;padding-right:0}}
 @container workspace (max-width:600px){.summary{display:grid;grid-template-columns:1fr 1fr}.work-list-panel>header{flex-direction:column;align-items:stretch;padding:var(--sp-6)}header input{width:100%}.filters{padding:var(--sp-6)}.wrow{grid-template-columns:calc(22px * var(--ui-scale)) minmax(0,1fr) auto;padding:var(--sp-6);gap:var(--sp-4)}.row-state{grid-column:2;grid-row:2;text-align:left}.wrow>span:last-child{grid-column:3;grid-row:1}.integration{flex-direction:column;align-items:flex-start;padding:var(--sp-6)}.side{padding:var(--sp-6)}.attention-row{flex-wrap:wrap}.scopebar,.queue-status{align-items:flex-start}.summary strong{font-size:var(--fs-num)}}
</style>

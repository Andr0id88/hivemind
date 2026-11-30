<script lang="ts">
  import type { Task } from './api/tasks';
  import type { BoardItem } from './api/board';
  import { inbox,type InboxItem } from './inbox.svelte';
  import { inProject } from './project.svelte';
  import { nav } from './nav.svelte';
  import { canInspect,taskStatus } from './issue-workflow';
  import { agentName } from './agents';
  import { base,ago } from './format';
  import { errText } from './api/rpc';
  import Notice from './ui/Notice.svelte';
  import EmptyState from './ui/EmptyState.svelte';
  import Placeholder from './ui/Placeholder.svelte';
  let {tasks,items,now,loaded,sourceError=''}:{tasks:Task[];items:BoardItem[];now:number;loaded:boolean;sourceError?:string}=$props();
  let error=$state('');
  const waiting=$derived(inbox.all.filter(i=>inProject(i.project)&&i.state==='permission'));
  const inspect=$derived(tasks.filter(t=>(inProject(t.repo)||inProject(t.worktree))&&t.state==='open'&&canInspect(t)));
  const failed=$derived(items.filter(i=>inProject(i.repo)&&i.state==='failed'));
  const unmatched=$derived(tasks.filter(t=>(inProject(t.repo)||inProject(t.worktree))&&t.state==='open'&&t.live==='permission'&&!waiting.some(i=>i.project===t.worktree&&i.agent===t.agent)));
  async function open(i:InboxItem){try{await inbox.show(i);}catch(e){error=errText(e);}}
  function task(t:Task){nav.workTask=t.id;nav.workTab=canInspect(t)?'review':'tasks';}
</script>
<section aria-label="Needs me">
  <header><h2>Needs me</h2><p>Waiting agents first, then failed runs and changes to inspect. Opening an item does not approve an agent's request.</p></header>
  {#if error}<Notice>{error}</Notice>{/if}{#if inbox.error}<Notice>{inbox.error} Session information may be out of date.</Notice>{/if}
  {#if sourceError}<Notice>{sourceError} Task information may be out of date.</Notice>{/if}
  {#if !loaded||!inbox.loaded}<Placeholder>Reading work that needs attention…</Placeholder>{/if}
  <div data-list aria-label="Attention queue">
    {#if waiting.length||unmatched.length}<h3>Waiting for input</h3>{/if}
    {#each waiting as i(i.agent+':'+i.session)}<button data-item class="entry attention" onclick={()=>open(i)}><span class="meta">{agentName(i.agent)} · {base(i.project)} <span>{i.exact?'Needs input':'May need input'}</span></span><strong>{i.title||'Agent session'}</strong><span>{i.why}</span><span class="meta">Observed {ago(i.since,now)} <span>{i.pane?'Open terminal':'View session'} →</span></span></button>{/each}
    {#each unmatched as t(t.id)}<button data-item class="entry attention" onclick={()=>task(t)}><span class="meta">{agentName(t.agent)} · {base(t.repo)}</span><strong>{t.title}</strong><span>{t.why||'Task reports that input is needed'}</span><span class="meta">Inspect task →</span></button>{/each}
    {#if failed.length}<h3>Failed runs</h3>{/if}
    {#each failed as i(i.id)}<button data-item class="entry" onclick={()=>{nav.workTask=i.taskId??'';nav.workTab='tasks';}}><strong>{i.prompt}</strong><span>{i.note||'Run failed. Inspect its output before retrying.'}</span><span class="meta">{base(i.repo)} · {ago(i.updated,now)} <span>Open work →</span></span></button>{/each}
    {#if inspect.length}<h3>To inspect</h3><p>Idle and stopped agents may have changes; neither state means tests passed.</p>{/if}
    {#each inspect as t(t.id)}<button data-item class="entry" onclick={()=>task(t)}><span class="meta">{agentName(t.agent)} · {base(t.repo)} <span>{taskStatus(t)}</span></span><strong>{t.title}</strong><span>{t.activity||t.why}</span><span class="meta">Inspect changes →</span></button>{/each}
  </div>
  {#if loaded&&inbox.loaded&&!inbox.error&&!sourceError&&!waiting.length&&!unmatched.length&&!failed.length&&!inspect.length}<EmptyState title="Nothing needs your attention" description="Waiting agents, failed runs and idle or stopped tasks appear here." action="Browse issues" onaction={()=>nav.workTab='issues'} />{/if}
</section>
<style>
 section{display:grid;gap:var(--sp-8)}h2{margin:0;font-size:var(--fs-xl);font-weight:500}h3{margin:var(--sp-8) 0 var(--sp-5);font-size:var(--fs-sm);font-weight:500}p{color:var(--text-faint);font-size:var(--fs-sm);line-height:1.7;margin:var(--sp-4) 0}.entry{display:grid;gap:var(--sp-4);text-align:left;width:100%;padding:var(--sp-8);margin-bottom:var(--sp-5);border:1px solid var(--border-soft);border-radius:var(--r-lg);background:var(--surface-panel);color:var(--text-dim);font:var(--fs-sm) var(--font);cursor:pointer}.entry.attention{border-color:var(--sidebar-attention-border)}.entry strong{color:var(--text);font-weight:500;overflow-wrap:anywhere}.entry>span{overflow-wrap:anywhere}.entry:focus-visible{outline:2px solid var(--accent);outline-offset:2px}.entry:hover{background:var(--bg-hover)}.meta{display:flex;justify-content:space-between;gap:var(--sp-5);flex-wrap:wrap;font-size:var(--fs-xs);color:var(--text-faint)}.attention .meta>span{color:var(--warn)}
</style>

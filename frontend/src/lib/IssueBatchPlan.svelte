<script lang="ts">
 import {onDestroy,tick} from 'svelte';
 import type {Issue,IssueProject,IssuePlanReview,IssueBatchResult} from './api/issues';
 import {queueIssuePlans,cancelIssuePlanReview} from './api/issues';
 import IssueLaunchPlan from './IssueLaunchPlan.svelte';
 import Button from './ui/Button.svelte';import Notice from './ui/Notice.svelte';import Dialog from './ui/Dialog.svelte';
 import {errText} from './api/rpc';
 let {rows,onclose,onchanged}:{rows:{project:IssueProject;issue:Issue}[];onclose:()=>void;onchanged:()=>void}=$props();
 let index=$state(0),reviews=$state<IssuePlanReview[]>([]),results=$state<IssueBatchResult[]|null>(null),busy=$state(false),error=$state('');
 let heading:HTMLHeadingElement|undefined=$state();
 onDestroy(()=>{for(const r of reviews)void cancelIssuePlanReview(r.token).catch(()=>{});});
 async function reviewed(r:IssuePlanReview){reviews=[...reviews,r];index++;await tick();heading?.focus();}
 async function queue(){if(busy||reviews.length!==rows.length)return;busy=true;error='';try{results=await queueIssuePlans(reviews.map(r=>r.token));onchanged();await tick();heading?.focus();}catch(e){error=errText(e);}finally{busy=false;}}
</script>
<Dialog title="Review selected issue batch" {busy} onclose={onclose}>
 <div class="batch">
 <h3 tabindex="-1" bind:this={heading}>{results?'Batch results':index<rows.length?`Review ${index+1} of ${rows.length}`:`${reviews.length} launches reviewed`}</h3>
 <p>Each issue keeps its own reviewed prompt, provider, model and permissions. Confirmation queues held work; release it through Queue with your existing concurrency limit.</p>
 {#if error}<Notice>{error}</Notice>{/if}
 {#if results}
  <p role="status">{results.filter(r=>r.item).length} queued; {results.filter(r=>r.error).length} require another review.</p>
  {#each results as result,i}<article><strong>{rows[i].project.name} #{rows[i].issue.number}</strong>{#if result.item}<p>Saved as {result.item.id}, held in Queue. No agent started.</p>{:else}<Notice>{result.error}</Notice><p>Reopen this issue and review a new launch. Successful entries remain saved.</p>{/if}</article>{/each}
  <Button onclick={onclose}>Done</Button>
 {:else if index<rows.length}
  {@const row=rows[index]}<h4>{row.project.name} #{row.issue.number}: {row.issue.title}</h4>
  {#key row.issue.url}<IssueLaunchPlan issue={row.issue} project={row.project} onstarted={()=>{}} onqueued={()=>{}} onreviewed={reviewed}/>{/key}
 {:else}
  {#each reviews as r}<details><summary>{r.issueUrl} · {r.plan.agent} · {r.plan.model||'configured model'}</summary><p>Base {r.plan.branch} at {r.baseCommit}. Review expires {new Date(r.expires).toLocaleTimeString()}.</p><pre>{r.prompt}</pre></details>{/each}
  <Button variant="primary" disabled={busy} onclick={queue}>{busy?'Queueing reviewed issues…':'Queue reviewed batch'}</Button>
 {/if}
 {#if !results}<Button disabled={busy} onclick={onclose}>Cancel batch review</Button>{/if}
 </div>
</Dialog>
<style>.batch{display:grid;gap:var(--sp-5);min-width:0}h3,h4,p{margin:0}p{font-size:var(--fs-sm);color:var(--text-dim);line-height:1.6}article,details{border:1px solid var(--border);border-radius:var(--r-md);padding:var(--sp-4);min-width:0;overflow-wrap:anywhere}pre{white-space:pre-wrap;overflow-wrap:anywhere;font:var(--fs-sm)/1.6 var(--mono)}summary{cursor:pointer}</style>

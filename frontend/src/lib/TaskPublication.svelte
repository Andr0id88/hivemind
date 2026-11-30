<script lang="ts">
 import {tick,untrack} from 'svelte';
 import {publicationHistory,publicationPreview,publicationApply,publicationReconcile,type PublishAction,type PublicationOperation} from './api/publication';
 import {errText} from './api/rpc';
 import {openWebURL} from './api/browser';
 import Button from './ui/Button.svelte';
 import Notice from './ui/Notice.svelte';
 import ReadFailure from './ui/ReadFailure.svelte';
 import Code from './ui/Code.svelte';
 import Select from './ui/Select.svelte';
 let {id,state:taskState,title:taskTitle}:{id:string;state:string;title:string}=$props();
 let history=$state<PublicationOperation[]>([]),preview=$state<PublicationOperation|null>(null),action=$state<PublishAction>('push'),title=$state(''),body=$state(''),reviewed=$state(false),busy=$state(false),readError=$state(''),error=$state(''),region:HTMLElement,reviewHeading=$state<HTMLHeadingElement>(),sequence=0;
 const labels:Record<PublishAction,string>={'push':'Push task branch','draft-pr':'Create draft PR','update-pr':'Update PR text','comment':'Post issue comment','close-issue':'Close issue'};
 const options=$derived(Object.entries(labels).filter(([key])=>taskState==='open'?key!=='close-issue':key==='comment'||key==='close-issue').map(([value,label])=>({value,label})));
 const existingPR=$derived(preview?.plan.action==='draft-pr'&&!!preview.plan.remote.prUrl);
 async function load(){const task=id,mine=++sequence;try{const rows=await publicationHistory(task);if(task===id&&mine===sequence){history=rows??[];readError='';}}catch(e){if(task===id&&mine===sequence)readError=errText(e);}}
 async function prepare(){if(busy)return;const task=id;busy=true;error='';preview=null;reviewed=false;try{const result=await publicationPreview(task,action,action==='draft-pr'||action==='update-pr'?title:'',action==='draft-pr'||action==='update-pr'||action==='comment'?body:'');if(id===task){preview=result;await tick();reviewHeading?.focus();}}catch(e){if(task===id)error=errText(e);}finally{if(task===id)busy=false;}}
 async function apply(){if(!preview||!reviewed||busy)return;const task=id,token=preview.plan.id;busy=true;error='';try{const result=await publicationApply(token);if(id===task){preview=null;await load();if(result.state==='unknown')error=result.error||'Remote outcome is unknown. Check status before any further action.';await tick();region?.focus();}}catch(e){if(id===task){error=errText(e);preview=null;await load();await tick();region?.focus();}}finally{if(id===task)busy=false;}}
 async function reconcile(token:string){if(busy)return;const task=id;busy=true;error='';try{await publicationReconcile(token);if(id===task){await load();await tick();region?.focus();}}catch(e){if(id===task)error=errText(e);}finally{if(id===task)busy=false;}}
 async function cancel(){preview=null;reviewed=false;await tick();region?.focus();}
 async function open(url:string){const task=id;try{await openWebURL(url);}catch(e){if(id===task)error=errText(e);}}
 $effect(()=>{void id;void taskState;void taskTitle;untrack(()=>{++sequence;history=[];preview=null;reviewed=false;error='';readError='';busy=false;action=taskState==='open'?'push':'comment';title=taskTitle;body='';void load();});});
</script>
<section class="publication" aria-label="Reviewed GitHub publication" tabindex="-1" bind:this={region}>
 <h4>GitHub publication</h4>
 <p>Local checks and integration do not publish anything. Review each remote action separately.</p>
 {#if readError}<ReadFailure what="publication history" error={readError} retry={load} retained={history.length>0}/>{/if}
 {#if error}<Notice>{error}</Notice>{/if}
 {#if !preview}
  <label>Remote action <Select bind:value={action} {options} disabled={busy}/></label>
  {#if action==='draft-pr'||action==='update-pr'}<label>PR title <input bind:value={title} maxlength="256" disabled={busy}/></label>{/if}
  {#if action==='draft-pr'||action==='update-pr'||action==='comment'}<label>{action==='comment'?'Comment text':'PR description'}<textarea bind:value={body} rows="4" maxlength="63000" disabled={busy}></textarea></label>{/if}
  {#if action==='push'}<p>Pushes only the active task branch at its reviewed commit. Requires committed changes and current passing checks.</p>{:else if action==='draft-pr'}<p>The exact commit must already be pushed. An existing PR is reused without editing its title or description.</p>{:else if action==='update-pr'}<p>Review the existing and proposed title and description for the exact published task commit. Changes detected before sending require a new review.</p>{:else if action==='close-issue'}<p>Requires recorded local integration and read-only confirmation that both commits are present on the remote base branch.</p>{/if}
  <div class="actions"><Button onclick={prepare} disabled={busy||!!readError}>{busy?'Checking…':'Review remote action'}</Button><Button onclick={load} disabled={busy}>Refresh publication history</Button></div>
 {:else}
  {@const plan=preview.plan}
  <h5 tabindex="-1" bind:this={reviewHeading}>Review {labels[plan.action].toLowerCase()}</h5>
  <dl><dt>Repository / issue</dt><dd>{plan.record.repository} #{plan.record.issue}</dd><dt>Destination</dt><dd>{plan.remote.pushUrl}</dd><dt>Task branch → base</dt><dd>{plan.record.branch} → {plan.record.base}</dd><dt>Reviewed task commit</dt><dd>{plan.record.head||'Not recorded'}</dd>{#if plan.record.integrationSha}<dt>Integration commit</dt><dd>{plan.record.integrationSha}</dd>{/if}</dl>
  {#if plan.action==='push'||plan.action==='draft-pr'||plan.action==='update-pr'}<p>{plan.record.checkReason} · {plan.record.checkCommand}</p>{/if}
  {#if plan.action==='update-pr'}
   <Button onclick={()=>open(plan.remote.prUrl)}>Open existing PR</Button>
   <h5>Current PR title</h5><Code text={plan.remote.prTitle}/>
   <h5>Current PR description</h5><Code text={plan.remote.prBody||'(Empty description)'}/>
   <h5>Proposed PR title</h5><Code text={plan.title}/>
   <h5>Proposed PR description</h5><Code text={plan.body||'(Empty description)'}/>
   <Notice kind="warn">This replaces both fields. Hivemind checks again before sending, but GitHub cannot lock these fields during the update. Avoid simultaneous editing.</Notice>
  {:else if existingPR}<Notice kind="info">Reuse existing PR. Its title and description will not be changed.</Notice><Button onclick={()=>open(plan.remote.prUrl)}>Open existing PR</Button>
  {:else}{#if plan.title}<h5>{plan.title}</h5>{/if}{#if plan.body}<Code text={plan.body}/>{/if}{/if}
  {#if plan.action==='comment'}<p>The tracking marker shown above is included so an interrupted request can be checked without posting twice.</p>{/if}
  <label class="ack"><input type="checkbox" bind:checked={reviewed} disabled={busy}/>I reviewed this exact repository, commit and action.</label>
  <div class="actions"><Button variant="primary" onclick={apply} disabled={!reviewed||busy||!!readError}>{existingPR?'Confirm existing PR':labels[plan.action]}</Button><Button onclick={cancel} disabled={busy}>Cancel publication review</Button></div>
 {/if}
 {#each history.filter(h=>h.state!=='preview') as operation (operation.plan.id)}
  <div class="receipt"><strong>{labels[operation.plan.action]} · {operation.state}</strong><p>{(operation.state==='unknown'||operation.state==='pending'?operation.error:operation.receipt.detail)||operation.error||'Remote status has not been confirmed.'}</p>
   {#if operation.state==='unknown'||operation.state==='pending'}<Notice kind="warn">Outcome unknown. Status checks are read-only. Hivemind will not repeat this action automatically; inspect GitHub if it remains unresolved.</Notice><Button onclick={()=>reconcile(operation.plan.id)} disabled={busy}>Check remote status</Button>{/if}
   {#if operation.receipt.url&&operation.state==='confirmed'}<Button onclick={()=>open(operation.receipt.url)}>Open confirmed result</Button>{/if}
  </div>
 {/each}
</section>
<style>
 .publication{display:flex;flex-direction:column;gap:var(--sp-4);padding:var(--sp-6);margin-bottom:var(--sp-6);border:1px solid var(--border);border-radius:var(--r-md);min-width:0}.publication:focus-visible,h5:focus-visible{outline:2px solid var(--accent);outline-offset:2px}h4,h5,p{margin:0}h4,h5{font-size:var(--fs-md)}p{font-size:var(--fs-sm);line-height:1.6;color:var(--text-dim);overflow-wrap:anywhere}label{display:flex;flex-direction:column;gap:var(--sp-2);font-size:var(--fs-sm)}input,textarea{font:inherit;color:var(--text);background:var(--bg);border:1px solid var(--border);border-radius:var(--r-md);padding:var(--sp-3);min-width:0;width:100%;box-sizing:border-box}textarea{resize:vertical}input:focus-visible,textarea:focus-visible{outline:2px solid var(--accent)}.ack{flex-direction:row;align-items:center}.ack input{width:auto;flex:none}dl{display:grid;grid-template-columns:auto minmax(0,1fr);gap:var(--sp-3);font-size:var(--fs-xs);margin:0}dd{margin:0;overflow-wrap:anywhere;color:var(--text-dim)}.actions{display:flex;flex-wrap:wrap;gap:var(--sp-3)}.receipt{display:flex;flex-direction:column;gap:var(--sp-3);border-top:1px solid var(--border-soft);padding-top:var(--sp-4);font-size:var(--fs-sm)}@media(max-width:650px){dl{grid-template-columns:1fr}}
</style>

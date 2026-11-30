<script lang="ts">
 import {feedbackMotion,revealDetails} from './ui/feedback-motion';
 import {untrack,tick,onDestroy} from 'svelte';
 import {taskIntegration,recoverIntegration,runIntegrationChecks,cancelIntegrationChecks,type IntegrationView} from './api/integration';
 import {errText} from './api/rpc';
 import Button from './ui/Button.svelte';
 import Code from './ui/Code.svelte';
 import Notice from './ui/Notice.svelte';
 import ReadFailure from './ui/ReadFailure.svelte';
 let {id,state:taskState,onchanged,active=true}:{id:string;state:string;onchanged:()=>void;active?:boolean}=$props();
 let completed=$state('');
 let panel:HTMLElement|undefined=$state();
 let view=$state<IntegrationView|null>(null),readError=$state(''),actionError=$state(''),busy=$state(false),sequence=0;
 const running=$derived(busy||view?.record?.check?.status==='running');
 let alive=true;onDestroy(()=>{alive=false;sequence++;});
 async function refresh(){if(!alive||!active)return;const task=id,mine=++sequence;try{const result=await taskIntegration(task);if(alive&&active&&task===id&&mine===sequence){view=result;readError='';}}catch(e){if(alive&&active&&task===id&&mine===sequence)readError=errText(e);}}
 async function act(recover=false){if(running||!alive||!active)return;const task=id,trigger=document.activeElement,previous=view?.record?.check?.id;let succeeded=false;busy=true;completed='';actionError='';try{if(recover)await recoverIntegration(task);else await runIntegrationChecks(task);succeeded=true;if(task===id)onchanged();}catch(e){if(task===id)actionError=errText(e);}finally{if(task===id){busy=false;await refresh();if(task===id&&!recover&&succeeded&&!readError&&view?.verified&&view.record?.check?.status==='passed'&&view.record.check.ended&&view.record.check.id!==previous)completed=task+':'+view.record.check.id;await tick();if(recover&&trigger&&!trigger.isConnected&&document.activeElement===document.body){(panel??document.querySelector<HTMLElement>('main'))?.focus();}}}}
 async function cancel(){const task=id;try{await cancelIntegrationChecks(task);if(task===id)await refresh();}catch(e){if(task===id)actionError=errText(e);}}
 $effect(()=>{void id;void taskState;if(!active)return;untrack(()=>{view=null;readError='';actionError='';busy=false;completed='';void refresh();});const timer=setInterval(refresh,2500);return()=>{sequence++;clearInterval(timer);};});
</script>
{#if view?.record||readError||taskState==='merged'}
<section use:revealDetails use:feedbackMotion={{kind:'completion',key:!readError&&view?.verified&&completed===id+':'+view.record?.check?.id?completed:''}} bind:this={panel} tabindex="-1" class="integration" aria-label="Local integration evidence">
 <h4>Local integration</h4>
 {#if readError}<ReadFailure what="integration evidence" error={readError} retry={refresh} retained={!!view}/>{/if}
 {#if actionError}<Notice>{actionError}</Notice>{/if}
 {#if view?.record}
  {@const r=view.record}
  <Notice kind={view.verified?'info':'warn'}>{view.reason}</Notice>
  <dl><dt>Destination branch</dt><dd>{r.branch}</dd><dt>Before integration</dt><dd>{r.beforeSha}</dd><dt>Final task commit</dt><dd>{r.taskSha}</dd><dt>Integrated commit</dt><dd>{r.resultSha||'Not recorded'}</dd><dt>Retained checkpoint refs</dt><dd>{r.checkpoint}/before · /task{r.resultSha?' · /result':''}</dd></dl>
  <p>The checkpoint retains commits for manual recovery. Hivemind never resets your destination or rolls back later edits.</p>
  {#if view.canRecover}<p>Recover confirms the recorded integration and preserves any remaining task worktree and branch.</p><Button onclick={()=>act(true)} disabled={running||!!readError}>Recover integration record</Button>{/if}
  {#if r.phase==='integrated'&&taskState==='merged'}
   <h5>Retest committed result</h5><Code text={view.command} max={120}/>
   <p>Runs this command in a temporary checkout of the integrated commit. It does not test your later working-directory edits. Commands may change files in that checkout.</p>
   <div class="actions"><Button onclick={()=>act()} disabled={running||!!readError||!view.command}>Retest integrated commit</Button>{#if running}<Button onclick={cancel}>Cancel retest</Button>{/if}<Button onclick={refresh}>Refresh integration evidence</Button></div>
  {/if}
  {#if r.check}<details open><summary>{r.check.status} · {r.check.ended?`exit ${r.check.exit}`:'no exit recorded'}</summary><p>Checked commit: <span class="sha">{r.check.snapshot.head}</span></p>{#if r.check.error}<Notice>{r.check.error}</Notice>{/if}{#if r.check.output}<Code text={r.check.output} max={360}/>{/if}{#if r.check.truncated}<p>Output was limited to 256 KiB.</p>{/if}</details>{/if}
 {:else if view&&!readError}<p>Historical integration proof is unavailable for this task. Its older merged status does not establish a verified destination commit.</p>
 {:else if !readError}<p>Reading integration evidence…</p>{/if}
</section>
{/if}
<style>
 .integration{position:relative;display:flex;flex-direction:column;gap:var(--sp-4);padding:var(--sp-6);border:1px solid var(--border);border-radius:var(--r-md);min-width:0;margin-bottom:var(--sp-6)}h4,h5{margin:0;font-size:var(--fs-md)}p{margin:0;font-size:var(--fs-sm);line-height:1.6;color:var(--text-dim);overflow-wrap:anywhere}dl{display:grid;grid-template-columns:auto minmax(0,1fr);gap:var(--sp-3);font-size:var(--fs-xs);margin:0}dd{margin:0;overflow-wrap:anywhere;color:var(--text-dim)}.actions{display:flex;gap:var(--sp-3);flex-wrap:wrap}.sha{overflow-wrap:anywhere}summary{cursor:pointer;font-size:var(--fs-sm)}details{display:grid;gap:var(--sp-3)}@media(max-width:650px){dl{grid-template-columns:1fr}}
</style>

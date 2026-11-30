<script lang="ts">
 import {tick,untrack} from 'svelte';
 import {listCheckpoints,saveCheckpoint,reviewCheckpoint,restoreCheckpoint,deleteCheckpoint,type Checkpoint,type CheckpointReview} from './api/checkpoints';
 import {automaticCheckpointStatus,reviewAutomaticCheckpoints,startAutomaticCheckpoints,cancelAutomaticCheckpointReview,revokeAutomaticCheckpoints,type AutomaticCheckpointInfo,type AutomaticCheckpointReview} from './api/checkpoints';
 import {errText} from './api/rpc';
 import Button from './ui/Button.svelte';
 import Notice from './ui/Notice.svelte';
 import Code from './ui/Code.svelte';
 import Confirm from './ui/Confirm.svelte';
 let {id,open=true,onchanged=()=>{}}:{id:string;open?:boolean;onchanged?:()=>void}=$props();
 let checkpoints= $state<Checkpoint[]>([]),review=$state<CheckpointReview|null>(null),removing=$state<Checkpoint|null>(null),error=$state(''),message=$state(''),busy=$state(false),loading=$state(true);
 let automatic=$state<AutomaticCheckpointInfo|null>(null),automaticReview=$state<AutomaticCheckpointReview|null>(null),automaticError=$state('');
 let automaticRequest=0,automaticReading='',automaticFrom:HTMLElement|null=null;
 async function refreshAutomatic(task=id){if(automaticReading===task)return;automaticReading=task;const seq=++automaticRequest;try{const result=await automaticCheckpointStatus(task);if(id===task&&seq===automaticRequest){const previous=automatic?.status.checkpointId;automatic=result;automaticError='';if(result?.status.checkpointId&&result.status.checkpointId!==previous)void refresh(task);}}catch(e){if(id===task&&seq===automaticRequest)automaticError=errText(e);}finally{if(automaticReading===task)automaticReading='';}}
 $effect(()=>{const task=id,active=open;untrack(()=>{automatic=null;automaticError='';automaticReview=null;void refreshAutomatic(task);});if(!active)return;const timer=setInterval(()=>{if(!document.hidden)void refreshAutomatic(task);},5000);return()=>clearInterval(timer);});
 function restoreAutomaticFocus(){const from=automaticFrom;void tick().then(()=>setTimeout(()=>{if(from?.isConnected)from.focus();},0));}
 async function cancelAutomatic(){const seen=automaticReview;if(!seen||busy)return;automaticReview=null;restoreAutomaticFocus();try{await cancelAutomaticCheckpointReview(seen.token);}catch(e){if(id===seen.taskId)error=errText(e);}}
 function reviewAutomatic(){review=null;removing=null;automaticFrom=document.activeElement instanceof HTMLElement?document.activeElement:null;void act(async task=>{const seen=await reviewAutomaticCheckpoints(task);if(id===task)automaticReview=seen;});}
 function startAutomatic(){const seen=automaticReview;if(!seen)return;void act(async task=>{try{await startAutomaticCheckpoints(task,seen.token);if(id===task){message='New Claude session started. Waiting for its first prompt checkpoint; capture is not yet confirmed.';onchanged();}}finally{if(id===task){automaticReview=null;await refreshAutomatic(task);}}}).finally(()=>{if(id===seen.taskId)restoreAutomaticFocus();});}
 function revokeAutomatic(){void act(async task=>{await revokeAutomaticCheckpoints(task);if(id===task){message='Automatic checkpoint access revoked. Start a newly reviewed session to enable it again.';await refreshAutomatic(task);}});}
 let request=0;
 let readError=$state('');let loaded=$state(false);
 let reviewFrom:HTMLElement|null=null;
 function closeReview(){const from=reviewFrom;review=null;void tick().then(()=>setTimeout(()=>{if(from?.isConnected)from.focus();},0));}
 async function refresh(task=id){const seq=++request;loading=true;try{const rows=await listCheckpoints(task);if(id===task&&request===seq){checkpoints=rows??[];loaded=true;readError='';}}catch(e){if(id===task&&request===seq)readError=errText(e);}finally{if(id===task&&request===seq)loading=false;}}
 $effect(()=>{const task=id;checkpoints=[];loaded=false;readError='';review=null;removing=null;message='';error='';busy=false;void refresh(task);});
 async function act(fn:(task:string)=>Promise<void>){if(busy)return;const task=id;busy=true;error='';message='';try{await fn(task);}catch(e){if(id===task)error=errText(e);}finally{if(id===task){busy=false;await refresh(task);}}}
 function save(){void act(async task=>{const cp=await saveCheckpoint(task);if(id===task)message=`Checkpoint saved with ${cp.files} files. ${cp.excluded.length} paths excluded.`;});}
 function preview(cp:Checkpoint){reviewFrom=document.activeElement instanceof HTMLElement?document.activeElement:null;void act(async task=>{const result=await reviewCheckpoint(task,cp.id);if(id===task)review=result;});}
 function restore(){const seen=review;if(!seen)return;void act(async task=>{try{const result=await restoreCheckpoint(task,seen.checkpoint.id,seen.revision);if(id===task){message=`${result.message} Recovery checkpoint: ${result.backup}.`;onchanged();}}finally{if(id===task)closeReview();}});}
 function remove(){const cp=removing;if(!cp)return;void act(async task=>{await deleteCheckpoint(task,cp.id);if(id===task){removing=null;message='Checkpoint deleted.';}});}
</script>
<section class="checkpoints" aria-label="Worktree checkpoints" aria-busy={busy||loading}>
 <h4>Worktree checkpoints</h4>
 <p>Save and restore this task’s files and staged changes. Close its terminal sessions and other writers first. Automatic capture is available for explicitly started Claude sessions below.</p>
 <details><summary>Coverage and limits</summary>
 <p>Captures ordinary tracked and untracked files plus the Git index, up to 32 MiB and 2,000 paths. Keeps up to 12 checkpoints, with one slot reserved for recovery. Ignored files, symlinks and special files are excluded. Submodules and split indexes are unsupported.</p>
 <p>Restore requires the same commit. New paths are preserved. Conversation history and external actions are not undone; tell the agent its files changed before resuming.</p></details>
 <div class="actions"><Button onclick={save} disabled={!open||busy||loading||!!automaticReview}>Save checkpoint</Button><Button onclick={()=>{error='';void refresh();void refreshAutomatic();}} disabled={busy||loading}>Refresh checkpoints</Button></div>
 <article aria-label="Automatic checkpoints">
  <h5>Automatic checkpoints</h5>
  {#if automaticError}<Notice>Could not read automatic checkpoint status: {automaticError}</Notice>{/if}
  {#if automatic?.supported}
   <p>Opt in for a new Claude session. Before each ordinary user prompt, Claude’s hook saves this worktree. Requires Claude Code 2.1.318 or newer. Native conversation resume, subagent prompts and queued steering are outside this coverage.</p>
   {#if automatic.status.phase==='waiting'}<p role="status">Waiting for the first prompt checkpoint. No capture has been confirmed for this session.</p>
   {:else if automatic.status.phase==='captured'}<p role="status">Last captured {automatic.status.capturedAt?new Date(automatic.status.capturedAt).toLocaleString():''}. Checkpoint <code>{automatic.status.checkpointId}</code>.</p>
   {:else if automatic.status.phase==='error'}<Notice>Automatic checkpoint failed: {automatic.status.error}. Capture is not confirmed. An enabled checkpoint hook blocks its prompt on capture failure. Resolve this error before continuing.</Notice>
   {:else if automatic.status.phase==='revoked'}<p>Automatic checkpoint access is revoked. The old session’s hook will block further prompts.</p>
   {:else}<p>Automatic checkpoints are off for this task.</p>{/if}
   {#if automatic.status.phase==='error'&&automatic.status.checkpointId}<p>Last successful checkpoint: <code>{automatic.status.checkpointId}</code>.</p>{/if}
   <p>Close this task’s sessions and other writers before starting or disabling. Changing or disabling Claude hooks invalidates coverage.</p>
   <div class="actions"><Button onclick={reviewAutomatic} disabled={!open||busy||loading||!!automaticError||!!automaticReview}>Start Claude with checkpoints</Button>{#if ['waiting','captured','error'].includes(automatic.status.phase)}<Button onclick={revokeAutomatic} disabled={!open||busy||loading||!!automaticError||!!automaticReview}>Disable automatic checkpoints</Button>{/if}</div>
  {:else if automatic}<p>Automatic capture is not supported for {automatic.agent==='codex'?'Codex':automatic.agent==='copilot'?'Copilot CLI':automatic.agent}. Use manual Save checkpoint and Review restore after closing the task’s sessions.</p>
  {:else if !automaticError}<p>Reading automatic checkpoint status…</p>{/if}
 </article>
 {#if automaticReview}
  <Confirm danger confirm="Start new Claude session" busy={busy} onconfirm={startAutomatic} oncancel={()=>{void cancelAutomatic();}}>
   {#snippet head()}Review automatic checkpoint session{/snippet}
   <p>This starts a new Claude conversation with this task’s saved prompt. It does not resume an existing conversation or change global Claude settings.</p>
   <p>Claude Code {automaticReview.claudeVersion} · model <strong>{automaticReview.model||'Provider default'}</strong>. {automaticReview.modelSource}</p>
   <p>Worktree <code>{automaticReview.worktree}</code> · commit <code>{automaticReview.head.slice(0,12)}</code>.</p>
   <details><summary>Saved prompt sent at launch</summary><Code text={automaticReview.prompt||'(No initial prompt; checkpoint capture waits for your first ordinary prompt.)'} max={240}/></details>
   <p>Capture failures block the prompt. At 11 saved checkpoints, delete an old checkpoint to make room; Hivemind does not automatically prune recovery data. One slot stays reserved for restore recovery.</p>
   <p>Each checkpoint contains files and the staged index at its current commit. Restore requires the same commit and preserves new paths. Ignored files, symlinks, external effects and conversation history are not restored.</p>
   <p>Only ordinary prompts in this new session are covered. Subagent prompts, queued steering and native resume are unsupported. Changing or disabling hooks invalidates coverage. Review again if the task or executable changes.</p>
  </Confirm>
 {/if}
 {#if readError}<Notice>Could not read checkpoints: {readError}</Notice>{/if}
 {#if error}<Notice>{error}</Notice>{/if}
 <div role="status" aria-live="polite">{message}</div>
 {#if loading}<p>Reading checkpoints…</p>{:else if loaded&&!readError&&checkpoints.length===0}<p>No saved checkpoints for this task.</p>{/if}
 {#each checkpoints as cp(cp.id)}
  <article>
   <h5>{cp.kind==='recovery'?'Recovery copy':cp.kind==='automatic'?'Prompt checkpoint':'Saved checkpoint'} · {new Date(cp.created).toLocaleString()}</h5>
   <p>{cp.files} files · {(cp.bytes/1024).toFixed(1)} KiB · commit <code>{cp.head.slice(0,12)}</code></p>
   {#if cp.excluded.length}<details><summary>{cp.excluded.length} excluded paths</summary><ul>{#each cp.excluded as path}<li><code>{path}</code></li>{/each}</ul></details>{/if}
   <div class="actions"><Button onclick={()=>preview(cp)} disabled={!open||busy||!!automaticReview}>Review restore</Button><Button onclick={()=>{removing=cp;review=null;}} disabled={!open||busy||!!automaticReview}>Delete checkpoint</Button></div>
  </article>
 {/each}
 {#if review}
  <Confirm danger confirm="Restore reviewed files and index" busy={busy} onconfirm={restore} oncancel={()=>{if(!busy)closeReview();}}>
   {#snippet head()}Review checkpoint restore{/snippet}
   <p>{review.changes.length} file changes. {review.indexChanged?'The staged index will also be restored.':'The staged index is unchanged.'} A durable recovery copy is saved before writing.</p>
   {#if review.indexPatch}<details><summary>Staged index changes</summary><Code text={review.indexPatch} max={220}/></details>{/if}
   <ul>{#each review.changes as change}<li><strong>{change.action}</strong> <code>{change.path}</code>{#if change.beforeMode!==change.afterMode}<p>File mode: {change.beforeMode} → {change.afterMode}</p>{/if}{#if change.patch}<Code text={change.patch} max={220}/>{/if}{#if change.limited}<p>Content preview limited; fingerprints cover the full file and mode.</p>{/if}<details><summary>Content and mode fingerprints</summary><p>Current: <code>{change.before}</code></p><p>Checkpoint: <code>{change.after}</code></p></details></li>{/each}</ul>
   {#if review.preserved.length}<details open><summary>{review.preserved.length} new paths preserved</summary><ul>{#each review.preserved as path}<li><code>{path}</code></li>{/each}</ul></details>{/if}
   {#if review.checkpoint.excluded.length}<p>Excluded worktree contents are left untouched and are not recoverable from this checkpoint. The staged index is restored separately.</p>{/if}
   <p>Close any external editors or processes writing here. If files change after this review, refresh the review before restoring.</p>
  </Confirm>
 {/if}
 {#if removing}
  <Confirm danger confirm="Delete this checkpoint" busy={busy} onconfirm={remove} oncancel={()=>{if(!busy)removing=null;}}>
   {#snippet head()}Delete saved recovery data?{/snippet}
   <p>This deletes checkpoint {removing.id}. Worktree files are unchanged. An interrupted restore's recovery copy is protected.</p>
  </Confirm>
 {/if}
</section>
<style>
 .checkpoints{min-width:0;display:flex;flex-direction:column;gap:var(--sp-4)}h4,h5{margin:0;font-size:var(--fs-md)}h5{font-size:var(--fs-sm)}p,li,summary{font-size:var(--fs-sm);line-height:1.6}p{margin:0;color:var(--text-dim)}.actions{display:flex;flex-wrap:wrap;gap:var(--sp-3)}article{display:flex;flex-direction:column;gap:var(--sp-3);padding:var(--sp-4);border:1px solid var(--border);border-radius:var(--r-md)}summary{cursor:pointer}code,li{overflow-wrap:anywhere}ul{padding-inline-start:var(--sp-7)}
</style>

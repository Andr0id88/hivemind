<script lang="ts">
 import {onMount,tick} from 'svelte';
 import {approvalDrafts,approvalDraftKey} from './approval-drafts.svelte';
 import Dialog from './ui/Dialog.svelte';
 import Button from './ui/Button.svelte';
 import Select from './ui/Select.svelte';
 import Notice from './ui/Notice.svelte';
 import Diff from './ui/Diff.svelte';
 import {agentName} from './agents';
 import {errText} from './api/rpc';
 import {openApprovalEditor,reviewApprovalEdit,applyApprovalEdit,approvalEditHistory,reviewApprovalRestore,checkApprovalCommand,type ApprovalEditView,type ApprovalEditReview,type ApprovalEditBackup,type ApprovalEvaluation,type ApprovalRule} from './api/approvals';
 let {scope,agent,path='',onclose,onchanged}:{scope:string;agent:string;path?:string;onclose:()=>void;onchanged:()=>void}=$props();
 let view=$state<ApprovalEditView|null>(null),review=$state<ApprovalEditReview|null>(null),history=$state<ApprovalEditBackup[]>([]);
 let error=$state(''),message=$state(''),busy=$state(false),globalAck=$state(false),stoppedAck=$state(false),discard=$state(false);
 let kind=$state<'add'|'edit'|'remove'>('add'),locator=$state(''),pattern=$state(''),decision=$state('ask'),baseline=$state('');
 let argumentsText=$state('["git", "status", "--short"]'),evaluation=$state<ApprovalEvaluation|null>(null),checking=$state(false);
 let initialized=$state(false),pendingChange=$state<(()=>void)|null>(null);
 const draftKey=$derived(approvalDraftKey(scope,agent,path));
 let alive=true,patternField:HTMLTextAreaElement|undefined=$state(),reviewHeading:HTMLHeadingElement|undefined=$state();
 const dirty=$derived(!!review||JSON.stringify([kind,locator,pattern,decision])!==baseline);
 const patch=$derived((review?.diff.lines??[]).map(l=>(l.op==='+'?'+':l.op==='-'?'-':' ')+l.text).join('\n'));
 const placeholder=$derived(agent==='codex'?'["npm", "test"]':agent==='claude'?'Bash(npm test)':'npm test');
 function clear(){kind='add';locator='';pattern='';decision=agent==='copilot'?'allow':'ask';baseline=JSON.stringify([kind,locator,pattern,decision]);review=null;evaluation=null;globalAck=false;stoppedAck=false;discard=false;pendingChange=null;}
 async function act(fn:()=>Promise<void>){if(busy||checking)return;busy=true;error='';message='';try{await fn();}catch(e){if(alive)error=errText(e);}finally{if(alive)busy=false;}}
 async function refreshHistory(){if(view)history=await approvalEditHistory(scope,agent,view.source.path);}
 async function open(){await act(async()=>{const fresh=await openApprovalEditor(scope,agent,path);if(!alive)return;view=fresh;clear();try{await refreshHistory();}catch(e){error='Source opened, but recovery history could not be read: '+errText(e);}});}
 function persist(){if(!initialized||!view)return;if(dirty)approvalDrafts.set(draftKey,{scope,agent,path,view,kind,locator,pattern,decision,baseline,review});else approvalDrafts.delete(draftKey);}
 $effect(()=>{persist();});
 function discardDraft(){initialized=false;approvalDrafts.delete(draftKey);onclose();}
 function keepDraft(){persist();onclose();}
 async function reopen(){const draft={kind,locator,pattern,decision};await open();if(view){kind=draft.kind;locator=draft.locator;pattern=draft.pattern;decision=draft.decision;}}
 function close(){if(dirty){discard=true;return;}onclose();}
 function switchDraft(change:()=>void){if(dirty){pendingChange=change;return;}change();}
 function choose(rule?:ApprovalRule,remove=false){switchDraft(()=>{void selectRule(rule,remove);});}
 async function selectRule(rule?:ApprovalRule,remove=false){clear();if(rule){locator=rule.locator;pattern=rule.pattern;decision=rule.decision;kind=remove?'remove':'edit';baseline=JSON.stringify([kind,locator,pattern,decision]);}await tick();patternField?.focus();}
 async function preview(){if(!view)return;await act(async()=>{review=await reviewApprovalEdit(scope,agent,view!.source.path,view!.source.revision,{kind,locator,pattern,decision});globalAck=false;stoppedAck=false;evaluation=null;await tick();reviewHeading?.focus();});}
 async function apply(){if(!review)return;await act(async()=>{const saved=await applyApprovalEdit(review!.id,globalAck,stoppedAck);if(!alive)return;view=saved;clear();message='Saved approval source. '+saved.source.reload;onchanged();try{await refreshHistory();}catch(e){error='Saved, but recovery history could not be refreshed: '+errText(e);}await tick();patternField?.focus();});}
 async function restore(id:string){if(!view)return;await act(async()=>{review=await reviewApprovalRestore(scope,agent,view!.source.path,view!.source.revision,id);globalAck=false;stoppedAck=false;evaluation=null;await tick();reviewHeading?.focus();});}
 function preset(args:string[]){switchDraft(()=>{clear();pattern=agent==='codex'?JSON.stringify(args):agent==='claude'?'Bash('+args.join(' ')+')':args.join(' ');patternField?.focus();});}
 async function check(){if(!view||busy||checking)return;checking=true;error='';evaluation=null;try{const args=JSON.parse(argumentsText);if(!Array.isArray(args)||!args.every(a=>typeof a==='string'))throw new Error('Use a JSON array of argument strings.');const result=await checkApprovalCommand(scope,view.source.path,view.source.revision,review?.id??'',args);if(alive)evaluation=result;}catch(e){if(alive)error=errText(e);}finally{if(alive)checking=false;}}
 onMount(()=>{
  const saved=approvalDrafts.get(draftKey);
  if(saved){view=saved.view;kind=saved.kind;locator=saved.locator;pattern=saved.pattern;decision=saved.decision;baseline=saved.baseline;review=saved.review;initialized=true;void refreshHistory().catch(e=>error=errText(e));}
  else{clear();void open().then(()=>initialized=true);}
  return()=>{alive=false;};
 });
</script>

<Dialog title={`${agentName(agent)} command rules`} wide busy={busy||checking} onclose={close}>
 <div class="editor">
  <p class="steps">{review?'2 Review changes · 3 Apply':'1 Edit · 2 Review changes · 3 Apply'}</p>
  {#if error}<Notice>{error}</Notice>{/if}
  {#if message}<p role="status" class="success">{message}</p>{/if}
  {#if !view}<p role="status">{busy?'Opening approval source…':'Source unavailable.'}</p>{#if !busy}<Button onclick={open}>Try again</Button>{/if}
  {:else}
   <div class="source"><strong>{view.global?'Personal policy · all projects':'Project policy'}</strong><code>{view.source.path}</code>{#if view.location}<p>Saved location: <code>{view.location}</code></p>{/if}<p>{view.source.reload} Restarting Hivemind may reattach the same agent process.</p></div>
   <p class="muted">Configured rules do not override host or administrator restrictions. Session flags, sandbox, trust and other sources still apply. Launch approval modes are separate.</p>
   {#if !view.editable}<Notice>{view.reason} This source remains read-only.</Notice>{/if}
   {#if review}
    <h3 tabindex="-1" bind:this={reviewHeading}>Review changes</h3>
    <p>{review.removeFile?'Restore the original missing-file state by removing this source.':'Apply this exact change to the source shown above.'} A private recovery copy is saved first.</p>
    {#if review.diff.tooLong}<p>Large change. Compare the full source snapshots.</p>{:else}<Diff {patch} />{/if}
    <details><summary>Full before and after</summary><h4>Before</h4><pre>{review.before||'(missing or empty)'}</pre><h4>After</h4><pre>{review.removeFile?'(file removed)':review.after}</pre></details>
    {#if review.view.global}<label class="ack"><input type="checkbox" bind:checked={globalAck}/>I understand this personal policy affects all projects.</label>{/if}
    {#if review.view.stopCopilot}<label class="ack"><input type="checkbox" bind:checked={stoppedAck}/>I stopped Copilot sessions using this configuration.</label><p class="muted">Copilot can rewrite this file. This acknowledgement does not lock its writer; an observed running Copilot process blocks Apply.</p>{/if}
    <div class="actions"><Button variant="primary" disabled={busy||checking||(review.view.global&&!globalAck)||(review.view.stopCopilot&&!stoppedAck)} onclick={apply}>Apply reviewed changes</Button><Button disabled={busy||checking} onclick={()=>{review=null;evaluation=null;}}>Back to edit</Button></div>
   {:else if view.editable}
    {#if view.rules.length}<details><summary>Existing command rules ({view.rules.length})</summary><ul>{#each view.rules as rule}<li><div><strong>{rule.decision}</strong> <code>{rule.pattern}</code><p class="muted">{rule.locator}</p></div><div class="actions"><Button size="sm" onclick={()=>choose(rule)} disabled={busy}>Edit rule</Button><Button size="sm" onclick={()=>choose(rule,true)} disabled={busy}>Remove rule</Button></div></li>{/each}</ul></details>{/if}
    <div class="editing"><h3>{kind==='remove'?'Remove selected rule':kind==='edit'?'Edit selected rule':'Add a command rule'}</h3><label>Command pattern<textarea bind:this={patternField} bind:value={pattern} {placeholder} rows="3" readonly={kind==='remove'} disabled={busy} data-autofocus></textarea></label>
    {#if kind!=='remove'}<label>Decision<Select aria-label="Decision" bind:value={decision} disabled={busy} options={agent==='copilot'?[{value:'allow',label:'Allow'}]:[{value:'ask',label:'Ask'},{value:'allow',label:'Allow'},{value:'deny',label:'Deny'}]}/></label>{/if}
    <p class="muted">{agent==='codex'?'Use a literal argument list. The prefix also covers additional arguments; the most restrictive matching rule wins.':agent==='copilot'?'Saved location command identifiers support Allow only. This is not the CLI launch flag syntax; no saved Ask or Deny is invented.':'Use native Bash(command pattern) syntax. Deny precedes Ask, then Allow; wildcard and compound-command matching belongs to Claude.'}</p>
    <div class="actions"><Button variant="primary" disabled={busy||!pattern.trim()} onclick={preview}>Review changes</Button>{#if kind!=='add'}<Button onclick={()=>choose()} disabled={busy}>New rule</Button>{/if}<Button onclick={reopen} disabled={busy}>Reopen source, keep draft</Button></div></div>
    {#if !view.global}<details><summary>Project presets</summary><p>Fill one narrowly scoped rule, then edit and review it. Builds and tests execute project code. No shell or interpreter wildcard is granted.</p><div class="actions"><Button onclick={()=>preset(['git','status'])}>Inspection: git status</Button><Button onclick={()=>preset(['npm','run','build'])}>Build: npm run build</Button><Button onclick={()=>preset(['npm','test'])}>Test: npm test</Button></div></details>{/if}
   {/if}
   {#if agent==='codex'&&view.editable}<details><summary>Check a sample command without running it</summary><p class="muted">Uses installed Codex against {review?'the reviewed change':'the saved source'} only. Other layers and actual session restrictions are not included.</p><label>Command arguments (JSON array)<textarea bind:value={argumentsText} rows="2" disabled={checking||busy}></textarea></label><Button disabled={checking||busy} onclick={check}>{checking?'Checking…':'Check command'}</Button>{#if evaluation}<pre aria-label="Native evaluator result">{evaluation.output}</pre><p>{evaluation.limitations}</p>{/if}</details>
   {:else if agent!=='codex'}<p class="muted">No nonexecuting native command evaluator is integrated for this provider. No permission match is inferred.</p>{/if}
   {#if !review&&history.length}<details><summary>Recovery copies ({history.length})</summary><p>Copies record the state before each attempted write. Restore also requires review and saves the current source first.{#if agent==='copilot'} Only this saved project location is restored; other locations and unrelated settings are retained.{/if}</p><ul>{#each history as item}<li><span>{new Date(item.created).toLocaleString()} · {item.existed?'Existing source':'Missing source'}</span><Button disabled={busy} onclick={()=>restore(item.id)}>Review restore</Button></li>{/each}</ul></details>{/if}
  {/if}
  {#if pendingChange}<div class="discard" role="alert"><p>Replace the unapplied rule draft?</p><div class="actions"><Button onclick={()=>{const next=pendingChange;pendingChange=null;next?.();}}>Discard draft and switch</Button><Button onclick={()=>pendingChange=null}>Keep current draft</Button></div></div>{/if}
  {#if discard}<div class="discard" role="alert"><p>Discard the unapplied rule draft?</p><div class="actions"><Button onclick={discardDraft}>Discard draft and close</Button><Button onclick={keepDraft}>Keep draft and close</Button><Button onclick={()=>discard=false}>Keep editing</Button></div></div>{/if}
  <div class="actions"><Button disabled={busy||checking} onclick={close}>Close</Button></div>
 </div>
</Dialog>
<style>
 .editor{display:flex;flex-direction:column;gap:var(--sp-6);min-width:0;font-size:var(--fs-sm);line-height:1.6;overflow-wrap:anywhere}
 p,h3,h4{margin:0}h3{font-size:var(--fs-lg)}.muted,.steps,.source p{color:var(--text-dim)}.success{color:var(--ok)}
 .source,.editing,.discard{display:flex;flex-direction:column;gap:var(--sp-4);border:1px solid var(--border-soft);border-radius:var(--r-md);padding:var(--sp-6);background:var(--bg-panel)}
 .source>code{display:block}.actions{display:flex;flex-wrap:wrap;gap:var(--sp-4)}
 label{display:flex;flex-direction:column;gap:var(--sp-3);min-width:0}.ack{flex-direction:row;align-items:flex-start}.ack input{margin-top:var(--sp-2);flex-shrink:0}
 textarea{width:100%;min-width:0;resize:vertical}code,pre,textarea{font-family:var(--mono);font-size:inherit}code,pre{white-space:pre-wrap;overflow-wrap:anywhere}
 pre{max-height:40vh;overflow:auto;background:var(--bg-input);padding:var(--sp-6);border:1px solid var(--border-soft);border-radius:var(--r-sm)}
 ul{list-style:none;margin:0;padding:0}li{display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:var(--sp-4);padding:var(--sp-4) 0;border-bottom:1px solid var(--border-soft)}li>div:first-child{min-width:0;flex:1 1 60%}
 summary{cursor:pointer;padding:var(--sp-4) 0;min-height:var(--control-h)}summary:focus-visible,h3:focus-visible{outline:2px solid var(--accent);outline-offset:1px}
 details>p,details>label,details>.actions{margin-bottom:var(--sp-4)}
</style>

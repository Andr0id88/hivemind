<script lang="ts">
 import {tick,untrack,onDestroy} from 'svelte';
 import {AGENTS,agentName} from './agents';
 import { settings, defaultAgent } from './settings.svelte';
 import {nav} from './nav.svelte';
 import {errText} from './api/rpc';
 import {getBoard,type BoardItem} from './api/board';
 import {modelChoices,type ModelChoices} from './api/models';
 import {queueIssuePlan,startIssuePlan,reviewIssuePlan,cancelIssuePlanReview,type Issue,type IssueProject,type IssuePlan,type IssueStart,type IssuePlanReview} from './api/issues';
 import CodexPermissions from './CodexPermissions.svelte';
 import CodexReasoning from './CodexReasoning.svelte';
 import type {PermissionMode} from './api/permissions';
 import Select from './ui/Select.svelte';import Button from './ui/Button.svelte';import Notice from './ui/Notice.svelte';import ReadFailure from './ui/ReadFailure.svelte';
 let {issue,project,onstarted,onqueued,onreviewed}:{issue:Issue;project:IssueProject;onstarted:(result:IssueStart)=>void;onqueued:(item:BoardItem)=>void;onreviewed?:(review:IssuePlanReview)=>void}=$props();
 let agent=$state(defaultAgent()),model=$state(''),scope=$state(''),acceptance=$state(''),checks=$state(''),dependencies=$state<string[]>([]),items=$state<BoardItem[]>([]),models=$state<ModelChoices|null>(null),modelError=$state(''),modelsLoading=$state(false),queueError=$state(''),error=$state(''),busy=$state(false),queued=$state<BoardItem|null>(null),selection=$state('');
 let queuedButton:HTMLButtonElement|undefined=$state(),reviewHeading:HTMLHeadingElement|undefined=$state(),reviewButton:HTMLButtonElement|undefined=$state(),errorBox:HTMLDivElement|undefined=$state();
 let reasoning=$state(''),reasoningBlocked=$state(false);
 let permissions=$state<PermissionMode>(''),permissionBlocked=$state(true),review=$state<IssuePlanReview|null>(null),reviewing=$state(false),reviewVersion=0,reviewRequest='';
 const request=$derived<IssuePlan>({dir:project.dir,repository:project.name,branch:project.branch,number:issue.number,revision:issue.revision??'',agent,model:model||(reasoning?models?.current.model??'':''),codexReasoning:agent==='codex'?reasoning:'',codexPermission:agent==='codex'?permissions:undefined,brief:{scope,acceptance,checks},dependencies});
 const fingerprint=$derived(JSON.stringify(request));
 let transferredToken='';
 function forgetReview(){const old=review;review=null;if(old&&old.token!==transferredToken)void cancelIssuePlanReview(old.token).catch(()=>{});}
 $effect(()=>{void fingerprint;untrack(()=>{reviewVersion++;reviewing=false;forgetReview();});});
 const identity=$derived(project.dir+':'+project.name+':'+issue.number);
 let queueSeq=0,submitSeq=0;

 $effect(()=>{void identity;untrack(()=>{queueSeq++;submitSeq++;busy=false;items=[];queueError='';scope=issue.title;acceptance='';checks='Run the configured required check in Hivemind Checks, then report manual verification and remaining limits.';dependencies=[];queued=null;error='';void loadQueue();});});
 let modelSeq=0;onDestroy(()=>{queueSeq++;submitSeq++;modelSeq++;reviewVersion++;forgetReview();});
 async function loadModels(){const seq=++modelSeq;models=null;modelError='';modelsLoading=true;try{const result=await modelChoices(agent,project.dir);if(seq===modelSeq){models=result;modelError='';}}catch(e){if(seq===modelSeq)modelError=errText(e);}finally{if(seq===modelSeq)modelsLoading=false;}}
 $effect(()=>{void agent;void project.dir;untrack(()=>{model='';reasoning='';void loadModels();});});
 async function loadQueue(){const seq=++queueSeq,key=identity,url=issue.url;try{const result=(await getBoard()).items??[];if(seq!==queueSeq||key!==identity)return;items=result;queued=items.find(it=>it.issueUrl===url&&it.state!=='done'&&it.state!=='failed')??null;queueError='';}catch(e){if(seq===queueSeq&&key===identity)queueError=errText(e);}}
 const options=$derived([{value:'',label:modelsLoading?"Loading configured model…":modelError?"Configured default (catalog unavailable)":`Configured default${models?.current.model ? ` (${models.current.model})`:''}`},...(models?.models??[]).map(m=>({value:m.name,label:m.name}))]);
 const valid=$derived(!reviewing&&(agent!=='codex'||(!permissionBlocked&&!reasoningBlocked))&&!!scope.trim()&&!!acceptance.trim()&&!!checks.trim()&&!!project.branch&&!queueError&&!queued&&!modelsLoading&&(!model||!modelError));
 function addDependency(value:string){if(value&&!dependencies.includes(value))dependencies=[...dependencies,value];selection='';}
 async function prepare(){if(!valid||busy)return;const seq=++reviewVersion,input=fingerprint;reviewing=true;error='';forgetReview();try{const result=await reviewIssuePlan(JSON.parse(input));if(seq!==reviewVersion){void cancelIssuePlanReview(result.token).catch(()=>{});return;}review=result;reviewRequest=input;await tick();reviewHeading?.focus();}catch(e){if(seq===reviewVersion){error=errText(e);await tick();errorBox?.focus();}}finally{if(seq===reviewVersion)reviewing=false;}}
 async function cancelReview(){reviewVersion++;forgetReview();await tick();reviewButton?.focus();}
 async function submit(start:boolean){if(!valid||busy||!review||reviewRequest!==fingerprint)return;const key=identity,seq=++submitSeq,token=review.token;const current=()=>key===identity&&seq===submitSeq;const trigger=document.activeElement;busy=true;error='';try{if(start){const result=await startIssuePlan(token);if(!current())return;queued=result.item;if(result.error)error=`Not started: ${result.error}. The saved item keeps the brief and any task that was created.`;onstarted(result);}else{const result=await queueIssuePlan(token);if(!current())return;queued=result;onqueued(queued);}}catch(e){if(current()){error=errText(e);await tick();errorBox?.focus();}}finally{if(current()){review=null;busy=false;await tick();if(current()&&trigger instanceof HTMLElement&&!trigger.isConnected)queuedButton?.focus();}}}

 function openQueued(){if(queued){nav.workBoard=queued.id;nav.workTab='tasks';}}
</script>
<section class="plan" aria-label="Issue work plan">
 <h3>Review the work before starting</h3>
 {#if queueError}<ReadFailure what="issue queue" error={queueError} retry={loadQueue}/>{/if}
 {#if modelError}<ReadFailure what="agent models" error={modelError} retry={loadModels}/>{/if}
 {#if error}<div tabindex="-1" bind:this={errorBox}><Notice>{error}</Notice></div>{/if}
 {#if queued}<p>{queued.title||`Issue #${issue.number}`} has a saved local work record. {queued.state==='queued' ? (queued.held?'It is held until you start or release it.':'It is released to the queue.') : queued.state==='failed'?'Preparation failed; inspect the error and retry from the queue.':'Open it to inspect the task and its current status.'}</p><button class="open-queued" bind:this={queuedButton} onclick={openQueued}>Open queued work</button>
 {:else}
 <fieldset disabled={busy||reviewing}><div class="choices"><label>Agent<Select aria-label="Issue agent" bind:value={agent} disabled={busy} options={AGENTS.map(a=>({value:a.id,label:a.name}))}/></label><label>Model<Select aria-label="Issue model" bind:value={model} disabled={busy||modelsLoading||!!modelError} {options}/></label></div>
 {#if agent==='codex'}<CodexReasoning model={model||models?.current.model||''} bind:value={reasoning} bind:blocked={reasoningBlocked} label="Issue reasoning"/><CodexPermissions dir={project.dir} bind:value={permissions} bind:blocked={permissionBlocked} allowSaveDefault={false}/>{/if}
 <p>{modelError ? 'Model lookup unavailable. Launch uses this agent’s configured default.' : models?.current.source||'The configured default follows this agent and repository.'} Agent permissions and host restrictions remain in effect.</p>
 <label>Scope<textarea aria-label="Issue scope" rows="2" maxlength="16000" bind:value={scope} disabled={busy}></textarea></label>
 <label>Acceptance criteria<textarea aria-label="Issue acceptance criteria" rows="3" maxlength="16000" placeholder="What observable result must this issue deliver?" bind:value={acceptance} disabled={busy}></textarea></label>
 <label>Completion checks<textarea aria-label="Issue completion checks" rows="2" maxlength="16000" bind:value={checks} disabled={busy}></textarea></label>
 <label>Depends on queued work<Select aria-label="Issue prerequisite" bind:value={selection} onchange={addDependency} disabled={busy} options={[{value:'',label:'No additional prerequisite'},...items.filter(it=>!dependencies.includes(it.id)).map(it=>({value:it.id,label:it.title||it.prompt.slice(0,80)}))]}/></label>
 {#each dependencies as id}<div class="dependency"><span>{items.find(it=>it.id===id)?.title||id}</span><Button size="sm" onclick={()=>dependencies=dependencies.filter(d=>d!==id)}>Remove prerequisite {id}</Button></div>{/each}
 <p>New worktree from <b>{project.branch||'detached HEAD'}</b>. Start now uses the shared concurrency limit; queueing keeps this work held. Dependencies wait for local integration.</p>
 {#if agent!=='codex'}<p>Reasoning uses this provider's configured setting; no per-issue override is implemented for this provider.</p>{/if}
 <button class="open-queued" bind:this={reviewButton} onclick={prepare} disabled={busy||!valid}>{reviewing?'Reading launch review…':review?'Refresh launch review':'Review launch'}</button></fieldset>
 {#if review}<section class="launch-review" aria-label="Reviewed issue launch"><h4 tabindex="-1" bind:this={reviewHeading}>Launch review</h4><dl><dt>Issue</dt><dd>{review.issueUrl}</dd><dt>Agent</dt><dd>{agentName(review.plan.agent)}</dd><dt>Model request</dt><dd>{review.plan.model||'Provider default at launch'}<p>{review.modelSource}</p></dd><dt>Reasoning request</dt><dd>{review.plan.codexReasoning||'Provider configured'}</dd><dt>Base branch</dt><dd>{review.plan.branch}</dd><dt>Observed base commit</dt><dd>{review.baseCommit}</dd><dt>Review expires</dt><dd>{new Date(review.expires).toLocaleTimeString()}</dd></dl>
 <p>The base commit is checked again when you confirm. Held work starts from the latest committed revision of this same branch when dispatched, including integrated prerequisites. Uncommitted checkout edits are excluded.</p>
 {#if review.permissions}<p>Codex request: <b>{review.permissions.mode}</b>. Saved with this work; changing your default later does not change it. Changes to inspected configuration require a new review.</p><details><summary>Reviewed guardrails</summary><p>This is a local preview from the source checkout. Codex determines the effective worktree, administrator and host policy when launched.</p><dl>{#each review.permissions.fields??[] as field}<dt>{field.label} · {field.state}</dt><dd>{field.value}<p>{field.source}</p></dd>{/each}</dl>{#each review.permissions.warnings??[] as warning}<p>{warning}</p>{/each}</details>{:else}<p>Uses this provider's own permission settings. No permission override is added by this launch.</p>{/if}
 <label>Full prompt sent to the agent<textarea class="prompt" aria-label="Full issue launch prompt" readonly rows="14" value={review.prompt}></textarea></label><Button onclick={cancelReview} disabled={busy}>Cancel launch review</Button></section>{/if}
 {#if onreviewed}<Button variant="primary" disabled={busy||!valid||!review} onclick={()=>{if(review&&onreviewed){const saved=review;transferredToken=saved.token;review=null;onreviewed(saved);}}}>Add reviewed launch to batch</Button>{:else}<div class="actions"><Button variant="primary" onclick={()=>submit(true)} disabled={busy||!valid||!review}>Start {agentName(agent)} on #{issue.number}</Button><Button onclick={()=>submit(false)} disabled={busy||!valid||!review}>Queue issue</Button></div>{/if}
 {/if}
</section>
<style>
 fieldset{border:0;padding:0;margin:0;min-width:0;display:grid;gap:var(--sp-6)}.launch-review{border:1px solid var(--border);border-radius:var(--r-md);padding:var(--sp-5);display:grid;gap:var(--sp-4);min-width:0}h4{margin:0;font-size:var(--fs-md)}dl{display:grid;grid-template-columns:auto minmax(0,1fr);gap:var(--sp-3);margin:0;font-size:var(--fs-xs)}dd{margin:0;overflow-wrap:anywhere;color:var(--text-dim)}.prompt{white-space:pre-wrap;overflow-wrap:anywhere;max-height:calc(360px * var(--ui-scale));overflow:auto;font:var(--fs-xs)/1.6 var(--mono);background:var(--surface-panel);border:1px solid var(--border-soft);padding:var(--sp-4);margin:0;color:var(--text)}.prompt:focus-visible{outline:2px solid var(--accent);outline-offset:2px}@media(max-width:650px){dl{grid-template-columns:1fr}}
 .open-queued{font:var(--fs-sm) var(--font);color:var(--text);background:var(--surface-button);border:1px solid var(--border);border-radius:var(--r-md);padding:var(--sp-3) var(--sp-5);cursor:pointer;width:fit-content}.open-queued:focus-visible{outline:2px solid var(--accent);outline-offset:2px}
 .plan{display:flex;flex-direction:column;gap:var(--sp-6);min-width:0;border-top:1px solid var(--border);padding-top:var(--sp-6)}h3{font-size:var(--fs-md);margin:0}.choices{display:grid;grid-template-columns:1fr 1fr;gap:var(--sp-6)}label{display:flex;flex-direction:column;gap:var(--sp-3);font-size:var(--fs-sm);color:var(--text-dim);min-width:0}textarea{resize:vertical;min-width:0;max-width:100%;font:var(--fs-sm) var(--font)}p{font-size:var(--fs-xs);color:var(--text-dim);line-height:1.6;margin:0}.actions,.dependency{display:flex;gap:var(--sp-3);flex-wrap:wrap}.dependency{align-items:center;font-size:var(--fs-xs)}@media(max-width:700px){.choices{grid-template-columns:1fr}}
</style>

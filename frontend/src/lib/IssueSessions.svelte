<script lang="ts">
  import Select from './ui/Select.svelte';
  import { untrack } from 'svelte';
  import { inbox } from './inbox.svelte';
  import { openSession } from './nav.svelte';
  import { agentName } from './agents';
  import { issueSessionLinks,linkIssueSession,unlinkIssueSession,type IssueSessionLink,type IssueProject,type Issue } from './api/issues';
  import { errText } from './api/rpc';
  import Button from './ui/Button.svelte';
  import Notice from './ui/Notice.svelte';
  let {project,issue}:{project:IssueProject;issue:Issue}=$props();
  let links=$state<IssueSessionLink[]|null>(null),error=$state(''),busy=$state(false),choice=$state('');
  let epoch=0;
  const candidates=$derived(inbox.all.filter(i=>i.project===project.dir));
  async function refresh(){const visit=++epoch;try{const value=await issueSessionLinks(project.dir);if(visit===epoch){links=(value??[]).filter(l=>l.issueUrl.toLowerCase()===issue.url.toLowerCase());error='';}}catch(e){if(visit===epoch)error=errText(e);}}
  $effect(()=>{void project.dir;void issue.url;untrack(()=>{links=null;choice='';void refresh();});return()=>{epoch++;};});
  async function link(){const item=candidates.find(i=>JSON.stringify([i.agent,i.session])===choice);if(!item||busy)return;busy=true;const visit=epoch;try{await linkIssueSession(project,issue,item.agent,item.session);if(visit===epoch){choice='';await refresh();}}catch(e){if(visit===epoch)error=errText(e);}finally{busy=false;}}
  async function unlink(id:string){if(busy)return;busy=true;const visit=epoch;try{await unlinkIssueSession(id);if(visit===epoch)await refresh();}catch(e){if(visit===epoch)error=errText(e);}finally{busy=false;}}
  async function open(l:IssueSessionLink){try{const live=inbox.find(l.agent,l.session);if(live)await inbox.show(live);else openSession(l.agent,l.session);}catch(e){error=errText(e);}}
</script>
<section aria-label="Linked sessions">
  <h4>Linked sessions</h4><p>Associate existing agent work with this issue. Linking does not start an agent or create a task.</p>
  {#if error}<Notice>{error}</Notice><Button size="sm" onclick={refresh}>Retry session links</Button>{/if}
  {#each links??[] as l(l.id)}{@const live=inbox.find(l.agent,l.session)}<div class="linked"><div><strong>{agentName(l.agent)}</strong><span>{live?.title||l.session}</span><small>{live?live.why||live.state:'Not running · saved association'}</small></div><Button size="sm" onclick={()=>open(l)}>{live?.pane?'Open terminal':'View session'}</Button><Button size="sm" disabled={busy} onclick={()=>unlink(l.id)}>Unlink</Button></div>{:else}<p>{links===null?'Reading session links…':'No sessions linked yet.'}</p>{/each}
  {#if inbox.error}<Notice>{inbox.error} Showing the last observed sessions.</Notice>{/if}
  <label>Running session in this checkout<Select aria-label="Running session in this checkout" bind:value={choice} disabled={busy||!!inbox.error} options={[{value: "", label: "Choose a session…"}, ...(candidates).map(i => ({value: JSON.stringify([i.agent,i.session]), label: String(agentName(i.agent) ?? '') + " · " + String(i.title||i.session)}))]} /></label>
  <Button size="sm" disabled={busy||!choice||!!inbox.error} onclick={link}>Link existing session</Button>
  {#if !candidates.length}<p>Open an agent in this checkout to link it here. Linked sessions remain separate from isolated tasks and their merge controls.</p>{/if}
</section>
<style>
 section{display:grid;gap:var(--sp-5)}h4{margin:0;font-size:var(--fs-sm);font-weight:500}p,small{margin:0;color:var(--text-faint);font-size:var(--fs-xs);line-height:1.6}.linked{display:flex;align-items:center;gap:var(--sp-5);flex-wrap:wrap;padding:var(--sp-6);border:1px solid var(--border-soft);border-radius:var(--r-md)}.linked>div{flex:1;min-width:0}.linked strong,.linked span,.linked small{display:block;overflow-wrap:anywhere}.linked strong{font-size:var(--fs-sm)}.linked span{font-size:var(--fs-xs);color:var(--text-dim)}label{display:grid;gap:var(--sp-3);font-size:var(--fs-xs);color:var(--text-dim)}label :global(.select-control){width:100%;min-width:0}
</style>

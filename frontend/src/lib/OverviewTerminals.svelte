<script lang="ts">
 import {inbox} from './inbox.svelte';
 import {inProject} from './project.svelte';
 import {agentName} from './agents';
 import {base} from './format';
 import {jumpUnlinkedTerminal,type UnlinkedTerminal} from './api/terminal-thumbnail';
 import {errText} from './api/rpc';
 import {terminals} from './terminals.svelte';
 import {go} from './keys/global';
 import TerminalThumbnail from './TerminalThumbnail.svelte';
 import AgentIcon from './ui/AgentIcon.svelte';
 import Button from './ui/Button.svelte';
 import Notice from './ui/Notice.svelte';
 import ReadFailure from './ui/ReadFailure.svelte';
 let {previews=true,paused=false,mode='list'}:{previews?:boolean;paused?:boolean;mode?:string}=$props();
 const targets=$derived(inbox.terminals.filter(t=>inProject(t.project)));
 let opening=$state(''),error=$state('');
 const title=(t:UnlinkedTerminal)=>`${agentName(t.agent)} terminal ${t.pane.id}`;
 async function open(t:UnlinkedTerminal){
  if(opening)return;opening=t.id;error='';
  try{await jumpUnlinkedTerminal(t.id);await terminals.workspace();go('terminals')}
  catch(e){error=errText(e)}finally{opening=''}
 }
</script>
{#if targets.length||inbox.terminalError}
 <section class="unlinked" aria-label="Terminals without a conversation link">

  {#if inbox.terminalError}<ReadFailure what="terminal screens" error={inbox.terminalError} retry={()=>inbox.refresh()} retained={targets.length>0}/>{/if}
  {#if error}<Notice>{error}</Notice>{/if}
  <ul class="terminal-grid" class:list={mode==='list'}>
   {#each targets as target (target.id)}
    <li><div class="identity"><div class="agent-heading"><AgentIcon agent={target.agent} framed/><h4>{agentName(target.agent)}</h4></div><span class="physical">Running terminal</span><h4 class="terminal-title">{title(target)}</h4><span class="project" title={target.project}>{base(target.project)||'Project unknown'}</span><p class="hint">Conversation link unavailable. Opens this exact terminal.</p></div>
     {#if previews}<TerminalThumbnail presentation="overview" agent={target.agent} target={target.id} title={title(target)} enabled={!inbox.terminalError} {paused} large={false} onopen={()=>open(target)}/>
     {:else}<Button size="sm" disabled={!!opening} onclick={()=>open(target)}>{opening===target.id?'Opening…':'Open terminal'}</Button>{/if}
    </li>
   {/each}
  </ul>
 </section>
{/if}
<style>
 .unlinked{margin-top:var(--sp-5);container-type:inline-size}.terminal-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,calc(480px * var(--ui-scale))),1fr));gap:var(--sp-5);list-style:none;padding:0;margin:0}.terminal-grid.list{grid-template-columns:repeat(auto-fit,minmax(min(100%,960px),1fr))}.terminal-grid>li{min-width:0;padding:var(--sp-8);border:1px solid var(--control-border);border-radius:var(--sp-8);background:var(--control-surface)}.identity{display:flex;align-items:start;gap:var(--sp-5);flex-direction:column;margin-bottom:var(--sp-5);min-width:0}.agent-heading{display:flex;align-items:center;gap:var(--sp-5)}.agent-heading :global(.agent-icon){width:calc(44px * var(--ui-scale));height:calc(44px * var(--ui-scale))}h4{font-size:var(--fs-prose);font-weight:550;margin:0}.physical{font-size:var(--fs-xs);color:var(--ok);padding:var(--sp-2) var(--sp-4);border:1px solid var(--border-soft);border-radius:var(--r-pill)}.terminal-title{font-size:var(--fs-sm);font-weight:500}.project{font-size:var(--fs-xs);color:var(--text-dim);overflow-wrap:anywhere;border:1px solid var(--control-border);border-radius:var(--r-md);padding:var(--sp-3) var(--sp-5)}.hint{font-size:var(--fs-xs);color:var(--text-dim);line-height:1.6;margin:var(--sp-4) 0 0}
 @container(min-width:680px){.list>li{display:grid;grid-template-columns:max(24%,calc(170px * var(--ui-scale))) minmax(0,1fr);gap:var(--sp-6)}.list .identity{border-right:1px solid var(--border-soft);padding-right:var(--sp-5);margin:0}}
</style>

<script lang="ts">
 import {onMount,tick} from 'svelte';
 import {terminals} from './terminals.svelte';
 import {inbox} from './inbox.svelte';
 import {service,errText} from './api/rpc';
 import ContextGauge from './ContextGauge.svelte';
 import Dialog from './ui/Dialog.svelte';
 import ReadFailure from './ui/ReadFailure.svelte';
 import Placeholder from './ui/Placeholder.svelte';
 import Button from './ui/Button.svelte';
 import {nav} from './nav.svelte';
 import {agentName} from './agents';
 const terminal=service('TerminalService');
 let target=$state<{agent:string;session:string;pane:string;pid?:number}|null>(null),error=$state(''),now=$state(Date.now());
 const matches=$derived(target ? inbox.all.filter(i=>target!.session ? i.agent===target!.agent&&i.session===target!.session : target!.pane ? i.agent===target!.agent&&i.pane?.id===target!.pane&&!!i.pane?.socket : !!target!.pid&&i.pid===target!.pid&&i.agent===target!.agent) : []);
 let loaded=$state(false);
 let refreshNow:()=>Promise<void>=async()=>{};
 function close(){nav.terminalContext=false;terminals.focusActive()}
 const current=$derived(matches.length===1?matches[0]:undefined);
 let generation=0;
 $effect(()=>{void terminals.tabs.find(t=>t.id===terminals.active)?.status;generation++;target=null;error='';loaded=false;});
 onMount(()=>{
  let stopped=false,reading=false;
  // Own Escape before the dialog's deferred autofocus, including when focus
  // is still on main or inside xterm. Closing always returns to the terminal.
  const escape=(event:KeyboardEvent)=>{if(event.key==='Escape'){event.preventDefault();event.stopImmediatePropagation();close();}};
  window.addEventListener('keydown',escape,true);
  async function refresh(){if(reading)return;reading=true;const active=terminals.active,mine=generation;now=Date.now();try{
   if(terminals.tabs.find(t=>t.id===active)?.status!=='running'){target=null;error='';return;}
   const context=await terminals.context();let pid:number|undefined;
   if(context?.agent&&context.tab){const tabs=await terminal<{id:string;pid:number}[]>('List');pid=tabs?.find(t=>t.id===context.tab)?.pid;}
   if(!stopped&&active===terminals.active&&mine===generation){target=context?.agent?{...context,pid}:null;error='';}
  }catch(e){if(!stopped&&active===terminals.active&&mine===generation){target=null;error=errText(e);}}finally{reading=false;if(!stopped&&active===terminals.active&&mine===generation)loaded=true;}}
  refreshNow=refresh;
  // Let the active-tab reset effect finish before taking its generation.
  void tick().then(()=>{if(!stopped)void refresh()});const timer=setInterval(refresh,3000);return()=>{stopped=true;clearInterval(timer);window.removeEventListener('keydown',escape,true);};
 });
</script>
<Dialog title="Active terminal context" onclose={close} restoreFocus={false}>
 <div class="terminal-context">
  {#if error}<ReadFailure what="active terminal context" {error} retry={()=>refreshNow()}/>
  {:else if !loaded}<Placeholder>Identifying the active session…</Placeholder>
  {:else if target}
   <p>{agentName(target.agent)} · {target.session || (target.pane ? `pane ${target.pane}` : 'direct terminal')}</p>
   {#if inbox.error}<ReadFailure what="session observations" error={inbox.error} retry={()=>inbox.refresh()} retained={!!current?.context}/>{/if}
   <ContextGauge expanded agent={target.agent} {now} value={current?.context ? {...current.context,stale:current.context.stale||!!inbox.error} : {at:'',stale:false,reason:inbox.error || 'This terminal has no uniquely matched live session with a context reading.'}}/>
  {:else}<Placeholder>Focus a terminal pane running an agent to inspect its context.</Placeholder>{/if}
  <Button onclick={close}>Back to terminal</Button>
 </div>
</Dialog>
<style>.terminal-context{display:grid;gap:var(--sp-5);justify-items:start;font-size:var(--fs-sm);color:var(--text-dim);min-width:0;overflow-wrap:anywhere}.terminal-context p{margin:0}</style>

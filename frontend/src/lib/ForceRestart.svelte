<script lang="ts">
  import {tick} from 'svelte';
  import {service,errText} from './api/rpc';
  import {hasRestartBlockers} from './restart-blockers.svelte';
  import {terminals} from './terminals.svelte';
  import Button from './ui/Button.svelte';
  import Notice from './ui/Notice.svelte';
  let {onrestart,onprepare=()=>{},onbusy=()=>{},disabled=false}:{onrestart:()=>Promise<unknown>;onprepare?:()=>void;onbusy?:(busy:boolean)=>void;disabled?:boolean}=$props();
  interface RestartTerminal {id:string;title:string;dir:string;pid:number;started:string}
  const T=service('TerminalService');
  let open=$state(false),pending=$state(false),loaded=$state(false),error=$state('');
  let targets=$state<RestartTerminal[]>([]);
  let host:HTMLDivElement|undefined=$state();
  let panel:HTMLElement|undefined=$state();
  const blocked=$derived(hasRestartBlockers());
  async function review(){
    if(pending)return;
    onprepare();open=true;loaded=false;error='';pending=true;onbusy(true);
    try{const result=await T<RestartTerminal[]>('RestartTerminals');if(!Array.isArray(result))throw Error('The open terminal list could not be read.');targets=result;loaded=true;}
    catch(e){error=errText(e);}
    finally{pending=false;onbusy(false);await tick();panel?.focus();}
  }
  async function cancel(){open=false;await tick();host?.querySelector<HTMLButtonElement>('button')?.focus();}
  async function confirm(){
    if(pending||disabled||!loaded)return;
    if(hasRestartBlockers()){error='Review your unsaved work before closing terminals and restarting.';return;}
    pending=true;onbusy(true);error='';
    try{
      await T('CloseRestartTerminals',targets,true);
      for(const target of targets)terminals.forgetClosed(target.id);
      targets=[];
      if(hasRestartBlockers())throw Error('Terminals closed. New unsaved work needs review before restarting.');
      await onrestart();
      open=false;
    }catch(e){error=errText(e);loaded=false;}
    finally{pending=false;onbusy(false);}
  }
</script>
<div bind:this={host}>
{#if !open}<Button variant="ghost" {disabled} onclick={review}>Force restart…</Button>
{:else}
  <section class="force-review" aria-label="Force restart confirmation" tabindex="-1" bind:this={panel} aria-busy={pending}>
    <h3>Close separate terminals and restart?</h3>
    <p>Commands running in these tabs will stop. The tabs will also be removed from workspace recovery. Your tmux workspace and its agents keep running.</p>
    {#if loaded && targets.length}<ul>{#each targets as target (target.id)}<li><strong>{target.title}</strong><span>Process {target.pid}</span><code>{target.dir}</code></li>{/each}</ul>
    {:else if loaded}<p>No separate terminal tabs are open. Restart will still check for running jobs and unsaved work.</p>{/if}
    {#if pending}<p role="status">{loaded?'Closing terminals and preparing restart…':'Reading open terminals…'}</p>{/if}
    {#if blocked}<Notice kind="warn">Review your unsaved work before continuing.</Notice>{/if}
    {#if error}<Notice>{error}</Notice>{/if}
    <div class="actions"><Button onclick={cancel} disabled={pending}>Cancel force restart</Button>{#if !loaded}<Button onclick={review} disabled={pending}>Refresh terminal list</Button>{:else}<Button variant="primary" onclick={confirm} disabled={pending||disabled||blocked}>{targets.length?`Close ${targets.length} ${targets.length===1?'terminal':'terminals'} & restart`:'Restart now'}</Button>{/if}</div>
  </section>
{/if}
</div>
<style>
 .force-review{display:grid;gap:var(--sp-6);padding:var(--sp-8);border:1px solid var(--warn);border-radius:var(--r-lg);background:var(--warn-soft);min-width:0}.force-review:focus-visible{outline:2px solid var(--accent);outline-offset:3px}h3{margin:0;font-size:var(--fs-prose)}p{margin:0;color:var(--text-dim);font-size:var(--fs-sm);line-height:1.6}ul{list-style:none;padding:0;margin:0;display:grid;gap:var(--sp-4)}li{display:flex;flex-wrap:wrap;gap:var(--sp-4) var(--sp-8);padding:var(--sp-5);background:var(--surface-panel);border-radius:var(--r-md);font-size:var(--fs-sm)}li span{color:var(--text-dim)}code{flex-basis:100%;overflow-wrap:anywhere;font-size:var(--fs-xs);color:var(--text-dim)}.actions{display:flex;flex-wrap:wrap;gap:var(--sp-4)}
</style>

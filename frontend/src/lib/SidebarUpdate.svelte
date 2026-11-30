<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { updates } from './updates.svelte';
  import { runningBuild, updateAction, updateBusy } from './api/update';
  import { nav } from './nav.svelte';
  import BuildUpdatesFrame from './BuildUpdatesFrame.svelte';
  import BuildSourceCard from './BuildSourceCard.svelte';
  import {go} from './keys/global';
  import Icon from './ui/Icon.svelte';
  let { compact = false, onclick }: { compact?: boolean; onclick: () => void } = $props();
  let forceBusy=$state(false);
  let open=$state(false),frame:HTMLDivElement|undefined=$state(),restoreFocus=$state(true);
  onMount(() => updates.connect());
  const action = $derived(updates.status ? updateAction(updates.status) : '');
  const version = $derived(updates.status ? runningBuild(updates.status) : 'Version unavailable');
  const busy=$derived(!!updates.request||updateBusy(updates.status?.phase));
  async function show(check=false){
    restoreFocus=true;open=true;await tick();if(open&&frame?.isConnected)frame.showPopover();
    if(check&&!busy)void updates.act('Check');
  }
  function navigate(){restoreFocus=false;open=false;}
  function rebuild(){navigate();nav.rebuild=true;}
</script>

<div class="update-footer" class:compact>
  <div class="version-row">
    <button class="version" onclick={()=>show()} class:available={!!action} aria-label={`${action ? action + '. ' : ''}Running ${version}. Build and updates`} aria-haspopup="dialog" aria-expanded={open}>
      {#if compact}
        <Icon name="rebuild" framed />
        {#if action}<span class="indicator" aria-hidden="true"></span>{/if}
        <span class="rail-label">Build &amp; updates<small>Running {version}</small>{#if action}<small>{action}</small>{/if}</span>
      {:else}
        {#if action}<span class="action">{action}</span>{/if}
        <small>{updates.status ? `Running ${version}` : 'Version unavailable'}</small>
      {/if}
    </button>
    {#if !compact}<button class="check" onclick={()=>show(!busy)} aria-label={busy?'View update progress':'Check for updates'} title={busy?'View update progress':'Check for updates'}><Icon name="rebuild"/></button>{/if}
  </div>
</div>
{#if open}
 <div class="update-layer" popover="manual" bind:this={frame} data-build-updates>
  <BuildUpdatesFrame onbusy={value=>forceBusy=value} {restoreFocus} onclose={()=>open=false} onNavigate={navigate}>
   <BuildSourceCard busy={busy||forceBusy} onbuild={rebuild} onsettings={()=>{navigate();nav.settingsGroup='Build & updates';go('settings');}}/>
  </BuildUpdatesFrame>
 </div>
{/if}

<style>
  .update-footer { border-top:1px solid var(--border-soft);margin-top:var(--sp-3);padding-top:var(--sp-3); }
  .version-row{display:flex;align-items:center;gap:var(--sp-1)}
  .version { display:grid;gap:var(--sp-2);min-width:0;flex:1;padding:var(--sp-4);background:none;border:0;border-radius:var(--r-md);text-align:left;color:var(--text-dim);font:var(--fs-xs)/1.5 var(--font);cursor:pointer; }
  .version:hover,.check:hover { background:var(--bg-hover); }
  button:focus-visible { outline:2px solid var(--accent);outline-offset:-2px; }
  .check{display:flex;align-items:center;justify-content:center;min-width:var(--control-h);min-height:var(--control-h);border:0;border-radius:var(--r-md);background:none;color:var(--text-dim);cursor:pointer}
  .action { color:var(--accent);overflow-wrap:anywhere; }
  small { display:block;font:var(--fs-2xs)/1.6 var(--mono);color:var(--text-dim);overflow-wrap:anywhere; }
  .compact { border:0;padding:0;margin:0; }
  .compact .version { position:relative;display:flex;justify-content:center;padding:var(--sp-3) 0;min-height:var(--control-h); }
  .indicator { position:absolute;right:var(--sp-2);top:var(--sp-2);width:var(--sp-3);height:var(--sp-3);border-radius:50%;background:var(--accent); }
  .rail-label { display:none;position:absolute;left:100%;bottom:0;z-index:30;min-width:calc(180px * var(--ui-scale));max-width:calc(260px * var(--ui-scale));padding:var(--sp-5);background:var(--bg-raised);border:1px solid var(--border);border-radius:var(--r-md);box-shadow:var(--shadow-control);color:var(--text); }
  .compact .version:focus .rail-label,.compact .version:hover .rail-label { display:block; }
  .update-layer{inset:0;margin:0;padding:0;width:100vw;height:100dvh;max-width:none;max-height:none;background:transparent;border:0;color:inherit;overflow:visible}
</style>

<script lang="ts">
 import type {Snippet} from 'svelte';
 import Dialog from './ui/Dialog.svelte';
 import ControlHeader from './ui/ControlHeader.svelte';
 import Button from './ui/Button.svelte';
 import {updates} from './updates.svelte';
 import {updateBusy} from './api/update';
 import About from './About.svelte';
 import ReleaseDetails from './ReleaseDetails.svelte';
 let {children,buildActive=false,busy=false,restoreFocus=true,onclose,onNavigate=onclose,onbusy=(_:boolean)=>{}}:{children:Snippet;buildActive?:boolean;busy?:boolean;restoreFocus?:boolean;onclose:()=>void;onNavigate?:()=>void;onbusy?:(busy:boolean)=>void}=$props();
 let forceBusy=$state(false);
 const locked=$derived(busy||forceBusy);
 const releaseBusy=$derived(!!updates.request||updateBusy(updates.status?.phase));
</script>
{#snippet heading()}<div class="masthead control-center"><ControlHeader title="Build & updates" section="System / Builds & updates" description="Keep Hivemind up to date, and build it from source when you work on it."/><Button size="sm" variant="ghost" disabled={locked} onclick={onclose} aria-label="Close build and updates">Close</Button></div>{/snippet}
<Dialog title={buildActive?'Rebuild & reload':'Build & updates'} workspace {heading} busy={locked} {restoreFocus} {onclose}>
 <div class="build-dashboard control-center">
  <div class="columns">
   <div class="primary">
    {#snippet release()}<fieldset disabled={busy} aria-label="Release updates"><About embedded showBlockers={!buildActive} {onNavigate} onbusy={value=>{forceBusy=value;onbusy(value);}}/></fieldset>{/snippet}
    {#snippet local()}<fieldset disabled={releaseBusy||forceBusy} aria-label="Local build">{@render children()}</fieldset>{/snippet}
    {#if buildActive}{@render local()}{@render release()}{:else}{@render release()}{@render local()}{/if}
   </div>
   <ReleaseDetails {onNavigate} busy={locked}/>
  </div>
 </div>
</Dialog>
<style>
 .masthead{display:flex;align-items:start;width:100%;gap:var(--sp-5)}.masthead :global(.control-header){flex:1;overflow:hidden}.build-dashboard{--surface-primary:var(--control-selection);--accent-fill:var(--control-accent);--on-accent:var(--text);min-width:0}.columns{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,30%);gap:var(--sp-10);align-items:start}.primary{display:grid;gap:var(--sp-10);min-width:0}fieldset{margin:0;padding:0;border:0;min-width:0}@container build-dashboard (max-width:1000px){.columns{grid-template-columns:minmax(0,1fr)}}@container build-dashboard (max-width:650px){.masthead{flex-direction:column-reverse;align-items:stretch;gap:var(--sp-3)}.masthead :global(.btn){align-self:flex-end}.masthead :global(.control-header){width:100%}.masthead :global(.control-header h1){font-size:var(--fs-display)}}@media(max-width:600px){.masthead{flex-wrap:wrap}}
</style>

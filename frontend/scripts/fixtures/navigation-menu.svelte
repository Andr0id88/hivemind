<script lang="ts">
 import {onMount} from 'svelte';
 import NavigationMenu from '../../src/lib/NavigationMenu.svelte';
 import KeyHints from '../../src/lib/KeyHints.svelte';
 import NewTerminal from '../../src/lib/NewTerminal.svelte';
 import ImagePreview from '../../src/lib/ImagePreview.svelte';
 import Palette from '../../src/lib/Palette.svelte';
 import {nav} from '../../src/lib/nav.svelte';
 import {keys} from '../../src/lib/keys/keys.svelte';
 import {commands} from '../../src/lib/keys/commands.svelte';
 import {registerGlobal} from '../../src/lib/keys/global';
 import {VIEWS} from '../../src/lib/viewlist';
 let ready=$state(false),rejectMemory=$state(false);
 onMount(()=>{nav.view='hive';const unregister=registerGlobal(),memory=commands.get('go.brain')!;const restore=commands.add({...memory,run:ctx=>{if(rejectMemory)throw new Error('Fixture Knowledge destination unavailable');return memory.run(ctx);}});void keys.load().then(()=>ready=true);return()=>{restore();unregister();};});
 $effect(()=>{keys.modal=nav.navigationMenu||nav.newTerminal||nav.palette||nav.preview;});
</script>
<svelte:window onkeydown={keys.handle}/>
<main tabindex="-1">
 <h1>{VIEWS.find(v=>v.id===nav.view)?.name??'Settings'}</h1><output aria-label="Fixture ready">{String(ready)}</output>
 <label>Work draft<input aria-label="Work draft" value="Retained draft"/></label>
 <div class="xterm"><textarea aria-label="Terminal input fixture" rows="2"></textarea></div>
 <button onclick={()=>commands.get('navigation.menu')?.run({list:null})}>Navigate from command</button>
 <button onclick={()=>rejectMemory=!rejectMemory}>Fixture toggle failed destination</button>
 <output aria-label="Preview opened">{String(nav.preview)}</output>
 {#if nav.note}<span role="status">{nav.note}</span>{/if}
</main>
<NavigationMenu/><ImagePreview/><KeyHints/><NewTerminal/><Palette now={Date.now()}/>
<style>main{padding:var(--sp-6);display:grid;gap:var(--sp-4);min-width:0}input,textarea{max-width:100%;box-sizing:border-box}label{display:grid;gap:var(--sp-3)}</style>

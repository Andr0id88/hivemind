<script lang="ts">
 import {onMount} from 'svelte';
 import Knowledge from '../../src/views/Knowledge.svelte';
 import {nav} from '../../src/lib/nav.svelte';
 import {keys} from '../../src/lib/keys/keys.svelte';
 import {registerGlobal,go} from '../../src/lib/keys/global';
 let ready=$state(false);
 onMount(()=>{nav.view='brain';nav.knowledgeTab='memories';const off=registerGlobal();void keys.load().then(()=>ready=true);return off;});
</script>
<svelte:window onkeydown={keys.handle}/>
<main tabindex="-1"><Knowledge now={Date.parse('2026-11-04T12:00:00Z')}/></main>
<div class="fixture-controls"><output aria-label="Fixture ready">{String(ready)}</output><button onclick={()=>{nav.configTab='source';go('config');}}>Fixture source deep link</button><button onclick={()=>{nav.brainNote='latest.md';go('brain');}}>Fixture note deep link</button></div>
<style>main{height:100dvh;display:flex;min-width:0}.fixture-controls{position:fixed;bottom:0;right:0;background:var(--bg);opacity:.25;font-size:9px}.fixture-controls button{font-size:9px}</style>

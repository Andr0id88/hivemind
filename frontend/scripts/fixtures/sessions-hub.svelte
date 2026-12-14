<script lang="ts">
 import {onMount} from 'svelte';
 import Sessions from '../../src/views/Sessions.svelte';
 import {project} from '../../src/lib/project.svelte';
 import {nav,openSession} from '../../src/lib/nav.svelte';
 import {keys} from '../../src/lib/keys/keys.svelte';
 import {registerGlobal,go} from '../../src/lib/keys/global';
 let ready=$state(false);
 onMount(()=>{go('sessions');const off=registerGlobal();void keys.load().then(()=>ready=true);return off;});
</script>
<svelte:window onkeydown={keys.handle}/>
<main tabindex="-1"><Sessions now={Date.parse('2026-11-04T12:00:00Z')}/></main>
<div class="fixture-controls"><output aria-label="Fixture ready">{String(ready)}</output><button onclick={()=>go('commands')}>Fixture activity shortcut</button><button onclick={()=>project.dir="/fixture/other"}>Fixture change project</button><button onclick={()=>openSession('claude','one')}>Fixture session link</button></div>
<style>main{height:100dvh;display:flex;min-width:0;container:workspace / inline-size}.fixture-controls{position:fixed;bottom:0;right:0;background:var(--bg);opacity:.25;font-size:9px}.fixture-controls button{font-size:9px}</style>

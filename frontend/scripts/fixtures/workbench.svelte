<script lang="ts">
 import {onMount} from 'svelte';
 import Workspace from '../../src/views/Workspace.svelte';
 import {nav} from '../../src/lib/nav.svelte';
 import {project} from '../../src/lib/project.svelte';
 import {inbox} from '../../src/lib/inbox.svelte';
 import {fresh} from '../../src/lib/fresh.svelte';
 import {keys} from '../../src/lib/keys/keys.svelte';
 import {registerGlobal,go} from '../../src/lib/keys/global';
 const now=Date.parse('2026-11-04T14:00:00Z');let ready=$state(false);
 onMount(()=>{nav.view='hive';nav.workTab='overview';project.dir='/fixture/project';const off=registerGlobal();Promise.all([keys.load(),inbox.refresh()]).then(()=>ready=true);return off;});
</script>
<svelte:window onkeydown={keys.handle}/>
<main tabindex="-1"><Workspace {now}/></main>
<div class="fixture-controls"><output aria-label="Fixture ready">{String(ready)}</output><button onclick={()=>fresh.rev++}>Fixture refresh</button><button onclick={()=>{project.dir='';}}>Fixture all projects</button><button onclick={()=>{project.dir='/fixture/project';}}>Fixture project scope</button><button onclick={()=>{nav.workTask='other';nav.workTab='tasks';}}>Fixture task deep link</button><button onclick={()=>{nav.workTask='late';nav.workTab='tasks';}}>Fixture new task deep link</button><button onclick={()=>{nav.workBoard='held';nav.workTab='tasks';}}>Fixture board deep link</button><button onclick={()=>{nav.workTab='overview';}}>Fixture legacy overview</button><button onclick={()=>{nav.workTab='attention';}}>Fixture legacy attention</button><button onclick={()=>{nav.workTab='tasks';go('tasks');}}>Fixture legacy tasks</button><button onclick={()=>{nav.workCompose++;go('tasks');}}>Fixture task start</button></div>
<style>main{height:100dvh;display:flex;min-width:0;container-type:inline-size;container-name:workspace}.fixture-controls{position:fixed;bottom:0;right:0;background:var(--bg);opacity:.15;font-size:9px;z-index:1}.fixture-controls button{font-size:9px}</style>

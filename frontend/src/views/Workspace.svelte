<script lang="ts">
 import { tick } from 'svelte';
 import {nav} from '../lib/nav.svelte';
 import Page from '../lib/ui/Page.svelte';
 import Tabs from '../lib/ui/Tabs.svelte';
 import Button from '../lib/ui/Button.svelte';
 import Work from './Work.svelte';
 import Hive from './Hive.svelte';
 let {now}:{now:number}=$props();
 let work:Work|undefined=$state();
 let visitedTools=$state(false);
 $effect(()=>{if(nav.workTab==='tools')visitedTools=true;});
 // Keep legacy IDs, bookmarks and direct assignments useful. There is one
 // landing page now, rather than an overview in front of the task queue.
 $effect(()=>{if(['overview','attention'].includes(nav.workTab))nav.workTab='tasks';if(nav.view==='tasks'){if(nav.workTab==='tools')nav.workTab='tasks';nav.view='hive';}});
 const tabs=[{id:'tasks',label:'Tasks'},{id:'issues',label:'Issues'},{id:'review',label:'Review'},{id:'teams',label:'Teams'},{id:'tools',label:'Tools'}];
 async function start(){nav.workTab='tasks';await tick();work?.openComposer();}
</script>
<Page title="Work" compactHeader scopeInline help="Plan the work. Inspect the result. Decide what moves forward. Tasks and queue entries share one project work list. Review incoming issues in Issues and find shared reports and roles in Teams. Tools contains single runs, pipelines and council. A finished agent turn, passing checks, local integration and publication remain separate states.">
 {#snippet actions()}<Button onclick={()=>nav.workTab='issues'}>Add from issues</Button><Button variant="primary" onclick={start}>New task</Button>{/snippet}
 <Tabs label="Work sections" bind:value={nav.workTab} items={tabs}/>
 <!-- Preserve the work selection, inspector section and task draft across all
      Work sections. The child suspends its reads while Tools is active. -->
 <div class="work" hidden={nav.workTab==='tools'}><Work bind:this={work} {now} embedded /></div>
 {#if visitedTools}<div class="tools" hidden={nav.workTab!=='tools'}><Hive embedded active={nav.workTab==='tools'}/></div>{/if}
</Page>
<style>.work{min-width:0}.work[hidden],.tools[hidden]{display:none}.tools{min-width:0}</style>

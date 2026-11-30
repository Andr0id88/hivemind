<script lang="ts">
 import Brain from './Brain.svelte';
 import Config from './Config.svelte';
 import Page from '../lib/ui/Page.svelte';
 import Tabs from '../lib/ui/Tabs.svelte';
 import {nav} from '../lib/nav.svelte';
 let {now}:{now:number}=$props();
 let visitedMemories=$state(false);
 $effect(()=>{if(nav.knowledgeTab==='memories')visitedMemories=true;});
 function chooseTab(value:string){
  if(value!=='memories'&&value!=='instructions'&&value!=='skills'&&value!=='prompts')return;
  nav.knowledgeTab=value;
  nav.view=value==='memories'?'brain':'config';
  if(value!=='memories')nav.configTab=value==='prompts'?'prompts':'library';
 }
</script>
<Page compactHeader title="Knowledge" sub="What your agents remember. How they work with you." help="Memories explore the shared vault and its learning history. Instructions and Skills keep the canonical library, reviewed sync, backups and editing tools together. Prompts are reusable starting points for sessions.">
 {#snippet actions()}<Tabs label="Knowledge sections" bind:value={()=>nav.knowledgeTab,chooseTab} items={[{id:'memories',label:'Memories'},{id:'instructions',label:'Instructions'},{id:'skills',label:'Skills'},{id:'prompts',label:'Prompts'}]}/>{/snippet}
 {#if visitedMemories}<div class="memory-content" class:hidden={nav.knowledgeTab!=='memories'}><Brain {now} embedded active={nav.knowledgeTab==='memories'}/></div>{/if}
 {#if nav.knowledgeTab!=='memories'}
  <Config embedded libraryKind={nav.knowledgeTab==='skills'?'skills':'all'}/>
 {/if}
</Page>

<style>.memory-content{min-width:0}.memory-content.hidden{display:none}</style>

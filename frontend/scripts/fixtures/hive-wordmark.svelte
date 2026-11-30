<script lang="ts">
 import {onMount} from 'svelte';
 import Terminals from '../../src/views/Terminals.svelte';
 import SettingRow from '../../src/lib/SettingRow.svelte';
 import {settings} from '../../src/lib/settings.svelte';
 import {terminals} from '../../src/lib/terminals.svelte';
 import {observeInbox} from '../../src/lib/pulses';
 import {popups} from '../../src/lib/popups.svelte';
 import {startAppearance} from '../../src/lib/appearance.svelte';
 let mounted=$state(true);
 onMount(()=>{
  startAppearance();
  void settings.ready.then(()=>{
   terminals.recover([{id:'wordmark-fixture',title:'Synthetic terminal',dir:'/fixture',kind:'workspace',savedTab:'workspace'}],{active:'workspace',tabs:['workspace']});
   observeInbox([{agent:'codex',session:'fixture-a',project:'/fixture/workspace',state:'idle'},{agent:'claude',session:'fixture-b',project:'/fixture/checks',state:'idle'}]);
   Object.assign(window,{wordmarkFixture:{
    set:async(key:string,value:unknown)=>settings.set(key,value),
    pause:(enabled:boolean)=>popups.count=enabled?1:0,
    sessions:(state:string)=>observeInbox([{agent:'codex',session:'fixture-a',project:'/fixture/workspace',state}]),
    output:async(split:boolean|'sparse')=>{(window as any).fixtureSparse=split==='sparse';(window as any).fixtureSplit=split===true;await terminals.retryOutput('wordmark-fixture');},
    unmount:()=>mounted=false,
   }});
  });
  return()=>{delete (window as any).wordmarkFixture;};
 });
</script>
<main>
 <section aria-label="Background settings">{#each settings.defs as def}<SettingRow {def}/>{/each}</section>
 <div class="terminal-fixture">{#if mounted}<Terminals/>{/if}</div>
</main>
<style>main{height:100vh;width:100vw;display:flex;flex-direction:column;min-height:0}section{padding:8px 18px;background:var(--bg-panel);border-bottom:1px solid var(--border);flex:none}.terminal-fixture{display:flex;flex:1;min-height:0;position:relative;overflow:hidden}</style>

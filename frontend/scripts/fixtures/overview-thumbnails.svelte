<script lang="ts">
 import {settings} from '../../src/lib/settings.svelte';
 Object.assign(window,{thumbnailFixture:{settings}});
 import OverviewRunning from '../../src/lib/OverviewRunning.svelte';
 import {inbox,type InboxItem} from '../../src/lib/inbox.svelte';
 import {nav} from '../../src/lib/nav.svelte';
 const at=new Date().toISOString();
 let mounted=$state(true),generation=$state(0);
 const items=$derived<InboxItem[]>([
  {agent:'claude',session:`claude-${generation}`,project:'/fixture/hivemind',title:'Navigation review is ready',pid:101+generation,pane:{id:`%${1+generation}`,socket:'fixture',session:'fixture',window:'@1'},state:'permission',since:at,exact:true,why:'Waiting for approval',activity:'Reviewing the final changes',context:{tokens:84000,limit:200000,at,source:'Fixture',stale:false}},
  {agent:'codex',session:'codex-main',project:'/fixture/hivemind',title:'Add running terminal previews',pid:102,pane:{id:'%2',socket:'fixture',session:'fixture',window:'@2'},state:'working',since:at,exact:true,why:'Observed process',activity:'Checking terminal capture safeguards',plan:{done:3,total:5,current:'Verify keyboard paths'},running:[{kind:'task',label:'Browser fixtures',since:at,activity:'Testing'}]},
  {agent:'copilot',session:'copilot-main',project:'/fixture/hivemind',title:'Review a disconnected session',pid:103,pane:{id:'%3',socket:'fixture',session:'fixture',window:'@3'},state:'idle',since:at,exact:true,why:'Turn ended'},
  {agent:'claude',session:'external',project:'/fixture/other',title:'External agent without a mapped pane',pid:104,state:'working',since:at,exact:true,why:'Observed process'},
 ]);
 $effect(()=>{inbox.all=items;inbox.loaded=true;});
</script>
<main><div class="fixture-controls"><button onclick={()=>mounted=!mounted}>Toggle mounted</button><button onclick={()=>generation++}>Replace session identity</button><output aria-label="Fixture view">{nav.view}</output></div><div id="running-fixture">{#if mounted}<OverviewRunning initialMode="grid" {items} now={Date.now()}/>{/if}</div></main>
<style>main{padding:24px;max-width:1440px;margin:auto}.fixture-controls{display:flex;gap:10px;margin-bottom:20px}@media(max-width:500px){main{padding:10px}.fixture-controls{flex-wrap:wrap}}</style>

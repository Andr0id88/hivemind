<script lang="ts">
 import SidebarFigures from '../../src/lib/SidebarFigures.svelte';
 import {sidebarSelection} from '../../src/lib/sidebar-selection';
 import {neuralWire} from '../../src/lib/sidebar-neural';
 import {onMount} from 'svelte';
 import Icon from '../../src/lib/ui/Icon.svelte';
 let atmosphere=$state('live'),height=$state(1000),mounted=$state(true),selected=$state('Terminals'),effect=$state('wire');
 onMount(()=>{Object.assign(window,{neuralFixture:{set:(mode:string)=>atmosphere=mode,effect:(value:string)=>effect=value,resize:(next:number)=>height=next,unmount:()=>mounted=false,mount:()=>mounted=true}});});
</script>
<div use:sidebarSelection={{scale:1,atmosphere,effect}} class="side" style:height={`${height}px`}>
 <header>Agents</header>
  <div class="stage" data-neural-stage use:neuralWire={{scale:1,atmosphere}}>
  <div class="figure-slot">{#if mounted}<SidebarFigures {atmosphere}/>{/if}</div>
  <nav class="views">{#each ['Overview','Work','Terminals','Previews','Sessions','Knowledge'] as label}<button class="item" aria-current={selected===label?'page':undefined} onclick={()=>selected=label}><Icon name={label.toLowerCase()} framed/>{label}</button>{#if label==='Overview'}<div class="view-divider"></div>{/if}{/each}</nav>
  <div class="figure-slot">{#if mounted}<SidebarFigures companion {atmosphere}/>{/if}</div>
 </div>
 <footer>Project and actions</footer>
</div>
<div style="height:1600px"></div>
<style>
.side{position:relative;height:1000px;width:180px;display:flex;flex-direction:column;gap:2px;padding:10px;overflow:auto;box-sizing:border-box;background:var(--bg)}
header{height:200px;flex:none}footer{height:270px;flex:none}.stage{position:relative;display:grid;grid-template-rows:minmax(0,1fr) auto minmax(0,1fr);flex:1;min-height:min-content}.figure-slot{position:relative;min-height:0}nav{position:relative;z-index:1;height:330px;display:flex;flex-direction:column;flex:none}button{position:relative;flex:1;display:flex;align-items:center;gap:8px;padding-left:12px}.view-divider{border-top:1px solid var(--border-soft);margin:8px 0}
</style>

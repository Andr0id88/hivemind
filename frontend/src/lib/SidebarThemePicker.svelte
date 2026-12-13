<script lang="ts">
 import SidebarThemeArt from './SidebarThemeArt.svelte';
 import SidebarChassis from './SidebarChassis.svelte';
 import SidebarScene from './SidebarScene.svelte';
 import { sidebarMaterial, sidebarScene } from './sidebar-theme-kind';
 import leaf from '../assets/sidebar/neural-upper.png';
 let {id,value,choices,disabled=false,onchange}:{id:string;value:string;choices:{value:string;label:string}[];disabled?:boolean;onchange:(value:string)=>void}=$props();
 const descriptions:Record<string,string>={leaves:'Glass leaves · ice light',orion:'Deep black · cyan hexagons',industrial:'Machined panels · cyan edges',aurora:'Violet light · flowing ribbons',circuit:'Etched traces · illuminated core',wall:'Hex wall · cyan slots',living:'Sculpted ribs · living light',iris:'Obsidian folds · ice sockets',vault:'Hex vaults · inset light',tidal:'Smoked glass · fluid light',scale:'Titanium layers · hidden seams'};
</script>
<div {id} class="themes" role="group" aria-label="Sidebar theme">
 {#each choices as choice}
  <button type="button" {disabled} aria-pressed={value===choice.value} onclick={()=>onchange(choice.value)}>
   <span class="sample" class:scene-sample={sidebarScene(choice.value)} data-sidebar-theme={choice.value} data-sidebar-material={sidebarMaterial(choice.value) ? '' : undefined} aria-hidden="true">
    {#if choice.value==='leaves'}<img src={leaf} alt=""/>{:else if sidebarScene(choice.value)}<SidebarScene theme={choice.value} atmosphere="still" interactive={false}/>{:else}<SidebarThemeArt theme={choice.value}/>{/if}
    {#if choice.value==='industrial'}<span class="mini-chassis"><SidebarChassis theme={choice.value}/></span>{/if}
    <span class="mini-brand">HIVEMIND</span><span class="mini-agents"></span>
    <span class="mini-nav"><i></i><i></i><i class="selected"></i><i></i><i></i><i></i></span>
   </span>
   <strong>{choice.label}</strong><span class="description">{descriptions[choice.value]??''}</span>
   <span class="chosen">{value===choice.value?'Selected':'Choose theme'}</span>
  </button>
 {/each}
</div>
<style>
 .themes {
   /* Keep the wordmark legible even when compact spacing is enabled. */
   --card-min: calc(8 * var(--fs-md));
   display: grid;
   grid-template-columns: repeat(auto-fit, minmax(min(100%, max(15%, var(--card-min))), 1fr));
   gap: var(--sp-4);
   width: 100%;
 }
 @container (min-width: 1230px) {
   .themes { grid-template-columns: repeat(auto-fit, minmax(var(--card-min), 1fr)); }
 }
 button{display:flex;flex-direction:column;align-items:stretch;font:inherit;text-align:left;padding:var(--sp-3);border:1px solid var(--border-soft);border-radius:var(--r-lg);background:var(--bg-panel);color:var(--text);cursor:pointer;min-width:0}
 button:hover,button[aria-pressed="true"]{border-color:var(--accent);background:var(--bg-hover)}button:focus-visible{outline:2px solid var(--accent);outline-offset:2px}button:disabled{opacity:.55;cursor:default}
 .sample{display:block;width:100%;max-height:calc(16 * var(--fs-md));position:relative;aspect-ratio:1/2;overflow:hidden;border:1px solid var(--sidebar-theme-rim);border-radius:var(--r-md);background:var(--sidebar-shell);color:var(--sidebar-tint)}
 .mini-brand{position:absolute;top:8%;left:10%;font:var(--fs-2xs) var(--mono);letter-spacing:.12em}
 .scene-sample{isolation:isolate}
 .mini-chassis{position:absolute;inset:0;--ui-scale:.5;pointer-events:none}
 .mini-agents{position:absolute;top:18%;left:10%;width:80%;height:18%;border:1px solid var(--sidebar-theme-rim);border-radius:var(--r-sm);background:var(--sidebar-theme-soft)}
 .mini-nav{position:absolute;top:42%;left:10%;width:80%;display:grid;gap:var(--sp-3)}i{display:block;width:65%;height:var(--sp-2);background:var(--sidebar-theme-rim);border-radius:var(--r-sm)}i.selected{width:100%;height:var(--sp-4);background:var(--sidebar-theme-fill);box-shadow:var(--shadow-sidebar-choice)}
 img{position:absolute;right:0;bottom:0;height:70%;width:auto;opacity:.6}strong{display:block;font-size:var(--fs-sm);margin-top:var(--sp-3)}.description,.chosen{display:block;font-size:var(--fs-xs);line-height:1.5;color:var(--text-dim);margin-top:var(--sp-2)}.chosen{margin-top:auto;padding-top:var(--sp-2);color:var(--accent)}
</style>

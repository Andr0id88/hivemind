<script lang="ts">
 import {onMount} from 'svelte';
 import {settings} from '../../src/lib/settings.svelte';
 import {startAppearance} from '../../src/lib/appearance.svelte';
 onMount(()=>startAppearance());
 import Select from '../../src/lib/ui/Select.svelte';
 import Dialog from '../../src/lib/ui/Dialog.svelte';
 import {headlessOptions} from '../../src/lib/agents';
 let pipelineAgent = $state('claude');
 let value = $state('claude'), number = $state(2), required = $state(''), dialog = $state(false), disabled = $state(false), removed = $state(false);
 let calls = $state<string[]>([]), submissions = $state(0), theme = $state('obsidian');
 const options = $derived([{value:'claude',label:'Claude'}, {value:'offline',label:'Unavailable agent',disabled:true}, ...(!removed?[{value:'codex',label:'Codex'}]:[]), {value:'copilot',label:'GitHub Copilot'}, {value:'long',label:'/workspace/a-very-long-project-name/with-many-folders/and-a-branch-that-needs-to-wrap-without-clipping'}]);
</script>
<main>
 <h1>Themed choices</h1><p>Keyboard selection fixture. No agent or application operations.</p>
 <label>Legacy theme setting<Select aria-label="Legacy theme setting" bind:value={theme} onchange={v=>settings.set('ui.theme',v)} options={['obsidian','dark','light','one-dark','catppuccin-mocha','system'].map(value=>({value,label:value}))}/></label>
 <label>Agent<Select aria-label="Agent" bind:value options={options} {disabled} onchange={v=>calls.push(v)}/></label>
 <button onclick={()=>disabled=!disabled}>Toggle disabled</button><button onclick={()=>removed=!removed}>Toggle available choices</button>
 <label>Count<Select aria-label="Count" bind:value={number} options={[{value:1,label:'One'},{value:2,label:'Two'},{value:3,label:'Three'}]}/></label>
 <label>Action<Select aria-label="Action" value="" resetAfterChange options={[{value:'',label:'Choose an action…'},{value:'inspect',label:'Inspect'}]} onchange={v=>calls.push(v)}/></label>
 <form onsubmit={e=>{e.preventDefault();submissions++;}}><label>Required choice<Select aria-label="Required choice" bind:value={required} required options={[{value:'',label:'Choose…'},{value:'valid',label:'Valid choice'}]}/></label><button type="submit">Submit</button></form>
 <button onclick={()=>dialog=true}>Open dialog</button><button>After controls</button>
 <output data-testid="state">{JSON.stringify({value,number,type:typeof number,calls,submissions,theme})}</output>
 <div class="clipping"><label>Contained choice<Select aria-label="Contained choice" bind:value options={options}/></label></div>
 <label>Pipeline agent<Select aria-label="Pipeline agent" bind:value={pipelineAgent} options={headlessOptions()}/></label>
 <div class="spacer"></div><label>Bottom choice<Select aria-label="Bottom choice" bind:value options={options}/></label>
</main>
{#if dialog}<Dialog title="Choice dialog" onclose={()=>dialog=false}><div class="dialog-fields"><label>Dialog agent<Select aria-label="Dialog agent" bind:value options={options}/></label><button>Next dialog control</button><button onclick={()=>dialog=false}>Close dialog</button></div></Dialog>{/if}
<style>
 main {max-width:700px;margin:auto;padding:24px;display:grid;gap:12px;}label{display:grid;gap:6px;min-width:0;}h1,p{margin:0;}button{min-height:32px;}output{overflow-wrap:anywhere;}.clipping{transform:translateZ(0);overflow:hidden;height:100px;container-type:inline-size;}.spacer{height:700px;}.dialog-fields{display:grid;gap:16px;}
</style>

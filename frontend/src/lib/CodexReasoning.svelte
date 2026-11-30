<script lang="ts">
 import {untrack} from 'svelte';import {service,errText} from './api/rpc';import Select from './ui/Select.svelte';import Notice from './ui/Notice.svelte';
 const M=service('ModelService');
 type Catalog={model:string;source:string;fetchedAt:string;clientVersion:string;default:string;choices:{effort:string;description:string}[]};
 let {model,value=$bindable(''),blocked=$bindable(false),label='Codex reasoning'}:{model:string;value?:string;blocked?:boolean;label?:string}=$props();
 let catalog=$state<Catalog|null>(null),error=$state(''),loading=$state(false),generation=0;
 $effect(()=>{const selected=model;untrack(()=>{const seq=++generation;catalog=null;error='';loading=!!selected;if(!selected)return;M('Reasoning','codex',selected).then(c=>{if(seq===generation)catalog=c as Catalog;},e=>{if(seq===generation)error=errText(e);}).finally(()=>{if(seq===generation)loading=false;});});});
 $effect(()=>{blocked=!!value&&(loading||!catalog?.choices.some(c=>c.effort===value));});
 const options=$derived([{value:'',label:'Provider configured reasoning'},...(catalog?.choices??[]).map(c=>({value:c.effort,label:c.effort+(c.description?' · '+c.description:'')}))]);
</script>
<div class="reasoning"><label>{label}<Select aria-label={label} bind:value {options} disabled={loading}/></label>
 {#if !model}<p>Choose an explicit model to inspect its advertised reasoning choices.</p>{:else if error}<Notice kind="info">Reasoning choices unavailable: {error}. Leave the provider configured setting or refresh this review.</Notice>{:else if catalog}<p>Advertised by this model’s local Codex cache{catalog.fetchedAt?` (${catalog.fetchedAt})`:''}. An explicit effort pins this model and overrides its reasoning configuration for this launch. Account availability is still determined by Codex.</p>{/if}
 {#if blocked&&!loading}<Notice>Saved reasoning choice is unavailable for this model. Select provider configured reasoning or an advertised choice.</Notice>{/if}</div>
<style>.reasoning{display:grid;gap:var(--sp-3);min-width:0}label{display:grid;gap:var(--sp-2);font-size:var(--fs-sm)}p{margin:0;color:var(--text-dim);font-size:var(--fs-xs);line-height:1.6;overflow-wrap:anywhere}</style>

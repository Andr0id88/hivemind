<script lang="ts">
 import wave from '../../assets/workspace/control-wave.webp';
 import {settings} from '../settings.svelte';
 import {project} from '../project.svelte';
 import {nav} from '../nav.svelte';
 import Icon from './Icon.svelte';
 import type {Snippet} from 'svelte';
 // aside: content for the header's right side (Settings puts its search there); compact: a shorter header without the eyebrow.
 let {title,section,description,scope=false,aside,compact=false}:{title:string;section:string;description:string;scope?:boolean;aside?:Snippet;compact?:boolean}=$props();
</script>
<header class="control-header" class:compact>
 {#if settings.get<string>('ui.workspace_background','live')!=='off'}<img src={wave} alt="" aria-hidden="true"/>{/if}
 <div class="heading">{#if !compact}<div class="eyebrow"><Icon name={scope?'overview':'settings'}/>{section}</div>{/if}<h1>{title}</h1><p>{description}</p></div>
 {#if aside}<div class="aside">{@render aside()}</div>{/if}
 {#if scope}<button class="scope" onclick={()=>nav.projectPicker=true} title={project.dir||'All projects'} aria-label={`Choose project scope: ${project.dir||'All projects'}`}><Icon name="folder"/><span><small>Project scope</small><strong>{project.dir?project.dir.split('/').pop():'All projects'}</strong></span><span aria-hidden="true">⌄</span></button>{/if}
</header>
<style>
 .control-header{flex-shrink:0;position:relative;display:flex;align-items:end;justify-content:space-between;gap:var(--sp-8);min-height:calc(115px * var(--ui-scale));padding-bottom:var(--sp-6);isolation:isolate;min-width:0}
 img{position:absolute;z-index:-1;right:0;top:calc(-1 * var(--sp-10));width:65%;height:calc(170px * var(--ui-scale));object-fit:cover;object-position:right center;pointer-events:none;opacity:.75;mask-image:linear-gradient(90deg,transparent,var(--mask-opaque) 45%)}
 .heading{min-width:0}.eyebrow{display:flex;align-items:center;gap:var(--sp-5);text-transform:uppercase;letter-spacing:.1em;font-size:var(--fs-xs);font-weight:600;color:var(--accent);margin-bottom:var(--sp-4)}
 h1{font:600 var(--control-title)/1.15 var(--font);letter-spacing:-.02em;margin:0 0 var(--sp-3);color:var(--text)}p{font:var(--fs-prose)/1.5 var(--font);color:var(--text-dim);margin:0}
 .scope{display:flex;align-items:center;gap:var(--sp-6);background:var(--control-surface);border:1px solid var(--control-border);border-radius:var(--r-lg);padding:var(--sp-5) var(--sp-8);color:var(--text);text-align:left;cursor:pointer;min-width:min(100%,calc(240px * var(--ui-scale)));font:inherit}.scope>span:first-of-type{flex:1}.scope small{display:block;color:var(--text-dim);font-size:var(--fs-xs)}.scope strong{font-size:var(--fs-sm);font-weight:550}.scope:focus-visible{outline:2px solid var(--accent);outline-offset:2px}
 .compact{min-height:calc(80px * var(--ui-scale));overflow:hidden;padding-top:var(--sp-2)}.compact img{top:0}.compact img{height:calc(120px * var(--ui-scale))}.aside{flex:0 1 calc(640px * var(--ui-scale));min-width:0}
 @container workspace (max-width:800px){.control-header{flex-wrap:wrap}img{width:100%;opacity:.3}.scope{min-width:0}.aside{flex-basis:100%}}
</style>

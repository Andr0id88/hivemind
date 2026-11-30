<script lang="ts">
  import {contextView,type ContextSnapshot} from './context-window';
  import {ago,exact,human} from './format';
  let {value,agent,now,compact=false,expanded=false}:{value?:ContextSnapshot;agent:string;now:number;compact?:boolean;expanded?:boolean}=$props();
  const view=$derived(contextView(value,now));
</script>
<details class="context" class:compact class:stale={view.stale} class:high={view.high} open={expanded}>
 <summary aria-label="Context window details">
  <span>Context {#if compact&&view.bounded}{Math.round(view.pct!)}%{:else if view.known}{human(value!.tokens!)}{#if view.bounded} / {human(value!.limit!)} · {Math.round(view.pct!)}%{:else} · window unknown{/if}{:else}unavailable{/if}</span>
  {#if view.bounded}<span class="track" role="meter" aria-label="Observed context window usage" aria-valuemin="0" aria-valuemax={value!.limit} aria-valuenow={Math.min(value!.tokens!,value!.limit!)} aria-valuetext={`${exact(value!.tokens!)} of ${exact(value!.limit!)} tokens${view.stale?', stale observation':''}`}><i style:width="{Math.min(100,Math.max(0,view.pct!))}%"></i></span>{/if}
  {#if value?.error}<span class="state error">Read failed</span>{:else if view.stale}<span class="state">Last observed</span>{:else if view.high}<span class="state">High context</span>{/if}
 </summary>
 <div class="info">
  {#if compact&&view.known}<p>{human(value!.tokens!)} tokens{#if view.bounded}{' of '}{human(value!.limit!)} reported capacity{/if}.</p>{/if}
  {#if value?.error}<p role="alert">{value.error}</p>{/if}
  <p>{value?.source || 'No current context reading was reported.'}{#if value?.model} · {value.model}{/if}</p>
  {#if value?.at && !value.at.startsWith('0001-')}<p>Observed {ago(value.at,now)}{view.stale ? '; this reading may not describe the current turn.' : '.'}</p>{/if}
  {#if value?.reason}<p>{value.reason}</p>{/if}
  {#if view.high}<p>{agent==='claude'?'Claude may summarize earlier detail as context fills. The exact auto-compact threshold depends on this session’s configuration.':'Context is getting full. The provider may compact or stop at its configured limit.'} Save important decisions before continuing.</p>{/if}
  {#if agent==='claude'}<p>Claude readings describe the latest request input, including cache. Its response output is not included. An enabled statusline tap supplies this session’s reported window size.</p>{/if}
 </div>
</details>
<style>
 .error{color:var(--error)}
 .compact summary{gap:var(--sp-2)}.compact .track{width:calc(40px * var(--ui-scale))}.compact .info{padding:var(--sp-3) 0}.compact .state{font-size:var(--fs-2xs)}
 .context{min-width:0;font-size:var(--fs-xs);color:var(--text-dim)}summary{display:flex;gap:var(--sp-5);align-items:center;flex-wrap:wrap;cursor:pointer;min-height:var(--control-h-sm);list-style:none}summary:before{content:'▸';color:var(--text-faint)}.context[open]>summary:before{content:'▾'}summary>span:first-of-type{overflow-wrap:anywhere}.track{width:calc(100px * var(--ui-scale));height:calc(5px * var(--ui-scale));flex-shrink:0;background:var(--bg-hover);border-radius:var(--r-pill);overflow:hidden}.track i{display:block;height:100%;background:var(--accent)}.high .track i{background:var(--warn)}.high .state{color:var(--warn)}.stale .track i{opacity:.5}.state{font-weight:550}.info{display:grid;gap:var(--sp-2);padding:var(--sp-4) var(--sp-6);max-width:calc(680px * var(--ui-scale));overflow-wrap:anywhere}.info p{margin:0;line-height:1.5}.info [role=alert]{color:var(--error)}
</style>

<script lang="ts">
 import {onMount} from 'svelte';
 import {development,type DevelopmentSource} from './api/development';
 import {errText} from './api/rpc';
 import Button from './ui/Button.svelte';
 import Icon from './ui/Icon.svelte';
 import Notice from './ui/Notice.svelte';
 import {sourceToolsVisible} from './build-source';
 let {onbuild,onsettings,busy=false}:{onbuild:()=>void;onsettings:()=>void;busy?:boolean}=$props();
 let source=$state<DevelopmentSource|null>(null),error=$state(''),loading=$state(true);
 async function load(){loading=true;error='';try{const next=await development.source();if(!next)throw Error('Source information is unavailable.');source=next;}catch(e){error=errText(e);}finally{loading=false;}}
 onMount(()=>{void load();});
</script>
{#if sourceToolsVisible(source,error)}
<section class="build-source" aria-label="Local build source">
 <header><span class="card-icon"><Icon name="hive"/></span><div><h3>Build & reload</h3><p>Build this checkout, including its working files.</p></div></header>
 <ol aria-label="Build workflow"><li class="current"><b>1</b>Prepare</li><li><b>2</b>Build</li><li><b>3</b>Reload</li></ol>
 {#if loading}<p role="status">Reading source checkout…</p>{/if}
 {#if source}<dl><div><dt>Source</dt><dd><code>{source.resolved||'Unavailable'}</code></dd></div><div><dt>Source branch</dt><dd><strong>{source.branch||'Not verified'}</strong></dd></div><div><dt>Source revision</dt><dd><code>{source.head||'Not verified'}</code></dd></div><div><dt>Running executable</dt><dd><code>{source.executable||'Unavailable'}</code></dd></div></dl>
  <p class="working-files">{source.revisionProblem?'Working-file changes could not be verified.':source.dirty?'This checkout build includes uncommitted working files.':'No uncommitted changes detected.'}</p>
 {/if}
 {#if error||source?.problem||source?.revisionProblem}<Notice>{error||source?.problem||source?.revisionProblem}</Notice>{/if}
 <div class="actions"><Button variant="primary" onclick={onbuild} disabled={busy||loading||!!error||!!source?.problem||!source?.resolved}>Rebuild &amp; reload</Button><Button variant="ghost" disabled={busy} onclick={onsettings}>Source &amp; branch options</Button>{#if error}<Button disabled={busy} onclick={load}>Retry source</Button>{/if}</div>
</section>
{/if}
<style>
 .build-source{display:grid;gap:var(--sp-8);padding:var(--sp-10);border:1px solid var(--control-border);border-radius:var(--r-lg);background:var(--control-surface);box-shadow:var(--shadow-control);min-width:0}header{display:flex;gap:var(--sp-6);align-items:center}.card-icon{display:flex;padding:var(--sp-5);border-radius:var(--r-lg);color:var(--accent);background:var(--control-selection)}h3{margin:0 0 var(--sp-2);font-size:var(--fs-prose);font-weight:550}p{margin:0;color:var(--text-dim);font-size:var(--fs-sm);line-height:1.6}ol{display:flex;gap:var(--sp-5);list-style:none;margin:0;padding:0;flex-wrap:wrap}li{flex:1;display:flex;gap:var(--sp-6);padding:var(--sp-6);border:1px solid var(--control-border);border-radius:var(--r-lg);font-size:var(--fs-sm);color:var(--text-dim)}li.current{background:var(--control-selection);color:var(--text);border-color:var(--accent)}li b{font-weight:500}dl{margin:0;min-width:0}dl>div{display:grid;grid-template-columns:minmax(0,28%) minmax(0,1fr);gap:var(--sp-6);padding:var(--sp-5) 0;border-bottom:1px solid var(--border-soft);font-size:var(--fs-sm)}dt{color:var(--text-dim)}dd{margin:0;overflow-wrap:anywhere;min-width:0}dd code{font-size:var(--fs-xs)}.working-files{padding:var(--sp-6);border:1px solid var(--control-border);border-radius:var(--r-lg);color:var(--text)}.actions{display:flex;gap:var(--sp-5);flex-wrap:wrap}@container build-dashboard (max-width:650px){dl>div{grid-template-columns:minmax(0,1fr)}.build-source{padding:var(--sp-6)}}
</style>

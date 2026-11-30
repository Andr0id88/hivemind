<script lang="ts">
 import {onMount} from 'svelte';
 import {Browser} from '@wailsio/runtime';
 import {updates} from './updates.svelte';
 import {errText,service} from './api/rpc';
 import {nav} from './nav.svelte';
 import {go} from './keys/global';
 import Icon from './ui/Icon.svelte';
 import Button from './ui/Button.svelte';
 import Notice from './ui/Notice.svelte';
 let {onNavigate=()=>{},busy=false}:{onNavigate?:()=>void;busy?:boolean}=$props();
 let error=$state(''),copied=$state(false);
 const status=$derived(updates.status);
 onMount(()=>updates.connect());
 async function releaseNotes(){try{if(status?.url)await Browser.OpenURL(status.url);}catch(e){error=`Could not open release notes: ${errText(e)}`;}}
 async function diagnostics(){const s=status;try{await service('PasteService')('ToClipboard',`Hivemind update\nRunning: ${s?.version??'unknown'}\nLatest: ${s?.latest??'unknown'}\nInstalled: ${s?.installed??'unknown'}\nPhase: ${s?.phase??'unknown'}\nRestart pending: ${!!s?.pendingRestart}`);copied=true;}catch(e){error=`Could not copy diagnostics: ${errText(e)}`;}}
</script>
<aside class="release-details" aria-label="Release and build information">
 <section class="detail-card"><header><span class="card-icon"><Icon name="sessions"/></span><div><h3>Release information</h3><p>Latest observed stable release.</p></div></header>
  <div class="release-version"><strong>{status?.latest||'Not checked yet'}</strong>{#if status?.latest}<span>Stable</span>{/if}</div>
  <p>{status?.latest?'Read the published release notes for changes and installation details.':'Check for updates to read the latest release information.'}</p>
  {#if status?.url}<Button onclick={releaseNotes}>Read release notes ↗</Button>{/if}
 </section>
 <section class="detail-card"><header><span class="card-icon"><Icon name="settings"/></span><div><h3>Build details</h3><p>The application running now.</p></div></header>
  <dl><div><dt>Environment</dt><dd>{status?status.dev?'Local development':'Release':'Not verified'}</dd></div><div><dt>Running version</dt><dd>{status?.version||'Unknown'}</dd></div><div><dt>Revision</dt><dd title={status?.revision}>{status?.revision?.slice(0,12)||'Not recorded'}</dd></div>{#if status?.replaced?.length}<div><dt>Binaries updated</dt><dd>{status.replaced.join(', ')}</dd></div>{/if}<div><dt>Last checked</dt><dd>{status?.checkedAt?new Date(status.checkedAt).toLocaleString():'Not checked yet'}</dd></div></dl>
  <div class="actions"><Button size="sm" onclick={diagnostics}>{copied?'Copied diagnostics':'Copy diagnostics'}</Button><Button size="sm" disabled={busy} onclick={()=>{onNavigate();nav.settingsGroup='About';go('settings');}}>Open About settings</Button></div>
 </section>
 {#if error}<Notice>{error}</Notice>{/if}
</aside>
<style>
 .release-details{display:grid;gap:var(--sp-8);align-content:start;min-width:0}.detail-card{display:grid;gap:var(--sp-8);padding:var(--sp-8);border:1px solid var(--control-border);border-radius:var(--r-lg);background:var(--control-surface);box-shadow:var(--shadow-control);min-width:0}header{display:flex;align-items:center;gap:var(--sp-6)}.card-icon{padding:var(--sp-5);border-radius:var(--r-lg);background:var(--control-selection);color:var(--accent)}h3{font-size:var(--fs-prose);margin:0 0 var(--sp-2);font-weight:550}p{font-size:var(--fs-xs);color:var(--text-dim);line-height:1.6;margin:0}.release-version{display:flex;align-items:center;justify-content:space-between;gap:var(--sp-4)}.release-version strong{font:550 var(--fs-xl) var(--font);color:var(--accent);overflow-wrap:anywhere}.release-version span{border:1px solid var(--border-soft);color:var(--ok);border-radius:var(--r-pill);padding:var(--sp-2) var(--sp-5);font-size:var(--fs-xs)}dl{margin:0;font-size:var(--fs-sm)}dl>div{display:flex;justify-content:space-between;gap:var(--sp-6);border-bottom:1px solid var(--border-soft);padding:var(--sp-5) 0;flex-wrap:wrap}dt{color:var(--text-dim)}dd{margin:0;overflow-wrap:anywhere;min-width:0}.actions{display:flex;gap:var(--sp-4);flex-wrap:wrap}
</style>

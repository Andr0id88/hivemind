<script lang="ts">
  import { terminals } from './terminals.svelte';
  import { go } from './keys/global';
  import { errText } from './api/rpc';
  let { path, line = 1, dir = '', label = 'Open in editor' }: {path:string;line?:number;dir?:string;label?:string} = $props();
  let busy = $state(false), error = $state('');
  async function open() {
    if (busy) return;
    busy = true; error = '';
    try { if (await terminals.openFile(path,line,dir)) go('terminals'); }
    catch (e) { error = errText(e); }
    finally { busy = false; }
  }
</script>
<button type="button" class="open-file" disabled={busy} onclick={open} title={`${path}:${line}`} aria-label={`${label}: ${path}:${line}`}>{busy ? 'Opening…' : label}</button>
{#if error}<span class="file-error" role="alert">{error}</span>{/if}
<style>
  .open-file { font:inherit;font-size:var(--fs-sm);color:var(--accent);background:none;border:1px solid var(--border-soft);border-radius:var(--r-md);padding:var(--sp-2) var(--sp-4);cursor:pointer;overflow-wrap:anywhere;max-width:100%; }
  .open-file:focus-visible { outline:2px solid var(--accent);outline-offset:2px; }
  .open-file:disabled { cursor:wait;opacity:.7; }
  .file-error { display:block;color:var(--error);font-size:var(--fs-xs);overflow-wrap:anywhere; }
</style>

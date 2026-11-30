<script lang="ts">
  import { onMount } from 'svelte';
  import { digest, saveDigest } from './api/analytics';
  import { errText } from './api/rpc';
  import Dialog from './ui/Dialog.svelte';
  import Button from './ui/Button.svelte';
  import Notice from './ui/Notice.svelte';
  let { project = '', onclose }: {project?: string;onclose:()=>void}=$props();
  let day=$state(''),week=$state(false),text=$state(''),path=$state(''),saved=$state(''),error=$state(''),busy=$state(false);
  let generated=$state('');
  const selection=$derived(`${day}/${week}/${project}`);
  onMount(()=>{void generate();});
  async function generate(){busy=true;error='';saved='';try{text=await digest(day,week,project);generated=selection;}catch(e){error=errText(e);}finally{busy=false;}}
  async function save(){busy=true;error='';try{saved=await saveDigest(day,week,project,path);}catch(e){error=errText(e);}finally{busy=false;}}
</script>
<Dialog title="Daily digest" wide centered {busy} {onclose}>
  <p class="intro">Local Markdown with session counts, task titles, usage, detected correction counts and frequently changed files. Prompt and command text are excluded.</p>
  <div class="fields"><label>Day<input type="date" aria-label="Digest day" bind:value={day} disabled={busy}/><small>Blank means yesterday in local time.</small></label><label class="weekly"><input type="checkbox" bind:checked={week} disabled={busy}/> Seven days ending on this day</label></div>
  <p class="scope">{project ? `Repository: ${project}` : 'All repositories'}</p>
  {#if error}<Notice>{error}</Notice>{/if}
  {#if saved}<p role="status">Saved locally to <code>{saved}</code></p>{/if}
  {#if text}
    <!-- The preview is focusable so keyboard users can scroll it. -->
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <pre role="region" tabindex="0" aria-label="Digest Markdown preview">{text}</pre>
  {/if}
  {#if generated!==selection}<p class="scope">Generate the selected period before saving.</p>{/if}
  <label class="destination">Save to local file<input bind:value={path} aria-label="Digest file path" placeholder="/absolute/path/digest.md" disabled={busy} spellcheck="false"/></label>
  <p class="scope">Choose a new .md file. Existing files are preserved. API-equivalent cost uses supported Claude prices, not subscription charges.</p>
  <div class="actions"><Button onclick={generate} disabled={busy}>Generate digest</Button><Button variant="primary" onclick={save} disabled={busy||!text||!path.trim()||generated!==selection}>Save digest</Button><Button onclick={onclose} disabled={busy}>Close</Button></div>
</Dialog>
<style>
 .intro,.scope,small {color:var(--text-dim);font-size:var(--fs-sm);line-height:1.6;}
 .fields {display:flex;gap:var(--sp-6);flex-wrap:wrap;align-items:center;}
 label {display:grid;gap:var(--sp-3);font-size:var(--fs-sm);min-width:0;}
 .weekly {display:flex;align-items:center;}.weekly input {width:auto;}
 pre {white-space:pre-wrap;overflow-wrap:anywhere;max-height:40vh;overflow:auto;background:var(--bg);border:1px solid var(--border-soft);border-radius:var(--r-md);padding:var(--sp-6);font:var(--fs-sm)/1.6 var(--mono);}
 pre:focus-visible {outline:2px solid var(--accent);}
 .destination input {width:100%;min-width:0;}
 .actions {display:flex;gap:var(--sp-4);justify-content:flex-end;flex-wrap:wrap;margin-top:var(--sp-5);}
</style>

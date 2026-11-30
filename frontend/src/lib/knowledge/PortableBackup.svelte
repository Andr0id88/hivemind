<script lang="ts">
 import { tick } from 'svelte';
 import Dialog from '../ui/Dialog.svelte';
 import Button from '../ui/Button.svelte';
 import Notice from '../ui/Notice.svelte';
 import { errText } from '../api/rpc';
 import { drafts } from '../api/knowledge';
 import { previewBundleExport,saveBundleExport,previewBundleRestore,applyBundleRestore,type BundleExport,type BundleRestore,type RestoreResult } from '../api/knowledge-bundle';
 let {scope,vault='',onclose,onrestored}:{scope:string;vault?:string;onclose:()=>void;onrestored:()=>Promise<void>}=$props();
 let mode=$state<'export'|'restore'>('export'), instructions=$state(true),skills=$state(false),memory=$state(false);
 let path=$state(''),mapping=$state(''),busy=$state(false),error=$state(''),reviewed=$state(false),saved=$state('');
 let exported=$state<BundleExport|null>(null),restoring=$state<BundleRestore|null>(null),result=$state<RestoreResult|null>(null);
 let heading:HTMLHeadingElement|undefined=$state();
 const scopeLabel=$derived(scope==='global'?'Personal · all projects':scope);
 async function focusReview(){await tick();heading?.focus();}
 function reset(next:'export'|'restore'=mode){mode=next;exported=null;restoring=null;result=null;error='';saved='';reviewed=false;path='';mapping=vault;}
 async function preview(){busy=true;error='';reviewed=false;
  try {if(mode==='export'){exported=await previewBundleExport(scope,{instructions,skills,vault:memory});}else{restoring=await previewBundleRestore(path,scope,mapping.trim());}}
  catch(e){error=errText(e)}finally{busy=false;await focusReview();}
 }
 async function save(){if(!exported||!reviewed)return;busy=true;error='';try{saved=await saveBundleExport(exported.token,path.trim());}catch(e){error=errText(e);exported=null;reviewed=false;}finally{busy=false;await focusReview();}}
 async function apply(){if(!restoring||!reviewed)return;busy=true;error='';try{result=await applyBundleRestore(restoring.token);restoring=null;await onrestored();}catch(e){error=errText(e);restoring=null;reviewed=false;}finally{busy=false;await focusReview();}}
</script>
<Dialog title="Portable knowledge backup" wide centered {busy} {onclose}>
 <p class="intro">One Library scope per bundle. Personal and project knowledge use separate exports. Files stay on this machine.</p>
 <p class="scope"><strong>Selected scope</strong><span>{scopeLabel}</span></p>
 {#if error}<Notice>{error}</Notice>{/if}
 {#if saved}
  <h3 tabindex="-1" bind:this={heading}>Backup saved</h3><p role="status">Saved to <code>{saved}</code></p><p>The ZIP contains a readable manifest and ordinary files. Keep it somewhere private.</p><Button onclick={onclose}>Done</Button>
 {:else if result}
  <h3 tabindex="-1" bind:this={heading}>{result.complete?'Restore complete':'Restore stopped'}</h3>
  {#if result.error}<Notice>{result.error}</Notice>{/if}
  <p role="status">{result.applied} files restored. Sync stays paused for this scope. Use Library’s source preview to adopt restored instructions, then enable sync when ready.</p>
  <p>Full previous files and the progress journal are kept at <code>{result.journal}</code>. A stopped restore may have applied some files; inspect the journal before retrying. Recovery folders are retained until you remove them.</p>
  <Button onclick={onclose}>Done</Button>
 {:else if exported}
  <h3 tabindex="-1" bind:this={heading}>Review backup inventory</h3>
  <p>{exported.manifest.entries.length} included files · format {exported.manifest.version} · {exported.manifest.scope} scope</p>
  <p class="muted">Selected categories: {(exported.manifest.selections??[]).join(', ')}</p>
  <ul class="inventory" aria-label="Included backup files">{#each exported.manifest.entries as entry}<li><code>{entry.path}</code><span>{entry.link?`Link → ${entry.link}`:`${entry.size} bytes`}{entry.executable?' · executable':''}</span></li>{/each}</ul>
  {#if exported.manifest.omissions?.length}<details open><summary>Omitted files ({exported.manifest.omissions.length})</summary><ul>{#each exported.manifest.omissions as omission}<li><code>{omission.path}</code><p>{omission.reason}</p></li>{/each}</ul></details>{/if}
  <p class="muted">Recognized credential stores, secret patterns, unsupported links and unmappable machine paths are omitted. Arbitrary prose may still contain private information; review your selected sources before sharing. Sync preferences are recorded for reference and never enabled by restore.</p>
  <label class="check"><input type="checkbox" bind:checked={reviewed}/>I reviewed the included files and omissions</label>
  <label class="field">Save to a new local ZIP<input aria-label="Backup output path" bind:value={path} placeholder="/absolute/path/hivemind-knowledge.zip" spellcheck="false"/></label>
  <div class="actions"><Button onclick={()=>reset()}>Change selection</Button><Button variant="primary" disabled={busy||!reviewed||!path.trim()||!exported.manifest.entries.length} onclick={save}>Save backup</Button></div>
 {:else if restoring}
  <h3 tabindex="-1" bind:this={heading}>Review restore changes</h3>
  {#each restoring.warnings as warning}<p class="warning">{warning}</p>{/each}
  {#if drafts.size}<p class="warning">{drafts.size} open editor drafts remain untouched. Compare their text with restored files before saving.</p>{/if}
  <div class="changes">{#each restoring.changes as change}<details><summary><strong>{change.action}</strong> <code>{change.path}</code></summary><p>Destination: <code>{change.destination}</code></p>{#if change.link}<p>Relative link: <code>{change.link}</code></p>{:else}<div class="comparison"><div><h4>Current file</h4><pre>{change.before||(change.existed?'(Empty file)':'(File does not exist)')}</pre></div><div><h4>Restored file</h4><pre>{change.after}</pre></div></div>{/if}<p class="hash">SHA-256: {change.sha256}</p></details>{/each}</div>
  {#if restoring.omissions?.length}<details><summary>Omissions recorded in the bundle ({restoring.omissions.length})</summary><ul>{#each restoring.omissions as omission}<li><code>{omission.path}</code> · {omission.reason}</li>{/each}</ul></details>{/if}
  <label class="check"><input type="checkbox" bind:checked={reviewed}/>I reviewed these destinations and changes</label>
  <div class="actions"><Button onclick={()=>reset()}>Change mapping</Button><Button variant="primary" disabled={busy||!reviewed} onclick={apply}>Restore reviewed files</Button></div>
 {:else}
  <div class="modes" aria-label="Backup action"><Button variant={mode==='export'?'primary':'default'} onclick={()=>reset('export')}>Export knowledge</Button><Button variant={mode==='restore'?'primary':'default'} onclick={()=>reset('restore')}>Restore a backup</Button></div>
  {#if mode==='export'}
   <fieldset disabled={busy}><legend>Include in this scope</legend>
    <label class="check"><input type="checkbox" bind:checked={instructions}/>Canonical shared instructions</label>
    <label class="check"><input type="checkbox" bind:checked={skills}/>User-owned skill bundles, including supporting files</label>
    <label class="check"><input type="checkbox" bind:checked={memory} disabled={!vault}/>Memory vault Markdown and indexes</label>
   </fieldset>
   {#if vault}<p class="muted">Selected vault: <code>{vault}</code>. Non-Markdown attachments are reported as omissions.</p>{:else}<p class="muted">Configure a memory vault in Settings before including memory.</p>{/if}
   <p class="muted">Excludes native agent configuration, command approvals, conversations, caches and installer-owned skills. Credentials detected in selected text cause that file to be omitted, without rewriting its contents.</p>
  {:else}
   <label class="field">Local backup ZIP<input aria-label="Backup input path" bind:value={path} placeholder="/absolute/path/hivemind-knowledge.zip" spellcheck="false"/></label>
   <label class="field">Destination memory vault<input aria-label="Restore vault mapping" bind:value={mapping} placeholder="/absolute/path/memory-vault" spellcheck="false"/></label>
   <p class="muted">Map the vault if this bundle contains memory. Home paths map to this machine’s home; project paths map to the selected scope above. Change Library scope before opening this dialog to restore to another project.</p>
   <p class="muted">Restore previews every destination, preserves unrelated files, and keeps full recovery copies. It never adopts agent instruction targets or enables sync automatically.</p>
  {/if}
  <div class="actions"><Button variant="primary" disabled={busy||(mode==='export'?!instructions&&!skills&&!memory:!path.trim())} onclick={preview}>{busy?'Preparing preview…':mode==='export'?'Preview backup':'Preview restore'}</Button></div>
 {/if}
</Dialog>
<style>
 .intro,.muted{color:var(--text-dim)}p,code,li,summary{overflow-wrap:anywhere}.scope{display:flex;flex-direction:column;gap:var(--sp-2)}
 .modes,.actions{display:flex;flex-wrap:wrap;gap:var(--sp-4);margin-block:var(--sp-6)}.actions{justify-content:flex-end}
 fieldset{border:1px solid var(--border-soft);border-radius:var(--r-md);padding:var(--sp-6)}legend{color:var(--text-dim)}
 .check{display:flex;align-items:flex-start;gap:var(--sp-4);margin-block:var(--sp-6)}.check input{flex-shrink:0;margin-top:var(--sp-1)}
 .field{display:flex;flex-direction:column;gap:var(--sp-3);margin-block:var(--sp-6)}input:not([type=checkbox]){width:100%;min-width:0}
 .inventory{list-style:none;padding:0;max-height:30vh;overflow:auto}.inventory li{display:flex;flex-direction:column;gap:var(--sp-2);padding:var(--sp-3) 0;border-bottom:1px solid var(--border-soft)}.inventory span,.hash{font-size:var(--fs-xs);color:var(--text-faint)}
 details{border:1px solid var(--border-soft);border-radius:var(--r-md);padding:var(--sp-5);margin-block:var(--sp-4);min-width:0}summary{cursor:pointer;min-height:var(--sp-6)}
 .comparison{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:var(--sp-5)}.comparison>div{min-width:0}pre{white-space:pre-wrap;overflow-wrap:anywhere;max-height:35vh;overflow:auto;background:var(--bg-panel);padding:var(--sp-5);font:var(--fs-sm)/1.6 var(--mono)}
 .warning{border-left:2px solid var(--warn);padding-left:var(--sp-5);color:var(--text-dim)}h3:focus-visible{outline:2px solid var(--accent);outline-offset:var(--sp-2)}
 @media(max-width:760px){.comparison{grid-template-columns:minmax(0,1fr)}.modes :global(button),.actions :global(button){min-height:44px}}
</style>

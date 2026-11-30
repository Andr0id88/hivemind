<script lang="ts">
  import { history, historyVersion, reviewSave, type FileHistory, type Document, type EditReview } from "../api/knowledge";
  import { errText } from "../api/rpc";
  import Button from "../ui/Button.svelte";
  let { scope, doc, disabled = false, onrestore }: { scope:string; doc:Document; disabled?:boolean; onrestore:(text:string)=>void } = $props();
  let data=$state<FileHistory|null>(null), selected=$state<Document|null>(null), review=$state<EditReview|null>(null), error=$state(""), busy=$state(false);
  // Parent keys this component by document path. Requests never write files.
  let generation=0;
  async function load() { const mine=++generation; busy=true; error=""; try {const result=await history(scope,doc.path);if(mine===generation)data=result;}catch(e){if(mine===generation)error=errText(e);}finally{if(mine===generation)busy=false;} }
  async function choose(id:string) {const mine=++generation;busy=true;error="";selected=null;review=null;try{const version=await historyVersion(scope,doc.path,id);const diff=await reviewSave(scope,doc,version.text);if(mine===generation){selected=version;review=diff;}}catch(e){if(mine===generation)error=errText(e);}finally{if(mine===generation)busy=false;}}
</script>
<details class="history" ontoggle={e=>{if(e.currentTarget.open && !data && !busy)void load();}}>
  <summary>File history & restore</summary>
  <p>{data?.note ?? "Browse earlier file contents. Restoring opens a draft; save it to apply the change."}</p>
  {#if error}<p role="alert">{error}</p>{/if}
  <Button size="sm" disabled={busy} onclick={load}>Refresh history</Button>
  {#each data?.entries ?? [] as entry}
    <div class="version"><span>{new Date(entry.captured).toLocaleString()} · {entry.bytes} bytes</span><Button size="sm" disabled={busy || disabled} onclick={()=>choose(entry.id)}>Review version</Button></div>
  {:else}<p>{busy ? "Loading history…" : "No earlier versions are retained for this file yet."}</p>{/each}
  {#if selected && review}
    <p>Changes from the current file to this earlier version:</p>
    <pre aria-label="Restore diff">{#each review.diff.lines ?? [] as line}<span class:add={line.op === "+"} class:remove={line.op === "-"}>{line.op} {line.text}{"\n"}</span>{/each}</pre>
    <Button disabled={disabled || busy || review.diff.tooLong} onclick={()=>{onrestore(selected!.text);selected=null;review=null;}}>Use version as draft</Button>
    <p>Your current file stays unchanged until you save. Saving preserves its previous contents.</p>
  {/if}
</details>
<style>
  .history { padding: var(--sp-5) var(--sp-7); border-top: 1px solid var(--border-soft); }
  summary { cursor:pointer; min-height:var(--control-h); align-content:center; font-size:var(--fs-sm); }
  p,.version { color:var(--text-dim); font-size:var(--fs-xs); line-height:1.6; }
  .version { display:flex; flex-wrap:wrap; justify-content:space-between; gap:var(--sp-3); padding:var(--sp-3) 0; }
  pre { max-height:300px; overflow:auto; white-space:pre-wrap; overflow-wrap:anywhere; font-size:var(--fs-xs); background:var(--bg-input); padding:var(--sp-4); }
  .add {color:var(--ok)} .remove {color:var(--error)}
</style>

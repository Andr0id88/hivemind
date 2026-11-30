<script lang="ts">
  import { onMount } from "svelte";
  import { previewSessionExport, saveSessionExport, type SessionExportPreview } from "./api/overview";
  import { errText } from "./api/rpc";
  import Dialog from "./ui/Dialog.svelte";
  import Button from "./ui/Button.svelte";
  import Notice from "./ui/Notice.svelte";
  let { agent, id, onclose }: { agent: string; id: string; onclose: () => void } = $props();
  let preview = $state<SessionExportPreview | null>(null);
  let busy = $state(false), error = $state(""), path = $state(""), saved = $state(""), reviewed = $state(false);
  onMount(() => { void load(); });
  async function load() {
    busy = true; error = ""; preview = null; reviewed = false;
    try { preview = await previewSessionExport(agent, id); } catch (e) { error = errText(e); }
    finally { busy = false; }
  }
  async function save() {
    if (!preview || !reviewed || !path.trim()) return;
    busy = true; error = "";
    try { saved = await saveSessionExport(preview.token, path); } catch (e) { error = errText(e); }
    finally { busy = false; }
  }
</script>
<Dialog title="Export session" wide centered {busy} {onclose}>
  <p class="intro">Review the exact Markdown below. Highlighted spots are masked. Other sensitive text may need your review. The file stays on this machine.</p>
  {#if error}<Notice>{error}</Notice>{/if}
  {#if saved}
    <p role="status">Saved locally to <code>{saved}</code></p>
    <Button variant="primary" onclick={onclose}>Done</Button>
  {:else if preview}
    <p class="meta">{preview.masked} masked {preview.masked === 1 ? "spot" : "spots"}. Includes full available transcript text and textual tool output.</p>
    <!-- Keyboard users need to focus and scroll the long preview. -->
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <pre role="region" tabindex="0" aria-label="Masked Markdown preview">{#each preview.markdown.split("[MASKED]") as part, i}{#if i > 0}<mark>[MASKED]</mark>{/if}{part}{/each}</pre>
    <label class="review"><input type="checkbox" bind:checked={reviewed} />I reviewed the masked preview</label>
    <label class="destination">Save to local file<input aria-label="Export file path" placeholder="/absolute/path/session-export.md" bind:value={path} spellcheck="false" /></label>
    <p class="meta">Choose a new .md file. Existing files are preserved.</p>
    <div class="actions"><Button onclick={onclose}>Cancel</Button><Button variant="primary" disabled={busy || !reviewed || !path.trim()} onclick={save}>Save Markdown</Button></div>
  {:else if busy}<p role="status">Preparing masked preview…</p>
  {:else}<Button onclick={load}>Retry preview</Button>{/if}
</Dialog>
<style>
  p { overflow-wrap:anywhere; }
  .intro { margin-top:0; color:var(--text-dim); }
  .meta { color:var(--text-faint); font-size:var(--fs-xs); }
  pre { max-height:45vh; overflow:auto; white-space:pre-wrap; overflow-wrap:anywhere; background:var(--bg-panel); border:1px solid var(--border-soft); border-radius:var(--r-md); padding:var(--sp-6); font:var(--fs-sm)/1.6 var(--mono); }
  pre:focus-visible { outline:2px solid var(--accent); }
  mark { background:var(--accent-soft); color:var(--accent); border-radius:var(--r-sm); }
  label { display:flex; gap:var(--sp-4); margin-top:var(--sp-6); }
  .review { align-items:center; }
  .review input { flex-shrink:0; }
  .destination { flex-direction:column; }
  .destination input { min-width:0; width:100%; }
  .actions { display:flex; justify-content:flex-end; gap:var(--sp-4); flex-wrap:wrap; margin-top:var(--sp-6); }
</style>

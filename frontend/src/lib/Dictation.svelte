<script lang="ts">
  import { tick } from "svelte";
  import { dictation, insertDictation } from "./dictation.svelte";
  import { errText, service } from "./api/rpc";
  import VoiceRecorder from "./VoiceRecorder.svelte";
  import Dialog from "./ui/Dialog.svelte";
  import Button from "./ui/Button.svelte";
  import Notice from "./ui/Notice.svelte";
  let recorder: VoiceRecorder | undefined = $state();
  let active = $state(false);
  let sending = $state(false);
  let error = $state("");
  let copied = $state(false);
  let review = $state(false);
  let transcriptField: HTMLTextAreaElement | undefined = $state();
  $effect(() => { if (dictation.open) { error = ""; copied = false; } });
  async function insert() {
    if (sending) return;
    sending = true; error = "";
    try { await insertDictation(); } catch(e) { error = errText(e); }
    finally { sending = false; }
  }
  function transcript(text: string) {
    dictation.text = text; copied = false;
    if (!review && dictation.target && text.trim()) void insert();
  }
  async function copy() {
    error = "";
    try { await service("PasteService")("ToClipboard", dictation.text); copied = true; }
    catch(e) { error = errText(e); }
  }
  async function discard() {
    if (active || sending) return;
    dictation.text = ""; error = ""; copied = false; review = true;
    await tick(); transcriptField?.focus();
  }
  function key(e: KeyboardEvent): boolean {
    if (e.ctrlKey && e.key === "Enter" && !e.repeat) {
      e.preventDefault(); e.stopPropagation();
      if (active) recorder?.finish();
      else if (!sending && dictation.text.trim() && dictation.target) void insert();
      return true;
    }
    return false;
  }
</script>

{#if dictation.open}
  <Dialog title="Voice typing" onclose={() => (dictation.open = false)} busy={sending} onkey={key}
    minimized={dictation.minimized} ontoggleMinimized={() => (dictation.minimized = !dictation.minimized)}>
    <p class="target">{dictation.resolving ? "Finding the current terminal…" : dictation.target ? `Insert into: ${dictation.target.label}` : "No text field selected. You can record and copy the transcript."}</p>
    <VoiceRecorder dictation compact={dictation.minimized} autoStart={!dictation.text} bind:this={recorder} onbusy={busy => (active = busy)} ontranscript={transcript} />
    {#if !dictation.minimized}
    <label class="review"><input type="checkbox" bind:checked={review} disabled={sending} />Review before inserting</label>
    {#if review || dictation.text.trim()}
    <label>Review transcript<textarea data-autofocus bind:this={transcriptField} bind:value={dictation.text} rows="5" placeholder="Your words will appear here…" spellcheck="true" disabled={sending}></textarea></label>
    {/if}
    {:else if dictation.text.trim() && !sending}<p class="hint" role="status">Transcript ready. Restore to review or insert below.</p>{/if}
    {#if error}<Notice>{error}</Notice>{/if}
    {#if !dictation.minimized || dictation.text.trim()}
    <div class="actions">
      {#if !dictation.minimized}<Button onclick={() => (dictation.open = false)} disabled={sending}>Close</Button>{/if}
        <Button onclick={discard} disabled={!dictation.text.trim() || active || sending}>Discard transcript</Button>
        <Button onclick={copy} disabled={!dictation.text.trim() || sending}>{copied ? "Copied" : "Copy text"}</Button>
        <Button variant="primary" onclick={insert} disabled={active || sending || !dictation.text.trim() || !dictation.target || dictation.resolving}>{sending ? "Inserting…" : "Insert text"}</Button>
    </div>
    {/if}
    {#if !dictation.minimized}
      <p class="hint">{review ? "Review before inserting." : "Inserts into the original prompt after transcription."} Never presses Enter.</p>
      <p class="hint">Minimize to use your terminal while recording. Restore with <strong>leader → v</strong>. <kbd>Ctrl Enter</kbd> in this panel stops recording{review ? ", then inserts on the next press" : ""}. <kbd>Esc</kbd> in this panel closes and stops audio. Closing keeps your transcript.</p>
    {/if}
  </Dialog>
{/if}

<style>
  .target { color:var(--text-dim);font-size:var(--fs-sm);line-height:1.6;overflow-wrap:anywhere; }
  label { display:grid;gap:var(--sp-4);font-size:var(--fs-sm);color:var(--text); }
  .review { display:flex;align-items:center;gap:var(--sp-4);margin-block:var(--sp-6); }
  textarea { width:100%;min-width:0;resize:vertical;font:var(--fs-prose)/1.6 var(--font); }
  .actions { display:flex;justify-content:flex-end;flex-wrap:wrap;gap:var(--sp-4);margin-top:var(--sp-7); }
  .hint { color:var(--text-faint);font-size:var(--fs-xs);line-height:1.7; }
  @media (max-width:600px) { .actions :global(.btn) { min-height:calc(44px * var(--ui-scale)); } }
</style>

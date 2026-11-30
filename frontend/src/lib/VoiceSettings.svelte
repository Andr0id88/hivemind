<script lang="ts">
  import VoiceRecorder from "./VoiceRecorder.svelte";
  let transcript = $state("");
</script>

<div class="voice-settings">
  <h4>Microphone & dictation test</h4>
  <p>Choose your Linux input device, record a sample, and listen back. Transcribe it to check that your language is recognized.</p>
  <VoiceRecorder ontranscript={text => (transcript = text)} />
  {#if transcript}<label>Test transcript<textarea readonly value={transcript} rows="4"></textarea></label>{/if}
  <p class="shortcut">To type with your voice, focus an editor or terminal and press <strong>leader → v</strong>. The default leader is <kbd>Ctrl Space</kbd>. In a terminal, recording starts in the compact view and keeps focus on your prompt. Choose Restore or use the same shortcut again for microphone options and Review before inserting. Stop recording to transcribe and insert into the original prompt. Dictation never presses Enter.</p>
</div>

<style>
  .voice-settings { padding-block:var(--sp-8); }
  h4 { font-size:var(--fs-md);margin:0 0 var(--sp-4);color:var(--text); }
  p { color:var(--text-dim);line-height:1.6; }
  label { display:grid;gap:var(--sp-4);font-size:var(--fs-sm); }
  textarea { width:100%;resize:vertical;font:var(--fs-prose)/1.6 var(--font); }
  .shortcut { border-top:1px solid var(--border-soft);padding-top:var(--sp-7);margin-top:var(--sp-8); }
</style>

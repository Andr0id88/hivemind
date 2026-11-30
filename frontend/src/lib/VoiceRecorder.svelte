<script lang="ts">
  import Select from './ui/Select.svelte';
  import { onMount, onDestroy, tick } from "svelte";
  import { settings } from "./settings.svelte";
  import { errText } from "./api/rpc";
  import { voice, type VoiceDevice, type VoiceEngine, type VoiceState } from "./api/voice";
  import Button from "./ui/Button.svelte";
  import Notice from "./ui/Notice.svelte";
  let { dictation = false, autoStart = false, compact = false, ontranscript = (_text: string) => {}, onbusy = (_busy: boolean) => {} }: {
    dictation?: boolean; autoStart?: boolean; compact?: boolean; ontranscript?: (text: string) => void; onbusy?: (busy: boolean) => void;
  } = $props();
  let devices = $state<VoiceDevice[]>([]);
  let engine = $state<VoiceEngine | null>(null);
  let status = $state<VoiceState | null>(null);
  let pending = $state(false);
  let error = $state("");
  let initialized = $state(false);
  let finishing = false;
  let poll: ReturnType<typeof setInterval> | undefined;
  let disposed = false;
  let reading = false;
  let delivered = "";
  let transcribeAfterStop = false;
  const input = $derived(settings.get("voice.input_device", ""));
  const language = $derived(settings.get("voice.language", "en"));
  // The listed languages come from the setting; any other whisper.cpp code is typed in.
  const OTHER = "__other";
  const listed = $derived(settings.def("voice.language")?.choices ?? [{ value: "auto", label: "Detect automatically" }, { value: "en", label: "English" }]);
  const languageOptions = $derived([...listed, ...(listed.some(c => c.value === language) ? [] : [{ value: language, label: `Other: ${language}` }]), { value: OTHER, label: "Other language code…" }]);
  let otherOpen = $state(false);
  let code = $state("");
  let codeError = $state("");
  let codeField: HTMLInputElement | undefined = $state();
  let languageLabel: HTMLLabelElement | undefined = $state();
  // Closing the code field returns focus to the language list it came from.
  async function closeCode() { otherOpen = false; codeError = ""; await tick(); languageLabel?.querySelector<HTMLElement>('[role="combobox"]')?.focus(); }
  async function chooseLanguage(v: string) {
    codeError = "";
    if (v !== OTHER) { otherOpen = false; await settings.set("voice.language", v); return; }
    otherOpen = true; code = listed.some(c => c.value === language) ? "" : language;
    await tick(); codeField?.focus();
  }
  async function saveCode() {
    const c = code.trim().toLowerCase();
    if (!/^[a-z]{2,3}$/.test(c)) { codeError = "Use a two- or three-letter language code, such as de."; return; }
    codeError = "";
    await settings.set("voice.language", c);
    if (!settings.errors["voice.language"]) await closeCode();
  }
  const active = $derived(pending || !!status?.recording || !!status?.transcribing || !!status?.playing);
  const selected = $derived(devices.find(d => d.id === input));
  const meterID = $props.id();
  $effect(() => onbusy(active));
  async function scan() {
    error = "";
    try {
      const [inputs, installed] = await Promise.all([voice<VoiceDevice[]>("Devices"), voice<VoiceEngine>("Engine")]);
      if (disposed) return;
      devices = inputs ?? []; engine = installed; initialized = true;
    } catch (e) { if (!disposed) error = errText(e); }
  }
  onMount(() => {
    void scan().then(() => { if (!disposed && autoStart && engine?.ready && engine.captureReady) void start(); });
    poll = setInterval(() => { void refresh(); }, 200);
  });
  onDestroy(() => {
    disposed = true; clearInterval(poll);
    if (status?.id) void voice("Clear", status.id).catch(() => {});
    onbusy(false);
  });
  async function refresh() {
    if (!status?.id || reading || disposed) return;
    const id = status.id;
    reading = true;
    try {
      const next = await voice<VoiceState>("Status", id);
      if (disposed || status?.id !== id) return;
      status = next;
      if (!next.recording && transcribeAfterStop && !finishing) {
        transcribeAfterStop = false;
        if (next.hasAudio && !next.error) await transcribe();
      }
      if (next.transcript && next.transcript !== delivered) { delivered = next.transcript; ontranscript(next.transcript); }
    } catch (e) { if (!disposed) error = errText(e); }
    finally { reading = false; }
  }
  async function start() {
    if (active || disposed) return;
    error = ""; pending = true; delivered = "";
    try {
      const next = await voice<VoiceState>("Start", input, dictation ? 120 : 8);
      if (disposed) { await voice("Clear", next.id); return; }
      status = next; transcribeAfterStop = dictation;
    } catch (e) { error = errText(e); }
    finally { if (!disposed) pending = false; }
  }
  async function stop() {
    if (!status?.id || finishing) return;
    finishing = true; error = ""; pending = true;
    const shouldTranscribe = transcribeAfterStop; transcribeAfterStop = false;
    try {
      const next = await voice<VoiceState>("Stop", status.id);
      if (disposed) return;
      status = next;
      if (shouldTranscribe && next.hasAudio && !next.error) await transcribe();
    } catch (e) { error = errText(e); }
    finally { finishing = false; if (!disposed) pending = false; }
  }
  async function transcribe() {
    if (!status?.id || disposed) return;
    error = "";
    try { await voice("Transcribe", status.id, language); if (status) status = { ...status, transcribing: true, error: "" }; }
    catch (e) { if (!disposed) error = errText(e); }
  }
  async function play() {
    if (!status?.id) return;
    error = "";
    try { await voice("Play", status.id); if (status) status = { ...status, playing: true, error: "" }; }
    catch(e) { error = errText(e); }
  }
  async function clear() {
    if (!status?.id) return;
    try { await voice("Clear", status.id); status = null; error = ""; }
    catch(e) { error = errText(e); }
  }
  export function finish() { if (status?.recording) void stop(); }
</script>

<div class="voice-recorder" class:compact>
  {#if !compact}
  <div class="fields">
    <label>Microphone
      <Select aria-label="Microphone" value={input} disabled={active} onchange={e => settings.set("voice.input_device", e)} options={[{value: "", label: "System default"}, ...(input && !selected ? [{value: input, label: "Saved microphone (unavailable)"}] : []), ...(devices).map(d => ({value: d.id, disabled: !d.available, label: String(d.name ?? '') + String(d.muted ? " · muted" : "") + String(!d.available ? " · unavailable" : "")}))]} />
    </label>
    <label bind:this={languageLabel}>Spoken language
      <Select aria-label="Spoken language" value={otherOpen ? OTHER : language} disabled={active || settings.source("voice.language") === "toml"} onchange={e => chooseLanguage(e)} options={languageOptions} />
    </label>
  </div>
  {#if otherOpen}
    <div class="code">
      <label>Language code<input bind:this={codeField} bind:value={code} maxlength="3" spellcheck="false" placeholder="de" aria-describedby="voice-code-help" onkeydown={e => { if (e.key === "Enter") { e.preventDefault(); void saveCode(); } else if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); void closeCode(); } }} /></label>
      <Button onclick={saveCode}>Use code</Button>
      <p id="voice-code-help" class="hint">Any language whisper.cpp knows, as its code: de for German, haw for Hawaiian.</p>
      {#if codeError}<p class="hint err" role="alert">{codeError}</p>{/if}
    </div>
  {/if}
  {#if selected?.muted}<Notice kind="warn">This microphone is muted in Linux. Unmute it in your system sound settings.</Notice>{/if}
  {#if settings.source("voice.language") === "toml"}<p class="hint">Language is set in config.toml.</p>{/if}
  {/if}
  <div class="level"><label for={meterID}>Input level</label><meter id={meterID} min="0" max="100" value={status?.level ?? 0}></meter><span aria-hidden="true">{status?.level ?? 0}%</span></div>
  <div role="status" class="status">
    {#if status?.recording}<span class="recording">Recording</span> · {Math.floor(status.seconds)} / {dictation ? 120 : 8} seconds
    {:else if status?.transcribing}Transcribing locally…{#if !compact} You can cancel and keep the recording.{/if}
    {:else if status?.playing}Playing your recording through the system output…
    {:else if pending}Opening microphone…
    {:else if status?.hasAudio}Recording ready · {status.seconds.toFixed(1)} seconds · microphone off
    {:else}Microphone off{/if}
  </div>
  {#if error || status?.error}<Notice>{error || status?.error}</Notice>{/if}
  {#each ["voice.input_device", "voice.language"] as key}{#if settings.errors[key]}<Notice>{settings.errors[key]}</Notice>{/if}{/each}
  {#if engine && !engine.captureReady}<Notice>Linux audio tools are missing. Install ffmpeg and pactl, then refresh.</Notice>{/if}
  {#if engine && !engine.ready}<Notice kind="warn">Local transcription needs whisper.cpp and a speech model. See Local voice typing in Hivemind's docs/agent-development.md to set them up, then refresh. Microphone testing still works.</Notice>{/if}
  <div class="actions">
    {#if status?.recording}<Button variant="primary" onclick={stop} disabled={pending}>{dictation ? "Stop & transcribe" : "Stop test"}</Button>
    {:else if status?.transcribing}<Button onclick={stop}>Cancel transcription</Button>
    {:else if status?.playing}<Button onclick={stop}>Stop playback</Button>
    {:else}<Button variant="primary" onclick={start} disabled={!initialized || !engine?.captureReady || pending || (dictation && !engine?.ready)}>{dictation ? "Record again" : "Test microphone"}</Button>{/if}
    {#if !compact}<Button onclick={scan} disabled={active}>Refresh devices</Button>{/if}
  </div>
  {#if !compact && status?.hasAudio && !status.recording}
    <div class="sample">
      <strong>Your recording</strong>
      <div class="actions">
        <Button onclick={play} disabled={active}>Play recording</Button>
        <Button onclick={transcribe} disabled={active || !engine?.ready}>Transcribe recording</Button>
        <Button onclick={clear} disabled={active}>Discard recording</Button>
      </div>
      {#if status.peak < 2}<p class="hint">Very little sound was detected. Check the selected microphone and system input volume.</p>{/if}
    </div>
  {/if}
  {#if !compact}
  <p class="hint">{dictation ? "Stop when finished to transcribe your words." : "Record up to eight seconds, then use Play recording to check the sound."} Audio stays on this computer and is discarded when you close this panel.</p>
  {#if engine?.ready}<p class="engine">Local Whisper · multilingual model · no cloud account</p>{/if}
  {/if}
</div>

<style>
  .fields { display:grid;grid-template-columns:minmax(0,2fr) minmax(0,1fr);gap:var(--sp-6); }
  label { display:grid;gap:var(--sp-3);color:var(--text);font-size:var(--fs-sm); }
  .fields :global(.select-control) { width:100%;min-width:0; }
  .level { display:flex;align-items:center;gap:var(--sp-5);margin-block:var(--sp-7); }
  meter { flex:1;min-width:0;height:var(--sp-8);accent-color:var(--accent); }
  .level span { font:var(--fs-xs) var(--mono);min-width:4ch; }
  .status { margin-block:var(--sp-6);line-height:1.6; }
  .recording { color:var(--warn);font-weight:600; }
  .actions { display:flex;flex-wrap:wrap;gap:var(--sp-4);margin-block:var(--sp-5); }
  .sample { padding:var(--sp-6);margin-block:var(--sp-7);border:1px solid var(--border);border-radius:var(--r-md);background:var(--bg-raised); }
  strong { font-size:var(--fs-sm); }
  .hint { font-size:var(--fs-sm);line-height:1.6;color:var(--text-dim); }
  .code { display:grid;grid-template-columns:minmax(0,1fr) auto;align-items:end;gap:var(--sp-3) var(--sp-6);margin-top:var(--sp-6); }
  .code .hint { grid-column:1/-1;margin:0; }
  .code .err { color:var(--error); }
  .engine { font:var(--fs-xs)/1.6 var(--mono);color:var(--text-faint); }
  .compact .level, .compact .status { margin-block:var(--sp-4); }
  @media (max-width:600px) { .fields { grid-template-columns:minmax(0,1fr); } .actions :global(.btn),.fields :global(.select-trigger) { min-height:calc(44px * var(--ui-scale)); } }
</style>

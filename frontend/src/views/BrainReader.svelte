<script lang="ts">
  import ReadFailure from "../lib/ui/ReadFailure.svelte";
  let retryRead = $state(0);
  import { onMount, tick } from "svelte";
  import { getNote, brainStatus, type NoteDetail } from "../lib/api/brain";
  import OpenFile from "../lib/OpenFile.svelte";
  import { errText } from "../lib/api/rpc";
  import { keys } from "../lib/keys/keys.svelte";
  let { path, onclose, onnotes }: { path: string; onclose: () => void; onnotes: (path: string) => void } = $props();
  let shown = $state<string | null>(null), detail = $state<NoteDetail | null>(null), error = $state("");
  let article: HTMLElement | undefined = $state(), closeButton: HTMLButtonElement | undefined = $state();
  let sequence = 0;
  let vault = $state(''), editorError = $state('');
  onMount(() => { void brainStatus().then(s => vault = s.vault, e => editorError = errText(e)); });
  $effect(() => {
    void retryRead; const p = shown ?? path, mine = ++sequence; detail = null; error = "";
    getNote(p).then(n => { if (mine === sequence) { detail = n; void tick().then(() => article?.scrollTo(0, 0)); } }, e => { if (mine === sequence) error = errText(e); });
    return () => { sequence++; };
  });
  onMount(() => { closeButton?.focus(); });
  const parts = (text: string) => text.split(/(\[\[[^\]\n]+\]\])/g);
  function target(part: string) {
    const name = part.slice(2, -2).split(/[|#]/)[0].trim().toLowerCase();
    return detail?.links?.find(l => l.name.toLowerCase() === name)?.path;
  }
  function key(e: KeyboardEvent) {
    if (keys.modal || keys.pending || e.ctrlKey || e.altKey || e.metaKey) return;
    if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); onclose(); return; }
    if (e.key === "j" || e.key === "k") { e.preventDefault(); article?.scrollBy({ top: e.key === "j" ? 70 : -70 }); }
    if (e.key === "Tab") {
      const controls = [...(article?.querySelectorAll<HTMLElement>('button:not(:disabled), a[href], [tabindex="0"]') ?? [])];
      const i = controls.indexOf(document.activeElement as HTMLElement);
      if (e.shiftKey ? i <= 0 : i === controls.length - 1) { e.preventDefault(); (e.shiftKey ? controls.at(-1) : controls[0])?.focus(); }
    }
    // Reading owns plain keys; the app's leader and chords are still available.
    e.stopPropagation();
  }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="reader-scrim" onpointerdown={(e) => { if (e.target === e.currentTarget) onclose(); }}>
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
  <div class="reader" bind:this={article} role="dialog" aria-modal="true" aria-label="Read note" tabindex="-1" onkeydown={key}>
    <header><span>From the graph</span><button bind:this={closeButton} onclick={onclose}>Back to graph <kbd>Esc</kbd></button></header>
    {#if error}<ReadFailure what="memory note" {error} retry={()=>{retryRead++;}} />
    {:else if !detail}<p role="status">Reading the note…</p>
    {:else}
      <h2>{detail.title}</h2><p class="path">{detail.path}</p>
      {#if vault}<OpenFile path={detail.path} dir={vault} />{/if}
      {#if editorError}<p role="alert">Editor unavailable: {editorError}</p>{/if}
      {#if detail.description}<p class="description">{detail.description}</p>{/if}
      <div class="note-text">{#each parts(detail.text.trimStart()) as part}{#if part.startsWith("[[") && part.endsWith("]]")}{@const to = target(part)}<button class="wiki" disabled={!to} onclick={() => { if (to) shown = to; }}>{part}</button>{:else}{part}{/if}{/each}</div>
      {#if detail.backlinks?.length}<h3>Linked from</h3><ul>{#each detail.backlinks as link}<li><button class="wiki" onclick={() => (shown = link.path)}>{link.title}</button></li>{/each}</ul>{/if}
      <footer><button onclick={() => onnotes(detail!.path)}>Open in Notes</button><span><kbd>j</kbd> <kbd>k</kbd> scroll</span></footer>
    {/if}
  </div>
</div>

<style>
  .reader-scrim { position: absolute; inset: 0; z-index: 10; background: var(--graph-scrim); display: flex; justify-content: flex-end; border-radius: inherit; overflow: hidden; }
  .reader { width: min(620px, 100%); height: 100%; overflow-y: auto; padding: var(--sp-12) var(--sp-15); background: var(--graph-panel); border-left: 1px solid var(--graph-border); color: var(--graph-text); animation: arrive 180ms ease-out; }
  header { display: flex; justify-content: space-between; align-items: center; gap: var(--sp-6); }
  header > span { color: var(--graph-muted); font: var(--fs-xs) var(--mono); text-transform: uppercase; letter-spacing: .1em; }
  h2 { margin: var(--sp-12) 0 var(--sp-5); font-size: var(--fs-display); font-weight: 550; overflow-wrap: anywhere; }
  .path { color: var(--graph-muted); font: var(--fs-xs) var(--mono); overflow-wrap: anywhere; }
  .description { line-height: 1.7; }
  .note-text { margin-top: var(--sp-12); white-space: pre-wrap; overflow-wrap: anywhere; font-size: var(--fs-sm); line-height: 1.85; }
  button { font: var(--fs-xs) var(--font); border: 1px solid var(--graph-border); border-radius: var(--r-md); padding: var(--sp-4) var(--sp-5); cursor: pointer; color: var(--graph-text); background: var(--graph-soft); border-color: var(--graph-border); }
  button:focus-visible { outline: 2px solid var(--graph-signal); }
  .wiki { all: unset; display: inline; color: var(--graph-signal); cursor: pointer; }
  .wiki:disabled { color: var(--error); text-decoration: line-through; cursor: default; }
  h3 { margin-top: var(--sp-12); font-size: var(--fs-md); }
  ul { padding-left: var(--sp-8); line-height: 1.8; }
  footer { display: flex; justify-content: space-between; gap: var(--sp-6); align-items: center; margin-top: var(--sp-12); padding-top: var(--sp-8); border-top: 1px solid var(--graph-border); }
  footer span { color: var(--graph-muted); font-size: var(--fs-xs); }
  @keyframes arrive { from { opacity: 0; transform: translateX(16px); } to { opacity: 1; transform: none; } }
  :global([data-motion="reduce"]) .reader { animation: none; }
  @media (prefers-reduced-motion: reduce) { .reader { animation: none; } }
</style>

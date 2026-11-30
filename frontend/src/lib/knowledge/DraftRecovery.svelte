<script lang="ts">
  import { tick, untrack } from "svelte";

  import { drafts, recoveryDrafts, compareRecovery, type RecoveryList, type RecoveryDraft, type RecoveryView, type Document } from "../api/knowledge";
  import { forgetRecovery, clearAllRecovery, draftKey } from "./recovery-state";
  import { errText } from "../api/rpc";
  import Button from "../ui/Button.svelte";
  let { onrestore, revision = 0 }: { revision?: number; onrestore: (draft: RecoveryDraft, base: Document) => Promise<void> } = $props();
  let data = $state<RecoveryList | null>(null), view = $state<RecoveryView | null>(null);
  let busy = $state(false), error = $state(""), clearing = $state(false), notice = $state("");
  const recovered = $derived((data?.drafts ?? []).filter(d => !drafts.has(draftKey(d.scope, d.doc.path))));
  let root = $state<HTMLElement>(), heading = $state<HTMLHeadingElement>();
  let comparisonTrigger: HTMLElement | null;
  async function focusHeading() { await tick(); heading?.focus(); }
  async function closeComparison() { view = null; await tick(); if (comparisonTrigger?.isConnected) comparisonTrigger.focus(); else heading?.focus(); }
  async function keepRecovery() { clearing = false; await tick(); root?.querySelector<HTMLButtonElement>(".clear-recovery")?.focus(); }
  async function removeDraft(d: RecoveryDraft) { await act(async () => { await forgetRecovery(d.id); if (view?.draft.id === d.id) view = null; await load(); notice = "Recovery draft discarded."; }); await focusHeading(); }
  async function clearConfirmed() { await act(async () => { await clearAllRecovery(); await load(); view = null; clearing = false; notice = "All recovery data cleared."; }); await focusHeading(); }
  async function load() { data = await recoveryDrafts(); }
  async function act(fn: () => Promise<void>) { if (busy) return; busy = true; error = ""; notice = ""; try { await fn(); } catch (e) { error = errText(e); } finally { busy = false; } }
  async function choose(d: RecoveryDraft, restore = false) {
    comparisonTrigger = document.activeElement as HTMLElement;
    await act(async () => {
      view = await compareRecovery(d.id);
      if (restore && view.current && !view.conflict && !view.error) { await onrestore(view.draft, view.draft.doc); view = null; }
    });
  }
  async function useCompared() {
    if (!view?.current || view.error) return;
    // Retain the exact displayed revision. A subsequent disk change is rejected
    // by the ordinary Save path, rather than silently rebasing the draft again.
    const shown = view;
    await act(async () => { await onrestore(shown.draft, shown.current!); view = null; });
  }
  $effect(() => { revision; untrack(() => { void act(load); }); });
</script>

{#if recovered.length || data?.warnings?.length || error || notice || drafts.size}
<section class="recovery" aria-label="Draft recovery" bind:this={root}>
  <header><div><h2 bind:this={heading} tabindex="-1">Draft recovery</h2><p>Local recovery copies last 30 days. Up to 32 drafts, 512 KiB each, within 16 MiB total. Files stay unchanged until you save.</p></div><Button class="clear-recovery" size="sm" disabled={busy} onclick={() => clearing = true}>Clear all recovery data</Button></header>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if notice}<p role="status">{notice}</p>{/if}
  {#each data?.warnings ?? [] as warning}<p class="error" role="alert">{warning}</p>{/each}
  {#if clearing}<div class="actions"><p>Remove all local recovery copies? Open editor drafts stay in this window; their next edit creates a new copy.</p><Button disabled={busy} onclick={clearConfirmed}>Confirm clear recovery</Button><Button onclick={keepRecovery}>Keep recovery data</Button></div>{/if}
  {#each recovered as d (d.id)}
    <div class="draft"><div><strong>{d.doc.path}</strong><p>{d.scope === "global" ? "Personal library" : d.scope} · {new Date(d.updated).toLocaleString()}</p></div><div class="actions"><Button disabled={busy} onclick={() => choose(d, true)}>Restore draft</Button><Button disabled={busy} onclick={() => choose(d)}>Compare</Button><Button disabled={busy} onclick={() => removeDraft(d)}>Discard recovery</Button></div></div>
  {/each}
  {#if view}
    <section class="comparison" aria-label="Compare recovered draft">
      <h3>{view.draft.doc.path}</h3>
      {#if view.error}<p role="alert" class="error">{view.error} The recovered text remains available below.</p>{:else if view.conflict}<p role="alert" class="warning">The file changed since this draft began. Compare both versions. Using recovered text opens an editable draft against the disk version shown here; it does not save or merge automatically.</p>{:else}<p>The original revision still matches the file on disk.</p>{/if}
      <div class="versions"><div><h4>Current file on disk</h4><pre>{view.current?.text ?? "Current file unavailable"}</pre></div><div><h4>Recovered draft</h4><pre>{view.draft.text}</pre></div></div>
      <details><summary>Original text when editing began</summary><pre>{view.draft.doc.text}</pre></details>
      <div class="actions"><Button disabled={busy || !view.current || !!view.error} onclick={useCompared}>Use recovered text as draft</Button><Button disabled={busy} onclick={closeComparison}>Close comparison</Button></div>
    </section>
  {/if}
</section>
{/if}
<style>
  .recovery { border:1px solid var(--border); border-radius:var(--r-lg); background:var(--surface-panel); padding:var(--sp-6); min-width:0; }
  header,.draft,.actions { display:flex; flex-wrap:wrap; align-items:center; justify-content:space-between; gap:var(--sp-4); }
  header > div,.draft > div { min-width:0; flex:1 1 260px; }
  h2 { margin:0; font-size:var(--fs-sm); }
  h2:focus-visible { outline:2px solid var(--accent); outline-offset:2px; }
  strong,h3 { overflow-wrap:anywhere; font-size:var(--fs-sm); }
  p,summary { font-size:var(--fs-xs); color:var(--text-dim); line-height:1.6; overflow-wrap:anywhere; }
  .draft { padding-block:var(--sp-5); border-top:1px solid var(--border-soft); }
  .actions { justify-content:flex-start; }
  .comparison { border-top:1px solid var(--border-soft); padding-top:var(--sp-5); }
  .versions { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(100%,300px),1fr)); gap:var(--sp-5); }
  .versions > div { min-width:0; }
  h4 { font-size:var(--fs-xs); }
  pre { max-height:360px; overflow:auto; white-space:pre-wrap; overflow-wrap:anywhere; background:var(--bg-input); color:var(--text); padding:var(--sp-5); font:var(--fs-xs)/1.7 var(--mono); }
  summary { cursor:pointer; min-height:var(--control-h); align-content:center; }
  .error { color:var(--error); } .warning { color:var(--warn); }
</style>

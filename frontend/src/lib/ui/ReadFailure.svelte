<script module lang="ts">
  import { commands } from '../keys/commands.svelte';
  import { ReadRetries } from '../read-retry';
  const retries = new ReadRetries(run => commands.add({ id: 'view.retry', title: 'Retry failed reads in this view', group: 'App', run }));
</script>

<script lang="ts">
  import { onDestroy, tick, untrack } from 'svelte';
  import { keys } from '../keys/keys.svelte';
  import { label } from '../keys/bindings';
  import { errText } from '../api/rpc';
  let { what, error, retry, retained = false }: { what: string; error: string; retry: () => void | Promise<unknown>; retained?: boolean } = $props();
  let busy = $state(false), retryError = $state(''), button: HTMLButtonElement | undefined = $state();
  const hint = $derived(label(keys.keysFor('view.retry')[0] ?? ''));
  let focusTrigger: HTMLButtonElement | undefined;
  async function restoreFocus(trigger: HTMLButtonElement | undefined) {
    await tick();
    if (trigger && !trigger.isConnected && (document.activeElement === document.body || document.activeElement === trigger)) document.querySelector<HTMLElement>('main')?.focus();
  }
  onDestroy(() => { void restoreFocus(focusTrigger); });
  async function again() {
    // Retained panels keep drafts while hidden. Their failed reads must not
    // join the current view's keyboard retry, nor run behind an inert dialog.
    if (busy || !button?.getClientRects().length || button.closest('[inert]')) return;
    const trigger = button;
    const focused = document.activeElement === trigger;
    focusTrigger = focused ? trigger : undefined;
    busy = true; retryError = '';
    try { await retry(); } catch(e) { retryError = errText(e); }
    finally {
      busy = false;
      if (focused) await restoreFocus(trigger);
    }
  }
  $effect(() => { void error; return untrack(() => retries.add(again)); });
</script>

<section class="read-failure" role="alert" aria-label="Could not load {what}">
  <div><h3>Could not load {what}</h3><p>{retryError || error}</p>{#if retained}<p>Previously loaded information is still shown and may be out of date.</p>{/if}</div>
  <button aria-label="Retry {what}" bind:this={button} disabled={busy} onclick={again}>{busy ? 'Retrying…' : 'Retry'}{#if hint}<kbd>{hint}</kbd>{/if}</button>
</section>

<style>
  .read-failure { min-width: 0; display: flex; justify-content: space-between; align-items: start; flex-wrap: wrap; gap: var(--sp-4); padding: var(--sp-6); border: 1px solid var(--error); border-radius: var(--r-md); background: var(--surface-panel); }
  .read-failure>div { flex: 1; min-width: min(100%, calc(220px * var(--ui-scale))); }
  h3 { font-size: var(--fs-md); font-weight: 500; color: var(--text); margin: 0; }
  p { font-size: var(--fs-sm); color: var(--text-dim); line-height: 1.6; margin: var(--sp-3) 0 0; overflow-wrap: anywhere; }
  button { display: flex; align-items: center; gap: var(--sp-3); padding: var(--sp-3) var(--sp-5); min-height: var(--control-h); color: var(--text); background: var(--surface-button); border: 1px solid var(--border); border-radius: var(--r-md); font: var(--fs-sm) var(--font); cursor: pointer; }
  button:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }button:disabled { cursor: default; opacity: .6; }
</style>

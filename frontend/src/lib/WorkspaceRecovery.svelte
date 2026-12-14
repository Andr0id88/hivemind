<script lang="ts">
  import { onMount, untrack } from "svelte";
  import Dialog from "./ui/Dialog.svelte";
  import Button from "./ui/Button.svelte";
  import Notice from "./ui/Notice.svelte";
  import { recovery } from "./recovery.svelte";
  import { terminals } from "./terminals.svelte";
  import { project } from "./project.svelte";
  import { nav } from "./nav.svelte";

  let selected = $state<string[]>([]);
  let initialized = false;
  $effect(() => {
    if (!recovery.open) { initialized = false; return; }
    if (!recovery.state) return;
    const available = recovery.state.items.filter(i => i.available).map(i => i.id);
    // Removing or retrying one row must never opt another session back in.
    selected = initialized ? untrack(() => selected.filter(id => available.includes(id))) : available;
    initialized = true;
  });
  async function openSettings() {
    if (!recovery.state) return;
    if (!recovery.state.decided) {
      await recovery.fresh();
      if (recovery.open) return; // Deferral failed. Keep the error visible.
    } else {
      recovery.open = false;
    }
    nav.settingsGroup = "Startup";
    nav.view = "settings";
  }
  onMount(() => {
    void recovery.init();
    const timer = setInterval(() => void recovery.poll(), 5000);
    return () => clearInterval(timer);
  });
  $effect(() => {
    const ui = {
      project: project.dir,
      active: terminals.tabs.find(t => t.id === terminals.active)?.kind === "workspace" ? "workspace" : terminals.active,
      tabs: terminals.tabs.map(t => t.kind === "workspace" ? "workspace" : t.id),
    };
    if (!recovery.ready || recovery.busy || recovery.open) return;
    const timer = setTimeout(() => void recovery.remember(ui), 200);
    return () => clearTimeout(timer);
  });
  async function retry(id: string) {
    try { await recovery.refresh(); await recovery.resume([id]); }
    catch (e) { recovery.error = String(e); }
  }
  let dialog: HTMLDivElement | undefined = $state();
  // After a failed attempt, focus returns to the item's own action beside
  // the visible error; after success the dialog's first control takes it.
  async function continueLatest(id: string) {
    await recovery.continueLatest(id);
    setTimeout(() => dialog?.querySelector<HTMLElement>(`[data-continue-latest="${CSS.escape(id)}"]`)?.focus(), 0);
  }
</script>

{#if recovery.open}
  <Dialog title={recovery.state?.decided ? "Workspace recovery" : "Resume last workspace"} busy={recovery.busy} onclose={() => recovery.dismiss()}>
    <div class="recovery" bind:this={dialog}>
      <p>Reattach running tmux panes or resume saved agent conversations. Previous shell commands and prompts are never sent.</p>
      <div class="footer">
        <Button variant="primary" disabled={recovery.busy || (!selected.length && !recovery.state?.ui.project) || recovery.state?.invalid} onclick={() => recovery.resume(selected)}>{recovery.busy ? "Restoring…" : recovery.state?.decided ? "Resume selected" : "Resume last workspace"}</Button>
        <Button disabled={recovery.busy || !recovery.state} onclick={() => recovery.state?.decided ? recovery.dismiss() : recovery.fresh()}>{recovery.state?.decided ? "Done" : "Start fresh"}</Button>
        <Button disabled={recovery.busy} onclick={() => recovery.show()}>Refresh</Button>
      </div>
      {#if recovery.state?.saved && !recovery.state.saved.startsWith("0001")}
        <p class="muted">Last saved {new Date(recovery.state.saved).toLocaleString()}</p>
      {/if}
      {#if recovery.problem}
        <div role="alert"><Notice>{recovery.problem}</Notice></div>
      {/if}
      {#if recovery.state?.invalid}
        <p>The snapshot cannot be used. Start fresh preserves the invalid file for inspection.</p>
      {/if}
      <p class="muted">Unavailable and unselected sessions stay in this recovery list. Start fresh leaves running tmux sessions untouched.</p>
      <Button disabled={recovery.busy || !recovery.state} onclick={openSettings}>
        {recovery.state?.decided ? "Recovery settings" : "Start fresh and open recovery settings"}
      </Button>

      {#if recovery.state?.items.length}
        {#if recovery.state?.ui.project}<p class="path">Project: {recovery.state.ui.project}</p>{/if}
        <fieldset disabled={recovery.busy}>
          <legend>Choose sessions to resume</legend>
          {#each recovery.state.items as item (item.id)}
            <div class="entry">
              <label class="choice">
                <input type="checkbox" value={item.id} bind:group={selected} disabled={!item.available} />
                <span class="details">
                  <strong>{item.title || item.kind}</strong>
                  <span class="muted">{item.kind}{item.pane ? ` · Window ${item.window}, pane ${item.index + 1}` : " · Separate tab"}</span>
                  <span class="path">{item.dir}</span>
                  <span>{item.status}</span>
                  {#if item.conversation}<span class="muted">Conversation {item.conversation}</span>{/if}
                  {#if item.problem}<span class="problem">{item.problem}</span>{/if}
                </span>
              </label>
              <div class="actions">
                {#if item.continueLatest}
                  <Button data-continue-latest={item.id} onclick={() => continueLatest(item.id)} aria-label={`${item.continueLatest}: ${item.title || item.kind}`}>{item.continueLatest}</Button>
                {/if}
                <Button onclick={() => retry(item.id)} aria-label={`Retry ${item.title || item.kind}`}>Retry</Button>
                <Button onclick={() => recovery.remove(item.id)} aria-label={`Remove ${item.title || item.kind} from recovery`}>Remove</Button>
              </div>
            </div>
          {/each}
        </fieldset>
      {:else if recovery.state && !recovery.state.invalid && !recovery.problem && !recovery.busy}
        <p>No sessions waiting for recovery.</p>
      {/if}

    </div>
  </Dialog>
{/if}

<style>
  .recovery { display: grid; gap: var(--sp-6); min-width: 0; color: var(--text); font-size: var(--fs-sm); line-height: 1.5; }
  p { margin: 0; }
  .muted { color: var(--text-dim); }
  fieldset { min-width: 0; padding: 0; margin: 0; border: 0; }
  legend { font-weight: 600; margin-bottom: var(--sp-3); }
  .entry { border-top: 1px solid var(--border); padding: var(--sp-5) 0; }
  .choice { display: flex; align-items: flex-start; gap: var(--sp-4); cursor: pointer; min-height: 44px; }
  input { flex-shrink: 0; width: 20px; height: 20px; margin-top: var(--sp-1); accent-color: var(--accent); }
  input:focus-visible { outline: 2px solid var(--accent); outline-offset: 3px; }
  .details { display: grid; gap: var(--sp-2); min-width: 0; overflow-wrap: anywhere; }
  .path { font-family: var(--mono); }
  .problem { color: var(--warn); }
  .actions, .footer { display: flex; flex-wrap: wrap; gap: var(--sp-4); margin-top: var(--sp-3); }
  .actions :global(button), .footer :global(button) { min-height: 44px; white-space: normal; }
  @media (max-width: 440px) { .footer :global(button) { width: 100%; } }
</style>

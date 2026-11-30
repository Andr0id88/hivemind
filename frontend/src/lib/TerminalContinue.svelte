<script lang="ts">
  import { untrack } from "svelte";
  import { nav } from "./nav.svelte";
  import { terminals } from "./terminals.svelte";
  import { errText } from "./api/rpc";
  import ContinueWith from "./ContinueWith.svelte";
  import Button from "./ui/Button.svelte";
  import Dialog from "./ui/Dialog.svelte";
  import Notice from "./ui/Notice.svelte";
  import Placeholder from "./ui/Placeholder.svelte";

  let context = $state<{ dir: string; agent: string; session: string } | null>(null);
  let loading = $state(false);
  let error = $state("");
  let content: HTMLDivElement | undefined = $state();

  $effect(() => {
    if (!nav.continueTerminal) return;
    let cancelled = false;
    untrack(() => {
      loading = true;
      context = null;
      error = "";
      void terminals.context().then((c) => { if (!cancelled) context = c; }, (e) => { if (!cancelled) error = errText(e); }).finally(() => {
        if (cancelled) return;
        loading = false;
        setTimeout(() => content?.querySelector<HTMLElement>("button:not(:disabled)")?.focus(), 0);
      });
    });
    return () => { cancelled = true; };
  });
</script>

{#if nav.continueTerminal}
  <Dialog title="Continue with another agent" onclose={() => (nav.continueTerminal = false)}>
    <div bind:this={content}>
      {#if loading}
        <Placeholder>Reading the active terminal…</Placeholder>
      {:else if error}
        <Notice>{error}</Notice>
      {:else if context?.agent}
        <ContinueWith from={context.agent} session={context.session} dir={context.dir} live />
      {:else}
        <Placeholder>Focus a tmux pane running Claude Code, Codex or Copilot CLI to continue its session with another agent.</Placeholder>
      {/if}
      <div class="actions"><Button onclick={() => (nav.continueTerminal = false)}>Close</Button></div>
    </div>
  </Dialog>
{/if}

<style>
  .actions { margin-top: var(--sp-6); }
</style>

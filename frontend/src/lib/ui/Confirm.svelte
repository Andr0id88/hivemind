<script lang="ts">
  import { onMount, type Snippet } from "svelte";
  import Button from "./Button.svelte";
  import Panel from "./Panel.svelte";

  // A change waiting for the user's yes: what will happen, then the two
  // buttons. Nothing is written until confirm. It takes the keyboard: focus
  // on the yes (on Cancel when danger, so a stray Enter loses nothing), Esc
  // cancels, and focus goes back to where it was when it closes.
  let { head, children, confirm, onconfirm, oncancel, cancel = "Cancel", busy = false, danger = false }: {
    head: Snippet; children: Snippet; confirm: string; onconfirm: () => void; oncancel: () => void; cancel?: string; busy?: boolean; danger?: boolean;
  } = $props();

  let box: HTMLDivElement | undefined = $state();

  onMount(() => {
    const from = document.activeElement as HTMLElement | null;
    const dialog = box?.closest<HTMLElement>('[role="dialog"]');
    const t = setTimeout(() => {
      const bs = box?.querySelectorAll<HTMLButtonElement>(".row button");
      const b = danger || busy ? bs?.[1] : bs?.[0];
      b?.focus({ preventScroll: true });
      b?.scrollIntoView({ block: "nearest" });
    }, 0);
    return () => {
      clearTimeout(t);
      const a = document.activeElement;
      if (a && a !== document.body && !box?.contains(a)) return; // moved on by itself
      setTimeout(() => {
        if (from?.isConnected && from !== document.body) from.focus({ preventScroll: true });
        else if (dialog?.isConnected) dialog.focus({ preventScroll: true });
        else document.querySelector<HTMLElement>("main")?.focus({ preventScroll: true });
      }, 0);
    };
  });

  function key(e: KeyboardEvent) {
    if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); oncancel(); }
  }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div bind:this={box} onkeydown={key}>
  <Panel {head}>
    {@render children()}
    <div class="row">
      <Button variant="primary" onclick={onconfirm} disabled={busy}>{confirm}</Button>
      <Button onclick={oncancel}>{cancel}</Button>
    </div>
  </Panel>
</div>

<style>
  .row { display: flex; gap: var(--sp-4); margin-top: var(--sp-4); }
</style>

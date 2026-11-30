<script lang="ts">
  // Sections of one view. Options that change what a section shows are a
  // Segmented control, not tabs. ← and → move between them, and while they
  // are shown ] and [ switch them from anywhere in the view.
  import { commands } from "../keys/commands.svelte";
  import { cycle } from "../cycle";
  import { untrack } from "svelte";

  let { items, value = $bindable(), label = "", registerShortcuts = true }: { registerShortcuts?: boolean; items: { id: string; label: string }[]; value: string; label?: string } = $props();
  let bar: HTMLDivElement | undefined = $state();

  function step(dir: 1 | -1, focus = false) {
    const next = cycle(items.map((t) => t.id), value, dir);
    if (next === undefined) return;
    value = next;
    if (focus) queueMicrotask(() => bar?.querySelector<HTMLButtonElement>('[aria-selected="true"]')?.focus());
  }

  // Untracked: add reads and writes the registry, which would re-run this.
  $effect(() => { if(!registerShortcuts)return;return untrack(() => commands.add(
    { id: "tabs.next", title: `Next tab${label ? ` (${label})` : ""}`, group: "Tabs", run: () => step(1) },
    { id: "tabs.prev", title: `Previous tab${label ? ` (${label})` : ""}`, group: "Tabs", run: () => step(-1) },
  ));});

  function key(e: KeyboardEvent) {
    if (e.key === "ArrowRight" || e.key === "ArrowLeft") { e.preventDefault(); e.stopPropagation(); step(e.key === "ArrowRight" ? 1 : -1, true); }
  }
</script>

<div class="tabs" role="tablist" aria-label={label} bind:this={bar}>
  {#each items as t (t.id)}
    <button role="tab" type="button" class:on={value === t.id} aria-selected={value === t.id} tabindex={value === t.id || (!items.some(item => item.id === value) && t.id === items[0]?.id) ? 0 : -1} onclick={() => (value = t.id)} onkeydown={key}>{t.label}</button>
  {/each}
</div>

<style>
  .tabs { display: flex; gap: var(--sp-3); flex-wrap: wrap; border-bottom: 1px solid var(--border-soft); }
  button { font: inherit; font-size: var(--fs-sm); color: var(--text-dim); background: transparent; border: 0; border-bottom: 2px solid transparent;
    border-radius: var(--r-sm) var(--r-sm) 0 0; min-height: var(--control-h); padding: var(--sp-3) var(--sp-5); cursor: pointer; }
  button:hover { color: var(--text); background: var(--bg-hover); }
  button.on { color: var(--accent); background: var(--accent-soft); border-bottom-color: var(--accent); }
  button:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
</style>

<script lang="ts">
  import type { Snippet } from "svelte";
  let { children, label = "About this view" }: { children: Snippet; label?: string } = $props();
</script>

<details class="context-help">
  <summary>{label}</summary>
  <div class="explanation">{@render children()}</div>
</details>

<style>
  .context-help { color: var(--text-dim); font-size: var(--fs-xs); max-width: calc(700px * var(--ui-scale)); }
  summary { cursor: pointer; width: fit-content; padding: var(--sp-2) 0; color: var(--text-faint); }
  summary:hover, details[open] summary { color: var(--text); }
  summary:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; border-radius: var(--r-sm); }
  .explanation { margin-top: var(--sp-3); padding: var(--sp-5) var(--sp-6); border-left: 1px solid var(--border); background: var(--surface-panel); line-height: 1.7; }
</style>

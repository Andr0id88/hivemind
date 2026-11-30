<script lang="ts">
  import type { Snippet } from "svelte";

  let { label, value, sub, title = "" }: { label: string; value: string; sub?: Snippet | string; title?: string } = $props();
</script>

<div class="stat">
  <div class="k">{label}</div>
  <div class="v" {title}>{value}</div>
  {#if typeof sub === "string"}<div class="s">{sub}</div>{:else if sub}<div class="s">{@render sub()}</div>{/if}
</div>

<style>
  .stat { background: var(--surface-stat); border: 1px solid var(--panel-border); box-shadow: var(--shadow-panel); border-radius: var(--r-lg); padding: var(--sp-7); min-width: 0; }
  .k { color: var(--text-faint); font-size: var(--fs-xs); text-transform: uppercase; letter-spacing: 0.05em; }
  .v { color: var(--accent); font-size: var(--fs-display); font-weight: 600; margin: var(--sp-2) 0 var(--sp-1); font-variant-numeric: tabular-nums; }
  .s { color: var(--text-dim); font-size: var(--fs-sm); }
</style>

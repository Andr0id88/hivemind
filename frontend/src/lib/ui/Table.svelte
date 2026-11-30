<script lang="ts">
  import type { Snippet } from "svelte";

  // A data table: the rows are the caller's; the look is here. fixed gives
  // the first column `first` of the width and shares the rest.
  let { children, fixed = false, first = "" }: { children: Snippet; fixed?: boolean; first?: string } = $props();
</script>

<div class="scroll"><table class:fixed style={first ? `--first: ${first}` : ""}>{@render children()}</table></div>

<style>
  /* A table too wide for a narrow tile scrolls inside its panel, never the page. */
  .scroll { overflow-x: auto; }
  table { width: 100%; border-collapse: collapse; font-size: var(--fs-sm); }
  .fixed { table-layout: fixed; }
  .fixed :global(th:first-child) { width: var(--first, auto); }
  table :global(th) { text-align: left; color: var(--text-section); font-weight: 500; font-size: var(--fs-xs); padding: var(--sp-3) var(--sp-5); border-bottom: 1px solid var(--border-soft); }
  table :global(td) { padding: var(--sp-5); border-bottom: 1px solid var(--border-soft); color: var(--text-dim); vertical-align: top; }
  table :global(tbody tr:last-child td) { border-bottom: 0; }
  table :global(tbody tr:hover) { background: var(--bg-hover); }
  table :global(.n) { text-align: right; white-space: nowrap; font-variant-numeric: tabular-nums; }
</style>

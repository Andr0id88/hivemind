<script lang="ts">
  import type { Snippet } from "svelte";

  // What a panel shows while it has nothing to show: loading, or empty.
  let { children, pad = false }: { children: Snippet; pad?: boolean } = $props();
</script>

<div class="ph" class:pad>{@render children()}</div>

<style>
  .ph { color: var(--text-faint); font-size: var(--fs-sm); }
  .pad { padding: var(--sp-15); font-size: var(--fs-md); }
</style>

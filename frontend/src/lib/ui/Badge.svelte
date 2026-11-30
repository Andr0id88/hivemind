<script lang="ts">
  import type { Snippet } from "svelte";

  let { tone = "neutral", children, title = "" }: { tone?: "neutral" | "ok" | "warn" | "error" | "accent"; children: Snippet; title?: string } = $props();
</script>

<span class="badge {tone}" {title}>{@render children()}</span>

<style>
  .badge { font-size: var(--fs-2xs); padding: 1px var(--sp-3); border-radius: var(--r-xl); background: var(--bg-raised); color: var(--text-dim); white-space: nowrap; font-style: normal; }
  .ok { color: var(--ok); }
  .warn { color: var(--warn); }
  .error { color: var(--error); }
  .accent { color: var(--accent); }
</style>

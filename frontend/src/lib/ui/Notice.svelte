<script lang="ts">
  import type { Snippet } from "svelte";

  // error and ok are a line of coloured text; warn is a box, for what the
  // user should read before confirming something.
  let { kind = "error", children }: { kind?: "error" | "ok" | "warn" | "info"; children: Snippet } = $props();
</script>

<div class="notice {kind}" role={kind === "error" ? "alert" : "status"}>{@render children()}</div>

<style>
  .notice { font-size: var(--fs-sm); overflow-wrap: anywhere; }
  .error { color: var(--error); }
  .ok { color: var(--ok); }
  .info { color: var(--text-faint); }
  .warn { color: var(--warn); background: var(--warn-soft); border-radius: var(--r-md); padding: var(--sp-3) var(--sp-5); margin: var(--sp-3) 0; }
</style>

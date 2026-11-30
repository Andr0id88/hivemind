<script lang="ts">
  import type { Snippet } from "svelte";

  // Exact text: a preview of bytes to be written, command output. No
  // ligatures, so <!-- never turns into an arrow.
  let { text = "", children, error = false, max = 360 }: { text?: string; children?: Snippet; error?: boolean; max?: number } = $props();
</script>

<pre class:error style="max-height: {max}px">{#if children}{@render children()}{:else}{text}{/if}</pre>

<style>
  pre { background: var(--bg); border: 1px solid var(--border-soft); border-radius: var(--r-md); padding: var(--sp-5); font: var(--fs-sm)/1.5 var(--mono);
    color: var(--text-dim); overflow: auto; white-space: pre-wrap; word-break: break-word; margin: var(--sp-4) 0;
    /* after the font shorthand, which would reset them */
    font-variant-ligatures: none; font-feature-settings: "liga" 0, "calt" 0; }
  .error { color: var(--error); }
</style>

<script lang="ts">
  import type { Snippet } from "svelte";

  let { title = "", hint = "", head, children, class: cls = "" }:
    { title?: string; hint?: string; head?: Snippet; children: Snippet; class?: string } = $props();
</script>

<section class="panel {cls}">
  {#if head}{@render head()}{:else if title}<h3>{title}</h3>{/if}
  {#if hint}<div class="hint">{hint}</div>{/if}
  {@render children()}
</section>

<style>
  .panel { background: var(--surface-panel); border: 1px solid var(--panel-border); border-radius: var(--r-lg); padding: var(--sp-8); min-width: 0; box-shadow: var(--shadow-panel); }
  h3, .panel :global(h3) { margin: 0 0 var(--sp-2); font-size: var(--fs-lg); font-weight: 600; color: var(--text-section); }
  .hint { color: var(--text-faint); font-size: var(--fs-sm); max-width: calc(760px * var(--ui-scale)); margin-bottom: var(--sp-4); }
</style>

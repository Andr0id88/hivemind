<script lang="ts">
  import type { Snippet } from "svelte";
  import ViewHeader from "./ViewHeader.svelte";

  // A scrolling view with its title, a line on what it is for, and the
  // controls that belong to the whole view. With a width, the header and
  // everything under it share one column of at most that width, so a wide
  // window does not push the actions away from what they act on.
  let { title, sub, help, actions, width, centered = false, compactHeader = false, scopeInline = false, embedded = false, children }: { title: string; sub?: Snippet | string; help?: Snippet | string; actions?: Snippet; width?: string; centered?: boolean; compactHeader?: boolean; scopeInline?: boolean; embedded?: boolean; children: Snippet } = $props();
</script>

<div class="page" class:embedded class:capped={!!width} class:centered style:--page-w={width}>
  {#if embedded}{#if actions}{@render actions()}{/if}{:else}<ViewHeader {title} {sub} {help} {actions} compact={compactHeader} {scopeInline} />{/if}
  {@render children()}
</div>

<style>
  .page { --page-w: 100%; background: var(--surface-workspace); flex: 1; overflow-y: auto; padding: var(--sp-12); display: flex; flex-direction: column; gap: var(--sp-8); min-width: 0; }
  .page.capped > :global(*) { width: 100%; max-width: var(--page-w); }
  .page.embedded { padding: 0; overflow: visible; flex: none; background: transparent; }
  .page.capped.centered > :global(*) { margin-inline: auto; }
  @media (max-width: 700px) { .page { padding: var(--sp-8); } }
</style>

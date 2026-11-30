<script lang="ts">
  // An agent's colour mark. Identity is never the colour alone: the name is
  // always beside it.
  // gap: space before text that follows inline, where there is no flex gap.
  let { agent, size = 8, title = "", gap = false }: { agent: string; size?: number; title?: string; gap?: boolean } = $props();
</script>

<span class="dot" class:gap style="width: {size}px; height: {size}px; background: var(--agent-{agent || 'none'}, var(--text-faint))" {title}></span>

<style>
  .dot { display: inline-block; border-radius: 50%; flex: none; vertical-align: 0; }
  .gap { margin-right: var(--sp-3); }
</style>

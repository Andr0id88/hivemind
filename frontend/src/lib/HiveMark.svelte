<script lang="ts">
  // The same branching core on the navigation and the workspace substrate.
  let { casing = true }: { casing?: boolean } = $props();
</script>

<svg viewBox="0 0 64 64" fill="none" aria-hidden="true">
  {#if casing}
    <path class="case" d="m32 3 25 14v30L32 61 7 47V17Z" />
    <path class="bevel" d="m32 8 21 12v24L32 56 11 44V20Z" />
  {/if}
  <g class="branches">
    <path d="M32 43V19m0 17L21 29v-8m11 9 11-7v-5M32 42l15-9v-7M32 47 17 38v-9m15-4-6-4v-7m6 25 6-4v-6" />
    <path d="M21 25 16 22m27 0 5-3M17 34l-4-3m34-1 5-3" />
  </g>
  <path class="core" d="M32 38V24" />
  <g class="tips"><circle cx="26" cy="14" r="1.3"/><circle cx="43" cy="18" r="1.3"/><circle cx="17" cy="29" r="1.3"/><circle cx="47" cy="26" r="1.3"/></g>
</svg>

<style>
  svg { display: block; width: 100%; height: 100%; overflow: visible; }
  .case { fill: var(--bg-sidebar); stroke: var(--border); stroke-width: 1; }
  .bevel { stroke: var(--accent); opacity: .24; stroke-width: .7; }
  .branches { stroke: currentColor; stroke-width: 1.3; stroke-linejoin: bevel; }
  .core { stroke: var(--text); stroke-width: 1.5; }
  .tips { fill: currentColor; }
</style>

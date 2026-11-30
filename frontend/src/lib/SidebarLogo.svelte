<script lang="ts">
  import wordmark from "../assets/hive/wordmark-hub.png";
  let { compact = false, minimal=false }: { compact?: boolean;minimal?:boolean } = $props();
</script>

{#if minimal}
<div class="minimal" class:compact role="img" aria-label="Hivemind"><svg viewBox="65 186 360 348" aria-hidden="true"><image href={wordmark} width="2048" height="768"/></svg>{#if !compact}<span>HIVEMIND</span>{/if}</div>
{:else}
<!-- Two viewports on the artwork keep the hub identical in both modes. -->
<svg class:compact viewBox={compact ? "65 186 360 348" : "65 186 1939 348"} role="img" aria-label="Hivemind">
  <image href={wordmark} width="2048" height="768" />
</svg>
{/if}

<style>
  .minimal{display:flex;align-items:center;justify-content:center;gap:var(--sp-5);min-width:0}.minimal svg{width:calc(32px * var(--ui-scale));height:calc(32px * var(--ui-scale));flex:none}.minimal span{font:550 var(--fs-lg)/1 var(--font);letter-spacing:.12em;color:var(--sidebar-theme-white);white-space:nowrap}.minimal.compact{height:100%}.minimal.compact svg{width:100%;height:100%}
  svg { display: block; width: 100%; height: auto; filter: brightness(.92) contrast(1.06); }
</style>

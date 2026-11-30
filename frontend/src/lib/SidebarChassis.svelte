<script lang="ts">
  import { onMount } from 'svelte';
  let { theme }: { theme: string } = $props();
  const uid = $props.id();
  let frame: SVGSVGElement | undefined = $state();
  let h = $state(1100), header = $state(75);
  onMount(() => {
    const side = frame?.parentElement;
    if (!side) return;
    const measure = () => {
      const bounds = side.getBoundingClientRect(), factor = 280 / bounds.width;
      const footer = side.querySelector('.update-footer')?.getBoundingClientRect();
      const materialHeight = Math.max(bounds.height, footer ? footer.bottom-bounds.top+side.scrollTop+parseFloat(getComputedStyle(side).paddingBottom) : 0);
      h = materialHeight * factor;
      header = ((side.querySelector('.brand')?.getBoundingClientRect().bottom ?? bounds.top + 60) - bounds.top) * factor;
    };
    const observer = new ResizeObserver(measure);
    observer.observe(side);
    for (const element of side.querySelectorAll('.brand,.views,.navigation-stage,.provider-section,.sidebar-utilities,.update-footer')) observer.observe(element);
    return () => observer.disconnect();
  });
  const outline = $derived(`M4 18 L18 4 H262 L276 18 V${h-18} L262 ${h-4} H18 L4 ${h-18}Z`);
</script>
<svg bind:this={frame} viewBox={`0 0 280 ${h}`} aria-hidden="true">
  <defs>
    <linearGradient id={`${uid}-rim`} x1="0" y1="0" x2="1" y2="1"><stop stop-color="var(--sidebar-theme-white)" stop-opacity=".8"/><stop offset=".13" stop-color="var(--sidebar-tint)" stop-opacity=".3"/><stop offset=".5" stop-color="var(--sidebar-tint)" stop-opacity=".08"/><stop offset=".9" stop-color="var(--sidebar-tint)" stop-opacity=".7"/><stop offset="1" stop-color="var(--sidebar-theme-white)"/></linearGradient>
  </defs>
  <path d={outline} fill="none" stroke={`url(#${uid}-rim)`} stroke-width=".9"/>
  {#if theme === 'orion'}
    <path d={`M11 ${header-1} H206 L221 ${header-14} H255 L269 ${header-27} M11 ${header-5} H202 L217 ${header-18} H252`} fill="none" stroke="var(--sidebar-tint)" stroke-opacity=".4" stroke-width=".7"/>
    <path d="M194 4 L209 17 H253 L269 32" fill="none" stroke="var(--sidebar-theme-line)" stroke-opacity=".2"/>
  {/if}
</svg>
<style>svg{position:absolute;inset:0;width:100%;height:100%;pointer-events:none;opacity:var(--sidebar-art-opacity)}</style>

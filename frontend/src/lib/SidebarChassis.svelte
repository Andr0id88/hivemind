<script lang="ts">
  import { onMount } from 'svelte';
  import industrialFrame from '../assets/sidebar/industrial-frame-v3.webp';
  let { theme }: { theme: string } = $props();
  const uid = $props.id();
  const machined = $derived(theme === 'circuit');
  let frame: SVGSVGElement | undefined = $state();
  let h = $state(1100), header = $state(75), navTop = $state(260), navBottom = $state(580);
  let materialHeight = $state(0);
  onMount(() => {
    const side = frame?.parentElement;
    if (!side) return;
    const measure = () => {
      const bounds = side.getBoundingClientRect(), factor = 280 / bounds.width;
      const footer = side.querySelector('.update-footer')?.getBoundingClientRect();
      materialHeight = Math.max(bounds.height, footer ? footer.bottom-bounds.top+side.scrollTop+parseFloat(getComputedStyle(side).paddingBottom) : 0);
      h = materialHeight * factor;
      header = ((side.querySelector('.brand')?.getBoundingClientRect().bottom ?? bounds.top + 60) - bounds.top) * factor;
      const nav = side.querySelector('.views')?.getBoundingClientRect();
      if (nav) { navTop = (nav.top - bounds.top) * factor; navBottom = (nav.bottom - bounds.top) * factor; }
    };
    const observer = new ResizeObserver(measure);
    observer.observe(side);
    for (const element of side.querySelectorAll('.brand,.views,.navigation-stage,.provider-section,.sidebar-utilities,.update-footer')) observer.observe(element);
    return () => observer.disconnect();
  });
  const outline = $derived(`M4 18 L18 4 H262 L276 18 V${h-18} L262 ${h-4} H18 L4 ${h-18}Z`);
</script>
{#if theme==='industrial'}<div class="material-frame" style:height={materialHeight?`${materialHeight}px`:undefined} style:border-image-source={`url("${industrialFrame}")`} aria-hidden="true"></div>{/if}
<svg bind:this={frame} viewBox={`0 0 280 ${h}`} aria-hidden="true" class:machined class:material-shell={theme==='industrial'}>
  <defs>
    <linearGradient id={`${uid}-metal`} x1="0" y1="0" x2="1" y2="1"><stop stop-color="var(--sidebar-metal-light)"/><stop offset=".08" stop-color="var(--sidebar-metal-mid)"/><stop offset=".45" stop-color="var(--sidebar-theme-black)"/><stop offset=".8" stop-color="var(--sidebar-metal-mid)"/><stop offset="1" stop-color="var(--sidebar-metal-light)"/></linearGradient>
    <linearGradient id={`${uid}-rim`} x1="0" y1="0" x2="1" y2="1"><stop stop-color="var(--sidebar-theme-white)" stop-opacity=".8"/><stop offset=".13" stop-color="var(--sidebar-tint)" stop-opacity=".3"/><stop offset=".5" stop-color="var(--sidebar-tint)" stop-opacity=".08"/><stop offset=".9" stop-color="var(--sidebar-tint)" stop-opacity=".7"/><stop offset="1" stop-color="var(--sidebar-theme-white)"/></linearGradient>
  </defs>
  {#if machined}
    <path d={outline} fill="none" stroke="var(--sidebar-metal-mid)" stroke-width="7"/>
    <path d={outline} fill="none" stroke={`url(#${uid}-rim)`} stroke-width=".8"/>
    <path d={`M5 20 L20 5 H68 L79 14 H24 L14 25 V${header-12} L5 ${header}Z M191 5 H260 L275 20 V${header} L266 ${header-12} V25 L256 14 H202 Z M5 ${h-80} L14 ${h-69} V${h-25} L24 ${h-14} H79 L68 ${h-5} H20 L5 ${h-20} Z M275 ${h-80} L266 ${h-69} V${h-25} L256 ${h-14} H202 L191 ${h-5} H260 L275 ${h-20}Z`} fill={`url(#${uid}-metal)`} stroke="var(--sidebar-metal-light)" stroke-width=".65"/>
    <path d={`M9 ${navTop+20} L18 ${navTop+10} H70 L78 ${navTop+16} H258 L270 ${navTop+30} V${navBottom-9} L256 ${navBottom+5} H24 L9 ${navBottom-10}Z`} fill="none" stroke="var(--sidebar-metal-light)" stroke-opacity=".5" stroke-width=".8"/>
    <path d={`M12 ${navTop+35} V${navTop+83} M268 ${navBottom-65} V${navBottom-22} L252 ${navBottom-7}`} fill="none" stroke="var(--sidebar-tint)" opacity=".6"/>
    {#each [26,header-9,navBottom-8,h-27] as y}
      {#each [9,271] as x}<circle cx={x} cy={y} r="2" fill="var(--sidebar-theme-black)" stroke="var(--sidebar-metal-light)" stroke-width=".7"/><path d={`M${x-1} ${y+.6} l2 -1.2`} stroke="var(--sidebar-metal-light)" stroke-width=".7"/>{/each}
    {/each}
  {:else}
    <path d={outline} fill="none" stroke={`url(#${uid}-rim)`} stroke-width=".9"/>
  {/if}
  {#if theme === 'orion' || machined}
    <path d={`M11 ${header-1} H206 L221 ${header-14} H255 L269 ${header-27} M11 ${header-5} H202 L217 ${header-18} H252`} fill="none" stroke="var(--sidebar-tint)" stroke-opacity=".4" stroke-width=".7"/>
    <path d="M194 4 L209 17 H253 L269 32" fill="none" stroke="var(--sidebar-theme-line)" stroke-opacity=".2"/>
  {/if}
</svg>
<style>svg{position:absolute;inset:0;width:100%;height:100%;pointer-events:none;opacity:var(--sidebar-art-opacity)}.machined{opacity:1}.material-shell{visibility:hidden}.material-frame{position:absolute;inset:0;box-sizing:border-box;pointer-events:none;border-style:solid;border-color:transparent;border-image-repeat:stretch;z-index:2;filter:var(--sidebar-art-filter,none);border-width:calc(27px * var(--ui-scale));border-image-slice:170 90;border-image-width:calc(48px * var(--ui-scale)) calc(26px * var(--ui-scale)) calc(38px * var(--ui-scale));opacity:.9}</style>

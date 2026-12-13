<script lang="ts">
  import { onMount } from 'svelte';
  import orion from '../assets/sidebar/orion-material-v2.webp';
  import industrial from '../assets/sidebar/industrial-material-v2.webp';
  import aurora from '../assets/sidebar/aurora-material-v2.webp';
  import circuit from '../assets/sidebar/circuit-material-v2.webp';

  let { theme, atmosphere = 'still' }: { theme: string; atmosphere?: string } = $props();
  let host: HTMLDivElement | undefined = $state();
  let height = $state(520), menuEnd = $state(280), room = $state(false);
  let awake = $state(false);
  // Use the actual menu baseline. The drawing occupies the navigation surface,
  // rather than shrinking a fixed illustration into its bottom whitespace.
  onMount(() => {
    const measure = () => {
      if (!host) return;
      const bounds = host.getBoundingClientRect();
      const scale = 280 / Math.max(1, bounds.width);
      height = bounds.height * scale;
      const menu = host.parentElement?.querySelector('.views')?.getBoundingClientRect();
      menuEnd = menu ? (menu.bottom - bounds.top) * scale : height * .48;
      room = bounds.width > 0 && height - menuEnd > 48;
    };
    const observer = new ResizeObserver(measure);
    let visible = false;
    const updateActivity = () => { awake = visible && !document.hidden; };
    const visibility = new IntersectionObserver(entries => {
      visible = entries.some(entry => entry.isIntersecting);
      updateActivity();
    });
    if (host) {
      observer.observe(host);
      visibility.observe(host);
      const menu = host.parentElement?.querySelector('.views');
      if (menu) observer.observe(menu);
    }
    document.addEventListener('visibilitychange', updateActivity);
    return () => { observer.disconnect(); visibility.disconnect(); document.removeEventListener('visibilitychange', updateActivity); };
  });
  const art: Record<string,string> = {orion, industrial, aurora, circuit};
</script>

<div bind:this={host} class="theme-art" class:live={atmosphere === 'live' && awake} data-sidebar-art={atmosphere !== 'off' ? theme : undefined} aria-hidden="true">
  {#if room && atmosphere !== 'off'}
    <img src={art[theme]} alt="" draggable="false" class="material" />
  {/if}
</div>

<style>
  .theme-art { position:absolute;inset:0;overflow:hidden;pointer-events:none;opacity:var(--sidebar-art-opacity); }
  .material { display:block;width:100%;height:100%;object-fit:cover;object-position:center bottom;mix-blend-mode:screen;filter:var(--sidebar-art-filter,none);mask-image:linear-gradient(transparent,var(--mask-opaque) 6%,var(--mask-opaque) 93%,transparent); }
  .live .material { animation:material-light 12s ease-in-out infinite; }
  @keyframes material-light { 0%,100% {opacity:.88} 50% {opacity:1} }
  :global([data-motion="reduce"]) .material {animation:none}
</style>

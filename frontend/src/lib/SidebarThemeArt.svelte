<script lang="ts">
  import { onMount } from 'svelte';
  import orion from '../assets/sidebar/orion-material-v2.webp';
  import aurora from '../assets/sidebar/aurora-material-v2.webp';
  import motionStill from '../assets/sidebar/circuit-motion-still-v2.webp';
  import motionVideo from '../assets/sidebar/circuit-motion-v2.webm';
  import { blobUrl } from './media-blob';

  let { theme, atmosphere = 'still' }: { theme: string; atmosphere?: string } = $props();
  let host: HTMLDivElement | undefined = $state();
  let height = $state(520), menuEnd = $state(280), room = $state(false);
  let awake = $state(false), reduced = $state(false);
  let video: HTMLVideoElement | undefined = $state();
  let motionSrc = $state('');
  // Read the video only when it may play; until then the still frame shows.
  $effect(() => {
    if (theme !== 'motion' || atmosphere !== 'live' || motionSrc) return;
    blobUrl(motionVideo).then((url) => { motionSrc = url; }).catch((e) => console.warn('Sidebar video unavailable; showing the still frame.', e));
  });
  // The motion theme plays only while visible, Live and motion is allowed;
  // otherwise it shows the still frame.
  const playing = $derived(theme === 'motion' && atmosphere === 'live' && awake && !reduced);
  $effect(() => {
    if (!video || !motionSrc) return;
    if (playing) void video.play().catch(() => {}); else video.pause();
  });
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
    const updateActivity = () => { awake = visible && !document.hidden; reduced = document.documentElement.dataset.motion === 'reduce'; };
    const motion = new MutationObserver(updateActivity);
    motion.observe(document.documentElement, { attributes: true, attributeFilter: ['data-motion'] });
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
    return () => { observer.disconnect(); visibility.disconnect(); motion.disconnect(); document.removeEventListener('visibilitychange', updateActivity); };
  });
  const art: Record<string,string> = {orion,aurora,motion:motionStill};
</script>

<div bind:this={host} class="theme-art" class:live={atmosphere === 'live' && awake} data-sidebar-art={atmosphere !== 'off' ? theme : undefined} aria-hidden="true">
  {#if room && atmosphere !== 'off'}
    {#if theme === 'motion'}
      <video bind:this={video} src={motionSrc || undefined} poster={motionStill} muted loop playsinline preload="auto" disablepictureinpicture class="material motion"></video>
    {:else}
      <img src={art[theme]} alt="" draggable="false" class="material" />
    {/if}
  {/if}
</div>

<style>
  .theme-art { position:absolute;inset:0;overflow:hidden;pointer-events:none;opacity:var(--sidebar-art-opacity); }
  .material { display:block;width:100%;height:100%;object-fit:cover;object-position:center bottom;mix-blend-mode:screen;filter:var(--sidebar-art-filter,none);mask-image:linear-gradient(transparent,var(--mask-opaque) 6%,var(--mask-opaque) 93%,transparent); }
  .material.motion { object-position:center bottom; }
  .live .material:not(.motion) { animation:material-light 12s ease-in-out infinite; }
  @keyframes material-light { 0%,100% {opacity:.88} 50% {opacity:1} }
  :global([data-motion="reduce"]) .material {animation:none}
</style>

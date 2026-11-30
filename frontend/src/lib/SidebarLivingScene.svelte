<script lang="ts">
  import { onMount } from 'svelte';
  import spine from '../assets/sidebar/living-spine-v1.webp';
  import iris from '../assets/sidebar/obsidian-iris-v1.webp';
  import vault from '../assets/sidebar/hive-vault-v1.webp';
  import tidal from '../assets/sidebar/tidal-glass-v1.webp';
  import scale from '../assets/sidebar/night-scale-v1.webp';

  const materials: Record<string, { src: string; crop: string; opacity: number; rhythm: number }> = {
    living: { src: spine, crop: '205 0 440 1536', opacity: .78, rhythm: 5 },
    iris: { src: iris, crop: '280 0 440 1536', opacity: .68, rhythm: 7 },
    vault: { src: vault, crop: '215 0 440 1536', opacity: .74, rhythm: 6 },
    tidal: { src: tidal, crop: '205 0 620 1536', opacity: .70, rhythm: 8 },
    scale: { src: scale, crop: '185 0 540 1536', opacity: .65, rhythm: 6 },
  };
  let { theme, atmosphere = 'live', interactive = true }: {
    theme: string; atmosphere?: string; interactive?: boolean;
  } = $props();
  const material = $derived(materials[theme] ?? materials.living);
  let host: HTMLDivElement;
  let width = $state(180), height = $state(900), target = $state(450), selected = $state(450);
  let rail = $state(14), end = $state(50), unit = $state(1);
  let ready = $state(false), visible = $state(false), reduced = $state(false), serial = $state(0);
  let top = $state(300), bottom = $state(650);
  const live = $derived(atmosphere === 'live' && visible && !reduced && ready);
  const start = $derived(Math.max(80 * unit, top - 65 * unit));
  const route = $derived(theme === 'tidal'
    ? `M ${rail} ${start} C ${rail - 6 * unit} ${target - 34 * unit} ${rail - 2 * unit} ${target} ${rail + 14 * unit} ${target} H ${end}`
    : theme === 'vault' ? `M ${rail} ${start} V ${target - 10 * unit} L ${rail + 10 * unit} ${target} H ${end}`
    : theme === 'scale' ? `M ${rail} ${start} V ${target - 18 * unit} L ${rail + 8 * unit} ${target - 10 * unit} V ${target} H ${end}`
    : `M ${rail} ${start} L ${rail} ${target - 12 * unit} Q ${rail} ${target} ${rail + 12 * unit} ${target} H ${end}`);

  onMount(() => {
    // Picker thumbnails are static and create no listeners or observers.
    if (!interactive) return;
    const side = host.parentElement;
    if (!side?.matches('.side')) return;
    let hovered: HTMLElement | null = null, focused: HTMLElement | null = null;
    let frame = 0, destroyed = false, intersecting = false;
    const media = matchMedia('(prefers-reduced-motion: reduce)');
    const rowSelector = '.views .item,.sidebar-utilities>.item,.sidebar-needs';
    const activeSelector = '.views [aria-current="page"],.sidebar-utilities [aria-current="page"]';
    const rowY = (row: HTMLElement, box: DOMRect) => {
      const rect = row.getBoundingClientRect();
      return rect.top - box.top + rect.height / 2;
    };
    const usable = (row: HTMLElement | null) => row && side.contains(row) && row.getClientRects().length ? row : null;

    function measure() {
      frame = 0;
      if (destroyed) return;
      const box = host.getBoundingClientRect();
      width = box.width; height = box.height;
      unit = Number.parseFloat(getComputedStyle(side!).getPropertyValue('--ui-scale')) || 1;
      const menu = side!.querySelector<HTMLElement>('.views');
      const active = side!.querySelector<HTMLElement>(activeSelector);
      hovered = usable(hovered); focused = usable(focused);
      const next = hovered ?? focused ?? active;
      if (menu) {
        const rect = menu.getBoundingClientRect();
        top = rect.top - box.top; bottom = rect.bottom - box.top;
        const icon = menu.querySelector('.icon')?.getBoundingClientRect();
        if (icon) { rail = icon.left - box.left - 6 * unit; end = icon.right - box.left + 4 * unit; }
      }
      if (active) selected = rowY(active, box);
      if (next) {
        const y = rowY(next, box);
        if (Math.abs(y - target) > .5) { target = y; serial++; }
      }
      ready = !!active;
    }
    const schedule = () => { if (!frame && !destroyed) frame = requestAnimationFrame(measure); };
    const row = (event: Event) => event.target instanceof Element ? event.target.closest<HTMLElement>(rowSelector) : null;
    const over = (event: Event) => { hovered = row(event); schedule(); };
    const out = () => { hovered = null; schedule(); };
    // Keyboard focus takes precedence even when the pointer rests on another row.
    const focus = (event: Event) => { focused = row(event); hovered = null; schedule(); };
    const blur = () => { focused = null; schedule(); };
    const activity = () => {
      visible = intersecting && !document.hidden;
      reduced = media.matches || document.documentElement.dataset.motion === 'reduce';
    };
    const resize = new ResizeObserver(schedule);
    const observeRows = () => {
      resize.disconnect(); resize.observe(side);
      side.querySelectorAll('.views,.item').forEach(node => resize.observe(node));
      schedule();
    };
    // Observe navigation, not our decorative SVG: animation DOM changes must
    // never schedule another layout measurement.
    const mutations = new MutationObserver(records => {
      if (records.some(record => record.type === 'childList')) observeRows();
      else schedule();
    });
    for (const node of side.querySelectorAll('.views,.sidebar-utilities')) {
      mutations.observe(node, { subtree: true, childList: true, attributes: true, attributeFilter: ['aria-current'] });
    }
    const motion = new MutationObserver(activity);
    motion.observe(document.documentElement, { attributes: true, attributeFilter: ['data-motion'] });
    const intersection = new IntersectionObserver(entries => {
      intersecting = entries.some(entry => entry.isIntersecting); activity();
    });
    intersection.observe(host);
    side.addEventListener('pointerover', over); side.addEventListener('pointerleave', out);
    side.addEventListener('focusin', focus); side.addEventListener('focusout', blur);
    side.addEventListener('scroll', schedule, { passive: true });
    document.addEventListener('visibilitychange', activity); media.addEventListener('change', activity);
    observeRows(); activity();
    return () => {
      destroyed = true; cancelAnimationFrame(frame);
      resize.disconnect(); mutations.disconnect(); motion.disconnect(); intersection.disconnect();
      side.removeEventListener('pointerover', over); side.removeEventListener('pointerleave', out);
      side.removeEventListener('focusin', focus); side.removeEventListener('focusout', blur);
      side.removeEventListener('scroll', schedule);
      document.removeEventListener('visibilitychange', activity); media.removeEventListener('change', activity);
    };
  });
</script>

<div bind:this={host} class="living-scene" class:live
  style:--art-opacity={material.opacity} style:--rhythm={material.rhythm + 's'}
  data-sidebar-art={theme} data-living-scene={theme} data-live={live} data-target={target} aria-hidden="true">
  <svg class="material" viewBox={material.crop} preserveAspectRatio="none">
    <image href={material.src} width="1024" height="1536" />
  </svg>
  {#if ready}
    <div class="scrim" style:top={`${Math.max(0, top - 10 * unit)}px`} style:height={`${bottom - top + 20 * unit}px`}></div>
    <svg class="signals" viewBox={`0 0 ${width} ${height}`} preserveAspectRatio="none">
      <path class="conduit" d={route} />
      <path class="selected-link" d={`M ${rail} ${selected} H ${end}`} />
      <circle class="socket" cx={rail} cy={selected} r={3 * unit} />
      {#if live}
        {#key theme + serial}<path class="travel" d={route} pathLength="100" />{/key}
        <circle class="breath" cx={rail} cy={selected} r={7 * unit} />
      {/if}
    </svg>
  {/if}
</div>

<style>
  .living-scene { --art-opacity:.78;--rhythm:5s;position:absolute;inset:0;overflow:hidden;pointer-events:none;z-index:-1;background:var(--bg); }
  .material { display:block;width:100%;height:100%;opacity:calc(var(--art-opacity) * var(--sidebar-art-opacity) / .85);filter:var(--sidebar-art-filter,none);mask-image:linear-gradient(90deg,var(--mask-opaque) 65%,transparent); }
  .scrim { position:absolute;left:var(--sp-8);right:0;background:linear-gradient(90deg,transparent,var(--bg) 45%);opacity:.62; }
  .signals { position:absolute;inset:0;width:100%;height:100%;overflow:visible;fill:none;stroke:var(--sidebar-icon-light);stroke-width:1;opacity:calc(var(--sidebar-art-opacity) / .85); }
  .conduit { opacity:.18; }
  .selected-link { opacity:.4; }
  .socket { fill:var(--sidebar-icon-light);stroke:none; }
  .travel { stroke-width:1.6;stroke-dasharray:9 91;stroke-dashoffset:100;animation:travel 1s cubic-bezier(.2,.65,.3,1) both; }
  .breath { stroke-width:.8;transform-box:fill-box;transform-origin:center;animation:breath var(--rhythm) ease-in-out infinite;opacity:.25; }
  @keyframes travel { 0%{stroke-dashoffset:100;opacity:0}15%{opacity:.85}85%{opacity:.7}100%{stroke-dashoffset:0;opacity:0} }
  @keyframes breath { 0%,100%{opacity:.12;transform:scale(.8)}50%{opacity:.4;transform:scale(1.15)} }
  @media (prefers-reduced-motion:reduce) { .travel,.breath { display:none; } }
</style>

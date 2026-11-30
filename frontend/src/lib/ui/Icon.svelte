<script lang="ts" module>
  // Original Hivemind glyphs. One 24-unit grid, chamfered corners and the
  // same stroke weight; recognizable functions rather than generic badges.
  const ICONS: Record<string, string> = {
    expand: '<path d="M9 3H3v6m12-6h6v6M3 15v6h6m12-6v6h-6M3 3l6 6m12-6-6 6M3 21l6-6m12 6-6-6"/>',
    search: '<circle cx="10" cy="10" r="6.5"/><path d="m15 15 6 6"/>',
    issueNew: '<path d="M5 3h10l4 4v14H5ZM15 3v5h4M8 14h8m-4-4v8"/>',
    review: '<path d="M4 3h16v18H4ZM8 8h8m-8 5 3 3 5-5"/>',
    folder: '<path d="M3 5h7l2 3h9v12H3Z"/>',
    rebuild: '<path d="M20 9a8 8 0 0 0-14-4L3 8m0-5v5h5M4 15a8 8 0 0 0 14 4l3-3m0 5v-5h-5"/>',
    overview: '<path d="M3 3h7v7H3Zm11 0h7v7h-7ZM3 14h7v7H3Zm11 0h7v7h-7Z"/><path opacity=".45" d="M10 6h4M6 10v4m12-4v4m-8 4h4"/>',
    sessions: '<path d="M3 3h14l3 3v10H8l-5 4V3Z"/><path d="M7 7h8M7 11h5M9 20h12V9"/>',
    commands: '<path d="m3 5 5 5-5 5m9-9h9m-9 4h6m-6 4h9M3 20h18"/>',
    terminals: '<path d="m3 4 8 8-8 8m11 0h7"/>',
    tasks: '<path d="M5 7v10m2-12h8l4 4v8M5 12h8l6 5"/><path d="M3 3h4v4H3Zm0 14h4v4H3Zm14 0h4v4h-4Z"/>',
    board: '<path d="M2 3h20v18H2Zm7 0v18m7-18v18M2 7h20M5 10v4m7-4v7m7-7v3"/>',
    analytics: '<path d="M3 3v18h18M7 17v-5m5 5V9m5 8V5"/><path opacity=".45" d="m6 7 5-3 4 1 6-3"/>',
    knowledge: '<path d="M12 6 9 4H3v15h6l3 2 3-2h6V4h-6l-3 2Zm0 0v15M6 9h3m6 0h3"/>',
    brain: '<path d="M12 3v18m0-12L6 6V3m6 12-8-5H2m10 2 6-5V3m-6 15 9-6m-9 8-7-4v-3"/><path d="M2 2h4v3M18 2h4v4M2 18v4h4m12 0h4v-4"/>',
    config: '<path d="M3 4h5v5H3Zm13 11h5v5h-5ZM8 6h8l4 4v2M16 18H8l-4-4v-2m6-2 4 4m-4 0 4-4"/>',
    hive: '<path d="m12 2 9 5v10l-9 5-9-5V7Z"/><path d="M12 7v10m0-5L7 9m5 7 5-3M7 9V7m10 6v-3"/>',
    bell: '<path d="M5 16V8l4-4h6l4 4v8l2 3H3Zm5 6h4M12 1v3"/>',
    settings: '<path d="M5 2v5m0 4v11M12 2v11m0 4v5M19 2v3m0 4v13"/><path d="M2 7h6v4H2Zm7 6h6v4H9Zm7-8h6v4h-6Z"/>',
  };
  export type IconName = keyof typeof ICONS;
</script>

<script lang="ts">
  let { name, label = "", framed = false }: { name: string; label?: string; framed?: boolean } = $props();
  const id = $props.id();
</script>

<svg class="icon" class:framed viewBox={framed ? "0 0 36 36" : "0 0 24 24"} fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="square" stroke-linejoin="miter"
  role={label ? "img" : undefined} aria-label={label || undefined} aria-hidden={label ? undefined : "true"}>
  {#if framed}
    <defs><linearGradient id={id} x1="0" y1="0" x2="1" y2="1"><stop stop-color="var(--bg-raised)"/><stop offset=".55" stop-color="var(--bg)"/><stop offset="1" stop-color="var(--bg-panel)"/></linearGradient></defs>
    <path class="casing" fill={`url(#${id})`} stroke-width=".8" d="M8 1h20l7 7v20l-7 7H8l-7-7V8Z"/>
    <path class="edge" stroke-width=".8" d="M3 14V9l6-6h17M33 23v4l-6 6H17"/>
  {/if}
  <g transform={framed ? "translate(7 7) scale(.92)" : undefined}>{@html ICONS[name] ?? ""}</g>
</svg>

<style>
  .icon { width: calc(18px * var(--ui-scale)); height: calc(18px * var(--ui-scale)); flex: none; }
  .icon.framed { width: calc(28px * var(--ui-scale)); height: calc(28px * var(--ui-scale)); }
  .casing { stroke: var(--border); }
  .edge { opacity: .55; }
</style>

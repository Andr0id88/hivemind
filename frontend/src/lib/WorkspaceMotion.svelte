<script lang="ts">
  // Local light reflected from the existing artwork, not a second set of
  // invented status indicators. SVG coordinates match the PNGs exactly.
  import type { View } from "./nav.svelte";
  let { view, src }: { view: View; src: string } = $props();
  const id = $props.id();
  type Light = { points: string; kind: "pulse" | "scan" | "blink" | "flow"; duration: number; delay: number };
  const light = (points: string, kind: Light["kind"], duration: number, delay = 0): Light => ({ points, kind, duration, delay });
  const scenes: Partial<Record<View, Light[]>> = {
    overview: [light("520,275 770,155 1060,320 1040,585 770,750 490,580", "pulse", 8), light("40,500 370,480 420,890 30,890", "pulse", 6, -2), light("1110,460 1500,460 1500,910 1090,910", "pulse", 6, -4)],
    sessions: [light("210,140 1050,35 1050,695 210,815", "pulse", 9, -3), light("590,270 1360,120 1350,600 590,780", "scan", 10), light("955,260 1010,245 1025,630 970,650", "flow", 5)],
    commands: [light("385,280 595,250 605,465 380,480", "blink", 3), light("600,260 1230,155 1290,475 610,615", "scan", 8, -2), light("250,650 1200,490 1250,690 290,830", "pulse", 8, -4)],
    tasks: [light("585,165 1100,170 1100,400 570,390", "pulse", 9), light("80,490 410,360 460,720 70,840", "flow", 7, -1), light("500,560 850,500 890,965 520,965", "flow", 7, -3), light("1000,440 1350,530 1450,940 1080,880", "flow", 7, -5)],
    analytics: [light("340,240 525,240 525,670 340,670", "scan", 6), light("580,65 760,65 760,640 580,640", "scan", 8, -3), light("845,340 1000,340 1000,660 845,660", "scan", 5, -1), light("1080,455 1240,455 1240,680 1080,680", "pulse", 4, -2), light("430,680 1210,680 1210,815 430,815", "flow", 10)],
    brain: [light("730,140 930,355 820,545 620,345", "pulse", 7), light("440,235 730,160 620,490 400,480", "pulse", 9, -4), light("835,345 1130,240 1210,500 865,610", "pulse", 8, -2)],
    config: [light("155,150 585,135 585,680 155,680", "scan", 9), light("860,175 1330,175 1330,710 860,710", "scan", 9, -4.5), light("560,635 950,645 950,860 560,860", "flow", 6)],
    hive: [light("590,100 940,100 1020,560 535,560", "scan", 8), light("625,310 930,310 930,540 625,540", "pulse", 6), light("180,430 480,420 480,680 180,680", "pulse", 6, -2), light("1080,420 1360,430 1360,670 1080,670", "pulse", 6, -4), light("650,660 900,660 900,880 650,880", "pulse", 6, -3)],
    settings: [light("480,165 640,195 445,540 340,490", "scan", 8), light("700,220 855,265 675,620 570,565", "scan", 8, -2), light("920,300 1060,325 920,700 790,640", "scan", 8, -4), light("1110,400 1340,465 1300,700 1050,635", "pulse", 7)],
  };
  const lights = $derived(scenes[view] ?? []);
</script>

<svg class="motion" viewBox="0 0 1536 1024" aria-hidden="true">
  <defs>
    {#each lights as l, i}
      <clipPath id={`${id}-${i}`}><polygon points={l.points} /></clipPath>
    {/each}
    <linearGradient id={`${id}-sweep`} x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="var(--text)" stop-opacity="0" /><stop offset=".5" stop-color="var(--text)" /><stop offset="1" stop-color="var(--text)" stop-opacity="0" /></linearGradient>
    <mask id={`${id}-scan`} style="mask-type:alpha" maskUnits="userSpaceOnUse" x="0" y="0" width="1536" height="1024"><rect class="sweep" x="0" y="-1024" width="1536" height="900" fill={`url(#${id}-sweep)`} /></mask>
  </defs>
  {#each lights as l, i}
    <g clip-path={`url(#${id}-${i})`}>
      <g class={`light ${l.kind}`} style={`--duration:${l.duration}s;--delay:${l.delay}s`} mask={l.kind === "scan" ? `url(#${id}-scan)` : undefined}>
        <image href={src} width="1536" height="1024" />
      </g>
    </g>
  {/each}
</svg>

<style>
  .motion { position: absolute; inset: 0; width: 100%; height: 100%; pointer-events: none; filter: brightness(1.5) saturate(.85); }
  .light { opacity: 0; animation: current var(--duration) ease-in-out var(--delay) infinite; }
  .blink { animation-name: cursor; }
  .flow { animation-name: transfer; }
  .sweep { animation: sweep 10s linear infinite; }
  @keyframes current { 0%, 100% { opacity: .03; } 45% { opacity: .65; } 70% { opacity: .15; } }
  @keyframes cursor { 0%, 48%, 100% { opacity: .08; } 55%, 85% { opacity: .65; } }
  @keyframes transfer { 0%, 25%, 100% { opacity: 0; } 45% { opacity: .7; } 65% { opacity: .1; } }
  @keyframes sweep { to { transform: translateY(2100px); } }
</style>

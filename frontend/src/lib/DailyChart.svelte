<script lang="ts">
  import type { Day } from "./api/overview";
  import { human } from "./format";

  let { days, agents }: { days: Day[]; agents: { id: string; name: string }[] } = $props();

  // Drawn in real pixels at the width the panel gives it, so the labels are
  // the app's own text size at 800 px and at 1920 px alike; a scaled SVG made
  // them 7 px in a narrow tile and 22 px on a wide one.
  let width = $state(600);
  // The chart takes the height its panel has to give, within reason.
  let height = $state(240);
  const H = $derived(Math.max(200, Math.min(440, height)));
  const padL = 44, padB = 22, top = 8;
  const max = $derived.by(() => {
    const m = Math.max(1, ...days.map((d) => agents.reduce((s, a) => s + (d.Tokens[a.id] ?? 0), 0)));
    // A round axis maximum: 1, 2 or 5 times a power of ten.
    const p = 10 ** Math.floor(Math.log10(m));
    return [1, 2, 5, 10].map((f) => f * p).find((v) => v >= m)!;
  });
  const ticks = $derived([0, 0.25, 0.5, 0.75, 1].map((f) => f * max));
  const bw = $derived((width - padL) / Math.max(1, days.length));
  const gap = $derived(Math.min(12, Math.max(2, bw * 0.18)));
  const y = (v: number) => H - padB - (v / max) * (H - padB - top);
  // Every day labelled when there is room, else every other one.
  const every = $derived(bw < 26 ? 2 : 1);

  function stacks(d: Day) {
    let acc = 0;
    return agents.map((a) => {
      const v = d.Tokens[a.id] ?? 0;
      const r = { id: a.id, y: y(acc + v), h: y(acc) - y(acc + v), v };
      acc += v;
      return r;
    });
  }
</script>

<div class="chart" bind:clientWidth={width} bind:clientHeight={height}>
  <svg width={width} height={H} role="img" aria-label="Tokens per day by agent">
    {#each ticks as t}
      <line x1={padL} x2={width} y1={y(t)} y2={y(t)} stroke="var(--chart-grid)" />
      <text x="0" y={y(t) + 4}>{human(t)}</text>
    {/each}
    {#each days as d, i}
      <g>
        <title>{d.Date}: {agents.map((a) => `${a.name} ${(d.Tokens[a.id] ?? 0).toLocaleString()}`).join(", ")}</title>
        <!-- the whole column is the hover target, not only the bar -->
        <rect x={padL + i * bw} y={top} width={bw} height={H - padB - top} fill="transparent" />
        {#each stacks(d) as s}
          {#if s.h > 0}
            <rect x={padL + i * bw + gap / 2} y={s.y} width={Math.max(1, bw - gap)} height={s.h} fill="var(--agent-{s.id})" rx="2" />
          {/if}
        {/each}
        {#if i % every === (days.length - 1) % every}<text x={padL + i * bw + bw / 2} y={H - 5} text-anchor="middle">{d.Date.slice(8)}</text>{/if}
      </g>
    {/each}
  </svg>
</div>

<style>
  .chart { width: 100%; flex: 1; min-height: calc(200px * var(--ui-scale)); }
  svg { display: block; overflow: visible; position: absolute; }
  .chart { position: relative; }
  text { fill: var(--text-faint); font-size: var(--fs-xs); font-family: var(--font); font-variant-numeric: tabular-nums; }
</style>

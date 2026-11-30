<script lang="ts">
  import { headingLayout } from "../heading";
  let { text }: { text: string } = $props();
  const id = $props.id();
  const layout = $derived(headingLayout(text));
</script>

<span class="accessible">{text}</span>
{#if layout}
<svg viewBox={`-2 -1 ${layout.width + 4} 28`} style:--title-aspect={(layout.width + 4) / 28} aria-hidden="true" fill="none">
  <defs>
    <linearGradient id={id} gradientUnits="userSpaceOnUse" x1="0" y1="0" x2="0" y2="24">
      <stop stop-color="var(--heading-metal-top)" />
      <stop offset=".45" stop-color="var(--heading-metal-mid)" />
      <stop offset=".52" stop-color="var(--heading-metal-low)" />
      <stop offset="1" stop-color="var(--heading-metal-top)" />
    </linearGradient>
  </defs>
  <g stroke={`url(#${id})`} stroke-width="1.7" stroke-linejoin="bevel" stroke-linecap="square">
    {#each layout.glyphs as g}{#if g.d}<path d={g.d} transform={`translate(${g.x} 0)`} />{/if}{/each}
  </g>
</svg>
{:else}<span class="fallback" aria-hidden="true">{text}</span>{/if}

<style>
  svg { --title-aspect: 1; display: block; width: calc(var(--heading-height) * var(--title-aspect)); max-width: 100%; height: auto; }
  .fallback { font: var(--heading-height)/1.2 var(--mono); letter-spacing: .08em; text-transform: uppercase; }
  .accessible { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
</style>

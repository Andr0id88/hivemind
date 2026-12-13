<script lang="ts">
  import claude from "../../assets/agents/claude.svg?raw";
  import codex from "../../assets/agents/codex.svg?raw";
  import copilot from "../../assets/agents/copilot.svg?raw";
  import gemini from "../../assets/agents/gemini.svg?raw";
  import opencode from "../../assets/agents/opencode.svg?raw";

  // framed: the mark inside the same chamfered casing as Icon's framed
  // glyphs, so a provider row lines up with a view row.
  let { agent, framed = false }: { agent: string; framed?: boolean } = $props();
  const marks: Record<string, string> = { claude, codex, copilot, gemini, opencode };
  const id = $props.id();
</script>

<!-- Trusted bundled provider artwork. The enclosing control supplies its readable name. -->
<span class="agent-icon" class:framed data-agent={agent} aria-hidden="true">
  {#if framed}
    <svg class="frame" viewBox="0 0 36 36" fill="none" stroke="currentColor" stroke-width=".8" stroke-linecap="square" stroke-linejoin="miter">
      <defs><linearGradient id={id} x1="0" y1="0" x2="1" y2="1"><stop stop-color="var(--bg-raised)"/><stop offset=".55" stop-color="var(--bg)"/><stop offset="1" stop-color="var(--bg-panel)"/></linearGradient></defs>
      <path class="casing" fill={`url(#${id})`} d="M8 1h20l7 7v20l-7 7H8l-7-7V8Z"/>
      <path class="edge" d="M3 14V9l6-6h17M33 23v4l-6 6H17"/>
    </svg>
  {/if}
  {#if marks[agent]}{@html marks[agent]}{:else}?{/if}
</span>

<style>
  .agent-icon { display: inline-flex; align-items: center; justify-content: center; width: calc(20px * var(--ui-scale)); height: calc(20px * var(--ui-scale)); flex: none; color: var(--text); }
  .agent-icon :global(svg:not(.frame)) { display: block; width: 100%; height: 100%; fill: currentColor; }
  .framed { position: relative; width: calc(28px * var(--ui-scale)); height: calc(28px * var(--ui-scale)); }
  .framed :global(svg:not(.frame)) { position: relative; width: calc(18px * var(--ui-scale)); height: calc(18px * var(--ui-scale)); }
  .frame { position: absolute; inset: 0; width: 100%; height: 100%; color: var(--text-dim); }
  .casing { stroke: var(--border); }
  .edge { opacity: .55; }
</style>

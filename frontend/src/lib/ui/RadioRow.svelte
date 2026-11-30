<script lang="ts" generics="T extends string">
  import type { Snippet } from "svelte";

  // One choice out of a few, all visible: a single Tab stop, arrows (or h / l)
  // move and choose. Each option may show the letter its owner binds to it.
  type Option = { value: T; label: string; key?: string;
    /** The full name, where the label is shortened to fit. */
    name?: string };
  let { options, value = $bindable(), label, onchange, lead, autofocus = false, launch = false }: {
    options: Option[]; value: T; label: string; onchange?: (value: T) => void;
    lead?: Snippet<[Option]>; autofocus?: boolean;
    /** Marks the options for a form whose Enter submits instead of re-choosing. */
    launch?: boolean;
  } = $props();
  let row: HTMLDivElement;

  function choose(v: T, focus = false) {
    if (focus) row.querySelector<HTMLElement>(`[data-value="${CSS.escape(v)}"]`)?.focus();
    if (v === value) return;
    value = v;
    onchange?.(v);
  }

  function key(e: KeyboardEvent) {
    if (e.ctrlKey || e.altKey || e.metaKey || e.isComposing) return;
    const at = options.findIndex((o) => o.value === value);
    const to = e.key === "ArrowRight" || e.key === "l" ? at + 1
      : e.key === "ArrowLeft" || e.key === "h" ? at - 1
      : e.key === "Home" ? 0 : e.key === "End" ? options.length - 1 : null;
    if (to === null) return;
    e.preventDefault(); e.stopPropagation();
    choose(options[(to + options.length) % options.length].value, true);
  }
</script>

<!-- The checked option is the Tab stop. -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions, a11y_interactive_supports_focus -->
<div class="row" role="radiogroup" aria-label={label} bind:this={row} onkeydown={key}>
  {#each options as o (o.value)}
    <button type="button" role="radio" class:on={value === o.value} aria-checked={value === o.value} tabindex={value === o.value ? 0 : -1}
      data-value={o.value} aria-label={o.name} title={o.name} data-autofocus={autofocus && value === o.value ? "" : undefined} data-launch={launch ? "" : undefined}
      aria-keyshortcuts={o.key ? `${o.key.toUpperCase()} Alt+${o.key.toUpperCase()}` : undefined} onclick={() => choose(o.value)}>
      {#if lead}{@render lead(o)}{/if}<span class="name">{o.label}</span>{#if o.key}<kbd aria-hidden="true">{o.key.toUpperCase()}</kbd>{/if}
    </button>
  {/each}
</div>

<style>
  .row { display: grid; grid-template-columns: repeat(auto-fit, minmax(calc(118px * var(--ui-scale)), 1fr)); gap: var(--sp-2); padding: var(--sp-2); min-width: 0; background: var(--bg); border: 1px solid var(--border-soft); border-radius: var(--r-md); }
  button { min-width: 0; min-height: var(--control-h); display: flex; align-items: center; gap: var(--sp-3); padding: var(--sp-2) var(--sp-4); font: inherit; font-size: var(--fs-sm); color: var(--text-dim); background: transparent; border: 0; border-radius: var(--r-sm); cursor: pointer; text-align: left; }
  button:hover { color: var(--text); }
  button.on { color: var(--text); background: var(--surface-menu-selected); box-shadow: var(--shadow-choice); }
  button.on kbd { color: var(--accent); border-color: var(--border-choice); }
  button:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  kbd { margin-left: auto; flex: none; }
  button:not(.on) kbd { opacity: .7; }
  button :global(.lead) { flex: none; }
</style>

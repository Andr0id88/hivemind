<script lang="ts" generics="T extends string | number">
  let { options, value = $bindable(), label }: { options: { value: T; label: string }[]; value: T; label: string } = $props();
</script>

<div class="seg" role="group" aria-label={label}>
  {#each options as o (o.value)}
    <button type="button" class:on={value === o.value} aria-pressed={value === o.value} onclick={() => (value = o.value)}>{o.label}</button>
  {/each}
</div>

<style>
  /* In a narrow pane the options go on to a second line rather than past its edge. */
  .seg { display: inline-flex; flex-wrap: wrap; gap: var(--sp-1); padding: var(--sp-1); max-width: 100%; background: var(--bg); border: 1px solid var(--border-soft); border-radius: var(--r-md); }
  button { font: inherit; font-size: var(--fs-sm); color: var(--text-dim); background: transparent; border: 0; border-radius: var(--r-sm); min-height: var(--control-h-sm); padding: var(--sp-2) var(--sp-5); cursor: pointer; white-space: nowrap; }
  button:hover { color: var(--text); }
  button.on { background: var(--surface-selected); box-shadow: var(--shadow-selected); color: var(--text); }
  button:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
</style>

<script lang="ts">
  import type { Snippet } from "svelte";
  import type { HTMLButtonAttributes } from "svelte/elements";

  type Props = HTMLButtonAttributes & {
    variant?: "default" | "primary" | "ghost";
    size?: "md" | "sm";
    children: Snippet;
  };
  let { variant = "default", size = "md", type = "button", class: cls = "", children, ...rest }: Props = $props();
</script>

<button class="btn {variant} {size} {cls}" {type} {...rest}>{@render children()}</button>

<style>
  .btn { font: inherit; font-size: var(--fs-sm); font-weight: 500; color: var(--text); background: var(--surface-button); box-shadow: var(--shadow-control); border: 1px solid var(--border-soft);
    border-radius: var(--r-md); min-height: var(--control-h); padding: var(--sp-2) var(--sp-6); cursor: pointer; display: inline-flex; align-items: center; justify-content: center; gap: var(--sp-3); }
  .btn:hover:not(:disabled) { color: var(--text); border-color: var(--border); }
  .btn:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
  .btn:disabled { opacity: 0.5; cursor: default; }
  .sm { min-height: var(--control-h-sm); padding: var(--sp-1) var(--sp-4); }
  .primary { background: var(--surface-primary); border-color: var(--accent-fill); color: var(--on-accent); }
  .primary:hover:not(:disabled) { color: var(--on-accent); border-color: var(--accent); }
  .ghost { box-shadow: none; background: transparent; border-color: transparent; color: var(--text-dim); }
  .ghost:hover:not(:disabled) { background: var(--bg-hover); border-color: transparent; }
  /* A shortcut hint inside a button reads in the button's own colour. */
  .btn :global(kbd) { color: inherit; background: transparent; border-color: currentColor; opacity: 0.7; }
</style>

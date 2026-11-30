<script lang="ts">
  import { keys } from "../keys/keys.svelte";
  import { label } from "../keys/bindings";
  import Button from "./Button.svelte";
  let { title, description, action, onaction, command = "", primary = false, compact = false }:
    { title: string; description: string; action?: string; onaction?: () => void; command?: string; primary?: boolean; compact?: boolean } = $props();
  const shortcut = $derived(command ? label(keys.keysFor(command).find(k => k.startsWith("leader ")) ?? keys.keysFor(command)[0] ?? "") : "");
</script>

<div class="empty-state" class:compact>
  <h3>{title}</h3>
  <p>{description}</p>
  {#if action && onaction}<div class="action"><Button variant={primary ? "primary" : "default"} onclick={onaction}>{action}{#if shortcut}<kbd>{shortcut}</kbd>{/if}</Button>{#if !shortcut}<span><kbd>Tab</kbd> to action · <kbd>Enter</kbd> select</span>{/if}</div>{/if}
</div>

<style>
  .empty-state { padding: var(--sp-15); border: 1px solid var(--border-soft); border-radius: var(--r-lg); background: var(--surface-panel); box-shadow: var(--shadow-panel); min-width: 0; }
  h3 { margin: 0; color: var(--text); font-size: var(--fs-lg); font-weight: 600; }
  p { margin: var(--sp-4) 0 0; color: var(--text-dim); font-size: var(--fs-sm); max-width: calc(560px * var(--ui-scale)); line-height: 1.7; overflow-wrap: anywhere; }
  .action { margin-top: var(--sp-8); display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-6); }
  .action span { color: var(--text-faint); font-size: var(--fs-xs); }
  .compact { padding: var(--sp-7); box-shadow: none; background: transparent; }
</style>

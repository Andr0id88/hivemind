<script lang="ts">
  import { tick, untrack } from 'svelte';
  import type { Problem } from './api/brain';
  import BrainGraph from '../views/BrainGraph.svelte';
  import { popup } from './popups.svelte';
  import { keys } from './keys/keys.svelte';

  let { active = true, onopen, focusPath = '', health }: { active?: boolean; onopen: (path: string) => void; focusPath?: string; health: Problem[] | null } = $props();
  let expanded = $state(false), frame: HTMLElement | undefined = $state(), toggle: HTMLButtonElement | undefined = $state();
  function leaveExpanded(){if(frame?.matches(':popover-open'))frame.hidePopover();expanded=false;}
  async function collapse() { leaveExpanded(); await tick(); toggle?.focus({ preventScroll: true }); }
  async function expand() { keys.reset(); expanded = true; await tick(); if(!expanded||!active||!frame?.isConnected)return; frame.showPopover(); toggle?.focus({ preventScroll: true }); }
  $effect(() => { if (!active) untrack(leaveExpanded); });
  // This is one mounted graph. Expanding changes only its container geometry.
  // Make the surrounding app inert while expanded, restoring each prior state.
  $effect(() => {
    if (!expanded || !frame) return;
    const surface = untrack(() => popup(frame!)), siblings: { element: HTMLElement; inert: boolean }[] = [];
    let child: HTMLElement = frame;
    while (child.parentElement) {
      for (const node of child.parentElement.children) if (node !== child && node instanceof HTMLElement) { siblings.push({ element: node, inert: node.inert }); node.inert = true; }
      child = child.parentElement;
      if (child === document.body) break;
    }
    return () => { for (const { element, inert } of siblings) element.inert = inert; surface.destroy(); };
  });
  function key(e: KeyboardEvent) {
    if (!expanded) return;
    e.stopPropagation();
    if (e.defaultPrevented) return;
    if (e.key === 'Escape') { e.preventDefault(); void collapse(); }
    if (e.key === 'Tab') {
      const controls = [...(frame?.querySelectorAll<HTMLElement>('button:not(:disabled), input:not(:disabled), select:not(:disabled), a[href], [tabindex="0"]') ?? [])].filter(el => el.getClientRects().length && !el.closest('[inert]'));
      const index = controls.indexOf(document.activeElement as HTMLElement);
      if (index < 0 || (e.shiftKey ? index === 0 : index === controls.length - 1)) { e.preventDefault(); (e.shiftKey ? controls.at(-1) : controls[0])?.focus(); }
    }
  }
  function open(path: string) { leaveExpanded(); onopen(path); }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<section class="memory-map" class:expanded popover={expanded?'manual':undefined} role={expanded ? 'dialog' : 'region'} aria-modal={expanded ? true : undefined} aria-label="Memory map" bind:this={frame} onkeydown={key}>
  <header><div><span class="eyebrow">Memory map</span><h3>A living map of what you know</h3><p>Click or Tab into the map to pan and zoom.</p></div><button class="expand" bind:this={toggle} onclick={() => expanded ? collapse() : expand()} aria-expanded={expanded}>{expanded ? 'Return to page' : 'Expand map'}{#if expanded}<kbd>Esc</kbd>{/if}</button></header>
  <div class="graph-frame"><BrainGraph contained {active} {focusPath} healthData={health} onopen={open} onescape={expanded ? collapse : undefined}/></div>
</section>

<style>
  .memory-map { display: flex; flex-direction: column; min-width: 0; overflow: hidden; border: 1px solid var(--border); border-radius: var(--r-lg); background: var(--surface-panel); }
  header { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-6); padding: var(--sp-8); }
  .eyebrow { color: var(--text-faint); font: var(--fs-xs) var(--mono); text-transform: uppercase; letter-spacing: .08em; }
  h3 { font-size: var(--fs-lg); font-weight: 500; margin: var(--sp-2) 0 0; }
  header p { color: var(--text-faint); font-size: var(--fs-xs); margin: var(--sp-2) 0 0; }
  .expand { flex: none; display: flex; align-items: center; gap: var(--sp-3); font: var(--fs-xs) var(--font); padding: var(--sp-3) var(--sp-4); min-height: var(--control-h); border: 1px solid var(--border); border-radius: var(--r-md); color: var(--text); background: var(--surface-button); cursor: pointer; }
  .graph-frame { height: clamp(400px, 36vw, 580px); padding-inline: var(--sp-3); min-width: 0; min-height: 0; }
  .graph-frame :global(.stage) { border: 0; border-radius: 0; }
  .expanded { margin:0;padding:0;width:auto;height:auto;max-width:none;max-height:none;color:var(--text);position: fixed; inset: var(--sp-5); z-index: 55; background: var(--surface-dialog); box-shadow: var(--shadow-dialog); }
  .expanded::backdrop{background:var(--scrim)}
  .expanded .graph-frame { flex: 1; height: auto; }
  @media (max-width: 750px) { header { padding: var(--sp-5); gap: var(--sp-4); } h3 { font-size: var(--fs-md); } .graph-frame { height: 450px; } }
</style>

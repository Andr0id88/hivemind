<script lang="ts">
  import { onMount, tick, type Snippet } from "svelte";
  import { changeSelect, menuStep } from "../keys/menu";
  import { popup } from "../popups.svelte";
  import Button from "./Button.svelte";

  let { title, children, onclose, busy = false, restoreFocus = true, onkey, wide = false, fullscreen = false, workspace = false, minimized = false, ontoggleMinimized, heading, flush = false, centered = false, width, height }: {
    title: string; children: Snippet; onclose: () => void; busy?: boolean; restoreFocus?: boolean;
    onkey?: (e: KeyboardEvent) => boolean; wide?: boolean; fullscreen?: boolean;
    workspace?: boolean;
    minimized?: boolean; ontoggleMinimized?: () => void;
    heading?: Snippet; flush?: boolean; centered?: boolean;
    /** Stable frame height, clamped to the viewport. Children manage their own scrolling. */
    width?: string; height?: string;
  } = $props();
  let box: HTMLDivElement | undefined = $state();
  let from: HTMLElement | null = null;
  let wasMinimized: boolean | undefined;
  let workspaceLeft = $state(0);

  // Change presentation without unmounting children (a recorder may be active).
  $effect(() => {
    if (wasMinimized === undefined) { wasMinimized = minimized; return; }
    if (minimized === wasMinimized) return;
    wasMinimized = minimized;
    const timer = setTimeout(() => {
      if (minimized) {
        if (from?.isConnected && from !== document.body) from.focus();
        else document.querySelector<HTMLElement>("main")?.focus({ preventScroll: true });
      } else (box?.querySelector<HTMLElement>("[data-autofocus]:not(:disabled)") ?? controls()[0] ?? box)?.focus();
    }, 0);
    return () => clearTimeout(timer);
  });

  function controls() {
    return [...(box?.querySelectorAll<HTMLElement>('button, summary, input, select, textarea, a[href], [tabindex="0"]') ?? [])]
      .filter((el) => !el.matches(":disabled") && el.getClientRects().length > 0);
  }

  // Disabling a focused form control can move focus to the page. Keep
  // Escape and Tab inside the dialog while an operation is in progress.
  $effect(() => {
    if (minimized) return;
    if (busy) queueMicrotask(() => box?.focus());
    else if (box && document.activeElement === box) queueMicrotask(() => controls()[0]?.focus());
  });

  onMount(() => {
    const main = document.querySelector('main');
    const measureWorkspace = () => { const left=main?.getBoundingClientRect().left??0;workspaceLeft=innerWidth>=1100&&left<innerWidth/3?Math.max(0,left):0; };
    const observer = new ResizeObserver(measureWorkspace);
    if(workspace){if(main)observer.observe(main);observer.observe(document.documentElement);measureWorkspace();}
    from = document.activeElement as HTMLElement | null;
    // Replacing a focused control (for example Stop → Record again) can
    // leave focus on body. Keep dialog shortcuts and Tab working there.
    const orphanedKey = (e: KeyboardEvent) => {
      if (!minimized && e.target === document.body && !e.defaultPrevented) key(e);
    };
    window.addEventListener("keydown", orphanedKey, true);
    // Hand off focus after mount, before another keystroke can reach the
    // opener. Keep any more specific focus chosen by the dialog itself.
    queueMicrotask(async () => {
      // The parent calls showPopover after mounting its children. Controls
      // in the top layer cannot receive focus until that call completes.
      if (box?.closest("[popover]")) await tick();
      if (minimized || !box?.isConnected) return;
      const active = document.activeElement;
      if (!box.contains(active) || active === box)
        (box.querySelector<HTMLElement>("[data-autofocus]:not(:disabled)") ?? controls()[0] ?? box).focus();
    });
    return () => {
      observer.disconnect();
      window.removeEventListener("keydown", orphanedKey, true);
      if (!restoreFocus) return;
      setTimeout(() => {
        const active = document.activeElement;
        if (active && active !== document.body && !box?.contains(active)) return;
        if (from?.isConnected && from !== document.body) from.focus();
        else document.querySelector<HTMLElement>("main")?.focus({ preventScroll: true });
      }, 0);
    };
  });

  function key(e: KeyboardEvent) {
    // Dialog input belongs to the dialog, including printable keys such as
    // / (Shift+7 on Norwegian layouts). Do not leak it to view shortcuts.
    e.stopPropagation();
    if (changeSelect(e)) return;
    if (onkey?.(e)) return;
    const step = menuStep(e);
    if (step !== null && (e.target as HTMLElement).closest("button")) {
      const all = controls();
      const current = all.indexOf(document.activeElement as HTMLElement);
      e.preventDefault(); e.stopPropagation();
      all[Math.max(0, Math.min(all.length - 1, current + step))]?.focus();
      return;
    }
    if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); if (!busy) onclose(); }
    if (e.key === "Tab" && !minimized) {
      const all = controls();
      const current = all.indexOf(document.activeElement as HTMLElement);
      if (!all.length || current < 0 || (e.shiftKey ? current === 0 : current === all.length - 1)) {
        e.preventDefault();
        (e.shiftKey ? all.at(-1) : all[0])?.focus();
      }
    }
  }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="scrim" class:workspace class:fullscreen class:minimized class:centered onclick={() => { if (!busy && !minimized) onclose(); }}>
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
  <div use:popup class="box popup-surface" class:workspace class:wide class:fullscreen class:flush class:bounded={!!height} style:width={workspace?`calc(100% - ${workspaceLeft}px)`:width} style:height={fullscreen ? undefined : height} role="dialog" aria-label={title} aria-modal={!minimized} tabindex="-1" bind:this={box} onkeydown={key} onclick={(e) => e.stopPropagation()}>
    <header>{#if heading}{@render heading()}{:else}<h2>{title}</h2>{/if}{#if ontoggleMinimized}<div class="window-actions"><Button size="sm" onclick={ontoggleMinimized} disabled={busy} aria-expanded={!minimized}>{minimized ? "Restore" : "Minimize"}</Button>{#if minimized}<Button size="sm" onclick={onclose} disabled={busy}>Close</Button>{/if}</div>{:else if !busy}<kbd class="escape" aria-hidden="true">Esc</kbd>{/if}</header>
    {@render children()}
  </div>
</div>

<style>
  .scrim { position: fixed; inset: 0; z-index: 50; background: var(--scrim); display: flex; justify-content: center; align-items: flex-start; padding: 15vh var(--sp-5) var(--sp-5); }
  .box { position: relative; isolation: isolate; width: min(calc(560px * var(--ui-scale)), 100%); max-height: calc(85vh - var(--sp-5)); overflow-y: auto; padding: var(--sp-12); background: var(--surface-dialog); border: 1px solid var(--border-dialog); border-radius: var(--r-xl); box-shadow: var(--shadow-dialog); }
  .scrim.centered { align-items: center; padding: var(--sp-5); }
  .centered .box { max-height: calc(100dvh - var(--sp-10)); }
  .box.bounded { display: flex; flex-direction: column; overflow: hidden; }
  .bounded > header { flex-shrink: 0; }
  .box.flush { padding: 0; }
  .flush > header { padding: var(--sp-12); margin-bottom: 0; }
  .box:focus { outline: none; }
  header { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-6); margin-bottom: var(--sp-10); }
  h2 { margin: 0; min-width: 0; overflow-wrap: anywhere; font-size: var(--fs-dialog-title); font-weight: 550; letter-spacing: -0.025em; }
  .escape { color: var(--text-faint); }
  .window-actions { display: flex; gap: var(--sp-3); }
  .box.wide { width: min(calc(1100px * var(--ui-scale)), 100%); }
  .scrim.workspace{padding:0;justify-content:flex-end;align-items:stretch}.box.workspace{max-height:100dvh;height:100dvh;border-radius:0;padding:var(--sp-10);background:var(--surface-workspace),var(--bg);container:build-dashboard/inline-size}.workspace>header{align-items:start;margin-bottom:var(--sp-6)}.workspace>header .escape{display:none}
  .scrim.fullscreen { padding: 0; align-items: stretch; }
  .box.fullscreen { width: 100%; height: 100%; max-height: none; border: 0; border-radius: 0; display: flex; flex-direction: column; padding: var(--sp-8); }
  .fullscreen header { flex-shrink: 0; }
  .scrim.minimized { z-index: 35; background: transparent; pointer-events: none; padding: var(--sp-5); justify-content: flex-end; }
  .minimized .box { pointer-events: auto; width: min(calc(360px * var(--ui-scale)), 100%); max-height: calc(100vh - var(--sp-10)); padding: var(--sp-6); }
  .minimized header { margin-bottom: var(--sp-4); }
  .minimized h2 { font-size: var(--fs-md); }
  @media (max-width: 600px) { .box { padding: var(--sp-8); } }
</style>

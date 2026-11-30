<script lang="ts">
  // Who needs you, for when the full sidebar is not on screen: a pill in the
  // title bar, or a bell in the icon rail, opening the same list.
  import { openSession } from "./nav.svelte";
  import { inbox } from "./inbox.svelte";
  import Icon from "./ui/Icon.svelte";
  import { popup } from "./popups.svelte";
  import { menuStep } from "./keys/menu";

  let { variant, preview, previewID, previewOpen=false, onmenuchange }: {
    variant:"pill"|"bell"; preview?:(node:HTMLElement)=>{destroy:()=>void}; previewID?:string; previewOpen?:boolean; onmenuchange?:(open:boolean)=>void;
  } = $props();
  const attachPreview=(node:HTMLElement)=>preview?.(node);
  let open = $state(false);
  $effect(()=>onmenuchange?.(open));
  let root: HTMLElement | undefined = $state();

  const n = $derived(inbox.waiting.length);
  const attentionLabel = $derived(inbox.error
    ? n ? `Needs you: ${n}. Last known state; could not refresh attention` : "Attention unavailable"
    : inbox.discovery?.error ? n ? `Needs you: ${n} reported. Codex discovery unavailable; requests may be incomplete` : "Attention incomplete: Codex discovery unavailable"
    : !inbox.loaded ? "Reading attention…" : `Needs you: ${n}`);
  const summary = $derived(inbox.error
    ? n ? `${n} waiting · last known state` : "Attention unavailable"
    : inbox.discovery?.error ? n ? `${n} reported · requests incomplete` : "Attention incomplete"
    : !inbox.loaded ? "Reading attention…" : n ? `${n} need${n === 1 ? "s" : ""} you` : "Nobody needs you");

  function outside(e: PointerEvent) {
    if (open && root && !root.contains(e.target as Node)) open = false;
  }

  // Opened, it takes the keyboard: the first one, ↑ ↓ between them, Esc
  // closes back onto the button.
  const entries = () => [...(root?.querySelectorAll<HTMLElement>(".pop .item") ?? [])];
  $effect(() => { if (open) setTimeout(() => entries()[0]?.focus(), 0); });
  function key(e: KeyboardEvent) {
    if (!open) return;
    const all = entries();
    const i = all.indexOf(document.activeElement as HTMLElement);
    const step = e.key === "ArrowDown" ? 1 : e.key === "ArrowUp" ? -1 : menuStep(e);
    if (step !== null) {
      e.preventDefault(); e.stopPropagation();
      all[Math.max(0, Math.min(all.length - 1, i + step))]?.focus();
    } else if (e.key === "Escape") {
      e.preventDefault(); e.stopPropagation();
      open = false;
      root?.querySelector<HTMLElement>(".trigger")?.focus();
    }
  }
</script>

<svelte:window onpointerdown={outside} />

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="needs {variant}" bind:this={root} onkeydown={key} onfocusout={(e) => { if (!root?.contains(e.relatedTarget as Node)) open = false; }}>
  <button type="button" use:attachPreview class="trigger" class:waiting={n > 0 || !!inbox.error || !!inbox.discovery?.error} class:unseen={inbox.unacknowledged} aria-expanded={open||previewOpen} aria-haspopup={open?"menu":preview?"dialog":"menu"} aria-controls={previewOpen?previewID:undefined} onclick={() => { open = !open; if (open) inbox.acknowledge(); }}
    title={preview?undefined:summary} aria-label={attentionLabel}>
    {#if variant === "bell"}
      <Icon name="bell" />{#if n}<span class="count">{n}</span>{:else if inbox.error||inbox.discovery?.error}<span class="count" aria-hidden="true">!</span>{/if}
    {:else}
      <span class="dot" aria-hidden="true">●</span> {summary}
    {/if}
  </button>
  {#if open}
    <div use:popup class="pop popup-surface" role="menu">
      {#if inbox.error}<p class="none" role="status">{n ? "Could not refresh attention. Showing last known state." : "Attention unavailable"}</p>
      {:else if inbox.discovery?.error}<p class="none" role="status">Codex discovery unavailable. Reported requests are shown; attention may be incomplete.</p>
      {:else if !inbox.loaded}<p class="none" role="status">Reading attention…</p>
      {:else if !n}<p class="none">Nobody is waiting.</p>{/if}
      {#each inbox.waiting.slice(0, 8) as i (i.agent + i.session)}
        <button type="button" role="menuitem" class="item menu-row" title="{i.why} · {i.project}"
          onclick={() => { open = false; inbox.show(i).catch(() => openSession(i.agent, i.session)); }}>
          <span class="sw" style="background: var(--agent-{i.agent})"></span>
          <span class="nm">{i.title || i.project.split("/").pop()}<small class:ask={i.state === "permission"}>{i.why}</small></span>
        </button>
      {/each}
    </div>
  {/if}
</div>

<style>
  .needs { position: relative; }
  .trigger { font: inherit; cursor: pointer; border: 1px solid transparent; background: var(--bg-raised); color: var(--warn); border-radius: var(--r-pill); }
  .pill .trigger { height: calc(24px * var(--ui-scale)); padding: 0 var(--sp-5); font-size: var(--fs-xs); white-space: nowrap; }
  .pill .trigger:hover { border-color: var(--warn); }
  .bell .trigger { position: relative; display: flex; align-items: center; justify-content: center; width: calc(36px * var(--ui-scale)); height: calc(32px * var(--ui-scale));
    background: none; color: var(--text-dim); border-radius: var(--r-md); }
  .bell .trigger:hover { background: var(--bg-hover); color: var(--text); }
  .bell .trigger.waiting { color: var(--sidebar-attention); }
  .bell .trigger.unseen::after { content: ""; position: absolute; inset: 0; border: 1px solid var(--sidebar-attention); border-radius: var(--r-md); pointer-events: none; animation: attention 3.6s ease-in-out infinite; }
  @keyframes attention { 0%, 100% { opacity: .08; transform: scale(1); } 50% { opacity: .32; transform: scale(1.04); } }
  .bell .count { background: var(--sidebar-attention-bg); color: var(--sidebar-attention); border: 1px solid var(--sidebar-attention-border); border-radius: var(--r-sm); }
  .count { position: absolute; top: 0; right: 0; min-width: var(--sp-8); padding: 0 var(--sp-1); border-radius: var(--r-pill); background: var(--warn); color: var(--bg);
    font-size: var(--fs-2xs); font-weight: 700; line-height: 1.4; text-align: center; }
  .dot { font-size: var(--fs-2xs); }
  .pop { position: absolute; z-index: 30; top: calc(100% + var(--sp-2)); min-width: calc(260px * var(--ui-scale)); max-width: calc(360px * var(--ui-scale));
    background: var(--surface-dialog); border: 1px solid var(--border-dialog); border-radius: var(--r-lg); box-shadow: var(--shadow-dialog); padding: var(--sp-2); display: flex; flex-direction: column; gap: var(--sp-1); }
  .pill .pop { right: 0; }
  .bell .pop { left: calc(100% + var(--sp-3)); top: 0;
    min-width: min(calc(260px * var(--ui-scale)), calc(100vw - var(--sidebar-rail-width) - var(--sp-5)));
    max-width: min(calc(360px * var(--ui-scale)), calc(100vw - var(--sidebar-rail-width) - var(--sp-5))); }
  .item { font: inherit; display: flex; gap: var(--sp-4); align-items: center; text-align: left; min-height: var(--menu-row-h); padding: var(--sp-5) var(--sp-6); border: 0; border-radius: var(--r-md); background: none; color: var(--text-dim); cursor: pointer; }
  .item:hover, .item:focus-visible { background: var(--surface-menu-selected); color: var(--text); }
  .sw { width: var(--sp-1); align-self: stretch; border-radius: var(--r-sm); }
  .nm { flex: 1; min-width: 0; }
  .nm small { display: block; color: var(--text-faint); font-size: var(--fs-xs); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .nm small.ask { color: var(--warn); }
  .none { margin: 0; padding: var(--sp-3) var(--sp-4); color: var(--text-faint); font-size: var(--fs-sm); overflow-wrap: anywhere; }
</style>

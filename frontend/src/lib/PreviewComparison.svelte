<script lang="ts">
  import { tick, untrack } from 'svelte';
  import { previews } from './previews.svelte';
  import PreviewImage from './PreviewImage.svelte';
  import Button from './ui/Button.svelte';
  import Select from './ui/Select.svelte';
  import Notice from './ui/Notice.svelte';
  import { clamp, type ImageCamera } from './preview-view';
  let left: PreviewImage | undefined = $state(), right: PreviewImage | undefined = $state();
  let linked=$state(true);
  let active=$state<'left'|'right'>('left');
  const focused = $derived(active === 'left' ? left : right);
  const canWipe = $derived(!!left?.ready() && !!right?.ready());
  let overlay = $state(false);
  const wiping = $derived(overlay && canWipe);
  let split = $state(50);
  let slider: HTMLDivElement | undefined = $state();
  let linkedRight: PreviewImage | undefined;
  $effect(() => {
    const target=right, source=left;
    if(linked && target && source && target!==linkedRight) { linkedRight=target; untrack(()=>changed('left',source.currentCamera())); }
  });
  const set=untrack(()=>previews.set!);
  const leftIndex=untrack(()=>previews.index);
  const rightIndex=$derived(previews.compareIndex!);
  function changed(side:'left'|'right',view:ImageCamera) {
    if(previews.set?.id!==set.id || previews.compareIndex===null)return;
    const index=side==='left'?leftIndex:rightIndex, other=side==='left'?rightIndex:leftIndex;
    previews.updateView(set.id,set.items[index].name,{image:view});
    if(linked) {
      void (side==='left'?right:left)?.applyCamera(view);
      previews.updateView(set.id,set.items[other].name,{image:{...view}});
    }
  }
  function toggleLink() {
    linked=!linked;
    if(linked) {const view=focused?.currentCamera();if(view)changed(active,view);}
  }
  function focusPane(side: 'left' | 'right') {
    active = side;
    (side === 'left' ? left : right)?.focus();
  }

  export function action(name: string): boolean {
    if (name === 'paneA') focusPane('left');
    else if (name === 'paneB') focusPane('right');
    else if (name === 'sync') toggleLink();
    else if (name === 'wipe' && canWipe) {
      overlay = !overlay;
      void tick().then(() => {
        if (wiping) slider?.focus();
        else focused?.focus();
      });
    } else return focused?.action(name) ?? false;
    return true;
  }

  function dragSplit(event: PointerEvent) {
    if (!slider?.hasPointerCapture(event.pointerId)) return;
    const bounds = slider.parentElement!.getBoundingClientRect();
    split = clamp(100 * (event.clientX - bounds.left) / bounds.width, 0, 100);
  }
  function startSplit(event: PointerEvent) {
    if (!slider || event.button !== 0 || !event.isPrimary) return;
    event.preventDefault();
    slider.focus({ preventScroll: true });
    slider.setPointerCapture(event.pointerId);
    dragSplit(event);
  }
  function splitKey(event: KeyboardEvent) {
    if (event.ctrlKey || event.metaKey || event.altKey || event.shiftKey || event.isComposing) return;
    switch (event.key) {
      case 'Home': split = 0; break;
      case 'End': split = 100; break;
      case 'PageUp': split = Math.min(100, split + 10); break;
      case 'PageDown': split = Math.max(0, split - 10); break;
      case 'ArrowRight': case 'ArrowUp': split = Math.min(100, split + 1); break;
      case 'ArrowLeft': case 'ArrowDown': split = Math.max(0, split - 1); break;
      default: return;
    }
    event.preventDefault();
    event.stopPropagation();
  }

  export function key(e:KeyboardEvent):boolean {
    if(e.ctrlKey||e.metaKey||e.altKey||e.isComposing||(e.target as HTMLElement).closest('input,select,textarea'))return false;
    if(e.key==='Escape') {previews.compare(null);e.preventDefault();e.stopPropagation();return true;}
    if((e.key==='p'||e.key==='P')&&previews.reviewing&&set.pick) {if(!e.repeat)void previews.togglePick(active==='left'?leftIndex:rightIndex);e.preventDefault();e.stopPropagation();return true;}
    return focused?.key(e) ?? false;
  }
</script>

<div class="comparison">
  <div class="comparison-tools">
    <Button size="sm" onclick={()=>previews.compare(null)}>Exit comparison</Button>
    <Button size="sm" aria-pressed={wiping} disabled={!canWipe} onclick={()=>action('wipe')}>Before / after</Button>
    <Button size="sm" aria-pressed={linked} onclick={toggleLink}>{linked?'Unlink pan & zoom':'Link pan & zoom'}</Button>
    <Select aria-label="Comparison image" value={rightIndex} onchange={value=>previews.compare(value)} options={set.items.flatMap((item,index)=>item.kind==='image'&&index!==leftIndex?[{value:index,label:item.title}]:[])} />
    <span class="hint"><strong>Keyboard: {active === 'left' ? 'A' : 'B'}</strong> · {linked?'Pan and zoom move both images.':'Each image moves independently.'}</span>
  </div>
  <div class="panes" class:wiping style="--split: {split}%">
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <section aria-label="First comparison image" class="pane before" class:active={active === 'left'} onfocusin={()=>active='left'} onpointerdown={()=>active='left'}>
      <div class="pane-heading"><button class="pane-title" aria-pressed={active === 'left'} title={set.items[leftIndex].title} onclick={()=>focusPane('left')}><strong>A</strong><span>{set.items[leftIndex].title}</span></button>{#if previews.reviewing&&set.pick}<Button size="sm" aria-pressed={previews.picks.includes(leftIndex)} onclick={()=>previews.togglePick(leftIndex)}>{previews.picks.includes(leftIndex)?'Unpick A':'Pick A'}</Button>{:else if previews.picks.includes(leftIndex)}<span>Picked</span>{/if}</div>
      {#key `${set.id}:${set.items[leftIndex].name}`}{#await previews.full(leftIndex)}<p role="status">Loading first image…</p>{:then src}<PreviewImage {src} title={set.items[leftIndex].title} initial={previews.views[set.items[leftIndex].name]?.image} onchange={view=>changed('left',view)} bind:this={left} picked={previews.picks.includes(leftIndex)} />{:catch}<Notice>The first comparison image is unavailable.</Notice>{/await}{/key}
    </section>
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <section aria-label="Second comparison image" class="pane after" class:active={active === 'right'} onfocusin={()=>active='right'} onpointerdown={()=>active='right'}>
      <div class="pane-heading"><button class="pane-title" aria-pressed={active === 'right'} title={set.items[rightIndex].title} onclick={()=>focusPane('right')}><strong>B</strong><span>{set.items[rightIndex].title}</span></button>{#if previews.reviewing&&set.pick}<Button size="sm" aria-pressed={previews.picks.includes(rightIndex)} onclick={()=>previews.togglePick(rightIndex)}>{previews.picks.includes(rightIndex)?'Unpick B':'Pick B'}</Button>{:else if previews.picks.includes(rightIndex)}<span>Picked</span>{/if}</div>
      {#key `${set.id}:${set.items[rightIndex].name}`}{#await previews.full(rightIndex)}<p role="status">Loading second image…</p>{:then src}<PreviewImage {src} title={set.items[rightIndex].title} initial={previews.views[set.items[rightIndex].name]?.image} onchange={view=>changed('right',view)} bind:this={right} picked={previews.picks.includes(rightIndex)} />{:catch}<Notice>The second comparison image is unavailable.</Notice>{/await}{/key}
    </section>
    {#if wiping}
      <div class="wipe-slider" bind:this={slider} role="slider" tabindex="0"
        aria-label="Before and after divider" aria-valuemin="0" aria-valuemax="100" aria-valuenow={Math.round(split)}
        aria-valuetext={`A ${Math.round(split)}%, B ${100 - Math.round(split)}%`}
        title="Drag or use the arrow keys to reveal either image"
        onpointerdown={startSplit} onpointermove={dragSplit} onkeydown={splitKey}>
        <span aria-hidden="true">
          <svg viewBox="0 0 24 24" width="65%" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M3 12h18M9 6l-6 6 6 6M15 6l6 6-6 6" />
          </svg>
        </span>
      </div>
    {/if}
  </div>
</div>

<style>
  .comparison { overflow:auto;flex:1;min-width:0;min-height:0;display:flex;flex-direction:column;gap:var(--sp-5); }
  .comparison-tools { flex-shrink:0;padding-bottom:var(--sp-4);border-bottom:1px solid var(--border-soft);display:flex;align-items:center;gap:var(--sp-4);flex-wrap:wrap; }
  .comparison-tools :global(.select-control) { max-width:min(100%, 28ch); }
  .comparison-tools :global(button[aria-pressed=true]) { border-color:var(--accent);background:var(--surface-menu-selected); }
  .hint { font-size:var(--fs-xs);color:var(--text-dim); }
  .panes { display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1fr);gap:var(--sp-6);flex:1;min-height:0; }
  .pane { display:flex;flex-direction:column;gap:var(--sp-4);min-height:0;min-width:0; }
  .pane-heading { border-bottom:1px solid var(--border-soft);padding-bottom:var(--sp-3);display:flex;align-items:center;justify-content:space-between;gap:var(--sp-3);font-size:var(--fs-sm); }
  .pane.active .pane-heading { border-color:var(--accent); }
  .hint { margin-left:auto; }
  .hint strong { color:var(--text); }
  .pane-title { display:flex;align-items:center;gap:var(--sp-3);min-width:0;background:transparent;color:var(--text);border:0;padding:0;font:inherit;cursor:pointer; }
  .pane-title:focus-visible { outline:2px solid var(--accent);outline-offset:2px; }
  .pane-title strong { display:grid;place-items:center;width:var(--control-h-sm);height:var(--control-h-sm);border-radius:var(--r-md);background:var(--bg-raised);flex-shrink:0; }
  .active .pane-title strong { background:var(--accent-fill);color:var(--on-accent); }
  .pane-title span { min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap; }
  .pane-heading :global(.btn) { flex-shrink:0; }
  .pane-heading>span { color:var(--ok);font-size:var(--fs-xs); }
  @media(max-width:750px) { .panes:not(.wiping) { grid-template-columns:minmax(0,1fr);grid-template-rows:minmax(calc(260px * var(--ui-scale)),1fr) minmax(calc(260px * var(--ui-scale)),1fr);overflow:auto; } }
  /* Both canvases keep their own camera and occupy exactly the same grid
     area. Clip the scrollports so either visible half can still pan and zoom. */
  .panes.wiping { grid-template-rows:auto auto minmax(160px,1fr);min-height:min-content;overflow:clip;gap:var(--sp-3); }
  .wiping .pane,.wiping .pane :global(.image-viewer) { display:contents; }
  .wiping .pane-heading { grid-row:1;min-width:0; }
  .wiping .before .pane-heading { grid-column:1; }
  .wiping .after .pane-heading { grid-column:2; }
  .wiping .pane :global(.image-tools) { grid-row:2;grid-column:1/-1; }
  .wiping .pane:not(.active) :global(.image-tools) { display:none; }
  .wiping .pane :global(.image-canvas) { grid-row:3;grid-column:1/-1;scrollbar-width:none; }
  .wiping .before :global(.image-canvas) { clip-path:inset(0 calc(100% - var(--split)) 0 0); }
  .wiping .after :global(.image-canvas) { clip-path:inset(0 0 0 var(--split)); }
  @media(max-width:550px) {
    .panes.wiping { grid-template-rows:auto auto auto minmax(160px,1fr); }
    .wiping .before .pane-heading { grid-column:1/-1; }
    .wiping .after .pane-heading { grid-column:1/-1;grid-row:2; }
    .wiping .pane :global(.image-tools) { grid-row:3; }
    .wiping .pane :global(.image-canvas),.panes.wiping .wipe-slider { grid-row:4; }
    .comparison-tools { gap:var(--sp-2); }
    .comparison-tools :global(.btn) { padding-inline:var(--sp-2); }
    .hint { display:none; }
  }
  .wipe-slider { grid-row:3;grid-column:1/-1;position:relative;left:var(--split);transform:translateX(-50%);width:var(--control-h);display:grid;place-items:center;cursor:ew-resize;touch-action:none;user-select:none; }
  .wipe-slider::before { content:"";position:absolute;inset-block:0;width:2px;background:var(--accent);outline:1px solid var(--bg); }
  .wipe-slider span { position:relative;display:grid;place-items:center;width:var(--control-h);height:var(--control-h);border:1px solid var(--accent);background:var(--bg-panel);color:var(--text);border-radius:var(--r-pill); }
  .wipe-slider:focus-visible { outline:none; }
  .wipe-slider:focus-visible span,.wipe-slider:hover span { background:var(--accent-fill);color:var(--on-accent);outline:2px solid var(--accent);outline-offset:2px; }
</style>

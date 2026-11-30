<script lang="ts">
  import { untrack } from 'svelte';
  import { previews } from './previews.svelte';
  import PreviewImage from './PreviewImage.svelte';
  import Button from './ui/Button.svelte';
  import Select from './ui/Select.svelte';
  import Notice from './ui/Notice.svelte';
  import type { ImageCamera } from './preview-view';
  let left: PreviewImage | undefined = $state(), right: PreviewImage | undefined = $state();
  let linked=$state(true);
  let active=$state<'left'|'right'>('left');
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
    if(linked) {const view=(active==='left'?left:right)?.currentCamera();if(view)changed(active,view);}
  }
  export function key(e:KeyboardEvent):boolean {
    if(e.ctrlKey||e.metaKey||e.altKey||e.isComposing||(e.target as HTMLElement).closest('input,select,textarea'))return false;
    if(e.key==='Escape') {previews.compare(null);e.preventDefault();e.stopPropagation();return true;}
    if((e.key==='p'||e.key==='P')&&previews.reviewing&&set.pick) {if(!e.repeat)void previews.togglePick(active==='left'?leftIndex:rightIndex);e.preventDefault();e.stopPropagation();return true;}
    return (active==='left'?left:right)?.key(e) ?? false;
  }
</script>

<div class="comparison">
  <div class="comparison-tools">
    <Button size="sm" onclick={()=>previews.compare(null)}>Exit comparison</Button>
    <Button size="sm" aria-pressed={linked} onclick={toggleLink}>{linked?'Unlink pan & zoom':'Link pan & zoom'}</Button>
    <Select aria-label="Comparison image" value={rightIndex} onchange={value=>previews.compare(value)} options={set.items.flatMap((item,index)=>item.kind==='image'&&index!==leftIndex?[{value:index,label:item.title}]:[])} />
    <span class="hint"><strong>Keyboard: {active === 'left' ? 'A' : 'B'}</strong> · {linked?'Pan and zoom move both images.':'Each image moves independently.'}</span>
  </div>
  <div class="panes">
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <section aria-label="First comparison image" class="pane" class:active={active === 'left'} onfocusin={()=>active='left'} onpointerdown={()=>active='left'}>
      <div class="pane-heading"><strong>A · {set.items[leftIndex].title}</strong>{#if previews.reviewing&&set.pick}<Button size="sm" aria-pressed={previews.picks.includes(leftIndex)} onclick={()=>previews.togglePick(leftIndex)}>{previews.picks.includes(leftIndex)?'Unpick A':'Pick A'}</Button>{:else if previews.picks.includes(leftIndex)}<span>Picked</span>{/if}</div>
      {#key `${set.id}:${set.items[leftIndex].name}`}{#await previews.full(leftIndex)}<p role="status">Loading first image…</p>{:then src}<PreviewImage {src} title={set.items[leftIndex].title} initial={previews.views[set.items[leftIndex].name]?.image} onchange={view=>changed('left',view)} bind:this={left} picked={previews.picks.includes(leftIndex)} />{:catch}<Notice>The first comparison image is unavailable.</Notice>{/await}{/key}
    </section>
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <section aria-label="Second comparison image" class="pane" class:active={active === 'right'} onfocusin={()=>active='right'} onpointerdown={()=>active='right'}>
      <div class="pane-heading"><strong>B · {set.items[rightIndex].title}</strong>{#if previews.reviewing&&set.pick}<Button size="sm" aria-pressed={previews.picks.includes(rightIndex)} onclick={()=>previews.togglePick(rightIndex)}>{previews.picks.includes(rightIndex)?'Unpick B':'Pick B'}</Button>{:else if previews.picks.includes(rightIndex)}<span>Picked</span>{/if}</div>
      {#key `${set.id}:${set.items[rightIndex].name}`}{#await previews.full(rightIndex)}<p role="status">Loading second image…</p>{:then src}<PreviewImage {src} title={set.items[rightIndex].title} initial={previews.views[set.items[rightIndex].name]?.image} onchange={view=>changed('right',view)} bind:this={right} picked={previews.picks.includes(rightIndex)} />{:catch}<Notice>The second comparison image is unavailable.</Notice>{/await}{/key}
    </section>
  </div>
</div>

<style>
  .comparison { flex:1;min-width:0;min-height:0;display:flex;flex-direction:column;gap:var(--sp-5); }
  .comparison-tools { padding-bottom:var(--sp-4);border-bottom:1px solid var(--border-soft);display:flex;align-items:center;gap:var(--sp-4);flex-wrap:wrap; }
  .comparison-tools :global(.select-control) { max-width:100%; }
  .hint { font-size:var(--fs-xs);color:var(--text-dim); }
  .panes { display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1fr);gap:var(--sp-6);flex:1;min-height:0; }
  .pane { display:flex;flex-direction:column;gap:var(--sp-4);min-height:0;min-width:0; }
  .pane-heading { border-bottom:1px solid var(--border-soft);padding-bottom:var(--sp-3);display:flex;align-items:center;justify-content:space-between;gap:var(--sp-3);font-size:var(--fs-sm); }
  .pane.active .pane-heading { border-color:var(--accent); }
  .hint { margin-left:auto; }
  .hint strong { color:var(--text); }
  strong { font-weight:550;overflow-wrap:anywhere; }
  .pane-heading>span { color:var(--ok);font-size:var(--fs-xs); }
  @media(max-width:750px) { .panes { grid-template-columns:minmax(0,1fr);grid-template-rows:minmax(calc(260px * var(--ui-scale)),1fr) minmax(calc(260px * var(--ui-scale)),1fr);overflow:auto; } }
</style>

<script lang="ts">
  import { tick } from 'svelte';
  import { previews } from './previews.svelte';
  import { previewItemLabel } from './preview-library';
  let broken = $state<Record<string, boolean>>({});
  let list: HTMLUListElement | undefined = $state();
  $effect(() => { void previews.index; void tick().then(()=>list?.querySelector('[aria-current="true"]')?.scrollIntoView({block:'nearest',inline:'nearest'})); });
  function key(e: KeyboardEvent) {
    if(e.ctrlKey || e.altKey || e.metaKey || e.isComposing) return;
    const items=[...(list?.querySelectorAll<HTMLButtonElement>('button') ?? [])];
    const index=items.indexOf(document.activeElement as HTMLButtonElement);
    let next:number;
    if(e.key==='ArrowDown'||e.key==='ArrowRight') next=Math.min(items.length-1,index+1);
    else if(e.key==='ArrowUp'||e.key==='ArrowLeft') next=Math.max(0,index-1);
    else if(e.key==='Home') next=0;
    else if(e.key==='End') next=items.length-1;
    else return;
    e.preventDefault();e.stopPropagation();items[next]?.focus();items[next]?.scrollIntoView({block:'nearest',inline:'nearest'});
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<ul class="thumbnail-strip" aria-label="Preview thumbnails" bind:this={list} onkeydown={key}>
  {#each previews.set?.items ?? [] as item,index (`${previews.set?.id}:${item.name}`)}
    {@const identity = `${previews.set?.id}:${item.name}`}
    <li><button type="button" aria-label={`Open item ${index+1}: ${item.title}`} aria-current={previews.index===index?'true':undefined} onclick={()=>previews.open(index)}>
      {#if item.kind==='image'}
        {#await previews.thumb(index)}<span class="placeholder">Loading…</span>{:then src}{#if broken[identity]}<span class="placeholder">Unavailable image</span>{:else}<img {src} alt="" onerror={() => broken[identity] = true} />{/if}{:catch}<span class="placeholder">Unavailable image</span>{/await}
      {:else}<span class="placeholder">{previewItemLabel(item) === 'Markdown' ? 'MD' : 'Text'}</span>{/if}
      <span>{index+1} · {item.title}</span>
      {#if previews.picks.includes(index)}<span class="picked">Picked</span>{/if}
    </button></li>
  {/each}
</ul>

<style>
  .thumbnail-strip { list-style:none;display:flex;flex-direction:column;gap:var(--sp-4);margin:0;padding:var(--sp-1);width:calc(145px * var(--ui-scale));max-width:28%;overflow:auto;min-height:0;flex-shrink:0; }
  button { display:flex;flex-direction:column;gap:var(--sp-2);width:100%;padding:var(--sp-3);border:1px solid var(--border-soft);border-radius:var(--r-md);background:var(--surface-button);color:var(--text-dim);font:inherit;font-size:var(--fs-xs);text-align:left;cursor:pointer; }
  button[aria-current='true'] { border-color:var(--accent);background:var(--surface-menu-selected); }
  button:focus-visible { outline:2px solid var(--accent);outline-offset:1px; }
  img,.placeholder { width:100%;height:calc(75px * var(--ui-scale));object-fit:contain;background:var(--bg); }
  .placeholder { display:flex;align-items:center;justify-content:center;font-family:var(--mono); }
  button>span { overflow-wrap:anywhere; }
  .picked { color:var(--ok); }
  @media(max-width:750px) { .thumbnail-strip { flex-direction:row;max-width:none;width:100%;height:calc(135px * var(--ui-scale));max-height:25vh; }li { width:calc(125px * var(--ui-scale));flex-shrink:0; }img,.placeholder { height:calc(60px * var(--ui-scale)); } }
</style>

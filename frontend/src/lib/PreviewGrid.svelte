<script lang="ts">
  // Every item of a set side by side: images as thumbnails, documents as a
  // titled tile. The cursor is previews.index; Enter or a click opens it.
  import { previews } from "./previews.svelte";
  import { previewItemLabel } from "./preview-library";
  let broken = $state<Record<string, boolean>>({});
  let root: HTMLElement | undefined = $state();
  $effect(() => {
    void previews.index;
    const tile = root?.querySelector<HTMLButtonElement>(".tile.cur");
    if (root?.contains(document.activeElement)) tile?.focus({preventScroll:true});
    tile?.scrollIntoView({ block: "nearest" });
  });
</script>

<ul class="grid" bind:this={root} aria-label={previews.set?.title}>
  {#each previews.set?.items ?? [] as it, i (it.name)}
    <li>
      <button type="button" class="tile" aria-label={it.title} class:cur={i === previews.index} class:picked={previews.picks.includes(i)}
        aria-current={i === previews.index ? "true" : undefined} onclick={() => previews.open(i)} onfocus={() => previews.cursor(i)}>
        {#if it.kind === "image"}
          {#await previews.thumb(i)}<span class="ph"></span>{:then src}{#if broken[it.name]}<span class="ph">Image unavailable</span>{:else}<img {src} alt={it.title} loading="lazy" onerror={() => broken[it.name] = true} />{/if}{:catch}<span class="ph">Image unavailable</span>{/await}
        {:else}
          <span class="doc"><span class="mark">{previewItemLabel(it)}</span><strong>{it.title}</strong>{#await previews.excerpt(previews.set!,i)}<span class="excerpt">Loading document preview…</span>{:then text}<span class="excerpt">{text || 'No text in this document.'}</span>{:catch}<span class="excerpt">Document preview unavailable</span>{/await}</span>
        {/if}
        {#if previews.picks.includes(i)}<span class="check" aria-label="Picked">✓</span>{/if}
      </button>
      <span class="name" title={it.source}>{it.title} · {previewItemLabel(it)}</span>
    </li>
  {/each}
</ul>

<style>
  .grid { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, calc(240px * var(--ui-scale))), 1fr)); gap: var(--sp-8); }
  li { display: flex; flex-direction: column; gap: var(--sp-2); min-width: 0; }
  .tile { all: unset; box-sizing: border-box; position: relative; aspect-ratio: 4 / 3; display: flex; align-items: center; justify-content: center; overflow: hidden; cursor: pointer;
    background: var(--bg); border: 1px solid var(--border-soft); border-radius: var(--r-lg); }
  .tile.cur { border-color: var(--accent); box-shadow: var(--shadow-selected-tile); }
  .tile.picked { border-color: var(--ok); }
  .tile:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .tile img { width: 100%; height: 100%; object-fit: contain; }
  .doc { display: flex; flex-direction: column; gap: var(--sp-3); padding: var(--sp-6); color: var(--text-dim); font-size: var(--fs-sm); }
  .doc { width:100%;height:100%;background:var(--bg-raised);justify-content:flex-start; }
  .doc strong { font-weight:550;color:var(--text);display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:2;line-clamp:2;overflow:hidden; }
  .excerpt { display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:4;line-clamp:4;overflow:hidden;font-size:var(--fs-xs);line-height:1.6; }
  .mark { font: var(--fs-2xs) var(--mono); color: var(--text-faint); letter-spacing: 0.08em; }
  .check { position: absolute; top: var(--sp-3); right: var(--sp-3); background: var(--ok); color: var(--bg); border-radius: var(--r-pill); width: calc(22px * var(--ui-scale)); height: calc(22px * var(--ui-scale));
    display: flex; align-items: center; justify-content: center; font-size: var(--fs-sm); font-weight: 700; }
  .ph { color: var(--text-faint); }
  .name { color: var(--text-dim); font-size: var(--fs-xs); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>

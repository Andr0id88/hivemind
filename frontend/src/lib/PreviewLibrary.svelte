<script lang="ts">
  import { previews, type PreviewSet } from './previews.svelte';
  import { previewGridIndex, previewItemLabel } from './preview-library';
  import Button from './ui/Button.svelte';
  import Notice from './ui/Notice.svelte';

  let query = $state('');
  let loading = $state('');
  let filter = $state<'all' | 'image' | 'doc'>('all');
  let compact = $state(false);
  let limit = $state(24);
  let broken = $state<Record<string, boolean>>({});
  $effect(() => { void query; void filter; limit = 24; });
  let search: HTMLInputElement | undefined = $state();
  const imageSets = $derived(previews.history.filter(set => set.items.some(item => item.kind === 'image')).length);
  const documentSets = $derived(previews.history.filter(set => set.items.some(item => item.kind === 'doc')).length);
  const documentFilter = $derived(previews.history.some(set => set.items.some(item => previewItemLabel(item) === 'Text')) ? 'Documents' : 'Markdown');
  function reset() { query = ''; filter = 'all'; search?.focus(); }
  let list: HTMLUListElement | undefined = $state();
  const title = (set: PreviewSet) => set.title || set.items[0]?.title || 'Untitled preview';
  function created(value: string): string {
    const date = new Date(value);
    return Number.isNaN(date.getTime()) ? 'Creation time unavailable' : date.toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' });
  }
  function types(set: PreviewSet): string {
    const docs = set.items.filter(item => item.kind === 'doc');
    const images = set.items.length - docs.length;
    if (filter === 'image') return `${images} ${images === 1 ? 'image' : 'images'}`;
    const formats = new Set(docs.map(previewItemLabel));
    const label = formats.size > 1 ? 'Documents' : formats.has('Text') ? 'Text' : 'Markdown';
    if (filter === 'doc') {
      if (formats.size > 1) return `${docs.length} documents`;
      return `${docs.length} ${label} ${docs.length === 1 ? 'document' : 'documents'}`;
    }
    return images && docs.length ? `Images + ${label}` : docs.length ? label : 'Images';
  }
  const shown = $derived(previews.history.filter(set => (filter === 'all' || set.items.some(item => item.kind === filter)) && `${title(set)} ${set.items.map(item => `${item.title} ${item.source}`).join(' ')}`.toLocaleLowerCase().includes(query.trim().toLocaleLowerCase())));
  async function choose(id: string) {
    loading = id;
    try { await previews.select(id, filter === 'all' ? undefined : filter); }
    finally { if (loading === id) loading = ''; }
  }
  function key(e: KeyboardEvent) {
    if (!list || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey || e.isComposing) return;
    if (!['ArrowDown', 'ArrowUp', 'ArrowRight', 'ArrowLeft', 'Home', 'End'].includes(e.key)) return;
    const cards = [...list.querySelectorAll<HTMLButtonElement>('[data-set]')];
    if (!cards.length) return;
    const index = cards.indexOf(e.target as HTMLButtonElement);
    let next: number | undefined;
    if (index < 0) {
      // Leave text editing, including Left/Right and Home/End, to the input.
      if (e.key === 'ArrowDown') next = 0;
      if (e.key === 'ArrowUp') next = cards.length - 1;
    } else {
      const secondRow = cards.findIndex(card => card.offsetTop !== cards[0].offsetTop);
      next = previewGridIndex(e.key, index, cards.length, secondRow < 0 ? cards.length : secondRow);
    }
    if (next === undefined) return;
    e.preventDefault();
    e.stopPropagation();
    cards[next].focus({ preventScroll: true });
    cards[next].scrollIntoView({ block: 'nearest' });
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<nav class="library-panel" aria-label="Saved preview sets" onkeydown={key}>
  <div class="search-row"><label>Find a preview<input bind:this={search} bind:value={query} aria-label="Find a preview" placeholder="Title or source folder" spellcheck="false" data-autofocus={previews.screen === "library" ? true : undefined} /></label>{#if query || filter !== 'all'}<Button size="sm" onclick={reset}>Reset filters</Button>{/if}</div>
  <div class="filters" aria-label="Preview types">
    <Button size="sm" aria-label="All previews" aria-pressed={filter === 'all'} onclick={() => filter = 'all'}>All previews <span class="filter-count" aria-hidden="true">{previews.history.length}</span></Button>
    <Button size="sm" aria-label="Images" aria-pressed={filter === 'image'} onclick={() => filter = 'image'}>Images <span class="filter-count" aria-hidden="true">{imageSets}</span></Button>
    <Button size="sm" aria-label={documentFilter} aria-pressed={filter === 'doc'} onclick={() => filter = 'doc'}>{documentFilter} <span class="filter-count" aria-hidden="true">{documentSets}</span></Button>
    <span role="status">{shown.length} {shown.length === 1 ? 'set' : 'sets'} · newest first</span>
    <Button size="sm" aria-pressed={compact} onclick={() => compact = !compact}>Compact</Button>
  </div>
  {#if previews.historyError}<Notice>{previews.historyError}</Notice><Button size="sm" onclick={() => previews.refreshHistory()}>Retry history</Button>{/if}
  {#each previews.historyProblems as problem}<Notice>{problem}</Notice>{/each}
  <ul bind:this={list} class:compact>
    {#each shown.slice(0, limit) as set (set.id)}
      {@const preferred = filter === 'doc' ? 'doc' : 'image'}
      {@const matching = set.items.findIndex(item => item.kind === preferred)}
      {@const cover = matching >= 0 ? matching : 0}
      {@const item = set.items[cover]}
      <li><button type="button" class="set" data-set={set.id} title={set.items.map(item => item.source).join('\n')} aria-current={previews.set?.id === set.id ? 'true' : undefined} aria-busy={loading === set.id} onclick={() => choose(set.id)}>
        <div class="cover" aria-hidden={item?.kind === 'image' ? true : undefined}>
          {#if item?.kind === 'image'}
            {#await previews.thumbnail(set, cover)}<span>Loading thumbnail…</span>{:then src}{#if broken[set.id]}<span>Thumbnail unavailable</span>{:else}<img {src} alt="" loading="lazy" onerror={() => broken[set.id] = true} />{/if}{:catch}<span>Thumbnail unavailable</span>{/await}
          {:else}<span class="document-cover"><span class="format">{item && previewItemLabel(item) === 'Markdown' ? 'MD' : 'Text'}</span><strong>{item?.title || title(set)}</strong>
            {#await previews.excerpt(set, cover)}<span class="excerpt">Loading document preview…</span>{:then text}<span class="excerpt">{text || 'No text in this document.'}</span>{:catch}<span class="excerpt">Document preview unavailable</span>{/await}
          </span>{/if}
        </div>
        <div class="set-info"><strong>{title(set)}</strong>
        <span class="type-label">{types(set)}</span>
        <span>{created(set.created)} · {set.items.length} {set.items.length === 1 ? 'item' : 'items'}</span>
        {#if loading === set.id}<span role="status">Opening…</span>{/if}</div>
      </button></li>
    {:else}
      <li class="empty">{previews.historyLoading ? 'Loading saved previews…' : query.trim() ? 'No matching previews. Try another title or source folder.' : previews.historyError ? 'Saved previews could not be read.' : filter === 'image' ? 'No image previews match this filter.' : filter === 'doc' ? 'No Markdown previews match this filter.' : 'No saved previews yet.'}</li>
    {/each}
  </ul>
  {#if shown.length > limit}<Button onclick={() => limit += 24}>Show more previews</Button>{/if}
</nav>

<style>
  .library-panel { container-type:inline-size;min-width:0;min-height:0;overflow:auto;display:flex;flex-direction:column;gap:var(--sp-5);padding:var(--sp-2);flex:1; }
  .search-row { display:flex;align-items:end;gap:var(--sp-4); }
  .search-row label { flex:1;min-width:0; }
  .filter-count { font:var(--fs-2xs) var(--mono);opacity:.8;padding-left:var(--sp-2); }
  label { display:grid;gap:var(--sp-3);color:var(--text-dim);font-size:var(--fs-sm); }
  input { width:100%;min-width:0;min-height:calc(42px * var(--ui-scale));font-size:var(--fs-lg); }
  ul {
    /* Allocate at most four tracks, including the three gaps between them. */
    --library-track: max(calc(330px * var(--ui-scale)), calc((100% - 3 * var(--sp-4)) / 4));
    list-style:none;margin:0;padding:0;display:grid;gap:var(--sp-4);
    grid-template-columns:repeat(auto-fill,minmax(min(100%,var(--library-track)),1fr));
  }
  ul.compact { --library-track: calc(264px * var(--ui-scale)); }
  li { min-width:0; }
  .set { display:flex;flex-direction:column;width:100%;padding:0;text-align:left;overflow:hidden;height:100%;font:inherit;background:var(--surface-button);color:var(--text);border:1px solid var(--border-soft);border-radius:var(--r-md);cursor:pointer;overflow-wrap:anywhere;scroll-margin:var(--sp-2); }
  .filters { display:flex;align-items:center;gap:var(--sp-3);flex-wrap:wrap; }
  .filters > span { margin-left:auto;color:var(--text-dim);font-size:var(--fs-xs); }
  .filters :global([aria-pressed='true']) { background:var(--surface-menu-selected);border-color:var(--accent); }
  .cover { display:flex;align-items:center;justify-content:center;width:100%;height:clamp(calc(164px * var(--ui-scale)),20vh,calc(260px * var(--ui-scale)));padding:var(--sp-3);background:var(--bg);overflow:hidden; }
  .compact .cover { height:calc(144px * var(--ui-scale)); }
  .cover img { display:block;width:100%;height:100%;object-fit:contain; }
  .document-cover { display:flex;flex-direction:column;gap:var(--sp-2);width:100%;height:100%;min-height:0;padding:var(--sp-4);background:var(--bg-raised);border:1px solid var(--border-soft);overflow:hidden; }
  .document-cover strong { overflow:hidden;text-overflow:ellipsis;white-space:nowrap;flex-shrink:0; }
  .excerpt { display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:3;line-clamp:3;flex-shrink:0;overflow:hidden;white-space:normal; }
  .format { font-family:var(--mono);letter-spacing:.08em; }
  .set-info { display:grid;grid-template-columns:minmax(0,1fr) fit-content(45%);align-items:center;width:100%;column-gap:var(--sp-4);row-gap:var(--sp-1);padding:var(--sp-6); }
  .set-info>span:not(.type-label) { grid-column:1/-1; }
  .compact .set-info { padding:var(--sp-4); }
  .set[aria-current='true'] { border-color:var(--accent);background:var(--surface-menu-selected); }
  .set:focus-visible { outline:2px solid var(--accent);outline-offset:1px; }
  strong { font-size:var(--fs-sm);font-weight:550; }
  .set span,.empty { font-size:var(--fs-xs);line-height:1.6;color:var(--text-dim); }
  .set .type-label { color:var(--accent);text-align:right; }
  .set:hover { border-color:var(--border);background:var(--bg-hover); }
  .set-info>strong { font-size:var(--fs-lg);display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:2;line-clamp:2;overflow:hidden; }
  .empty { grid-column:1/-1;padding:var(--sp-10);border:1px dashed var(--border-soft);border-radius:var(--r-md);text-align:center; }
  @media(max-width:750px), (max-height:540px) {
    input { min-height:var(--control-h);font-size:var(--fs-sm); }
    .search-row { flex-wrap:wrap; }
    .set { display:grid;grid-template-columns:40% minmax(0,1fr); }
    .cover { height:calc(110px * var(--ui-scale)); }
    .compact .cover { height:calc(84px * var(--ui-scale));padding:var(--sp-2); }
    .compact .excerpt { -webkit-line-clamp:2;line-clamp:2; }
    .compact .set-info { padding:var(--sp-2); }
    .document-cover { padding:var(--sp-2); }
    .document-cover strong { display:none; }
    .set-info { grid-template-columns:minmax(0,1fr);padding:var(--sp-4); }
    .set .type-label { text-align:left; }
  }
  @container (max-width:25em) {
    .filters { display:grid;grid-template-columns:repeat(2,minmax(0,1fr)); }
    .filters :global(button) { padding-inline:var(--sp-1);overflow-wrap:anywhere; }
    .filters > span { position:absolute;clip-path:inset(50%); }
    .filter-count { display:none; }
    .search-row label { flex-basis:100%; }
  }
</style>

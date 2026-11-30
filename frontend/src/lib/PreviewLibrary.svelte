<script lang="ts">
  import { previews, type PreviewSet } from './previews.svelte';
  import Button from './ui/Button.svelte';
  import Notice from './ui/Notice.svelte';

  let query = $state('');
  let loading = $state('');
  let filter = $state<'all' | 'image' | 'doc'>('all');
  let limit = $state(24);
  let broken = $state<Record<string, boolean>>({});
  $effect(() => { void query; void filter; limit = 24; });
  let search: HTMLInputElement | undefined = $state();
  const imageSets = $derived(previews.history.filter(set => set.items.some(item => item.kind === 'image')).length);
  const documentSets = $derived(previews.history.filter(set => set.items.some(item => item.kind === 'doc')).length);
  function reset() { query = ''; filter = 'all'; search?.focus(); }
  let list: HTMLUListElement | undefined = $state();
  const title = (set: PreviewSet) => set.title || set.items[0]?.title || 'Untitled preview';
  function context(set: PreviewSet): string {
    const folders = [...new Set(set.items.map(item => item.source.replace(/\/[^/]*$/, '')).filter(Boolean))];
    return folders.join(' · ');
  }
  function created(value: string): string {
    const date = new Date(value);
    return Number.isNaN(date.getTime()) ? 'Creation time unavailable' : date.toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' });
  }
  function types(set: PreviewSet): string {
    if (filter !== 'all') {
      const count = set.items.filter(item => item.kind === filter).length;
      return filter === 'doc' ? `${count} Markdown ${count === 1 ? 'document' : 'documents'}` : `${count} ${count === 1 ? 'image' : 'images'}`;
    }
    const images = set.items.some(item => item.kind === 'image'), docs = set.items.some(item => item.kind === 'doc');
    return images && docs ? 'Images + Markdown' : docs ? 'Markdown' : 'Images';
  }
  const shown = $derived(previews.history.filter(set => (filter === 'all' || set.items.some(item => item.kind === filter)) && `${title(set)} ${set.items.map(item => `${item.title} ${item.source}`).join(' ')}`.toLocaleLowerCase().includes(query.trim().toLocaleLowerCase())));
  async function choose(id: string) {
    loading = id;
    try { await previews.select(id, filter === 'all' ? undefined : filter); }
    finally { if (loading === id) loading = ''; }
  }
  function key(e: KeyboardEvent) {
    if (e.altKey || e.ctrlKey || e.metaKey || e.isComposing) return;
    const rows = [...(list?.querySelectorAll<HTMLButtonElement>('[data-set]') ?? [])];
    if (!rows.length) return;
    const index = rows.indexOf(document.activeElement as HTMLButtonElement);
    let next: number;
    if (e.key === 'ArrowDown') next = Math.min(rows.length - 1, index + 1);
    else if (e.key === 'ArrowUp') next = index < 0 ? rows.length - 1 : Math.max(0, index - 1);
    else if (index >= 0 && e.key === 'Home') next = 0;
    else if (index >= 0 && e.key === 'End') next = rows.length - 1;
    else return;
    e.preventDefault(); e.stopPropagation(); rows[next]?.focus(); rows[next]?.scrollIntoView({ block: 'nearest' });
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<nav class="library-panel" aria-label="Saved preview sets" onkeydown={key}>
  <div class="collection-heading"><div><strong>Saved previews</strong><p>Revisit designs, read documents and compare directions.</p></div><span class="collection-count">{previews.history.length} {previews.history.length === 1 ? 'set' : 'sets'}</span></div>
  <div class="search-row"><label>Find a preview<input bind:this={search} bind:value={query} aria-label="Find a preview" placeholder="Title or source folder" spellcheck="false" data-autofocus={previews.screen === "library" ? true : undefined} /></label>{#if query || filter !== 'all'}<Button size="sm" onclick={reset}>Reset filters</Button>{/if}</div>
  <div class="filters" aria-label="Preview types">
    <Button size="sm" aria-label="All previews" aria-pressed={filter === 'all'} onclick={() => filter = 'all'}>All previews <span class="filter-count" aria-hidden="true">{previews.history.length}</span></Button>
    <Button size="sm" aria-label="Images" aria-pressed={filter === 'image'} onclick={() => filter = 'image'}>Images <span class="filter-count" aria-hidden="true">{imageSets}</span></Button>
    <Button size="sm" aria-label="Markdown" aria-pressed={filter === 'doc'} onclick={() => filter = 'doc'}>Markdown <span class="filter-count" aria-hidden="true">{documentSets}</span></Button>
    <span role="status">{shown.length} {shown.length === 1 ? 'set' : 'sets'} · newest first</span>
  </div>
  {#if previews.historyError}<Notice>{previews.historyError}</Notice><Button size="sm" onclick={() => previews.refreshHistory()}>Retry history</Button>{/if}
  {#each previews.historyProblems as problem}<Notice>{problem}</Notice>{/each}
  <ul bind:this={list}>
    {#each shown.slice(0, limit) as set (set.id)}
      {@const preferred = filter === 'doc' ? 'doc' : 'image'}
      {@const matching = set.items.findIndex(item => item.kind === preferred)}
      {@const cover = matching >= 0 ? matching : 0}
      {@const item = set.items[cover]}
      <li><button type="button" class="set" data-set={set.id} aria-current={previews.set?.id === set.id ? 'true' : undefined} aria-busy={loading === set.id} onclick={() => choose(set.id)}>
        <div class="cover" aria-hidden={item?.kind === 'image' ? true : undefined}>
          {#if item?.kind === 'image'}
            {#await previews.thumbnail(set, cover)}<span>Loading thumbnail…</span>{:then src}{#if broken[set.id]}<span>Thumbnail unavailable</span>{:else}<img {src} alt="" loading="lazy" onerror={() => broken[set.id] = true} />{/if}{:catch}<span>Thumbnail unavailable</span>{/await}
          {:else}<span class="document-cover"><span class="format">MD</span><strong>{item?.title || title(set)}</strong>
            {#await previews.excerpt(set, cover)}<span class="excerpt">Loading document preview…</span>{:then text}<span class="excerpt">{text || 'No text in this document.'}</span>{:catch}<span class="excerpt">Document preview unavailable</span>{/await}
          </span>{/if}
        </div>
        <div class="set-info"><strong>{title(set)}</strong>
        <span>{created(set.created)} · {set.items.length} {set.items.length === 1 ? 'item' : 'items'}</span>
        <span class="type-label">{types(set)}</span>
        {#if context(set)}<span class="source" title={context(set)}>{context(set)}</span>{/if}
        {#if loading === set.id}<span role="status">Opening…</span>{/if}</div>
      </button></li>
    {:else}
      <li class="empty">{previews.historyLoading ? 'Loading saved previews…' : query.trim() ? 'No matching previews. Try another title or source folder.' : previews.historyError ? 'Saved previews could not be read.' : filter === 'image' ? 'No image previews match this filter.' : filter === 'doc' ? 'No Markdown previews match this filter.' : 'No saved previews yet.'}</li>
    {/each}
  </ul>
  {#if shown.length > limit}<Button onclick={() => limit += 24}>Show more previews</Button>{/if}
</nav>

<style>
  .library-panel { min-width:0;min-height:0;overflow:auto;display:flex;flex-direction:column;gap:var(--sp-5);padding:var(--sp-1);flex:1; }
  .collection-heading { display:flex;align-items:center;justify-content:space-between;gap:var(--sp-5);padding-bottom:var(--sp-4);border-bottom:1px solid var(--border-soft); }
  .collection-heading strong { font-size:var(--fs-md); }
  .collection-heading p { margin:var(--sp-2) 0 0;color:var(--text-dim);font-size:var(--fs-sm); }
  .collection-count { flex-shrink:0;font:var(--fs-xs) var(--mono);color:var(--text-dim); }
  .search-row { display:flex;align-items:end;gap:var(--sp-4); }
  .search-row label { flex:1;min-width:0; }
  .filter-count { font:var(--fs-2xs) var(--mono);opacity:.8;padding-left:var(--sp-2); }
  label { display:grid;gap:var(--sp-3);color:var(--text-dim);font-size:var(--fs-sm); }
  input { width:100%;min-width:0; }
  ul { list-style:none;margin:0;padding:0;display:grid;grid-template-columns:repeat(auto-fill,minmax(min(100%,calc(300px * var(--ui-scale))),1fr));align-content:start;gap:var(--sp-4); }
  .set { display:grid;width:100%;gap:0;padding:0;text-align:left;overflow:hidden;height:100%;font:inherit;background:var(--surface-button);color:var(--text);border:1px solid var(--border-soft);border-radius:var(--r-md);cursor:pointer;overflow-wrap:anywhere; }
  .filters { display:flex;align-items:center;gap:var(--sp-3);flex-wrap:wrap; }
  .filters > span { margin-left:auto;color:var(--text-dim);font-size:var(--fs-xs); }
  .filters :global([aria-pressed='true']) { background:var(--surface-menu-selected);border-color:var(--accent); }
  .cover { display:flex;align-items:center;justify-content:center;height:calc(150px * var(--ui-scale));padding:var(--sp-5);background:var(--bg);overflow:hidden; }
  .cover img { display:block;width:100%;height:100%;object-fit:contain; }
  .document-cover { display:flex;flex-direction:column;gap:var(--sp-2);width:100%;height:100%;min-height:0;padding:var(--sp-4);background:var(--bg-raised);border:1px solid var(--border-soft);overflow:hidden; }
  .document-cover strong { overflow:hidden;text-overflow:ellipsis;white-space:nowrap;flex-shrink:0; }
  .excerpt { display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:3;line-clamp:3;flex-shrink:0;overflow:hidden;white-space:normal; }
  .format { font-family:var(--mono);letter-spacing:.08em; }
  .set-info { display:grid;align-content:start;gap:var(--sp-2);padding:var(--sp-5); }
  .set[aria-current='true'] { border-color:var(--accent);background:var(--surface-menu-selected); }
  .set:focus-visible { outline:2px solid var(--accent);outline-offset:1px; }
  strong { font-size:var(--fs-sm);font-weight:550; }
  .set span,.empty { font-size:var(--fs-xs);line-height:1.6;color:var(--text-dim); }
  .source { font-family:var(--mono);display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:2;line-clamp:2;overflow:hidden; }
  .set .type-label { color:var(--accent); }
  .set:hover { border-color:var(--border);background:var(--bg-hover); }
  .set-info>strong { display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:2;line-clamp:2;overflow:hidden; }
  .empty { grid-column:1/-1;padding:var(--sp-10);border:1px dashed var(--border-soft);border-radius:var(--r-md);text-align:center; }
  @media(max-width:750px) {
    .collection-heading { display:none; }
    .search-row { flex-wrap:wrap; }
    .search-row label { flex-basis:100%; }
    .set { grid-template-columns:calc(95px * var(--ui-scale)) minmax(0,1fr); }
    .set:has(.document-cover) { grid-template-columns:minmax(calc(110px * var(--ui-scale)),40%) minmax(0,1fr); }
    .cover { height:calc(110px * var(--ui-scale));padding:var(--sp-3);align-self:center; }
    .document-cover { padding:var(--sp-2); }
    .document-cover strong { display:none; }
    .set-info { padding-left:var(--sp-3); }
  }
</style>

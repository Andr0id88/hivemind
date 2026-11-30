<script lang="ts">
  import { onMount } from "svelte";
  import { errText, service } from "./api/rpc";
  import { menuStep } from "./keys/menu";
  import Button from "./ui/Button.svelte";
  import Notice from "./ui/Notice.svelte";

  let { onchoose, onclose }: { onchoose: (dir: string) => void; onclose: () => void } = $props();
  const D = service("DirectoryService");
  let root = $state("");
  let query = $state("");
  let dirs = $state<string[]>([]);
  let total = $state(0);
  let selected = $state(0);
  let loading = $state(true);
  let error = $state("");
  let search: HTMLInputElement | undefined = $state();
  let list: HTMLDivElement | undefined = $state();

  onMount(() => { search?.focus(); });
  $effect(() => {
    const path = root, q = query;
    let cancelled = false;
    loading = true; error = ""; dirs = []; total = 0; selected = 0;
    const timer = setTimeout(() => {
      void D<{ root: string; dirs: string[]; total: number }>("Search", path, q).then((r) => {
        if (cancelled) return;
        dirs = r.dirs ?? []; total = r.total;
        if (!path) root = r.root;
      }).catch((e) => { if (!cancelled) error = errText(e); })
        .finally(() => { if (!cancelled) loading = false; });
    }, 120);
    return () => { cancelled = true; clearTimeout(timer); };
  });

  function choose(dir: string | undefined) { if (dir && !loading) onchoose(dir); }
  function key(e: KeyboardEvent) {
    if (e.isComposing) return;
    if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); onclose(); return; }
    // The root field keeps ordinary editing keys; Enter moves to search.
    if ((e.target as HTMLElement).matches('[aria-label="Search folder"]')) {
      if (e.key === "Enter") { e.preventDefault(); e.stopPropagation(); search?.focus(); }
      return;
    }
    const step = e.key === "ArrowDown" ? 1 : e.key === "ArrowUp" ? -1 : menuStep(e);
    if (step !== null) {
      e.preventDefault(); e.stopPropagation();
      selected = Math.max(0, Math.min(dirs.length - 1, selected + step));
      queueMicrotask(() => {
        const row = list?.querySelector<HTMLButtonElement>(`[data-row="${selected}"]`);
        row?.scrollIntoView({ block: "nearest" });
        if ((e.target as HTMLElement).closest(".results button")) row?.focus();
      });
    } else if (e.key === "Enter" && !(e.target as HTMLElement).closest("button")) {
      e.preventDefault(); e.stopPropagation();
      if (!e.repeat) choose(dirs[selected]);
    }
  }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div onkeydown={key}>
  <label>Search folder<input bind:value={root} aria-label="Search folder" placeholder="~/repo (or home)" spellcheck="false" /></label>
  <input class="search" bind:this={search} bind:value={query} aria-label="Find a project folder" placeholder="Search folders with fzf…" spellcheck="false" />
  <div class="results" bind:this={list} aria-busy={loading}>
    {#each dirs as dir, i (dir)}
      <button type="button" class="menu-row" class:active={selected === i} data-row={i} title={dir} onfocus={() => (selected = i)} onclick={() => choose(dir)}>{dir}</button>
    {:else}
      <p>{loading ? "Searching folders…" : error ? "" : "No matching folders."}</p>
    {/each}
  </div>
  {#if error}<Notice>{error}</Notice>{/if}
  <footer><span><kbd>Ctrl J</kbd> / <kbd>Ctrl K</kbd> or <kbd>↓</kbd> / <kbd>↑</kbd> choose · <kbd>Enter</kbd> select · <kbd>Esc</kbd> back{#if total > dirs.length}<br />Showing {dirs.length} of {total} matches — type to narrow the search.{/if}</span><Button onclick={onclose}>Back</Button></footer>
</div>

<style>
  label { display: grid; gap: var(--sp-3); color: var(--text-dim); font-size: var(--fs-sm); }
  input { width: 100%; }
  .search { margin-top: var(--sp-6); }
  .results { max-height: 35vh; overflow-y: auto; margin: var(--sp-6) 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .results button { font: inherit; text-align: left; border: 0; background: none; color: var(--text-dim); min-height: var(--menu-row-h); padding: var(--sp-6); border-radius: var(--r-md); cursor: pointer; width: 100%; overflow-wrap: anywhere; }
  .results button.active, .results button:hover { background: var(--surface-menu-selected); color: var(--text); }
  .results button:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .results p { color: var(--text-faint); padding: var(--sp-6); margin: 0; }
  footer { border-top: 1px solid var(--border-soft); padding-top: var(--sp-6); display: flex; align-items: center; justify-content: space-between; gap: var(--sp-4); font-size: var(--fs-xs); color: var(--text-faint); line-height: 1.8; }
</style>

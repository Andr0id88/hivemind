<script lang="ts">
  import { untrack } from "svelte";
  import { nav } from "./nav.svelte";
  import { terminals } from "./terminals.svelte";
  import { extractURLs, pageURLs, type URLItem } from "./urls";
  import { fuzzy } from "./keys/fuzzy";
  import { menuStep } from "./keys/menu";
  import { openWebURL } from "./api/browser";
  import { errText } from "./api/rpc";
  import Dialog from "./ui/Dialog.svelte";
  import Notice from "./ui/Notice.svelte";
  import Segmented from "./ui/Segmented.svelte";

  let query = $state(""), selected = $state(0), busy = $state(false), error = $state("");
  let terminal = $state(false), scope = $state("screen");
  let screen = $state<URLItem[]>([]), history = $state<URLItem[]>([]);
  let list: HTMLDivElement | undefined = $state();
  const rows = $derived((scope === "scrollback" ? history : screen)
    .map(row => ({ row, score: fuzzy(query, `${row.title} ${row.url}`) }))
    .filter(r => r.score !== null).sort((a, b) => b.score! - a.score!).map(r => r.row));

  $effect(() => {
    if (!nav.urls) return;
    untrack(() => {
      query = ""; selected = 0; busy = false; error = ""; scope = "screen";
      terminal = nav.view === "terminals";
      screen = terminal ? extractURLs(terminals.urlText()) : pageURLs(document.querySelector("main"));
      history = terminal ? extractURLs(terminals.urlText(true)) : screen;
    });
  });
  $effect(() => { void query; void scope; selected = 0; });

  async function open(row: URLItem | undefined) {
    if (!row || busy) return;
    busy = true; error = "";
    try { await openWebURL(row.url); nav.urls = false; }
    catch (e) { error = errText(e); }
    finally { busy = false; }
  }
  function key(e: KeyboardEvent): boolean {
    if (busy || e.isComposing || !(e.target as HTMLElement).closest('input, [data-url-row]')) return false;
    const step = e.key === "ArrowDown" ? 1 : e.key === "ArrowUp" ? -1 : menuStep(e);
    if (step !== null) {
      e.preventDefault(); e.stopPropagation(); selected = Math.max(0, Math.min(rows.length - 1, selected + step));
      queueMicrotask(() => {
        const row = list?.querySelector<HTMLButtonElement>(`[data-url-row="${selected}"]`);
        row?.scrollIntoView({ block: "nearest" });
        if ((e.target as HTMLElement).closest("button")) row?.focus();
      });
      return true;
    }
    if (e.key === "Enter" && (e.target as HTMLElement).matches("input")) {
      e.preventDefault(); e.stopPropagation(); if (!e.repeat) void open(rows[selected]); return true;
    }
    return false;
  }
</script>

{#if nav.urls}
  <Dialog title="Open URL" onclose={() => (nav.urls = false)} onkey={key} {busy}>
    <p class="hint">Open a link in a new Firefox tab.</p>
    {#if terminal}<Segmented label="Where to find URLs" options={[{ value: "screen", label: "On screen" }, { value: "scrollback", label: "Scrollback" }]} bind:value={scope} />{/if}
    <input class="search" data-autofocus aria-label="Find a URL" placeholder="Search URLs…" bind:value={query} disabled={busy} spellcheck="false" />
    <div class="results" bind:this={list}>
      {#each rows as row, i (row.url)}
        <button class="menu-row" class:active={selected === i} data-url-row={i} disabled={busy} onfocus={() => (selected = i)} onclick={() => open(row)} title={row.url}>
          <span class="title">{row.title}</span><span class="url">{row.url}</span>
        </button>
      {:else}<p class="empty">{query ? "No matching URLs." : terminal && scope === "screen" ? "No URLs on screen. Try Scrollback for earlier output." : "No web URLs found in this view."}</p>{/each}
    </div>
    {#if error}<Notice>{error}</Notice>{/if}
    <footer><span><kbd>↑</kbd> <kbd>↓</kbd> Choose · <kbd>Enter</kbd> Open in Firefox · <kbd>Esc</kbd> Cancel</span><span>{rows.length} {rows.length === 1 ? "URL" : "URLs"}</span></footer>
  </Dialog>
{/if}

<style>
  .hint { color: var(--text-faint); margin: 0 0 var(--sp-6); font-size: var(--fs-sm); }
  .search { width: 100%; margin-top: var(--sp-6); }
  .results { display: flex; flex-direction: column; gap: var(--sp-2); max-height: 45vh; overflow-y: auto; margin: var(--sp-8) 0; }
  .menu-row { border: 0; border-radius: var(--r-md); background: transparent; color: var(--text-dim); text-align: left; padding: var(--sp-6); min-height: var(--menu-row-h); cursor: pointer; }
  .menu-row.active { background: var(--surface-menu-selected); color: var(--text); }
  .title, .url { display: block; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
  .title { font-size: var(--fs-lg); }
  .url { font: var(--fs-xs)/1.6 var(--mono); color: var(--text-faint); margin-top: var(--sp-2); }
  .empty { padding: var(--sp-6); margin: 0; color: var(--text-faint); }
  footer { display: flex; justify-content: space-between; flex-wrap: wrap; gap: var(--sp-4); border-top: 1px solid var(--border-dialog-divider); padding-top: var(--sp-6); color: var(--text-faint); font-size: var(--fs-xs); }
</style>

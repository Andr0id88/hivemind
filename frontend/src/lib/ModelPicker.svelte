<script lang="ts">
  import { onMount } from "svelte";
  import { fuzzy } from "./keys/fuzzy";
  import { menuStep } from "./keys/menu";
  import { modelRows, type ModelChoice, type ModelRow } from "./models";
  import Button from "./ui/Button.svelte";

  // onchoose("") is the agent's default: no --model at all.
  // catalogError: the agent's model list could not be read; what it used is still offered.
  let { agent, current, source, choices, catalogError = "", loading, onchoose, onclose }: {
    agent: string; current: string; source: string; choices: ModelChoice[]; catalogError?: string; loading: boolean;
    onchoose: (model: string) => void; onclose: () => void;
  } = $props();
  let query = $state("");
  let selected = $state(0);
  let search: HTMLInputElement | undefined = $state();
  let list: HTMLDivElement | undefined = $state();
  const rows = $derived(modelRows(query, choices, current, fuzzy, agent === "opencode"));
  const tokens = new Intl.NumberFormat("en-US");
  const home = $derived(source.replace(/^\/home\/[^/]+/, "~"));

  onMount(() => { search?.focus(); });
  $effect(() => { void query; selected = 0; });

  function choose(row: ModelRow | undefined) {
    if (!row) return;
    onchoose(row.kind === "default" ? "" : row.name);
  }
  function key(e: KeyboardEvent) {
    if (e.isComposing) return;
    if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); onclose(); return; }
    const step = e.key === "ArrowDown" ? 1 : e.key === "ArrowUp" ? -1 : menuStep(e);
    if (step !== null) {
      e.preventDefault(); e.stopPropagation();
      selected = Math.max(0, Math.min(rows.length - 1, selected + step));
      queueMicrotask(() => {
        const row = list?.querySelector<HTMLButtonElement>(`[data-row="${selected}"]`);
        row?.scrollIntoView({ block: "nearest" });
        if ((e.target as HTMLElement).closest(".results button")) row?.focus();
      });
    } else if (e.key === "Enter" && !(e.target as HTMLElement).closest("button")) {
      e.preventDefault(); e.stopPropagation();
      if (!e.repeat) choose(rows[selected]);
    }
  }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div onkeydown={key}>
  <input class="search" bind:this={search} bind:value={query} aria-label="Find a model" placeholder="Search {agent} models…" spellcheck="false" autocomplete="off" />
  {#if catalogError}<p class="catalog-error" role="alert">{catalogError}</p>{/if}
  <div class="results" bind:this={list} aria-busy={loading}>
    {#each rows as row, i (row.kind === "default" ? "\u0000default" : row.kind + row.name)}
      <button type="button" class="menu-row" class:detailed={row.kind === "model" && !!row.details} class:active={selected === i} data-row={i} onfocus={() => (selected = i)} onclick={() => choose(row)}>
        {#if row.kind === "default"}
          <span class="name">Default: {current || `${agent}'s own`}</span><span class="tag">{current ? home : "no model in its settings"}</span>
        {:else if row.kind === "model"}
          {#if row.details}
            {@const d = row.details}
            <span class="model">
              <span class="identity">
                <span class="label">{d.label || row.name}</span>
                {#if d.provider}<span class="provider">{d.provider}</span>{/if}
                {#if row.recent}<span class="tag">used</span>{/if}
              </span>
              {#if d.label && d.label !== row.name}<span class="id">{row.name}</span>{/if}
              {#if d.description}<span class="description">{d.description}</span>{/if}
            </span>
            {#if (d.context ?? 0) > 0 || (d.output ?? 0) > 0}
              <span class="limits">
                {#if d.context && d.context > 0}<span>{tokens.format(d.context)} context</span>{/if}
                {#if d.output && d.output > 0}<span>{tokens.format(d.output)} output</span>{/if}
              </span>
            {/if}
          {:else}
            <span class="name">{row.name}</span>{#if row.recent}<span class="tag">used</span>{/if}
          {/if}
        {:else}
          <span class="name">Use “{row.name}”</span><span class="tag">not in the list</span>
        {/if}
        {#if selected === i}<span class="enter" aria-hidden="true">↵</span>{/if}
      </button>
    {:else}
      <p>{loading ? "Reading models…" : agent === "opencode" ? "No matches. Enter a provider/model to use a custom model." : "No matching model. A model name is letters, digits and . _ : / [ ] -"}</p>
    {/each}
  </div>
  <footer><span><kbd>Ctrl J</kbd> / <kbd>Ctrl K</kbd> or <kbd>↓</kbd> / <kbd>↑</kbd> choose · <kbd>Enter</kbd> select · <kbd>Esc</kbd> back</span><Button onclick={onclose}>Back</Button></footer>
</div>

<style>
  input { width: 100%; }
  .results { container-type: inline-size; max-height: 42vh; overflow-y: auto; margin: var(--sp-6) 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .results button { flex: none; font: inherit; text-align: left; border: 0; background: none; color: var(--text-dim); min-height: var(--menu-row-h); padding: var(--sp-6); border-radius: var(--r-md); cursor: pointer; width: 100%; display: flex; justify-content: space-between; align-items: baseline; gap: var(--sp-6); }
  /* Reserve the same space on every row so moving the selection never reflows a model. */
  .results .menu-row { position: relative; padding-right: calc(var(--sp-12) + var(--sp-6)); }
  .enter { position: absolute; right: var(--sp-5); top: 50%; transform: translateY(-50%); color: var(--accent); font: var(--fs-num) var(--mono); }
  .results button:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .name { overflow-wrap: anywhere; }
  .tag { color: var(--text-faint); font-size: var(--fs-xs); overflow-wrap: anywhere; }
  .results button.detailed { align-items: center; }
  .model, .limits { display: grid; gap: var(--sp-1); min-width: 0; line-height: 1.4; overflow-wrap: anywhere; }
  .identity { display: flex; flex-wrap: wrap; gap: var(--sp-3); align-items: baseline; }
  .label { color: var(--text); font-weight: 550; }
  .provider, .id, .description, .limits { font-size: var(--fs-xs); }
  .id { color: var(--text-faint); }
  .provider { color: var(--accent); }
  .limits { text-align: right; font-variant-numeric: tabular-nums; flex-shrink: 0; }
  @container (max-width: 26em) {
    .results button, .results button.detailed { flex-direction: column; align-items: flex-start; gap: var(--sp-2); }
    .limits { display: flex; flex-wrap: wrap; column-gap: var(--sp-6); text-align: left; }
  }
  .results p { color: var(--text-faint); padding: var(--sp-6); margin: 0; }
  .catalog-error { color: var(--warn); font-size: var(--fs-xs); margin: var(--sp-4) 0 0; overflow-wrap: anywhere; }
  footer { border-top: 1px solid var(--border-soft); padding-top: var(--sp-6); display: flex; align-items: center; justify-content: space-between; gap: var(--sp-4); font-size: var(--fs-xs); color: var(--text-faint); line-height: 1.8; }
</style>

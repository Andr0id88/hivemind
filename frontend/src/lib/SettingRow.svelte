<script lang="ts">
  import BugHuntModel from "./BugHuntModel.svelte";
  import { requirement } from "./settings-navigation";
  import Select from './ui/Select.svelte';
  // One setting: its label and help, the control its kind calls for, where
  // its value came from, and a way back to the default.
  import { settings, type Def } from "./settings.svelte";
  import Segmented from "./ui/Segmented.svelte";
  import { viewID, viewHidden, setViewHidden } from "./viewlist";
  import SidebarThemePicker from "./SidebarThemePicker.svelte";
  import WallpaperSetting from "./WallpaperSetting.svelte";
  import { choicesFor, formatValue, highlight, memberChoices, rowChanged, tomlSnippet, useSelect } from "./settings-model";
  import { openConfigFile } from "./config-file";

  let { def, words = [], onrequire }: { def: Def; words?: string[]; onrequire: (key: string) => void } = $props();

  // Every change made from a row can be taken back with Undo.
  const save = (key: string, v: unknown) => settings.set(key, v, { record: true });

  const value = $derived(settings.values[def.key]?.value ?? def.default);
  const pinned = $derived(settings.source(def.key) === "toml" || (def.key === "views.order" && settings.source("views.hidden") === "toml"));
  const inactive = $derived(settings.applies(def) ? undefined : requirement(def, settings.defs));
  const error = $derived(settings.errors[def.key] ?? (def.key === "views.order" ? settings.errors["views.hidden"] : ""));
  const problem = $derived(settings.problems.find((p) => p.startsWith((def.toml || def.key) + ":")) ?? "");
  const id = $derived("set-" + def.key.replace(/\W/g, "-"));
  const changed = $derived(rowChanged(def, (k) => settings.source(k)));
  const tomlKey = $derived(def.toml === "-" ? "" : def.toml || def.key);
  const dropdown = $derived(useSelect(def));

  let copied = $state("");
  let openError = $state("");
  async function copyKey() {
    try { await navigator.clipboard.writeText(tomlSnippet(def, value)); copied = "Copied"; }
    catch (e) { copied = `Could not copy: ${e instanceof Error ? e.message : String(e)}`; }
    setTimeout(() => (copied = ""), 2000);
  }
  let root: HTMLElement | undefined = $state();
  // Reset removes its own button, so focus stays on the row instead of falling to the page.
  async function resetRow() {
    root?.focus({ preventScroll: true });
    await settings.resetRow(def);
  }

  // A segmented control holds a bound value; it is saved when it changes.
  let seg = $state("");
  $effect(() => { seg = String(value); });
  $effect(() => { if (def.kind === "enum" && seg && seg !== value) void save(def.key, seg); });

  function step(dir: 1 | -1) {
    const s = def.step ?? 1;
    const n = Math.round(((value as number) + dir * s) / s) * s;
    const v = Math.min(def.max ?? n, Math.max(def.min ?? n, Number(n.toFixed(4))));
    if (v !== value) void save(def.key, v);
  }
  const pct = $derived(def.key === "ui.scale");
  const shown = $derived(pct ? `${Math.round((value as number) * 100)} %` : String(value));

  // Views: the order and the hidden ones, edited together.
  const ids = $derived.by(() => {
    const order = [...new Set((settings.get<string[]>("views.order", []) ?? []).map(viewID))].filter((v) => def.choices?.some((c) => c.value === v));
    return [...order, ...(def.choices ?? []).map((c) => c.value).filter((v) => !order.includes(v))];
  });
  const hidden = $derived(settings.get<string[]>("views.hidden", []) ?? []);

  function move(i: number, dir: 1 | -1) {
    const next = [...ids];
    [next[i], next[i + dir]] = [next[i + dir], next[i]];
    void save("views.order", next);
  }
  function show(v: string, on: boolean) {
    void save("views.hidden", setViewHidden(v, hidden, !on));
  }
  const label = (v: string) => def.choices?.find((c) => c.value === v)?.label ?? v;

  // A list of who to leave out (council.leave_out), shown as who is in;
  // council.include lists who is in, so a tick is a name in it.
  const out = $derived((value as string[] | undefined) ?? []);
  const lists = $derived(def.key === "council.include");
  const ticked = (v: string) => (lists ? out.includes(v) : !out.includes(v));
  function include(v: string, on: boolean) {
    void save(def.key, on === lists ? [...out.filter((x) => x !== v), v] : out.filter((x) => x !== v));
  }
</script>

{#snippet marked(text: string)}{#each highlight(text, words) as s, i (i)}{#if s.hit}<mark>{s.text}</mark>{:else}{s.text}{/if}{/each}{/snippet}

<div class="row" bind:this={root} data-setting={def.key} tabindex="-1" class:changed class:pinned class:boolean-row={def.kind==='bool' && !inactive} class:wide={def.kind === "list"} class:theme-row={def.key === "sidebar.theme"}>
  <div class="text">
    <div class="head">
      <label for={id}>{@render marked(def.label)}</label>
      {#if tomlKey && !pinned}
        <span class="meta" class:show={words.length > 0 || copied}><code>{@render marked(tomlKey)}</code><button type="button" class="link" onclick={copyKey} aria-label="Copy {def.label} as TOML">Copy as TOML</button><span>Default {formatValue(def, def.default)}</span>{#if copied}<span role="status">{copied}</span>{/if}</span>
      {/if}
    </div>
    {#if def.help}<p class="help">{@render marked(def.help)}</p>{/if}
    {#if pinned}
      <p class="meta locked"><span class="lockchip">Set in config.toml</span><button type="button" class="link" aria-label="Open config.toml" onclick={() => openConfigFile(settings.path).catch((e) => (openError = e instanceof Error ? e.message : String(e)))}>Open</button>{#if openError}<span class="err" role="alert">Could not open config.toml: {openError}</span>{/if}</p>
    {/if}
    {#if problem}<p class="warn">⚠ config.toml: {problem}</p>{/if}
    {#if def.key === "bug_hunt.model" && settings.values[def.key]?.invalid}
      <p class="warn" role="alert">The saved model could not be read. Choose a model or confirm the automatic choice before starting a bug hunt.</p>
    {/if}
    {#if error}<p class="err">Not saved: {error}</p>{/if}
  </div>
  <div class="ctl">
    {#if inactive}
      <div class="requirement" {id}>
        {inactive.text}
        <button type="button" class="link" onclick={() => onrequire(inactive.key)}>Open {inactive.label}</button>
      </div>
    {:else if def.key === "bug_hunt.model"}
      <BugHuntModel {id} value={String(value)} disabled={pinned} onchange={v => save(def.key, v)} />
    {:else if def.key === "sidebar.theme"}
      <SidebarThemePicker {id} value={String(value)} choices={def.choices??[]} disabled={pinned} onchange={v=>save(def.key,v)}/>
    {:else if def.key === "terminal.wallpaper_image"}
      <WallpaperSetting {id} disabled={pinned} />
    {:else if def.kind === "bool"}
      <input {id} type="checkbox" role="switch" checked={!!value} disabled={pinned} onchange={(e) => save(def.key, (e.target as HTMLInputElement).checked)} />
    {:else if def.kind === "enum" && !dropdown && !pinned}
      <Segmented options={def.choices ?? []} bind:value={seg} label={def.label} />
    {:else if def.kind === "enum"}
      <Select {id} value={String(value)} disabled={pinned} onchange={(e) => save(def.key, e)} options={choicesFor(def, value)} />
    {:else if def.kind === "int" || def.kind === "float"}
      <span class="stepper">
        <button type="button" aria-label="Less" disabled={pinned || (value as number) <= (def.min ?? -Infinity)} onclick={() => step(-1)}>−</button>
        {#if pct}
          <output {id}>{shown}</output>
        {:else}
          <input {id} type="number" value={value as number} min={def.min} max={def.max} step={def.step} disabled={pinned}
            onchange={(e) => { const n = (e.target as HTMLInputElement).valueAsNumber; if (!Number.isNaN(n)) void save(def.key, n); }} />
        {/if}
        <button type="button" aria-label="More" disabled={pinned || (value as number) >= (def.max ?? Infinity)} onclick={() => step(1)}>+</button>
      </span>
    {:else if def.kind === "string"}
      <input {id} type="text" value={String(value ?? "")} disabled={pinned} spellcheck="false" list={def.suggest ? id + "-list" : undefined}
        placeholder={def.placeholder ?? (def.pattern ? "HH:MM" : "")}
        onchange={(e) => save(def.key, (e.target as HTMLInputElement).value.trim())} />
      {#if def.suggest}<datalist id="{id}-list">{#each def.suggest as s (s)}<option value={s}></option>{/each}</datalist>{/if}
    {:else if def.kind === "list" && def.key !== "views.order"}
      <ul class="members" aria-label={def.label}>
        {#each memberChoices(def, out) as c (c.value)}
          <li><label><input type="checkbox" checked={ticked(c.value)} disabled={pinned} onchange={(e) => include(c.value, (e.target as HTMLInputElement).checked)} /> {c.label}</label></li>
        {/each}
      </ul>
    {:else if def.kind === "list"}
      <ul class="views" aria-label={def.label}>
        {#each ids as v, i (v)}
          <li>
            <label><input type="checkbox" checked={!viewHidden(v, hidden)} disabled={settings.source("views.hidden") === "toml"} onchange={(e) => show(v, (e.target as HTMLInputElement).checked)} /> {label(v)}</label>
            <button type="button" aria-label="Move {label(v)} up" disabled={settings.source("views.order") === "toml" || i === 0} onclick={() => move(i, -1)}>↑</button>
            <button type="button" aria-label="Move {label(v)} down" disabled={settings.source("views.order") === "toml" || i === ids.length - 1} onclick={() => move(i, 1)}>↓</button>
          </li>
        {/each}
      </ul>
    {/if}
    <span class="src">
      {#if changed && (inactive || def.key !== "terminal.wallpaper_image")}
        <button type="button" class="reset" aria-label="Reset {def.label}" title="Back to {formatValue(def, def.default)}" onclick={resetRow}>Reset</button>
      {/if}
    </span>
  </div>
</div>

<style>
  /* One shared control column; stack beneath labels when the panel is narrow. */
  /* One layout everywhere: label and help left, the control right-aligned, then Reset. */
  .row { position: relative; display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--sp-4) var(--sp-10); align-items: start; padding: var(--sp-7) 0; border-bottom: 1px solid var(--border-soft); scroll-margin-top: calc(var(--sp-20) * 2); }
  .requirement { font-size: var(--fs-sm); color: var(--text-dim); max-width: calc(300px * var(--ui-scale)); }
  .requirement button { display: block; margin-top: var(--sp-2); }
  .row:focus { outline: 2px solid var(--accent); outline-offset: var(--sp-2); border-radius: var(--r-md); }
  .row.changed::before { content: ""; position: absolute; left: calc(-1 * var(--sp-10)); top: var(--sp-6); bottom: var(--sp-6); width: 2px; border-radius: var(--r-sm); background: var(--accent); }
  /* Controls stay put when the meta line appears on hover; the label is padded to sit level with a one-line control. */
  .text { padding-top: var(--sp-3); }
  .boolean-row .text { padding-top: 0; }
  .row.boolean-row{grid-template-columns:minmax(0,1fr) auto;align-items:start}.boolean-row .ctl{width:auto;max-width:none;align-items:center}.boolean-row .ctl>input[type="checkbox"]{appearance:none;width:calc(36px * var(--ui-scale));height:calc(20px * var(--ui-scale));border:1px solid var(--border);border-radius:var(--r-pill);background:var(--track);position:relative;margin:0;cursor:pointer}.boolean-row input[type="checkbox"]::before{content:"";position:absolute;width:calc(14px * var(--ui-scale));height:calc(14px * var(--ui-scale));top:calc(2px * var(--ui-scale));left:calc(2px * var(--ui-scale));background:var(--text);border-radius:50%;transition:transform .15s}.boolean-row input[type="checkbox"]:checked{background:var(--accent);border-color:var(--accent)}.boolean-row input[type="checkbox"]:checked::before{transform:translateX(calc(16px * var(--ui-scale)))}.boolean-row input[type="checkbox"]:disabled{opacity:.5;cursor:default}.boolean-row input[type="checkbox"]:focus-visible{outline:2px solid var(--accent);outline-offset:3px}:global([data-motion="reduce"]) .boolean-row input[type="checkbox"]::before{transition:none}
  .row.theme-row {grid-template-columns:minmax(0,1fr)}
  .theme-row .ctl {max-width:none;width:100%}
  .row:last-child { border-bottom: 0; }
  .text { min-width: 0; }
  .ctl { min-width: 0; }
  label { color: var(--text); font-size: var(--fs-md); }
  .help { margin: var(--sp-2) 0 0; color: var(--text-faint); font-size: var(--fs-xs); line-height: 1.6; }
  .warn { margin: var(--sp-2) 0 0; color: var(--warn); font-size: var(--fs-xs); }
  .err { margin: var(--sp-2) 0 0; color: var(--error); font-size: var(--fs-xs); }
  .ctl { display: flex; align-items: center; justify-content: flex-end; gap: var(--sp-6); }
  .ctl > :global(:first-child) { max-width: 100%; min-width: 0; }
  .ctl > :global(.select-control), .ctl > input[type="text"] { width: calc(240px * var(--ui-scale)); }
  .wide .ctl, .theme-row .ctl { justify-content: space-between; align-items: start; }
  .ctl > input[type="checkbox"] { margin-top: var(--sp-3); }
  @container (max-width: 650px) { .row { grid-template-columns: minmax(0, 1fr); } .ctl { justify-content: flex-start; flex-wrap: wrap; } .ctl > :global(.select-control), .ctl > input[type="text"] { width: min(100%, calc(240px * var(--ui-scale))); } .row.changed::before { left: calc(-1 * var(--sp-6)); } }
  .src { flex: none; width: calc(56px * var(--ui-scale)); display: flex; justify-content: flex-end; }
  .reset { background: none; border: 1px solid var(--control-border); border-radius: var(--r-sm); color: var(--accent); cursor: pointer; font: var(--fs-xs) var(--font); padding: var(--sp-1) var(--sp-3); }
  .reset:hover { border-color: var(--accent); }
  .reset:focus-visible, .link:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  /* The TOML key, a copy button and the default: shown on hover and focus, always while searching. */
  /* It shares the label's line and only changes visibility, so revealing it never moves a control. */
  .head { display: flex; align-items: baseline; gap: var(--sp-8); min-width: 0; }
  .head label { flex: none; }
  .meta { visibility: hidden; display: flex; flex-wrap: nowrap; align-items: baseline; gap: var(--sp-5); min-width: 0; overflow: hidden; white-space: nowrap; font-size: var(--fs-xs); color: var(--text-faint); }
  .row:hover .meta, .row:focus-within .meta, .row:focus .meta, .meta.show { visibility: visible; }
  .meta.locked { visibility: visible; flex-wrap: wrap; white-space: normal; margin: var(--sp-3) 0 0; }
  .meta code { font: var(--fs-xs) var(--mono); color: var(--text-dim); background: var(--bg-panel); border: 1px solid var(--border-soft); border-radius: var(--r-sm); padding: 0 var(--sp-3); overflow-wrap: anywhere; }
  .link { background: none; border: 0; padding: 0; color: var(--accent); font: var(--fs-xs) var(--font); cursor: pointer; text-decoration: underline; text-underline-offset: 2px; }
  .lockchip { color: var(--warn); border: 1px solid var(--warn); border-radius: var(--r-sm); padding: 0 var(--sp-3); background: var(--warn-soft); }
  .locked .link { color: var(--warn); }
  .pinned label, .pinned .help { color: var(--text-dim); }
  mark { background: var(--accent-soft); color: var(--text); border-radius: var(--r-sm); outline: 1px solid var(--control-border); }
  .stepper { display: inline-flex; align-items: center; gap: var(--sp-2); }
  .stepper button, .views button { font: inherit; min-height: var(--control-h-sm); min-width: var(--control-h-sm); background: var(--bg-raised); color: var(--text-dim); border: 1px solid var(--border-soft); border-radius: var(--r-md); cursor: pointer; }
  .stepper button:hover:not(:disabled), .views button:hover:not(:disabled) { color: var(--text); border-color: var(--border); }
  .stepper button:disabled, .views button:disabled { opacity: 0.45; cursor: default; }
  .stepper button { font-size: var(--fs-md); line-height: 1; }
  .stepper output { min-width: var(--sp-20); text-align: center; font-variant-numeric: tabular-nums; }
  .stepper input { width: calc(var(--sp-20) * 2); text-align: right; }
  input[type="text"] { width: calc(var(--sp-20) * 6); }
  .views { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .views li { display: flex; align-items: center; gap: var(--sp-3); }
  .views label { flex: 1; min-width: 0; overflow-wrap: anywhere; font-size: var(--fs-sm); color: var(--text-dim); }
  .views button { padding: 0 var(--sp-3); }
  .members { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .members label { font-size: var(--fs-sm); color: var(--text-dim); }
</style>

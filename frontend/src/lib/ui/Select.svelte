<script lang="ts" generics="T extends string | number">
  import { tick } from 'svelte';
  import type { HTMLButtonAttributes } from 'svelte/elements';
  import { fuzzy } from '../keys/fuzzy';
  import { popup } from '../popups.svelte';

  type Option = { value: T; label: string; disabled?: boolean };
  type Props = Omit<HTMLButtonAttributes, 'value' | 'onchange' | 'onclick' | 'onkeydown' | 'type'> & {
    value?: T; options: Option[]; onchange?: (value: T) => void; placeholder?: string; required?: boolean; name?: string; resetAfterChange?: boolean;
  };
  let { value = $bindable(), options, onchange, placeholder = 'Choose…', disabled = false, required = false, name, resetAfterChange = false,
    class: cls = '', 'aria-label': label, ...rest }: Props = $props();
  const uid = $props.id();
  let root: HTMLDivElement, trigger: HTMLButtonElement;
  let search = $state<HTMLInputElement>(), list = $state<HTMLDivElement>(), surface = $state<HTMLDivElement>();
  let open = $state(false), query = $state(''), active = $state(-1), invalid = $state(false);
  let left = $state(0), top = $state(0), width = $state(0), height = $state(0);
  const selected = $derived(options.find(o => o.value === value));
  const filtered = $derived(options.map((option, index) => ({ option, index, score: fuzzy(query, option.label) }))
    .filter(item => item.score !== null).sort((a, b) => b.score! - a.score! || a.index - b.index));
  const activeID = $derived(active >= 0 && filtered[active] ? `${uid}-option-${filtered[active].index}` : undefined);

  function position() {
    if (!trigger) return;
    const r = trigger.getBoundingClientRect(), margin = 8;
    const scale = Number(getComputedStyle(document.documentElement).getPropertyValue('--ui-scale')) || 1;
    width = Math.min(Math.max(r.width, 280 * scale), window.innerWidth - margin * 2);
    left = Math.max(margin, Math.min(r.left, window.innerWidth - width - margin));
    const below = window.innerHeight - r.bottom - margin, above = r.top - margin;
    height = Math.min(360 * scale, Math.max(below, above));
    top = below >= Math.min(240 * scale, height) ? r.bottom : Math.max(margin, r.top - height);
    height = Math.min(height, window.innerHeight - top - margin);
  }
  async function show() {
    if (disabled || trigger.matches(':disabled')) return;
    query = ''; active = options.findIndex(o => o.value === value && !o.disabled);
    if (active < 0) active = options.findIndex(o => !o.disabled);
    position(); open = true; await tick(); surface?.showPopover(); search?.focus(); reveal();
  }
  function close(restore = false) { open = false; if (restore) trigger?.focus(); }
  function reveal() { void tick().then(() => { if (activeID) document.getElementById(activeID)?.scrollIntoView({ block: 'nearest' }); }); }
  function move(step: number, edge = false) {
    const enabled = filtered.map((f, i) => f.option.disabled ? -1 : i).filter(i => i >= 0);
    if (!enabled.length) { active = -1; return; }
    const at = enabled.indexOf(active);
    active = edge ? enabled[step < 0 ? 0 : enabled.length - 1] : enabled[(at + step + enabled.length) % enabled.length];
    reveal();
  }
  function choose(option?: Option) {
    if (!option || option.disabled || disabled || trigger.matches(':disabled') || !options.includes(option)) return;
    if (!resetAfterChange) value = option.value; invalid = false; close(true); onchange?.(option.value);
  }
  function filter() { active = filtered.findIndex(f => !f.option.disabled); reveal(); }
  function keys(event: KeyboardEvent) {
    event.stopPropagation();
    const inSearch = event.target === search;
    if (event.key === 'Escape') { event.preventDefault(); close(true); }
    else if (event.key === 'ArrowDown' || event.key === 'ArrowUp' || ((event.ctrlKey || !inSearch) && ['j','k'].includes(event.key))) {
      event.preventDefault(); move(event.key === 'ArrowDown' || event.key === 'j' ? 1 : -1);
    } else if (!inSearch && ['Home','End'].includes(event.key)) { event.preventDefault(); move(event.key === 'Home' ? -1 : 1, true); }
    else if (event.key === 'Enter') { event.preventDefault(); choose(filtered[active]?.option); }
    else if (event.key === 'Tab') {
      if (inSearch && !event.shiftKey) { event.preventDefault(); list?.focus(); }
      else { close(true); } // Let the browser move from the trigger to the adjacent control.
    } else if (!inSearch && event.key.length === 1 && !event.ctrlKey && !event.metaKey && !event.altKey) {
      event.preventDefault(); query += event.key; filter(); search?.focus();
    }
  }
  function triggerKey(event: KeyboardEvent) {
    if (['ArrowDown','ArrowUp','Home','End'].includes(event.key) || (event.key.length === 1 && !event.ctrlKey && !event.metaKey && !event.altKey && event.key !== ' ')) {
      event.preventDefault(); event.stopPropagation(); void show().then(() => {
        if (event.key === 'ArrowUp' || event.key === 'End') move(1, true);
        else if (event.key === 'Home') move(-1, true);
        else if (event.key.length === 1) { query = event.key; filter(); }
      });
    } else if (event.ctrlKey && ['j','k'].includes(event.key)) {
      event.preventDefault(); event.stopPropagation(); void show().then(() => move(event.key === 'j' ? 1 : -1));
    }
  }
  function outside(event: PointerEvent) { if (open && !root.contains(event.target as Node)) close(); }
  $effect(() => { if (disabled && open) close(); });
  $effect(() => { if (open && (!filtered[active] || filtered[active].option.disabled)) active = filtered.findIndex(f => !f.option.disabled); });
</script>

<svelte:window onpointerdown={outside} onresize={() => open && position()} onscrollcapture={() => open && position()} />
<div class="select-control {cls}" bind:this={root}>
  <button {...rest} bind:this={trigger} type="button" class="select-trigger" role="combobox" {disabled} aria-label={label} data-value={value ?? ''}
    aria-haspopup="listbox" aria-expanded={open} aria-controls={open ? `${uid}-list` : undefined} aria-required={required || undefined} aria-invalid={invalid || undefined}
    onclick={() => open ? close() : void show()} onkeydown={triggerKey}>
    <span>{selected?.label ?? (value !== undefined && value !== '' ? String(value) : placeholder)}</span><svg aria-hidden="true" viewBox="0 0 16 16" width="16" height="16"><path d="m4 6 4 4 4-4" fill="none" stroke="currentColor" stroke-width="1.5" /></svg>
  </button>
  {#if required || name}<input class="validation" type="text" tabindex="-1" aria-hidden="true" {name} {required} {disabled} value={value ?? ''}
    oninvalid={event => { event.preventDefault(); invalid = true; void show(); }} />{/if}
  {#if invalid}<span class="invalid" role="alert">Choose an option.</span>{/if}
  {#if open}
    <div use:popup bind:this={surface} popover="manual" class="select-popup" style:left="{left}px" style:top="{top}px" style:width="{width}px" style:max-height="{height}px">
      <input bind:this={search} value={query} oninput={event => { query = event.currentTarget.value; filter(); }} onkeydown={keys} type="search" role="combobox" aria-label={label ? `Filter ${label}` : 'Filter choices'}
        aria-expanded="true" aria-autocomplete="list" aria-controls={`${uid}-list`} aria-activedescendant={activeID} placeholder="Type to filter…" autocomplete="off" spellcheck="false" />
      <div class="select-options" bind:this={list} id={`${uid}-list`} role="listbox" tabindex="0" aria-label={label ?? 'Choices'} aria-activedescendant={activeID} onkeydown={keys}>
        {#each filtered as item, i (item.index)}
          <div id={`${uid}-option-${item.index}`} role="option" data-value={item.option.value} tabindex="-1" aria-selected={item.option.value === value} aria-disabled={item.option.disabled || undefined}
            class:active={active === i} class:unavailable={item.option.disabled} onpointermove={() => { if (!item.option.disabled) active = i; }}
            onpointerdown={event => event.preventDefault()} onclick={event => { event.preventDefault(); choose(item.option); }} onkeydown={keys}>
            <span>{item.option.label}</span><span class="check" aria-hidden="true">{item.option.value === value ? '✓' : ''}</span>
          </div>
        {:else}<p class="empty" role="status">No matching options</p>{/each}
      </div>
      <p class="hint">↑ ↓ or Ctrl J / K · Enter selects · Esc cancels</p>
    </div>
  {/if}
</div>

<style>
  .select-control { position: relative; min-width: 0; max-width: 100%; display: inline-block; }
  .select-trigger { width: 100%; min-width: 0; display: flex; align-items: center; justify-content: space-between; gap: var(--sp-4); min-height: var(--control-h); padding: var(--sp-2) var(--sp-5); font: inherit; font-size: var(--fs-sm); color: var(--text); background: var(--bg-input); border: 1px solid var(--border-soft); border-radius: var(--r-md); cursor: pointer; text-align: left; }
  .select-trigger > span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .select-trigger svg { flex: 0 0 auto; }
  .select-trigger:disabled { opacity: .5; cursor: default; }
  .select-trigger:focus-visible,.select-options:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
  .select-trigger[aria-invalid=true] { border-color: var(--error); }
  .select-popup { position: fixed; inset: auto; margin: 0; z-index: 120; box-sizing: border-box; display: flex; flex-direction: column; gap: var(--sp-3); padding: var(--sp-4); background: var(--bg-dialog); border: 1px solid var(--border); border-radius: var(--r-lg); box-shadow: var(--shadow-pop); overflow: hidden; color: var(--text); font-size: var(--fs-sm); text-align: left; }
  .select-popup input { width: 100%; min-width: 0; flex: 0 0 auto; }
  .select-options { overflow-y: auto; min-height: 0; overscroll-behavior: contain; }
  [role=option] { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-4); padding: var(--sp-4) var(--sp-5); border-radius: var(--r-sm); cursor: pointer; overflow-wrap: anywhere; }
  [role=option].active { background: var(--surface-menu-selected); box-shadow: var(--shadow-menu-selected); }
  [role=option].unavailable { color: var(--text-dim); cursor: default; }
  .check { flex: 0 0 auto; width: 1em; color: var(--accent); }
  .hint,.empty { margin: 0; padding: var(--sp-3); color: var(--text-dim); font-size: var(--fs-xs); }
  .hint { flex: 0 0 auto; }
  .invalid { display: block; color: var(--error); font-size: var(--fs-xs); }
  .validation { display: none; }
</style>

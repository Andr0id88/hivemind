<script lang="ts">
  // The Agent menu (Ctrl Space a): another agent about the session in the
  // active pane. t take over · o second opinion · r review · p pair ·
  // c council · h hand back (in a partner pane). A partner is chosen from
  // the other vendors first, with m for its model, and opens beside the pane.
  import { tick, untrack } from "svelte";
  import { AGENTS, agentName } from "./agents";
  import { nav, note } from "./nav.svelte";
  import { go } from './keys/global';
  import { terminals } from "./terminals.svelte";
  import { errText } from "./api/rpc";
  import { modelChoices } from "./api/models";
  import { handBack, isPartner, openCouncil, openPartner, type Action, type Here } from "./api/pairs";
  import { partnerOrder, readsPane } from "./partners";
  import Dialog from "./ui/Dialog.svelte";
  import GoophyStatus from "./GoophyStatus.svelte";
  import ModelPicker from "./ModelPicker.svelte";
  import type { ModelChoice } from "./models";

  let { opencodeMissing = false }: { opencodeMissing?: boolean } = $props();
  let modelsLoading = $state(false);
  let catalogError = $state("");
  let request = 0;
  let here = $state<Here | null>(null);
  let partnerHere = $state(false);
  let busy = $state(false);
  let partners = $state<string[]>([]);
  let chosen = $state(0);
  let model = $state("");
  let picking = $state(false);
  let choices = $state<ModelChoice[]>([]);
  let current = $state("");
  let source = $state("");
  let list: HTMLDivElement | undefined = $state();

  const ACTIONS: { key: string; id: "takeover" | Action | "council" | "handback" | "context"; label: string }[] = [
    { key: "x", id: "context", label: "Context details for this session" },
    { key: "t", id: "takeover", label: "Take over: continue with another agent" },
    { key: "o", id: "opinion", label: "Second opinion on its last answer" },
    { key: "r", id: "review", label: "Review the changes" },
    { key: "p", id: "pair", label: "Pair on this" },
    { key: "c", id: "council", label: "Ask the council" },
    { key: "h", id: "handback", label: "Hand back the answer" },
  ];
  const shown = $derived(ACTIONS.filter((a) => a.id !== "handback" || partnerHere));
  const action = $derived(nav.agentMenu === "opinion" || nav.agentMenu === "review" || nav.agentMenu === "pair" ? nav.agentMenu : null);

  // The pane is read when the menu opens, and kept while it moves to the
  // partner picker and back: the partner goes beside the pane it was opened on.
  let before = "";
  $effect(() => {
    const now = nav.agentMenu;
    const open = readsPane(before, now);
    before = now;
    if (!open) return;
    untrack(() => {
      here = null; partnerHere = false; model = ""; picking = false; busy = false;
      void terminals.context().then(async (c) => {
        if (!c?.agent) { nav.agentMenu = ""; note("Focus a pane running an agent"); return; }
        here = { agent: c.agent, session: c.session, dir: c.dir, pane: c.pane ?? "", tab: c.tab ?? "" };
        partnerHere = here.pane ? await isPartner(here.pane).catch(() => false) : false;
        partners = partnerOrder(here.agent).filter((a) => !(a === "opencode" && opencodeMissing) && AGENTS.some((x) => x.id === a));
        chosen = 0;
      }, (e) => { nav.agentMenu = ""; note(errText(e)); });
    });
  });

  // Choosing a partner replaces the menu's buttons: focus follows to the
  // chosen partner, or keys would land outside the dialog.
  $effect(() => {
    if (!action || !here || picking) return;
    void chosen;
    void tick().then(() => list?.querySelector<HTMLElement>("button.active")?.focus());
  });

  async function pick(id: (typeof ACTIONS)[number]["id"]) {
    if (!here || busy) return;
    if (id === "context") { go('terminals'); nav.terminalContext = true; return; }
    if (id === "takeover") { nav.agentMenu = ""; nav.continueTerminal = true; return; }
    if (id === "opinion" || id === "review" || id === "pair") { nav.agentMenu = id; chosen = 0; return; }
    busy = true;
    try {
      if (id === "council") { await openCouncil(here); nav.agentMenu = ""; }
      if (id === "handback") { await handBack(here.pane); nav.agentMenu = ""; terminals.focusActive(); }
    } catch (e) { nav.agentMenu = ""; note(errText(e), 4000); }
    finally { busy = false; }
  }

  async function start() {
    if (!here || !action || busy) return;
    busy = true;
    try {
      await openPartner(action, here, partners[chosen], model);
      nav.agentMenu = "";
      terminals.focusActive();
    } catch (e) { nav.agentMenu = ""; note(errText(e), 4000); }
    finally { busy = false; }
  }

  async function models() {
    if (!here) return;
    const n = ++request;
    choices = []; current = ""; source = ""; catalogError = "";
    picking = true;
    modelsLoading = true;
    try {
      const c = await modelChoices(partners[chosen], here.dir);
      if (n !== request) return;
      choices = c.models ?? []; current = c.current.model; source = c.current.source; catalogError = c.catalogError ?? "";
    } catch (e) {
      if (n === request) catalogError = errText(e);
    } finally {
      if (n === request) modelsLoading = false;
    }
  }

  function key(e: KeyboardEvent): boolean {
    if (picking || e.ctrlKey || e.altKey || e.metaKey || e.isComposing) return false;
    const k = e.key.toLowerCase();
    if (!action) {
      const a = shown.find((x) => x.key === k);
      if (a) { e.preventDefault(); e.stopPropagation(); void pick(a.id); return true; }
      return false;
    }
    if (k === "arrowdown" || k === "arrowup") {
      e.preventDefault(); e.stopPropagation();
      chosen = (chosen + (k === "arrowdown" ? 1 : partners.length - 1)) % partners.length; model = "";
      return true;
    }
    if (k === "enter" && !(e.target as HTMLElement).closest('button:not([role="option"])')) { e.preventDefault(); e.stopPropagation(); void start(); return true; }
    if (k === "m") { e.preventDefault(); e.stopPropagation(); void models(); return true; }
    return false;
  }
</script>

{#if nav.agentMenu && here}
  <Dialog title={action ? `${ACTIONS.find((a) => a.id === action)?.label} · with whom?` : "Agent"} onclose={() => (nav.agentMenu = action ? "menu" : "")} {busy} onkey={key}>
    {#if picking}
      <ModelPicker agent={agentName(partners[chosen])} {current} {source} {choices} {catalogError} loading={modelsLoading}
        onchoose={(m) => { model = m; picking = false; }} onclose={() => (picking = false)} />
    {:else if action}
      <div class="list" role="listbox" aria-label="Partner" bind:this={list}>
        {#each partners as p, i (p)}
          <button class="menu-row" type="button" role="option" aria-selected={i === chosen} class:active={i === chosen}
            onfocus={() => { if (chosen !== i) { chosen = i; model = ""; } }}
            onclick={() => { chosen = i; void start(); }}>
            {agentName(p)}{#if i === chosen && model}<span class="model">· {model}</span>{/if}
          </button>
        {/each}
      </div>
      {#if partners[chosen] === "opencode"}<GoophyStatus {model} />{/if}
      <p class="hint"><kbd>↑</kbd> / <kbd>↓</kbd> choose · <kbd>Enter</kbd> open beside · <kbd>m</kbd> model · <kbd>Esc</kbd> back</p>
    {:else}
      <div class="list">
        {#each shown as a (a.id)}
          <button class="menu-row" type="button" onclick={() => void pick(a.id)}><kbd>{a.key}</kbd> {a.label}</button>
        {/each}
      </div>
      <p class="hint">About {agentName(here.agent)} in {here.dir.split("/").pop()}</p>
    {/if}
  </Dialog>
{/if}

<style>
  .list { display: flex; flex-direction: column; gap: var(--sp-1); }
  .list button { font: inherit; text-align: left; border: 0; background: none; color: var(--text-dim); min-height: var(--menu-row-h); padding: var(--sp-6); border-radius: var(--r-md); cursor: pointer; display: flex; gap: var(--sp-5); align-items: center; }
  .list button:hover, .list button.active, .list button:focus-visible { background: var(--surface-menu-selected); color: var(--text); outline: none; }
  .model { color: var(--text-faint); }
  .hint { margin: var(--sp-6) 0 0; color: var(--text-faint); font-size: var(--fs-xs); }
</style>

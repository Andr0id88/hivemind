<script lang="ts">
  import { untrack } from "svelte";
  import { nav } from "./nav.svelte";
  import { inbox, type InboxItem } from "./inbox.svelte";
  import { errText } from "./api/rpc";
  import { fuzzy } from "./keys/fuzzy";
  import { menuStep } from "./keys/menu";
  import { agentName } from "./agents";
  import { base } from "./format";
  import { elapsed, planLine, visible } from "./progress";
  import Dialog from "./ui/Dialog.svelte";
  import Dot from "./ui/Dot.svelte";
  import Notice from "./ui/Notice.svelte";

  let { now }: { now: number } = $props();
  let workers = $state<InboxItem[]>([]);
  let query = $state("");
  let selected = $state("");
  let loading = $state(false);
  let busy = $state(false);
  let error = $state("");
  let loadError = $state("");
  let restoreFocus = $state(true);
  let list: HTMLDivElement | undefined = $state();
  const id = (i: InboxItem) => `${i.agent}/${i.session}`;
  const rows = $derived(workers.filter((i) => fuzzy(query, `${agentName(i.agent)} ${i.title} ${i.project} ${i.activity || ""} ${i.plan?.current || ""}`) !== null));
  const active = $derived(Math.max(0, rows.findIndex((i) => id(i) === selected)));

  $effect(() => {
    if (nav.picker !== "working") return;
    let cancelled = false, reading = false;
    untrack(() => { workers = inbox.attention; query = ""; selected = ""; error = ""; loadError = ""; loading = true; busy = false; restoreFocus = true; });
    const refresh = async () => {
      if (reading || cancelled) return;
      reading = true;
      try {
        await inbox.refresh();
        if (!cancelled) { workers = inbox.attention; loadError = inbox.error; }
      } catch (e) { if (!cancelled) loadError = errText(e); }
      finally { reading = false; if (!cancelled) loading = false; }
    };
    void refresh();
    const timer = setInterval(refresh, 3000);
    return () => { cancelled = true; clearInterval(timer); };
  });
  $effect(() => { void query; selected = ""; });

  async function show(i: InboxItem | undefined) {
    if (!i || busy) return;
    busy = true; error = "";
    restoreFocus = !!i.pane && !i.pane.socket;
    try { await inbox.show(i); nav.picker = null; }
    catch (e) { restoreFocus = true; error = errText(e); }
    finally { busy = false; }
  }

  function key(e: KeyboardEvent): boolean {
    if (busy || e.isComposing) return false;
    const step = e.key === "ArrowDown" ? 1 : e.key === "ArrowUp" ? -1 : menuStep(e);
    if (step !== null) {
      e.preventDefault(); e.stopPropagation();
      const next = Math.max(0, Math.min(rows.length - 1, active + step));
      selected = rows[next] ? id(rows[next]) : "";
      queueMicrotask(() => {
        const row = list?.querySelector<HTMLButtonElement>(`[data-row="${next}"]`);
        row?.scrollIntoView({ block: "nearest" });
        if ((e.target as HTMLElement).closest("button")) row?.focus();
      });
      return true;
    }
    if (e.key === "Enter" && !(e.target as HTMLElement).closest("button")) {
      e.preventDefault(); e.stopPropagation();
      if (!e.repeat) void show(rows[active]);
      return true;
    }
    return false;
  }
</script>

{#if nav.picker === "working"}
  <Dialog title="Agent activity" onclose={() => (nav.picker = null)} {busy} {restoreFocus} onkey={key}>
    <input class="search" bind:value={query} disabled={busy} data-autofocus aria-label="Find agent activity" placeholder="Search agent, task or project…" spellcheck="false" />
    <div class="results" bind:this={list}>
      {#each rows as i, n (id(i))}
        {@const background = visible(i.running ?? [], 2)}
        <button type="button" class="menu-row" class:active={active === n} disabled={busy} data-row={n} onclick={() => show(i)} onfocus={() => (selected = id(i))}>
          <span class="head"><Dot agent={i.agent} /><strong>{i.source === "board" && !i.agent ? "Work" : agentName(i.agent)}</strong><span class="project">{base(i.project)}</span><span class="action">{i.source === "board" ? "Inspect work" : i.pane?.socket ? "Switch" : i.pane ? "Jump to tmux" : "View session"}</span></span>
          <span class="title">{i.title || base(i.project) || "Untitled session"}</span>
          <span class="status" class:waiting={i.state === "idle" || i.state === "permission" || i.state === "failed"}>{i.state === "idle" ? "Ready for input" : inbox.line(i, "")}{#if i.state === "permission" && !i.exact} (likely){/if}<span class="duration"> · {elapsed(i.since, now)} in this state</span></span>
          {#if i.plan && i.plan.total > 0}
            <span class="plan"><span class="track" role="progressbar" aria-label="Plan tasks complete" aria-valuemin="0" aria-valuemax={i.plan.total} aria-valuenow={i.plan.done}><span style="width: {Math.min(100, Math.max(0, 100 * i.plan.done / i.plan.total))}%; background: var(--agent-{i.agent})"></span></span><span>{planLine(i.plan)}</span></span>
          {:else}<span class="detail">Task progress not reported</span>{/if}
          {#each background.rows as r}<span class="detail">↳ {r.label} · {elapsed(r.since, now)}{#if r.activity} · {r.activity}{/if}</span>{/each}
          {#if background.more}<span class="detail">+ {background.more} background tasks</span>{/if}
        </button>
      {:else}<p class="empty">{loading ? "Reading running agents…" : query.trim() ? "No matching agents." : "No agents running right now."}</p>{/each}
    </div>
    {#if error}<Notice>{error}</Notice>{/if}
    {#if loadError}<Notice>{loadError}</Notice>{/if}
    <footer><kbd>↑</kbd> <kbd>↓</kbd> choose · <kbd>Enter</kbd> switch · <kbd>Esc</kbd> cancel</footer>
  </Dialog>
{/if}

<style>
  .search { width: 100%; }
  .results { max-height: 50vh; overflow-y: auto; margin: var(--sp-6) 0; display: flex; flex-direction: column; gap: var(--sp-3); }
  .results button { font: inherit; text-align: left; border: 1px solid var(--border-soft); background: none; color: var(--text-dim); padding: var(--sp-6); border-radius: var(--r-md); display: flex; flex-direction: column; gap: var(--sp-3); cursor: pointer; width: 100%; }
  .results button.active, .results button:hover { background: var(--surface-menu-selected); border-color: var(--border); }
  .results button:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .results button:disabled { opacity: 0.6; cursor: default; }
  .head { display: flex; align-items: center; gap: var(--sp-4); font-size: var(--fs-sm); }
  .head strong { color: var(--text); font-weight: 600; }
  .project { flex: 1; min-width: 0; }
  .action { color: var(--accent); font-size: var(--fs-xs); }
  .project, .title, .detail { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .title { color: var(--text); font-size: var(--fs-md); }
  .status, .plan, .detail, footer { font-size: var(--fs-xs); }
  .waiting { color: var(--warn); }
  .duration, .project, .detail, footer { color: var(--text-faint); }
  .plan { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-4); }
  .track { display: block; width: calc(var(--sp-20) * 3); height: var(--sp-2); border-radius: var(--r-pill); background: var(--bg-raised); overflow: hidden; }
  .track > span { display: block; height: 100%; }
  .empty { margin: 0; padding: var(--sp-6); color: var(--text-faint); }
  footer { border-top: 1px solid var(--border-soft); padding-top: var(--sp-6); }
</style>

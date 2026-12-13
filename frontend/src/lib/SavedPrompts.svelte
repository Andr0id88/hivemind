<script lang="ts">
  import Select from './ui/Select.svelte';
  // Saved prompts (leader p): pick one, fill its blanks, then paste it into
  // the agent in focus or launch it as a pane, a task or a Board item.
  import { tick, untrack } from "svelte";
  import { nav } from "./nav.svelte";
  import { go } from "./keys/global";
  import { menuStep } from "./keys/menu";
  import { terminals } from "./terminals.svelte";
  import { project } from "./project.svelte";
  import { AGENTS, agentName } from "./agents";
  import { errText } from "./api/rpc";
  import { recentDirs } from "./api/overview";
  import { startTask } from "./api/tasks";
  import { addToBoard } from "./api/board";
  import { modelChoices } from "./api/models";
  import { startTask as makeAndLaunch } from "./taskstart";
  import { listPrompts, createPromptFolder, promptUsed, pasteInto, favouritePrompt, type PromptList, type PromptView, type Target } from "./api/prompts";
  import { fill } from "./blanks";
  import { order, matches, startValues, pasteTarget, formFocus, afterEdit } from "./savedprompts";
  import { editInEditor } from "./editprompt";
  import Button from "./ui/Button.svelte";
  import Dialog from "./ui/Dialog.svelte";
  import Notice from "./ui/Notice.svelte";
  import Segmented from "./ui/Segmented.svelte";
  import GoophyStatus from "./GoophyStatus.svelte";
  import ModelPicker from "./ModelPicker.svelte";
  import type { ModelChoice } from "./models";

  let list = $state<PromptList | null>(null);
  let query = $state("");
  let selected = $state(0);
  let chosen = $state<PromptView | null>(null);
  let values = $state<Record<string, string>>({});
  let target = $state<Target>("paste");
  let agent = $state("claude");
  let model = $state("");
  let dir = $state("");
  let dirs = $state<string[]>([]);
  let busy = $state(false);
  let error = $state("");
  let picking = $state(false);
  let choices = $state<ModelChoice[]>([]);
  let current = $state(""), source = $state("");
  let results: HTMLDivElement | undefined = $state();
  let box: HTMLDivElement | undefined = $state();

  // Picker and form share one dialog: the field that had focus goes when the
  // stage changes, so focus follows (the first blank, or the search).
  $effect(() => {
    void chosen; void picking;
    if (!nav.savedPrompts) return;
    void tick().then(() => box?.querySelector<HTMLElement>(chosen ? formFocus(chosen.blanks?.length ?? 0) : "input.search")?.focus());
  });

  const rows = $derived.by(() => {
    const all = order(list?.prompts ?? []);
    if (!query.trim()) return all;
    return all.map((p) => ({ p, s: matches(p, query) })).filter((x) => x.s !== null).sort((a, b) => b.s! - a.s!).map((x) => x.p);
  });
  const filled = $derived(chosen ? fill(chosen.text, values) : { out: "", empty: [] });
  const TARGETS: { value: Target; label: string }[] = [
    { value: "paste", label: "Paste" }, { value: "pane", label: "Pane" }, { value: "task", label: "Task" }, { value: "board", label: "Board" }];

  async function load() {
    try { list = await listPrompts(); } catch (e) { error = errText(e); }
  }

  $effect(() => {
    if (!nav.savedPrompts) return;
    untrack(() => {
      list = null; query = ""; selected = 0; chosen = null; error = ""; busy = false; picking = false;
      dir = project.dir;
      const requested = nav.savedPromptID;
      nav.savedPromptID = "";
      void load().then(() => {
        if (!nav.savedPrompts || !requested) return;
        const prompt = list?.prompts?.find(p => p.id === requested);
        if (prompt) choose(prompt);
        else if (!error) error = "This saved prompt is no longer available. Refresh the command palette or choose another prompt.";
      });
      recentDirs().then((d) => { dirs = d; if (!dir && d.length) dir = d[0]; }, () => {});
    });
  });
  $effect(() => { void query; selected = 0; });

  function choose(p: PromptView | undefined) {
    if (!p) return;
    if (p.broken) { error = `${p.id}.md is broken: ${p.broken} (${list?.dir}/${p.id}.md)`; return; }
    chosen = p; error = "";
    values = startValues(p);
    target = p.target;
    agent = AGENTS.some((a) => a.id === p.agent) ? p.agent : "claude";
    model = "";
  }

  async function launch() {
    if (!chosen || busy) return;
    const text = filled.out;
    if (!text.trim()) { error = "The filled prompt is empty"; return; }
    busy = true; error = "";
    try {
      if (target === "paste") {
        const where = pasteTarget(await terminals.context().catch(() => null), nav.view);
        if (typeof where === "string") throw new Error(where);
        await pasteInto(where.pane, where.tab, text);
      } else if (!dir) {
        throw new Error("Choose a project first");
      } else if (target === "pane") {
        await terminals.place({ kind: agent, dir, prompt: text, model }, "window");
      } else if (target === "task") {
        const { launchError } = await makeAndLaunch(() => startTask(dir, agent, text),
          (t) => terminals.place({ kind: t.agent, dir: t.worktree, prompt: t.prompt, model }, "window"));
        if (launchError) throw launchError;
      } else {
        await addToBoard(text, dir, agent);
      }
      void promptUsed(chosen.id, values).catch(() => {});
      nav.savedPrompts = false;
      if (target === "paste") terminals.focusActive();
      else if (target === "board") { nav.workTab = "tasks"; go("tasks"); }
      else go("terminals");
    } catch (e) { error = errText(e); }
    finally { busy = false; }
  }

  async function models() {
    picking = true;
    const c = await modelChoices(agent, dir).catch(() => null);
    choices = c?.models ?? []; current = c?.current.model ?? ""; source = c?.current.source ?? "";
  }

  // Ctrl E: edit the prompt in the app, over this dialog, and come back to
  // it; a broken file cannot be read as a prompt, so it opens in the editor.
  let editing = "";
  function edit(p: PromptView | undefined) {
    if (!p) return;
    if (p.broken) { void editInEditor(p.id).catch((e) => (error = errText(e))); return; }
    editing = p.id;
    nav.promptEditor = { id: p.id, text: "" };
  }
  $effect(() => {
    if (nav.promptEditor || !editing) return;
    const id = editing;
    editing = "";
    untrack(() => void load().then(() => {
      if (!nav.savedPrompts) return;
      if (chosen) {
        const r = afterEdit(list?.prompts ?? [], id, values);
        if (r.prompt) { chosen = r.prompt; values = r.values; } else chosen = null;
      } else {
        const r = afterEdit(rows, id, {});
        if (r.index >= 0) selected = r.index;
      }
    }));
  });

  // Ctrl F: a favourite stays at the top; the selection stays on it.
  async function toggleFav(p: PromptView | undefined) {
    if (!p || p.broken) return;
    try { await favouritePrompt(p.id, !p.fav); } catch (e) { error = errText(e); return; }
    await load();
    const r = afterEdit(rows, p.id, {});
    if (r.index >= 0) selected = r.index;
  }

  function key(e: KeyboardEvent): boolean {
    if (e.isComposing || busy || picking) return false;
    if (!chosen && e.ctrlKey && !e.altKey && e.key.toLowerCase() === "f") {
      e.preventDefault(); e.stopPropagation();
      void toggleFav(rows[selected]);
      return true;
    }
    if (e.ctrlKey && !e.altKey && e.key.toLowerCase() === "e") {
      e.preventDefault(); e.stopPropagation();
      edit(chosen ?? rows[selected]);
      return true;
    }
    if (!chosen) {
      const step = e.key === "ArrowDown" ? 1 : e.key === "ArrowUp" ? -1 : menuStep(e);
      if (step !== null) {
        e.preventDefault(); e.stopPropagation();
        selected = Math.max(0, Math.min(rows.length - 1, selected + step));
        queueMicrotask(() => results?.querySelector(`[data-row="${selected}"]`)?.scrollIntoView({ block: "nearest" }));
        return true;
      }
      if (e.key === "Enter" && !(e.target as HTMLElement).closest("button")) { e.preventDefault(); e.stopPropagation(); choose(rows[selected]); return true; }
      return false;
    }
    if (e.altKey && ["1", "2", "3", "4"].includes(e.key)) { e.preventDefault(); e.stopPropagation(); target = TARGETS[Number(e.key) - 1].value; return true; }
    if (e.key === "m" && e.altKey && target !== "paste") { e.preventDefault(); e.stopPropagation(); void models(); return true; }
    if (e.key === "Enter" && !e.shiftKey && (e.target as HTMLElement).tagName !== "TEXTAREA" && !(e.target as HTMLElement).closest("button")) {
      e.preventDefault(); e.stopPropagation(); void launch(); return true;
    }
    return false;
  }
</script>

{#if nav.savedPrompts}
  <div class="stage" bind:this={box}>
  <Dialog title={chosen ? chosen.name : "Saved prompts"} wide={!!chosen} {busy} onkey={key}
    onclose={() => { if (chosen) chosen = null; else nav.savedPrompts = false; }}>
    {#if picking}
      <ModelPicker agent={agentName(agent)} {current} {source} {choices} loading={false}
        onchoose={(m) => { model = m; picking = false; }} onclose={() => (picking = false)} />
    {:else if !chosen}
      <input class="search" bind:value={query} data-autofocus aria-label="Find a saved prompt" placeholder="Search saved prompts…" spellcheck="false" />
      <div class="results" bind:this={results}>
        {#each rows as p, i (p.id)}
          <button type="button" class="menu-row" class:active={selected === i} class:broken={!!p.broken} data-row={i}
            onfocus={() => (selected = i)} onclick={() => choose(p)}>
            <span class="body"><span class="title">{#if p.fav}<span class="fav" aria-label="Favourite">★</span> {/if}{p.name}</span>
              <span class="meta">{p.broken ? `broken: ${p.broken}` : p.text.split("\n")[0]}</span></span>
            <span class="action">{p.broken ? "" : p.target}</span>
          </button>
        {:else}
          <p class="empty">
            {#if !list}Loading…
            {:else if !list.exists}No prompts folder yet at <code>{list.dir}</code>.
              <button type="button" class="link" onclick={async () => { await createPromptFolder().catch((e) => (error = errText(e))); await load(); }}>Create it</button>
            {:else if query.trim()}No saved prompt matches.
            {:else}No saved prompts yet. Save one from Ctrl P search, or <button type="button" class="link" onclick={() => { nav.savedPrompts = false; nav.promptEditor = { id: "", text: "" }; }}>write a new one</button>.{/if}
          </p>
        {/each}
      </div>
      <footer><kbd>↑</kbd> <kbd>↓</kbd> choose · <kbd>Enter</kbd> fill in · <kbd>Ctrl E</kbd> edit · <kbd>Ctrl F</kbd> favourite · <kbd>Esc</kbd> close</footer>
    {:else}
      <div class="form">
        {#each chosen.blanks ?? [] as b, i (b.name)}
          <label>{b.name}
            <input bind:value={values[b.name]} placeholder={b.default || "empty"} spellcheck="false" data-autofocus={i === 0 ? true : undefined} />
          </label>
        {/each}
        <Segmented label="Where it goes" options={TARGETS} bind:value={target} />
        {#if target !== "paste"}
          <div class="where">
            <label>Agent <Select aria-label="Agent" bind:value={agent} onchange={() => (model = "")} options={[...(AGENTS).map(a => ({value: a.id, label: String(a.name)}))]} /></label>
            <label>Project <Select aria-label="Project" bind:value={dir} options={[...(dirs).map(d => ({value: d, label: String(d)}))]} /></label>
            {#if model}<span class="model">model {model}</span>{/if}
          </div>
          {#if agent === "opencode" && target !== "board"}<GoophyStatus {model} />{/if}
        {/if}
        <pre class="preview" aria-label="The prompt as it will be sent">{filled.out}</pre>
        {#if filled.empty.length}<p class="hint">Left empty: {filled.empty.join(", ")}</p>{/if}
        <div class="actions"><Button variant="primary" class="go" onclick={launch} disabled={busy}>{target === "paste" ? "Paste" : "Launch"} <kbd>Enter</kbd></Button></div>
      </div>
      <footer><kbd>Tab</kbd> next field · <kbd>Ctrl E</kbd> edit · <kbd>Alt 1–4</kbd> where · {#if target !== "paste"}<kbd>Alt M</kbd> model · {/if}<kbd>Enter</kbd> {target === "paste" ? "paste" : "launch"} · <kbd>Esc</kbd> back</footer>
    {/if}
    {#if error}<Notice>{error}</Notice>{/if}
  </Dialog>
  </div>
{/if}

<style>
  .stage { display: contents; }
  .fav { color: var(--accent); }
  .search { width: 100%; }
  .results { max-height: 45vh; overflow-y: auto; margin: var(--sp-8) 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .results button { font: inherit; text-align: left; border: 0; background: none; color: var(--text-dim); min-height: var(--menu-row-h); padding: var(--sp-6); border-radius: var(--r-md); display: flex; align-items: center; gap: var(--sp-5); cursor: pointer; width: 100%; }
  .results button.active, .results button:hover { background: var(--surface-menu-selected); color: var(--text); }
  .results button:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .results button.broken .title { text-decoration: line-through; color: var(--text-faint); }
  .body { flex: 1; min-width: 0; }
  .title, .meta { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .meta, .action, .empty, .hint, footer, .model { color: var(--text-faint); font-size: var(--fs-xs); }
  .link { all: unset; color: var(--accent); cursor: pointer; text-decoration: underline; }
  .form { display: flex; flex-direction: column; gap: var(--sp-5); }
  .form label { display: flex; flex-direction: column; gap: var(--sp-2); color: var(--text-dim); font-size: var(--fs-sm); }
  .where { display: flex; gap: var(--sp-6); flex-wrap: wrap; align-items: end; }
  .preview { white-space: pre-wrap; max-height: 30vh; overflow-y: auto; margin: 0; padding: var(--sp-5); background: var(--surface-panel); border-radius: var(--r-md); font-size: var(--fs-sm); }
  footer { margin-top: var(--sp-6); }
  .actions { display: flex; justify-content: flex-end; }
</style>

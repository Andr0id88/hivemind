<script lang="ts">
  // "Continue with…": hand a session to another agent. The handoff is
  // written to a file first, shown here to read or edit, and sent only on
  // Send: the other agent opens in a terminal with it as its first prompt.
  import { defaultAgent } from "./settings.svelte";
  import { AGENTS, agentName } from "./agents";
  import { loadDraft, prepare, prepareDir, saveDraft, type Draft } from "./api/takeover";
  import { errText } from "./api/rpc";
  import { terminals } from "./terminals.svelte";
  import { go } from "./keys/global";
  import { tick, untrack } from "svelte";
  import Button from "./ui/Button.svelte";
  import Code from "./ui/Code.svelte";
  import Notice from "./ui/Notice.svelte";
  import Select from "./ui/Select.svelte";
  import Panel from "./ui/Panel.svelte";

  /** session, or else the newest session from had in dir; live when from is still running there. */
  let { from, session = "", dir = "", live = false, compact = false }: { from: string; session?: string; dir?: string; live?: boolean; compact?: boolean } = $props();

  let draft = $state<Draft | null>(null);
  let text = $state("");
  let editing = $state(false);
  let busy = $state(false);
  let error = $state("");
  // The default agent (settings defaults.agent) first.
  const others = $derived(AGENTS.filter((a) => a.id !== from).sort((a, b) => Number(b.id === defaultAgent()) - Number(a.id === defaultAgent())));

  const choices = $derived(others.map(a => ({ value: a.id, label: a.name })));
  const disabled = $derived(busy || (!session && !dir));

  async function start(to: string) {
    busy = true; error = ""; editing = false;
    try {
      draft = session ? await prepare(from, session, to) : await prepareDir(from, dir, to);
      text = draft.text;
    } catch (e) {
      error = errText(e);
      void restoreChoice();
    } finally { busy = false; }
  }

  // Edits go to the file as they are typed: switching panes or sessions
  // unmounts this, and the file is what Send reads.
  let saving: ReturnType<typeof setTimeout> | undefined;
  function typed() {
    clearTimeout(saving);
    const [d, t] = [draft, text];
    saving = setTimeout(() => { if (d && t.trim()) saveDraft(d.path, t).then(() => { if (draft === d) d.text = t; }, (e) => (error = errText(e))); }, 600);
  }

  async function send() {
    if (!draft || busy) return;
    busy = true; error = "";
    clearTimeout(saving);
    try {
      if (text !== draft.text) await saveDraft(draft.path, text);
      const prompt = await loadDraft(draft.path); // with edits made in the file itself
      await terminals.place({ kind: draft.to, dir: draft.dir, prompt }, "window");
      draft = null;
      go("terminals");
    } catch (e) { error = errText(e); } finally { busy = false; }
  }

  // The draft takes the keyboard: Send on open, the text when editing; Esc
  // leaves editing, then closes, and focus goes back to the buttons.
  let box: HTMLDivElement | undefined = $state();
  let bar: HTMLDivElement | undefined = $state();
  const focusIn = (sel: string) => setTimeout(() => box?.querySelector<HTMLElement>(sel)?.focus(), 0);
  $effect(() => { if (draft) untrack(() => focusIn(".row button")); });
  function toggleEdit() {
    editing = !editing;
    focusIn(editing ? "textarea" : ".row button:nth-child(2)");
  }

  function close() {
    draft = null;
    editing = false;
    void restoreChoice();
  }

  async function restoreChoice() {
    await tick();
    // A delayed preparation error should not take focus back from another view.
    if (document.activeElement === document.body || bar?.contains(document.activeElement)) bar?.querySelector("button")?.focus();
  }

  function keys(e: KeyboardEvent) {
    if (e.key === "Escape" && draft) {
      e.preventDefault(); e.stopPropagation();
      if (editing) { editing = false; focusIn(".row button:nth-child(2)"); } else close();
    }
    if (e.key === "Enter" && (e.ctrlKey || e.metaKey) && draft) { e.preventDefault(); send(); }
  }
</script>

{#if draft}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="draft" onkeydown={keys} bind:this={box}>
    <Panel title="Continue with {agentName(draft.to)}">
      <div class="meta">
        Your prompts, the files {agentName(draft.from)} changed, its plan and its last message; no tool output.
        Written to <span class="mono" title={draft.path}>{draft.path}</span>, so you can edit it there too.
      </div>
      {#if editing}
        <textarea bind:value={text} oninput={typed} rows="18" spellcheck="false" aria-label="Handoff"></textarea>
      {:else}
        <Code text={text} max={420} />
      {/if}
      {#if live}<Notice kind="warn">{agentName(draft.from)} is still running there: two agents in one directory change the same files. Stop it first, or carry on knowing that.</Notice>{/if}
      {#if error}<Notice>{error}</Notice>{/if}
      <div class="row">
        <Button variant="primary" onclick={send} disabled={busy} title="Ctrl Enter">Send to {agentName(draft.to)}</Button>
        <Button onclick={toggleEdit}>{editing ? "Preview" : "Edit"}</Button>
        <Button onclick={close}>Cancel</Button>
        <span class="hint">opens {agentName(draft.to)} in {draft.dir}</span>
      </div>
    </Panel>
  </div>
{:else}
  <div class="cw" bind:this={bar}>
    {#if compact}
      <Select aria-label="Continue with" placeholder="Continue with…" options={choices} {disabled} resetAfterChange onchange={start} />
    {:else}
      <span class="lbl">Continue with</span>
      {#each others as a (a.id)}
        <Button size="sm" aria-label="Continue with {a.name}" onclick={() => start(a.id)} {disabled} title="Hand this task to {a.name}, with a handoff you can read first">{a.name}</Button>
      {/each}
    {/if}
    {#if error}<span class="err" role="alert">{error}</span>{/if}
  </div>
{/if}

<style>
  .cw { min-width: 0; display: inline-flex; align-items: center; gap: var(--sp-3); flex-wrap: wrap; }
  .lbl { color: var(--text-faint); font-size: var(--fs-xs); }
  .err { overflow-wrap: anywhere; color: var(--error); font-size: var(--fs-xs); }
  .draft { margin-top: var(--sp-4); flex-basis: 100%; min-width: 0; }
  .meta { color: var(--text-faint); font-size: var(--fs-xs); margin-bottom: var(--sp-3); overflow-wrap: anywhere; }
  textarea { width: 100%; box-sizing: border-box; font-family: var(--mono); font-size: var(--fs-sm); }
  .row { display: flex; gap: var(--sp-4); align-items: center; flex-wrap: wrap; margin-top: var(--sp-4); }
  .hint { color: var(--text-faint); font-size: var(--fs-xs); overflow-wrap: anywhere; }
</style>

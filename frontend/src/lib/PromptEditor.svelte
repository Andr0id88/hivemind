<script lang="ts">
  import Select from './ui/Select.svelte';
  // Write a saved prompt, new or existing. Blanks are listed as they are
  // typed, so {{area}} is visibly a blank and ${{ x }} visibly is not.
  import { untrack, tick } from "svelte";
  import { nav } from "./nav.svelte";
  import { AGENTS } from "./agents";
  import { errText } from "./api/rpc";
  import { listPrompts, savePrompt, editorName, type Stamp, type Target } from "./api/prompts";
  import { editInEditor } from "./editprompt";
  import { blanks } from "./blanks";
  import Dialog from "./ui/Dialog.svelte";
  import Notice from "./ui/Notice.svelte";
  import Segmented from "./ui/Segmented.svelte";
  import Button from "./ui/Button.svelte";

  import PromptImprovement from './PromptImprovement.svelte';
  import {selectPrompt,type PromptSelection} from './prompt-improvement';
  import {commands} from './keys/commands.svelte';
  import {keys} from './keys/keys.svelte';
  import {chord} from './keys/bindings';
  let promptInput:HTMLTextAreaElement|undefined=$state(),improveButton:HTMLButtonElement|undefined=$state(),panel:PromptImprovement|undefined=$state();
  let selectedStart=$state(0),selectedEnd=$state(0),selection=$state<PromptSelection|null>(null),improvementShown=$state(false),wordingActive=$state(false),loading=$state(false),editorSession=$state(0);
  let loadSequence=0;
  function selected(){return selectPrompt(text,selectedStart,selectedEnd);}
  function rememberSelection(){if(promptInput){selectedStart=promptInput.selectionStart;selectedEnd=promptInput.selectionEnd;}}
  async function improve(){if(busy||loading)return;error='';try{if(!selection)selection=selected();improvementShown=true;await tick();panel?.focus();}catch(e){error=errText(e);promptInput?.focus();}}
  function hideImprovement(){improvementShown=false;void tick().then(()=>improveButton?.focus());}
  async function close(){if(busy||wordingActive)return;try{await panel?.close();nav.promptEditor=null;}catch(e){error=errText(e);}}
  $effect(()=>{if(!nav.promptEditor)return;return untrack(()=>commands.add({id:'prompt.improve',title:'Improve selected prompt wording',group:'Prompts',available:()=>!!nav.promptEditor&&!busy&&!loading,run:improve}));});
  let name = $state(""), text = $state(""), agent = $state(""), target = $state<Target>("paste");
  let id = $state(""), stamp = $state<Stamp>({ modTime: 0, size: 0 });
  let busy = $state(false), error = $state("");
  let loaded = "";  // the prompt as opened, to tell whether it was changed
  let editorLabel = $state("your editor");
  const snapshot = () => JSON.stringify([name, text, agent, target]);
  const found = $derived(blanks(text));

  $effect(() => {
    const ed = nav.promptEditor;
    if (!ed) return;
    untrack(() => {
      const seq=++loadSequence;editorSession++;selection=null;improvementShown=false;wordingActive=false;selectedStart=selectedEnd=0;loading=!!ed.id;
      error = ""; busy = false; id = ed.id; name = ""; text = ed.text; agent = ""; target = "paste"; stamp = { modTime: 0, size: 0 };
      loaded = snapshot();
      void editorName().then((n) => (editorLabel = n), () => {});
      if (!ed.id) return;
      void listPrompts().then((l) => {
        if(seq!==loadSequence||nav.promptEditor!==ed)return;loading=false;
        const p = l.prompts?.find((x) => x.id === ed.id);
        if (!p) { error = "That prompt is gone"; return; }
        name = p.name; text = p.text; agent = p.agent; target = p.target; stamp = p.stamp;
        loaded = snapshot();
      }, (e) => {if(seq===loadSequence&&nav.promptEditor===ed){loading=false;error=errText(e);}});
    });
  });

  async function save() {
    if (busy||wordingActive||loading) return;
    busy = true; error = "";
    try {
      await panel?.close();
      await savePrompt({ id, name, text, agent, target }, stamp);
      nav.promptEditor = null;
    } catch (e) { error = errText(e); }
    finally { busy = false; }
  }

  // Ctrl O: the file in your editor. What was changed here is saved first,
  // so nothing typed is lost; a new prompt is saved to have a file at all.
  async function openEditor() {
    if (busy||wordingActive||loading) return;
    busy = true; error = "";
    try {
      let at = id;
      if (!at || snapshot() !== loaded) at = (await savePrompt({ id, name, text, agent, target }, stamp)).id;
      await editInEditor(at);
    } catch (e) { error = errText(e); }
    finally { busy = false; }
  }

  function key(e: KeyboardEvent): boolean {
    if((e.ctrlKey||e.metaKey||e.altKey)&&keys.keysFor("palette.open").includes(chord(e))){e.preventDefault();e.stopPropagation();nav.paletteMode="commands";nav.palette=true;return true;}
    if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) { e.preventDefault(); e.stopPropagation(); void save(); return true; }
    if (e.ctrlKey && !e.altKey && e.key.toLowerCase() === "o") { e.preventDefault(); e.stopPropagation(); void openEditor(); return true; }
    return false;
  }
</script>

{#if nav.promptEditor}
 <div class:covered={nav.palette||nav.rebuild} inert={nav.palette||nav.rebuild}>
  <Dialog title={id ? "Edit saved prompt" : "Save as prompt"} wide busy={busy||wordingActive} onkey={key} onclose={close}>
    <div class="form">
      <label>Name <input disabled={loading} bind:value={name} data-autofocus maxlength="80" placeholder="Review a branch" /></label>
      <label>Prompt <textarea data-prompt-draft aria-label="Saved prompt text" bind:this={promptInput} bind:value={text} disabled={loading||busy} onselect={rememberSelection} onkeyup={rememberSelection} onpointerup={rememberSelection} rows="10" spellcheck="false"></textarea></label>
      <div class="wording-actions"><button class="wording-trigger" bind:this={improveButton} onclick={improve} disabled={busy||loading||wordingActive}>Improve wording</button><Button onclick={()=>{promptInput?.focus();promptInput?.select();rememberSelection();}} disabled={busy||loading}>Select all prompt text</Button><Button onclick={()=>{nav.paletteMode="commands";nav.palette=true;}}>Search commands</Button></div>
      <p class="hint">Select the passage to improve. Placeholders must be selected whole. Generation and applying a proposal never save or submit this prompt.</p>
      <p class="hint">{#if found.length}Blanks: {found.map((b) => b.default ? `${b.name} (default ${b.default})` : b.name).join(", ")}{:else}No blanks yet: write {"{{name}}"} or {"{{name=default}}"} where a value goes.{/if}</p>
      <Segmented label="When used, by default" options={[{ value: "paste", label: "Paste" }, { value: "pane", label: "Pane" }, { value: "task", label: "Task" }, { value: "board", label: "Board" }]} bind:value={target} />
      <label>Agent for new work <Select aria-label="Agent for new work" bind:value={agent} options={[{value: "", label: "Usual default"}, ...(AGENTS).map(a => ({value: a.id, label: String(a.name)}))]} /></label>
    </div>
    {#if loading}<p role="status">Reading saved prompt…</p>{/if}
    {#key editorSession}{#if selection}<div class:hidden={!improvementShown}><PromptImprovement bind:this={panel} {selection} current={text} onapply={value=>text=value} onselection={selected} onhide={hideImprovement} onactive={active=>wordingActive=active}/></div>{/if}{/key}
    {#if error}<Notice>{error}</Notice>{/if}
    <footer>
      <Button onclick={openEditor} disabled={busy || wordingActive || loading || (!id && (!name.trim() || !text.trim()))} title="Open the file in a new workspace window; saved changes come back here by themselves">Open in {editorLabel} <kbd>Ctrl O</kbd></Button>
      <Button variant="primary" onclick={save} disabled={busy || wordingActive || loading || !name.trim() || !text.trim()}>Save <kbd>Ctrl Enter</kbd></Button>
    </footer>
  </Dialog>
 </div>
{/if}

<style>
  .covered { visibility:hidden; }
  .hidden{display:none}.wording-actions{display:flex;flex-wrap:wrap;gap:var(--sp-3)}.wording-trigger{font:var(--fs-sm) var(--font);color:var(--text);background:var(--surface-button);border:1px solid var(--border);border-radius:var(--r-md);padding:var(--sp-3) var(--sp-5);cursor:pointer}.wording-trigger:disabled{opacity:.5;cursor:default}.wording-trigger:focus-visible{outline:2px solid var(--accent);outline-offset:2px}
  .form { display: flex; flex-direction: column; gap: var(--sp-5); }
  .form label { display: flex; flex-direction: column; gap: var(--sp-2); color: var(--text-dim); font-size: var(--fs-sm); }
  textarea { font-family: var(--mono); }
  .hint { color: var(--text-faint); font-size: var(--fs-xs); margin: 0; }
  footer { margin-top: var(--sp-6); display: flex; justify-content: flex-end; flex-wrap:wrap; gap: var(--sp-4); }
</style>

<script lang="ts">
  import ReadFailure from "../lib/ui/ReadFailure.svelte";
  let readError = $state("");
  import { onMount } from "svelte";
  import { Events } from "@wailsio/runtime";
  import { nav } from "../lib/nav.svelte";
  import { errText } from "../lib/api/rpc";
  import { listPrompts, deletePrompt, openPromptFolder, createPromptFolder, savePrompt, favouritePrompt, type PromptList, type PromptView } from "../lib/api/prompts";
  import Button from "../lib/ui/Button.svelte";
  import Confirm from "../lib/ui/Confirm.svelte";
  import Notice from "../lib/ui/Notice.svelte";
  import { editInEditor } from "../lib/editprompt";

  let list = $state<PromptList | null>(null);
  let error = $state("");
  let removing = $state<PromptView | null>(null);
  const load = () => listPrompts().then((l) => {list=l;readError="";}, (e) => (readError = errText(e)));
  onMount(() => { void load(); return Events.On("prompts:changed", () => void load()); });
</script>

<p class="where">Folder: <code>{list?.dir ?? "…"}</code>
  {#if list?.exists}<Button size="sm" onclick={() => openPromptFolder().catch((e) => (error = errText(e)))}>Open folder</Button>
  {:else if list}<Button size="sm" onclick={async () => { await createPromptFolder().catch((e) => (error = errText(e))); await load(); }}>Create it</Button>{/if}
  <Button size="sm" variant="primary" onclick={() => (nav.promptEditor = { id: "", text: "" })}>New prompt</Button></p>
{#if error}<Notice>{error}</Notice>{/if}
{#if readError}<ReadFailure what="saved prompts" error={readError} retry={load} retained={!!list} />{/if}
<ul>
  {#each list?.prompts ?? [] as p (p.id)}
    <li>
      <div class="head"><button type="button" class="fav" aria-pressed={p.fav} title={p.fav ? "Favourite: stays at the top of leader p (Ctrl F there)" : "Make a favourite"}
          onclick={() => favouritePrompt(p.id, !p.fav).then(load, (e) => (error = errText(e)))}>{p.fav ? "★" : "☆"}</button> <b>{p.name}</b> <span class="meta">{p.id}.md · {p.broken ? `broken: ${p.broken}` : `${p.target}${p.agent ? ` · ${p.agent}` : ""}`}</span></div>
      {#if !p.broken}<div class="text">{p.text.split("\n")[0]}</div>{/if}
      <div class="acts">
        {#if !p.broken}<Button size="sm" onclick={() => (nav.promptEditor = { id: p.id, text: p.text })}>Edit</Button>
        <Button size="sm" onclick={() => savePrompt({ name: `${p.name} copy`, text: p.text, agent: p.agent, target: p.target }).catch((e) => (error = errText(e)))}>Duplicate</Button>{/if}
        <Button size="sm" onclick={() => editInEditor(p.id).catch((e) => (error = errText(e)))}>Open in editor</Button>
        <Button size="sm" onclick={() => (removing = p)}>Delete…</Button>
      </div>
    </li>
  {:else}
    <li class="meta">{list?.exists ? "No saved prompts yet." : ""}</li>
  {/each}
</ul>
{#if removing}
  <Confirm confirm="Delete" danger
    onconfirm={async () => { const r = removing!; removing = null; await deletePrompt(r.id, r.stamp).catch((e) => (error = errText(e))); }}
    oncancel={() => (removing = null)}>
    {#snippet head()}<h3>Delete {removing?.name}?</h3>{/snippet}
    Removes {removing.id}.md from the folder. If it is in your dotfiles, git still has it.
  </Confirm>
{/if}

<style>
  .where { display: flex; gap: var(--sp-5); align-items: center; flex-wrap: wrap; }
  ul { list-style: none; padding: 0; display: flex; flex-direction: column; gap: var(--sp-5); }
  li { border: 1px solid var(--border-soft); border-radius: var(--r-md); padding: var(--sp-6); }
  .meta, .text { color: var(--text-faint); font-size: var(--fs-xs); }
  .text { margin-top: var(--sp-2); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .fav { all: unset; cursor: pointer; color: var(--accent); }
  .fav:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .acts { display: flex; gap: var(--sp-3); margin-top: var(--sp-4); }
</style>

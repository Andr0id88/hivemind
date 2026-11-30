<script lang="ts">
  import { onMount, tick } from "svelte";
  import { development, type DevelopmentSource } from "./api/development";
  import { errText } from "./api/rpc";
  import BranchBuild from "./BranchBuild.svelte";
  import { sourceToolsVisible } from "./build-source";
  import Button from "./ui/Button.svelte";
  import Notice from "./ui/Notice.svelte";

  let source = $state<DevelopmentSource | null>(null);
  let path = $state(""), error = $state(""), note = $state("");
  let busy = $state(false);
  async function load() {
    busy = true; error = "";
    try { source = await development.source(); path = source.saved; }
    catch (e) { error = errText(e); }
    finally { busy = false; }
  }
  async function change(action: "validate" | "save" | "reset") {
    if (busy) return;
    const focused = document.activeElement as HTMLElement | null;
    busy = true; error = ""; note = "";
    try {
      if (action === "validate") {
        const clean = await development.validate(path);
        note = `Valid Hivemind source checkout: ${clean}. This folder has not been saved or built.`;
      } else {
        source = action === "save" ? await development.save(path) : await development.reset();
        source = await development.source();
        path = source.saved;
        note = action === "save" ? "Source saved. No build was started." : "Automatic source selected. No build was started.";
      }
    } catch (e) { error = errText(e); }
    finally {
      busy = false;
      await tick();
      if (document.activeElement === document.body && focused?.isConnected) {
        if (!focused.matches(":disabled")) focused.focus();
        else document.getElementById("development-source")?.focus();
      }
    }
  }
  onMount(() => { void load(); });
</script>

<!-- Contributor tools: shown only once a checkout is detected or a source
     is saved; a release install sees nothing here. -->
{#if sourceToolsVisible(source, error)}
<div class="development" aria-busy={busy}>
  <div><h4>Where your changes are built</h4><p>Use the detected Hivemind checkout, or save a different source folder. Source code is built here; the running executable is the installed app.</p></div>
  {#if !source && busy}<p role="status">Reading source settings…</p>{/if}
  {#if error}<Notice>{error}</Notice>{/if}
  {#if !source && !busy}<Button onclick={load}>Retry source settings</Button>{/if}
  {#if source}
    <dl class="details">
      <div><dt>{source.saved ? "Selected source" : "Automatic source"}</dt><dd><code>{source.resolved || "Unavailable"}</code></dd></div>
      {#if source.saved}<div><dt>Detected automatic source</dt><dd><code>{source.detected || "No checkout found"}</code></dd></div>{/if}
    </dl>
    {#if source.head}<dl class="details"><div><dt>Source branch and revision</dt><dd><code>{source.branch} · {source.head}</code></dd></div><div><dt>Current checkout build</dt><dd>{source.revisionProblem ? 'Working-file changes could not be verified.' : source.dirty ? 'Includes uncommitted working files.' : 'No uncommitted changes detected.'}</dd></div></dl>{/if}
    {#if source.revisionProblem}<Notice kind="warn">{source.revisionProblem} Current-checkout builds remain available; revision selection needs readable Git history.</Notice>{/if}
    {#if source.problem}<Notice kind="warn">{source.problem}</Notice>{/if}
    <div class="field">
      <label for="development-source">Source-folder override</label>
      <input id="development-source" bind:value={path} disabled={busy} spellcheck="false" placeholder="/absolute/path/to/hivemind" aria-describedby="development-source-help" oninput={() => { note = ""; error = ""; }} />
      <p id="development-source-help">Choose a Hivemind checkout containing go.mod, Makefile and frontend/package.json. Leave automatic discovery in use with “Use automatic source”.</p>
    </div>
    <div class="actions">
      <Button disabled={busy || !path.trim()} onclick={() => change("validate")}>Validate folder</Button>
      <Button variant="primary" disabled={busy || !path.trim()} onclick={() => change("save")}>Save source</Button>
      <Button disabled={busy || !source.saved} onclick={() => change("reset")}>Use automatic source</Button>
    </div>
    {#if note}<Notice kind="ok">{note}</Notice>{/if}
    <p>Validating or saving does not start a build. Use Rebuild &amp; reload when ready.</p>
    <BranchBuild source={source.resolved} />
    <dl class="details"><div><dt>Running executable</dt><dd><code>{source.executable || "Unavailable"}</code></dd></div></dl>
    <p>Rebuilding Hivemind does not restart your tmux agents or reload their startup instructions.</p>
  {/if}
</div>
{/if}

<style>
  .development { display: grid; gap: var(--sp-6); padding-block: var(--sp-8); min-width: 0; overflow-wrap: anywhere; }
  h4 { margin: 0 0 var(--sp-3); font-size: var(--fs-md); }
  p { margin: 0; font-size: var(--fs-sm); color: var(--text-dim); line-height: 1.6; }
  .details { margin: 0; display: grid; gap: var(--sp-5); padding: var(--sp-6); border: 1px solid var(--border-soft); border-radius: var(--r-md); background: var(--bg-raised); }
  dt { font-size: var(--fs-xs); color: var(--text-faint); margin-bottom: var(--sp-2); }
  dd { margin: 0; }
  code { white-space: normal; font-size: var(--fs-sm); }
  .field { display: grid; gap: var(--sp-3); min-width: 0; }
  label { font-size: var(--fs-sm); font-weight: 500; }
  input { width: 100%; min-width: 0; }
  .field p { font-size: var(--fs-xs); }
  .actions { display: flex; flex-wrap: wrap; gap: var(--sp-4); }
  .actions :global(button) { max-width: 100%; white-space: normal; overflow-wrap: anywhere; }
</style>

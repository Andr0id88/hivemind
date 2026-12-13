<script lang="ts">
  import { onMount, tick } from "svelte";
  import { bugHuntModels, startBugHunt } from "./api/hive";
  import { recentDirs } from "./api/overview";
  import { errText } from "./api/rpc";
  import { go } from "./keys/global";
  import { nav } from "./nav.svelte";
  import { settings } from "./settings.svelte";
  import { project } from "./project.svelte";
  import DirectoryPicker from "./DirectoryPicker.svelte";
  import GoophyStatus from "./GoophyStatus.svelte";
  import Button from "./ui/Button.svelte";
  import Dialog from "./ui/Dialog.svelte";
  import Notice from "./ui/Notice.svelte";
  import Select from "./ui/Select.svelte";

  let { opencodeMissing }: { opencodeMissing: boolean } = $props();
  let dir = $state(project.dir);
  let dirs = $state<string[]>([]);
  let repository = $state<HTMLInputElement>();
  let picking = $state(false);
  let models = $state<string[]>([]);
  let model = $state("");
  let missing = $state("");
  let focus = $state("");
  let loading = $state(true);
  let busy = $state(false);
  let error = $state("");
  const ready = $derived(!busy && !loading && !opencodeMissing && !!model && !!dir.trim());

  onMount(() => {
    // Suggestions are optional. Never change the selected repository after opening.
    recentDirs().then(d => { dirs = d; }, () => {});
    void loadModels();
  });

  async function loadModels() {
    if (busy) return;
    loading = true;
    error = "";
    models = []; model = ""; missing = "";
    try {
      const preferred = await settings.bugHuntModel().catch(e => {
        throw new Error("Could not read the saved Bug hunt model. " + errText(e));
      });
      models = await bugHuntModels() ?? [];
      missing = preferred && !models.includes(preferred) ? preferred : "";
      model = missing ? "" : preferred || models[0] || "";
      if (!models.length) error = "Add an enabled model with a localhost or loopback baseURL in opencode.json.";
    } catch (e) { error = errText(e); }
    finally { loading = false; }
  }

  async function back(path?: string) {
    if (path) dir = path;
    picking = false;
    await tick();
    repository?.focus();
  }

  function close() {
    if (picking) void back();
    else nav.bugHunt = false;
  }

  async function start() {
    if (!ready) return;
    busy = true;
    error = "";
    try {
      const run = await startBugHunt(dir.trim(), model, focus.trim());
      nav.pendingRun = run;
      nav.hiveMode = "run";
      nav.workTab = "tools";
      go("hive");
    } catch (e) { error = errText(e); busy = false; }
  }

  function shortcut(e: KeyboardEvent) {
    if (picking || e.key !== "Enter" || !(e.ctrlKey || e.metaKey) || e.isComposing) return false;
    e.preventDefault();
    if (!e.repeat) void start();
    return true;
  }
</script>

<Dialog centered width="min(calc(640px * var(--ui-scale)), 100%)" title={picking ? "Find project folder" : "Bug hunt"}
  {busy} onclose={close} onkey={shortcut} restoreFocus={!busy}>
  {#if picking}
    <DirectoryPicker onchoose={back} onclose={close} />
  {:else}
    <div class="hunt">
      <p>OpenCode will read the code and report up to five likely bugs with file locations and steps to verify them. No edits or shell commands.</p>
      <div class="field">
        <label for="hunt-dir">Repository</label>
        <div class="row">
          <input id="hunt-dir" list="hunt-dirs" data-autofocus bind:this={repository} bind:value={dir} disabled={busy} placeholder="~/repo/project" spellcheck="false" />
          <datalist id="hunt-dirs">{#each dirs as d}<option value={d}></option>{/each}</datalist>
          <Button disabled={busy} onclick={() => (picking = true)}>Browse</Button>
        </div>
      </div>
      <div>
        <div class="field">
          <label for="hunt-model">Model</label>
          <Select id="hunt-model" aria-label="Model" bind:value={model} options={models.map(value => ({ value, label: value }))}
            disabled={busy || !models.length} placeholder={loading ? "Reading models…" : models.length ? "Choose a local model" : "No local endpoint configured"} />
        </div>
        {#if missing && !model && models.length}<Notice>Saved model {missing} is unavailable. Choose another model for this hunt.</Notice>{/if}
        {#if model.startsWith("goophy/")}<GoophyStatus {model} />{/if}
      </div>
      <label class="field">Focus (optional)
        <textarea rows="2" maxlength="500" bind:value={focus} disabled={busy} placeholder="For example, look for lost updates in the cache"></textarea>
      </label>
      {#if opencodeMissing}
        <Notice>OpenCode is missing. Install it and make sure it is on your PATH.</Notice>
      {:else if error}
        <div class="row"><Notice>{error}</Notice>{#if !model}<Button size="sm" disabled={loading} onclick={loadModels}>Retry</Button>{/if}</div>
      {/if}
      <footer>
        <p>{model.startsWith("goophy/") ? "Goophy forwards your prompt and any code OpenCode reads to its upstream provider." : "A local endpoint can forward prompts and code to a remote provider."} Runs may use quota.</p>
        <div class="row actions">
          <Button variant="ghost" disabled={busy} onclick={close}>Cancel</Button>
          <Button variant="primary" disabled={!ready} onclick={start}>{busy ? "Starting…" : "Start bug hunt"} <kbd>Ctrl ↵</kbd></Button>
        </div>
      </footer>
    </div>
  {/if}
</Dialog>

<style>
  .hunt { display: grid; gap: var(--sp-8); grid-template-columns: minmax(0, 1fr); }
  p { margin: 0; font-size: var(--fs-sm); line-height: 1.55; color: var(--text-dim); }
  .field { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--sp-3); font-size: var(--fs-sm); color: var(--text); }
  .row { display: flex; gap: var(--sp-4); align-items: center; flex-wrap: wrap; }
  input { flex: 1 1 14em; min-width: 0; }
  textarea { width: 100%; resize: vertical; }
  footer { border-top: 1px solid var(--border-soft); padding-top: var(--sp-6); }
  footer p { font-size: var(--fs-xs); }
  .actions { margin-top: var(--sp-7); justify-content: flex-end; }
</style>

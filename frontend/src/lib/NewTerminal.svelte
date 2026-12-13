<script lang="ts">
  import RadioRow from "./ui/RadioRow.svelte";
  import AgentIcon from "./ui/AgentIcon.svelte";
  import CodexPermissions from "./CodexPermissions.svelte";
  import type { PermissionMode } from "./api/permissions";
  import { project } from "./project.svelte";
  import { tick, untrack } from "svelte";
  import { AGENTS, agentName } from "./agents";
  import { recentDirs } from "./api/overview";
  import { modelChoices } from "./api/models";
  import { errText, service } from "./api/rpc";
  import { agentChoices, initialPlacement, tildePath, fullPath } from "./new-terminal";
  import { nav } from "./nav.svelte";
  import { settings, defaultAgent } from "./settings.svelte";
  import { terminals, type Where } from "./terminals.svelte";
  import { go } from "./keys/global";
  import { fieldJump } from "./keys/menu";
  import Button from "./ui/Button.svelte";
  import Dialog from "./ui/Dialog.svelte";
  import Notice from "./ui/Notice.svelte";
  import DirectoryPicker from "./DirectoryPicker.svelte";
  import GoophyStatus from "./GoophyStatus.svelte";
  import ModelPicker from "./ModelPicker.svelte";
  import { favDigit, starKey, folderName } from "./projectfavs";
  import { projectFavs, loadProjectFavs, toggleProjectFav } from "./projectfavs.svelte";
  import type { ModelChoice } from "./models";
  import { windowName, validWindowName } from "./window-name";

  let { opencodeMissing = false }: { opencodeMissing?: boolean } = $props();
  // Mounted with the app: agent survives closing; placement starts with a new window.
  let kind = $state("");
  // Keep a missing default visible until the user chooses a replacement.
  // Enter must never silently start a different agent.
  const missingSelection = $derived(opencodeMissing && kind === "opencode");
  const availableChoices = $derived(opencodeMissing && !missingSelection
    ? agentChoices.filter((a) => a.value !== "opencode") : agentChoices);

  let where = $state<Where>("window");
  let name = $state("");
  let editedName = $state(false);
  let dir = $state("");
  // Empty is the agent's own choice, the one last picked inside it: current,
  // as its settings in source say.
  let model = $state("");
  let codexPermission = $state<PermissionMode>("");
  let permissionBlocked = $state(true);
  let permissionReading = $state(true);
  let choices = $state<ModelChoice[]>([]);
  let current = $state("");
  let source = $state("");
  let catalogError = $state("");
  let modelsLoading = $state(false);
  let modelField: HTMLButtonElement | undefined = $state();
  let dirs = $state<string[]>([]);
  let busy = $state(false);
  let error = $state("");
  let restoreFocus = $state(true);
  let picking = $state<"" | "folder" | "model">("");
  let repository: HTMLInputElement | undefined = $state();
  let windowNameField: HTMLInputElement | undefined = $state();

  const placements: { value: Where; label: string; name: string; key: string }[] = [
    { value: "window", label: "Window", name: "New window", key: "w" },
    { value: "right", label: "Right", name: "Split right", key: "r" },
    { value: "down", label: "Down", name: "Split down", key: "d" },
    { value: "tab", label: "Tab", name: "Separate tab", key: "t" },
  ];
  let editedDir = false;
  // Repository shows ~/…; requests and comparisons use the full path. A
  // failed read of the home folder leaves full paths, which still work.
  let home = $state("");
  const short = (path: string) => tildePath(path, home);
  const target = $derived(fullPath(dir.trim(), home));
  let directoryReady: Promise<void> = Promise.resolve();

  $effect(() => {
    if (!nav.newTerminal) return;
    let cancelled = false;
    untrack(() => {
      if (!kind) kind = defaultAgent();
      agentChanged();
      codexPermission = "";
      error = "";
      restoreFocus = true;
      picking = "";
      where = initialPlacement; editedName = false;
      editedDir = false;
      void loadProjectFavs().catch(() => {});
      const active = terminals.tabs.find((t) => t.id === terminals.active);
      if (active?.dir) dir = short(active.dir);
      directoryReady = Promise.all([recentDirs().catch(() => [] as string[]), terminals.context().catch(() => null), home ? home : service("DirectoryService")<string>("Home").catch(() => "")]).then(([recent, context, h]) => {
        if (cancelled) return;
        home = h ?? "";
        dirs = recent;
        if (!editedDir) dir = short(dir || project.dir || context?.dir || recent[0] || "");
      });
    });
    return () => { cancelled = true; };
  });

  $effect(() => { if (nav.newTerminal && !editedName) name = windowName(target, kind); });

  async function open() {
    if (busy || missingSelection || kind === "codex" && permissionBlocked && !permissionReading) return;
    busy = true;
    error = "";
    try {
      // Enter may arrive while Codex permissions are still being read: wait
      // for the reading instead of dropping the key. A refusal stays shown.
      if (kind === "codex") {
        for (let i = 0; permissionReading && i < 200; i++) await new Promise((r) => setTimeout(r, 50));
        if (permissionBlocked) return;
      }
      // Enter may be pressed before the active pane's directory is known.
      // An explicitly edited repository can be used immediately.
      if (!editedDir) await directoryReady;
      const chosenName = editedName ? name : windowName(target, kind);
      if (where === "window" && !validWindowName(chosenName)) throw new Error("Use a window name between 1 and 80 characters, without control characters.");
      await terminals.place({ kind, dir: target, name: where === "window" ? chosenName.trim() : "", model: kind === "shell" ? "" : model.trim(), codexPermission: kind === "codex" ? codexPermission : undefined }, where);
      restoreFocus = false;
      nav.newTerminal = false;
      go("terminals");
    } catch (e) { error = errText(e); }
    finally { busy = false; }
  }

  // Enter launches from the choices and the text fields, which is where the
  // dialog opens. A button with its own job (Find, Model, Cancel) keeps
  // Enter; Ctrl Enter launches from there too.
  function key(e: KeyboardEvent) {
    if (e.key !== "Enter" || e.isComposing || e.repeat || e.altKey || e.shiftKey) return;
    const target = e.target as HTMLElement;
    const chord = e.ctrlKey || e.metaKey;
    if (!chord && !target.closest("[data-launch]") && target.closest("button, select, summary, a")) return;
    e.preventDefault();
    e.stopPropagation();
    (e.currentTarget as HTMLFormElement).requestSubmit();
  }

  // A model is for one agent: another agent starts from its own choice.
  function agentChanged() {
    model = "";
    choices = []; current = ""; source = ""; catalogError = "";
    loadModels();
  }

  let asked = 0;
  function loadModels() {
    const n = ++asked;
    if (kind === "shell" || missingSelection) { modelsLoading = false; return; }
    modelsLoading = true;
    modelChoices(kind, target).then((c) => {
      if (n !== asked) return;
      choices = c.models ?? []; current = c.current.model; source = c.current.source; catalogError = c.catalogError ?? "";
    }).catch((e) => {
      if (n === asked) { choices = []; current = ""; source = ""; catalogError = errText(e); }
    }).finally(() => { if (n === asked) modelsLoading = false; });
  }

  // Claude Code's project settings can set its model: the default follows
  // the repository.
  $effect(() => {
    void dir;
    if (!nav.newTerminal) return;
    const t = setTimeout(() => untrack(loadModels), 300);
    return () => clearTimeout(t);
  });

  async function chosen(m?: string) {
    if (m !== undefined) model = m;
    picking = "";
    await tick();
    modelField?.focus();
  }

  function shortcut(e: KeyboardEvent): boolean {
    const typing = (e.target as HTMLElement).matches("input, textarea, [contenteditable=true]");
    if (picking) return false;
    const plain = !typing && !e.ctrlKey && !e.altKey && !e.metaKey && !e.shiftKey && !e.isComposing;
    const fav = favDigit(e) ?? (plain && /^[1-9]$/.test(e.key) ? Number(e.key) - 1 : null);
    if (fav !== null) {
      e.preventDefault(); e.stopPropagation();
      if (!busy && quick[fav]) { dir = short(quick[fav].dir); editedDir = true; }
      return true;
    }
    if (starKey(e)) {
      e.preventDefault(); e.stopPropagation();
      if (!busy && !e.repeat) void star();
      return true;
    }
    const agent = availableChoices.find((a) => fieldJump(e, a.key, typing));
    const placement = placements.find((p) => fieldJump(e, p.key, typing));
    if (agent || placement) {
      e.preventDefault(); e.stopPropagation();
      if (busy || e.repeat) return true;
      if (agent && agent.value !== kind) { kind = agent.value; agentChanged(); }
      if (placement) where = placement.value;
      // A highlighted choice that is no longer the chosen one would mislead.
      const row = (e.target as HTMLElement).closest?.("[role=radiogroup]");
      if (row) void tick().then(() => row.querySelector<HTMLElement>("[aria-checked=true]")?.focus());
      return true;
    }
    if (fieldJump(e, "n", typing)) {
      e.preventDefault(); e.stopPropagation();
      if (where === "window" && !busy) { windowNameField?.focus(); windowNameField?.select(); }
      return true;
    }
    if (fieldJump(e, "m", typing)) {
      if (e.repeat || busy || kind === "shell") return false;
      e.preventDefault(); e.stopPropagation();
      picking = "model";
      return true;
    }
    if (plain && e.key.toLowerCase() === "f" || e.ctrlKey && !e.altKey && !e.metaKey && !e.shiftKey && e.key.toLowerCase() === "f" && !e.isComposing) {
      e.preventDefault(); e.stopPropagation();
      if (!busy && !e.repeat) picking = "folder";
      return true;
    }
    return false;
  }

  // Digits reach the favourites first, then recent folders, so the fields
  // need no browser suggestion list.
  const quick = $derived.by(() => {
    const favs = projectFavs.dirs.slice(0, 9);
    const recent = dirs.filter((d) => !favs.includes(d)).slice(0, Math.max(0, 6 - favs.length));
    return [...favs.map((dir) => ({ dir, fav: true })), ...recent.map((dir) => ({ dir, fav: false }))];
  });
  const summary = $derived([
    agentChoices.find((a) => a.value === kind)?.label ?? kind,
    ...(kind === "shell" ? [] : [model || current || "default model"]),
    placements.find((p) => p.value === where)?.name.toLowerCase() ?? where,
    target && target !== home && target !== "~" ? folderName(target) : "home",
  ].join(" · "));
  const starred = $derived(projectFavs.dirs.includes(target.replace(/(.)\/+$/, "$1")));
  async function star() {
    error = "";
    try {
      const d = await toggleProjectFav(target || "~");
      dir = short(d); editedDir = true;
    } catch (e) { error = errText(e); }
  }

  async function back(path?: string) {
    if (path !== undefined) {
      editedDir = true;
      dir = short(path);
      dirs = [...new Set([path, ...dirs])];
    }
    picking = "";
    await tick();
    repository?.focus();
  }

</script>

{#if nav.newTerminal}
  <Dialog width="min(calc(800px * var(--ui-scale)), 100%)" title={picking === "folder" ? "Find project folder" : picking === "model" ? `Choose ${agentName(kind)} model` : "New terminal"} onclose={() => (nav.newTerminal = false)} {busy} {restoreFocus} onkey={shortcut}>
    {#if picking === "folder"}
      <DirectoryPicker onchoose={(path) => { void back(path); }} onclose={() => { void back(); }} />
    {:else if picking === "model"}
      <ModelPicker agent={agentName(kind)} {current} {source} {choices} {catalogError} loading={modelsLoading} onchoose={(m) => { void chosen(m); }} onclose={() => { void chosen(); }} />
    {:else}
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <form onsubmit={(e) => { e.preventDefault(); void open(); }} onkeydown={key}>
      <fieldset disabled={busy}>
        <div class="field agents">
          <span>Agent</span>
          <RadioRow label="Agent" options={availableChoices} bind:value={kind} onchange={agentChanged} autofocus launch>
            {#snippet lead(o)}{#if o.value === "shell"}<span class="prompt" aria-hidden="true">$</span>{:else}<AgentIcon agent={o.value} />{/if}{/snippet}
          </RadioRow>
        </div>
        <div class="field">
          <span>Placement</span>
          <RadioRow label="Placement" options={placements} bind:value={where} launch>
            {#snippet lead(o)}
              <svg class="lead pane" viewBox="0 0 16 12" aria-hidden="true">
                {#if o.value === "window"}<rect x="1.5" y="1.5" width="13" height="9" rx="1.5" class="fill" />
                {:else if o.value === "right"}<rect x="8" y="1.5" width="6.5" height="9" class="fill" />
                {:else if o.value === "down"}<rect x="1.5" y="6" width="13" height="4.5" class="fill" />
                {:else}<path d="M1.5 4.5h13" /><rect x="1.5" y="1.5" width="5" height="3" class="fill" />{/if}
                <rect x="1.5" y="1.5" width="13" height="9" rx="1.5" />
              </svg>
            {/snippet}
          </RadioRow>
        </div>
        <div class="field">
          <div class="label-row"><label for="new-terminal-repository">Repository</label><span class="star-hint"><kbd>Ctrl S</kbd> {starred ? "unstar" : "star"} this folder</span></div>
          <div class="repository-input"><input id="new-terminal-repository" bind:this={repository} bind:value={dir} oninput={() => (editedDir = true)} placeholder="~ (home)" autocomplete="off" aria-label="Repository" spellcheck="false" /><Button onclick={() => (picking = "folder")} disabled={busy} aria-keyshortcuts="F Control+F">Find… <kbd>F</kbd></Button></div>
          <div class="favs" role="group" aria-label="Favourite and recent projects">
            {#each quick as q, i (q.dir)}<button type="button" class="fav" class:on={q.dir === target} class:recent={!q.fav} title={q.fav ? `Favourite: ${short(q.dir)}` : `Recent: ${short(q.dir)}`} tabindex="-1" aria-keyshortcuts={`${i + 1} Alt+${i + 1}`} onclick={() => { dir = short(q.dir); editedDir = true; repository?.focus(); }}><kbd>{i + 1}</kbd> {#if q.fav}<span class="star" aria-hidden="true">★</span>{/if}{folderName(q.dir)}</button>{/each}
          </div>
        </div>
        <div class="pair secondary">
          <div class="field">
            <span>Model</span>
            <div class="model-input">
              <button type="button" class="model-field" bind:this={modelField} onclick={() => (picking = "model")} disabled={kind === "shell"} aria-label="Model" aria-keyshortcuts="M Alt+M" title={model ? "" : source}>
                {#if kind === "shell"}<span class="dim">No model for a shell</span>
                {:else if model}<span class="value">{model}</span>
                {:else}<span class="value">{current || `${agentName(kind)}'s own`} <span class="dim">· default</span></span>{/if}
                <kbd>M</kbd>
              </button>
              {#if model && kind !== "shell"}<Button onclick={() => { model = ""; modelField?.focus(); }} aria-label="Back to the default model">✕</Button>{/if}
            </div>
          </div>
          <div class="field">
            <label for="new-terminal-window-name">Window name</label>
            <div class="name-input">
              <input id="new-terminal-window-name" bind:this={windowNameField} value={where === "window" ? name : ""} oninput={(e) => { name = e.currentTarget.value; editedName = true; }} disabled={where !== "window"} placeholder={where === "window" ? "" : "Only for a new window"} aria-label="Window name" aria-keyshortcuts="N Alt+N" title="Names may repeat. Each new window is separate; existing windows are left untouched." maxlength="80" spellcheck="false" />
              {#if where === "window"}<kbd>N</kbd>{/if}
            </div>
          </div>
        </div>
        {#if kind === "opencode" && !missingSelection}<GoophyStatus {model} />{/if}
        {#if kind === "codex"}
          <CodexPermissions dir={target} bind:value={codexPermission} bind:blocked={permissionBlocked} bind:reading={permissionReading} compact />
        {/if}
      </fieldset>
      {#if missingSelection}<Notice>Could not find opencode. Install it or select another agent.</Notice>{/if}
      {#if error}<Notice>{error}</Notice>{/if}
      <footer>
        <div class="summary" aria-label="What opens" title="Enter opens this. Ctrl Enter opens from any button; Alt and a letter choose while typing.">{summary}</div>
        <div class="actions">
          <Button disabled={busy} onclick={() => (nav.newTerminal = false)}>Cancel</Button>
          <Button variant="primary" type="submit" disabled={busy || missingSelection || kind === "codex" && permissionBlocked && !permissionReading}>{busy ? "Opening…" : "Open"} <kbd aria-hidden="true">↵</kbd></Button>
        </div>
      </footer>
    </form>
    {/if}
  </Dialog>
{/if}

<style>
  fieldset { border: 0; padding: 0; margin: 0; min-width: 0; display: grid; gap: var(--sp-8); }
  .field { min-width: 0; display: grid; gap: var(--sp-3); color: var(--text-dim); font-size: var(--fs-sm); }
  /* Six choices on one line at the dialog's full width; a narrower
     dialog still wraps them into the shared grid's 2 x 3. Only this row. */
  .agents :global([role="radiogroup"].row) { grid-template-columns: repeat(auto-fit, minmax(min(100%, calc(118px * var(--ui-scale))), 1fr)); gap: var(--sp-1); }
  .agents :global([role="radiogroup"].row > button) { gap: var(--sp-2); padding-inline: var(--sp-2); }
  .pair { min-width: 0; display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--sp-8); }
  .prompt { width: calc(20px * var(--ui-scale)); flex: none; text-align: center; font-family: var(--mono); color: var(--text-dim); }
  .favs { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-3); }
  .fav { font: inherit; font-size: var(--fs-sm); color: var(--text-dim); background: none; border: 1px solid var(--border-soft); border-radius: var(--r-md); padding: var(--sp-2) var(--sp-4); cursor: pointer; }
  .fav .star { color: var(--accent); margin-right: var(--sp-1); }
  .fav.recent { border-style: dashed; }
  .fav.on { border-style: solid; color: var(--text); background: var(--surface-menu-selected); border-color: var(--border); }
  .fav:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .label-row { display: flex; align-items: baseline; justify-content: space-between; gap: var(--sp-4); }
  .star-hint { color: var(--text-faint); font-size: var(--fs-xs); white-space: nowrap; }
  .repository-input, .model-input { min-width: 0; display: flex; align-items: center; gap: var(--sp-4); }
  .repository-input input { min-width: 0; flex: 1; }
  .name-input { position: relative; min-width: 0; display: flex; align-items: center; }
  .name-input input { width: 100%; min-width: 0; padding-right: calc(var(--sp-5) + 2em); }
  .name-input input:disabled { opacity: 0.55; }
  .name-input kbd { position: absolute; right: var(--sp-5); pointer-events: none; }
  .model-field { flex: 1; min-width: 0; min-height: var(--control-h); display: flex; align-items: center; gap: var(--sp-3); font: inherit; font-size: var(--fs-sm); text-align: left; color: var(--text); background: var(--bg-raised); border: 1px solid var(--border); border-radius: var(--r-md); padding: var(--sp-3) var(--sp-5); cursor: pointer; }
  .model-field .value, .model-field > .dim { min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .model-field:focus-visible { outline: none; border-color: var(--accent); }
  .model-field:disabled { cursor: default; opacity: 0.55; }
  .model-field kbd { margin-left: auto; flex: none; }
  .dim { color: var(--text-faint); }
  .pane { width: calc(16px * var(--ui-scale)); height: calc(12px * var(--ui-scale)); fill: none; stroke: currentColor; stroke-width: 1; opacity: .85; }
  .pane .fill { fill: currentColor; stroke: none; opacity: .55; }
  .secondary { color: var(--text-faint); }
  .secondary .field { color: var(--text-faint); }
  .secondary .model-field, .secondary input { border-color: var(--border-soft); background: var(--bg-input); }
  footer { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--sp-5); margin-top: var(--sp-10); padding-top: var(--sp-6); border-top: 1px solid var(--border-soft); }
  .actions { display: flex; gap: var(--sp-4); margin-left: auto; }
  .summary { min-width: 0; flex: 1 1 12em; color: var(--text-dim); font-size: var(--fs-sm); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  @media (max-width: 600px) { .pair { grid-template-columns: minmax(0, 1fr); } }
</style>

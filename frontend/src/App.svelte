<script lang="ts">
  import ReadFailure from "./lib/ui/ReadFailure.svelte";
  import { fresh } from "./lib/fresh.svelte";
  import { onMount, untrack } from "svelte";
  import KeyHints from "./lib/KeyHints.svelte";
  import { Events } from "@wailsio/runtime";
  import { getStatus, type Status } from "./lib/api/overview";
  import { errText } from "./lib/api/rpc";
  import { clock } from "./lib/format";
  import { nav } from "./lib/nav.svelte";
  import URLPicker from "./lib/URLPicker.svelte";
  import Help from "./lib/Help.svelte";
  import { commands } from "./lib/keys/commands.svelte";
  import { settingCommands } from "./lib/settings-navigation";
  import { go, registerGlobal } from "./lib/keys/global";
  import { keys } from "./lib/keys/keys.svelte";
  import Sidebar from "./lib/Sidebar.svelte";
  import { startView } from "./lib/viewlist";
  import Palette from "./lib/Palette.svelte";
  import BugHunt from "./lib/BugHunt.svelte";
  import NewTerminal from "./lib/NewTerminal.svelte";
  import WorkspaceRecovery from "./lib/WorkspaceRecovery.svelte";
  import { recovery } from "./lib/recovery.svelte";
  import Rebuild from "./lib/Rebuild.svelte";
  import Dictation from "./lib/Dictation.svelte";
  import { dictation } from "./lib/dictation.svelte";
  import IssuesMenu from "./lib/IssuesMenu.svelte";
  import NavigationMenu from "./lib/NavigationMenu.svelte";
  import ProjectPicker from "./lib/ProjectPicker.svelte";
  import StartTeam from "./lib/StartTeam.svelte";
  import TerminalContinue from "./lib/TerminalContinue.svelte";
  import AgentMenu from "./lib/AgentMenu.svelte";
  import SavedPrompts from "./lib/SavedPrompts.svelte";
  import PromptEditor from "./lib/PromptEditor.svelte";
  import ImagePreview from "./lib/ImagePreview.svelte";
  import WorkspacePicker from "./lib/WorkspacePicker.svelte";
  import WorkingAgents from "./lib/WorkingAgents.svelte";
  import { settings, setInstalledAgents } from "./lib/settings.svelte";
  import DeferredView from "./lib/DeferredView.svelte";
  import { terminals } from "./lib/terminals.svelte";
  import Terminals from "./views/Terminals.svelte";
  import { observeStatus } from "./lib/pulses";

  import { viewLoader } from "./lib/view-loader";

  const loadSessions = viewLoader("Sessions", () => import("./views/Sessions.svelte"));
  const loadWorkspace = viewLoader("Workspace", () => import("./views/Workspace.svelte"));
  const loadKnowledge = viewLoader("Knowledge", () => import("./views/Knowledge.svelte"));
  const loadSettings = viewLoader("Settings", () => import("./views/Settings.svelte"));
  const loadOverview = viewLoader("Overview", () => import("./views/Overview.svelte"));

  let status = $state<Status | null>(null);
  let error = $state("");
  let now = $state(Date.now());

  // One status read at a time: during a long scan the backend asks for a
  // refresh every half second, and each read waits behind the scan's writes.
  // Asks that come while one is out are folded into one more read after it.
  let reading = false;
  let again = false;
  async function refresh() {
    if (reading) { again = true; return; }
    reading = true;
    try {
      do {
        again = false;
        try {
          status = await getStatus();
          // A scan reading history raises today's counts too: not activity.
          if (!status.scanning?.running) observeStatus(status.agents);
          setInstalledAgents(status.agents);
          error = "";
        } catch (e) {
          error = errText(e);
        }
        now = Date.now();
      } while (again);
    } finally {
      reading = false;
    }
  }

  $effect(() => {
    const defs = settings.defs;
    return untrack(() => commands.add(...settingCommands(defs, (group, key) => {
      nav.settingsGroup = group;
      nav.settingsKey = key ?? "";
      go("settings");
    })));
  });

  onMount(() => {
    const unregister = registerGlobal();
    // The view to start in, once the settings have answered; not if the
    // user already went somewhere in the meantime.
    settings.ready.then(() => {
      const v = startView(settings.get<string>("startup.view", "overview"), settings.get<string>("startup.last", ""));
      if (v !== "overview" && nav.view === "overview") go(v);
      written = settings.get<string>("startup.last", "");
      started = true;
    });
    keys.load();
    // A leader key picked in Settings applies at once.
    let leader = settings.get("keyboard.leader", "ctrl+space");
    settings.onChange(() => {
      const l = settings.get("keyboard.leader", "ctrl+space");
      if (l !== leader) { leader = l; void keys.load(); }
    });
    refresh();
    // The backend says when a scan found something new; a slow poll stays
    // as a safety net for a missed event, and "min ago" labels tick locally.
    const news = () => { fresh.rev++; refresh(); };
    const off = Events.On("overview:changed", news);
    const poll = setInterval(news, 30000);
    const tick = setInterval(() => (now = Date.now()), 15000);
    return () => { unregister(); off?.(); clearInterval(poll); clearInterval(tick); };
  });

  // The last view used, for startup.view = "last": written when the view
  // changes, and only then -- not again when a failed write is rolled back.
  let started = $state(false);
  let written = "";
  $effect(() => {
    const v = nav.view;
    untrack(() => {
      if (!started || v === written) return;
      written = v;
      if (v !== settings.get<string>("startup.last", "")) void settings.set("startup.last", v);
    });
  });

  // Overlays own keyboard input while they are open.
  // Older workflow links assign a destination directly. Keep those links on
  // their original section even when its surrounding hub is already mounted.
  $effect(() => {
    const view = nav.view;
    untrack(() => {
      if (view === "overview" || view === "analytics") nav.overviewTab = view === "analytics" ? "usage" : "live";
      if (view === "sessions" || view === "commands") nav.sessionsTab = view === "commands" ? "activity" : "conversations";
      if (view === "brain") nav.knowledgeTab = "memories";
      if (view === "config" && nav.knowledgeTab === "memories") nav.knowledgeTab = nav.configTab === "skills" ? "skills" : nav.configTab === "prompts" ? "prompts" : "instructions";
    });
  });

  $effect(() => {
    keys.modal = !!terminals.paste?.inspecting || recovery.open || (dictation.open && !dictation.minimized) || nav.terminalContext || nav.rebuild || nav.palette || nav.help || nav.urls || nav.newTerminal || nav.bugHunt || nav.startTeam || nav.projectPicker || nav.issueDialog || nav.issuesMenu || nav.navigationMenu || nav.continueTerminal || !!nav.agentMenu || nav.savedPrompts || !!nav.promptEditor || nav.preview || !!nav.picker;
    if (nav.preview) keys.reset();
  });

  // Some changes are made by the clock, not by a file: a quota window
  // resetting, the day's totals rolling over at midnight. Fetch again at the
  // next such moment.
  $effect(() => {
    const t = Date.now();
    const midnight = new Date(); midnight.setHours(24, 0, 1, 0);
    let next = midnight.getTime();
    for (const a of status?.agents ?? []) for (const w of a.windows ?? []) {
      const r = w.resetsAt ? Date.parse(w.resetsAt) : 0;
      if (r > t && r < next) next = r + 1000;
    }
    const timer = setTimeout(refresh, Math.min(next - t, 2 ** 31 - 1));
    return () => clearTimeout(timer);
  });

  // A config.toml that does not parse is reported by the keys and by the
  // settings alike: counted once.
  const problems = $derived(keys.problems.length + settings.problems.filter((p) => !keys.problems.some((k) => k.endsWith(p))).length);
  const agents = $derived(status?.agents ?? []);
  const opencodeMissing = $derived(agents.some((a) => a.id === "opencode" && a.probed && !a.binary));
  const found = $derived(agents.filter((a) => a.found));
  const probing = $derived(agents.some((a) => !a.probed));
  const terminalFullscreen = $derived(nav.view === "terminals" && nav.terminalFullscreen);
</script>

<svelte:window onkeydown={keys.handle} />
<KeyHints />
<WorkspaceRecovery />

<div class="shell">
  <div class="body">
    {#if !terminalFullscreen}<Sidebar {status} {now} />{/if}

    <main class="main" tabindex="-1">
      {#if keys.loadError}<div class="banner"><ReadFailure what="keyboard configuration" error={keys.loadError} retry={()=>keys.load()} /></div>{/if}
      {#if error && nav.view !== "overview" && nav.view !== "analytics"}
        <div class="banner"><ReadFailure what="agent overview" {error} retry={refresh} retained={!!status} /></div>
      {/if}
      <div class="view-stage">
        <div class="view-content">
      {#if nav.view === "sessions" || nav.view === "commands"}
        <DeferredView name="Sessions" load={loadSessions}>
          {#snippet children(Sessions)}<Sessions {now} />{/snippet}
        </DeferredView>
      {:else if nav.view === "terminals"}
        <Terminals />
      {:else if nav.view === "hive" || nav.view === "tasks"}
        <DeferredView name="Work" load={loadWorkspace}>
          {#snippet children(Workspace)}<Workspace {now} />{/snippet}
        </DeferredView>
      {:else if nav.view === "brain" || nav.view === "config"}
        <DeferredView name="Knowledge" load={loadKnowledge}>
          {#snippet children(Knowledge)}<Knowledge {now} />{/snippet}
        </DeferredView>
      {:else if nav.view === "settings"}
        <DeferredView name="Settings" load={loadSettings}>
          {#snippet children(SettingsView)}<SettingsView />{/snippet}
        </DeferredView>
      {:else if nav.view === "overview" && !started}
        <p role="status">Opening workspace…</p>
      {:else}
        <DeferredView name="Overview" load={loadOverview}>
          {#snippet children(Overview)}<Overview {status} {now} statusError={error} retryStatus={refresh} />{/snippet}
        </DeferredView>
      {/if}

        </div>
      </div>
      {#if nav.view === "terminals"}
        <!-- The terminal takes the window's full height (tmux has its own
             status line); what the status bar would say for a moment shows
             over the terminal's corner instead. -->
        {#if (keys.pending && !keys.hints) || nav.note || status?.notice}
          <div class="termnote" role="status" aria-live="polite">
            {#if keys.pending && !keys.hints}<kbd>{keys.pending}</kbd> …{:else if nav.note}{nav.note}{:else}⚠ {status?.notice}{/if}
          </div>
        {/if}
      {:else}
      <footer class="status">
        <span class="okc" title={found.filter((a) => a.version).map((a) => `${a.name} ${a.version}`).join(" · ")}><span class="live-dot" aria-hidden="true">●</span>{probing ? "looking for agents…" : `watching ${found.length} ${found.length === 1 ? "agent" : "agents"}`}</span>
        {#if status?.scanning}
          {@const sc = status.scanning}
          <span class="scan" role="progressbar" aria-label="Reading the agents' files" aria-valuemin="0" aria-valuemax={sc.total} aria-valuenow={sc.done}>
            reading files {sc.done.toLocaleString()}/{sc.total.toLocaleString()}
            <span class="bar"><i style:width="{sc.total ? (100 * sc.done) / sc.total : 0}%"></i></span>
          </span>
        {:else if status?.lastScan}<span class="last-scan">last scan {clock(status.lastScan)}</span>{/if}
        {#if keys.pending}<span class="seq" aria-live="polite"><kbd>{keys.pending}</kbd> …</span>{/if}
        {#if nav.note}<span role="status">{nav.note}</span>{/if}
        {#if status?.notice}<span class="warn" role="status">⚠ {status.notice}</span>{/if}
        {#if problems}<button class="warnlink" onclick={() => (keys.problems.length ? (nav.help = true) : go("settings"))}>⚠ config.toml: {problems} problem{problems === 1 ? "" : "s"}</button>{/if}
        <span class="end">
          <button class="keyhint" onclick={() => (nav.help = true)} title="Keyboard shortcuts"><kbd>?</kbd> keys</button>
        </span>
      </footer>
      {/if}
    </main>
  </div>
</div>

<Palette {now} />
<Help />
<URLPicker />
<NewTerminal {opencodeMissing} />
{#if nav.bugHunt}<BugHunt {opencodeMissing} />{/if}
<Rebuild />
<Dictation />
<StartTeam />
<ProjectPicker />
<IssuesMenu />
<NavigationMenu />
<TerminalContinue />
<AgentMenu {opencodeMissing} />
<SavedPrompts />
<PromptEditor />
<ImagePreview />
<WorkspacePicker {now} />
<WorkingAgents {now} />

<style>
  .shell { height: 100%; display: flex; flex-direction: column; }
  .body { flex: 1; display: flex; min-height: 0; position: relative; }
  .main { flex: 1; display: flex; flex-direction: column; min-width: 0; min-height: 0; }
  .view-stage { container: workspace / inline-size; position: relative; isolation: isolate; flex: 1; min-height: 0; min-width: 0; display: flex; overflow: hidden; }
  /* A view's fixed dialogs share this stacking context. Keep their scrim
     above pinned navigation and overlays, below the global palette. */
  .view-stage:has(:global([role="dialog"][aria-modal="true"])) { z-index: 40; }
  .view-content { position: relative; z-index: 1; flex: 1; min-width: 0; min-height: 0; display: flex; flex-direction: column; }
  .status { min-height: calc(26px * var(--ui-scale)); flex: none; display: flex; flex-wrap: wrap; align-items: center; column-gap: var(--sp-9); padding: 0 var(--sp-6); background: var(--bg-sidebar);
    border-top: 1px solid var(--border-soft); color: var(--text-faint); font-size: var(--fs-xs); container-type: inline-size; }
  .status [role="status"] { overflow-wrap: anywhere; }
  .termnote { position: absolute; right: var(--sp-8); bottom: var(--sp-6); z-index: 5; padding: var(--sp-2) var(--sp-5); border-radius: var(--r-md);
    background: var(--bg-raised); color: var(--text-dim); border: 1px solid var(--border); font-size: var(--fs-xs); pointer-events: none; }
  .okc { color: var(--text-dim); display: inline-flex; align-items: center; gap: var(--sp-3); }
  .live-dot { color: var(--ok); font-size: var(--fs-2xs); }
  .scan { display: inline-flex; align-items: center; gap: var(--sp-3); color: var(--text-dim); font-variant-numeric: tabular-nums; }
  .scan .bar { width: var(--sp-20); height: var(--sp-2); border-radius: var(--r-sm); background: var(--bg-raised); overflow: hidden; }
  .scan .bar i { display: block; height: 100%; background: var(--accent); }
  @container (max-width: 620px) {
    .last-scan, .okc:has(~ [role="status"], ~ .warnlink) { display: none; }
  }
  .end { margin-left: auto; display: flex; gap: var(--sp-9); align-items: center; }
  .seq { color: var(--text-dim); }
  .warnlink, .keyhint { all: unset; cursor: pointer; color: var(--text-faint); }
  .warnlink, .warn { color: var(--warn); }
  .keyhint:hover { color: var(--text); }
  .warnlink:focus-visible, .keyhint:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; border-radius: var(--r-sm); }
  .main:focus { outline: none; }
  .banner { background: var(--error-soft); padding: var(--sp-4) var(--sp-10); }
</style>

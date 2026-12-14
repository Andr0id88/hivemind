<script lang="ts">
  import ReadFailure from "./ui/ReadFailure.svelte";
  import CodexPermissions from "./CodexPermissions.svelte";
  import type { PermissionMode } from "./api/permissions";
  import SessionExport from "./SessionExport.svelte";
  import FileReferences from "./FileReferences.svelte";
  import { getSession, jumpToPane, sessionFiles, type ChangedRepo, type Detail } from "./api/overview";
  import { errText } from "./api/rpc";
  import Button from "./ui/Button.svelte";
  import { settings } from "./settings.svelte";
  import ContinueWith from "./ContinueWith.svelte";
  import Timeline from "./Timeline.svelte";
  import SessionFiles from "./SessionFiles.svelte";
  import Tabs from "./ui/Tabs.svelte";
  import AgentIcon from "./ui/AgentIcon.svelte";
  import Placeholder from "./ui/Placeholder.svelte";
  import { asOf, plural, tail } from "./format";
  import { fresh } from "./fresh.svelte";
  import { nav } from "./nav.svelte";
  import { terminals } from "./terminals.svelte";
  import { commands } from "./keys/commands.svelte";
  import { go } from "./keys/global";
  import { untrack } from "svelte";
  import { inbox } from './inbox.svelte';
  import ContextGauge from './ContextGauge.svelte';

  let { agent, id, now, highlight = "" }: { agent: string; id: string; now: number; highlight?: string } = $props();
  const contextMatches = $derived(inbox.all.filter(item=>item.agent===agent&&item.session===id));
  const sessionContext = $derived(contextMatches.length===1 ? contextMatches[0].context : undefined);

  let previewWidth = $state(0);
  // Use the reading pane, which can be much narrower than the window.
  const compactHandoff = $derived(previewWidth < 1160 * settings.get("ui.scale", 1));
  let exporting = $state(false);
  let codexPermission = $state<PermissionMode>("");
  let permissionBlocked = $state(true);
  let detail = $state<Detail | null>(null);
  const liveUnverified = $derived(!!detail?.live?.stale || contextMatches.some(item=>item.stale));
  const daemonLive = $derived(detail?.live?.discovery === 'codex-daemon');
  const liveReason = $derived(liveUnverified ? 'Live state could not be verified. Resume remains blocked until discovery succeeds.'
    : daemonLive ? 'Codex reports this conversation active, but its terminal cannot be matched.' : 'Running outside tmux, so there is no pane to switch to');
  const resumeReason = $derived(liveUnverified || daemonLive ? liveReason : 'Already running: resuming would open it twice');
  const contextError = $derived(inbox.error || (daemonLive ? inbox.discovery?.error : '') || '');
  let error = $state("");
  let note = $state("");
  // The tab count and the visible rows always describe the same read.
  let repos = $state.raw<ChangedRepo[] | null>(null);
  let filesError = $state("");
  const files = $derived(repos?.reduce((n, r) => n + (r.files?.length ?? 0), 0) ?? null);

  // Only the newest read may publish, even after A → B → A navigation.
  let detailGeneration = 0, filesGeneration = 0;
  async function readDetail(a: string, i: string) {
    const mine = ++detailGeneration;
    try {
      const d = await getSession(a, i);
      if (mine !== detailGeneration || a !== agent || i !== id) return;
      detail = d;
      error = "";
    } catch (e) {
      if (mine === detailGeneration && a === agent && i === id) error = errText(e);
    }
  }
  async function readFiles(a: string, i: string) {
    const mine = ++filesGeneration;
    try {
      const rows = await sessionFiles(a, i);
      if (mine !== filesGeneration || a !== agent || i !== id) return;
      repos = rows ?? [];
      filesError = "";
    } catch (e) {
      if (mine === filesGeneration && a === agent && i === id) filesError = errText(e);
    }
  }
  $effect(() => {
    // Only changing sessions clears the old data. Scans refresh in place.
    void agent; void id;
    detail = null; error = ""; note = "";
    repos = null; filesError = "";
    exporting = false; codexPermission = "";
  });

  $effect(() => {
    void fresh.rev;
    void readDetail(agent, id);
    void readFiles(agent, id);
    return () => { detailGeneration++; filesGeneration++; };
  });

  async function copyResume() {
    if (!detail) return;
    try {
      await navigator.clipboard.writeText(detail.resume);
      note = "Resume command copied";
    } catch {
      note = detail.resume;
    }
  }

  async function resumeHere() {
    if (!detail || agent === "codex" && permissionBlocked) return;
    try {
      await terminals.place({ kind: agent, dir: detail.project, resume: id, codexPermission: agent === "codex" ? codexPermission : undefined }, "window");
      go("terminals");
    } catch (e) {
      note = errText(e);
    }
  }

  async function jump() {
    try {
      await jumpToPane(agent, id);
      if (detail?.live?.pane?.socket) {
        await terminals.workspace();
        go("terminals");
      } else {
        note = "Switched tmux to the session's pane";
      }
    } catch (e) {
      note = errText(e);
    }
  }

  // r, p and y while a session is shown: what its buttons do, each only
  // when its button is there.
  $effect(() => untrack(() => commands.add(
    { id: "session.resume", title: "Resume this session in a terminal", group: "Session", run: () => {
      if (detail?.live) note = resumeReason; else void resumeHere();
    } },
    { id: "session.jump", title: "Go to this session's pane", group: "Session", run: () => {
      if (detail?.live?.pane && !liveUnverified) void jump(); else note = detail?.live ? liveReason : "Not running";
    } },
    { id: "session.copy", title: "Copy this session's resume command", group: "Session", run: () => {
      if (detail?.live) note = resumeReason; else void copyResume();
    } },
    { id: "session.export", title: "Export this session as masked Markdown", group: "Session", run: () => { exporting = true; } },
    { id: "session.continue", title: "Continue this session with another agent", group: "Session", run: () => {
      document.querySelector<HTMLElement>("main .preview .cw button:not(:disabled)")?.focus();
    } },
  )));

  // Newest first, as aifzf's preview shows them.
  const prompts = $derived(detail ? [...detail.promptList].reverse() : []);
</script>

<div class="preview" bind:clientWidth={previewWidth}>
  {#if error}
    <ReadFailure what="session details" {error} retry={() => readDetail(agent, id)} retained={!!detail} />
  {/if}
  {#if !detail}
    {#if !error}<Placeholder>Loading…</Placeholder>{/if}
  {:else}
    <header>
      <div class="title"><AgentIcon agent={agent} framed />{detail.title || prompts.at(-1)?.text.split("\n")[0] || id}</div>
      <div class="meta">
        {agent} · <span title={detail.project}>{tail(detail.project) || "unknown directory"}</span> · {plural(detail.prompts, "prompt")} · last {asOf(detail.last, now)}
        {#if detail.live}<span class="live" class:unverified={liveUnverified}>{liveUnverified?'● last known session · not verified':daemonLive?'● active in Codex':`● running${detail.live.pane ? ` in tmux ${detail.live.pane.session}` : ''}`}</span>{/if}
      </div>
      <div class="actions">
        {#if detail.live?.pane && !liveUnverified}
          <Button variant="primary" onclick={jump}>{detail.live.pane.socket ? "Show in workspace" : "Jump to tmux pane"}</Button>
        {:else if detail.live}
          <Button disabled title={liveReason}>{liveUnverified?'Live state unavailable':daemonLive?'Terminal mapping unavailable':'Running elsewhere'}</Button>
        {/if}
        {#if !detail.live}
          <Button variant="primary" onclick={resumeHere} disabled={agent === "codex" && permissionBlocked}>Resume in terminal</Button>
        {/if}
        <Button onclick={copyResume} disabled={!!detail.live} title={detail.live ? resumeReason : agent === "codex" ? "Copies the native resume command using Codex configuration, without this session’s permission choice" : detail.resume}>
          {agent === "codex" ? "Copy default resume command" : "Copy resume command"}
        </Button>
        <Button onclick={() => { exporting = true; }}>Export Markdown</Button>
        <ContinueWith compact={compactHandoff} from={agent} session={id} live={!!detail.live} />
        {#if note}<span class="note">{note}</span>{/if}
      </div>
      {#if detail.live || sessionContext}<ContextGauge compact {agent} {now} value={sessionContext ? {...sessionContext, stale:sessionContext.stale||!!contextError||liveUnverified, error:contextError||sessionContext.error} : {at:'',stale:liveUnverified,error:contextError,reason:inbox.loaded?'No uniquely matched live session has a current context reading. Historical token totals are not current context usage.':'Reading live session observations…'}}/>{/if}
      <div class="tabs"><Tabs registerShortcuts={false} label="Session" bind:value={nav.sessionTab} items={[{ id: "prompts", label: `Prompts ${prompts.length}` }, { id: "timeline", label: "Timeline" }, { id: "files", label: files === null ? "Files" : `Files ${files}` }]} /></div>
    </header>
    {#if agent === "codex" && !detail.live}<CodexPermissions dir={detail.project} bind:value={codexPermission} bind:blocked={permissionBlocked} />{/if}
    {#if nav.sessionTab === "timeline"}
      <Timeline {agent} {id} dir={detail.project} />
    {:else if nav.sessionTab === "files"}
      {#if filesError}
        <ReadFailure what="session files" error={filesError} retry={() => readFiles(agent, id)} retained={repos !== null} />
      {/if}
      {#if repos !== null}
        <SessionFiles {agent} {id} {now} {repos} />
      {:else if !filesError}
        <Placeholder>Reading what this session wrote…</Placeholder>
      {/if}
    {:else}
    {#if detail.answerList?.length}<details class="answers"><summary>Final answers ({detail.answerList.length})</summary>{#each detail.answerList as answer}<article><div class="ph">{asOf(answer.at, now)}</div><div class="answer-text">{answer.text}</div><FileReferences text={answer.text} dir={detail.project} /></article>{/each}</details>{/if}
    <ol>
      {#each prompts as p, i}
        <li class:hl={highlight && p.text.startsWith(highlight.replace(/…$/, ""))}>
          <div class="ph">#{prompts.length - i} · {asOf(p.at, now)}<button type="button" class="save" title="Save as a reusable prompt" onclick={() => (nav.promptEditor = { id: "", text: p.text })}>Save as prompt</button></div>
          <div class="pt">{p.text}</div>
          <FileReferences text={p.text} dir={detail.project} />
        </li>
      {/each}
    </ol>
    {/if}
  {/if}
</div>

{#if exporting}<SessionExport {agent} {id} onclose={() => { exporting = false; }} />{/if}

<style>
 .answers { margin-top:var(--sp-6); color:var(--text-dim); }
 .answers summary { cursor:pointer; padding:var(--sp-4); }
 .answers article { padding:var(--sp-5); border-bottom:1px solid var(--border-soft); }
 .answer-text { white-space:pre-wrap; overflow-wrap:anywhere; font-size:var(--fs-sm); }

  .save { all: unset; cursor: pointer; color: var(--text-faint); margin-left: var(--sp-4); }
  .save:hover, .save:focus-visible { color: var(--accent); }
  .preview { height: 100%; overflow-y: auto; padding: var(--sp-7) var(--sp-8); container-type: inline-size; }
  .tabs { margin-top: var(--sp-5); }
  header { position: relative; background: var(--bg-panel); padding: var(--sp-7) 0 var(--sp-5); margin-top: calc(-1 * var(--sp-7)); border-bottom: 1px solid var(--border-soft); }
  .title { font-size: var(--fs-lg); font-weight: 600; display: flex; gap: var(--sp-4); align-items: center; }
  .meta { color: var(--text-faint); font-size: var(--fs-xs); margin-top: var(--sp-1); word-break: break-all; }
  .live { color: var(--ok); margin-left: var(--sp-3); }
  .live.unverified { color: var(--warn); }
  .actions { display: flex; gap: var(--sp-4); align-items: center; margin-top: var(--sp-5); flex-wrap: wrap; }
  .note { color: var(--text-dim); font-size: var(--fs-xs); word-break: break-all; }
  ol { list-style: none; margin: var(--sp-7) 0 0; padding: 0; display:flex;flex-direction:column;gap:var(--sp-5); }
  li { padding: var(--sp-6) var(--sp-5); border:1px solid var(--border-soft);border-left:2px solid var(--accent-soft);border-radius:var(--r-md);background:var(--bg); }
  li.hl { background: var(--bg-active); margin: 0 calc(-1 * var(--sp-4)); padding: var(--sp-4); border-radius: var(--r-md); }
  .ph { color: var(--text-section); font-size: var(--fs-xs); margin-bottom: var(--sp-1); }
  .pt { white-space: pre-wrap; word-break: break-word; font-size: var(--fs-sm); color: var(--text-dim);  }
</style>

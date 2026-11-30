<script lang="ts">
  import { tick, untrack } from "svelte";
  import { nav } from "./nav.svelte";
  import { hasRestartBlockers } from "./restart-blockers.svelte";
  import RestartBlockers from "./RestartBlockers.svelte";
  import { dictation } from "./dictation.svelte";
  import { service, errText } from "./api/rpc";
  import { buildSelection } from "./build-selection.svelte";
  import { development, type BuildRevisionPlan } from "./api/development";
  import { go } from "./keys/global";
  import ForceRestart from "./ForceRestart.svelte";
  import BuildUpdatesFrame from "./BuildUpdatesFrame.svelte";
  import Icon from "./ui/Icon.svelte";
  import Button from "./ui/Button.svelte";
  import Notice from "./ui/Notice.svelte";

  interface BuildStatus {
    directory: string; phase: string; log: string; error: string; binary: string; canRestart: boolean;
    startedAt?: number; finishedAt?: number; logTruncated?: boolean;
    executable?: string; sourceError?: string; branch?:string;head?:string;dirty?:boolean;revisionProblem?:string;isolated?:boolean;includesChanges?:boolean;selection?:string;
  }
  const D = service("DeveloperService");
  let status = $state<BuildStatus | null>(null);
  let error = $state("");
  let pending = $state(false);
  let forceBusy = $state(false);
  let reloadPending = $state(false);
  let cancelling = $state(false);
  let autoRestart = $state(false);
  let reloadAt = $state<number | null>(null);
  let now = $state(Date.now());
  let started = $state(0);
  let finished = $state(0);
  let copied = $state(false);
  let fetching = false;
  let buildRequest = 0;
  let output: HTMLPreElement | undefined = $state();
  let followOutput = $state(true);
  let restoreFocus = $state(true);
  let reviewVoice = $state(false);
  let selection = $state<BuildRevisionPlan|null>(null);
  const building = $derived(status?.phase === "building");
  const restarting = $derived(reloadPending || status?.phase === "restarting");
  const ready = $derived(status?.phase === "ready");
  const failed = $derived(status?.phase === "failed");
  const cancelled = $derived(status?.phase === "cancelled");
  const unsaved = $derived(hasRestartBlockers());
  const seconds = $derived(Math.max(0, Math.floor(((status?.finishedAt || finished || now) - (status?.startedAt || started || now)) / 1000)));
  const elapsed = $derived(`${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`);
  const countdown = $derived(reloadAt === null ? 0 : Math.max(0, Math.ceil((reloadAt - now) / 1000)));
  const step = $derived(restarting || ready ? 2 : building || failed || cancelled ? 1 : 0);
  const title = $derived(restarting ? "Reloading Hivemind…" : cancelling ? "Stopping the build…" : building ? "Building your changes" : pending ? "Preparing the build" : status?.sourceError ? "Source needs attention" : failed ? "Build failed" : cancelled ? "Build cancelled" : error ? "Needs attention" : ready && unsaved ? "Restart paused" : ready ? "Build complete" : "Ready to build");
  const detail = $derived(restarting ? "Installing the new version and reopening the app."
    : building ? "Compiler output appears below. Some steps can be quiet while they finish."
    : pending ? "Using your configured source checkout and build defaults."
    : status?.sourceError ? "Choose a valid source checkout in Development settings before building."
    : failed || cancelled ? "The running version is unchanged. The output is kept below."
    : ready && unsaved ? "Build complete. Review your retained work below before reloading."
    : ready && reloadAt !== null ? `Reloading automatically in ${countdown}s. Keep open to review the output.`
    : ready && status?.canRestart ? "Your new version is ready. Reload whenever you’re ready."
    : ready ? "Restart the server from its launcher to use the new version."
    : "Review the message below, then retry when ready.");

  function keepOpen() { autoRestart = false; reloadAt = null; }
  async function refresh() {
    if (fetching || reloadPending) return;
    fetching = true;
    const request = buildRequest;
    try {
      const next = await D<BuildStatus>("Status");
      if (request !== buildRequest) return;
      status = next;
      if (["ready", "failed", "cancelled"].includes(next.phase) && !finished) finished = Date.now();
      if (next.phase === "failed" || next.phase === "cancelled" || unsaved) keepOpen();
      if (autoRestart && next.phase === "ready" && reloadAt === null && !error) reloadAt = Date.now() + 4000;
    } catch (e) { error = errText(e); keepOpen(); }
    finally { fetching = false; }
  }
  $effect(() => {
    if (!nav.rebuild) return;
    untrack(() => { restoreFocus = true; selection=buildSelection.plan;buildSelection.plan=null;void build(); });
    const poll = setInterval(() => { if (!pending) void refresh(); }, 500);
    const clock = setInterval(() => {
      now = Date.now();
      if (reloadAt !== null && now >= reloadAt) { reloadAt = null; void restart(); }
    }, 250);
    return () => { clearInterval(poll); clearInterval(clock); keepOpen(); };
  });
  $effect(() => {
    void status?.log;
    if (followOutput) void tick().then(() => { if (output && followOutput) output.scrollTop = output.scrollHeight; });
  });
  $effect(() => { if (unsaved) keepOpen(); });
  $effect(() => {
    if (!reviewVoice || dictation.open) return;
    reviewVoice = false;
    restoreFocus = true;
    void tick().then(() => document.querySelector<HTMLButtonElement>(dictation.text.trim() ? '[data-rebuild-review="voice"]' : '[data-rebuild-reload]')?.focus());
  });

  async function build() {
    if (pending || reloadPending) return;
    buildRequest++;
    error = ""; pending = true; keepOpen(); followOutput = true; cancelling = false;
    copied = false; started = Date.now(); finished = 0;
    try {
      status = await D<BuildStatus>("Status");
      if (status.phase === "restarting") return;
      if (status.phase === "building") { autoRestart = status.canRestart && !hasRestartBlockers(); return; }
      const source = await development.source();
      status = { ...status, directory: source.resolved, executable: source.executable, sourceError: source.problem,branch:source.branch,head:source.head,dirty:source.dirty,revisionProblem:source.revisionProblem };
      if (source.problem || !source.resolved) throw new Error(source.problem || "No Hivemind source checkout is available. Choose a source folder in Development settings.");
      if(selection) await D("BuildRevision",selection.source,selection.ref,selection.commit,selection.sourceHead,true);
      else await D("Build", source.resolved);
      autoRestart = status.canRestart && !hasRestartBlockers();
      status = { ...status, phase: "building", log: "", error: "", startedAt: started, finishedAt: 0, logTruncated: false };
      await refresh();
    } catch (e) { error = errText(e); keepOpen(); }
    finally { pending = false; }
  }
  async function restart() {
    if (reloadPending || status?.phase !== "ready") return;
    keepOpen();
    if (hasRestartBlockers()) { error = "Apply, insert, or discard your unsaved drafts and voice transcript before restarting."; return; }
    error = ""; reloadPending = true;
    try { await D("Restart"); if (status) status = { ...status, phase: "restarting" }; }
    catch (e) { error = errText(e); }
    finally { reloadPending = false; }
  }
  async function cancel() {
    keepOpen(); cancelling = true;
    try { await D("Cancel"); await refresh(); }
    catch(e) { error = errText(e); }
    finally { cancelling = false; }
  }
  async function copyLog() {
    try { await service("PasteService")("ToClipboard", status?.log ?? ""); copied = true; }
    catch(e) { error = `Could not copy output: ${errText(e)}`; }
  }
  function openDevelopment() {
    keepOpen(); restoreFocus = false; nav.rebuild = false;
    nav.settingsGroup = "Build & updates"; go("settings");
  }
  function openVoice() {
    keepOpen(); restoreFocus = false; reviewVoice = true;
    dictation.minimized = false; dictation.open = true;
  }
  function openPrompt() {
    keepOpen(); restoreFocus = false; nav.rebuild = false; nav.palette = false;
    void tick().then(() => document.querySelector<HTMLTextAreaElement>("[data-prompt-draft]")?.focus());
  }
  function openApprovals() {
    keepOpen(); restoreFocus = false; nav.rebuild = false; nav.settingsGroup = "Agents"; go("settings");
  }
  function openKnowledge() {
    keepOpen(); restoreFocus = false; nav.rebuild = false;
    nav.configTab = "library"; go("config");
  }
</script>

{#if nav.rebuild && !reviewVoice}
  <BuildUpdatesFrame buildActive {restoreFocus} busy={forceBusy || pending || building || restarting || reloadAt!==null} onclose={() => (nav.rebuild = false)} onNavigate={()=>{keepOpen();restoreFocus=false;nav.rebuild=false;}}>
    <div class="rebuild"><header class="build-heading"><span><Icon name="hive"/></span><div><h3>Build &amp; reload</h3><p>Source, progress and the next action.</p></div></header>
      <ol class="steps" aria-label="Rebuild progress">
        {#each ["Prepare", "Build", "Reload"] as name, i}
          <li class:current={step === i} class:complete={step > i} aria-current={step === i ? "step" : undefined}><span class="step-number" aria-hidden="true">{step > i ? "✓" : i + 1}</span>{name}</li>
        {/each}
      </ol>
      <div class="summary">
        <div role="status"><h3 class:problem={failed || !!error}>{title}</h3><p>{detail}</p></div>
        <div class="elapsed"><span>Elapsed</span><strong>{elapsed}</strong></div>
      </div>
      {#if status?.directory}<div class="source"><span>Source</span><code title={status.directory}>{status.directory}</code></div>{/if}
      {#if status?.executable}<div class="source"><span>Running executable</span><code>{status.executable}</code></div>{/if}
      {#if status?.head}<div class="source"><span>{status.isolated ? 'Selected committed revision' : 'Source branch and revision'}</span><code>{status.branch} · {status.head}</code></div><p>{status.isolated ? 'Built in an isolated checkout. Uncommitted files and other branch changes are excluded.' : status.revisionProblem ? 'Working-file changes could not be verified.' : status.dirty ? 'This checkout build includes uncommitted working files.' : 'No uncommitted changes were detected when the build started.'}</p>{/if}
      {#if status?.revisionProblem}<Notice kind="warn">{status.revisionProblem}</Notice>{/if}
      <RestartBlockers onvoice={openVoice} onknowledge={openKnowledge} onapprovals={openApprovals} onprompt={openPrompt} />
      <div class="console">
        <div class="console-toolbar">
          <span class="console-title"><span class="dot" class:live={building} aria-hidden="true"></span>Build output</span>
          <div class="log-actions"><Button size="sm" variant="ghost" aria-pressed={followOutput} onclick={() => (followOutput = !followOutput)}>{followOutput ? "Following output" : "Follow output"}</Button><Button size="sm" variant="ghost" onclick={copyLog} disabled={!status?.log}>{copied ? "Copied" : "Copy log"}</Button></div>
        </div>
        {#if status?.logTruncated}<p class="truncated">Showing the most recent 512 KiB of output.</p>{/if}
        <!-- Keyboard focus lets users scroll and copy build output. -->
        <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
        <pre bind:this={output} role="region" tabindex="0" aria-label="Build output" aria-live="off"
          onscroll={() => { if (output) followOutput = output.scrollHeight - output.scrollTop - output.clientHeight < 32; }}>{status?.log || (building ? "Build started. Waiting for the first compiler output…" : pending ? "Reading the configured source checkout…" : "No compiler output for this attempt.")}</pre>
      </div>
      {#if error || status?.error || status?.sourceError}<Notice>{error || status?.error || status?.sourceError}</Notice>{/if}
      {#if !building && !restarting && !pending && (status?.sourceError || !status?.directory)}<div><Button onclick={openDevelopment}>Open Development settings</Button></div>{/if}
      {#if selection && !building && !restarting && !pending}<div><Button onclick={openDevelopment}>Review branch selection</Button></div>{/if}
      {#if ready && status?.canRestart && !restarting}<ForceRestart onrestart={restart} onprepare={keepOpen} onbusy={value=>forceBusy=value}/>{/if}
      <div class="footer">
        <span class="footer-note">{building && autoRestart ? "Reloads automatically after a successful build." : restarting ? "Your tmux agents keep running." : ready ? "Build output remains available until reload." : "Your tmux agents keep running."}</span>
        <div class="actions">
          {#if building}<Button onclick={cancel} disabled={pending || cancelling}>{cancelling ? "Cancelling…" : "Cancel build"}</Button>
          {:else if !restarting && !pending}
            {#if reloadAt !== null}<Button onclick={keepOpen}>Keep open</Button>
            {:else}<Button disabled={forceBusy} onclick={() => (nav.rebuild = false)}>Close</Button>{/if}
            {#if ready && status?.canRestart}<Button data-rebuild-reload variant="primary" onclick={restart} disabled={unsaved||forceBusy}>Reload now</Button>
            {:else if !ready}<Button variant="primary" onclick={build}>Retry build</Button>{/if}
          {/if}
        </div>
      </div>
    </div>
  </BuildUpdatesFrame>
{/if}

<style>
  .rebuild { padding:var(--sp-10);border:1px solid var(--control-border);border-radius:var(--r-lg);background:var(--control-surface);box-shadow:var(--shadow-control);display:grid;grid-template-columns:minmax(0,1fr);gap:var(--sp-8);min-width:0; }
  .build-heading{display:flex;align-items:center;gap:var(--sp-6)}.build-heading>span{display:flex;padding:var(--sp-5);border-radius:var(--r-lg);background:var(--control-selection);color:var(--accent)}
  .steps { display:flex;flex-wrap:wrap;gap:var(--sp-4);padding:0;margin:0;list-style:none; }
  .steps li { display:flex;align-items:center;gap:var(--sp-4);flex:1 1 calc(90px * var(--ui-scale));min-width:0;padding:var(--sp-5) var(--sp-6);border:1px solid var(--border-soft);border-radius:var(--r-md);color:var(--text-faint);font-size:var(--fs-sm); }
  .steps .current { border-color:var(--accent);background:var(--control-selection);color:var(--text);box-shadow:var(--shadow-control); }
  .steps .complete { color:var(--ok); }
  .step-number { font-family:var(--mono); }
  .summary { display:flex;flex-wrap:wrap;align-items:flex-start;justify-content:space-between;gap:var(--sp-8); }
  .summary > :first-child { flex:1 1 calc(180px * var(--ui-scale));min-width:0; }
  h3 { font-size:var(--fs-lg);font-weight:550;margin:0 0 var(--sp-3);color:var(--text); }
  h3.problem { color:var(--error); }
  p { margin:0;font-size:var(--fs-sm);line-height:1.6;color:var(--text-dim); }
  .elapsed { display:grid;gap:var(--sp-2);text-align:right;flex-shrink:0;color:var(--text-dim);font-size:var(--fs-xs); }
  .elapsed strong { font:var(--fs-lg) var(--mono);color:var(--text);font-variant-numeric:tabular-nums; }
  .source { border-bottom:1px solid var(--border-soft);padding-bottom:var(--sp-5);display:flex;flex-wrap:wrap;gap:var(--sp-5);font-size:var(--fs-xs);min-width:0;color:var(--text-faint); }
  .source>span{flex:0 1 28%;min-width:0}
  .source code { flex:1 1 calc(180px * var(--ui-scale));color:var(--text-dim);overflow-wrap:anywhere;min-width:0; }
  .console { border:1px solid var(--border);border-radius:var(--r-md);overflow:hidden;background:var(--bg-raised); }
  .console-toolbar { display:flex;align-items:center;justify-content:space-between;gap:var(--sp-4);flex-wrap:wrap;padding:var(--sp-3) var(--sp-6);border-bottom:1px solid var(--border-soft);background:var(--surface-panel); }
  .console-title { display:flex;align-items:center;gap:var(--sp-4);font-size:var(--fs-sm);color:var(--text); }
  .dot { width:var(--sp-3);height:var(--sp-3);border-radius:50%;background:var(--text-faint); }
  .dot.live { background:var(--accent); }
  .log-actions { display:flex;gap:var(--sp-3);flex-wrap:wrap; }
  .truncated { padding:var(--sp-3) var(--sp-6);color:var(--warn); }
  pre { height:28vh;min-height:calc(var(--sp-20) * 4);margin:0;overflow:auto;white-space:pre-wrap;overflow-wrap:anywhere;font:var(--fs-sm)/1.65 var(--mono);padding:var(--sp-8);color:var(--text);tab-size:2; }
  pre:focus-visible { outline:2px solid var(--accent);outline-offset:-2px; }
  .footer { display:flex;justify-content:space-between;align-items:center;gap:var(--sp-5);flex-wrap:wrap; }
  .footer-note { color:var(--text-dim);font-size:var(--fs-xs); }
  .actions { display:flex;justify-content:flex-end;gap:var(--sp-4);flex-wrap:wrap;margin-left:auto; }
  @media (max-width:600px) { .steps li { padding:var(--sp-4);gap:var(--sp-3); } .actions :global(.btn) { min-height:calc(44px * var(--ui-scale)); } .console-toolbar { align-items:flex-start; } }
</style>

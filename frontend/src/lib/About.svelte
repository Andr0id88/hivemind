<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { updates } from './updates.svelte';
  import { updateBusy, runningBuild } from './api/update';
  import { hasRestartBlockers } from './restart-blockers.svelte';
  import RestartBlockers from './RestartBlockers.svelte';
  import { dictation } from './dictation.svelte';
  import { nav } from './nav.svelte';
  import { go } from './keys/global';
  import Button from './ui/Button.svelte';
  import Notice from './ui/Notice.svelte';
  import Icon from './ui/Icon.svelte';
  import ReleaseDetails from './ReleaseDetails.svelte';
  import ForceRestart from './ForceRestart.svelte';

  let { onNavigate=()=>{}, embedded=false, showBlockers=true, onbusy=(_:boolean)=>{} }: {onNavigate?:()=>void;embedded?:boolean;showBlockers?:boolean;onbusy?:(busy:boolean)=>void} = $props();
  let forceBusy=$state(false);
  onMount(() => updates.connect());
  const status = $derived(updates.status);
  const busy = $derived(forceBusy || !!updates.request || updateBusy(status?.phase));
  const blocked = $derived(hasRestartBlockers());
  const progress = $derived(status && status.total > 0 ? Math.min(100, Math.max(0, status.received / status.total * 100)) : null);
  let error = $state('');
  let later = $state(false);
  let reviewingVoice = $state(false);
  let voiceReturn: HTMLElement | null = null;
  let panel: HTMLElement | undefined = $state();
  const heading = $derived(status?.phase === 'restarting' ? 'Restarting Hivemind…'
    : status?.phase === 'downloading' ? `Downloading ${status.latest}`
    : status?.phase === 'verifying' ? 'Verifying the download'
    : status?.phase === 'installing' ? 'Installing the update'
    : status?.phase === 'checking' || updates.request === 'Check' ? 'Checking for updates…'
    : status?.partial ? 'Installation needs recovery'
    : status?.pendingRestart ? 'Installed. Ready when you are.'
    : status?.phase === 'failed' ? 'The update needs attention'
    : status?.dev ? 'You’re running a local build'
    : status?.newer ? 'A new version is available'
    : status?.checkedAt && !status?.error && !updates.error ? 'You’re up to date'
    : 'About & updates');

  function reviewVoice() {
    onNavigate();
    voiceReturn = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    reviewingVoice = true; dictation.minimized = false; dictation.open = true;
  }
  $effect(() => {
    if (!reviewingVoice || dictation.open) return;
    reviewingVoice = false;
    void tick().then(() => {
      const target = voiceReturn?.isConnected ? voiceReturn : panel?.querySelector<HTMLElement>('[data-update-restart]:not(:disabled), h2');
      target?.focus({ preventScroll: true });
    });
  });
  function reviewPrompt() {
    onNavigate();
    nav.rebuild = false; nav.palette = false;
    void tick().then(() => document.querySelector<HTMLTextAreaElement>("[data-prompt-draft]")?.focus());
  }
  function reviewApprovals() { onNavigate(); nav.settingsGroup = "Approvals"; go("settings"); }
  function reviewKnowledge() { onNavigate(); nav.configTab = 'library'; go('config'); }
  async function restart() {
    error = '';
    if (hasRestartBlockers()) { error = 'Review your unsaved work before restarting.'; return; }
    await updates.act('Restart');
  }
</script>

<div class="about-layout control-center" class:embedded><div class="update-main">
<section class="update-panel" aria-label="Application updates" bind:this={panel}>
  <div class="status-top"><header aria-live="polite"><span class="status-mark" class:success={!!status?.pendingRestart&&!status?.partial} class:attention={!!status?.partial||status?.phase==='failed'}><Icon name={status?.pendingRestart&&!status?.partial?'review':'rebuild'}/></span><div><h2 tabindex="-1">{heading}</h2>{#if status?.pendingRestart}<span class="badge">Restart pending</span>{/if}</div></header>
  <dl class="versions">
    <div><dt>Running now</dt><dd>{status ? runningBuild(status) : 'Reading version…'}</dd></div>
    {#if status?.latest}<div><dt>Latest stable</dt><dd>{status.latest}</dd></div>{/if}
    {#if status?.pendingRestart && status.installed}<div><dt>Installed</dt><dd>{status.installed}</dd></div>{/if}
  </dl></div>
  {#if status?.partial && !updateBusy(status.phase)}
    <p>The installation did not finish cleanly. Review the recovery details below, then retry installation before restarting.</p>
    <Button variant="primary" onclick={() => updates.act(status?.dev?'StartReleaseUpdate':'StartUpdate')} disabled={busy}>Retry installation</Button>
  {:else if status?.pendingRestart && !['checking', 'downloading', 'verifying', 'installing'].includes(status.phase)}
    <p>{status.installed} is installed. This window is still running {status.version}.</p>
    <p class="help">Restart Hivemind to use the new version. Your tmux agent sessions keep running; the workspace reopens.</p>
    {#if showBlockers}<RestartBlockers onvoice={reviewVoice} onknowledge={reviewKnowledge} onapprovals={reviewApprovals} onprompt={reviewPrompt} />{/if}
    {#if !status.canRestart}<Notice kind="warn">{status.restartReason || 'Restart this server from its launcher to use the installed version.'}</Notice>{/if}
    <div class="actions">
      {#if status.canRestart}<Button data-update-restart variant="primary" onclick={restart} disabled={blocked || busy}>Restart now</Button>{/if}
      <Button onclick={() => { updates.keepOpen(); later = true; }} disabled={busy}>Later</Button>
    </div>
    {#if status.canRestart}<ForceRestart onrestart={restart} onprepare={()=>updates.keepOpen()} onbusy={value=>{forceBusy=value;onbusy(value);}} disabled={!!updates.request||updateBusy(status.phase)}/>{/if}
    <p class="help" role={later ? 'status' : undefined}>{later ? 'You can keep working. Restart remains available in the sidebar.' : 'Restart when you’re ready. There is no automatic countdown.'}</p>
  {:else if status && ['downloading', 'verifying', 'installing'].includes(status.phase)}
    <ol class="steps" aria-label="Update progress"><li class:current={status.phase === 'downloading'}>Download</li><li class:current={status.phase === 'verifying'}>Verify</li><li class:current={status.phase === 'installing'}>Install</li><li>{updates.restartAfterUpdate?'Restart automatically':'Restart when ready'}</li></ol>
    {#if status.phase === 'downloading'}
      <progress aria-label="Download progress" value={progress ?? undefined} max="100"></progress>
      <p class="help">{(status.received / 1048576).toFixed(1)} MB{#if status.total > 0}{' of '}{(status.total / 1048576).toFixed(1)} MB · {Math.round(progress ?? 0)}%{/if}</p>
    {/if}
    {#if status.canCancel}<Button onclick={() => updates.act('Cancel')} disabled={!!updates.request}>Cancel update</Button>{/if}
    {#if updates.restartAfterUpdate}<p class="help" role="status">Hivemind will restart after installation. Your tmux sessions keep running.</p><Button onclick={()=>updates.keepOpen()}>Keep app open after update</Button>{:else}<p class="help">You can keep working. Integrity is checked before binaries are replaced.</p>{/if}
  {:else if status?.dev}
    <p class="help">You can replace this local build with the latest stable release. Changes that are not in that release will no longer be active; your source checkout is kept.</p>
    {#if showBlockers}<RestartBlockers onvoice={reviewVoice} onknowledge={reviewKnowledge} onapprovals={reviewApprovals} onprompt={reviewPrompt} />{/if}
    {#if status.latest}
      {#if status.targets?.length}<p class="help">Will update: {status.targets.join(', ')}.</p>{/if}
      <div class="actions"><Button variant="primary" onclick={()=>updates.startAndRestart(true)} disabled={busy||blocked}>Install {status.latest} &amp; restart</Button><Button onclick={()=>updates.act('StartReleaseUpdate')} disabled={busy}>Install release only</Button></div>
    {:else}<p class="help">Check for updates to find the latest stable release.</p>{/if}
  {:else if status?.newer}
    <p class="help">Download and verify the stable release. Choose whether to restart after installation.</p>
    {#if showBlockers}<RestartBlockers onvoice={reviewVoice} onknowledge={reviewKnowledge} onapprovals={reviewApprovals} onprompt={reviewPrompt} />{/if}
    {#if status.targets?.length}<p class="help">Will update: {status.targets.join(', ')}.</p>{/if}
    <div class="actions"><Button variant="primary" onclick={()=>updates.startAndRestart()} disabled={busy||blocked}>Update &amp; restart</Button><Button onclick={() => updates.act('StartUpdate')} disabled={busy}>{status.phase === 'failed' ? 'Retry update' : `Download & install ${status.latest}`}</Button></div>
  {:else if status?.checkedAt && !status.error && !updates.error}
    <p class="help">No newer stable release was found.</p>
  {:else}<p class="help">Check GitHub for the latest stable release. An unavailable check does not mean your app is current.</p>{/if}
  {#if updates.restartNote}<p class="help" role="status">{updates.restartNote}</p>{/if}
  {#if error || updates.error || status?.error}<Notice>{error || updates.error || status?.error}</Notice>{/if}
</section>
<div class="update-tools">
  <span class="help">Stable releases{#if status?.checkedAt} · last checked {new Date(status.checkedAt).toLocaleString()}{/if}</span>
  <Button onclick={() => { error = ''; later = false; void updates.act('Check'); }} disabled={busy}>{updates.request === 'Check' ? 'Checking…' : 'Check for updates'}</Button>
</div>
</div>{#if !embedded}<ReleaseDetails {onNavigate}/>{/if}</div>

<style>
  .about-layout{--surface-primary:var(--control-selection);--accent-fill:var(--control-accent);--on-accent:var(--text);display:grid;grid-template-columns:minmax(0,1fr) minmax(0,30%);gap:var(--sp-10)}.about-layout.embedded{grid-template-columns:minmax(0,1fr)}.update-main{min-width:0}.status-top{display:flex;justify-content:space-between;align-items:center;gap:var(--sp-10);flex-wrap:wrap}.status-top header{justify-content:flex-start;flex:1;min-width:min(100%,250px);align-items:center;flex-wrap:nowrap}.status-mark{display:flex;align-items:center;justify-content:center;flex:none;width:calc(56px * var(--ui-scale));height:calc(56px * var(--ui-scale));border:1px solid var(--control-border);border-radius:var(--r-lg);background:var(--control-selection);color:var(--accent)}.status-mark :global(.icon){width:calc(30px * var(--ui-scale));height:calc(30px * var(--ui-scale))}.status-mark.success{color:var(--ok);background:var(--ok-soft)}.status-mark.attention{color:var(--warn);background:var(--warn-soft)}
  .update-panel { display:grid;gap:var(--sp-7);padding:var(--sp-10);background:var(--control-surface);border:1px solid var(--control-border);border-radius:var(--r-lg);min-width:0;box-shadow:var(--shadow-control); }
  header { display:flex;justify-content:space-between;align-items:start;gap:var(--sp-5);flex-wrap:wrap; }
  h2 { margin:0;font-size:var(--fs-xl);font-weight:550; }
  .badge { font:var(--fs-xs) var(--mono);padding:var(--sp-3) var(--sp-4);color:var(--accent);border:1px solid var(--border);border-radius:var(--r-sm); }
  .versions { display:flex;gap:var(--sp-12);flex-wrap:wrap;margin:0; }
  dt { font-size:var(--fs-xs);color:var(--text-dim);margin-bottom:var(--sp-3); }
  dd { margin:0;font:var(--fs-lg) var(--mono);overflow-wrap:anywhere; }
  p { margin:0;font-size:var(--fs-sm);line-height:1.65;overflow-wrap:anywhere; }
  .help { font-size:var(--fs-sm);line-height:1.6;color:var(--text-dim); }
  .actions,.update-tools { display:flex;align-items:center;gap:var(--sp-5);flex-wrap:wrap; }
  .update-tools { justify-content:space-between;margin-block:var(--sp-8); }
  .steps { display:flex;gap:var(--sp-8);flex-wrap:wrap;padding:0;list-style:none;font-size:var(--fs-xs);color:var(--text-dim); }
  .current { color:var(--accent); }
  progress { width:100%;height:var(--sp-3);accent-color:var(--accent); }
  @container workspace (max-width:1100px){.about-layout{grid-template-columns:minmax(0,1fr)}}
  @media(max-width:900px){.about-layout{grid-template-columns:minmax(0,1fr)}}
  @media(max-width:600px){.update-panel { padding:var(--sp-6); }.actions :global(.btn){flex:1 1 auto;}}
</style>

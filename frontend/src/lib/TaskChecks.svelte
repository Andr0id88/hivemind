<script lang="ts">
  import {feedbackMotion,revealDetails} from './ui/feedback-motion';
  import type { CheckView } from './api/tasks';
  import Button from './ui/Button.svelte';
  import Code from './ui/Code.svelte';
  import Notice from './ui/Notice.svelte';
  import ReadFailure from './ui/ReadFailure.svelte';
  import { keys } from './keys/keys.svelte';
  import OpenFile from './OpenFile.svelte';
  let { checks, error, busy, open, retry, run, cancel, completed='' }: { completed?:string; checks:CheckView|null; error:string; busy:boolean; open:boolean; retry:()=>Promise<void>; run:()=>Promise<void>; cancel:()=>Promise<void> }=$props();
  const active=$derived(busy||checks?.latest?.status==='running');
</script>
<section use:revealDetails use:feedbackMotion={{kind:'completion',key:completed}} class="checks" aria-label="Required task checks">
  {#if error}<ReadFailure what="task check evidence" {error} {retry} retained={!!checks} />{/if}
  {#if checks}
    <h4>Required command</h4><Code text={checks.command} max={120}/>
    <p>Runs in this task's worktree only when you choose Run checks. Commands may change files. A changed task or base needs a new check.</p>
    <p>Configure a repository override in <code>[checks]</code> in your personal config.toml. The default is <code>make test</code>.</p>
    {#if keys.configPath}<OpenFile path={keys.configPath} label="Edit check configuration" />{/if}
    <Notice kind={checks.ready?'info':'warn'}>{checks.reason}</Notice>
    <div class="actions"><Button onclick={run} disabled={!open||active}>Run checks</Button>{#if active}<Button onclick={cancel}>Cancel checks</Button>{/if}<Button onclick={retry}>Refresh evidence</Button></div>
    {#each checks.history??[] as record (record.id)}
      <details open={record.id===checks.latest?.id}>
        <summary>{record.status} · {new Date(record.started).toLocaleString()} · {record.ended ? `exit ${record.exit}` : 'no exit recorded'}</summary>
        <dl><dt>Command</dt><dd>{record.command}</dd><dt>Directory</dt><dd>{record.directory}</dd><dt>Task commit</dt><dd>{record.snapshot.head}</dd><dt>Base commit</dt><dd>{record.snapshot.base}</dd><dt>Files and index fingerprint</dt><dd>{record.snapshot.fingerprint}</dd></dl>
        {#if record.error}<Notice>{record.error}</Notice>{/if}
        {#if record.output}<Code text={record.output} max={360}/>{/if}
        {#if record.truncated}<p>Output was limited to 256 KiB.</p>{/if}
      </details>
    {/each}
  {:else if !error}<p>Reading check evidence…</p>{/if}
</section>
<style>
  .checks{position:relative;min-width:0;display:flex;flex-direction:column;gap:var(--sp-4)}h4{margin:0;font-size:var(--fs-md)}p{margin:0;color:var(--text-dim);font-size:var(--fs-sm);line-height:1.6}.actions{display:flex;flex-wrap:wrap;gap:var(--sp-3)}details{border:1px solid var(--border);border-radius:var(--r-md);padding:var(--sp-4)}summary{cursor:pointer;font-size:var(--fs-sm)}dl{display:grid;grid-template-columns:auto minmax(0,1fr);gap:var(--sp-3);font-size:var(--fs-xs)}dd{margin:0;overflow-wrap:anywhere;color:var(--text-dim)}@media(max-width:650px){dl{grid-template-columns:1fr}}
</style>

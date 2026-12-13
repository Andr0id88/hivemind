<script lang="ts">
  import Select from './ui/Select.svelte';
  import { onMount } from "svelte";
  import { inspectApprovals, type ApprovalInventory, type ApprovalSource } from "./api/approvals";
  import { recentDirs } from "./api/overview";
  import { errText } from "./api/rpc";
  import { nav } from "./nav.svelte";
  import Button from "./ui/Button.svelte";
  import Notice from "./ui/Notice.svelte";
  import ApprovalSourceView from "./ApprovalSource.svelte";
  import ApprovalEditor from "./ApprovalEditor.svelte";
  import {approvalDrafts} from "./approval-drafts.svelte";
  let editing = $state<{scope:string;agent:string;path:string}|null>(null);
  const editableSource=(s:ApprovalSource)=>s.scope!=="managed"&&!s.resolved&&["claude","codex","copilot"].includes(s.format)&&(s.agent!=="copilot"||scope!=="global");
  function edit(s:ApprovalSource){const draft=[...approvalDrafts.values()].find(d=>d.view.source.path===s.path&&d.scope===(s.scope==="global"?"global":scope));editing=draft?{scope:draft.scope,agent:draft.agent,path:draft.path}:{scope:s.scope==="global"?"global":scope,agent:s.agent,path:s.path};}

  let scope = $state("global"), custom = $state(""), agent = $state(""), query = $state("");
  let dirs = $state<string[]>([]), inventory = $state<ApprovalInventory | null>(null);
  let error = $state(""), loading = $state(true), generation = 0;
  const words = $derived(query.toLowerCase().split(/\s+/).filter(Boolean));
  const matches = (s: ApprovalSource) => (!agent || s.agent === agent) && words.every(w =>
    `${s.agent} ${s.path} ${s.scope} ${s.status} ${s.message} ${s.rules.map(r => `${r.pattern} ${r.decision} ${r.project ?? ""} ${r.explanation}`).join(" ")}`.toLowerCase().includes(w));
  const sources = $derived((inventory?.sources ?? []).filter(matches));
  const configured = $derived(sources.filter(s => s.scope !== "managed" && s.status !== "missing"));
  const missing = $derived(sources.filter(s => s.scope !== "managed" && s.status === "missing"));
  const managed = $derived(sources.filter(s => s.scope === "managed"));
  const count = $derived(sources.reduce((n, s) => n + s.rules.length, 0));

  async function load(value = scope) {
    const mine = ++generation;
    scope = value; nav.approvalsScope = value; loading = true; error = ""; inventory = null;
    try { const result = await inspectApprovals(value); if (mine === generation) inventory = result; }
    catch (e) { if (mine === generation) error = errText(e); }
    finally { if (mine === generation) loading = false; }
  }
  onMount(() => {
    void load(nav.approvalsScope);
    let alive = true;
    void recentDirs(500).then(d => { if (alive) dirs = d ?? []; }, () => {});
    return () => { alive = false; generation++; };
  });
</script>

<section class="approvals" aria-labelledby="approvals-heading">
  <div class="heading"><div><h4 id="approvals-heading">Approvals</h4><p>Inspect sources and review supported command-rule edits.</p></div></div>
  {#if approvalDrafts.size}<div class="retained" aria-label="Unapplied approval drafts"><p>{approvalDrafts.size} unapplied approval draft{approvalDrafts.size===1?'':'s'} retained in this window.</p>{#each [...approvalDrafts.values()] as draft}<Button onclick={()=>editing={scope:draft.scope,agent:draft.agent,path:draft.path}}>Resume {draft.agent} draft · {draft.view.source.path}</Button>{/each}</div>{/if}
  <div class="policy"><strong>Configured rules ≠ effective permissions</strong><p>A listed Allow never overrides host or administrator policy. Session flags, sandbox restrictions, trust and hooks can still ask or deny. Hivemind cannot determine a running session’s effective permissions here.</p></div>
  <div class="controls">
    <label>Configuration scope<Select aria-label="Configuration scope" value={scope} onchange={e => void load(e)} options={[{value: "global", label: "Personal files · all saved projects"}, ...(dirs).map(d => ({value: d, label: String(d)})), ...(scope !== "global" && !dirs.includes(scope) ? [{value: scope, label: String(scope)}] : [])]} /></label>
    <label>Agent<Select aria-label="Agent" bind:value={agent} options={[{value: "", label: "All agents"}, {value: "codex", label: "Codex"}, {value: "claude", label: "Claude Code"}, {value: "copilot", label: "Copilot CLI"}, {value: "gemini", label: "Gemini"}, {value: "opencode", label: "opencode"}]} /></label>
    <Button onclick={() => void load()} disabled={loading}>Refresh</Button>
    <Button disabled={loading||!agent||agent==='gemini'||agent==='opencode'||(agent==='copilot'&&scope==='global')} onclick={()=>editing={scope,agent,path:''}}>New rule source</Button>
  </div>
  {#if agent === "gemini"}<p class="muted">Gemini's permissions are changed in agy with /permissions. Hivemind shows its rules here without editing them.</p>{/if}
  {#if agent === "opencode"}<p class="muted">OpenCode permissions are read-only here. Edit opencode.json to change shared or per-agent rules.</p>{/if}
  {#if scope !== "global"}<p class="muted scope-path">Project: <code>{scope}</code></p>{/if}
  <details class="folder"><summary>Choose a project folder</summary><form onsubmit={e => { e.preventDefault(); if (custom.trim()) void load(custom.trim()); }}><label>Absolute project directory<input bind:value={custom} placeholder="/path/to/project" required /></label><Button type="submit">Inspect folder</Button></form></details>
  <label class="search">Filter rules and source files<input bind:value={query} type="search" placeholder="Command, decision or file path…" /></label>
  {#if loading}<p role="status">Reading approval sources…</p>
  {:else if error}<Notice>{error}</Notice><Button onclick={() => void load()}>Try again</Button>
  {:else if inventory}
    <p class="snapshot" role="status">{count} listed {count === 1 ? "rule" : "rules"} in {sources.length} {sources.length === 1 ? "source" : "sources"} · Read {new Date(inventory.checked).toLocaleTimeString()}</p>
    {#if !sources.length}<p>No sources match these filters.</p><Button onclick={() => { query = ""; agent = ""; }}>Clear filters</Button>{/if}
    {#if configured.length}<h5>Configured rules &amp; context</h5>{#each configured as source (`${source.agent}:${source.scope}:${source.path}`)}<ApprovalSourceView {source} onedit={editableSource(source)?()=>edit(source):undefined} />{/each}
    {:else if !query}<p>No readable configuration sources for this selection. This does not mean commands are allowed.</p>{/if}
    {#if missing.length}<details class="missing"><summary>Missing configuration files ({missing.length})</summary><div class="source-list">{#each missing as source (`${source.agent}:${source.scope}:${source.path}`)}<ApprovalSourceView {source} onedit={editableSource(source)?()=>edit(source):undefined} />{/each}</div></details>{/if}
    {#if managed.length}<h5>Host &amp; administrator sources</h5><p class="muted">These are local policy files, not a complete view of enforced permissions. Remote and managed policies may apply even when these files are missing.</p>{#each managed as source (`${source.agent}:${source.scope}:${source.path}`)}<ApprovalSourceView {source} onedit={editableSource(source)?()=>edit(source):undefined} />{/each}{/if}
    <details class="limitations"><summary>Inspection coverage and limitations</summary><ul>{#each inventory.limitations as item}<li>{item}</li>{/each}</ul><p>Codex expressions and unknown formats stay readable as source. Rule lists describe configuration. The editor offers a separate Codex source-snapshot evaluator; it does not run the sample command. Builds and tests execute repository code.</p></details>
  {/if}
</section>
{#if editing}<ApprovalEditor {...editing} onclose={()=>editing=null} onchanged={()=>void load()}/>{/if}

<style>
  .approvals { display: flex; flex-direction: column; gap: var(--sp-6); padding: var(--sp-8) 0; min-width: 0; font-size: var(--fs-sm); line-height: 1.6; overflow-wrap: anywhere; }
  .retained { display:flex;flex-direction:column;gap:var(--sp-4); }.retained :global(button){white-space:normal;overflow-wrap:anywhere;text-align:left;}
  .heading { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: var(--sp-4); }
  h4 { font-size: var(--fs-num); font-weight: 600; margin: 0; }
  h5 { font-size: var(--fs-lg); font-weight: 600; margin: var(--sp-6) 0 0; }
  p { margin: 0; }
  .heading p, .muted, .snapshot { color: var(--text-dim); }
  .scope-path code { font-family: var(--mono); font-size: inherit; white-space: pre-wrap; overflow-wrap: anywhere; }
  .policy { background: var(--bg-hover); padding: var(--sp-6); border-left: var(--sp-1) solid var(--accent); border-radius: var(--r-sm); }
  .policy p { margin-top: var(--sp-3); color: var(--text-dim); }
  .controls { display: grid; grid-template-columns: minmax(0, 1fr) calc(var(--sp-20) * 4) auto auto; align-items: end; gap: var(--sp-4); }
  form { display: flex; flex-wrap: wrap; align-items: end; gap: var(--sp-4); }
  label { display: flex; flex-direction: column; gap: var(--sp-3); min-width: 0; }
  form label { flex: 1 1 60%; }
  input, label :global(.select-control) { min-width: 0; width: 100%; max-width: 100%; }
  summary { cursor: pointer; padding: var(--sp-4) 0; min-height: var(--control-h); }
  summary:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
  .source-list { display: flex; flex-direction: column; gap: var(--sp-6); }
  .limitations { border-top: 1px solid var(--border-soft); color: var(--text-dim); }
  .limitations ul { padding-left: var(--sp-10); margin: var(--sp-4) 0; }
  .limitations li { margin: var(--sp-4) 0; }
  @container (max-width: 600px) {
    .controls { grid-template-columns: minmax(0, 1fr); align-items: stretch; }
    form { flex-direction: column; align-items: stretch; }
    form label { flex: none; }
  }
</style>

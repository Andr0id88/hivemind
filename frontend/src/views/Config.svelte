<script lang="ts">
  import Select from '../lib/ui/Select.svelte';
  import ReadFailure from "../lib/ui/ReadFailure.svelte";
  let dirsError = $state(""), readError = $state("");
  import EmptyState from "../lib/ui/EmptyState.svelte";
  import { onMount } from "svelte";
  import MCP from "./MCP.svelte";
  import KnowledgeLibrary from "./KnowledgeLibrary.svelte";
  import SavedPromptsConfig from "./SavedPromptsConfig.svelte";
  import Skills from "./Skills.svelte";
  import { agentName } from "../lib/agents";
  import { create, diffFiles, instructions, previewCreate, type DiffResult, type IFile, type Matrix } from "../lib/api/config";
  import { recentDirs } from "../lib/api/overview";
  import { errText } from "../lib/api/rpc";
  import { bytes } from "../lib/format";
  import Code from "../lib/ui/Code.svelte";
  import Confirm from "../lib/ui/Confirm.svelte";
  import Corrections from "./Corrections.svelte";
  import OneSource from "./OneSource.svelte";
  import Dot from "../lib/ui/Dot.svelte";
  import Notice from "../lib/ui/Notice.svelte";
  import Placeholder from "../lib/ui/Placeholder.svelte";
  import Page from "../lib/ui/Page.svelte";
  import Panel from "../lib/ui/Panel.svelte";
  import Table from "../lib/ui/Table.svelte";
  import Tabs from "../lib/ui/Tabs.svelte";

  import { nav } from "../lib/nav.svelte";

  let { embedded=false, libraryKind="all" }: {embedded?:boolean;libraryKind?:string}=$props();
  function chooseTool(value:string){if(!value)return;nav.configTab=value;if(embedded&&value!=="library")nav.knowledgeTab=value==="skills"?"skills":value==="prompts"?"prompts":"instructions";}
  let scope = $state("global");
  let custom = $state("");
  let dirs = $state<string[]>([]);
  let m = $state<Matrix | null>(null);
  let error = $state("");

  // What the panel below the table shows: a diff, or a create preview.
  let diff = $state<{ a: IFile; b: IFile; r: DiffResult } | null>(null);
  let pending = $state<{ src: IFile; dst: IFile; text: string } | null>(null);
  let done = $state("");

  async function loadDirs() { try { dirs = await recentDirs(500); dirsError = ""; } catch(e) { dirsError = errText(e); } }
  onMount(() => { void loadDirs(); });

  // Only the answer for the scope still selected is drawn: an older one
  // arriving late would point "Create" at another project's files.
  let seq = 0;
  async function load() {
    const mine = ++seq, want = scope;
    readError = ""; diff = null; pending = null;
    try {
      const r = await instructions(want);
      if (mine === seq) m = r;
    } catch (e) {
      if (mine === seq) { m = null; readError = errText(e); }
    }
  }
  $effect(() => { void scope;if(nav.configTab==="instructions")void load(); });

  const existing = $derived((m?.files ?? []).filter((f) => f.exists));
  function twins(f: IFile) {
    return existing.filter((x) => x !== f && x.hash === f.hash).map((x) => x.name);
  }

  // Agents that already read the source will read a copy of it twice.
  const reads = (f: IFile) => (f.readBy ?? []).filter((a) => !(f.hiddenFor ?? []).includes(a));
  const twice = $derived(
    pending ? reads(pending.dst).filter((a) => reads(pending!.src).includes(a)).map(agentName) : [],
  );
  // Creating Codex's override takes AGENTS.md away from Codex.
  const hides = $derived(
    pending && pending.dst.name.endsWith("AGENTS.override.md")
      ? existing.find((f) => f.name.endsWith("AGENTS.md") && !f.name.endsWith("override.md"))
      : undefined,
  );

  async function showDiff(a: IFile, bPath: string) {
    const b = existing.find((x) => x.path === bPath);
    if (!b) return;
    pending = null; done = "";
    try { diff = { a, b, r: await diffFiles(a.path, b.path) }; } catch (e) { error = errText(e); }
  }

  async function startCreate(dst: IFile, srcPath: string) {
    const src = existing.find((x) => x.path === srcPath);
    if (!src) return;
    diff = null; done = "";
    try { pending = { src, dst, text: await previewCreate(src.path, dst.path) }; } catch (e) { error = errText(e); }
  }

  async function confirmCreate() {
    if (!pending) return;
    try {
      await create(pending.src.path, pending.dst.path, pending.text);
      done = `Created ${pending.dst.path}`;
      pending = null;
      await load();
    } catch (e) { error = errText(e); }
  }
</script>

<Page {embedded} compactHeader={nav.configTab === "library"} title="Library" sub="Instructions, skills and shared configuration. Read, edit and review synchronization." help="The Library edits your existing text files and shared instruction source. Enable sync for reviewed targets; edits in an agent copy wait for your review. Other tabs provide detailed instruction and integration tools.">
  {#snippet actions()}
    <div class="config-tools">
      {#if !embedded}<Tabs label="Library sections" bind:value={nav.configTab} items={[{ id: "library", label: "Library" }, { id: "mcp", label: "Connections" }, { id: "prompts", label: "Saved prompts" }]} />{/if}
      <Select aria-label="Knowledge tools" value={nav.configTab} onchange={chooseTool} options={[{value:"library",label:libraryKind==="skills"?"Skills library":"Shared library & sync"}, {value:"instructions",label:"Instruction matrix"}, {value:"source",label:"Source diagnostics"}, {value:"rules",label:"Rules from corrections"}, {value:"skills",label:"Skill copies"}, {value:"mcp",label:"Connections & MCP servers"}, {value:"prompts",label:"Saved prompts"}]} />
    </div>
  {/snippet}

  {#if dirsError}<ReadFailure what="Library project choices" error={dirsError} retry={loadDirs} retained={dirs.length>0} />{/if}
  {#if nav.configTab === "library"}
    <KnowledgeLibrary {dirs} initialKind={libraryKind} />
  {:else if nav.configTab === "mcp"}
    <MCP />
  {:else if nav.configTab === "rules"}
    <Corrections />
  {:else if nav.configTab === "source"}
    <OneSource {dirs} />
  {:else if nav.configTab === "skills"}
    <Skills />
  {:else if nav.configTab === "prompts"}
    <SavedPromptsConfig />
  {:else}
    <div class="scope">
      <label>Scope
        <Select aria-label="Scope" bind:value={scope} options={[{value: "global", label: "Global (every project)"}, ...(dirs).map(d => ({value: d, label: String(d)})), ...(custom && !dirs.includes(custom) ? [{value: custom, label: String(custom)}] : [])]} />
      </label>
      <form onsubmit={(e) => { e.preventDefault(); if (custom) scope = custom; }}>
        <input bind:value={custom} placeholder="or any directory…" spellcheck="false" />
      </form>
    </div>

    {#if error}<Notice>{error}</Notice>{/if}
    {#if readError}<ReadFailure what="instruction files" error={readError} retry={load} />{/if}
    {#if done}<Notice kind="ok">{done}</Notice>{/if}

    {#if !m && !readError}
      <Placeholder>Reading which instructions each agent gets…</Placeholder>
    {/if}
    {#if m}
      <section class="agents">
        {#each m.agents ?? [] as a (a.agent)}
          <div class="agent" class:none={!(a.reads ?? []).length}>
            <Dot agent={a.agent} />
            <b>{agentName(a.agent)}</b>
            {#if (a.reads ?? []).length}
              reads {(a.reads ?? []).map((f) => f.name).join(" + ")}
            {:else}
              <span class="warn">reads no instructions {m.scope === "global" ? "globally" : "here"}</span>
            {/if}
          </div>
        {/each}
      </section>

      {#if !existing.length}<EmptyState title="No instructions in this scope" description="The file list shows where each agent looks. Create an instructions file in your editor, then return to compare and sync it." action="New terminal" command="terminal.new" onaction={() => (nav.newTerminal = true)} />{/if}
      <Panel>
        <Table>
          <thead><tr><th>File</th><th>Read by</th><th class="n">Size</th><th></th></tr></thead>
          <tbody>
            {#each m.files ?? [] as f (f.path)}
              <tr class:missing={!f.exists}>
                <td class="mono" title={f.path}>{f.name}
                  {#if f.exists && twins(f).length}<span class="twin">same as {twins(f).join(", ")}</span>{/if}
                </td>
                <td>{#each f.readBy ?? [] as a}{@const hidden = (f.hiddenFor ?? []).includes(a)}<span class="chip" class:hidden title={hidden ? `${agentName(a)} may ignore this file; see the Library comparison for discovery details` : ""}><Dot agent={a} size={6} />{agentName(a)}{#if hidden} (not expected){/if}</span>{/each}</td>
                <td class="n">{f.exists ? bytes(f.size) : "missing"}</td>
                <td class="act">
                  {#if f.exists && existing.length > 1}
                    <Select value="" resetAfterChange onchange={v => { if (v) showDiff(f, v); }} aria-label="Diff {f.name} against" options={[{value: "", label: "Diff against…"}, ...(existing.filter((x) => x !== f)).map(x => ({value: x.path, label: String(x.name)}))]} />
                  {:else if !f.exists && existing.length}
                    <Select value="" resetAfterChange onchange={v => { if (v) startCreate(f, v); }} aria-label="Create {f.name} from" options={[{value: "", label: "Create from…"}, ...(existing).map(x => ({value: x.path, label: String(x.name)}))]} />
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </Table>
      </Panel>

      {#if pending}
        {@const p = pending}
        <Confirm confirm="Create file" onconfirm={confirmCreate} oncancel={() => (pending = null)}>
          {#snippet head()}<h3>Create <span class="mono">{p.dst.path}</span></h3>{/snippet}
          <div class="sub">This exact text will be written to a new file. Nothing existing is touched; if the file appears
            in the meantime, or the source changes, the create is refused.</div>
          {#if hides}
            <Notice kind="warn">⚠ Codex reads AGENTS.override.md <i>instead of</i> {hides.name}: once this exists, Codex stops
              reading {hides.name}. Claude Code and Copilot CLI are unaffected.</Notice>
          {/if}
          {#if twice.length}
            <Notice kind="warn">⚠ {twice.join(" and ")} already {twice.length === 1 ? "reads" : "read"} {p.src.name}, so
              {twice.length === 1 ? "it" : "they"} will read these rules twice, and the two copies can drift apart.
              Only {(p.dst.readBy ?? []).filter((a) => !(p.src.readBy ?? []).includes(a)).map(agentName).join(" and ") || "no other agent"}
              gains anything.</Notice>
          {/if}
          <Code text={p.text} />
        </Confirm>
      {/if}

      {#if diff}
        <Panel>
          {#snippet head()}<h3><span class="mono">{diff!.a.name}</span> → <span class="mono">{diff!.b.name}</span></h3>{/snippet}
          <div class="sub">{diff.r.same ? "Identical." : diff.r.tooLong ? "They differ, but they are too long to show a line diff." : `${diff.r.removed} lines only in ${diff.a.name}, ${diff.r.added} only in ${diff.b.name}.`}</div>
          <Code>{#each diff.r.lines ?? [] as l}<span class="l {l.op === '+' ? 'add' : l.op === '-' ? 'del' : ''}">{l.op === "=" ? " " : l.op} {l.text}
</span>{/each}</Code>
        </Panel>
      {/if}
    {/if}
  {/if}
</Page>

<style>
  .config-tools { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-4); min-width: 0; }
  .config-tools :global(.select-control) { max-width: 100%; }
  .sub { color: var(--text-faint); font-size: var(--fs-sm); max-width: calc(760px * var(--ui-scale)); }
  .scope { display: flex; gap: var(--sp-5); align-items: center; flex-wrap: wrap; }
  .scope label { display: flex; gap: var(--sp-4); align-items: center; color: var(--text-faint); font-size: var(--fs-sm); }
  .scope :global(.select-control) { max-width: calc(460px * var(--ui-scale)); }
  .scope input { width: calc(300px * var(--ui-scale)); }
  .agents { display: flex; gap: var(--sp-5); flex-wrap: wrap; }
  .agent { background: var(--surface-panel); border: 1px solid var(--border-soft); border-radius: var(--r-lg); padding: var(--sp-4) var(--sp-6); font-size: var(--fs-sm);
    color: var(--text-dim); display: flex; gap: var(--sp-3); align-items: center; }
  .agent b { color: var(--text); font-weight: 600; }
  .agent.none { border-color: var(--warn-soft); }
  .warn { color: var(--warn); }
  tbody tr td { vertical-align: middle; }
  tr.missing td { color: var(--text-faint); }
  .act { text-align: right; white-space: nowrap; }
  .twin { margin-left: var(--sp-4); color: var(--ok); font-family: var(--font); font-size: var(--fs-xs); }
  .chip { display: inline-flex; align-items: center; gap: var(--sp-2); margin-right: var(--sp-5); white-space: nowrap; }
  .chip.hidden { text-decoration: line-through; opacity: 0.6; }
  .l { display: block; }
  .add { color: var(--ok); background: var(--ok-soft); }
  .del { color: var(--error); background: var(--error-soft); }
</style>

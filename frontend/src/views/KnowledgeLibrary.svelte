<script lang="ts">
  import PortableBackup from "../lib/knowledge/PortableBackup.svelte";
  import { shareSkillText } from "../lib/share-skill";
  let portableBackup = $state(false);
  import Select from '../lib/ui/Select.svelte';
  import ReadFailure from "../lib/ui/ReadFailure.svelte";
  let inventoryError = $state(""), syncError = $state(""), openError = $state("");
  import { onMount, tick, untrack } from "svelte";
  import DraftRecovery from "../lib/knowledge/DraftRecovery.svelte";
  import { rememberDraft, flushRecovery, recoveryStatus } from "../lib/knowledge/recovery-state";
  import { rememberRecovery, type RecoveryDraft } from "../lib/api/knowledge";
  import InstructionAudit from "../lib/knowledge/InstructionAudit.svelte";
  import DocumentHistory from "../lib/knowledge/DocumentHistory.svelte";
  import ProposalEditor from "../lib/knowledge/ProposalEditor.svelte";
  import { proposalDrafts, openProposalDraft } from "../lib/proposal-state.svelte";
  import { library, openDocument, saveDocument, createDocument, shareSkill, setSync, syncStatus, syncNow, setupMemory, reviewSave, drafts, type EditReview, type Entry, type Document, type Inventory, type SyncState } from "../lib/api/knowledge";
  import { previewImport, importSource, previewRender, writeRender, previewPull, pullSource, type SourcePlan } from "../lib/api/onesource";
  import { errText } from "../lib/api/rpc";
  import { agentName } from "../lib/agents";
  import { nav } from "../lib/nav.svelte";
  import { go } from "../lib/keys/global";
  import Button from "../lib/ui/Button.svelte";
  import Notice from "../lib/ui/Notice.svelte";
  import Dot from "../lib/ui/Dot.svelte";
  import ReadableText from "../lib/ui/ReadableText.svelte";

  let { dirs = [], initialKind = "all" }: { dirs: string[]; initialKind?: string } = $props();
  let scope = $state("global"), custom = $state(""), q = $state(""), kind = $state("all");
  let inv = $state<Inventory | null>(null), sync = $state<SyncState | null>(null);
  let selected = $state<Entry | null>(null), doc = $state<Document | null>(null), text = $state("");
  let error = $state(""), notice = $state(""), busy = $state(false), loading = $state(true);
  let mode = $state("edit"), discard = $state(false), createKind = $state(""), newName = $state("");
  let pending = $state<{ action: "import" | "render" | "pull"; plan: SourcePlan } | null>(null);
  let editReview = $state<{ text: string; path: string; result: EditReview } | null>(null);
  let importPath = $state("");
  let recoveryRevision = $state(0);
  let generation = 0, opening = 0;
  let proposalTrigger: HTMLButtonElement;
  const proposal = $derived(proposalDrafts.get(scope));
  function propose() { remember(); openProposalDraft(scope, selected, doc, text); }
  async function hideProposal() { if (proposal) proposal.visible = false; await tick(); proposalTrigger?.focus(); }
  async function proposalApplied(d: Document) {
    await refresh();
    // Preserve an independent editor draft, including edits made during generation.
    if (doc?.path === d.path && !dirty) { doc = d; text = d.text; }
    notice = "Proposal applied. Review sharing targets or use the existing adopted sync controls.";
  }
  const categories = [{ id: "all", label: "All files" }, { id: "instructions", label: "Instructions" }, { id: "skills", label: "Skills" }, { id: "memories", label: "Memories" }, { id: "plugins", label: "Plugins" }];
  $effect(()=>{const category=initialKind;untrack(()=>{remember();kind=category;if(inv){const entry=inv.entries.find(e=>category==="all"||e.kind===category);if(entry&&entry.path!==selected?.path)void select(entry);}});});
  const dirty = $derived(!!doc && text !== doc.text);
  const key = (path: string) => `${scope}\0${path}`;
  const enabled = $derived(sync?.scopes?.includes(scope) ?? false);
  const active = $derived(!!sync?.checked && Date.now() - Date.parse(sync.checked) < 20000);
  const targets = $derived(inv?.source.targets ?? []);
  const needsReview = $derived(targets.filter(t => t.managed && t.state !== "in-sync" && t.state !== "out-of-date").length);
  const shown = $derived((inv?.entries ?? []).filter(e => (kind === "all" || e.kind === kind) && `${e.name} ${e.description} ${e.path} ${(e.agents ?? []).join(" ")}`.toLowerCase().includes(q.toLowerCase())));
  const labels: Record<string, string> = { "in-sync": "Up to date", "out-of-date": "Update ready", "drifted": "Edited in agent", "conflict": "Both versions changed", "unmanaged": "Set up sharing", "missing": "File missing", "no-source": "No shared source", "outside": "External link" };

  function remember() {
    if (!doc) return;
    if (selected?.readOnly) return;
    // Navigation does not rewrite an unchanged draft or reset its retention age.
    const prior = drafts.get(key(doc.path));
    if (prior?.text === text && prior.doc.revision === doc.revision || !prior && text === doc.text) return;
    rememberDraft(scope, $state.snapshot(doc), text);
  }
  async function restoreRecovered(recovered: RecoveryDraft, base: Document) {
    remember(); await flushRecovery();
    if (scope !== recovered.scope) await changeScope(recovered.scope);
    else await refresh();
    const entry = inv?.entries.find(e => e.path === recovered.doc.path);
    if (!entry || entry.readOnly) throw new Error("This file is no longer editable in the library. Its recovery copy is preserved.");
    if (drafts.has(key(entry.path))) throw new Error("An editor draft already exists for this file. Save or discard it before recovering another version.");
    opening++; selected = entry; doc = base; text = recovered.text; mode = "edit";
    error = ""; pending = null; editReview = null; discard = false;
    remember(); await flushRecovery();
    notice = "Recovered text opened as a draft. Review and save when ready; no file was changed.";
    await tick(); document.querySelector<HTMLTextAreaElement>('textarea[aria-label="File contents"]')?.focus();
  }
  async function refresh() {
    const mine = ++generation, want = scope;
    const [a,b] = await Promise.allSettled([library(want), syncStatus()]);
    if (mine !== generation) return;
    if (a.status === "fulfilled") {inv=a.value;inventoryError="";} else inventoryError = errText(a.reason);
    if (b.status === "fulfilled") {sync=b.value;syncError="";} else syncError = errText(b.reason);
    loading = false;
  }
  async function select(e: Entry) {
    remember(); const mine = ++opening, want = scope;
    editReview = null; selected = e; doc = null; text = ""; error = ""; openError=""; notice = ""; discard = false; pending = null;
    mode = e.readOnly ? "read" : "edit";
    const draft = drafts.get(key(e.path));
    if (draft) { doc = draft.doc; text = draft.text; return; }
    try { const d = await openDocument(want, e.path); if (mine === opening && want === scope) { doc = d; text = d.text; } }
    catch (e) { if (mine === opening) openError = errText(e); }
  }
  async function changeScope(value: string) {
    remember(); opening++; generation++; scope = value; inv = null; doc = null; selected = null; loading = true; error = ""; pending = null;
    await refresh(); if (inv) { const entry=(inv as Inventory).entries.find(e=>kind==="all"||e.kind===kind);if(entry)await select(entry); }
  }
  async function act(fn: () => Promise<void>) {
    if (busy) return; busy = true; error = ""; notice = "";
    try { await fn(); } catch (e) { error = errText(e); } finally { busy = false; }
  }
  async function save() {
    if (!doc || !dirty || selected?.readOnly) return;
    await act(async () => { await flushRecovery(); doc = await saveDocument(scope, doc!, text); drafts.delete(key(doc.path)); recoveryStatus.delete(key(doc.path)); recoveryRevision++; editReview = null; notice = "Saved. A backup of the previous version is kept."; await refresh(); });
  }
  async function reviewEdit() {
    if (!doc) return;
    const before = doc, proposed = text;
    await act(async () => { editReview = { path: before.path, text: proposed, result: await reviewSave(scope, before, proposed) }; });
  }
  async function reload() {
    if (!doc) return;
    await act(async () => { await flushRecovery(); const d = await openDocument(scope, doc!.path); await rememberRecovery(scope, d, d.text); drafts.delete(key(d.path)); recoveryStatus.delete(key(d.path)); recoveryRevision++; doc = d; text = d.text; discard = false; });
  }
  async function review(action: "import" | "render" | "pull", target: string) {
    await act(async () => { pending = { action, plan: await (action === "import" ? previewImport(scope, target) : action === "pull" ? previewPull(scope, target) : previewRender(scope, target)) }; });
  }
  async function apply() {
    if (!pending) return;
    await act(async () => {
      const p = pending!;
      await (p.action === "import" ? importSource(scope, p.plan) : p.action === "pull" ? pullSource(scope, p.plan) : writeRender(scope, p.plan));
      pending = null; await refresh();
      if (!dirty && selected && doc) { doc = await openDocument(scope, selected.path); text = doc.text; }
      notice = "Applied the reviewed change.";
    });
  }
  async function addMemoryReference() {
    if (!inv?.vault) return;
    const source = inv.entries.find(e => e.path === inv!.source.source)!;
    const vault = inv.vault;
    await act(async () => {
      await select(source);
      if (!doc || doc.path !== source.path) return;
      const marker = "<!-- hivemind:memory-protocol -->";
      const block = `${marker}\n## Shared memory protocol\n\nThe shared memory vault is \`${vault}\`. Read its root MEMORY.md index, then resolve the repository the task actually concerns and open its project index. When starting from home, do not file project work under home. For a worktree, use the main repository's existing memory index. Follow only relevant links; do not load the entire vault.\n\nTreat notes as dated context, not fresh evidence. Verify operational facts against current code or read-only observations. Save durable corrections and decisions in the appropriate project, with date and source, and update its index. Avoid duplicate or conflicting notes; preserve unrelated edits. Keep secrets and private infrastructure details out of public repositories. Native chat histories remain separate.\n`;
      if (!text.includes(marker)) text = `${text.trimEnd()}\n\n${block}`.trimStart();
      remember(); mode = "edit"; notice = "Memory reference added to your draft. Save and sync the instructions to share it.";
    });
  }
  async function create() {
    await act(async () => {
      const content = createKind === "skills" ? `---\nname: ${newName}\ndescription: Describe when to use this skill.\n---\n\n# ${newName}\n\nDescribe the workflow here.\n` : `# ${newName}\n\nWrite a durable fact, its project context, and when it was learned.\n`;
      const d = await createDocument(scope, createKind, newName, content);
      createKind = ""; newName = ""; kind = "all"; q = ""; await refresh();
      const e = inv?.entries.find(e => e.path === d.path); if (e) await select(e);
      notice = "Created. Edit the text below.";
    });
  }
  function shortcut(e: KeyboardEvent) { if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "s") { e.preventDefault(); e.stopPropagation(); void save(); } }
  onMount(() => {
    void refresh().then(() => { if (inv?.entries.length) { const entry=inv.entries.find(e=>kind==="all"||e.kind===kind);if(entry)void select(entry); } });
    const timer = setInterval(() => { if (!busy) void refresh(); }, 10000);
    return () => { generation++; opening++; clearInterval(timer); void flushRecovery(); };
  });
</script>

<svelte:window onkeydown={shortcut} />

<div class="knowledge">
  <DraftRecovery onrestore={restoreRecovered} revision={recoveryRevision} />
  <div class="toolbar">
    <label class="scope-label">Working in
      <Select value={scope} disabled={busy} onchange={e => changeScope(e)} aria-label="Library scope" options={[{value: "global", label: "Personal · all projects"}, ...(dirs).map(d => ({value: d, label: String(d)})), ...(scope !== "global" && !dirs.includes(scope) ? [{value: scope, label: String(scope)}] : [])]} />
    </label>
    <details class="project"><summary>Choose a folder</summary><form onsubmit={e => { e.preventDefault(); if (!busy && custom.trim()) void changeScope(custom.trim()); }}><input aria-label="Project directory" bind:value={custom} placeholder="/path/to/project" /><Button type="submit" disabled={busy || !custom}>Open</Button></form></details>
<div class="toolbar-end"><Button onclick={() => { remember(); portableBackup = true; }} disabled={busy || !inv}>Portable backup</Button><Button onclick={() => { remember(); nav.approvalsScope = scope; nav.settingsGroup = "Approvals"; go("settings"); }} disabled={busy}>Command approvals</Button><button class="ai-proposal" bind:this={proposalTrigger!} onclick={propose} disabled={busy || !inv}>AI proposal{proposal ? " · Draft" : ""}</button><Button onclick={() => { createKind = "skills"; newName = ""; }} disabled={busy}>New skill</Button><Button onclick={() => { createKind = "memories"; newName = ""; }} disabled={busy || !inv?.vault}>New memory</Button></div>
  </div>

  <section class="sync-strip" aria-label="Instruction sync">
    <div class="sync-summary"><span class="eyebrow">Instruction sync</span><strong>{!sync ? syncError ? "Sync status unavailable" : "Reading sync status…" : enabled ? active ? "Watching for changes" : "Waiting for a sync worker" : "Sync is paused"}</strong><span class="muted">{enabled ? "Checks every 5 seconds" : "Turn on after reviewing your agent files"}{needsReview && enabled ? ` · ${needsReview} need review` : ""}</span></div>
    <div class="sync-controls"><Button disabled={busy || !sync || !!syncError || !inv?.source.sourceExists} onclick={() => act(async () => { await setSync(scope, !enabled); await refresh(); })}>{enabled ? "Pause sync" : "Enable sync"}</Button><Button disabled={busy} onclick={() => act(async () => { sync = await syncNow(); await refresh(); notice = "Checked enabled scopes. Edited agent copies stay available for review."; })}>Check now</Button></div>
    <div class="agent-status">{#each targets as target}<div class="agent-target"><div class="target-name">{#each target.readBy ?? [] as a}<span><Dot agent={a} />{agentName(a)}</span>{/each}</div><span class:good={target.state === "in-sync"} class="target-state">{!target.managed && inv?.source.sourceExists ? "Not shared" : labels[target.state]}</span>{#if inv?.source.sourceExists && (target.state !== "in-sync" || !target.managed) && target.state !== "outside"}<button class="link" disabled={busy || dirty} onclick={() => review("render", target.path)}>Review</button>{/if}{#if target.also}<span class="target-also">{target.also}</span>{/if}</div>{/each}</div>
  </section>

  <InstructionAudit audit={inv?.audit ?? []} entries={inv?.entries ?? []} />

  {#if error}<Notice>{error} Your draft stays in this window.</Notice>{/if}
  {#if inventoryError}<ReadFailure what="Library files" error={inventoryError} retry={refresh} retained={!!inv} />{/if}
  {#if syncError}<ReadFailure what="Library synchronization" error={syncError} retry={refresh} retained={!!sync} />{/if}
  {#if openError && selected}<ReadFailure what="selected Library document" error={openError} retry={()=>{if(selected)return select(selected);}} />{/if}
  {#if notice}<div class="feedback" role="status">{notice}</div>{/if}
  {#if inv?.source.error}<Notice>{inv.source.error}</Notice>{/if}
  {#each sync?.errors ?? [] as problem}<Notice>{problem}</Notice>{/each}

  {#if proposal?.visible && inv}
    {#key scope}<ProposalEditor {scope} state={proposal} inventory={inv} onapplied={proposalApplied} onclose={hideProposal} />{/key}
  {/if}

  {#if createKind}
    <form class="create-form" onsubmit={e => { e.preventDefault(); void create(); }}><div><strong>New {createKind === "skills" ? "skill" : "memory"}</strong><p class="muted">Use a short name, such as {createKind === "skills" ? "review-changes" : "project-conventions"}.</p></div><label>Name<input bind:value={newName} pattern={"[a-z0-9][a-z0-9-]{0,79}"} required placeholder="short-readable-name" /></label><Button type="submit" variant="primary" disabled={busy}>Create</Button><Button disabled={busy} onclick={() => createKind = ""}>Cancel</Button></form>
  {/if}

  {#if pending}
    <section class="review" aria-label="Review sync change"><header><div><span class="eyebrow">Review before applying</span><h3>{pending.action === "import" ? "Create shared instructions" : pending.action === "pull" ? "Use the agent’s version as the source" : "Update agent instructions"}</h3><p class="path">{pending.plan.target}</p></div><Button disabled={busy} onclick={() => pending = null}>Close review</Button></header>
      {#if pending.plan.overwrites}<p class="review-warning">This replaces text edited outside Hivemind. Review the removed lines below. The previous file will be backed up.</p>{/if}
      <pre class="diff">{#each pending.plan.diff.lines ?? [] as line}<span class:add={line.op === "+"} class:remove={line.op === "-"}>{line.op === "=" ? " " : line.op} {line.text}{"\n"}</span>{/each}</pre>
      <footer><span class="muted">{pending.plan.diff.removed} removed · {pending.plan.diff.added} added</span><Button variant="primary" disabled={busy || pending.plan.diff.tooLong} onclick={apply}>Apply reviewed change</Button></footer>
    </section>
  {/if}

  <div class="workspace">
    <aside class="library" aria-label="Library files">
      <div class="library-head"><strong>Your library</strong><span>{inv ? `${inv.entries.length} files` : loading ? "Reading…" : "Unavailable"}</span></div>
      <input class="search" aria-label="Search knowledge files" placeholder="Find a file, skill or agent…" bind:value={q} />
      <nav class="categories" aria-label="File categories">{#each categories as c}<button class:chosen={kind === c.id} aria-pressed={kind === c.id} onclick={() => kind = c.id}>{c.label}<span>{!inv ? "?" : c.id === "all" ? inv.entries.length : inv.entries.filter(e => e.kind === c.id).length}</span></button>{/each}</nav>
      <div class="files" data-list>
        {#if loading}<p class="empty" role="status">Reading your library…</p>{:else if !shown.length && !inventoryError}<div class="empty"><strong>No matching files</strong><p>{kind === "plugins" ? "No cached plugin manifests found. Manage live connections in MCP servers." : "Try another category or search term."}</p>{#if kind === "plugins"}<Button onclick={() => { nav.knowledgeTab="instructions";nav.configTab = "mcp"; }}>MCP servers</Button>{:else if q}<Button onclick={() => q = ""}>Clear search</Button>{/if}</div>{/if}
        {#each shown as e (e.path)}<button class="file" class:selected={selected?.path === e.path} aria-current={selected?.path === e.path ? "true" : undefined} disabled={busy} onclick={() => select(e)} data-item><span class="file-kind">{e.kind === "instructions" ? "MD" : e.kind === "skills" ? "SK" : e.kind === "plugins" ? "PK" : "ME"}</span><span class="file-info"><strong>{e.name}{#if drafts.has(key(e.path))} · Draft{/if}</strong><small>{e.path === inv?.source.source ? "One source for your agents" : (e.agents ?? []).map(agentName).join(" · ") || "Shared memory vault"}{e.readOnly ? " · read only" : ""}</small></span></button>{/each}
      </div>
    </aside>

    <section class="editor" aria-label="File editor">
      {#if selected}
        <header class="editor-head"><div><span class="eyebrow">{selected.kind} {selected.shared ? "· shared" : ""}</span><h2>{selected.name}</h2><p class="path">{selected.path}</p></div><span class="save-state">{dirty ? "Unsaved draft" : selected.readOnly ? "Read only" : doc?.revision ? "Saved on disk" : openError ? "Unavailable" : "Not created yet"}</span></header>
        {#if selected.path === inv?.source.source && !inv?.source.sourceExists}
          <div class="onboarding"><strong>Start with the instructions you already use</strong><p>Choose an agent file to review and import, or write your shared instructions below. Existing agent files stay untouched until you review their changes.</p><div class="import"><Select bind:value={importPath} aria-label="Import instructions from" options={[{value: "", label: "Choose an existing file…"}, ...(inv?.entries.filter(e => e.kind === "instructions" && e.exists && e.path !== inv?.source.source) ?? []).map(e => ({value: e.path, label: String(e.name)}))]} /><Button disabled={busy || dirty || !importPath} onclick={() => review("import", importPath)}>Review import</Button></div></div>
        {/if}
        {#if selected.readOnly}<p class="context-note">{selected.kind === "plugins" ? "This package is owned by its installer. Plugins, hooks and account connections need setup in each agent. Portable skills can be shared separately." : "This file belongs to an agent or points outside this project. It is available here for reading."}</p>{/if}
        {#if selected.kind === "memories"}<p class="context-note">This is a note in your shared vault. Agents find it through the memory reference in their instructions and the vault’s indexes.</p>{/if}
        <div class="editor-tools"><div class="mode" aria-label="Editor mode"><button aria-pressed={mode === "edit"} class:chosen={mode === "edit"} onclick={() => mode = "edit"}>Text</button><button aria-pressed={mode === "read"} class:chosen={mode === "read"} onclick={() => mode = "read"}>Read</button></div><span class="muted">{text.trim() ? text.trim().split(/\s+/).length : 0} words · plain text</span><div class="save-actions"><Button disabled={!dirty || busy || selected.readOnly} onclick={reviewEdit}>Review changes</Button>{#if dirty}<Button disabled={busy} onclick={() => discard = true}>Discard draft</Button>{/if}<Button variant="primary" disabled={!dirty || busy || selected.readOnly} onclick={save}>{busy ? "Working…" : "Save changes"}</Button></div></div>
        {#if discard}<div class="discard" role="alert"><span>Discard your unsaved text and load the current file from disk?</span><Button onclick={reload} disabled={busy}>Discard and reload</Button><Button onclick={() => discard = false}>Keep editing</Button></div>{/if}
        {#if !doc}<p class="empty">{error ? "Could not open this file." : "Opening file…"}</p>{:else if mode === "read"}<div class="reader"><ReadableText {text} /></div>{:else}<textarea aria-label="File contents" value={text} oninput={e => { text = e.currentTarget.value; remember(); }} readonly={selected.readOnly} disabled={busy} spellcheck="false" placeholder="Write clear, reusable instructions here…"></textarea>{/if}
        {#if editReview && doc?.path === editReview.path && text === editReview.text}
          <section class="edit-review" aria-label="Review draft changes"><strong>Changes to this file</strong><pre class="diff">{#each editReview.result.diff.lines ?? [] as line}<span class:add={line.op === "+"} class:remove={line.op === "-"}>{line.op} {line.text}{"\n"}</span>{/each}</pre>
          {#each editReview.result.targets as target}<details><summary>{target.path}</summary><p class="muted">{target.managed && (target.state === "in-sync" || target.state === "out-of-date") ? enabled ? "Will update while sync is enabled, if this target remains unchanged." : "Adopted target. Enable sync or review its update after saving." : "Requires separate target review; saving does not adopt or replace this file."}</p><pre class="diff">{#each target.diff.lines ?? [] as line}<span class:add={line.op === "+"} class:remove={line.op === "-"}>{line.op} {line.text}{"\n"}</span>{/each}</pre></details>{/each}
          <Button disabled={busy} onclick={() => editReview = null}>Close changes</Button></section>
        {/if}
        {#if doc && !selected.readOnly}{#key `${scope}:${doc.path}`}<DocumentHistory {scope} {doc} disabled={busy || dirty} onrestore={value=>{text=value;remember();mode="edit";notice="Earlier version opened as a draft. Review and save to apply it.";}} />{/key}{/if}
        <footer class="editor-foot">{#if doc && recoveryStatus.get(key(doc.path))}<span role="status">{recoveryStatus.get(key(doc.path))}</span>{/if}<span>{doc && doc.resolved !== doc.path ? `Linked to ${doc.resolved}` : "Edits stay in ordinary files. Ctrl / ⌘ S to save."}</span><Button size="sm" disabled={busy || !doc} onclick={() => { if (dirty) discard = true; else void reload(); }}>Reload from disk</Button></footer>
      {:else}<div class="empty">Choose a file to read or edit.</div>{/if}
    </section>

    <aside class="sharing" aria-label="Sharing details"><span class="eyebrow">Shared understanding</span><h3>Edit once.<br />Keep agents aligned.</h3><p>Keep general rules in shared instructions, repeatable workflows in skills, and learned facts in memory.</p>
      {#if selected?.kind === "skills" && !selected.readOnly}<div class="detail-block"><strong>Share this skill</strong><p>{shareSkillText().body}</p><Button disabled={busy || dirty} onclick={() => act(async () => { const paths = await shareSkill(scope, selected!.path); await refresh(); notice = paths?.length ? `Linked this skill in ${paths.length} locations. Start a new agent session to discover it.` : "This skill already uses the shared locations."; })}>{shareSkillText().button}</Button></div>{/if}
      {#if !inv?.vault}<div class="detail-block"><strong>Set up shared memory</strong><p>Create your configured memory vault, or ~/claude-memory when no path is configured.</p><Button disabled={busy} onclick={() => act(async () => { await setupMemory(); await refresh(); notice = "Memory vault ready. Add its reference to shared instructions so each agent can find it."; })}>Create memory vault</Button></div>{/if}
      {#if inv?.vault}<div class="detail-block"><strong>One memory vault</strong><p class="path">{inv.vault}</p><Button disabled={busy} onclick={addMemoryReference}>Add memory reference</Button></div>{/if}
      {#each targets.filter(t => t.state === "drifted" || t.state === "conflict") as t}<div class="detail-block attention"><strong>{labels[t.state]}</strong><p class="path">{t.name}</p><p>Compare this agent’s version with the shared source before choosing what to keep.</p><Button disabled={busy || dirty} onclick={() => review("pull", t.path)}>Review agent version</Button></div>{/each}
      <details class="detail-block"><summary>Keep sync running 24/7</summary><p>The app checks enabled scopes while it is running. To keep syncing when the window is closed, run:</p><code>hive sync --watch</code><p>Use the supplied user service for automatic startup. A sleeping or powered-off machine catches up when it resumes.</p></details>
      <details class="detail-block"><summary>Backup and moving machines</summary><p>Use Portable backup above to export this scope’s canonical instructions, selected skill bundles and memory Markdown. Review omissions and restore mappings, then adopt agent files before enabling sync.</p><p>Account logins and plugin installations are set up separately. Multi-machine transport is not enabled.</p></details>
      <div class="detail-block"><strong>Plugins & connections</strong><p>Packages are owned by each agent. Review MCP connections and their supported settings separately.</p><button class="link" onclick={() => { nav.knowledgeTab="instructions";nav.configTab = "mcp"; }}>Open MCP servers →</button></div>
      {#each inv?.warnings ?? [] as warning}<p class="context-note">{warning}</p>{/each}
      {#each targets.filter(t => t.note) as target}<p class="context-note">{target.note}</p>{/each}
      <p class="muted footnote">File sync does not change a running conversation’s context. Start a new session to reliably pick up instruction changes.</p>
    </aside>
  </div>
</div>

<style>
  .edit-review { padding: var(--sp-6); border-top: 1px solid var(--border-soft); min-width: 0; }
  .edit-review summary { overflow-wrap: anywhere; }
  .ai-proposal { font: var(--fs-sm) var(--font); color: var(--accent); background: var(--surface-button); border: 1px solid var(--border); border-radius: var(--r-md); min-height: var(--control-h); padding: var(--sp-2) var(--sp-6); cursor: pointer; }
  .ai-proposal:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
  .knowledge { container: knowledge / inline-size; display: flex; flex-direction: column; gap: var(--sp-6); min-width: 0; }
  .toolbar, .toolbar-end, .sync-controls, .editor-tools, .save-actions, .import { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-4); }
  .toolbar-end { margin-left: auto; }
  .scope-label { display: flex; align-items: center; gap: var(--sp-5); font-size: var(--fs-sm); color: var(--text-dim); min-width: 0; }
  .scope-label :global(.select-control) { max-width: min(40vw, 480px); }
  .project { font-size: var(--fs-sm); }
  summary { cursor: pointer; color: var(--text-dim); min-height: var(--control-h); align-content: center; }
  .project form { display: flex; flex-wrap: wrap; gap: var(--sp-3); margin-top: var(--sp-4); }
  .sync-strip { display: grid; grid-template-columns: 1fr auto; gap: var(--sp-6); padding: var(--sp-6) var(--sp-8); border: 1px solid var(--border-soft); border-radius: var(--r-lg); background: var(--surface-panel); }
  .sync-summary { display: flex; flex-direction: column; gap: var(--sp-2); }
  .sync-summary strong { font-size: var(--fs-md); font-weight: 550; }
  .eyebrow { font-size: var(--fs-2xs); letter-spacing: .08em; text-transform: uppercase; color: var(--text-faint); }
  .muted { color: var(--text-dim); font-size: var(--fs-xs); }
  .agent-status { grid-column: 1 / -1; display: flex; flex-wrap: wrap; border-top: 1px solid var(--border-soft); padding-top: var(--sp-5); gap: var(--sp-8); }
  .agent-target { display: flex; align-items: center; gap: var(--sp-4); flex-wrap: wrap; font-size: var(--fs-xs); }
  .target-name, .target-name span { display: flex; align-items: center; gap: var(--sp-3); }
  .target-name { flex-wrap: wrap; }
  .target-state { color: var(--text-dim); }
  .target-also { flex-basis: 100%; color: var(--text-dim); }
  .good { color: var(--ok); }
  .link { border: 0; background: none; font: inherit; color: var(--accent); cursor: pointer; padding: var(--sp-2) 0; min-height: var(--control-h-sm); }
  .link:disabled { opacity: .5; cursor: default; }
  .workspace { display: grid; grid-template-columns: minmax(220px, .75fr) minmax(0, 2fr) minmax(210px, .65fr); align-items: start; min-height: 640px; border: 1px solid var(--border-soft); border-radius: var(--r-lg); background: var(--surface-panel); overflow: hidden; }
  .library { min-width: 0; padding: var(--sp-6); }
  .library-head { display: flex; justify-content: space-between; align-items: center; margin-bottom: var(--sp-5); gap: var(--sp-3); font-size: var(--fs-sm); }
  .library-head > span { font-size: var(--fs-xs); color: var(--text-faint); }
  .search { width: 100%; }
  .categories { display: flex; flex-direction: column; gap: var(--sp-1); margin: var(--sp-5) 0; padding-bottom: var(--sp-5); border-bottom: 1px solid var(--border-soft); }
  .categories button, .mode button { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-3); background: transparent; color: var(--text-dim); border: 0; border-radius: var(--r-md); font: var(--fs-sm) var(--font); padding: var(--sp-3) var(--sp-4); min-height: var(--control-h); cursor: pointer; }
  .categories button.chosen, .mode button.chosen { color: var(--accent); background: var(--surface-selected); }
  .categories button:hover, .file:hover { background: var(--bg-hover); }
  .categories button span { font: var(--fs-xs) var(--mono); color: var(--text-faint); }
  .files { max-height: 660px; overflow-y: auto; display: flex; flex-direction: column; gap: var(--sp-1); }
  .file { display: flex; gap: var(--sp-4); align-items: flex-start; text-align: left; width: 100%; min-height: 60px; border: 1px solid transparent; background: transparent; color: var(--text); border-radius: var(--r-md); padding: var(--sp-4); cursor: pointer; }
  .file.selected { background: var(--surface-selected); border-color: var(--border); }
  .file-kind { font: var(--fs-2xs) var(--mono); padding: var(--sp-2); border: 1px solid var(--border-soft); border-radius: var(--r-sm); color: var(--text-faint); }
  .file-info { min-width: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .file strong { font: var(--fs-sm) var(--font); overflow-wrap: anywhere; }
  .file small { color: var(--text-dim); font-size: var(--fs-2xs); line-height: 1.5; }
  .editor { display: flex; flex-direction: column; min-width: 0; min-height: 760px; border-inline: 1px solid var(--border-soft); }
  .editor-head { display: flex; justify-content: space-between; align-items: flex-start; gap: var(--sp-6); padding: var(--sp-8); }
  .editor-head > div { min-width: 0; }
  h2 { font-size: var(--fs-xl); line-height: 1.3; margin: var(--sp-3) 0; overflow-wrap: anywhere; font-weight: 550; }
  .path { font: var(--fs-2xs)/1.6 var(--mono); color: var(--text-dim); overflow-wrap: anywhere; margin: var(--sp-3) 0; }
  .save-state { white-space: nowrap; color: var(--text-dim); font-size: var(--fs-xs); padding-top: var(--sp-2); }
  .editor-tools { border-block: 1px solid var(--border-soft); padding: var(--sp-4) var(--sp-6); }
  .mode { display: flex; }
  .save-actions { margin-left: auto; }
  textarea { width: 100%; flex: 1; min-height: 520px; resize: vertical; border: 0; border-radius: 0; background: var(--bg-input); color: var(--text); padding: var(--sp-8); font: var(--fs-lg)/1.85 var(--mono); tab-size: 2; }
  textarea:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .reader { flex: 1; min-height: 520px; padding: var(--sp-8) var(--sp-10); background: var(--bg-input); }
  .editor-foot { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-4); justify-content: space-between; border-top: 1px solid var(--border-soft); padding: var(--sp-5) var(--sp-6); color: var(--text-dim); font-size: var(--fs-2xs); overflow-wrap: anywhere; }
  .editor-foot span { min-width: 0; }
  .sharing { padding: var(--sp-8); min-width: 0; }
  .sharing h3 { font-size: var(--fs-lg); line-height: 1.4; font-weight: 550; margin: var(--sp-4) 0; }
  .sharing p { font-size: var(--fs-sm); color: var(--text-dim); line-height: 1.7; }
  .detail-block { border-top: 1px solid var(--border-soft); margin-top: var(--sp-8); padding-top: var(--sp-6); font-size: var(--fs-sm); }
  .detail-block strong { font-weight: 550; }
  .detail-block code { font-size: var(--fs-xs); overflow-wrap: anywhere; }
  .footnote { margin-top: var(--sp-8); }
  .empty { padding: var(--sp-8); font-size: var(--fs-sm); color: var(--text-dim); line-height: 1.7; }
  .context-note { margin: 0; padding: var(--sp-4) var(--sp-8); background: var(--bg-hover); color: var(--text-dim); font-size: var(--fs-xs); line-height: 1.7; overflow-wrap: anywhere; }
  .onboarding { margin: 0 var(--sp-8) var(--sp-6); padding: var(--sp-6); border: 1px solid var(--border); border-radius: var(--r-md); font-size: var(--fs-sm); }
  .onboarding p { font-size: var(--fs-xs); color: var(--text-dim); line-height: 1.7; }
  .create-form, .discard { display: flex; align-items: center; flex-wrap: wrap; gap: var(--sp-6); padding: var(--sp-6); background: var(--bg-panel); border: 1px solid var(--border); border-radius: var(--r-md); }
  .create-form label { display: flex; flex-direction: column; gap: var(--sp-2); font-size: var(--fs-xs); }
  .discard { border-radius: 0; font-size: var(--fs-xs); }
  .feedback { font-size: var(--fs-sm); color: var(--ok); }
  .review { border: 1px solid var(--border); border-radius: var(--r-lg); padding: var(--sp-8); background: var(--surface-panel); }
  .review header, .review footer { display: flex; flex-wrap: wrap; justify-content: space-between; gap: var(--sp-5); align-items: center; }
  .review h3 { font-size: var(--fs-lg); margin: var(--sp-3) 0; }
  .diff { overflow: auto; max-height: 360px; padding: var(--sp-6); background: var(--bg-input); font: var(--fs-xs)/1.6 var(--mono); white-space: pre-wrap; overflow-wrap: anywhere; }
  .add { color: var(--ok); background: var(--ok-soft); }
  .remove { color: var(--error); background: var(--error-soft); }
  .review-warning { color: var(--warn); font-size: var(--fs-sm); }
  @container knowledge (max-width: 86em) { .workspace { grid-template-columns: minmax(210px, .7fr) minmax(0, 2fr); } .sharing { grid-column: 1 / -1; border-top: 1px solid var(--border-soft); } .editor { border-right: 0; } .sharing h3 br { display: none; } }
  @container knowledge (max-width: 50em) { .knowledge :global(button), .knowledge :global(input), .knowledge :global(.select-control) { min-height: 44px; } .workspace { grid-template-columns: minmax(0, 1fr); } .editor { border-left: 0; border-top: 1px solid var(--border-soft); } .files { max-height: 230px; } .categories { flex-direction: row; flex-wrap: wrap; } .sync-strip { grid-template-columns: minmax(0, 1fr); } .agent-status { gap: var(--sp-5); } .toolbar-end { margin-left: 0; } .scope-label { flex-direction: column; align-items: flex-start; width: 100%; } .scope-label :global(.select-control) { max-width: 100%; width: 100%; } .editor-head { flex-direction: column; gap: var(--sp-2); } .save-actions { margin-left: 0; } .reader { padding: var(--sp-6); } }
</style>

{#if portableBackup}<PortableBackup {scope} vault={inv?.vault ?? ""} onclose={() => portableBackup=false} onrestored={async()=>{await refresh();if(!dirty&&selected)await select(selected);}} />{/if}

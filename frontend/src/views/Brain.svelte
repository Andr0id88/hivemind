<script lang="ts">
  import Select from '../lib/ui/Select.svelte';
  import ReadFailure from "../lib/ui/ReadFailure.svelte";
  let readErrors = $state<Record<string,string>>({}), retryNotes = $state(0), notePath = $state("");
  import OpenFile from "../lib/OpenFile.svelte";
  import FileReferences from "../lib/FileReferences.svelte";
  import EmptyState from "../lib/ui/EmptyState.svelte";
  // The vault the agents share: its notes, what makes it worse, what each
  // agent reads of it, and notes the other agents' sessions suggest.
  import { untrack, tick } from "svelte";
  import { droppedLine } from "../lib/dropreasons";
  import { Events } from "@wailsio/runtime";
  import { agentName } from "../lib/agents";
  import { acceptNote, brainFor, brainHealth, brainStatus, candidates, dismissCandidate, getNote, previewNote, searchNotes,
    sweepCandidates, sweepDismiss, sweepFailures, sweepLog, sweepRetry, sweepStatus, undoAccept, wrote,
    type BrainStatus, type Candidate, type Gets, type NoteDetail, type NoteView, type Plan, type Problem,
    type SweepCandidate, type SweepLog, type SweepStatus, type SweptSession } from "../lib/api/brain";
  import SweepCard from "../lib/SweepCard.svelte";
  import SweepLogList from "../lib/SweepLog.svelte";
  import { settings } from "../lib/settings.svelte";
  import { recentDirs } from "../lib/api/overview";
  import { errText } from "../lib/api/rpc";
  import { asOf, tail } from "../lib/format";
  import { nav, openSession } from "../lib/nav.svelte";
  import Badge from "../lib/ui/Badge.svelte";
  import Button from "../lib/ui/Button.svelte";
  import Code from "../lib/ui/Code.svelte";
  import Confirm from "../lib/ui/Confirm.svelte";
  import Dot from "../lib/ui/Dot.svelte";
  import Notice from "../lib/ui/Notice.svelte";
  import Page from "../lib/ui/Page.svelte";
  import Panel from "../lib/ui/Panel.svelte";
  import Placeholder from "../lib/ui/Placeholder.svelte";
  import Tabs from "../lib/ui/Tabs.svelte";
  import AgentIcon from "../lib/ui/AgentIcon.svelte";
  import MemoryCore from "../lib/MemoryCore.svelte";

  let { now, embedded=false, active=true }: { now: number;embedded?:boolean;active?:boolean } = $props();

  let tab = $state("home"), learningTab = $state("review"), selectedAgent = $state(""), graphPath = $state("");
  const memoryTabs = [{id:'home',label:'Home'},{id:'notes',label:'Notes'},{id:'health',label:'Health'},{id:'agents',label:'Agent context'},{id:'learn',label:'Learning'}];
  let status = $state<BrainStatus | null>(null);
  let error = $state("");

  // Notes
  let q = $state("");
  let notes = $state<NoteView[] | null>(null);
  let note = $state<NoteDetail | null>(null);
  let seq = 0;
  $effect(() => {
    if (!active) return; const query = q; void retryNotes;
    const mine = ++seq;
    const t = setTimeout(async () => {
      try { const r = (await searchNotes(query, 200)) ?? []; if (mine === seq) { notes = r; delete readErrors.notes; } } catch (e) { if (mine === seq) readErrors.notes = errText(e); }
    }, 150);
    return () => clearTimeout(t);
  });
  // The last note picked wins, whichever answer comes back first.
  let noteSeq = 0;
  let noteHeading: HTMLHeadingElement | undefined = $state(), overview: HTMLElement | undefined = $state();
  async function show(path: string) {
    const mine = ++noteSeq; notePath = path; const fromHome = tab === "home"; tab = "notes";
    const trigger = document.activeElement;
    try { const n = await getNote(path); if (mine === noteSeq) {
      note = n; delete readErrors["selected note"];
      await tick();
      if (mine === noteSeq && tab === 'notes' && (fromHome || (trigger && !trigger.isConnected && document.activeElement === document.body))) noteHeading?.focus();
    } } catch (e) { if (mine === noteSeq) readErrors["selected note"] = errText(e); }
  }
  async function returnToOverview() {
    const path = notePath; tab = 'home'; noteSeq++;
    await tick();
    const previous = [...(overview?.querySelectorAll<HTMLButtonElement>('[data-memory-path]')??[])].find(button=>button.dataset.memoryPath===path);
    (previous??overview)?.focus();
  }
  // The palette opens a note here.
  $effect(() => { if (nav.brainNote) { tab = "notes"; show(nav.brainNote); nav.brainNote = ""; } });

  // Health
  let health = $state<Problem[] | null>(null);
  // Agents
  let dirs = $state<string[]>([]);
  let dir = $state("");
  let gets = $state<Gets[] | null>(null), agentMemorySeq=0;
  const agentContext = $derived(gets?.find(g => g.agent === selectedAgent) ?? gets?.[0]);

  async function loadAgentMemory() { const mine=++agentMemorySeq,d = dir; gets = null; if (!d) return; try { const g = await brainFor(d); if (mine===agentMemorySeq&&d === dir) {gets=g??[];delete readErrors["agent memory"];} } catch(e) {if(mine===agentMemorySeq&&d===dir)readErrors["agent memory"]=errText(e);} }
  $effect(() => { const selectedDirectory=dir; if(active&&tab==='agents')untrack(()=>{void selectedDirectory;void loadAgentMemory();}); });
  // Learn
  let cands = $state<Candidate[] | null>(null);
  let texts = $state<Record<string, string>>({});
  let pending = $state<{ c: Candidate; plan: Plan } | null>(null);
  // The last write, and its commit for Undo ("" when there is none).
  let done = $state<{ msg: string; commit: string; warn?: boolean } | null>(null);
  let busy = $state(false);
  let healthSeq = 0, sweepStatusSeq = 0, sweepReadSeq = 0, candidatesSeq = 0, failuresSeq = 0;
  let loading = { health: false, cands: false, sweep: false }; // not state: a request is under way
  // The sweep: its status, the notes it proposes, the sessions it failed on.
  let sweep = $state<SweepStatus | null>(null);
  let swept = $state<SweepCandidate[] | null>(null); // open: proposed for a manual accept (a vault without git)
  let slog = $state<SweepLog | null>(null); // what the sweep wrote on its own
  let recentLearning = $state<SweepLog | null>(null), recentLearningSeq = 0;
  let failures = $state<SweptSession[] | null>(null);

  let showLow = $state<Record<string, boolean>>({});

  async function loadStatus() { try { status = await brainStatus(); delete readErrors.status; } catch(e) { readErrors.status = errText(e); } }
  async function loadDirs() { try { const d = await recentDirs(200); const mapped = status?.mappings?.find(m=>m.project)?.project; dirs = mapped && !d.includes(mapped) ? [mapped,...d] : d; if (!dir) dir = mapped ?? d[0] ?? ""; delete readErrors.projects; } catch(e) {readErrors.projects=errText(e);} }
  $effect(() => { if (active) untrack(() => { void loadStatus().then(loadDirs); }); });
  $effect(() => { if (active && tab === 'home') untrack(refreshOverview); });
  async function loadSweepSummary(){const mine=++sweepStatusSeq;try{const result=await sweepStatus();if(mine===sweepStatusSeq){sweep=result;delete readErrors["learning status"];}}catch(e){if(mine===sweepStatusSeq)readErrors["learning status"]=errText(e);}}
  function refreshOverview() { void loadSweepSummary(); void loadHealth(); void loadRecentLearning(); }
  async function loadRecentLearning() {
    const mine = ++recentLearningSeq;
    try { const log = await sweepLog(); if (mine === recentLearningSeq) { recentLearning = log; delete readErrors['recent learning']; } }
    catch (e) { if (mine === recentLearningSeq) readErrors['recent learning'] = errText(e); }
  }
  async function retryMemory(what: string) {
    switch(what) {
      case 'notes': retryNotes++; break;
      case 'selected note': await show(notePath); break;
      case 'status': await loadStatus(); break;
      case 'projects': await loadDirs(); break;
      case 'agent memory': await loadAgentMemory(); break;
      case 'health': await loadHealth(); break;
      case 'learning candidates': await loadCands(); break;
      case 'sweep': await loadSweep(); break;
      case 'learning status': await loadSweepSummary(); break;
      case 'recent learning': await loadRecentLearning(); break;
      case 'sweep failures': await loadFailures(); break;
    }
  }
  function loadHealth() {
    const mine = ++healthSeq; loading.health = true;
    return brainHealth().then((h) => {if(mine===healthSeq){health=h??[];delete readErrors.health;}}, (e) => {if(mine===healthSeq)readErrors.health = errText(e);}).finally(() => {if(mine===healthSeq)loading.health = false;});
  }
  function loadCands() {
    const mine=++candidatesSeq;loading.cands = true;
    return candidates().then((c) => {
      if(mine!==candidatesSeq)return;
      delete readErrors["learning candidates"];
      cands = c ?? [];
      // A note being edited keeps its edit.
      for (const x of cands) if (!(x.id in texts)) texts[x.id] = x.text;
    }, (e) => {if(mine===candidatesSeq)readErrors["learning candidates"] = errText(e);}).finally(() => {if(mine===candidatesSeq)loading.cands = false;});
  }
  function loadSweep() {
    const mine = ++sweepReadSeq, statusRead=++sweepStatusSeq;
    loading.sweep = true;
    return Promise.all([sweepStatus(), sweepCandidates(), sweepLog()]).then(([st, cs, lg]) => {
      if(mine!==sweepReadSeq)return;
      if(statusRead===sweepStatusSeq){sweep = st;delete readErrors["learning status"];}
      swept = cs ?? []; slog = lg; delete readErrors.sweep;
    }, e => {if(mine===sweepReadSeq)readErrors.sweep=errText(e);}).finally(()=>{if(mine===sweepReadSeq)loading.sweep=false;});
  }
  function loadFailures() {
    const mine=++failuresSeq;
    return sweepFailures().then(f=>{if(mine===failuresSeq){failures=f??[];delete readErrors["sweep failures"];}}, e=>{if(mine===failuresSeq)readErrors["sweep failures"]=errText(e);});
  }
  // Retaining the panels preserves edits, but a visit must still catch updates
  // that happened while its event subscription was inactive.
  $effect(() => {
    const showing=active,section=tab;
    if(!showing)return;
    untrack(()=>{if(section==='health')void loadHealth();if(section==='learn'){void loadCands();void loadSweep();}});
  });
  // The sweep found or changed something: read it again while Learn shows.
  $effect(() => { if (!active) return; if (tab === "learn") return Events.On("brain:sweep",()=>{void loadSweep();if(learningTab==='failed')void loadFailures();}); if(tab==="home")return Events.On("brain:sweep",()=>{void loadStatus();refreshOverview();retryNotes++;}); });

  $effect(() => { if (active && tab === 'learn' && learningTab === 'failed') untrack(()=>void loadFailures()); });

  // Sessions newest first, each with its candidates; low confidence apart.
  const groups = $derived.by(() => {
    const m = new Map<string, SweepCandidate[]>();
    for (const c of swept ?? []) {
      const k = c.agent + "/" + c.session;
      if (!m.has(k)) m.set(k, []);
      m.get(k)!.push(c);
    }
    return [...m].map(([key, cs]) => ({ key, cs, first: cs[0], high: cs.filter((c) => c.confidence !== "low"), low: cs.filter((c) => c.confidence === "low") }));
  });
  const learned = $derived.by(() => {
    const seen = new Set<string>();
    return [...(recentLearning?.added ?? [])]
      .filter(c => c.state === 'applied' && c.path && !(!c.commit && c.reason?.startsWith('already in ')))
      .sort((a,b) => Date.parse(b.appliedAt) - Date.parse(a.appliedAt))
      .filter(c => { if (seen.has(c.path)) return false; seen.add(c.path); return true; }).slice(0,2);
  });
  const healthSummary = $derived.by(() => {
    const counts = new Map<string,number>();
    for (const p of health ?? []) counts.set(p.kind,(counts.get(p.kind)??0)+1);
    const labels: Record<string,[string,string]> = {
      'dead-link':['broken link','broken links'], 'not-indexed':['unindexed note','unindexed notes'],
      'index-missing-file':['missing index target','missing index targets'], 'missing-memory-tag':['missing memory tag','missing memory tags'],
      'near-duplicate':['possible duplicate','possible duplicates'], 'gone-in-repo':['missing repository path','missing repository paths'],
      'past-date':['outdated note','outdated notes'], 'index-over-budget':['oversized index','oversized indexes'],
    };
    const categories = [...counts];
    const summary = categories.slice(0,3).map(([kind,count]) => `${count} ${labels[kind]?.[count===1?0:1]??'other issues'}`);
    const rest = categories.slice(3).reduce((total,[,count])=>total+count,0);
    if (rest) summary.push(`${rest} other ${rest===1?'issue':'issues'}`);
    return summary.join(' · ');
  });
  const projects = $derived(new Set((status?.mappings??[]).map(m=>m.project).filter(Boolean)).size);
  const idle = $derived(settings.get("brain.sweep_idle_hours", 3));
  const sweptCount = $derived(sweep ? sweep.done + sweep.nothing + sweep.droppedSessions : 0);

  async function toggleSweep() {
    if (!sweep) return;
    try { await settings.set("brain.sweep", !sweep.on); } catch (e) { error = errText(e); }
    loadSweep();
  }
  function toggleFailures() { learningTab = "failed"; void loadFailures(); }
  async function retry(f: SweptSession) {
    try { await sweepRetry(f.agent, f.id); loadSweep(); loadFailures(); } catch (e) { error = errText(e); }
  }
  async function dismissAll(cs: SweepCandidate[]) {
    error = "";
    try {
      await sweepDismiss(cs.map((c) => c.id));
      const gone = new Set(cs.map((c) => c.id));
      swept = (swept ?? []).filter((c) => !gone.has(c.id));
    } catch (e) { error = errText(e); }
  }
  const dropped = (id: string) => (swept = (swept ?? []).filter((x) => x.id !== id));
  // A note was written: the vault's counts, its problems and the other
  // suggestions' paths and links are read again.
  function written(msg: string, commit: string, warn = false) {
    error = "";
    done = { msg, commit, warn };
    void loadStatus();
    health = null;
    loadSweep();
    loadCands();
  }
  let undoing = $state(false);
  async function undo() {
    if (!done?.commit || undoing) return;
    undoing = true;
    const sha = done.commit;
    try {
      await undoAccept(sha);
      done = { msg: `Took back ${sha.slice(0, 7)} with a new commit.`, commit: "" };
    } catch (e) { error = errText(e); } finally {
      undoing = false;
      // Undone, or partly: the vault and the suggestions (an undone one is
      // open again) are read again either way.
      void loadStatus();
      health = null;
      loadSweep();
    }
  }
  // A note the sweep wrote was taken back from the log.
  function undoneFromLog(sha: string) {
    error = "";
    done = { msg: `Took back ${sha.slice(0, 7)} with a new commit.`, commit: "" };
    void loadStatus();
    health = null;
    loadSweep();
  }
  const openNote = (p: string) => { tab = "notes"; void show(p); };
  const logEmpty = $derived(!slog || (!slog.added.length && !slog.waiting.length && !slog.notWritten.length));
  // Go's zero time is "never".
  const last = (iso: string) => (!iso || iso.startsWith("0001-") ? "never" : asOf(iso, now));

  async function preview(c: Candidate) {
    error = ""; done = null;
    try { pending = { c, plan: await previewNote(c.path, texts[c.id] ?? c.text) }; } catch (e) { error = errText(e); }
  }
  async function accept() {
    if (!pending || busy) return;
    busy = true;
    const { c, plan } = pending;
    try {
      const a = await acceptNote(c.id, plan);
      cands = (cands ?? []).filter((x) => x.id !== c.id);
      pending = null;
      written(wrote(a), a.commit, !!a.error);
    } catch (e) { error = errText(e); pending = null; } finally { busy = false; }
  }
  async function dismiss(c: Candidate) {
    try { await dismissCandidate(c.id); cands = (cands ?? []).filter((x) => x.id !== c.id); } catch (e) { error = errText(e); }
  }

  const kinds: Record<string, string> = {
    "dead-link": "Dead links", "index-missing-file": "MEMORY.md lines with no file", "not-indexed": "Notes missing from MEMORY.md",
    "near-duplicate": "Near duplicates", "gone-in-repo": "Paths gone from the repository", "past-date": "Dated ACTIVE or NEXT, long past",
    "index-over-budget": "MEMORY.md too long for Claude to load", "missing-memory-tag": "Notes without the memory tag",
  };
  const grouped = $derived(Object.entries((health ?? []).reduce<Record<string, Problem[]>>((m, p) => ((m[p.kind] ??= []).push(p), m), {})));
  // [[links]] in a note's text, shown as links.
  const parts = (t: string) => t.split(/(\[\[[^\]\n]+\]\])/g);
  const target = (part: string) => {
    const name = part.slice(2, -2).split(/[|#]/)[0].trim().toLowerCase();
    return note?.links?.find((l) => l.name.toLowerCase() === name);
  };
</script>

<Page {embedded} compactHeader title="Memory" sub="Shared memory, linked notes and maintenance of the agents’ vault." help="The vault the agents share: notes, what makes it worse, what each agent reads of it, and notes the other agents' sessions suggest. Hivemind reads it. The sweep adds what finished sessions taught on its own, each as a commit you can undo; uncommitted changes in a file it writes (an agent's MEMORY.md, say) are committed first, in a commit of their own that undo leaves; anything else is written only when you accept its preview.">
  <div class="memory-tools"><Tabs label="Memory sections" registerShortcuts={!embedded} bind:value={tab} items={memoryTabs}/></div>
  {#if error}<Notice>{error}</Notice>{/if}
  {#each Object.entries(readErrors) as [what,message] (what)}<ReadFailure what={`memory ${what}`} error={message} retry={()=>retryMemory(what)} />{/each}
  <div class="vault-scope"><span>Shared local vault</span><span>{readErrors.status ? 'Status unavailable' : status ? `${status.notes} notes · ${projects} ${projects===1?'project':'projects'}` : 'Reading memory status…'}</span>{#if status}<span class="vault-path" title={status.vault}>{tail(status.vault, 60)}</span>{/if}</div>

    <section class="memory-overview" class:section-hidden={tab!=='home'} aria-label="Memory overview" bind:this={overview} tabindex="-1">
      <div class="memory-core"><MemoryCore active={active&&tab==='home'} focusPath={graphPath} {health} onopen={show}/></div>
      <div class="memory-insights">
        <section class="memory-insight" aria-label="Learning now">
          <span class="eyebrow">Learning now</span>
          <h3>{readErrors['learning status']?'Status unavailable':!sweep?'Reading learning status…':sweep.running?`Reading ${sweep.running} ${sweep.running===1?'session':'sessions'}`:!sweep.on?'Automatic learning paused':sweep.failed||sweep.waiting?'Needs attention':sweep.queued?'Waiting for the next sweep':'Ready to learn'}</h3>
          {#if sweep&&!readErrors['learning status']}
            <p>{sweep.queued} queued · {sweep.waiting} waiting to be saved · {sweep.failed} failed</p>
            {#if sweep.lastError}<p class="insight-warning">Last scan failed: {sweep.lastError}</p>{/if}
            {#if sweep.otherSweeper}<p>Another Hivemind instance is handling learning.</p>{/if}
          {:else}<p>Session processing and changes awaiting attention.</p>{/if}
          <Button size="sm" variant="ghost" onclick={()=>tab='learn'}>Review learning</Button>
        </section>
        <section class="memory-insight" aria-label="Memory health">
          <span class="eyebrow">Memory health</span>
          <h3>{readErrors.health?'Health unavailable':health===null?'Checking memory…':health.length?`${health.length} ${health.length===1?'issue':'issues'} to review`:'Healthy'}</h3>
          <p>{readErrors.health?'The health check could not be completed.':health===null?'Checking links, indexes and note metadata.':health.length?healthSummary:'No issues found by the current checks.'}</p>
          <Button size="sm" variant="ghost" onclick={()=>tab='health'}>Review memory health</Button>
        </section>
        <section class="memory-insight" aria-label="Recently learned">
          <span class="eyebrow">Recently learned</span>
          {#if readErrors['recent learning']}<h3>Learning history unavailable</h3><p>Saved memories could not be checked.</p>
          {:else if !recentLearning}<p>Reading saved memories…</p>
          {:else if !learned.length}<p>No saved learning recorded yet. Browse Notes to explore your existing memory.</p>
          {:else}
            <ul class="learned-notes">
              {#each learned as item (item.id)}
                <li>
                  <button class="learned-title" data-memory-path={item.path} onclick={()=>show(item.path)} title={item.path}>{item.description||item.path}</button>
                  <div class="learned-source">
                    <span>{asOf(item.appliedAt,now)}</span>
                    {#if item.agent&&item.session}<button onclick={()=>openSession(item.agent,item.session)} title={item.title||'Open source session'}>From {agentName(item.agent)}</button>{:else}<span>Source session unavailable</span>{/if}
                  </div>
                </li>
              {/each}
            </ul>
          {/if}
          <Button size="sm" variant="ghost" onclick={()=>tab='learn'}>View learning history</Button>
        </section>
      </div>
    </section>
  {#if tab === "notes"}
    <div class="section-heading"><div><span class="eyebrow">Explore the vault</span><h3>Notes with their context intact</h3><p>Read a note, follow its connections and see where it came from.</p></div><Button size="sm" onclick={returnToOverview}>Memory overview</Button></div>
    <div class="split">
      <div class="left">
        <input bind:value={q} placeholder="Search the vault…" aria-label="Search notes" spellcheck="false" data-filter />
        <ol class="notes" data-list aria-label="Notes">
          {#each notes ?? [] as n (n.path)}
            <li class:on={note?.path === n.path}>
              <button data-item onclick={() => show(n.path)}>
                <span class="nt">{n.title}</span>
                {#if n.type}<Badge>{n.type}</Badge>{/if}
                <span class="np mono">{n.path}</span>
              </button>
            </li>
          {:else}
            <li>{#if !notes}<Placeholder>Reading the vault…</Placeholder>{:else if q}<EmptyState compact title="No matching notes" description="Broaden your search to explore the vault." action="Clear search" onaction={() => (q = "")} />{:else}<EmptyState compact title="Your vault is empty" description="Accepted learning suggestions become shared notes for future sessions." action="Explore learning" onaction={() => (tab = "learn")} />{/if}</li>
          {/each}
        </ol>
      </div>
      <div class="right">
        {#if note}
          <h3 bind:this={noteHeading} tabindex="-1">{note.title} {#if note.type}<Badge>{note.type}</Badge>{/if}</h3>
          <div class="meta mono">{note.path}</div>
          <div class="note-actions"><OpenFile path={note.path} dir={status?.vault || ''} /><Button size="sm" variant="ghost" onclick={() => { graphPath = note!.path; tab = 'home'; }}>Locate in map</Button></div>
          {#if note.description}<p class="desc">{note.description}</p>{/if}
          <div class="meta">
            {#if note.lastWrite}last written by <Dot agent={note.lastWrite.agent} /> {agentName(note.lastWrite.agent)} ({note.lastWrite.tool}) {asOf(note.lastWrite.at, now)}{note.lastWrite.writes > 1 ? ` · ${note.lastWrite.writes} writes by agents` : ""}
              · <button class="link" onclick={() => openSession(note!.lastWrite!.agent, note!.lastWrite!.session)}>open the session</button>
            {:else}Source not found in the recorded sessions. This note may predate session tracking or have been written by hand.{/if}
          </div>
          <div class="text">{#each parts(note.text.trimStart()) as p}{#if p.startsWith("[[") && p.endsWith("]]")}{@const t = target(p)}<button class="wl" class:dead={!t?.path} disabled={!t?.path} onclick={() => t?.path && show(t.path)} title={t?.path ? t.path : "no such note"}>{p}</button>{:else}{p}{/if}{/each}</div>
          <FileReferences text={note.text} dir={status?.vault || ''} />
          {#if note.backlinks?.length}
            <div class="lbl">Linked from</div>
            <ul class="bl">{#each note.backlinks as b (b.path)}<li><button class="link" onclick={() => show(b.path)}>{b.title}</button> <span class="mono np">{b.path}</span></li>{/each}</ul>
          {/if}
        {:else}
          <EmptyState title="Knowledge with context" description="Select a note to read its links, references and the session that last wrote it." action="Find a note" command="view.filter" onaction={() => document.querySelector<HTMLInputElement>("main [data-filter]")?.focus()} />
        {/if}
      </div>
    </div>
  {:else if tab === "health"}
    <div class="section-heading"><div><span class="eyebrow">Memory health</span><h3>Review the connections that need attention</h3><p>Findings explain what was checked. Open the source note before deciding what to change.</p></div><Button size="sm" onclick={loadHealth}>Check again</Button></div>
    {#if health&&!readErrors.health&&health.length}<div class="health-summary" aria-label="Health findings by category">{#each grouped.slice(0,4) as [kind, ps] (kind)}<div><strong>{ps.length}</strong><span>{kinds[kind]??kind}</span></div>{/each}</div>{/if}
    {#if !health}<Placeholder>Looking…</Placeholder>
    {:else if !health.length}<Placeholder>Nothing wrong found.</Placeholder>
    {:else}
      {#each grouped as [kind, ps] (kind)}
        <Panel title="{kinds[kind] ?? kind} · {ps.length}" hint={ps[0].fix}>
          <ul class="probs">{#each ps as p, i (p.path + p.text + i)}<li><div><strong class="mono">{p.path}</strong><p>{p.text}</p>{#if p.fix}<small>{p.fix}</small>{/if}</div><Button size="sm" onclick={() => show(p.path)}>Review note</Button></li>{/each}</ul>
        </Panel>
      {/each}
    {/if}
    {#if status?.indexes?.length}
      <Panel title="Starting context" hint="Memory indexes help agents find relevant notes. Longer indexes consume more context when loaded; linked notes remain available for deeper reading.">
        <table><thead><tr><th>Index</th><th class="n">Lines</th><th class="n">~Tokens</th></tr></thead>
          <tbody>{#each status.indexes as i (i.path)}<tr><td class="mono">{i.path}</td><td class="n">{i.lines}</td><td class="n">{i.tokens.toLocaleString()}</td></tr>{/each}</tbody></table>
      </Panel>
    {/if}
  {:else if tab === "agents"}
    <div class="section-heading"><div><span class="eyebrow">Agent context</span><h3>See what each agent can read</h3><p>Configured sources for a project. This does not prove a running session has loaded them.</p></div><label class="project-choice">Project<Select aria-label="Memory project" bind:value={dir} options={dirs.map(d => ({value:d,label:d}))}/></label></div>
    {#if !dir}<EmptyState compact title="Choose a project" description="Project memory entry points appear after a project has been used."/>
    {:else if !gets}<Placeholder>Reading agent memory sources…</Placeholder>
    {:else if !gets.length}<EmptyState compact title="No agent context found" description="No memory entry points were returned for this project."/>
    {:else}<div class="agent-context-layout">
      <div class="agent-choices" role="group" aria-label="Agent memory sources">{#each gets as g (g.agent)}<button class:on={agentContext?.agent===g.agent} aria-pressed={agentContext?.agent===g.agent} onclick={() => selectedAgent=g.agent}><AgentIcon agent={g.agent}/><span><strong>{agentName(g.agent)}</strong><small>{g.index?'Memory index configured':'Source details'}</small></span><span aria-hidden="true">→</span></button>{/each}</div>
      {#if agentContext}{@const g=agentContext}<section class="agent-context-detail" aria-label={`${agentName(g.agent)} memory sources`}><span class="eyebrow">{agentName(g.agent)}</span><h3>{g.index?'A starting point for project memory':'Shared knowledge, available when needed'}</h3><p>{g.note}</p>{#if g.index}<dl><div><dt>Memory index</dt><dd class="mono">{g.index}</dd></div><div><dt>Notes available</dt><dd>{g.notes}</dd></div></dl>{/if}<Notice kind="info">Existing sessions may still have earlier instructions. Configured sources and loaded context are different.</Notice></section>{/if}
    </div>{/if}
    <Panel title="Project folders" hint="Vault folders Claude Code reads as a project's memory, through ~/.claude/projects/<project>/memory links.">
      {#if status?.mappings?.length}
        <table><thead><tr><th>Folder</th><th>Project</th></tr></thead>
          <tbody>{#each status.mappings as m (m.link)}<tr><td class="mono">{m.folder}</td><td class="mono">{m.project || "—"}</td></tr>{/each}</tbody></table>
      {:else}<Placeholder>No memory folder of Claude Code's links into this vault.</Placeholder>{/if}
    </Panel>
  {/if}
  <section class="learning-section" class:section-hidden={tab!=='learn'} aria-label="Memory learning">
    <div class="section-heading"><div><span class="eyebrow">Learning</span><h3>From completed work to useful memory</h3><p>Review proposed changes, follow what was saved and recover from failed reads.</p></div>{#if sweep}<Button size="sm" onclick={toggleSweep}>Automatic learning · {sweep.on?'On':'Off'}</Button>{/if}</div>
    {#if sweep}
      <div class="sweep">
        <div class="line">
          <span>Learning {sweep.on ? "on" : "paused"}</span>
          <span>· last {last(sweep.last)}</span>
          <span>· {sweep.queued} to read</span>
          {#if sweep.running}<span>· {sweep.running} being read</span>{/if}
          <span>· {#if sweep.failed}<button class="link" onclick={toggleFailures} aria-expanded={learningTab==='failed'}>{sweep.failed} failed</button>{:else}0 failed{/if}</span>
          <span>· ${sweep.costUsd.toFixed(2)} so far</span>
          {#if sweep.lastError}<span class="err">· last look failed: {sweep.lastError}</span>{/if}
          {#if sweep.on && sweep.otherSweeper}<span>· Another Hivemind on this machine is sweeping.</span>{/if}
        </div>
        <div class="line">
          <span>{sweptCount} {sweptCount === 1 ? "session" : "sessions"} swept</span>
          <span>· {sweep.applied} added automatically</span>
          {#if sweep.waiting}<span>· {sweep.waiting} not written yet (see Waiting)</span>{/if}
          <span>· {sweep.nothing} had nothing worth keeping</span>
          {#if sweep.dropped}<span title="Proposals the checks or low confidence threw out, by why">· {droppedLine(sweep.dropped, sweep.dropReasons)}{#if sweep.droppedSessions}{`; ${sweep.droppedSessions} ${sweep.droppedSessions === 1 ? "session" : "sessions"} had only those`}{/if}</span>{/if}
        </div>
        {#if sweep.atRisk > 0}<Notice kind="warn">{sweep.atRisk} {sweep.atRisk === 1 ? "session is" : "sessions are"} close to being deleted by the agents and {sweep.atRisk === 1 ? "has" : "have"} not been swept.</Notice>{/if}

      </div>
    {/if}
    <Tabs label="Learning sections" registerShortcuts={false} bind:value={learningTab} items={[{id:'review',label:'Review'},{id:'history',label:'History'},{id:'failed',label:'Failed reads'}]}/>
        {#if learningTab==='failed'}
          <ul class="fails" aria-label="Failed sessions">
            {#each failures ?? [] as f (f.agent + "/" + f.id)}
              <li><Dot agent={f.agent} /> <span class="mono">{f.id.slice(0, 8)}</span> <span class="why">{f.reason || "no reason recorded"}</span>
                <Button size="sm" onclick={() => retry(f)}>Retry</Button></li>
            {:else}<li class="why">{failures ? "None failed." : "Reading…"}</li>{/each}
          </ul>
        {/if}
    <div class="learning-history" class:section-hidden={learningTab!=='history'}>
      {#if slog}<SweepLogList log={slog} {now} onopen={openNote} onundone={undoneFromLog}/>{#if logEmpty}<EmptyState compact title="No learning history yet" description="Saved notes, waiting changes and write failures will appear here."/>{/if}{:else}<Placeholder>Reading learning history…</Placeholder>{/if}
    </div>
    <div class="learning-review" class:section-hidden={learningTab!=='review'}>
    {#if slog?.noGit}<Notice kind="warn">The vault is not a git repository, so the sweep proposes instead of writing.</Notice>{/if}
    {#if !swept || !slog}<Placeholder>Reading the sweep…</Placeholder>
    {:else if !swept.length && logEmpty}
      {#if sweep && !sweep.on}<EmptyState compact title="The sweep is off" description="Turn it on to have what finished sessions taught added to the vault." action="Turn it on" onaction={toggleSweep} />
      {:else}<Placeholder>Nothing added yet. Finished sessions are read about {idle} hours after their last activity.</Placeholder>{/if}
    {:else}

      {#if swept.length}<h3 class="corr">Proposed</h3>{/if}
      {#each groups as g (g.key)}
        {@const name = g.first.title || g.first.session.slice(0, 8)}
        <section class="group" aria-label="Session {name}">
          <div class="gh">
            <Dot agent={g.first.agent} />
            <button class="link title" onclick={() => openSession(g.first.agent, g.first.session)} title="Open the session">{name}</button>
            {#if g.first.project}<span class="mono proj" title={g.first.project}>{tail(g.first.project, 48)}</span>{/if}
            <span class="push"><Button size="sm" variant="ghost" onclick={() => dismissAll(g.cs)}>Dismiss all</Button></span>
          </div>
          {#each g.high as c (c.id)}
            <SweepCard {c} ondone={written} ondismiss={dropped} />
          {/each}
          {#if g.low.length}
            <button class="link fold" onclick={() => (showLow[g.key] = !showLow[g.key])} aria-expanded={!!showLow[g.key]}>{showLow[g.key] ? "Hide" : "Show"} {g.low.length} low-confidence</button>
            {#if showLow[g.key]}
              {#each g.low as c (c.id)}
                <SweepCard {c} ondone={written} ondismiss={dropped} />
              {/each}
            {/if}
          {/if}
        </section>
      {/each}
    {/if}

    <h3 class="corr">Corrections to Codex and Copilot</h3>
    <p class="sub">Corrections you made to Codex and Copilot, each as a note in the vault's own form, with links to the notes it is near: what one agent learned, for all of them. Edit, look at the preview, accept or dismiss; nothing is written until you accept.</p>
    {#if !cands}<Placeholder>Reading the sessions…</Placeholder>
    {:else if !cands.length}<Placeholder>No suggestion: a correction you make to Codex or Copilot shows here.</Placeholder>
    {:else}
      {#each cands as c (c.id)}
        <div class="cand">
          <div class="ch"><Dot agent={c.agent} /> {agentName(c.agent)} · <span class="mono">{c.path}</span> · “{c.excerpt}”</div>
          <textarea bind:value={texts[c.id]} rows="9" spellcheck="false" aria-label="Note" disabled={pending?.c.id === c.id}></textarea>
          {#if pending?.c.id === c.id}
            <Confirm confirm="Write the note" onconfirm={accept} oncancel={() => (pending = null)} busy={busy}>
              {#snippet head()}<h3>Write <span class="mono">{pending!.plan.path}</span></h3>{/snippet}
              <p class="sub">A new file in the vault{pending.plan.index ? `, and this line at the end of ${pending.plan.index}` : ""}. Nothing else changes; written only if the index is still as it is now.</p>
              {#if pending.plan.indexLine}<Code text={pending.plan.indexLine} />{/if}
            </Confirm>
          {:else}
            <div class="acts"><Button size="sm" variant="primary" onclick={() => preview(c)}>Add to the vault…</Button><Button size="sm" onclick={() => dismiss(c)}>Dismiss</Button></div>
          {/if}
        </div>
      {/each}
    {/if}
    </div>
  </section>
  <!-- The last write, kept in sight at the bottom wherever the page is scrolled. -->
  {#if done}<div class="done"><Notice kind={done.warn ? "warn" : "ok"}>{done.msg}</Notice>{#if done.commit}<Button size="sm" onclick={undo} disabled={undoing}>Undo</Button>{/if}
    <Button size="sm" variant="ghost" onclick={() => (done = null)} aria-label="Close the message">Close</Button></div>{/if}
</Page>

<style>
  .learned-notes{list-style:none;margin:0;padding:0;display:grid;gap:var(--sp-5)}
  .learned-notes li{min-width:0;display:grid;gap:var(--sp-2)}
  .learned-title,.learned-source button{border:0;padding:0;background:none;text-align:left;cursor:pointer;color:var(--accent);font:inherit;overflow-wrap:anywhere}
  .learned-title{font-size:var(--fs-sm);color:var(--text)}
  .learned-title:hover,.learned-source button:hover{text-decoration:underline}
  .learned-title:focus-visible,.learned-source button:focus-visible{outline:2px solid var(--accent);outline-offset:2px}
  .learned-source{display:flex;flex-wrap:wrap;gap:var(--sp-3);font-size:var(--fs-xs);color:var(--text-dim)}
  .insight-warning{color:var(--warn)!important}
  .section-hidden { display: none !important; }
  .memory-tools { min-width: 0; }
  .vault-scope { display: flex; align-items: center; flex-wrap: wrap; gap: var(--sp-5); font-size: var(--fs-xs); color: var(--text-dim); }
  .vault-scope > span:first-child { color: var(--accent); }
  .vault-path { margin-left: auto; max-width: 100%; overflow-wrap: anywhere; color: var(--text-faint); font-family: var(--mono); }
  .memory-overview { display: grid; grid-template-columns: minmax(0, 2.3fr) minmax(280px, 1fr); gap: var(--sp-8); min-width: 0; }
  .memory-core { min-width: 0; }
  .memory-insights { display: grid; align-content: start; gap: var(--sp-5); }
  .memory-insight { border: 1px solid var(--border-soft); border-radius: var(--r-lg); background: var(--surface-panel); padding: var(--sp-8); display: flex; flex-direction: column; gap: var(--sp-5); min-width: 0; }
  .eyebrow { font: var(--fs-xs) var(--mono); color: var(--accent); text-transform: uppercase; letter-spacing: .07em; }
  .memory-insight h3 { font-size: var(--fs-lg); font-weight: 500; margin: 0; overflow-wrap: anywhere; }
  .memory-insight p { color: var(--text-dim); font-size: var(--fs-sm); margin: 0; line-height: 1.7; overflow-wrap: anywhere; }
  .memory-insight :global(button) { align-self: flex-start; }
  .section-heading { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-8); min-width: 0; }
  .section-heading h3 { font-weight: 500; font-size: var(--fs-xl); margin: var(--sp-3) 0; }
  .section-heading p { font-size: var(--fs-sm); color: var(--text-dim); line-height: 1.7; margin: 0; }
  .section-heading > :global(button) { flex: none; }
  .note-actions { display: flex; flex-wrap: wrap; gap: var(--sp-4); align-items: center; }
  .project-choice { display: grid; gap: var(--sp-3); color: var(--text-dim); font-size: var(--fs-xs); min-width: 0; max-width: 42%; }
  .health-summary { display: grid; grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); gap: var(--sp-5); }
  .health-summary > div { display: grid; gap: var(--sp-3); padding: var(--sp-8); border: 1px solid var(--border-soft); border-radius: var(--r-lg); background: var(--surface-panel); }
  .health-summary strong { font-size: var(--fs-display); font-weight: 400; }
  .health-summary span { font-size: var(--fs-xs); color: var(--text-dim); }
  .agent-context-layout { display: grid; grid-template-columns: minmax(220px, 1fr) minmax(0, 3fr); gap: var(--sp-8); }
  .agent-choices { display: grid; align-content: start; gap: var(--sp-4); }
  .agent-choices button { display: flex; align-items: center; gap: var(--sp-6); text-align: left; padding: var(--sp-8); border: 1px solid var(--border-soft); border-radius: var(--r-lg); background: var(--surface-panel); color: var(--text); font: inherit; cursor: pointer; min-width: 0; }
  .agent-choices button.on { background: var(--accent-soft); border-color: var(--accent); }
  .agent-choices button > span:last-child { margin-left: auto; color: var(--text-faint); }
  .agent-choices :global(svg) { width: 24px; height: 24px; flex: none; }
  .agent-choices strong { font-size: var(--fs-sm); font-weight: 500; }
  .agent-choices small { display: block; color: var(--text-dim); font-size: var(--fs-xs); margin-top: var(--sp-2); }
  .agent-context-detail { min-width: 0; border: 1px solid var(--border-soft); border-radius: var(--r-lg); background: var(--surface-panel); padding: var(--sp-10); display: grid; align-content: start; gap: var(--sp-6); }
  .agent-context-detail h3 { font-size: var(--fs-xl); font-weight: 500; margin: 0; }
  .agent-context-detail p { margin: 0; color: var(--text-dim); line-height: 1.7; font-size: var(--fs-sm); }
  .agent-context-detail dl { display: grid; gap: var(--sp-6); font-size: var(--fs-sm); }
  .agent-context-detail dl > div { display: grid; grid-template-columns: 140px minmax(0, 1fr); gap: var(--sp-6); padding-top: var(--sp-6); border-top: 1px solid var(--border-soft); }
  .agent-context-detail dt { color: var(--text-faint); }
  .agent-context-detail dd { margin: 0; overflow-wrap: anywhere; }
  .learning-section,.learning-history,.learning-review { display: flex; flex-direction: column; gap: var(--sp-6); min-width: 0; }
  @media(max-width:1100px) { .memory-overview { grid-template-columns: 1fr; }.memory-insights { grid-template-columns: repeat(3, minmax(0,1fr)); }.memory-insight { padding: var(--sp-6); } }
  @media(max-width:750px) { .memory-insights { grid-template-columns: 1fr; }.section-heading { align-items: flex-start; flex-direction: column; }.project-choice { max-width: 100%; width: 100%; }.agent-context-layout { grid-template-columns: 1fr; }.agent-context-detail dl > div { grid-template-columns: 1fr; }.vault-path { margin-left: 0; } }


  .sub { color: var(--text-faint); font-size: var(--fs-sm); margin: 0; max-width: calc(820px * var(--ui-scale)); }
  .split { display: grid; grid-template-columns: minmax(calc(260px * var(--ui-scale)), 1fr) minmax(0, 2.2fr); gap: var(--sp-6); min-height: 0; }
  .left { background: var(--surface-panel); border: 1px solid var(--border-soft); border-radius: var(--r-lg); padding: var(--sp-6); display: flex; flex-direction: column; gap: var(--sp-3); min-width: 0; }
  .notes { list-style: none; margin: 0; padding: 0; max-height: 70vh; overflow-y: auto; }
  .notes button { all: unset; box-sizing: border-box; width: 100%; cursor: pointer; display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--sp-1) var(--sp-3); padding: var(--sp-3) var(--sp-4); border-radius: var(--r-md); }
  .notes button:hover { background: var(--bg-hover); }
  .notes button:focus-visible { outline: 2px solid var(--accent); }
  .notes li.on button { background: var(--bg-active); }
  .nt { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; color: var(--text); }
  .np { grid-column: 1 / -1; color: var(--text-faint); font-size: var(--fs-xs); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .right { background: var(--surface-panel); border: 1px solid var(--border-soft); border-radius: var(--r-lg); padding: var(--sp-10); min-width: 0; display: flex; flex-direction: column; gap: var(--sp-3); }
  .right h3 { margin: 0; display: flex; gap: var(--sp-3); align-items: center; }
  .meta { color: var(--text-faint); font-size: var(--fs-xs); }
  .desc { margin: 0; color: var(--text-dim); }
  .text { white-space: pre-wrap; overflow-wrap: anywhere; font-size: var(--fs-sm); color: var(--text-dim); background: var(--bg-raised); border-radius: var(--r-md); padding: var(--sp-5); max-height: 55vh; overflow-y: auto; }
  .wl { all: unset; cursor: pointer; color: var(--accent); }
  .wl.dead { color: var(--error); cursor: default; text-decoration: line-through; }
  .wl:focus-visible, .link:focus-visible { outline: 2px solid var(--accent); }
  .link { all: unset; cursor: pointer; color: var(--accent); }
  .lbl { color: var(--text-faint); font-size: var(--fs-xs); display: flex; gap: var(--sp-3); align-items: center; }
  .bl, .probs { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); font-size: var(--fs-sm); color: var(--text-dim); }
  table { width: 100%; border-collapse: collapse; font-size: var(--fs-sm); }
  th { text-align: left; color: var(--text-faint); font-weight: 500; font-size: var(--fs-xs); padding: var(--sp-2) var(--sp-4); border-bottom: 1px solid var(--border-soft); }
  td { padding: var(--sp-2) var(--sp-4); border-bottom: 1px solid var(--border-soft); color: var(--text-dim); }
  .probs li { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-6); padding: var(--sp-6) 0; border-bottom: 1px solid var(--border-soft); }
  .probs li:last-child { border-bottom: 0; }
  .probs strong { font-weight: 500; color: var(--text); overflow-wrap: anywhere; }
  .probs p { margin: var(--sp-3) 0; }
  .probs small { color: var(--text-faint); }
  .probs :global(button) { flex: none; }
  .sweep { padding: var(--sp-6); background: var(--surface-panel); border: 1px solid var(--border-soft); border-radius: var(--r-lg); }
  td { overflow-wrap: anywhere; }
  @media(max-width:600px) { .probs li { flex-direction: column; align-items: flex-start; }.right { padding: var(--sp-6); } }
  .n { text-align: right; font-variant-numeric: tabular-nums; }
  .cand { background: var(--surface-panel); border: 1px solid var(--border-soft); border-radius: var(--r-lg); padding: var(--sp-5) var(--sp-6); display: flex; flex-direction: column; gap: var(--sp-3); }
  .ch { color: var(--text-dim); font-size: var(--fs-sm); overflow-wrap: anywhere; }
  textarea { width: 100%; box-sizing: border-box; font-family: var(--mono); font-size: var(--fs-sm); }
  .acts { display: flex; gap: var(--sp-3); }
  .done { position: sticky; bottom: 0; z-index: 1; display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-4); min-width: 0;
    background: var(--surface-panel); border: 1px solid var(--border-soft); border-radius: var(--r-lg); box-shadow: var(--shadow-panel); padding: var(--sp-3) var(--sp-5); }
  .done :global(.notice) { flex: 1 1 calc(240px * var(--ui-scale)); min-width: 0; margin: 0; }
  .sweep { display: flex; flex-direction: column; gap: var(--sp-2); font-size: var(--fs-sm); color: var(--text-dim); }
  .sweep .link { text-decoration: underline; text-underline-offset: 2px; }
  .line { display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-3); }
  .line .err { color: var(--error); overflow-wrap: anywhere; min-width: 0; }
  .fails { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .fails li { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-3); min-width: 0; }
  .why { color: var(--text-faint); overflow-wrap: anywhere; min-width: 0; flex: 1 1 calc(200px * var(--ui-scale)); }
  .group { display: flex; flex-direction: column; gap: var(--sp-3); }
  .gh { display: flex; align-items: center; gap: var(--sp-3); min-width: 0; font-size: var(--fs-sm); }
  .gh .title { color: var(--text); font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; flex: 0 1 auto; }
  .proj { color: var(--text-faint); font-size: var(--fs-xs); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; flex: 1 1 0; }
  .push { flex: none; margin-left: auto; }
  .fold { font-size: var(--fs-sm); align-self: flex-start; }
  .corr { margin: var(--sp-6) 0 0; font-size: var(--fs-md); }
  @media (max-width: 1000px) { .split { grid-template-columns: 1fr; } }
</style>

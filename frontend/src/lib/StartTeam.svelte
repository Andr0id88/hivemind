<script lang="ts">
  import Select from './ui/Select.svelte';
  import { project } from "./project.svelte";
  import { tick, untrack } from "svelte";
  import { AGENTS, agentName } from "./agents";
  import { getStatus, recentDirs } from "./api/overview";
  import { errText } from "./api/rpc";
  import { startTeam, teamRoles, teamPresets, saveTeamPreset, deleteTeamPreset, type TeamPreset, type Team, type TeamMember, type TeamRole } from "./api/team";
  import { nav } from "./nav.svelte";
  import { settings, defaultAgent } from "./settings.svelte";
  import { terminals } from "./terminals.svelte";
  import { go } from "./keys/global";
  import Button from "./ui/Button.svelte";
  import Dialog from "./ui/Dialog.svelte";
  import Notice from "./ui/Notice.svelte";
  import DirectoryPicker from "./DirectoryPicker.svelte";

  let presets = $state<TeamPreset[]>([]), presetID = $state(""), presetName = $state(""), presetNote = $state(""), deletingPreset = $state(false);
  let dir = $state("");
  let goal = $state("");
  let members = $state<TeamMember[]>([]);
  let roles = $state<TeamRole[]>([]);
  let dirs = $state<string[]>([]);
  let available = $state<string[] | null>(null);
  let loading = $state(false);
  let busy = $state(false);
  let error = $state("");
  let result = $state<Team | null>(null);
  let picking = $state(false);
  let restoreFocus = $state(true);
  let editedDir = false;
  let repository: HTMLInputElement | undefined = $state();
  let taskInput: HTMLTextAreaElement | undefined = $state();
  const canStart = $derived(!loading && !busy && !!dir.trim() && !!goal.trim() && members.length >= 2 && members.length <= 8 && roles.length > 0);
  const roleName = (id: string) => roles.find(r => r.id === id)?.name ?? id;
  async function addSpecialist() {
    const role = roles.find(r => !members.some(m => m.role === r.id));
    if (!role || members.length >= 8) return;
    members = [...members, { role: role.id, agent: members[0].agent, model: "" }];
    await tick(); document.querySelector<HTMLSelectElement>(`[aria-label="Specialist ${members.length - 1} role"]`)?.focus();
  }
  async function removeSpecialist(index: number) {
    if (index === 0 || members.length <= 2) return;
    members = members.filter((_, i) => i !== index);
    await tick(); document.querySelector<HTMLElement>("[data-add-specialist]")?.focus();
  }

  $effect(() => {
    if (!nav.startTeam) return;
    let cancelled = false;
    untrack(() => {
      error = ""; picking = false; restoreFocus = true; editedDir = false;
      // A completed launch stays on its receipt until deliberately reset.
      if (result) return;
      loading = true;
      void Promise.all([teamRoles(), teamPresets(), recentDirs().catch(() => [] as string[]), terminals.context().catch(() => null), getStatus().catch(() => null)])
        .then(([r, saved, recent, context, status]) => {
          if (cancelled) return;
          presets = saved; roles = r; dirs = [...new Set([context?.dir, ...recent].filter((d): d is string => !!d))];
          if (!editedDir) dir = dir || project.dir || context?.dir || recent[0] || "";
          available = status ? status.agents.filter(a => a.found).map(a => a.id) : null;
          if (!members.length) {
            const preferred = defaultAgent();
            const lead = available?.includes(preferred) ? preferred : available?.[0] ?? preferred;
            const reviewer = available?.find(a => a !== lead) ?? lead;
            members = [{ role: "lead", agent: lead, model: "" }, { role: "quality", agent: reviewer, model: "" }, { role: "experience", agent: lead, model: "" }];
          }
        }).catch(e => { if (!cancelled) error = errText(e); })
        .finally(() => {
          if (cancelled) return;
          loading = false;
          void tick().then(() => {
            if (!cancelled && !picking && document.activeElement?.getAttribute("role") === "dialog") taskInput?.focus();
          });
        });
    });
    return () => { cancelled = true; };
  });

  function applyPreset(id: string) {
    presetID = id; deletingPreset = false; presetNote = "";
    const p = presets.find(p => p.id === id);
    if (p) { presetName = p.name; members = p.members.map(m => ({role:m.role,agent:m.agent,model:m.model})); }
    else presetName = "";
  }
  async function savePreset(replace: boolean) {
    if(busy || !presetName.trim())return;
    busy = true; error = ""; presetNote = "";
    try {
      const p=await saveTeamPreset({id:replace?presetID:"",name:presetName.trim(),members:members.map(m=>({role:m.role,agent:m.agent,model:m.model.trim()}))});
      presets=await teamPresets();presetID=p.id;presetNote=`Saved ${p.name}`;
    } catch(e){error=errText(e);}finally{busy=false;}
  }
  async function deletePreset() {
    if(busy || !presetID)return;busy=true;error="";
    try{await deleteTeamPreset(presetID);presets=await teamPresets();presetID="";presetName="";deletingPreset=false;presetNote="Preset removed; your current roles are unchanged.";}
    catch(e){error=errText(e);}finally{busy=false;}
  }

  async function start() {
    if (!canStart || result) return;
    busy = true; error = "";
    try {
      result = await startTeam({ dir: dir.trim(), goal: goal.trim(), members: members.map(m => ({ ...m, model: m.model.trim() })) });
    } catch (e) { error = errText(e); }
    finally { busy = false; }
  }
  async function open() {
    if (!result || busy) return;
    busy = true; error = "";
    try {
      await terminals.workspace(result.dir);
      await terminals.selectPane(result.members[0].pane!);
      restoreFocus = false; nav.startTeam = false; go("terminals");
    } catch (e) { error = `The team was created. Could not show its window: ${errText(e)}`; }
    finally { busy = false; }
  }
  async function chosen(path?: string) {
    if (path !== undefined) { dir = path; editedDir = true; }
    picking = false;
    await tick(); repository?.focus();
  }
  function key(e: KeyboardEvent): boolean {
    if (e.isComposing || busy || picking || result) return false;
    if (e.ctrlKey && !e.altKey && !e.metaKey && e.key.toLowerCase() === "f") {
      e.preventDefault(); e.stopPropagation(); picking = true; return true;
    }
    if ((e.ctrlKey || e.metaKey) && e.key === "Enter") {
      e.preventDefault(); e.stopPropagation(); if (!e.repeat) void start(); return true;
    }
    return false;
  }
</script>

{#if nav.startTeam}
  <Dialog title={picking ? "Find project folder" : result ? "Team window created" : "Start a team"} wide={!picking} {busy} {restoreFocus} onclose={() => (nav.startTeam = false)} onkey={key}>
    {#if picking}
      <DirectoryPicker onchoose={path => void chosen(path)} onclose={() => void chosen()} />
    {:else if result}
      <p class="intro">One tmux window. {result.members.length} roles. One shared task. Open it to check each agent's startup and permissions. Use your tmux prefix, then <kbd>z</kbd> to zoom a pane.</p>
      <div class="layout receipt" class:expanded={result.members.length > 3} aria-label="Team pane layout">
        {#each result.members as member, i}<div class:lead={i === 0}><span class="index">0{i + 1} / {member.pane}</span><strong>{roleName(member.role)}</strong><span>{agentName(member.agent)}</span></div>{/each}
      </div>
      {#if result.warning}<Notice>{result.warning} Inspect the existing team panes before starting another team.</Notice>{/if}
      <p class="intro">Specialists leave findings for the lead in the shared handoff folder. For another review, ask in their pane and use <kbd>Ctrl Space</kbd> <kbd>a</kbd> <kbd>h</kbd> to bring the answer back. You press Enter to send it.</p>
      <p class="path">{result.dir}<br /><span>Brief and reports: {result.handoffs}</span></p>
      <div class="actions"><Button onclick={() => { nav.startTeam=false; nav.workTab="teams"; go("tasks"); }}>Team dashboard</Button><Button onclick={() => { result = null; goal = ""; }}>New task</Button><Button variant="primary" onclick={() => void open()} disabled={busy}>Open team window</Button></div>
    {:else}
      <p class="intro">One lead implements; specialists independently review and leave findings for the lead. Add up to seven specialists, each in its own pane in the same tmux window.</p>
      <form onsubmit={e => { e.preventDefault(); void start(); }}>
        <fieldset disabled={busy || loading}>
          <div class="preset-row"><label>Team preset<Select aria-label="Team preset" value={presetID} onchange={e => applyPreset(e)} options={[{value: "", label: "Custom team"}, ...(presets).map(p => ({value: p.id, label: String(p.name)}))]} /></label><span class="hint">Presets store roles, agents and models. Your project and shared task stay as entered.</span></div>
          <label class="project">Project
            <div class="project-input"><input bind:this={repository} bind:value={dir} oninput={() => (editedDir = true)} list="team-projects" placeholder="Choose a project directory" aria-label="Team project" spellcheck="false" required /><Button onclick={() => (picking = true)}>Find… <kbd>Ctrl F</kbd></Button></div>
            <datalist id="team-projects">{#each dirs as d}<option value={d}></option>{/each}</datalist>
          </label>
          <label>Shared task<textarea bind:this={taskInput} bind:value={goal} data-autofocus rows="3" required placeholder="What should the team build or improve? Include what a good result looks like." aria-label="Shared task"></textarea></label>
          <div class="layout" class:expanded={members.length > 3} aria-label="Team pane layout">
            {#each members as member, i}
              <section class:lead={i === 0}>
                <div class="role-heading"><span class="index">0{i + 1} / {i === 0 ? "IMPLEMENT" : "REVIEW"}</span>{#if i > 0}<Button size="sm" disabled={members.length <= 2} aria-label={`Remove specialist ${i}`} onclick={() => void removeSpecialist(i)}>Remove</Button>{/if}</div>
                {#if i === 0}<h3>Implementation lead</h3>{:else}
                  <label class="role-label"><span class="sr-only">Specialist {i} role</span><Select aria-label={`Specialist ${i} role`} bind:value={member.role} options={[...(roles.filter(r => r.id !== "lead" && !members.some((m, j) => j !== i && m.role === r.id))).map(r => ({value: r.id, label: String(r.name)}))]} /></label>
                {/if}
                <p class="focus">{roles.find(r => r.id === member.role)?.focus}</p>
                <div class="agent-fields"><label>Agent<Select aria-label={`${i === 0 ? "Lead" : `Specialist ${i}`} agent`} bind:value={member.agent} onchange={() => (member.model = "")} options={[...(AGENTS).map(a => ({value: a.id, label: String(a.name ?? '') + String(available && !available.includes(a.id) ? " · not detected" : "")}))]} /></label><label>Model<input aria-label={`${i === 0 ? "Lead" : `Specialist ${i}`} model`} bind:value={member.model} placeholder="Agent default" spellcheck="false" /></label></div>
              </section>
            {/each}
          </div>
          <div class="roster-actions"><Button data-add-specialist onclick={() => void addSpecialist()} disabled={members.length >= 8 || members.length >= roles.length}>Add specialist</Button><span>{members.length - 1} specialist{members.length === 2 ? "" : "s"} · {members.length} panes</span></div>
          <div class="preset-save"><label>Preset name<input aria-label="Preset name" bind:value={presetName} maxlength="80" placeholder="e.g. Feature development" /></label><Button disabled={!presetName.trim()} onclick={() => savePreset(false)}>Save as new preset</Button>{#if presetID}<Button onclick={() => savePreset(true)}>Update selected preset</Button><Button variant="ghost" onclick={() => (deletingPreset=true)}>Remove preset…</Button>{/if}</div>
          {#if deletingPreset}<div class="preset-row"><span class="hint">Remove the selected saved preset?</span><Button onclick={deletePreset}>Remove preset</Button><Button variant="ghost" onclick={() => (deletingPreset=false)}>Cancel</Button></div>{/if}
          {#if presetNote}<p class="hint" role="status">{presetNote}</p>{/if}
        </fieldset>
        <p class="agreement">{members.length} interactive sessions use your agent subscriptions. The lead is assigned project edits; specialists are assigned reports. Each CLI keeps its normal permissions. Larger teams tile beside the lead; tmux zoom focuses one pane.</p>
        <div class="actions"><span class="hint"><kbd>Tab</kbd> next field · <kbd>Ctrl Enter</kbd> start</span><Button type="submit" variant="primary" disabled={!canStart}>{busy ? "Starting team…" : loading ? "Loading roles…" : "Start team"}</Button></div>
      </form>
    {/if}
    {#if error}<Notice>{error}</Notice>{/if}
  </Dialog>
{/if}

<style>
  .preset-row, .preset-save { display:flex;flex-wrap:wrap;align-items:end;gap:var(--sp-5); }
  .preset-row label, .preset-save label { flex:1;min-width:calc(180px * var(--ui-scale)); }
  .preset-row .hint { flex:1;min-width:calc(200px * var(--ui-scale)); }
  .intro { color: var(--text-dim); font-size: var(--fs-sm); line-height: 1.7; margin: 0 0 var(--sp-8); }
  fieldset { border: 0; padding: 0; margin: 0; display: grid; gap: var(--sp-7); min-width: 0; }
  label { display: grid; gap: var(--sp-3); font-size: var(--fs-sm); color: var(--text-dim); min-width: 0; }
  input, textarea, label :global(.select-control) { width: 100%; min-width: 0; }
  textarea { resize: vertical; }
  .project-input { display: flex; gap: var(--sp-4); }
  .project-input input { flex: 1; }
  .layout { display: grid; grid-template-columns: 1.15fr 1fr; gap: var(--sp-5); }
  .layout section, .receipt > div { background: var(--surface-panel); border: 1px solid var(--panel-border); border-radius: var(--r-lg); padding: var(--sp-7); min-width: 0; display: flex; flex-direction: column; gap: var(--sp-4); }
  .layout .lead { grid-row: span 2; border-color: var(--accent); }
  .layout.expanded { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .layout.expanded .lead { grid-column: 1 / -1; grid-row: auto; }
  .expanded .lead .agent-fields { grid-template-columns: 1fr 1fr; }
  .role-heading, .roster-actions { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-4); }
  .roster-actions { font-size: var(--fs-xs); color: var(--text-dim); }
  .index { color: var(--accent); font: var(--fs-xs) var(--mono); }
  h3 { font-size: var(--fs-lg); margin: var(--sp-3) 0; }
  .focus { color: var(--text-dim); font-size: var(--fs-sm); line-height: 1.6; margin: 0; }
  .agent-fields { display: grid; grid-template-columns: 1fr 1fr; gap: var(--sp-4); margin-top: auto; }
  .lead .agent-fields { grid-template-columns: 1fr; }
  .agreement, .hint { color: var(--text-faint); font-size: var(--fs-xs); line-height: 1.7; }
  .agreement { margin: var(--sp-7) 0; }
  .actions { display: flex; align-items: center; justify-content: flex-end; gap: var(--sp-6); margin-top: var(--sp-7); }
  .hint { margin-right: auto; }
  .receipt { margin-bottom: var(--sp-8); }
  .receipt strong { font-size: var(--fs-lg); }
  .receipt span, .path { color: var(--text-dim); font-size: var(--fs-sm); }
  .path { overflow-wrap: anywhere; line-height: 1.8; }
  .path span { color: var(--text-faint); }
  .sr-only { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
  @media (max-width: 750px) { .layout, .layout.expanded { grid-template-columns: minmax(0, 1fr); } .layout .lead { grid-row: auto; } .lead .agent-fields { grid-template-columns: 1fr 1fr; } .actions { flex-wrap: wrap; } }
</style>

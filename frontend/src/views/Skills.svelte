<script lang="ts">
  import ReadFailure from "../lib/ui/ReadFailure.svelte";
  let readError = $state("");
  import EmptyState from "../lib/ui/EmptyState.svelte";
  import { nav } from "../lib/nav.svelte";
  import { onMount } from "svelte";
  import { AGENTS, agentName } from "../lib/agents";
  import { copySkill, skillList, type Skill } from "../lib/api/config";
  import { errText } from "../lib/api/rpc";
  import { bytes, plural } from "../lib/format";
  import Placeholder from "../lib/ui/Placeholder.svelte";
  import Button from "../lib/ui/Button.svelte";
  import Confirm from "../lib/ui/Confirm.svelte";
  import Dot from "../lib/ui/Dot.svelte";
  import Notice from "../lib/ui/Notice.svelte";
  import Panel from "../lib/ui/Panel.svelte";
  import Table from "../lib/ui/Table.svelte";

  let list = $state<Skill[]>([]);
  let confirm = $state<{ from: Skill; target: string } | null>(null);
  let note = $state("");
  let error = $state("");
  let showSystem = $state(false);
  let loaded = $state(false);

  async function load() {
    try { readError = ""; list = (await skillList()) ?? []; } catch (e) { readError = errText(e); }
    loaded = true;
  }
  onMount(load);

  // Built-ins stay in every row they share with a user skill, so a cell
  // never offers a copy that would shadow one; "show built-ins" only adds
  // the rows that are nothing but built-ins. Per agent the first skill wins,
  // the same one the backend sorts first.
  const rows = $derived.by(() => {
    const m = new Map<string, Map<string, Skill>>();
    for (const s of list) {
      if (!m.has(s.name)) m.set(s.name, new Map());
      const by = m.get(s.name)!;
      if (!by.has(s.agent)) by.set(s.agent, s);
    }
    return [...m.entries()]
      .map(([name, by]) => ({ name, by, any: [...by.values()].find((x) => !x.system) ?? [...by.values()][0] }))
      .filter((r) => showSystem || !r.any.system);
  });

  async function doCopy() {
    if (!confirm) return;
    error = "";
    try {
      const dst = await copySkill(confirm.from.agent, confirm.from.name, confirm.from.dir, confirm.target);
      note = `Copied ${confirm.from.name} to ${dst}`;
      confirm = null;
      await load();
    } catch (e) { error = errText(e); }
  }
</script>

<div class="sub">Every agent reads the same skill format, a folder with SKILL.md, from its own directories. Copying puts a
  copy in the target's personal skills folder; an existing skill of that name is never replaced, and symlinks are not
  followed.</div>
<label class="sys"><input type="checkbox" bind:checked={showSystem} /> show agents' built-in skills</label>

{#if error}<Notice>{error}</Notice>{/if}
{#if readError}<ReadFailure what="skills" error={readError} retry={load} retained={list.length>0} />{/if}
{#if note}<Notice kind="ok">{note}</Notice>{/if}

<Panel>
  <Table fixed first="42%">
    <thead><tr><th>Skill</th>{#each AGENTS as a}<th><Dot agent={a.id} gap />{a.name}</th>{/each}</tr></thead>
    <tbody>
      {#each rows as r (r.name)}
        <tr>
          <td><div class="name">{r.name}</div><div class="what" title={r.any.description}>{r.any.description}</div></td>
          {#each AGENTS as a}
            {@const s = r.by.get(a.id)}
            <td>
              {#if s}
                <span class="have" title={s.dir}>✓{s.system ? " built-in" : ""}</span>
                <div class="what">{plural(s.files, "file")} · {bytes(s.bytes)}</div>
              {:else if !r.any.system}
                <Button size="sm" onclick={() => (confirm = { from: r.any, target: a.id })}>Copy here</Button>
              {/if}
            </td>
          {/each}
        </tr>
      {:else}
        <tr><td colspan={AGENTS.length + 1}>{#if !loaded}<Placeholder>Reading every agent's skills…</Placeholder>{:else if !readError}<EmptyState compact title={showSystem ? "No skills found" : "No personal skills found"} description="Skills are folders containing SKILL.md in ~/.claude/skills, ~/.codex/skills, ~/.copilot/skills, ~/.gemini/config/skills, ~/.config/opencode/skills or ~/.agents/skills. Installed skills can be compared and copied here." action={!showSystem ? "Show built-in skills" : "New terminal"} command={showSystem ? "terminal.new" : ""} onaction={() => { if (!showSystem) showSystem = true; else nav.newTerminal = true; }} />{/if}</td></tr>
      {/each}
    </tbody>
  </Table>
</Panel>

{#if confirm}
  {@const c = confirm}
  <Confirm confirm="Copy" onconfirm={doCopy} oncancel={() => (confirm = null)}>
    {#snippet head()}<h3>Copy <span class="mono">{c.from.name}</span> from {agentName(c.from.agent)} to {agentName(c.target)}</h3>{/snippet}
    <div class="sub">{plural(c.from.files, "file")} ({bytes(c.from.bytes)}) from <span class="mono">{c.from.dir}</span> into
      {agentName(c.target)}'s personal skills folder. Instructions written for one agent may name tools the other calls
      differently; read the copy once it is there.</div>
  </Confirm>
{/if}

<style>
  .sub { color: var(--text-faint); font-size: var(--fs-sm); max-width: calc(760px * var(--ui-scale)); }
  .sys { color: var(--text-faint); font-size: var(--fs-sm); display: flex; gap: var(--sp-3); align-items: center; }
  .name { color: var(--text); font-weight: 600; }
  .what { color: var(--text-faint); font-size: var(--fs-xs); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .have { color: var(--ok); }
</style>

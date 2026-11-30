<script lang="ts">
  import ReadFailure from "../lib/ui/ReadFailure.svelte";
  let readError = $state("");
  import EmptyState from "../lib/ui/EmptyState.svelte";
  import { nav } from "../lib/nav.svelte";
  import { onMount } from "svelte";
  import { AGENTS, agentName } from "../lib/agents";
  import { applyMCPCopy, mcpServers, planMCPCopy, type MCPCopy, type MCPServer } from "../lib/api/config";
  import { errText } from "../lib/api/rpc";
  import Button from "../lib/ui/Button.svelte";
  import Code from "../lib/ui/Code.svelte";
  import Confirm from "../lib/ui/Confirm.svelte";
  import Dot from "../lib/ui/Dot.svelte";
  import Notice from "../lib/ui/Notice.svelte";
  import Panel from "../lib/ui/Panel.svelte";
  import Table from "../lib/ui/Table.svelte";
  import Placeholder from "../lib/ui/Placeholder.svelte";

  let servers = $state<MCPServer[]>([]);
  let errors = $state<string[]>([]);
  let plan = $state<(MCPCopy & { from: MCPServer }) | null>(null);
  let note = $state("");
  let error = $state("");
  let loaded = $state(false);

  async function load() {
    try { readError = "";
      const r = await mcpServers();
      servers = r.servers ?? [];
      errors = r.errors ?? [];
    } catch (e) { readError = errText(e); }
    loaded = true;
  }
  onMount(load);

  // One row per server name; user-scope servers first, then project ones.
  const rows = $derived.by(() => {
    const m = new Map<string, Map<string, MCPServer>>();
    for (const s of servers) {
      const key = s.scope === "user" ? s.name : `${s.name}\u0000${s.scope}`;
      if (!m.has(key)) m.set(key, new Map());
      m.get(key)!.set(s.agent, s);
    }
    return [...m.entries()].map(([key, by]) => ({ key, by, any: [...by.values()][0] }))
      .sort((a, b) => Number(a.any.scope !== "user") - Number(b.any.scope !== "user") || a.any.name.localeCompare(b.any.name));
  });

  async function copy(from: MCPServer, target: string) {
    error = ""; note = "";
    try { plan = { ...(await planMCPCopy(from.agent, from.name, from.scope, target)), from }; } catch (e) { error = errText(e); }
  }

  async function apply() {
    if (!plan?.token) return;
    try {
      await applyMCPCopy(plan.token);
      note = `Added ${plan.from.name} to ${agentName(plan.target)} (${plan.file})${plan.creates ? "" : "; the old file is kept beside it as a .hivemind-*.bak"}`;
      plan = null;
      await load();
    } catch (e) { error = errText(e); }
  }

  async function copyCommand() {
    if (!plan?.command) return;
    try { await navigator.clipboard.writeText(plan.command); note = "Command copied"; } catch { note = plan.command; }
  }

  function describe(s: MCPServer) {
    return s.transport === "stdio" ? [s.command, ...(s.args ?? [])].join(" ") : s.url ?? "";
  }
</script>

<div class="sub">Every MCP server each agent is configured with, read from each one's own config. Values of environment
  variables and headers are masked here and never sent to this window.</div>

{#each errors as e}<Notice>{e}</Notice>{/each}
{#if error}<Notice>{error}</Notice>{/if}
{#if readError}<ReadFailure what="MCP configuration" error={readError} retry={load} retained={servers.length>0} />{/if}
{#if note}<Notice kind="ok">{note}</Notice>{/if}

<Panel>
  <Table fixed first="40%">
    <thead><tr><th>Server</th>{#each AGENTS as a}<th><Dot agent={a.id} gap />{a.name}</th>{/each}</tr></thead>
    <tbody>
      {#each rows as r (r.key)}
        <tr>
          <td>
            <div class="name">{r.any.name}</div>
            <div class="what mono" title={describe(r.any)}>{r.any.transport} · {describe(r.any)}</div>
            {#if r.any.scope !== "user"}<div class="what">project {r.any.scope}</div>{/if}
          </td>
          {#each AGENTS as a}
            {@const s = r.by.get(a.id)}
            <td>
              {#if s}
                <span class="have">✓ {s.transport}</span>
                {#if Object.keys(s.env ?? {}).length}<div class="what">env: {Object.keys(s.env ?? {}).join(", ")}</div>{/if}
              {:else if r.any.scope === "user"}
                <Button size="sm" onclick={() => copy(r.any, a.id)}>Copy here</Button>
              {:else}
                <span class="what">project-scoped in {agentName(r.any.agent)}</span>
              {/if}
            </td>
          {/each}
        </tr>
      {:else}
        <tr><td colspan={AGENTS.length + 1}>{#if !loaded}<Placeholder>Reading every agent's MCP config…</Placeholder>{:else if !readError}<EmptyState compact title="No MCP servers configured" description="Configure a server through your agent CLI. It will appear here for comparison and previewed copying to other agents." action="New terminal" command="terminal.new" onaction={() => (nav.newTerminal = true)} />{/if}</td></tr>
      {/each}
    </tbody>
  </Table>
</Panel>

{#if plan}
  {@const p = plan}
  {#snippet head()}<h3>Copy <span class="mono">{p.from.name}</span> from {agentName(p.from.agent)} to {agentName(p.target)}</h3>{/snippet}
  {#snippet secrets()}
    {#if p.secrets}
      <Notice kind="warn">⚠ This server carries secret values ({Object.keys(p.from.env ?? {}).concat(Object.keys(p.from.headers ?? {})).join(", ")}).
        {p.command ? "The command shows them masked; fill in the real values." : `They will be written into ${p.file} as they are in the source.`}</Notice>
    {/if}
  {/snippet}
  {#if p.command}
    <Confirm {head} confirm="Copy command" cancel="Close" onconfirm={copyCommand} oncancel={() => (plan = null)}>
      {@render secrets()}
      <div class="sub">{p.preview}</div>
      <Code text={p.command} />
    </Confirm>
  {:else}
    <Confirm {head} confirm="Write it" onconfirm={apply} oncancel={() => (plan = null)}>
      {@render secrets()}
      <div class="sub">{p.creates ? `Creates ${p.file}.` : `Appends to ${p.file}; everything already in it stays as it is, and a backup is written first.`}
        Secrets show masked below; the real values are written.</div>
      <Code text={p.preview} />
    </Confirm>
  {/if}
{/if}

<style>
  .sub { color: var(--text-faint); font-size: var(--fs-sm); max-width: calc(760px * var(--ui-scale)); }
  .name { color: var(--text); font-weight: 600; }
  .what { color: var(--text-faint); font-size: var(--fs-xs); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .have { color: var(--ok); }
</style>

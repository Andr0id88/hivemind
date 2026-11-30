<script lang="ts">
  import { instructionVersions, type InstructionAudit, type Entry } from "../api/knowledge";
  import { errText } from "../api/rpc";
  import { agentName } from "../agents";
  import Button from "../ui/Button.svelte";
  let { audit = [], entries = [] }: { audit?: InstructionAudit[]; entries?: Entry[] } = $props();
  let versions = $state<Record<string,string>>({}), error = $state(""), busy = $state(false);
  async function checkVersions() { busy = true; error = ""; try { versions = await instructionVersions(); } catch(e) { error = errText(e); } finally { busy = false; } }
  const labels: Record<string,string> = {expected:"Expected to load",ignored:"Ignored directly",missing:"Missing",unknown:"Needs verification"};
</script>

<details class="audit">
  <summary>Compare Claude & Codex <span>Instructions, discovery and workflows</span></summary>
  <div class="intro"><p>This is a disk audit. Matching files do not prove that a running agent loaded them. Start a fresh session to pick up changes.</p><Button size="sm" disabled={busy} onclick={checkVersions}>{busy ? "Checking…" : "Check CLI versions"}</Button></div>
  {#if error}<p role="alert">{error}</p>{/if}
  <div class="agents">
    {#each audit as item}
      <section aria-label={`${agentName(item.agent)} instruction audit`}>
        <h3>{agentName(item.agent)} <span>{versions[item.agent] || (item.agent in versions ? "Version unavailable" : "Version not checked")}</span></h3>
        <p class="mode">{item.mode}</p>
        {#each item.files as file}
          <div class="file"><strong class:expected={file.state === "expected"}>{labels[file.state] ?? file.state}</strong><code>{file.path}</code><p>{file.reason}</p></div>
        {/each}
        <details class="limits"><summary>How this was determined</summary>{#each item.notes as note}<p>{note}</p>{/each}</details>
      </section>
    {/each}
  </div>
  <details class="workflows"><summary>Workflow availability</summary>
    <p>Local skill files are listed below. A shared file can still require agent-specific tools. Plugin installation, authentication and activation are managed separately by each agent.</p>
    {#each entries.filter(e => e.kind === "skills" && e.path.endsWith("SKILL.md")) as entry}
      <div class="skill"><span>{entry.name}</span><span>{(entry.agents ?? []).map(agentName).join(" · ") || "No agent detected"}</span></div>
    {:else}<p>No local skill entry points were found in this scope.</p>{/each}
  </details>
</details>

<style>
  .audit { border: 1px solid var(--border-soft); border-radius: var(--r-lg); background: var(--surface-panel); padding: var(--sp-5) var(--sp-7); }
  summary { cursor: pointer; min-height: var(--control-h); align-content: center; color: var(--text); font-size: var(--fs-sm); }
  summary span, h3 span { color: var(--text-dim); font-size: var(--fs-xs); font-weight: normal; margin-left: var(--sp-4); }
  .intro { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--sp-4); }
  p { color: var(--text-dim); font-size: var(--fs-xs); line-height: 1.6; }
  .intro p { flex: 1; min-width: 200px; }
  .agents { display: grid; grid-template-columns: repeat(2,minmax(0,1fr)); gap: var(--sp-7); margin-top: var(--sp-5); }
  h3 { font-size: var(--fs-md); margin: 0; }
  .mode, code { overflow-wrap: anywhere; }
  .file { border-top: 1px solid var(--border-soft); padding: var(--sp-4) 0; }
  .file strong { display: block; color: var(--text-dim); font-size: var(--fs-xs); }
  .file strong.expected { color: var(--ok); }
  code { display: block; font-size: var(--fs-xs); margin: var(--sp-2) 0; white-space: normal; }
  .file p { margin: 0; }
  .skill { display: flex; flex-wrap: wrap; justify-content: space-between; gap: var(--sp-3); font-size: var(--fs-xs); padding: var(--sp-3) 0; border-top: 1px solid var(--border-soft); }
  .skill span:last-child { color: var(--text-dim); }
  @media(max-width:760px) { .agents { grid-template-columns: 1fr; } summary span { display:block; margin-left:0; } }
</style>

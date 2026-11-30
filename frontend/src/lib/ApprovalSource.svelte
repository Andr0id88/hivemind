<script lang="ts">
  import type { ApprovalSource } from "./api/approvals";
  import Button from "./ui/Button.svelte";
  import { agentName } from "./agents";
  let { source: s, onedit }: { source: ApprovalSource; onedit?:()=>void } = $props();
  const statuses: Record<string, string> = { readable: "Read", missing: "Missing", empty: "Empty", unreadable: "Cannot read", unsupported: "Source only" };
  const scopes: Record<string, string> = { global: "Global · personal", project: "Project", managed: "Managed source", "project locations": "Project locations · stored in personal config", "inactive legacy": "Inactive legacy file" };
  const decisions = { allow: "Allow", ask: "Ask", deny: "Deny" };
</script>

<article class="source" aria-label={`${agentName(s.agent)} ${s.path}`}>
  <header><strong>{agentName(s.agent)}</strong><span class="scope">{scopes[s.scope] ?? s.scope}</span><span class="status" class:problem={s.status === "unsupported" || s.status === "unreadable"}>{statuses[s.status] ?? s.status}</span></header>
  {#if onedit}<Button size="sm" onclick={onedit}>Edit command rules</Button>{/if}
  <code class="path">{s.path}</code>
  {#if s.resolved}<p class="muted">Link resolves to <code>{s.resolved}</code></p>{/if}
  <p class="message">{s.message}</p>
  {#if s.status !== "missing"}<p class="reload"><strong>Session:</strong> {s.reload}</p>{/if}
  {#each s.context as item}<p class="context"><code>{item.key}</code> = <code>{item.value}</code></p>{/each}
  {#if s.rules.length}
    <ul class="rules">
      {#each s.rules as rule}
        <li>
          <div class="rule-heading"><span class="decision" class:allow={rule.decision === "allow"} class:ask={rule.decision === "ask"} class:deny={rule.decision === "deny"}>{decisions[rule.decision]}</span><code class="pattern">{rule.pattern}</code></div>
          <p>{rule.explanation}</p>
          {#if rule.project}<p class="location"><strong>Project:</strong> <code>{rule.project}</code></p>{/if}
          <p class="attribution">{rule.locator}{#if rule.nativeDecision !== rule.decision}{" · Native decision: "}<code>{rule.nativeDecision}</code>{/if}</p>
        </li>
      {/each}
    </ul>
  {:else if s.status === "readable"}<p class="muted">No recognized command rules in this source for the selected scope.</p>{/if}
  {#if s.revision}
    <details class="raw"><summary>Read source <span>· {s.format}</span></summary>
      <p class="muted">Read-only snapshot. Source can include private configuration. Refresh to read external changes.</p>
      <!-- svelte-ignore a11y_no_noninteractive_tabindex (scrollable source needs keyboard access) -->
      <pre tabindex="0" aria-label={`Source contents: ${s.path}`}>{s.text || "(empty file)"}</pre>
      <p class="revision">Revision (SHA-256): <code>{s.revision}</code></p>
    </details>
  {/if}
</article>

<style>
  .source { min-width: 0; padding: var(--sp-8); border: 1px solid var(--border-soft); border-radius: var(--r-md); background: var(--bg-panel); font-size: var(--fs-sm); line-height: 1.6; overflow-wrap: anywhere; }
  header { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--sp-4); margin-bottom: var(--sp-4); }
  .scope { color: var(--text-dim); }
  .status { margin-left: auto; color: var(--text-dim); }
  .problem { color: var(--warn); }
  .path { display: block; color: var(--text); }
  p { margin: var(--sp-4) 0; }
  .message, .muted, .reload, .attribution, .revision { color: var(--text-dim); }
  .reload { padding-top: var(--sp-2); }
  code, pre { font-family: var(--mono); font-size: inherit; white-space: pre-wrap; overflow-wrap: anywhere; word-break: break-word; }
  .rules { list-style: none; padding: 0; margin: var(--sp-6) 0; }
  li { padding: var(--sp-6) 0; border-top: 1px solid var(--border-soft); }
  .rule-heading { display: flex; align-items: baseline; gap: var(--sp-4); flex-wrap: wrap; }
  .pattern { flex: 1; min-width: 0; flex-basis: 60%; }
  .decision { font-weight: 600; padding: 0 var(--sp-4); border-radius: var(--r-sm); background: var(--bg-hover); }
  .allow { color: var(--ok); } .ask { color: var(--warn); } .deny { color: var(--error); }
  .attribution, .revision { font-size: var(--fs-xs); }
  .raw { margin-top: var(--sp-6); border-top: 1px solid var(--border-soft); }
  summary { cursor: pointer; padding: var(--sp-4) 0; min-height: var(--control-h); }
  summary span { color: var(--text-dim); }
  summary:focus-visible, pre:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
  pre { max-height: 50vh; overflow: auto; background: var(--bg-input); color: var(--text); border: 1px solid var(--border-soft); border-radius: var(--r-sm); padding: var(--sp-6); margin: var(--sp-4) 0; tab-size: 2; }
</style>

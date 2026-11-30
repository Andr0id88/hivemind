<script lang="ts">
  import type { Snippet } from "svelte";
  import { nav } from "../nav.svelte";
  import WorkspaceAtmosphere from "../WorkspaceAtmosphere.svelte";
  import Icon from "./Icon.svelte";
  import WordTitle from "./WordTitle.svelte";
  import { project } from "../project.svelte";
  import ContextHelp from "./ContextHelp.svelte";
  import { keys } from "../keys/keys.svelte";
  import { label } from "../keys/bindings";

  let { title, sub, help, actions, compact = false, scopeInline=false }: { title: string; sub?: Snippet | string; help?: Snippet | string; actions?: Snippet; compact?: boolean;scopeInline?:boolean } = $props();
</script>

<header class="view-header" class:compact class:scope-inline={scopeInline}>
  <div class="identity">
    <div class="eyebrow"><Icon name={nav.view} /><span>Hivemind</span><span class="slash">/</span><span>Workspace</span></div>
    <h2><WordTitle text={title} /></h2>
    {#if typeof sub === "string"}<div class="sub">{sub}</div>{:else if sub}<div class="sub">{@render sub()}</div>{/if}
    {#if ["hive", "overview", "tasks", "sessions", "commands", "analytics"].includes(nav.view)}<button class="scope" onclick={() => (nav.projectPicker = true)} title={project.dir || "All projects"} aria-label={`Choose project scope: ${project.dir || "All projects"}`}><span class="scope-copy"><span class="scope-label">Project scope</span><strong>{project.dir ? project.dir.split("/").pop() || "/" : "All projects"}</strong></span>{#if keys.keysFor('project.choose')[0]}<kbd aria-hidden="true">{label(keys.keysFor('project.choose')[0])}</kbd>{/if}<span class="scope-chevron" aria-hidden="true">⌄</span></button>{/if}
    {#if help}<ContextHelp>{#if typeof help === "string"}{help}{:else}{@render help()}{/if}</ContextHelp>{/if}
  </div>
  <div class="art"><WorkspaceAtmosphere view={nav.view} paused={nav.preview || nav.help || nav.palette || nav.startTeam || nav.projectPicker || nav.issueDialog || nav.newTerminal || nav.continueTerminal || !!nav.agentMenu || !!nav.picker} /></div>
  {#if actions}<div class="actions">{@render actions()}</div>{/if}
</header>

<style>
  .view-header { position: relative; display: grid; grid-template-columns: minmax(0, 1fr) min(26%, calc(264px * var(--ui-scale))); column-gap: var(--sp-12); min-width: 0; border-bottom: 1px solid var(--header-border); padding-bottom: var(--sp-8); }
  .identity { align-self: start; min-width: 0; padding: var(--sp-8) 0; }
  .eyebrow { display: flex; align-items: center; gap: var(--sp-4); color: var(--text-faint); font: var(--fs-2xs) var(--mono); letter-spacing: .16em; text-transform: uppercase; margin-bottom: var(--sp-10); }
  .eyebrow :global(.icon) { color: var(--accent); }
  .slash { color: var(--border); }
  h2 { margin: 0; font-weight: 400; }
  .scope { display:inline-flex;align-items:center;gap:var(--sp-5);max-width:100%;margin-top:var(--sp-5);padding:var(--sp-3) var(--sp-5);font:var(--fs-xs) var(--font);color:var(--text-dim);border:1px solid var(--border);border-radius:var(--r-md);background:var(--surface-button);cursor:pointer;text-align:left; }
  .scope:hover { border-color:var(--accent);background:var(--bg-hover); }
  .scope:focus-visible { outline:2px solid var(--accent);outline-offset:2px; }
  .scope-copy { display:flex;flex-direction:column;min-width:0;gap:var(--sp-1); }
  .scope-label { font:var(--fs-2xs) var(--mono);letter-spacing:.08em;text-transform:uppercase;color:var(--text-faint); }
  .scope strong { font-size:var(--fs-sm);font-weight:500;color:var(--text);overflow-wrap:anywhere; }
  .scope kbd { flex:none;color:var(--text-faint);font:var(--fs-2xs) var(--mono); }
  .scope-chevron { flex:none;color:var(--text-faint); }
  @media(max-width:600px) { .scope kbd { display:none; } }
  .sub { color: var(--text-dim); font-size: var(--fs-sm); max-width: calc(700px * var(--ui-scale)); line-height: 1.65; margin-top: var(--sp-8); }
  /* Keep the image and its animated overlays on the same 3:2 canvas.
     Dock the whole canvas beside the title, independent of subtitle height. */
  .art { position: relative; width: 100%; aspect-ratio: 3 / 2; overflow: hidden; align-self: start; justify-self: end; mix-blend-mode: screen; }
  .actions { grid-column: 1 / -1; display: flex; align-items: center; justify-content: flex-end; flex-wrap: wrap; gap: var(--sp-4); padding-top: var(--sp-5); }
  .view-header::after { content: ""; position: absolute; left: 0; bottom: -1px; width: var(--sp-20); height: 1px; background: var(--accent); }
  @container workspace (max-width: 800px) {
    .view-header { column-gap: var(--sp-6); grid-template-columns: minmax(0, 1fr) 25%; }
    .identity { --heading-height: calc(26px * var(--ui-scale)); }
    .eyebrow { letter-spacing: .08em; gap: var(--sp-3); margin-bottom: var(--sp-6); }
    .eyebrow span:last-child, .slash { display: none; }
    .actions { justify-content: flex-start; }
  }
  .compact { grid-template-columns: minmax(0, 1fr) auto; align-items: center; }
  .compact .art,.compact .eyebrow { display: none; }
  .compact .identity { padding: 0; --heading-height: calc(26px * var(--ui-scale)); }
  .compact .sub { margin-top: var(--sp-4); }
  .compact .actions { grid-column: auto; padding-top: 0; }
  .compact.scope-inline .identity{display:grid;grid-template-columns:minmax(0,1fr) auto;column-gap:var(--sp-6)}
  .compact.scope-inline h2,.compact.scope-inline .sub{grid-column:1}
  .compact.scope-inline .scope{grid-column:2;grid-row:1 / span 2;align-self:end;margin-top:0}
  @container workspace (max-width:650px){.compact.scope-inline .identity{display:block}.compact.scope-inline .scope{margin-top:var(--sp-5)}}
  @media (max-width: 850px) { .compact { grid-template-columns: 1fr; } .compact .actions { padding-top: var(--sp-4); justify-content: flex-start; } }
</style>

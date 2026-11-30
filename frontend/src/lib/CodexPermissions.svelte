<script lang="ts">
  import Select from './ui/Select.svelte';
  import { permissionPreview, type PermissionMode, type PermissionSummary } from "./api/permissions";
  import { settings } from "./settings.svelte";
  import { errText } from "./api/rpc";
  import Button from "./ui/Button.svelte";
  let { dir, value = $bindable<PermissionMode>(""), blocked = $bindable(true), reading = $bindable(true), allowSaveDefault=true, compact=false }: {dir: string; value?: PermissionMode; blocked?: boolean;
    /** True while the permissions are being read: blocked for now, not refused. */
    reading?: boolean; allowSaveDefault?:boolean;
    /** One line in a launch dialog: the explanation and actions sit behind the expander. */
    compact?: boolean} = $props();
  let data = $state<PermissionSummary | null>(null), loading = $state(true), error = $state(""), saved = $state("");
  let refresh = $state(0), expanded = $state(false);
  const selected = $derived(value || data?.mode || settings.get<PermissionMode>("defaults.codex_permissions", "configured"));
  $effect(() => {
    const folder = dir.trim(), mode = value, revision = refresh;
    void revision;
    // Another launch panel or Settings can change the saved choice while open.
    settings.get("defaults.codex_permissions", "configured");
    let cancelled = false; loading = true; blocked = true; error = ""; data = null;
    const timer = setTimeout(() => {
      permissionPreview(folder, mode).then(result => { if (!cancelled) { loading = false; if (!result) { error = "Permission preview unavailable"; blocked = true; return; } data = result; blocked = !!result.error; } }, e => { if (!cancelled) { error = errText(e); loading = false; blocked = true; } });
    }, 150);
    return () => { cancelled = true; clearTimeout(timer); };
  });
  // What the launch will ask for, short enough for one line.
  const brief = $derived((data?.fields ?? []).filter(f => f.key === "reviewer" || f.key === "sandbox").map(f => f.value).join(" · ") || data?.source || "");
  $effect(() => { reading = loading; });
  async function saveDefault() {
    saved = "";
    await settings.set("defaults.codex_permissions", selected);
    if (!settings.errors["defaults.codex_permissions"]) { saved = "Saved for future Codex terminal sessions."; value = ""; refresh++; }
  }
</script>
{#snippet explain()}<p>{selected === "configured" ? "Inherit Codex configuration. This can enable automatic review or broader access; inspect the guardrails below." : selected === "automatic" ? "Request workspace access with automatic review of eligible approval requests. It does not review every command and may use additional model calls." : "Request workspace access and human review of eligible approval requests. Actions already allowed inside the sandbox can proceed without a prompt."}</p>{/snippet}
{#snippet actions()}
  <div class="actions">
    <Button size="sm" disabled={loading} onclick={() => refresh++}>Refresh permissions</Button>
    {#if value}<Button size="sm" onclick={() => {value = ""; saved = "";}}>Use saved default</Button>{/if}
    {#if allowSaveDefault}<Button size="sm" disabled={loading || blocked || settings.source("defaults.codex_permissions") === "toml"} onclick={saveDefault}>Save choice as default</Button>{/if}
  </div>
{/snippet}
<section class="permissions" class:compact aria-label="Codex permissions">
  <div class="line">
    <label>{compact ? "Permissions" : "Codex permissions"}
      <Select aria-label="Codex permissions choice" value={selected} onchange={e => {value = e as PermissionMode; saved = "";}} options={[{value: "configured", label: "Use configured defaults"}, {value: "automatic", label: "Automatic review"}, {value: "ask", label: "Ask me"}]} />
    </label>
    {#if compact}<span class="brief" role="status">{loading ? "Reading launch permissions…" : brief}</span>{/if}
  </div>
  {#if !compact}{@render explain()}{#if loading}<p role="status">Reading launch permissions…</p>{/if}{/if}
  {#if error || data?.error}<p class="error" role="alert">{error || data?.error}</p>{/if}
  {#if data}
    {#if !compact}<p class="source">Choice from {data.source}. {data.capability?.version || "CLI version unknown"}.</p>{/if}
    <details bind:open={expanded}><summary>Guardrails and sources</summary>
      {#if compact}{@render explain()}<p class="source">Choice from {data.source}. {data.capability?.version || "CLI version unknown"}.</p>{/if}
      <p>Requested and locally configured values are shown below. The full effective policy is known only to Codex at launch.</p>
      <dl>{#each data.fields ?? [] as field (field.key)}<div><dt>{field.label} <span>{field.state}</span></dt><dd>{field.value}<small>{field.source}</small></dd></div>{/each}</dl>
      {#each data.warnings ?? [] as warning}<p>{warning}</p>{/each}
      {#if compact}{@render actions()}{/if}
    </details>
  {/if}
  <!-- Without a reading there is no expander: Refresh stays reachable. -->
  {#if !compact || !data}{@render actions()}{/if}
  {#if settings.source("defaults.codex_permissions") === "toml" && (!compact || expanded)}<p>Saved default is pinned in {settings.path}. This session choice can still override it.</p>{/if}
  {#if settings.errors["defaults.codex_permissions"]}<p class="error" role="alert">{settings.errors["defaults.codex_permissions"]}</p>{/if}
  {#if saved}<p role="status">{saved}</p>{/if}
</section>
<style>
  .permissions { grid-column:1 / -1; min-width:0; padding:var(--sp-5); border:1px solid var(--border-soft); border-radius:var(--r-md); background:var(--bg-panel); }
  label { display:flex; flex-wrap:wrap; align-items:center; gap:var(--sp-4); color:var(--text); font-size:var(--fs-sm); }
  label :global(.select-control) { max-width:100%; min-width:0; }
  p,small,summary { font-size:var(--fs-xs); line-height:1.6; color:var(--text-dim); overflow-wrap:anywhere; }
  summary { cursor:pointer; min-height:var(--control-h); align-content:center; }
  .actions { display:flex; flex-wrap:wrap; gap:var(--sp-3); }
  dl { margin:var(--sp-3) 0; font-size:var(--fs-xs); }
  dl > div { padding-block:var(--sp-3); border-top:1px solid var(--border-soft); }
  dt { color:var(--text); } dt span { color:var(--text-dim); margin-left:var(--sp-3); }
  dd { margin:var(--sp-2) 0 0; overflow-wrap:anywhere; color:var(--text); }
  small { display:block; }
  .error { color:var(--error); }
  .line { display:flex; flex-wrap:wrap; align-items:center; gap:var(--sp-3) var(--sp-6); }
  .brief { min-width:0; margin-left:auto; font-size:var(--fs-xs); color:var(--text-dim); overflow-wrap:anywhere; }
  .compact { padding:var(--sp-3) var(--sp-5); }
  .compact p { margin:var(--sp-3) 0; }
  .compact summary { min-height:var(--control-h-sm); }
  .compact details .actions { margin-bottom:var(--sp-3); }
</style>

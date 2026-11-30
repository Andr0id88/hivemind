<script lang="ts">
  import { onMount } from "svelte";
  import { health, type InstallHealthReport } from "./api/installhealth";
  import { errText } from "./api/rpc";
  import { ago } from "./format";
  import Button from "./ui/Button.svelte";
  import Notice from "./ui/Notice.svelte";

  let report = $state<InstallHealthReport | null>(null);
  let busy = $state(false), error = $state("");
  let now = $state(Date.now());
  const labels = { ok: "Ready", warn: "Check", error: "Problem", missing: "Not set up", optional: "Not set up (optional)", unknown: "Not checked" };
  async function refresh() {
    if (busy) return;
    busy = true; error = "";
    try { report = await health.get(); now = Date.now(); }
    catch (e) { error = errText(e); }
    finally { busy = false; }
  }
  onMount(() => { void refresh(); });
</script>

<div class="health" aria-busy={busy}>
  <div class="intro">
    <div><h4>Installation health</h4><p>Read local setup and the latest scan results. These checks do not run agents or change configuration.</p></div>
    <Button onclick={refresh} disabled={busy}>{busy ? "Checking…" : "Refresh checks"}</Button>
  </div>
  {#if error}<Notice>{error}{report ? " Showing the last successful checks." : " Retry to read installation health."}</Notice>{/if}
  {#if !report && busy}<p role="status">Reading installation health…</p>{/if}
  {#if report}
    <p class="checked">Checked <time datetime={report.checkedAt}>{new Date(report.checkedAt).toLocaleString()}</time>.
      {report.lastScan ? `Last transcript scan ${ago(report.lastScan, now)}.` : "No transcript scan has completed yet."}</p>
    <ul class="checks" aria-label="Installation checks">
      {#each report.items as item (item.id)}
        <li data-check={item.id}>
          <div class="heading"><h5>{item.label}</h5><span class="status {item.status}">{labels[item.status]}</span></div>
          <p>{item.detail}</p>
          {#if item.path}<code>{item.path}</code>{/if}
          {#if item.updatedAt}<p class="age">{item.id === "cache" ? "Last cache write" : "Last checked"} {ago(item.updatedAt, now)} <span>({new Date(item.updatedAt).toLocaleString()})</span>.</p>{/if}
          {#if item.action}<p class="action">{item.action}</p>{/if}
        </li>
      {/each}
    </ul>
  {/if}
</div>

<style>
  .health { padding-block: var(--sp-8); display: grid; gap: var(--sp-6); min-width: 0; overflow-wrap: anywhere; }
  .intro { display: flex; flex-wrap: wrap; align-items: start; gap: var(--sp-6); }
  .intro > div { flex: 1 1 calc(240px * var(--ui-scale)); min-width: 0; }
  h4 { margin: 0 0 var(--sp-3); font-size: var(--fs-md); }
  p { margin: 0; font-size: var(--fs-sm); color: var(--text-dim); line-height: 1.6; }
  .checked, .age { font-size: var(--fs-xs); color: var(--text-faint); }
  .checks { margin: 0; padding: 0; list-style: none; }
  li { padding-block: var(--sp-6); border-top: 1px solid var(--border-soft); display: grid; gap: var(--sp-3); }
  .heading { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--sp-4); }
  h5 { margin: 0; font-size: var(--fs-sm); font-weight: 600; flex: 1 1 auto; }
  .status { font-size: var(--fs-xs); color: var(--text-faint); }
  .status.ok { color: var(--ok); }
  .status.warn, .status.missing { color: var(--warn); }
  .status.error { color: var(--error); }
  code { white-space: normal; font-size: var(--fs-xs); color: var(--text-dim); }
  .action { color: var(--text); }
</style>

<script lang="ts">
  // How each agent's tasks ended, by kind of work and language: what the
  // board's router weighs next to quota once there is enough of it.
  import { onMount } from "svelte";
  import { agentName } from "./agents";
  import { resetRecord, trackRecord, type TrackRecord } from "./api/record";
  import { errText } from "./api/rpc";
  import Button from "./ui/Button.svelte";
  import Confirm from "./ui/Confirm.svelte";
  import Dot from "./ui/Dot.svelte";
  import Notice from "./ui/Notice.svelte";
  import Panel from "./ui/Panel.svelte";
  import Placeholder from "./ui/Placeholder.svelte";

  let rec = $state<TrackRecord | null>(null);
  let error = $state("");
  let asking = $state(false);

  async function load() {
    try { rec = await trackRecord(); error = ""; } catch (e) { error = errText(e); }
  }
  // Again now and then: a merge or a discard in the list above changes it.
  onMount(() => {
    load();
    const t = setInterval(load, 15000);
    return () => clearInterval(t);
  });

  async function reset() {
    try { await resetRecord(); asking = false; await load(); } catch (e) { error = errText(e); }
  }

  // Per agent and kind: any language first, then each language.
  const rows = $derived([...(rec?.rows ?? [])].sort((a, b) =>
    a.agent.localeCompare(b.agent) || a.kind.localeCompare(b.kind) || (a.lang === "" ? -1 : b.lang === "" ? 1 : b.total - a.total)));
  const since = $derived(rec?.since && !rec.since.startsWith("0001") ? new Date(rec.since).toLocaleDateString([], { day: "numeric", month: "short", year: "numeric" }) : "");
</script>

<Panel title="Track record" hint="How tasks ended locally, by kind of work and repository language. Merge ratios are recorded outcomes, not code-quality scores. Routing uses them alongside quota when there is enough matching history.">
  {#if error}<Notice>{error}</Notice>{/if}
  {#if !rec}
    {#if !error}<Placeholder>Reading the record…</Placeholder>{/if}
  {:else if !rows.length}
    <Placeholder>No task has ended yet{since ? ` since the reset on ${since}` : ""}: merge or discard one and it counts here.</Placeholder>
  {:else}
    <!-- svelte-ignore a11y_no_noninteractive_tabindex (Keyboard focus lets users scroll the table when its columns exceed the panel.) -->
    <div class="records" role="region" aria-label="Recorded task outcomes" tabindex="0"><table>
      <thead><tr><th>Agent</th><th>Kind</th><th>Language</th><th class="n">Merged</th><th class="bar"></th></tr></thead>
      <tbody>
        {#each rows as r (r.agent + r.kind + r.lang)}
          <tr class:short={!r.counted} class:inlang={r.lang !== ""}>
            <td>{#if r.lang === ""}<Dot agent={r.agent} /> {agentName(r.agent)}{/if}</td>
            <td>{r.lang === "" ? r.kind : ""}</td>
            <td>{r.lang || "any language"}</td>
            <td class="n">{r.merged} of {r.total}</td>
            <td class="bar"><span class="track"><span class="fill" style="width: {(r.merged / r.total) * 100}%"></span></span></td>
          </tr>
        {/each}
      </tbody>
    </table></div>
    <details class="policy"><summary>How routing uses these outcomes</summary>
    <p class="sub">With at least {rec.min} ended tasks for each choice, a merge rate at least 25 percentage points higher can outweigh quota. If the quota choice has no matching history, an alternative needs at least 9 ended tasks and at least 8/9 merged, and both must have known healthy quota. One to four ended tasks is not treated as no history.</p>
    <p class="sub">The repository's language is considered first, then any language. Equal eligible rates keep the quota advantage, then provider ID, for the no-history exception. Faded rows have fewer than {rec.min} ended tasks. Unclassified work uses quota only.{since ? ` Counting since ${since}.` : ""}</p>
    <p class="sub">Reviews and failed checks remain separate evidence in task and pipeline details. They do not add a routing penalty or erase a recorded merge.</p>
    </details>
  {/if}
  {#if rec}
    {#if asking}
      <Confirm confirm="Start the record again" onconfirm={reset} oncancel={() => (asking = false)}>
        {#snippet head()}<h3>Reset the track record?</h3>{/snippet}
        <p class="sub">Tasks that ended before now stop counting; routing is by quota alone until there is new history. The tasks themselves are not touched.</p>
      </Confirm>
    {:else}
      <div class="acts"><Button size="sm" onclick={() => (asking = true)} disabled={!rows.length}>Reset…</Button></div>
    {/if}
  {/if}
</Panel>

<style>
  .records { max-width: 100%; overflow-x: auto; }
  .records:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  table { width: 100%; border-collapse: collapse; font-size: var(--fs-sm); }
  th { text-align: left; color: var(--text-faint); font-weight: 500; font-size: var(--fs-xs); padding: var(--sp-2) var(--sp-4); border-bottom: 1px solid var(--border-soft); }
  td { padding: var(--sp-2) var(--sp-4); border-bottom: 1px solid var(--border-soft); color: var(--text-dim); }
  .n { text-align: right; font-variant-numeric: tabular-nums; white-space: nowrap; }
  .bar { width: 30%; }
  .track { display: block; height: calc(6px * var(--ui-scale)); border-radius: var(--r-sm); background: var(--track); overflow: hidden; }
  .fill { display: block; height: 100%; background: var(--ok); }
  tr.short td { color: var(--text-faint); }
  tr.short .fill { background: var(--text-faint); }
  .sub { color: var(--text-faint); font-size: var(--fs-xs); margin: var(--sp-3) 0 0; }
  .acts { margin-top: var(--sp-4); }
  .policy { margin-top: var(--sp-4); }
  .policy summary { color: var(--text-dim); font-size: var(--fs-sm); cursor: pointer; }
</style>

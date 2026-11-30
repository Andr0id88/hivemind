<script lang="ts">
  import Select from '../lib/ui/Select.svelte';
  import ReadFailure from "../lib/ui/ReadFailure.svelte";
  let readError = $state("");
  // One source of instructions per scope, rendered into each agent's own
  // file. Every write is previewed; a file Hivemind did not write is only
  // replaced after its diff is shown, and its edits can be pulled back.
  import { agentName } from "../lib/agents";
  import { instructions, type IFile } from "../lib/api/config";
  import { importSource, previewImport, previewPull, previewRender, pullSource, sourceStatus, writeRender, type SourcePlan, type SourceStatus, type SourceTarget } from "../lib/api/onesource";
  import { errText } from "../lib/api/rpc";
  import { plural, tail } from "../lib/format";
  import Badge from "../lib/ui/Badge.svelte";
  import Button from "../lib/ui/Button.svelte";
  import Code from "../lib/ui/Code.svelte";
  import Confirm from "../lib/ui/Confirm.svelte";
  import Notice from "../lib/ui/Notice.svelte";
  import Placeholder from "../lib/ui/Placeholder.svelte";

  let { dirs }: { dirs: string[] } = $props();

  let scope = $state("global");
  let st = $state<SourceStatus | null>(null);
  let files = $state<IFile[]>([]); // what an import can start from
  let error = $state("");
  let done = $state("");
  let busy = $state(false);
  // A preview belongs to the scope it was made in, and goes back to it.
  type Kind = "write" | "pull" | "import";
  let pending = $state<{ kind: Kind; scope: string; name: string; plan: SourcePlan } | null>(null);
  let seq = 0; // the newest request: an answer to an older one is dropped

  async function load() {
    const [mine, sc] = [++seq, scope];
    readError = "";
    try {
      const [s, m] = await Promise.all([sourceStatus(sc), instructions(sc)]);
      if (mine !== seq) return;
      st = s; files = (m.files ?? []).filter((f) => f.exists);
    } catch (e) { if (mine === seq) { readError = errText(e); st = null; } }
  }
  $effect(() => { void scope; pending = null; done = ""; st = null; load(); });

  const tones: Record<string, "ok" | "warn" | "neutral" | "accent" | "error"> = { "in-sync": "ok", "out-of-date": "warn", drifted: "warn", conflict: "error", unmanaged: "neutral", missing: "neutral", "no-source": "neutral", outside: "error" };
  const labels: Record<string, string> = {
    "in-sync": "in sync", "out-of-date": "source changed since", drifted: "edited by hand or by an agent",
    conflict: "both the file and the source changed", unmanaged: "not from the source yet", missing: "not there yet",
    "no-source": "no source yet", outside: "a link out of the repository",
  };

  async function preview(kind: Kind, name: string, path: string) {
    if (busy) return;
    const [mine, sc] = [seq, scope];
    error = ""; done = "";
    try {
      const plan = kind === "write" ? await previewRender(sc, path) : kind === "pull" ? await previewPull(sc, path) : await previewImport(sc, path);
      if (mine === seq && sc === scope) pending = { kind, scope: sc, name, plan };
    } catch (e) { error = errText(e); }
  }
  async function confirm() {
    if (!pending || busy) return;
    busy = true;
    const p = pending;
    try {
      if (p.kind === "write") await writeRender(p.scope, p.plan);
      else if (p.kind === "pull") await pullSource(p.scope, p.plan);
      else await importSource(p.scope, p.plan);
      if (pending === p) pending = null;
      await load();
      done = p.kind === "write" ? `Wrote ${p.name} from the source.` : p.kind === "pull" ? `The source now has ${p.name}'s text.` : `Made the source from ${p.name}. Edit ${tail(st?.source ?? "it")} from now on.`;
    } catch (e) {
      // A plan made before a change can never go through: start again.
      error = errText(e);
      if (pending === p) pending = null;
      await load();
    } finally { busy = false; }
  }
  const tooLong = $derived(!!pending && pending.plan.diff.tooLong && pending.plan.overwrites);
</script>

<div class="scope">
  <label>Scope
    <Select aria-label="Scope" bind:value={scope} options={[{value: "global", label: "Global (every project)"}, ...(dirs).map(d => ({value: d, label: String(d)}))]} />
  </label>
</div>
<p class="sub">One source per scope, rendered into each agent's own file, so Codex and Copilot get the rules CLAUDE.md has. Edit the source in your editor; a file edited by hand or by an agent shows as drifted, and its edits can be taken back into the source. Nothing is written without its preview, and a copy of every file is kept before it is replaced.</p>
{#if scope !== "global"}<p class="sub">A repository's AGENTS.md is usually committed: an edit a colleague pushes shows here as drift, and its header names a file on this machine.</p>{/if}
{#if error}<Notice>{error}</Notice>{/if}
{#if readError}<ReadFailure what="shared instruction source" error={readError} retry={load} />{/if}
{#if done}<Notice kind="ok">{done}</Notice>{/if}

{#if !st}
  {#if !readError}<Placeholder>Reading the source…</Placeholder>{/if}
{:else}
  {#if st.error}<Notice>{st.error}</Notice>{/if}
  <div class="src">
    <span class="k">Source</span> <span class="mono" title={st.source}>{tail(st.source, 70)}</span>
    {#if !st.sourceExists}<Badge>not made yet</Badge>{/if}
  </div>
  {#if !st.sourceExists}
    <div class="imp">
      {#each files as f (f.path)}
        <Button size="sm" variant={f.name.endsWith("CLAUDE.md") ? "primary" : "default"} disabled={busy} onclick={() => preview("import", f.name, f.path)}>Start from {f.name}…</Button>
      {:else}
        <span class="sub">No instructions file here to start from: write the source file itself, then come back.</span>
      {/each}
    </div>
  {/if}
  <table>
    <thead><tr><th>File</th><th>Read by</th><th>State</th><th></th></tr></thead>
    <tbody>
      {#each st.targets ?? [] as t (t.path)}
        <tr>
          <td class="mono" title={t.path}>{t.name}{#if t.resolved}<div class="link">→ {tail(t.resolved, 48)}</div>{/if}</td>
          <td>{(t.readBy ?? []).map(agentName).join(", ")}</td>
          <td><Badge tone={tones[t.state]}>{labels[t.state]}</Badge>{#if t.note}<div class="note">{t.note}</div>{/if}{#if t.also}<div class="also">{t.also}</div>{/if}</td>
          <td><div class="acts">
            {#if st.sourceExists && t.state !== "in-sync" && t.state !== "outside"}
              <Button size="sm" disabled={busy} variant={t.state === "missing" || t.state === "out-of-date" ? "primary" : "default"} onclick={() => preview("write", t.name, t.path)}>Write from source…</Button>
            {/if}
            {#if st.sourceExists && (t.state === "drifted" || t.state === "conflict" || t.state === "unmanaged")}
              <Button size="sm" disabled={busy} onclick={() => preview("pull", t.name, t.path)}>{t.state === "unmanaged" ? "Replace the source with this file…" : "Take its edits into the source…"}</Button>
            {/if}
          </div></td>
        </tr>
      {/each}
    </tbody>
  </table>

  {#if pending}
    <Confirm confirm={tooLong ? "Too long to show" : pending.kind === "import" ? "Make the source" : pending.kind === "pull" ? (pending.plan.overwrites ? "Replace the source" : "Update the source") : pending.plan.overwrites ? "Overwrite it" : "Write it"}
      onconfirm={confirm} oncancel={() => (pending = null)} busy={busy || tooLong}>
      {#snippet head()}<h3>{pending!.kind === "import" ? "The source, from " : pending!.kind === "pull" ? "The source, with the text of " : "Write "}<span class="mono">{pending!.name}</span></h3>{/snippet}
      <div class="sub">
        {#if pending.plan.resolved}It is a link: this writes <span class="mono">{tail(pending.plan.resolved, 60)}</span>.{/if}
        {#if tooLong}<b class="warn">Too long to show what this takes away</b>: edit it by hand, or take it into the source first.
        {:else if pending.kind === "import"}A new source with this file's text; the file itself does not change.
        {:else if pending.kind === "pull" && pending.plan.overwrites}<b class="warn">This takes away source text</b>: {plural(pending.plan.diff.removed, "line")} of the source go (a rule added there since?), {pending.plan.diff.added} come.
        {:else if pending.kind === "pull"}The source as it would be: {plural(pending.plan.diff.added, "line")} added, {pending.plan.diff.removed} removed.
        {:else if pending.plan.overwrites}<b class="warn">This takes away text Hivemind did not write</b>: {plural(pending.plan.diff.removed, "line")} go, {pending.plan.diff.added} come. Take its edits into the source first if they matter.
        {:else}{plural(pending.plan.diff.added, "line")} added, {pending.plan.diff.removed} removed.{/if}
        Written only if nothing changed since this preview.
      </div>
      {#if pending.plan.diff.tooLong}<Code text={pending.plan.text} />
      {:else}<Code>{#each pending.plan.diff.lines ?? [] as l}<span class="l {l.op === '+' ? 'add' : l.op === '-' ? 'del' : ''}">{l.op === "=" ? " " : l.op} {l.text}
</span>{/each}</Code>{/if}
    </Confirm>
  {/if}
{/if}

<style>
  .scope { display: flex; gap: var(--sp-5); align-items: center; flex-wrap: wrap; }
  .scope label { display: flex; gap: var(--sp-4); align-items: center; color: var(--text-faint); font-size: var(--fs-sm); }
  .scope :global(.select-control) { max-width: calc(460px * var(--ui-scale)); }
  .sub { color: var(--text-faint); font-size: var(--fs-sm); max-width: calc(760px * var(--ui-scale)); margin: 0; }
  .src { display: flex; gap: var(--sp-4); align-items: center; font-size: var(--fs-sm); color: var(--text-dim); }
  .k { color: var(--text-faint); }
  .imp { display: flex; gap: var(--sp-3); flex-wrap: wrap; align-items: center; }
  table { width: 100%; border-collapse: collapse; font-size: var(--fs-sm); }
  th { text-align: left; color: var(--text-faint); font-weight: 500; font-size: var(--fs-xs); padding: var(--sp-2) var(--sp-4); border-bottom: 1px solid var(--border-soft); }
  td { padding: var(--sp-3) var(--sp-4); border-bottom: 1px solid var(--border-soft); color: var(--text-dim); vertical-align: top; }
  td.mono { color: var(--text); }
  .acts { display: flex; gap: var(--sp-3); justify-content: flex-end; flex-wrap: wrap; }
  .note { color: var(--warn); font-size: var(--fs-xs); margin-top: var(--sp-1); }
  .also { color: var(--text-dim); font-size: var(--fs-xs); margin-top: var(--sp-1); }
  .link { color: var(--text-faint); font-size: var(--fs-xs); margin-top: var(--sp-1); }
  .warn { color: var(--warn); font-weight: 600; }
  .l { display: block; }
  .add { color: var(--ok); background: var(--ok-soft); }
  .del { color: var(--error); background: var(--error-soft); }
</style>

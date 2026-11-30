<script lang="ts">
  import { undoAccept, type SweepCandidate, type SweepLog } from "./api/brain";
  import { errText } from "./api/rpc";
  import { agentName } from "./agents";
  import { clock } from "./format";
  import { openSession } from "./nav.svelte";
  import Button from "./ui/Button.svelte";
  import Code from "./ui/Code.svelte";
  import Dot from "./ui/Dot.svelte";
  import Notice from "./ui/Notice.svelte";

  // What the brain sweep wrote to the vault on its own, by day, newest
  // first, each with its source session and an Undo; then what waits and
  // what could not be written.
  let { log, now, onopen, onundone }: {
    log: SweepLog; now: number; onopen: (path: string) => void; onundone: (sha: string) => void;
  } = $props();
  // What went wrong, on the row whose button was pressed: the page's own
  // notice may be scrolled out of sight.
  let err = $state<{ id: string; msg: string } | null>(null);
  const onerror = (id: string, e: unknown) => (err = { id, msg: errText(e) });

  const dayOf = (iso: string) => new Date(iso).toDateString();
  function dayLabel(iso: string): string {
    const t = new Date(iso), n = new Date(now);
    const diff = Math.round((new Date(n.toDateString()).getTime() - new Date(t.toDateString()).getTime()) / 86400000);
    if (diff === 0) return "Today";
    if (diff === 1) return "Yesterday";
    return t.toLocaleDateString([], { weekday: "long", day: "numeric", month: "long" });
  }
  const days = $derived.by(() => {
    const out: { key: string; label: string; cs: SweepCandidate[] }[] = [];
    for (const c of log.added) {
      const k = dayOf(c.appliedAt);
      if (out.at(-1)?.key !== k) out.push({ key: k, label: dayLabel(c.appliedAt), cs: [] });
      out.at(-1)!.cs.push(c);
    }
    return out;
  });

  const also: Record<string, string> = { claudemd: "For CLAUDE.md", k8sgotcha: "For Kubernetes gotchas" };
  let copied = $state("");
  async function copy(c: SweepCandidate) {
    try { await navigator.clipboard.writeText(c.alsoLine); copied = c.id; setTimeout(() => (copied = ""), 2000); } catch (e) { onerror(c.id, e); }
  }
  let undoing = $state("");
  async function undo(c: SweepCandidate) {
    if (undoing) return;
    undoing = c.id;
    err = null;
    try { await undoAccept(c.commit); onundone(c.commit); } catch (e) { onerror(c.id, e); } finally { undoing = ""; }
  }
  const source = (c: SweepCandidate) => c.title || c.session.slice(0, 8);
  // "Already in": the note said it all, nothing was written or committed.
  const already = (c: SweepCandidate) => c.state === "applied" && !c.commit && c.reason.startsWith("already in ");
  const kind = (c: SweepCandidate) => (already(c) ? "already in" : c.appended ? "appended to" : "added");
  // Where a candidate not yet written would go.
  const where = (c: SweepCandidate) => (c.action === "update" ? c.target : `${c.folder ? c.folder + "/" : ""}${c.slug}.md`);
</script>

{#if log.added.length}
  <h3 class="h">Added automatically</h3>
  {#each days as d (d.key)}
    <section class="day" aria-label={d.label}>
      <div class="dh">{d.label}</div>
      <ul class="rows">
        {#each d.cs as c (c.id)}
          <li class="row" class:undone={c.state === "undone"}>
            <div class="top">
              <span class="kind" class:none={already(c)}>{kind(c)}</span>
              <button class="link mono path" class:gone={c.state === "undone" && !c.appended} onclick={() => onopen(c.path)} title="Open {c.path}" disabled={c.state === "undone" && !c.appended}>{c.path}</button>
              <span class="push">
                {#if c.state === "undone"}<span class="meta">undone</span>
                {:else if c.commit}<Button size="sm" onclick={() => undo(c)} disabled={!!undoing}>{undoing === c.id ? "Undoing…" : "Undo"}</Button>{/if}
              </span>
            </div>
            {#if c.description}<p class="desc">{c.description}</p>{/if}
            <div class="meta line">
              <span>{clock(c.appliedAt)}</span>
              <span>· <Dot agent={c.agent} /> <button class="link src" onclick={() => openSession(c.agent, c.session)} title="Open the {agentName(c.agent)} session">{source(c)}</button></span>
              {#if c.commit}<span class="mono">· {c.commit.slice(0, 7)}</span>{/if}
              {#if c.reason && !already(c)}<span class="why">· {c.reason}</span>{/if}
            </div>
            {#if err?.id === c.id}<Notice>{err.msg}</Notice>{/if}
            {#if c.alsoFor && c.alsoLine}
              <div class="also">
                <div class="also-h">{also[c.alsoFor] ?? "Also elsewhere"}: not written by Hivemind</div>
                <Code text={c.alsoLine} />
                <Button size="sm" onclick={() => copy(c)}>{copied === c.id ? "Copied" : "Copy line"}</Button>
              </div>
            {/if}
          </li>
        {/each}
      </ul>
    </section>
  {/each}
{/if}

{#if log.waiting.length}
  <h3 class="h">Waiting</h3>
  <ul class="brief" aria-label="Waiting">
    {#each log.waiting as c (c.id)}
      <li><span class="mono">{where(c)}</span> <span class="why">{c.reason ? c.reason.replace(/^waiting: /, "") : "to be written on the next look"}</span></li>
    {/each}
  </ul>
{/if}

{#if log.notWritten.length}
  <h3 class="h">Not written</h3>
  <ul class="brief" aria-label="Not written">
    {#each log.notWritten as c (c.id)}
      <li><span class="mono">{where(c)}</span> <span class="why">{c.reason || "no reason recorded"}</span></li>
    {/each}
  </ul>
{/if}

<style>
  .h { margin: var(--sp-5) 0 0; font-size: var(--fs-md); }
  .day { display: flex; flex-direction: column; gap: var(--sp-2); }
  .dh { color: var(--text-faint); font-size: var(--fs-xs); font-weight: 600; text-transform: uppercase; letter-spacing: 0.04em; }
  .rows { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-3); }
  .row { background: var(--surface-panel); border: 1px solid var(--border-soft); border-radius: var(--r-lg); padding: var(--sp-4) var(--sp-6);
    display: flex; flex-direction: column; gap: var(--sp-2); min-width: 0; }
  .row.undone .desc, .row.undone .path { color: var(--text-faint); }
  /* An undone new note is gone; an undone append leaves the note there. */
  .row.undone .path.gone { text-decoration: line-through; }
  .top { display: flex; align-items: center; gap: var(--sp-3); min-width: 0; font-size: var(--fs-sm); }
  .kind { flex: none; color: var(--accent); border: 1px solid var(--border-soft); border-radius: var(--r-md); padding: 0 var(--sp-3); font-size: var(--fs-xs); }
  .kind.none { color: var(--text-faint); }
  .path { min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .push { flex: none; margin-left: auto; }
  .desc { margin: 0; color: var(--text); font-size: var(--fs-sm); overflow-wrap: anywhere; }
  .meta { color: var(--text-faint); font-size: var(--fs-xs); }
  .line { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1) var(--sp-2); min-width: 0; }
  /* .mono sets a size of its own: in these small lines it keeps theirs. */
  .line .mono, .brief .mono { font-size: var(--fs-xs); }
  .src { max-width: calc(360px * var(--ui-scale)); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; vertical-align: bottom; }
  .why { overflow-wrap: anywhere; min-width: 0; color: var(--text-faint); }
  .link { all: unset; cursor: pointer; color: var(--accent); }
  .link:disabled { cursor: default; }
  .link:focus-visible { outline: 2px solid var(--accent); }
  .also { border: 1px solid var(--border-soft); border-radius: var(--r-md); padding: var(--sp-3) var(--sp-5); }
  .also-h { color: var(--text-dim); font-size: var(--fs-xs); font-weight: 600; }
  .brief { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); font-size: var(--fs-sm); color: var(--text-dim); }
  .brief li { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--sp-3); min-width: 0; }
</style>

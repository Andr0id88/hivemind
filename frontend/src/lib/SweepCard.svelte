<script lang="ts">
  import { untrack } from "svelte";
  import { sweepAccept, sweepDismiss, sweepPreview, wrote, type SweepCandidate, type SweepPlan } from "./api/brain";
  import { errText } from "./api/rpc";
  import Button from "./ui/Button.svelte";
  import Code from "./ui/Code.svelte";
  import Confirm from "./ui/Confirm.svelte";
  import Diff from "./ui/Diff.svelte";
  import Notice from "./ui/Notice.svelte";

  // One note the brain sweep proposes: edit it, look at what accepting
  // writes (the new note, or the update as a diff), then accept or dismiss.
  // Nothing is written until the preview's yes.
  let { c, ondone, ondismiss }: {
    c: SweepCandidate; ondone: (msg: string, commit: string, warn: boolean) => void; ondismiss: (id: string) => void;
  } = $props();
  // What went wrong, on the card beside the button pressed: the page's own
  // notice may be scrolled out of sight.
  let err = $state("");
  const onerror = (e: string) => (err = e);

  // An edit stays while the list is read again: the card is keyed by id.
  let text = $state(untrack(() => c.text));
  let plan = $state<SweepPlan | null>(null);
  let busy = $state(false);

  const also: Record<string, string> = { claudemd: "Also for CLAUDE.md", k8sgotcha: "Also a Kubernetes gotcha" };
  let copied = $state(false);
  async function copy() {
    try { await navigator.clipboard.writeText(c.alsoLine); copied = true; setTimeout(() => (copied = false), 2000); } catch (e) { onerror(errText(e)); }
  }

  async function preview() {
    if (busy) return;
    busy = true;
    err = "";
    try { plan = await sweepPreview(c.id, text); } catch (e) { onerror(errText(e)); } finally { busy = false; }
  }
  async function accept() {
    if (!plan || busy) return;
    busy = true;
    err = "";
    try {
      // The plan goes back as the preview showed it: the server makes it
      // again and refuses when the note changed since.
      const a = await sweepAccept(c.id, plan);
      plan = null;
      ondone(wrote(a), a.commit, !!a.error);
    } catch (e) { plan = null; onerror(errText(e)); } finally { busy = false; }
  }
  async function dismiss() {
    try { await sweepDismiss([c.id]); ondismiss(c.id); } catch (e) { onerror(errText(e)); }
  }
  const others = $derived((c.sessions ?? []).filter((s) => s !== c.session).length);
</script>

<div class="card">
  <div class="head">
    <span class="chip" class:upd={c.action === "update"} title={c.action === "update" ? c.target : ""}>{c.action === "update" ? `${c.converted ? "add to" : "update"} → ${c.target}` : "new"}</span>
    {#if c.type}<span class="meta">{c.type}</span>{/if}
    <span class="meta mono folder" title={c.folder || "vault root"}>{c.folder || "vault root"}</span>
    <span class="meta conf {c.confidence}">{c.confidence} confidence</span>
    {#if others}<span class="meta">also in {others} other {others === 1 ? "session" : "sessions"}</span>{/if}
  </div>
  {#if c.description}<p class="desc">{c.description}</p>{/if}
  {#if c.evidence}<p class="evidence">“{c.evidence}”</p>{/if}
  <textarea bind:value={text} rows="9" spellcheck="false" aria-label="Note" disabled={!!plan}></textarea>
  {#if c.alsoFor && c.alsoLine}
    <div class="also">
      <div class="also-h">{also[c.alsoFor] ?? "Also elsewhere"}</div>
      <Code text={c.alsoLine} />
      <div class="also-row"><Button size="sm" onclick={copy}>{copied ? "Copied" : "Copy line"}</Button><span class="meta">Not written by Hivemind.</span></div>
    </div>
  {/if}
  {#if err}<Notice>{err}</Notice>{/if}
  {#if plan?.new}
    <Confirm confirm="Write the note" onconfirm={accept} oncancel={() => (plan = null)} {busy}>
      {#snippet head()}<h3>Write <span class="mono path">{plan!.new!.path}</span></h3>{/snippet}
      <p class="sub">A new file in the vault{plan.new.index ? `, and this line at the end of ${plan.new.index}` : ""}. Nothing else changes; written only if the index is still as it is now.</p>
      {#if plan.new.indexLine}<Code text={plan.new.indexLine} />{/if}
    </Confirm>
  {:else if plan?.update}
    <Confirm confirm="Update the note" onconfirm={accept} oncancel={() => (plan = null)} {busy}>
      {#snippet head()}<h3>Update <span class="mono path">{plan!.update!.path}</span></h3>{/snippet}
      {#if plan.update.stale}<Notice kind="warn">This note changed after the suggestion was made. The diff is against the note as it is now: red lines would be lost.</Notice>{/if}
      <Diff patch={plan.update.diff} />
    </Confirm>
  {:else}
    <div class="acts">
      <Button size="sm" variant="primary" onclick={preview} disabled={busy}>{c.action === "update" ? "Review the change…" : "Add to the vault…"}</Button>
      <Button size="sm" onclick={dismiss}>Dismiss</Button>
    </div>
  {/if}
</div>

<style>
  .card { background: var(--surface-panel); border: 1px solid var(--border-soft); border-radius: var(--r-lg); padding: var(--sp-5) var(--sp-6); display: flex; flex-direction: column; gap: var(--sp-3); min-width: 0; }
  .head { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2) var(--sp-4); min-width: 0; font-size: var(--fs-xs); }
  .chip { color: var(--accent); border: 1px solid var(--border-soft); border-radius: var(--r-md); padding: 0 var(--sp-3); font-family: var(--mono); max-width: 100%; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .meta { color: var(--text-faint); font-size: var(--fs-xs); }
  .folder { max-width: 100%; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .conf.high { color: var(--ok); }
  .conf.low { color: var(--warn); }
  .desc { margin: 0; color: var(--text); font-size: var(--fs-sm); overflow-wrap: anywhere; }
  .evidence { margin: 0; color: var(--text-faint); font-style: italic; font-size: var(--fs-sm); overflow-wrap: anywhere; }
  .sub { color: var(--text-faint); font-size: var(--fs-sm); margin: 0; overflow-wrap: anywhere; }
  h3 { margin: 0; min-width: 0; overflow-wrap: anywhere; }
  .path { overflow-wrap: anywhere; }
  textarea { width: 100%; box-sizing: border-box; font-family: var(--mono); font-size: var(--fs-sm); }
  .also { border: 1px solid var(--border-soft); border-radius: var(--r-md); padding: var(--sp-3) var(--sp-5); }
  .also-h { color: var(--text-dim); font-size: var(--fs-xs); font-weight: 600; }
  .also-row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-4); }
  .acts { display: flex; flex-wrap: wrap; gap: var(--sp-3); }
</style>

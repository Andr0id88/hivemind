<script lang="ts">
  import Select from '../lib/ui/Select.svelte';
  import ReadFailure from "../lib/ui/ReadFailure.svelte";
  let readError = $state("");
  import EmptyState from "../lib/ui/EmptyState.svelte";
  // Rules from the corrections I keep repeating. Found by phrasing and
  // repetition, no agent run; a rule is written only after its preview.
  import { nav } from "../lib/nav.svelte";
  import { onMount, tick } from "svelte";
  import { agentName } from "../lib/agents";
  import type { IFile } from "../lib/api/config";
  import { addRule, dismiss, previewRule, proposals, ruleTargets, type Proposal, type RulePreview } from "../lib/api/corrections";
  import { errText } from "../lib/api/rpc";
  import { tail } from "../lib/format";
  import Button from "../lib/ui/Button.svelte";
  import Code from "../lib/ui/Code.svelte";
  import Confirm from "../lib/ui/Confirm.svelte";
  import Dot from "../lib/ui/Dot.svelte";
  import Notice from "../lib/ui/Notice.svelte";
  import Placeholder from "../lib/ui/Placeholder.svelte";

  let list = $state<Proposal[] | null>(null);
  let targets = $state<IFile[]>([]);
  let rules = $state<Record<string, string>>({});
  let target = $state("");
  let error = $state("");
  let done = $state("");
  let more = $state<Record<string, boolean>>({});
  let pending = $state<{ p: Proposal; path: string; rule: string; preview: RulePreview } | null>(null);
  let busy = $state(false);
  let loaded = $state(false);

  async function load() {
    try {
      const [ps, ts] = await Promise.all([proposals(), ruleTargets()]);
      list = ps; targets = ts ?? [];
      for (const p of ps) if (!(p.id in rules)) rules[p.id] = p.rule.replace(/^- /, "");
      if (!target) target = targets.find((t) => t.name === "CLAUDE.md")?.path ?? targets[0]?.path ?? "";
          readError = "";
    } catch (e) { readError = errText(e); }
    loaded = true;
  }
  onMount(load);

  const day = (iso: string) => new Date(iso).toLocaleDateString([], { day: "numeric", month: "short" });
  const span = (p: Proposal) => (day(p.first) === day(p.last) ? day(p.first) : `${day(p.first)} – ${day(p.last)}`);
  const asRule = (s: string) => "- " + s.trim().replace(/^- /, "");

  async function preview(p: Proposal) {
    if (!target || busy || !(rules[p.id] ?? "").trim()) return;
    error = ""; done = "";
    const rule = asRule(rules[p.id] ?? p.rule);
    try {
      pending = { p, path: target, rule, preview: await previewRule(target, rule) };
      await tick();
      document.querySelector<HTMLButtonElement>(".pv .btn.primary")?.focus();
    } catch (e) { error = errText(e); }
  }

  async function confirm() {
    if (!pending || busy) return;
    busy = true;
    const { p, path, rule, preview: pv } = pending;
    try {
      await addRule(path, rule, pv.text);
    } catch (e) { error = errText(e); busy = false; return; }
    // In the file now: off the list, whether or not the dismissal sticks.
    list = (list ?? []).filter((x) => x.id !== p.id);
    pending = null;
    done = `Added to ${tail(path)}: ${rule}`;
    try { await dismiss(p.id); } catch (e) { error = `The rule was added, but Hivemind could not remember that, so it may be proposed again: ${errText(e)}`; }
    busy = false;
  }

  async function drop(p: Proposal) {
    try { await dismiss(p.id); list = (list ?? []).filter((x) => x.id !== p.id); } catch (e) { error = errText(e); }
  }

  // The change and a few lines before it: an instructions file is long.
  // One too long to diff shows its end, the rule last.
  const changed = (pv: RulePreview) => {
    if (pv.diff.tooLong) {
      const ls = pv.text.replace(/\r?\n$/, "").split(/\r?\n/);
      return ls.slice(-4).map((text, i, a) => ({ op: i === a.length - 1 ? "+" : "=", text }));
    }
    const ls = pv.diff.lines ?? [];
    const first = ls.findIndex((l) => l.op !== "=");
    return first < 0 ? [] : ls.slice(Math.max(0, first - 3));
  };
</script>

<p class="sub">Corrections you made more than once, in more than one session, after the agent had acted, found by their wording: no agent runs, no quota. Each proposes a rule for your instructions. Nothing is written until you confirm its preview; a dismissed proposal does not come back.</p>
{#if error}<Notice>{error}</Notice>{/if}
{#if readError}<ReadFailure what="correction suggestions" error={readError} retry={load} retained={!!list} />{/if}
{#if done}<Notice kind="ok">{done}</Notice>{/if}

{#if !list}
  {#if !loaded}<Placeholder>Reading every prompt for corrections…</Placeholder>{/if}
{:else if !list.length}
  <EmptyState title="No repeated corrections found" description="When the same correction appears in multiple sessions, Hivemind can suggest a reusable instruction. You review each change before writing it." action="Browse sessions" command="go.sessions" onaction={() => (nav.view = "sessions")} />
{:else}
  <div class="tgt">
    <label>Add rules to
      <Select aria-label="Target file" bind:value={target} disabled={!targets.length} options={[...(targets).map(t => ({value: t.path, label: String(tail(t.path, 60) ?? '') + " · read by " + String((t.readBy ?? []).map(agentName).join(", ") || "no agent")}))]} />
    </label>
    {#if !targets.length}<span class="warn">No global instructions file yet: make one in Instructions first.</span>{/if}
  </div>
  <section class="list" data-list aria-label="Proposed rules">
    {#each list as p (p.id)}
      {@const ev = p.evidence ?? []}
      <!-- j and k move between the rules; Enter edits one. -->
      <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
      <article class="card" data-item tabindex="-1" onclick={(e) => { if (e.target === e.currentTarget) (e.currentTarget as HTMLElement).querySelector<HTMLElement>("input.rule")?.focus(); }}>
        <div class="head">
          <input class="rule" bind:value={rules[p.id]} aria-label="Rule" spellcheck="false" disabled={pending?.p.id === p.id}
            onkeydown={(e) => { if (e.key === "Enter") { e.preventDefault(); preview(p); } }} />
          <Button size="sm" variant="primary" onclick={() => preview(p)} disabled={!target || !(rules[p.id] ?? "").trim()}>Add to instructions…</Button>
          <Button size="sm" onclick={() => drop(p)}>Dismiss</Button>
        </div>
        <div class="meta">
          <b>{p.sessions} sessions</b> · {p.count} corrections · {(p.agents ?? []).map(agentName).join(", ")} · {span(p)} · all mention “{p.key}”
        </div>
        <ul class="ev">
          {#each more[p.id] ? ev : ev.slice(0, 3) as e (e.session + e.at)}
            <li><Dot agent={e.agent} size={7} /><span class="d">{day(e.at)}</span><span class="x">{e.excerpt}</span></li>
          {/each}
        </ul>
        {#if ev.length > 3 && !more[p.id]}<button class="more" onclick={() => (more[p.id] = true)}>{ev.length - 3} more</button>{/if}
        {#if pending?.p.id === p.id}
          <!-- svelte-ignore a11y_no_static_element_interactions -->
          <div class="pv" onkeydown={(e) => { if (e.key === "Escape") { e.stopPropagation(); pending = null; } }}>
            <Confirm confirm="Add the rule" onconfirm={confirm} oncancel={() => (pending = null)} busy={busy}>
              {#snippet head()}<h3>Add to <span class="mono">{tail(pending!.path)}</span></h3>{/snippet}
              <div class="sub">One line added at the end; nothing else changes. Written only if the file is still as it is now.</div>
              <Code>{#each changed(pending.preview) as l}<span class="l {l.op === '+' ? 'add' : l.op === '-' ? 'del' : ''}">{l.op === "=" ? " " : l.op} {l.text}
</span>{/each}</Code>
            </Confirm>
          </div>
        {/if}
      </article>
    {/each}
  </section>
{/if}

<style>
  .sub { color: var(--text-faint); font-size: var(--fs-sm); max-width: calc(760px * var(--ui-scale)); margin: 0; }
  .tgt { display: flex; gap: var(--sp-5); align-items: center; flex-wrap: wrap; }
  .tgt label { display: flex; gap: var(--sp-4); align-items: center; color: var(--text-faint); font-size: var(--fs-sm); }
  .tgt :global(.select-control) { max-width: calc(560px * var(--ui-scale)); }
  .warn { color: var(--warn); font-size: var(--fs-xs); }
  .list { display: flex; flex-direction: column; gap: var(--sp-3); }
  .card { background: var(--bg-panel); border: 1px solid var(--border-soft); border-radius: var(--r-lg); padding: var(--sp-4) var(--sp-6); display: flex; flex-direction: column; gap: var(--sp-3); }
  .head { display: flex; gap: var(--sp-4); align-items: center; }
  .rule { flex: 1; min-width: 0; font-weight: 600; }
  .meta { color: var(--text-faint); font-size: var(--fs-xs); }
  .meta b { color: var(--text-dim); font-weight: 600; }
  .ev { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .ev li { display: grid; grid-template-columns: auto 4.5em minmax(0, 1fr); gap: var(--sp-3); align-items: baseline; font-size: var(--fs-sm); color: var(--text-dim); }
  .d { color: var(--text-faint); font-size: var(--fs-xs); font-variant-numeric: tabular-nums; }
  .x { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .more { all: unset; cursor: pointer; color: var(--accent); font-size: var(--fs-xs); }
  .more:focus-visible { outline: 2px solid var(--accent); }
  .l { display: block; }
  .add { color: var(--ok); background: var(--ok-soft); }
  .del { color: var(--error); background: var(--error-soft); }
  @media (max-width: 900px) { .head { flex-wrap: wrap; } .rule { flex-basis: 100%; } }
</style>

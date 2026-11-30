<script lang="ts">
  import ReadFailure from "./ui/ReadFailure.svelte";
  // A session step by step: prompts, turns and tool calls, with tokens,
  // cost (Claude only) and files. Rows open to the tool and the first lines
  // of its output; the strip above is the whole session, to jump around in.
  import { untrack } from "svelte";
  import { getTimeline, type Step } from "./api/overview";
  import { errText } from "./api/rpc";
  import { nearestStep } from "./cmdview";
  import { human, plural, tail } from "./format";
  import { nav } from "./nav.svelte";
  import Button from "./ui/Button.svelte";
  import Code from "./ui/Code.svelte";
  import Notice from "./ui/Notice.svelte";
  import Placeholder from "./ui/Placeholder.svelte";
  import Segmented from "./ui/Segmented.svelte";
  import OpenFile from "./OpenFile.svelte";
  import FileReferences from "./FileReferences.svelte";

  let { agent, id, dir = "" }: { agent: string; id: string; dir?:string } = $props();

  type Filter = "all" | "prompts" | "edits" | "failed";
  let rows = $state<Step[] | null>(null);
  let dropped = $state(0);
  let noFile = $state(false);
  let note = $state(""); // the steps that are no rows at all (Gemini's tool calls)
  let error = $state("");
  let filter = $state<Filter>("all");
  let open = $state<Record<number, boolean>>({});
  let at = $state(-1); // the row the strip pointed at

  function load() {
    const [a, i] = [agent, id];
    return getTimeline(a, i).then(
      (r) => { if (a === agent && i === id) { error = ""; rows = r.rows ?? []; dropped = r.dropped; noFile = !!r.noFile; note = r.note ?? ""; } },
      (e) => { if (a === agent && i === id) error = errText(e); });
  }
  $effect(() => {
    void [agent, id];
    rows = null; error = ""; note = ""; open = {}; at = -1;
    load();
  });

  // Opened from a command: go to its step, open, once the steps are read
  // (or at once, when this session's timeline is already showing).
  $effect(() => {
    const want = nav.sessionAt, r = rows;
    if (!want || !r) return;
    nav.sessionAt = "";
    const n = nearestStep(r, want);
    if (n >= 0) untrack(() => { open[n] = true; jump(n); });
  });

  // Ticks sit where their step happened in time; a session within one
  // second spreads them evenly instead.
  const span = $derived.by(() => {
    const r = rows ?? [];
    if (r.length < 2) return null;
    const t0 = Date.parse(r[0].at), t1 = Date.parse(r[r.length - 1].at);
    return t1 - t0 > 1000 ? { t0, d: t1 - t0 } : null;
  });
  const left = (s: Step, i: number) => span ? ((Date.parse(s.at) - span.t0) / span.d) * 100 : (i / Math.max(1, (rows?.length ?? 1) - 1)) * 100;

  const keep: Record<Filter, (s: Step) => boolean> = {
    all: () => true,
    prompts: (s) => s.kind === "prompt",
    edits: (s) => !!s.files?.length,
    failed: (s) => !!s.failed,
  };
  const shown = $derived((rows ?? []).map((s, i) => ({ s, i })).filter(({ s }) => keep[filter](s)));
  const total = $derived.by(() => {
    const r = rows ?? [];
    const tokens = r.reduce((n, s) => n + (s.input ?? 0) + (s.output ?? 0) + (s.cacheRead ?? 0) + (s.cacheWrite ?? 0), 0);
    const priced = r.some((s) => s.hasCost);
    return {
      tools: r.filter((s) => s.kind === "tool").length, failed: r.filter((s) => s.failed).length,
      edits: new Set(r.flatMap((s) => s.files ?? [])).size, tokens, priced,
      cost: r.reduce((n, s) => n + (s.cost ?? 0), 0),
    };
  });
  // Steps come seconds apart: the time to the second.
  const clock = (iso: string) => new Date(iso).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit", hourCycle: "h23" });
  const tokens = (s: Step) => (s.input ?? 0) + (s.output ?? 0) + (s.cacheRead ?? 0) + (s.cacheWrite ?? 0);
  const usd = (n: number) => (n >= 1 ? `$${n.toFixed(2)}` : n >= 0.01 ? `$${n.toFixed(3)}` : n > 0 ? "<$0.01" : "");
  const glyph = (s: Step) => (s.kind === "prompt" ? "›" : s.kind === "turn" ? "◆" : s.failed ? "✗" : s.files?.length ? "✎" : "·");

  function jump(i: number) {
    at = i;
    if (!keep[filter](rows![i])) filter = "all";
    requestAnimationFrame(() => document.getElementById(`step-${id}-${i}`)?.scrollIntoView({ block: "center" }));
  }
</script>

{#if error}
  <ReadFailure what="session timeline" {error} retry={load} retained={!!rows} />
{/if}
{#if !rows}
  {#if !error}<Placeholder>Reading the transcript…</Placeholder>{/if}
{:else if noFile}
  <Placeholder>No transcript of this session is known, only its prompts: the timeline is read from the transcript.</Placeholder>
{:else if !rows.length}
  <Placeholder>No steps in this session's transcript.</Placeholder>
{:else}
  <div class="bar">
    <Segmented label="Show" bind:value={filter} options={[
      { value: "all", label: `All ${rows.length}` }, { value: "prompts", label: "My prompts" },
      { value: "edits", label: `File edits ${rows.filter((s) => s.files?.length).length}` }, { value: "failed", label: `Failed ${total.failed}` }]} />
    <Button size="sm" onclick={load} title="Read the transcript again">Reload</Button>
    <span class="sum">{plural(total.tools, "tool call")} · {plural(total.edits, "file")}{total.tokens ? ` · ${human(total.tokens)} tokens` : ""}{total.priced ? ` · ${usd(total.cost)} API-equivalent` : ""}</span>
  </div>
  {#if note}<Notice kind="info">{note}</Notice>{/if}
  {#if dropped}<Notice kind="warn">The session is long: these are its newest {rows.length} steps; {plural(dropped, "older one")} left out.</Notice>{/if}
  <div class="strip" aria-hidden="true">
    {#each rows as s, i (i)}
      <button class="tick {s.kind}" class:failed={s.failed} class:edit={!!s.files?.length} class:at={at === i} tabindex="-1"
        style="left: {left(s, i)}%" title="{clock(s.at)} {s.text}" onclick={() => jump(i)}></button>
    {/each}
  </div>
  <input class="scrub" type="range" min="0" max={rows.length - 1} value={Math.max(0, at)} aria-label="Scrub through the session"
    aria-valuetext={at >= 0 ? `${clock(rows[at].at)} ${rows[at].kind}: ${rows[at].text}` : "start"} oninput={(e) => jump(+e.currentTarget.value)} />
  <ol class="steps" data-list aria-label="Steps">
    {#each shown as { s, i } (i)}
      <li id="step-{id}-{i}" class={s.kind} class:failed={s.failed} class:at={at === i}>
        <button class="row" data-item onclick={() => (open[i] = !open[i])} aria-expanded={!!open[i]}>
          <span class="t">{clock(s.at)}</span>
          <span class="g" aria-hidden="true">{glyph(s)}</span>
          <span class="x">{s.text || (s.kind === "turn" ? "(thinking)" : s.tool)}</span>
          <span class="f mono" title={s.files?.join("\n")}>{s.files?.length ? tail(s.files[0], 30) + (s.files.length > 1 ? ` +${s.files.length - 1}` : "") : ""}</span>
          <span class="n">{tokens(s) ? human(tokens(s)) : ""}</span>
          <span class="c">{s.hasCost ? usd(s.cost ?? 0) : ""}</span>
        </button>
        {#if open[i]}
          <div class="more">
            <dl>
              <dt>{s.kind === "tool" ? "Tool" : "Step"}</dt><dd>{s.tool ?? s.kind}{s.failed ? " · failed" : ""} · {new Date(s.at).toLocaleString()}</dd>
              {#if s.files?.length}<dt>Files</dt><dd class="mono">{#each s.files as file}<OpenFile path={file} {dir} label={file} />{/each}</dd>{/if}
              {#if tokens(s)}<dt>Tokens</dt><dd>{human(s.input ?? 0)} in · {human(s.output ?? 0)} out · {human(s.cacheRead ?? 0)} cache read · {human(s.cacheWrite ?? 0)} cache write</dd>{/if}
            </dl>
            {#if s.kind !== "tool" && s.text}<div class="full">{s.text}</div>{/if}
            {#if s.detail}<div class="lbl">First lines of its output</div><Code text={s.detail} max={160} error={s.failed} />{/if}
            <FileReferences text={`${s.text || ''}\n${s.detail || ''}`} {dir} />
          </div>
        {/if}
      </li>
    {:else}
      <li><Placeholder>Nothing here with this filter.</Placeholder></li>
    {/each}
  </ol>
{/if}

<style>
  .bar { display: flex; gap: var(--sp-5); align-items: center; flex-wrap: wrap; margin: var(--sp-5) 0 var(--sp-4); }
  .sum { color: var(--text-faint); font-size: var(--fs-xs); }
  .strip { position: relative; height: calc(14px * var(--ui-scale)); margin: 0 var(--sp-2); border-bottom: 1px solid var(--border-soft); }
  .scrub { appearance: none; padding: 0; border: 0; box-shadow: none; width: 100%; height: calc(4px * var(--ui-scale)); margin: var(--sp-3) 0 var(--sp-5); background: var(--track); border-radius: var(--r-sm); cursor: pointer; }
  .scrub::-webkit-slider-thumb { appearance: none; width: calc(8px * var(--ui-scale)); height: calc(14px * var(--ui-scale)); border-radius: var(--r-sm); background: var(--accent); border: 0; }
  .scrub::-moz-range-thumb { width: calc(8px * var(--ui-scale)); height: calc(14px * var(--ui-scale)); border-radius: var(--r-sm); background: var(--accent); border: 0; }
  .scrub:focus-visible { outline: 2px solid var(--accent); outline-offset: 4px; }
  .tick { position: absolute; bottom: 0; width: calc(3px * var(--ui-scale)); height: calc(6px * var(--ui-scale)); padding: 0; border: 0; border-radius: 1px; transform: translateX(-1px); background: var(--border); cursor: pointer; }
  .tick.prompt { height: calc(14px * var(--ui-scale)); background: var(--accent); }
  .tick.edit { height: calc(10px * var(--ui-scale)); background: var(--ok); }
  .tick.failed { height: calc(12px * var(--ui-scale)); background: var(--error); }
  .tick.at, .tick:hover { outline: 2px solid var(--text); }
  .tick:focus-visible { outline: 2px solid var(--accent); }
  .steps { list-style: none; margin: 0; padding: 0; }
  .steps li { border-bottom: 1px solid var(--border-soft); }
  .steps li.at { background: var(--bg-active); }
  .row { all: unset; box-sizing: border-box; width: 100%; cursor: pointer; display: grid; grid-template-columns: 5.5em 1.2em minmax(0, 1fr) 15em 4em 4.5em;
    gap: var(--sp-4); align-items: baseline; padding: var(--sp-2) var(--sp-3); font-size: var(--fs-sm); }
  .row:focus-visible { outline: 2px solid var(--accent); }
  .row:hover { background: var(--bg-hover); }
  .t { color: var(--text-faint); font-variant-numeric: tabular-nums; font-size: var(--fs-xs); }
  .g { color: var(--text-faint); text-align: center; }
  .prompt .g, .prompt .x { color: var(--accent); }
  .prompt .x { font-weight: 600; }
  .turn .x { color: var(--text); }
  .tool .x { color: var(--text-dim); }
  .failed .g, .failed .x { color: var(--error); }
  .x { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .f { color: var(--ok); font-size: var(--fs-xs); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .n, .c { color: var(--text-faint); font-size: var(--fs-xs); text-align: right; font-variant-numeric: tabular-nums; }
  .more { padding: var(--sp-2) var(--sp-3) var(--sp-5) calc(6.7em + var(--sp-8)); display: flex; flex-direction: column; gap: var(--sp-3); }
  dl { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: var(--sp-1) var(--sp-5); margin: 0; font-size: var(--fs-xs); }
  dt { color: var(--text-faint); }
  dd { margin: 0; color: var(--text-dim); white-space: pre-wrap; overflow-wrap: anywhere; }
  .full { white-space: pre-wrap; overflow-wrap: anywhere; font-size: var(--fs-sm); color: var(--text-dim); }
  .lbl { color: var(--text-faint); font-size: var(--fs-xs); }
  @container (max-width: 560px) {
    .row { grid-template-columns: 4.5em 1.2em minmax(0, 1fr) 3.5em; }
    .f, .c { display: none; }
    .more { padding-left: var(--sp-3); }
  }
</style>

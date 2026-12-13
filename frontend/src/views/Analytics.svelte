<script lang="ts">
  import ReadFailure from "../lib/ui/ReadFailure.svelte";
  let retryReads = $state(0);
  import Digest from "../lib/Digest.svelte";
  import WeeklyBudgets from "../lib/WeeklyBudgets.svelte";
  let digestOpen = $state(false);
  import EmptyState from "../lib/ui/EmptyState.svelte";
  import { project } from "../lib/project.svelte";
  import { agentName } from "../lib/agents";
  import { markdown, money, report, tokens, wasteSessions, type Group, type Report, type WasteSession } from "../lib/api/analytics";
  import { errText } from "../lib/api/rpc";
  import { asOf, base, exact, human, label, plural } from "../lib/format";
  import Button from "../lib/ui/Button.svelte";
  import Dot from "../lib/ui/Dot.svelte";
  import Notice from "../lib/ui/Notice.svelte";
  import Page from "../lib/ui/Page.svelte";
  import Panel from "../lib/ui/Panel.svelte";
  import Placeholder from "../lib/ui/Placeholder.svelte";
  import Segmented from "../lib/ui/Segmented.svelte";
  import Stat from "../lib/ui/Stat.svelte";
  import Table from "../lib/ui/Table.svelte";

  import { nav, openSession } from "../lib/nav.svelte";
  import ContextHelp from "../lib/ui/ContextHelp.svelte";

  let { embedded = false }: { embedded?: boolean } = $props();

  const days = $derived(nav.analyticsDays);
  let r = $state<Report | null>(null);
  let waste = $state<WasteSession[] | null>(null);
  let wasteError = $state("");
  $effect(() => {
    const d = days, scope = project.dir; void retryReads;
    waste = null; wasteError = "";
    wasteSessions(d, scope).then((w) => { if (d === days && scope === project.dir) waste = w ?? []; }, (e) => { if (d === days && scope === project.dir) wasteError = errText(e); });
  });
  const usd = (n: number) => (n >= 0.01 ? `$${n.toFixed(2)}` : "<$0.01");
  let error = $state("");
  let note = $state("");

  $effect(() => {
    const d = days, scope = project.dir; void retryReads;
    r = null;
    error = "";
    report(d, scope).then(
      (x) => { if (d === days && scope === project.dir) r = x; },
      (e) => { if (d === days && scope === project.dir) error = errText(e); },
    );
  });

  const top = (gs: Group[] | null, n: number) => (gs ?? []).slice(0, n);
  const max = (gs: Group[]) => Math.max(1, ...gs.map(tokens));
  // The headline cost is Claude's alone, and says so when a Claude model in
  // the period has no published price.
  const claude = $derived(r?.byAgent?.find((g) => g.key === "claude"));

  async function copy() {
    try {
      await navigator.clipboard.writeText(await markdown(days, project.dir));
      note = "Copied as markdown";
    } catch (e) {
      note = errText(e);
    }
  }
</script>

<Page title="Usage & history" sub="Usage, cache efficiency and API-equivalent estimates." {embedded}>
  {#snippet help()}
    Tokens are input, output and cache writes; cache reads are counted apart. Cost is API-equivalent at list
    prices as of {r?.priceAsOf ?? "…"}, for Claude models only; Codex and Copilot have no published per-token price.
  {/snippet}
  {#snippet actions()}
    <div class="report-actions">
    <Segmented label="Period" bind:value={nav.analyticsDays} options={[{ value: 7, label: "7 days" }, { value: 30, label: "30 days" }]} />
    <Button onclick={() => (digestOpen = true)}>Daily digest</Button>
    <Button onclick={copy} title="The same report as `hive report`">Copy markdown</Button>
    {#if note}<span class="note">{note}</span>{/if}
    </div>
  {/snippet}

  {#if embedded}<ContextHelp label="How usage is counted">Usage is local recorded history, scoped to the selected project. Cache reads are input reused from earlier calls. Cost estimates use published Claude API prices and are not a subscription bill. Codex and Copilot show tokens where no published per-token price is available.</ContextHelp>{/if}

  <WeeklyBudgets />

  {#if error}
    <ReadFailure what="usage analytics" {error} retry={()=>{retryReads++;}} />
  {:else if !r}
    <Placeholder>Reading {days} days of usage…</Placeholder>
  {:else if r.total.calls === 0}
    <EmptyState title="No usage in this period" description="Usage appears as agents work. Try a longer period or All projects to broaden this report." action="New terminal" command="terminal.new" onaction={() => (nav.newTerminal = true)} />
  {:else}
    <section class="tiles">
      <Stat label="Tokens processed" value={human(tokens(r.total))} title="{exact(tokens(r.total))} tokens" sub="{plural(r.total.calls, "call")} · {plural(r.total.sessions, "session")}" />
      <Stat label="Cache reads" value={human(r.total.cacheRead)} title="{exact(r.total.cacheRead)} tokens read from cache" sub="{Math.round(r.total.cacheHitPct)}% of input served from cache" />
      <Stat label="API-equivalent (Claude)" value={claude ? money({ cost: claude.cost, unpriced: 0 }) : "—"}
        sub={claude && claude.unpriced > 0 ? `plus ${human(claude.unpriced)} tokens of Claude models without a published price` : "what this usage would cost at list prices"} />
    </section>

    <Panel title="By agent">
      <div class="byagent">
      <Table>
        <thead><tr><th>Agent</th><th class="n">Tokens</th><th class="n wide">Cache reads</th><th class="n">Cache hit</th><th class="n">Calls</th><th class="n wide">Sessions</th><th class="n">API-equivalent</th></tr></thead>
        <tbody>
          {#each r.byAgent ?? [] as g (g.key)}
            <tr>
              <td class="who"><Dot agent={g.key} gap />{agentName(g.key)}</td>
              <td class="n" title={exact(tokens(g))}>{human(tokens(g))}</td><td class="n wide" title={exact(g.cacheRead)}>{human(g.cacheRead)}</td><td class="n">{Math.round(g.cacheHitPct)}%</td>
              <td class="n">{g.calls.toLocaleString()}</td><td class="n wide">{g.sessions}</td><td class="n">{money(g)}</td>
            </tr>
          {/each}
        </tbody>
      </Table>
      </div>
    </Panel>

    <div class="two">
      <Panel title="By project" hint="Largest first by tokens processed; the label adds API-equivalent cost">
        {#if (r.byProject ?? []).length}
          {@const gs = top(r.byProject, 12)}
          {@const m = max(gs)}
          <ul class="bars">
            {#each gs as g (g.key)}
              <li title="{g.key}: {human(tokens(g))} tokens, {human(g.cacheRead)} cache reads, {g.calls} calls{money(g) ? `, ${money(g)}` : ""}">
                <div class="lab"><span class="name">{label(g.key, (r.byProject ?? []).map((x) => x.key))}</span>
                  <span class="dots">{#each g.agents ?? [] as a}<Dot agent={a} size={6} title={agentName(a)} />{/each}</span>
                </div>
                <div class="track"><div class="bar" style="width: {(100 * tokens(g)) / m}%"></div></div>
                <div class="val">{[human(tokens(g)), money(g)].filter(Boolean).join(" · ")}</div>
              </li>
            {/each}
          </ul>
          {#if (r.byProject ?? []).length > 12}<div class="more">and {(r.byProject ?? []).length - 12} more</div>{/if}
        {:else}<Placeholder>No usage in this period.</Placeholder>{/if}
      </Panel>

      <Panel title="By model" hint="Largest first by tokens processed; cache hit is reads over all input">
        {#if (r.byModel ?? []).length}
          {@const gs = top(r.byModel, 12)}
          {@const m = max(gs)}
          <ul class="bars">
            {#each gs as g (g.key)}
              <li title="{g.key}: {human(tokens(g))} tokens, {Math.round(g.cacheHitPct)}% cache hit, {g.calls} calls{money(g) ? `, ${money(g)}` : ""}">
                <div class="lab"><span class="name mono">{g.key}</span></div>
                <div class="track"><div class="bar" style="width: {(100 * tokens(g)) / m}%"></div></div>
                <div class="val">{[human(tokens(g)), `${Math.round(g.cacheHitPct)}% hit`, money(g)].filter(Boolean).join(" · ")}</div>
              </li>
            {/each}
          </ul>
        {:else}<Placeholder>No usage in this period.</Placeholder>{/if}
      </Panel>
    </div>

    <Panel title="Most expensive calls" hint="Ranked by API-equivalent cost; calls without a published price rank by tokens. The prompt is the last one typed before the call.">
      <div class="calls">
        <Table>
          <thead><tr><th class="n">Cost</th><th>Model</th><th>Project</th><th class="n">In</th><th class="n">Out</th><th class="n">Cache read</th><th>When</th></tr></thead>
          <tbody>
            {#each r.topCalls ?? [] as c, i (i)}
              <tr>
                <td class="n strong">{c.noCost ? "" : c.priced ? `$${c.cost.toFixed(2)}` : "—"}</td>
                <td class="mono"><Dot agent={c.agent} gap />{c.model}</td>
                <td>{base(c.project)}</td>
                <td class="n" title={exact(c.input + c.cacheWrite)}>{human(c.input + c.cacheWrite)}</td><td class="n" title={exact(c.output)}>{human(c.output)}</td><td class="n" title={exact(c.cacheRead)}>{human(c.cacheRead)}</td>
                <td class="when">{asOf(c.at, Date.now())}</td>
              </tr>
              {#if c.prompt}<tr class="prompt"><td></td><td colspan="6">“{c.prompt}”</td></tr>{/if}
            {/each}
          </tbody>
        </Table>
      </div>
    </Panel>
    <div class="foot">Prices: {r.priceFrom}.</div>
  {/if}

  <!-- Its own read: a report that failed does not hide it. -->
    <Panel title="Sessions that waste tokens" hint="From the usage and commands already read, no agent runs: a cache written again after breaks (Claude only: Codex and Copilot never write one), a context that stays huge, one step that read a huge output, the same command failing again and again in a row. Each transcript, a subagent's too, is its own timeline. Cost is Claude's; the others show tokens.">
      {#if wasteError}<ReadFailure what="waste analysis" error={wasteError} retry={()=>{retryReads++;}} />
      {:else if !waste}<Placeholder>Looking…</Placeholder>
      {:else if !waste.length}<Placeholder>Nothing wasteful in this period.</Placeholder>
      {:else}
        <ol class="waste" data-list aria-label="Wasteful sessions">
          {#each waste as w (w.agent + w.session)}
            <li>
              <button class="wh" data-item onclick={() => openSession(w.agent, w.session)} title="Open the session">
                <Dot agent={w.agent} />
                <span class="wt">{w.title || base(w.project) || w.session.slice(0, 8)}</span>
                <span class="wm">{[base(w.project), w.calls ? plural(w.calls, "call") : "", asOf(w.last, Date.now())].filter(Boolean).join(" · ")}</span>
                <span class="wc">{w.hasCost && w.wasteCost > 0 ? `${usd(w.wasteCost)} of ${usd(w.cost)}` : w.waste ? `${human(w.waste)} tokens` : ""}</span>
              </button>
              <ul class="wf">
                {#each w.findings ?? [] as f}
                  <li>
                    <span class="ft">{f.text}{#if f.tokens}<span class="fn">{" · "}{f.hasCost ? usd(f.cost) : `${human(f.tokens)} tokens`}</span>{/if}</span>
                    <span class="fs">{f.suggestion}</span>
                  </li>
                {/each}
              </ul>
            </li>
          {/each}
        </ol>
      {/if}
    </Panel>
</Page>
{#if digestOpen}<Digest project={project.dir} onclose={() => (digestOpen = false)} />{/if}

<style>
  .report-actions { display:flex; gap:var(--sp-4); align-items:center; flex-wrap:wrap; }
  .note { color: var(--text-faint); font-size: var(--fs-xs); }
  .waste { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; container-type: inline-size; }
  .waste > li { border-bottom: 1px solid var(--border-soft); padding: var(--sp-3) 0; }
  .wh { all: unset; box-sizing: border-box; width: 100%; cursor: pointer; display: grid; grid-template-columns: auto minmax(0, 1fr) auto auto; gap: var(--sp-4); align-items: baseline; padding: var(--sp-1) var(--sp-3); }
  .wh:hover { background: var(--bg-hover); }
  .wh:focus-visible { outline: 2px solid var(--accent); }
  .wt { font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .wm { color: var(--text-faint); font-size: var(--fs-xs); white-space: nowrap; }
  .wc { color: var(--warn); font-size: var(--fs-sm); font-variant-numeric: tabular-nums; white-space: nowrap; }
  .wf { list-style: none; margin: var(--sp-1) 0 0; padding: 0 var(--sp-3) 0 calc(var(--sp-3) + var(--sp-8)); display: flex; flex-direction: column; gap: var(--sp-2); }
  .wf li { display: flex; flex-direction: column; font-size: var(--fs-sm); }
  .ft { color: var(--text-dim); }
  .fn { color: var(--text-faint); font-variant-numeric: tabular-nums; }
  .fs { color: var(--text-faint); font-size: var(--fs-xs); }
  @container (max-width: 700px) { .wm { display: none; } .wh { grid-template-columns: auto minmax(0, 1fr) auto; } }
  .tiles { display: grid; grid-template-columns: repeat(auto-fit, minmax(calc(150px * var(--ui-scale)), 1fr)); gap: var(--sp-7); }
  .two { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, calc(380px * var(--ui-scale))), 1fr)); gap: var(--sp-8); }
  .strong { color: var(--text); font-weight: 600; }
  .who { white-space: nowrap; }
  /* A narrow panel keeps the columns that answer "where did it go" and drops
     two, whole, rather than cutting the last one off. */
  .byagent { container-type: inline-size; }
  @container (max-width: 600px) { .byagent :global(.wide) { display: none; } }
  .when { white-space: nowrap; color: var(--text-faint); }
  .calls :global(td) { padding-top: var(--sp-3); padding-bottom: var(--sp-3); }
  .calls :global(tr.prompt td) { padding-top: 0; color: var(--text-faint); font-style: italic; }
  .calls :global(tr:has(+ tr.prompt) td) { border-bottom: 0; }
  .dots { display: inline-flex; gap: var(--sp-1); margin-left: var(--sp-2); }
  .bars { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-4); }
  .bars li { display: grid; grid-template-columns: minmax(0, calc(190px * var(--ui-scale))) minmax(0, 1fr) auto; gap: var(--sp-5); align-items: center; }
  .lab { display: flex; align-items: center; min-width: 0; }
  .name { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; color: var(--text); font-size: var(--fs-sm); }
  .track { height: calc(10px * var(--ui-scale)); }
  .bar { height: 100%; min-width: 2px; background: var(--accent); border-radius: 0 var(--r-sm) var(--r-sm) 0; }
  .val { color: var(--text-dim); font-size: var(--fs-xs); white-space: nowrap; font-variant-numeric: tabular-nums; }
  .more { color: var(--text-faint); font-size: var(--fs-sm); margin-top: var(--sp-5); }
  .foot { color: var(--text-faint); font-size: var(--fs-xs); }
</style>

<script lang="ts">
  import { budgets, type BudgetReport, type RepositoryBudget } from './api/analytics';
  import { errText } from './api/rpc';
  import { project } from './project.svelte';
  import { base, exact } from './format';
  import { go } from './keys/global';
  import Notice from './ui/Notice.svelte';
  import Button from './ui/Button.svelte';
  let { warningsOnly = false, refresh }: { warningsOnly?: boolean; refresh?: unknown } = $props();
  let report = $state<BudgetReport | null>(null), error = $state(''), retry = $state(0);
  $effect(() => {
    const scope = project.dir; void refresh; void retry;
    let cancelled = false;
    report = null; error = '';
    budgets(scope).then(r => { if (!cancelled) report = r; }).catch(e => { if (!cancelled) error = errText(e); });
    return () => { cancelled = true; };
  });
  const rows = $derived((report?.repositories ?? []).filter(r => !warningsOnly || r.warning));
  const amount = (r: RepositoryBudget, n: number) => r.unit === 'usd' ? `$${n.toFixed(2)}` : `${exact(n)} tokens`;
  const date = (s: string) => new Date(s).toLocaleDateString(undefined, { month: 'short', day: 'numeric' });
  function outlook(r: RepositoryBudget) {
    if (r.reached) return 'Weekly limit reached';
    if (!r.forecast.Enough) return 'Not enough history for a pace forecast';
    return r.warning ? `On pace to reach the limit ${date(r.forecast.Exhausts)}` : 'Recorded pace stays below the limit this week';
  }
</script>

{#if error}
  <div class="budget-error" class:overview={warningsOnly}><Notice>Could not read weekly budgets: {error}</Notice><Button onclick={() => retry++}>Retry budgets</Button></div>
{:else if rows.length}
  <section class="budgets" class:overview={warningsOnly} aria-label={warningsOnly ? 'Weekly budget warnings' : 'Weekly repository budgets'}>
    <div class="heading"><div><h2>{warningsOnly ? 'Weekly budget warning' : 'Weekly repository budgets'}</h2><p>{date(report!.from)} to {date(report!.to)} · resets Monday, local time</p></div>
      {#if warningsOnly}<Button onclick={() => go('analytics')}>View budgets</Button>{/if}
    </div>
    <ul>
      {#each rows as row (row.project)}
        <li class:warning={row.warning}>
          <div class="summary"><strong title={row.project}>{base(row.project)}</strong><span>{amount(row, row.used)} / {amount(row, row.limit)}</span></div>
          <div class="bar" aria-hidden="true"><span style:width="{Math.min(100, row.usedPct)}%"></span><i style:left="{Math.min(100, row.elapsedPct)}%"></i></div>
          <p class="outlook">{outlook(row)}</p>
          {#if row.unit === 'usd'}<p>Claude API-equivalent subtotal, list prices {report!.priceAsOf}.{row.unpricedCalls ? ` ${row.unpricedCalls} calls cannot be priced; total cost and pace may be higher.` : ' Not a subscription bill.'}</p>{/if}
        </li>
      {/each}
    </ul>
    {#if !warningsOnly}<p>Read-only limits from <code>[budgets]</code> in config.toml. Bar tick shows elapsed week. Forecast uses recorded usage and the quota-card pace calculation; incomplete local history can understate usage. Agents keep running.</p>{/if}
  </section>
{/if}

<style>
  .overview { grid-column: 1 / -1; }
  .budgets { border: 1px solid var(--border); border-radius: var(--r-md); background: var(--surface-panel); padding: var(--sp-6); min-width: 0; }
  .heading, .summary { display: flex; align-items: baseline; justify-content: space-between; flex-wrap: wrap; gap: var(--sp-3); }
  h2 { font-size: var(--fs-md); margin: 0; }
  p { color: var(--text-dim); font-size: var(--fs-sm); line-height: 1.5; margin: var(--sp-2) 0 0; overflow-wrap: anywhere; }
  ul { list-style: none; padding: 0; margin: var(--sp-4) 0; display: grid; gap: var(--sp-5); }
  li { min-width: 0; }
  .summary strong, .summary span { overflow-wrap: anywhere; }
  .summary span { font-variant-numeric: tabular-nums; color: var(--text); font-size: var(--fs-sm); }
  .bar { height: var(--sp-2); margin-top: var(--sp-2); background: var(--border); position: relative; overflow: hidden; border-radius: var(--r-sm); }
  .bar span { display: block; height: 100%; background: var(--accent); }
  .bar i { position: absolute; top: 0; bottom: 0; width: 1px; background: var(--text); }
  .warning .bar span { background: var(--warn); }
  .warning .outlook { color: var(--warn); }
  .budget-error { display: grid; justify-items: start; gap: var(--sp-2); }
</style>

import type { Agent } from './api/overview';

export interface SidebarQuota { text: string; period: string; value: string; short: string; note: string; percent: number | null; stale: boolean; unlimited: boolean }

/** Account quota, never project usage. Missing observations are not zero. */
export function sidebarQuota(agent: Agent, now: number, scanned = true): SidebarQuota {
  // short: what the one-line row shows; the bare percent, or the state word when there is no number.
  const result = (period: string, value: string, text: string, note: string, percent: number | null = null, stale = false, unlimited = false): SidebarQuota =>
    ({ text, period, value, short: unlimited ? '∞' : percent === null ? value : `${Math.round(percent)}%`, note, percent, stale, unlimited });
  if (!agent.probed) return result('Usage', 'Checking…', 'Checking usage…', 'Reading provider');
  if (!agent.found) return result('Agent', 'Not installed', 'Not installed', 'See Settings for setup');
  if (agent.error) return result('Usage', 'Unavailable', 'Usage unavailable', 'Could not refresh usage');
  // No limits to read: the turns typed today are the usage, and the reason is said instead of a bar.
  if (agent.quotaReason && !agent.windows?.length) {
    if (!scanned) return result('Today', 'Reading…', 'Reading usage…', 'Awaiting first scan');
    // The row shows a compact count, "3×" (a bare "3" reads like a model name), capped at "99+" so the
    // name keeps its room at the narrowest width; its title, the accessible name and the preview say
    // what it counts.
    const turns = agent.today.turns ?? 0, count = `${turns} ${turns === 1 ? 'turn' : 'turns'}`;
    return { ...result('Today', count, agent.quotaReason, `${count} today`), short: turns > 99 ? '99+' : `${turns}×` };
  }
  const main = (agent.windows ?? []).filter(w => !w.name.includes(' · '));
  // Keep the primary period stable; do not switch to a different period on reset.
  const w = main.find(w => !w.unlimited) ?? main[0];
  if (!w) return result('Usage', scanned ? 'Unknown' : 'Reading…', scanned ? 'Usage unknown' : 'Reading usage…', scanned ? 'No quota reported' : 'Awaiting first scan');
  const period = w.label || w.name;
  const shownPeriod = period === 'premium' ? 'Premium' : period;
  const reset = Date.parse(w.resetsAt ?? '');
  const observed = Date.parse(w.observedAt);
  const relative = (ms: number) => {
    const minutes = Math.max(1, Math.ceil(ms / 60000));
    if (minutes >= 1440) return `${Math.floor(minutes / 1440)}d ${Math.floor(minutes % 1440 / 60)}h`;
    if (minutes >= 60) return `${Math.floor(minutes / 60)}h ${minutes % 60}m`;
    return `${minutes}m`;
  };
  // No cap means no number that can go stale or reset; only the observation's age is worth noting.
  if (w.unlimited) {
    const old = w.state === 'stale' || w.state === 'reset' || (Number.isFinite(reset) && reset <= now);
    return result(shownPeriod, 'Unlimited', `${period} · unlimited`, old && Number.isFinite(observed) ? `Last seen ${relative(now - observed)} ago` : 'No usage cap', null, old, true);
  }
  if (w.state === 'reset' || (Number.isFinite(reset) && reset <= now)) return result(shownPeriod, 'Reset', `${period} window reset`, 'Awaiting reading');
  if (w.state === 'unknown') return result(shownPeriod, 'Unknown', `${period} · usage unknown`, 'No reliable reading');
  const stale = w.state === 'stale';
  const note = stale ? (Number.isFinite(observed) ? `Last seen ${relative(now - observed)} ago` : 'Last known reading')
    : Number.isFinite(reset) ? `Resets in ${relative(reset - now)}` : 'Reset time unknown';
  if (!Number.isFinite(w.usedPct) || w.usedPct < 0) return result(shownPeriod, 'Unknown', `${period} · usage unknown`, 'No reliable reading');
  return result(shownPeriod, `${Math.round(w.usedPct)}% used`, `${period} · ${Math.round(w.usedPct)}% used${stale ? ' (last seen)' : ''}`, note, Math.min(100, w.usedPct), stale);
}

/** Compact visible labels; the full activity remains in the provider's accessible name. */
export function sidebarActivityLabel(activity: string): string {
  return ({'No live session':'', 'Needs approval':'Approval', 'May need approval':'Approval possible', 'Work failed':'Failed', 'Turn completed':'Turn done', 'Ready for input':'Ready', 'Last known session state':'State stale', 'Reading sessions…':'Checking…'} as Record<string,string>)[activity] ?? activity;
}

export function sidebarActivity(items: { state: string; exact: boolean; stale?: boolean }[], incomplete = false): string {
  const current = items.filter(i => !i.stale);
  if (!current.length && items.length) return 'Last known session state';
  if (!current.length && incomplete) return 'Discovery unavailable';
  const label = (value: string) => incomplete ? `${value} · discovery incomplete` : value;
  const approvals = current.filter(i => i.state === 'permission');
  if (approvals.length) return label(approvals.some(i => i.exact) ? 'Needs approval' : 'May need approval');
  if (current.some(i => i.state === 'failed')) return label('Work failed');
  if (current.some(i => i.state === 'working' || i.state === 'pending')) return label('Working');
  if (current.some(i => i.state === 'idle')) return label('Turn completed');
  if (current.some(i => i.state === 'ready')) return label('Ready for input');
  return 'No live session';
}

export function sidebarGroup(id: string): string {
  if (id === 'overview' || id === 'analytics') return '';
  if (['hive', 'tasks', 'terminals', 'sessions', 'commands'].includes(id)) return 'Workspace';
  if (['brain', 'config'].includes(id)) return 'Memory & setup';
  return 'Inspect';
}

import type { PaneInfo, Tab } from './terminals.svelte';

export type TerminalTarget = { key:string; tab:Tab; pane?:never } | { key:string; pane:PaneInfo; tab?:never };

/** A live workspace is represented by its panes, not also by its containing
 * tab. Ended tabs remain reachable so their output can still be inspected. */
export function terminalTargets(tabs: readonly Tab[], panes: readonly PaneInfo[]): TerminalTarget[] {
  const liveWorkspace = tabs.some(t => t.kind === 'workspace' && t.status === 'running');
  const visiblePanes = liveWorkspace ? panes : [];
  return [
    ...visiblePanes.map(pane => ({ key:`pane/${pane.id}`, pane })),
    ...tabs.filter(t => !visiblePanes.length || t.kind !== 'workspace' || t.status !== 'running')
      .map(tab => ({ key:`tab/${tab.id}`, tab })),
  ];
}

export function currentTarget(target: TerminalTarget, activeTab: string, tabs: readonly Tab[]): boolean {
  return target.tab ? target.tab.id === activeTab
    : !!tabs.find(t => t.id === activeTab && t.kind === 'workspace' && t.status === 'running') && target.pane.active && target.pane.windowActive;
}

/** Current first, then observed visits; new/unvisited targets keep their order. */
export function orderedTargets(targets: TerminalTarget[], activeTab: string, tabs: readonly Tab[], recent: readonly string[]): TerminalTarget[] {
  const rank = (t: TerminalTarget) => currentTarget(t, activeTab, tabs) ? -1 : recent.includes(t.key) ? recent.indexOf(t.key) : recent.length;
  return [...targets].sort((a, b) => rank(a) - rank(b));
}

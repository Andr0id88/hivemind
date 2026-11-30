/** Persisted terminal keys are mapped to the new backend IDs on recovery. */
export function orderRecoveredTabs<T extends { id: string }>(
  tabs: T[], restored: { id: string; savedTab: string }[],
  ui: { active: string; tabs: string[] | null }, current: string,
): { tabs: T[]; active: string } {
  const saved = new Map(restored.map(t => [t.id, t.savedTab]));
  const order = ui.tabs ?? [];
  const rank = (id: string) => {
    const i = order.indexOf(saved.get(id) ?? id);
    return i < 0 ? order.length : i;
  };
  return {
    tabs: [...tabs].sort((a, b) => rank(a.id) - rank(b.id)),
    active: restored.find(t => t.savedTab === ui.active)?.id ?? restored[0]?.id ?? current,
  };
}

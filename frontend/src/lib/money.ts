/** A cost label for a usage group. Token-only agents (opencode) show nothing. */
export function money(g: { cost: number; unpriced: number; noCost?: boolean }): string {
  if (g.noCost) return "";
  if (g.cost === 0 && g.unpriced > 0) return "—";
  const c = g.cost >= 100 ? `$${Math.round(g.cost).toLocaleString()}` : `$${g.cost.toFixed(2)}`;
  return g.unpriced > 0 ? `${c} + unpriced` : c;
}

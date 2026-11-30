/** The Learn line's account of the proposals the sweep's checks threw out:
 *  "3 dropped (evidence 2, slug 1)", most first. Sessions swept before the
 *  reasons were kept count only in n: the rest shows as "earlier". */
export function droppedLine(n: number, reasons: Record<string, number> | null | undefined): string {
  const rs = Object.entries(reasons ?? {}).filter(([, k]) => k > 0)
    .sort(([a, x], [b, y]) => y - x || a.localeCompare(b));
  const known = rs.reduce((s, [, k]) => s + k, 0);
  const parts = rs.map(([r, k]) => `${r} ${k}`);
  if (parts.length && n > known) parts.push(`earlier ${n - known}`);
  return parts.length ? `${n} dropped (${parts.join(", ")})` : `${n} dropped`;
}

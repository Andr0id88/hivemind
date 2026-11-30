// The next (dir 1) or previous (dir -1) of ids after cur, round the ends;
// with cur not among them, the first or the last.
export function cycle<T>(ids: T[], cur: T, dir: 1 | -1): T | undefined {
  if (!ids.length) return undefined;
  const i = ids.indexOf(cur);
  if (i < 0) return dir === 1 ? ids[0] : ids[ids.length - 1];
  return ids[(i + dir + ids.length) % ids.length];
}

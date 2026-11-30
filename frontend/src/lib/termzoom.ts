// A terminal's font size: the setting plus its own Ctrl + / Ctrl − zoom.
// Zoom stays within 6–32; a setting above 32 (config.toml allows up to 48)
// is kept as it is and may zoom to 48, never cut down to 32.
export function termSize(base: number, zoom: number): number {
  const hi = base > 32 ? 48 : 32;
  return Math.min(hi, Math.max(Math.min(6, base), base + zoom));
}

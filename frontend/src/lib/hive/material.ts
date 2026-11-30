// Deepen the metal's midtones without flattening its specular reflections.
// Evaluated only when caching a sprite; the live animation uses drawImage.
export function metalExposure(peak: number, depth: number): number {
  return 0.10 + 0.90 * Math.pow(Math.max(0, Math.min(255, peak)) / 255, Math.max(1, depth) - 1);
}

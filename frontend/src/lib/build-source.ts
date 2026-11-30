import type { DevelopmentSource } from './api/development';

/** Whether the source and branch build tools show: only for a contributor,
 *  whose Hivemind checkout was detected or whose source folder is saved. A
 *  release install sees version and update controls alone. A failed read
 *  shows the tools with its error, so the failure is visible. */
export function sourceToolsVisible(source: Pick<DevelopmentSource, 'saved' | 'detected'> | null, error: string): boolean {
  if (!source) return !!error;
  return !!(source.saved || source.detected);
}

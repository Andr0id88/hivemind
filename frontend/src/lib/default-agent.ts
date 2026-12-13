import { AGENTS, isManual } from './agents.ts';

/** The agent new work starts with. An explicit defaults.agent always wins.
 *  Empty means the first installed agent in the order Claude Code, Codex,
 *  Copilot, Gemini; while that is unknown (null) or none is installed, it is
 *  Claude Code. */
export function resolveDefaultAgent(choice: string, installed: readonly string[] | null): string {
  if (choice) return choice;
  return AGENTS.find((a) => !isManual(a.id) && installed?.includes(a.id))?.id ?? 'claude';
}

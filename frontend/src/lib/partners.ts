import { isManual } from "./agents.ts";

// The partner the Agent menu offers first: another vendor, for a view that
// is really a second one. A manual agent (agents.ts) is offered, but after
// every other partner: the picker pre-selects the first, and a manual agent
// is never chosen for the user.
const ORDER: Record<string, string[]> = {
  claude: ["codex", "copilot", "gemini", "opencode"],
  codex: ["claude", "copilot", "gemini", "opencode"],
  copilot: ["claude", "codex", "gemini", "opencode"],
  gemini: ["claude", "codex", "copilot", "opencode"],
  opencode: ["claude", "codex", "copilot", "gemini"],
};

export function partnerOrder(from: string): string[] {
  return manualLast(ORDER[from] ?? ["claude", "codex", "copilot", "gemini", "opencode"]);
}

/** ids with manual agents moved after the others, each group in its order.
 *  When only manual agents are left, one of them is first. */
export function manualLast(ids: string[]): string[] {
  return [...ids.filter((a) => !isManual(a)), ...ids.filter(isManual)];
}

/** Whether the Agent menu reads the active pane: only when it opens. Moving
 *  between its list and the partner picker keeps the pane it was opened on,
 *  even if focus moved meanwhile. */
export function readsPane(before: string, now: string): boolean {
  return before === "" && now !== "";
}

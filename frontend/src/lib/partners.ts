// The partner the Agent menu offers first: another vendor, for a view that
// is really a second one.
const ORDER: Record<string, string[]> = {
  claude: ["codex", "copilot", "gemini"],
  codex: ["claude", "copilot", "gemini"],
  copilot: ["claude", "codex", "gemini"],
  gemini: ["claude", "codex", "copilot"],
};

export function partnerOrder(from: string): string[] {
  return ORDER[from] ?? ["claude", "codex", "copilot", "gemini"];
}

/** Whether the Agent menu reads the active pane: only when it opens. Moving
 *  between its list and the partner picker keeps the pane it was opened on,
 *  even if focus moved meanwhile. */
export function readsPane(before: string, now: string): boolean {
  return before === "" && now !== "";
}

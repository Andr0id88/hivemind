// The agents, as the window names them: a static copy of the Go registry
// (internal/agent/names.go), which a Go test keeps equal to this list.
// manual is agent.Info.Manual: never chosen automatically (never a default
// or pre-selected partner) and never a team member; only an explicit choice
// starts it.
export const AGENTS = [
  { id: "claude", name: "Claude Code" },
  { id: "codex", name: "Codex" },
  { id: "copilot", name: "Copilot CLI" },
  { id: "gemini", name: "Gemini" },
  { id: "opencode", name: "opencode", manual: true },
] as const;

export type AgentID = (typeof AGENTS)[number]["id"];

export function agentName(id: string): string {
  return AGENTS.find((a) => a.id === id)?.name ?? id;
}

/** Whether an agent only starts by an explicit choice (agent.Info.Manual). */
export function isManual(id: string): boolean {
  const a = AGENTS.find((x) => x.id === id);
  return !!a && "manual" in a && a.manual;
}

// Agents without a read-only headless run, with the reason. Council, review,
// pipelines, proposals, prompt wording and the Tools run use headless runs, so
// their pickers show these as unavailable. A Go test keeps the text equal to
// agent.Unsupported (internal/agent/capabilities.go).
export const HEADLESS_UNAVAILABLE: Record<string, string> = {
  gemini: "Gemini cannot be limited to read-only runs (its MCP servers cannot be turned off per run)",
};

/** The agents as picker options for a headless feature: one without a headless run is disabled and says why. */
export function headlessOptions(except = ""): { value: string; label: string; disabled?: boolean }[] {
  return AGENTS.filter((a) => a.id !== except).map((a) => {
    const why = HEADLESS_UNAVAILABLE[a.id];
    return why ? { value: a.id, label: `${a.name} (unavailable: ${why})`, disabled: true } : { value: a.id, label: String(a.name) };
  });
}

// How each agent's read-only run is started, shown as the Hive's execution
// details; an agent without one shows its declared reason instead.
const HEADLESS_MODES: Record<string, string> = {
  claude: "claude -p --permission-mode plan --restricted --strict-mcp-config",
  codex: "codex exec --sandbox read-only -c mcp_servers={}",
  copilot: "copilot --prompt --no-ask-user --disable-builtin-mcps, no tools allowed",
  opencode: "opencode run --standalone --agent hivemind-readonly, isolated configuration and data, no MCP or plugins",
};

export function headlessMode(id: string): string {
  const why = HEADLESS_UNAVAILABLE[id];
  return why ? `No read-only run: ${why}.` : HEADLESS_MODES[id] ?? id;
}

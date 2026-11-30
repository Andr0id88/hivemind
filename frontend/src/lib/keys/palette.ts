import { fuzzy } from "./fuzzy.ts";

interface Candidate { id: string; title: string; description?: string; group: string; palette?: boolean; label?: () => string; available?: () => boolean }
const suggestions: Record<string, string[]> = {
  terminals: ["terminal.background.focus", "terminal.switch", "agents.working", "agent.menu", "prompts.saved", "terminal.new"],
  sessions: ["sessions.open", "session.resume", "session.files", "prompts.open"],
  hive: ["issues.menu", "task.start", "work.review", "work.issues", "team.dashboard"],
  tasks: ["issues.menu", "task.start", "work.review", "work.issues", "team.dashboard"],
  settings: ["terminal.background.focus", "sidebar.toggle", "ui.zoom.in", "ui.zoom.out"],
};

/** Recents and suggestions are disjoint. Typing searches every available command. */
export function paletteRows<T extends Candidate>(all: T[], query: string, recent: readonly string[], view: string): { command: T; section: string }[] {
  const candidates = all.filter(c => c.palette !== false && c.available?.() !== false);
  if (query.trim()) return candidates.map(command => ({ command, score: fuzzy(query, `${command.group}: ${command.label?.() ?? command.title} ${command.description ?? ""}`) }))
    .filter(x => x.score !== null).sort((a, b) => b.score! - a.score!).slice(0, 8).map(({ command }) => ({ command, section: "Commands" }));
  const byID = new Map(candidates.map(c => [c.id, c]));
  const used = new Set<string>();
  const pick = (ids: readonly string[], section: string, limit: number) => {
    const rows: { command: T; section: string }[] = [];
    for (const id of ids) {
      const command = byID.get(id);
      if (!command || used.has(id)) continue;
      used.add(id); rows.push({ command, section });
      if (rows.length === limit) break;
    }
    return rows;
  };
  const history = pick(recent, "Recent", 2);
  return [...history, ...pick([...(suggestions[view] ?? []), "sessions.open", "agents.working", "project.choose", "settings.open", "help.show"], view === "terminals" ? "For this terminal" : "For this view", 6 - history.length)];
}

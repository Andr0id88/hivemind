import { fuzzy } from "./fuzzy.ts";

interface Candidate { id: string; title: string; description?: string; keywords?: string; settingKey?: string; settingGroup?: string; group: string; palette?: boolean; label?: () => string; available?: () => boolean }
const suggestions: Record<string, string[]> = {
  terminals: ["terminal.background.focus", "terminal.switch", "agents.working", "agent.menu", "prompts.saved", "terminal.new"],
  sessions: ["sessions.open", "session.resume", "session.files", "prompts.open"],
  hive: ["issues.menu", "task.start", "work.review", "work.issues", "team.dashboard"],
  tasks: ["issues.menu", "task.start", "work.review", "work.issues", "team.dashboard"],
  settings: ["terminal.background.focus", "sidebar.toggle", "ui.zoom.in", "ui.zoom.out"],
};

/** Recents and suggestions are disjoint. Typing searches every available command. */
export function paletteRows<T extends Candidate>(all: T[], query: string, recent: readonly string[], view: string, filter = "All"): { command: T; section: string }[] {
  const candidates = all.filter(c => c.palette !== false && c.available?.() !== false);
  const q = query.trim().toLowerCase();
  if (q) {
    const words = q.split(/\s+/);
    const score = (c: Candidate) => {
      const title = (c.label?.() ?? c.title).toLowerCase();
      if (c.settingKey === q || title === q) return 10000;
      if (title.startsWith(q)) return 5000;
      if (title.includes(q)) return 4000;
      const text = `${c.group} ${title} ${c.description ?? ""}`.toLowerCase();
      if (words.every(w => text.includes(w))) return 3000 - text.length / 100;
      const keywords = c.keywords;
      if (keywords && words.every(w => keywords.includes(w))) return 2000;
      // Long keys + help make arbitrary subsequences very noisy. Reserve
      // fuzzy command abbreviations for action names and saved prompts.
      return c.settingKey || c.settingGroup || c.id === "settings.open" ? null : fuzzy(q, c.group + " " + title);
    };
    return candidates.map(command => ({ command, score: score(command) }))
      .filter(x => x.score !== null).sort((a, b) => b.score! - a.score!)
      .map(({ command }) => ({ command, section: "Matches" }));
  }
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
  const first = filter === "Settings" ? [...history, ...pick([
    "setting.defaults.agent", "setting.bug_hunt.model", "setting.terminal.font_size",
    "setting.sidebar.theme", "setting.startup.recovery", "updates.open",
  ], "Common settings", 6)] : [...history, ...pick([...(suggestions[view] ?? []), "sessions.open", "agents.working", "project.choose", "settings.open", "help.show"], view === "terminals" ? "For this terminal" : "For this view", 6 - history.length)];
  const section = (c: Candidate) => c.settingGroup ? (filter === "Settings" ? c.settingGroup : "Settings · " + c.settingGroup) : c.group;
  const rest = candidates.filter(c => !used.has(c.id))
    .sort((a, b) => section(a).localeCompare(section(b)) || a.title.localeCompare(b.title));
  return [...first, ...rest.map(command => ({command, section: section(command)}))];
}

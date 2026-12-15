// The commands that exist whatever view is showing.
import { openDictation } from "../dictation.svelte";
import { AGENTS } from "../agents";
import { recentDirs } from "../api/overview";
import { nav, note, type View } from "../nav.svelte";
import { inbox } from "../inbox.svelte";
import { nextNeed } from "../needs";
import { errText } from "../api/rpc";
import { terminalTargets } from "../terminal-targets";
import { terminals } from "../terminals.svelte";
import { settingsTools, toolKeywords } from "../settings-navigation";
import { groupName } from "../settings-model";
import { settings } from "../settings.svelte";
import { zoomUI } from "../appearance.svelte";
import { commands, type Command } from "./commands.svelte";
import { keys } from "./keys.svelte";
import { move, open } from "./lists";
import { VIEWS } from "../viewlist";
import { sidebar } from "../sidebar.svelte";
import { focusInput } from "./focus";
import { previews } from "../previews.svelte";

export { VIEWS };

let navigation = 0;
let switchingTerminal = false;

/** Shows a view and puts focus in it, so j and k work at once: in the
 *  terminal on show for Terminals, so typing goes on where it left off. A
 *  view that put focus somewhere itself keeps it. */
export function go(view: View) {
  const visit = ++navigation;
  if (view === "tasks") {
    if (["overview", "tools", "attention"].includes(nav.workTab)) nav.workTab = nav.workTab === "attention" ? "overview" : "tasks";
    view = "hive";
  }
  nav.view = view;
  if (view === "overview" || view === "analytics") nav.overviewTab = view === "analytics" ? "usage" : "live";
  if (view === "brain") nav.knowledgeTab = "memories";
  if (view === "config") nav.knowledgeTab = nav.configTab === "skills" ? "skills" : nav.configTab === "prompts" ? "prompts" : "instructions";
  if (view === "sessions" || view === "commands") nav.sessionsTab = view === "commands" ? "activity" : "conversations";
  nav.terminalContext = false;
  nav.palette = false;
  nav.help = false;
  nav.urls = false;
  nav.newTerminal = false;
  nav.bugHunt = false;
  nav.startTeam = false;
  nav.projectPicker = false;
  nav.issueDialog = false;
  nav.issuesMenu = false;
  nav.navigationMenu = false;
  nav.continueTerminal = false;
  nav.agentMenu = "";
  nav.savedPrompts = false;
  nav.promptEditor = null;
  nav.picker = null;
  if (nav.preview) previews.dismiss();
  setTimeout(() => {
    // A dialog opened since navigation now owns the keyboard.
    if (visit !== navigation || nav.view !== view || keys.modal) return;
    if (view === "terminals" && terminals.focusActive()) return;
    const main = document.querySelector<HTMLElement>("main");
    if (main && !main.contains(document.activeElement)) main.focus({ preventScroll: true });
  }, 0);
}

/** Only ask the user to choose when there is more than one destination.
 * Resolve tmux panes before counting: one workspace tab can hold many agents. */
export async function switchTerminal() {
  if (switchingTerminal) return;
  switchingTerminal = true;
  const visit = navigation, from = nav.view;
  let cancelled = false;
  const cancel = (e: KeyboardEvent) => { if (e.key === "Escape") cancelled = true; };
  window.addEventListener("keydown", cancel);
  const current = () => !cancelled && visit === navigation && nav.view === from && !nav.picker && !nav.newTerminal && !nav.bugHunt && !nav.startTeam && !nav.projectPicker && !nav.help && !nav.preview && !nav.agentMenu && !nav.continueTerminal && !nav.issueDialog && !nav.issuesMenu && !nav.navigationMenu && !nav.palette && !nav.urls;
  try {
    const panes = terminals.tabs.some(t => terminals.isWorkspace(t.id)) ? await terminals.panes() : [];
    if (!current()) return;
    const targets = terminalTargets(terminals.tabs, panes ?? []);
    if (targets.length > 1) { nav.picker = "terminals"; return; }
    const target = targets[0];
    if (target?.pane) {
      const workspace = terminals.tabs.find(t => terminals.isWorkspace(t.id));
      if (!workspace) { go("terminals"); return; }
      await terminals.selectPane(target.pane.id);
      if (!current() || !terminals.isWorkspace(workspace.id)) return;
      terminals.active = workspace.id;
    } else if (target?.tab) {
      terminals.active = target.tab.id;
    }
    go("terminals");
  } catch (e) {
    if (current()) { note(`Could not switch terminal: ${errText(e)}`, 4000); nav.picker = "terminals"; }
  } finally {
    switchingTerminal = false;
    window.removeEventListener("keydown", cancel);
  }
}

export function registerGlobal(): () => void {
  const list: Command[] = [
    { id: "voice.open", title: "Voice typing", group: "Workspace", run: openDictation },
    { id: "team.start", title: "Start a team: lead and specialists in one tmux window", group: "Workspace", run: () => { nav.startTeam = true; } },
    { id: "project.choose", description: "Filter the workspace to one project or return to all projects.", title: "Choose project or All projects", group: "Workspace", run: () => { nav.projectPicker = true; } },
    { id: "team.dashboard", title: "Show team dashboard", group: "Work", run: () => { nav.workTab = "teams"; go("tasks"); } },
    { id: "navigation.menu", title: "Navigate Hivemind", description: "Choose an app view with J/K and Enter", group: "Go to", run: () => { nav.palette = false; nav.navigationMenu = true; } },
    { id: "issues.menu", description: "Find, create or review a GitHub issue in the selected repository.", title: "Issues: development control center", group: "Workspace", run: () => { nav.issuesMenu = true; } },
    ...(["find", "create", "start", "review"] as const).map(intent => ({ id: `issues.${intent}`, title: ({find:"Find issue",create:"Create issue",start:"Start or resume issue work",review:"Review completed issue work"})[intent], group: "Issues", run: () => { nav.workTab = intent === "review" ? "review" : "issues"; go("tasks"); nav.issueIntent = intent === "review" ? "" : intent; } })),
    { id: "work.issues", title: "Open GitHub issue board", group: "Work", run: () => { nav.workTab = "issues"; go("tasks"); } },
    { id: "work.review", title: "Open review queue", group: "Work", run: () => { nav.workTab = "review"; go("tasks"); } },
    { id: "sessions.open", description: "Search session titles and projects, then open a conversation to read its history.", title: "Find and open a session", group: "Workspace", run: () => { nav.picker = "sessions"; } },
    { id: "terminal.switch", title: "Switch terminal or pane", description: "Return to another workspace", group: "Workspace", run: switchTerminal },
    { id: "terminal.context", title: "Show active terminal context", group: "Workspace", available: () => nav.view === "terminals", run: () => { if (nav.view === "terminals") nav.terminalContext = true; } },
    { id: "agents.working", title: "Show agent activity", description: "Sessions, attention requests and recorded work failures", group: "Workspace", run: () => { nav.picker = "working"; } },
    { id: "bug.hunt", title: "Bug hunt", description: "Review a repository with OpenCode through a local endpoint", group: "Workspace", run: () => { nav.bugHunt = true; } },
    { id: "agent.menu", title: "Ask another agent about this session", description: "Second opinion, review or pair", group: "Workspace", run: () => { nav.agentMenu = "menu"; } },
    { id: "agent.opinion", title: "Second opinion on this session", group: "Workspace", run: () => { nav.agentMenu = "opinion"; } },
    { id: "agent.review", title: "Review this session's changes", group: "Workspace", run: () => { nav.agentMenu = "review"; } },
    { id: "agent.pair", title: "Pair another agent with this session", group: "Workspace", run: () => { nav.agentMenu = "pair"; } },
    // From a waiting agent's pane, the next one; from anywhere else, the first.
    { id: "needs.next", title: "Go to the next agent that needs you", group: "Workspace", run: async () => {
      const here = await terminals.context().catch(() => null);
      const next = nextNeed(inbox.attention, here?.session ?? "");
      if (!next) { note("No agent needs you"); return; }
      try { await inbox.show(next); } catch (e) { note(`Could not go to it: ${errText(e)}`, 4000); }
    } },
    { id: "palette.open", title: "Command palette", group: "App", run: () => { nav.paletteMode = "commands"; nav.palette = true; }, palette: false },
    { id: "prompts.open", description: "Search previous prompts, answers and Knowledge notes in one place.", title: "Search every prompt", group: "App", run: () => { nav.paletteMode = "prompts"; nav.palette = true; } },
    { id: "prompts.saved", title: "Open saved prompts", description: "Fill in a prompt and paste or launch it", group: "Workspace", run: () => { nav.savedPrompts = true; } },
    { id: "prompts.new", title: "New saved prompt", group: "Workspace", run: () => { nav.promptEditor = { id: "", text: "" }; } },
    { id: "urls.open", title: "Open a URL in Firefox", description: "Find links on screen or in terminal scrollback", group: "Workspace", run: () => { nav.urls = true; } },
    { id: "help.show", title: "Keyboard shortcuts", group: "App", run: () => { nav.help = true; } },
    { id: "preview.show", title: "Browse previews", description: "Find saved images, documents, logs and source files", group: "App", run: () => previews.show() },
    { id: "keys.hints", title: "Open the leader menu", group: "App", run: () => keys.openHints() },
    { id: "view.filter", title: "Search this view", group: "App", palette: false, run: () => {
      const f = document.querySelector<HTMLElement>("main [data-filter]");
      if (f) f.focus(); else { nav.paletteMode = "commands"; nav.palette = true; }
    } },
    { id: "view.input", title: "Focus this view's input", group: "App", run: () => {
      if (nav.view === "terminals" && terminals.focusActive()) return;
      focusInput(document.querySelector("main"));
    } },
    ...VIEWS.map((v) => ({ id: `go.${v.id}`, title: v.name, description: v.id === "hive" ? "Former Hive and Work: tasks, queue, issues, review, teams and tools" : v.id === "brain" ? "Former Memory and Library: memories, instructions, skills and reusable prompts" : undefined, group: "Go to", run: () => go(v.id) })),
    ...([{id:"analytics",name:"Overview: Usage & history"},{id:"commands",name:"Sessions: All activity"},{id:"config",name:"Knowledge: Instructions"}] as const).map(v => ({id:`go.${v.id}`,title:v.name,group:"Go to",run:()=>go(v.id)})),
    { id: "go.tasks", title: "Work: Queue", description: "Work, tasks and worktrees", group: "Go to", run: () => { nav.workTab = "tasks"; go("tasks"); } },
    // Keep the old Board action and custom bindings.
    { id: "go.board", title: "Work: Queue (legacy Board)", group: "Go to", palette: false, run: () => { nav.workTab = "tasks"; go("tasks"); } },
    { id: "settings.open", description: "Change how Hivemind starts, looks and behaves. Filter this menu by Settings to jump to a control.", title: "Settings", group: "Go to", run: () => go("settings") },
    ...settingsTools.map(tool => ({
      id: tool.id, title: groupName(tool.group), description: tool.detail, keywords: toolKeywords(tool),
      group: "Settings", settingGroup: "System", run: () => { nav.settingsGroup = tool.group; go("settings"); },
    })),
    { id: "terminal.background.focus", title: "Toggle Focus background", group: "Appearance",
      label: () => settings.get("terminal.background_focus", false) ? "Turn off Focus background" : "Turn on Focus background",
      status: () => settings.get("terminal.background_focus", false) ? "On" : "Off",
      description: "Dim the artwork for long lines and split panes",
      available: () => settings.get<string>("terminal.background", "live") !== "none",
      run: async () => {
        await settings.set("terminal.background_focus", !settings.get("terminal.background_focus", false));
        const error = settings.errors["terminal.background_focus"];
        note(error ? `Could not change Focus background: ${error}` : `Focus background ${settings.get("terminal.background_focus", false) ? "on" : "off"}`);
      } },
    { id: "sidebar.toggle", title: "Hide or show the sidebar", group: "Appearance", run: () => sidebar.toggle() },
    { id: "ui.zoom.in", title: "Larger text", group: "Appearance", run: () => zoomUI(1) },
    { id: "ui.zoom.out", title: "Smaller text", group: "Appearance", run: () => zoomUI(-1) },
    { id: "ui.zoom.reset", title: "Text at 100 %", group: "Appearance", run: () => zoomUI(0) },
    { id: "list.down", title: "Next item", group: "List", palette: false, run: ({ list }) => move(list, "down") },
    { id: "list.up", title: "Previous item", group: "List", palette: false, run: ({ list }) => move(list, "up") },
    { id: "list.first", title: "First item", group: "List", palette: false, run: ({ list }) => move(list, "first") },
    { id: "list.last", title: "Last item", group: "List", palette: false, run: ({ list }) => move(list, "last") },
    { id: "list.open", title: "Open the item", group: "List", palette: false, run: ({ list }) => open(list) },
    { id: "task.start", description: "Choose a repository and an agent, then review the task before launching it.", title: "Start a task in its own worktree", group: "Work", run: () => { nav.workTab = "tasks"; nav.workCompose++; go("tasks"); } },
    { id: "session.files", description: "Inspect the files touched by the selected session in Sessions.", title: "Files this session changed", group: "Go to", run: () => { nav.sessionTab = "files"; go("sessions"); } },
    { id: "inbox.show", title: "Running agents, and which need you", group: "Go to", run: () => go("overview") },
    // The list of who needs you, wherever it is on screen: the sidebar's, or
    // the title bar's pill or the rail's bell; else the Overview.
    { id: "needs.open", title: "Who needs you", group: "Go to", run: () => {
      const row = document.querySelector<HTMLElement>("[data-needs] [data-item]");
      if (row) { row.focus(); return; }
      const trigger = document.querySelector<HTMLElement>(".needs .trigger");
      if (trigger) { trigger.click(); return; }
      go("overview");
    } },
    { id: "analytics.7", title: "Overview usage, last 7 days", group: "Go to", run: () => { nav.analyticsDays = 7; go("analytics"); } },
    { id: "analytics.30", title: "Overview usage, last 30 days", group: "Go to", run: () => { nav.analyticsDays = 30; go("analytics"); } },
    { id: "config.library", title: "Knowledge: shared knowledge library and editor", group: "Go to", run: () => { nav.configTab = "library"; go("config"); } },
    { id: "config.instructions", title: "Knowledge: instructions", group: "Go to", run: () => { nav.configTab = "instructions"; go("config"); } },
    { id: "config.source", title: "Knowledge: one source of instructions for every agent", group: "Go to", run: () => { nav.configTab = "source"; go("config"); } },
    { id: "config.rules", title: "Knowledge: rules from my corrections", group: "Go to", run: () => { nav.configTab = "rules"; go("config"); } },
    { id: "config.mcp", title: "Knowledge: MCP servers", group: "Go to", run: () => { nav.configTab = "mcp"; go("config"); } },
    { id: "config.skills", title: "Knowledge: skills", group: "Go to", run: () => { nav.configTab = "skills"; go("config"); } },
    { id: "hive.run", title: "Workspace tools: single run", group: "Go to", run: () => { nav.hiveMode = "run"; nav.workTab = "tools"; go("hive"); } },
    { id: "hive.pipeline", title: "Workspace tools: pipelines", group: "Go to", run: () => { nav.hiveMode = "pipeline"; nav.workTab = "tools"; go("hive"); } },
    { id: "hive.council", title: "Ask the council: every agent, one question", group: "Go to", run: () => { nav.hiveMode = "council"; nav.workTab = "tools"; go("hive"); } },
    { id: "paste.inspect", title: "Inspect pasted images", group: "Terminal",
      available: () => nav.view === "terminals" && !!terminals.paste?.images.length,
      run: () => {
        const paste = terminals.paste;
        if (nav.view === "terminals" && paste?.images.length) paste.inspecting = paste.images[0];
      } },
    { id: "paste.clear", title: "Clear pasted images", group: "Terminal", run: async () => { await terminals.clearPasted(); } },
    { id: "terminal.next", title: "Next terminal tab", group: "Terminal", run: () => { terminals.step(1); go("terminals"); } },
    { id: "terminal.prev", title: "Previous terminal tab", group: "Terminal", run: () => { terminals.step(-1); go("terminals"); } },
    { id: "terminal.close", title: "Close this terminal tab", group: "Terminal", run: () => {
      if (nav.view === "terminals" && terminals.active) void terminals.requestClose(terminals.active);
    } },
    { id: "terminal.new", description: "Choose an agent, repository and layout for a new terminal.", title: "New terminal: agent, split or window, repository", group: "Terminal", run: () => { nav.newTerminal = true; } },
    { id: "terminal.continue", title: "Continue the active terminal with another agent", group: "Terminal", run: () => { nav.continueTerminal = true; } },
    { id: "terminal.fullscreen", title: "Toggle terminal fullscreen", group: "Terminal", run: () => {
      if (nav.view !== "terminals") return;
      nav.terminalFullscreen = !nav.terminalFullscreen;
      setTimeout(() => terminals.focusActive(), 0);
    } },
    // A new workspace window in the most recent project, as the Terminals
    // view would open it.
    ...[...AGENTS, { id: "shell", name: "Shell" }].map((a) => ({
      id: `terminal.${a.id}`, title: `${a.name} in a new window, latest project`, group: "Terminal",
      run: async () => {
        const dirs = await recentDirs(1);
        nav.view = "terminals";
        await terminals.place({ kind: a.id, dir: dirs[0] ?? "" }, "window");
      },
    })),
  ];
  return commands.add(...list);
}

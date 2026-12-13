// Which view is showing and what it is showing, shared by the shell, the
// palette, the keyboard commands and the views: a command can say "Analytics,
// 30 days" only if the 30 lives here and not inside the view.
import type { Run } from "./api/hive";
import type { Issue, IssueProject, IssueDraft } from "./api/issues";
import type { Period, Shown } from "./cmdview";
import { project } from "./project.svelte";

export type View = "overview" | "sessions" | "commands" | "terminals" | "tasks" | "analytics" | "brain" | "config" | "hive" | "settings";

export const nav = $state({
  view: "overview" as View,
  overviewTab: "live" as "live" | "usage",
  knowledgeTab: "memories" as "memories" | "instructions" | "skills" | "prompts",
  sessionsTab: "conversations" as "conversations" | "activity",
  sessionFilters: { query: "", content: "both" as "prompts" | "answers" | "both", agent: "", showShort: false },
  terminalContext: false,
  session: null as { agent: string; id: string } | null,
  sessionScope: "",
  sessionTab: "prompts", // the session detail's tab: prompts, timeline, files
  sessionAt: "", // a moment the session's Timeline opens at, once (a command's time)
  palette: false,
  paletteMode: "commands" as "commands" | "prompts", // Ctrl K or Ctrl P; Tab flips it
  help: false,
  urls: false,
  newTerminal: false,
  bugHunt: false,
  rebuild: false,
  startTeam: false,
  projectPicker: false,
  issueDialog: false,
  issuesMenu: false,
  navigationMenu: false,
  issueIntent: "" as "" | "find" | "create" | "start" | "review",
  issueTarget: null as { project: IssueProject; issue: Issue } | null,
  issueDraftTarget: null as IssueDraft | null,
  workTask: "",
  workCompose: 0,
  workBoard: "",
  workTab: "overview",
  workSelection: "",
  continueTerminal: false,
  agentMenu: "" as "" | "menu" | "opinion" | "review" | "pair", // the Agent menu: closed, its list, or choosing a partner
  savedPrompts: false, // the saved prompts picker and form (leader p)
  savedPromptID: "", // one-shot direct selection from the command palette
  promptEditor: null as { id: string; text: string } | null, // new (id "") or editing a saved prompt
  picker: null as "sessions" | "terminals" | "working" | null,
  terminalFullscreen: false,
  preview: false,
  previewFullscreen: false,
  note: "", // a few words in the status bar, gone after a moment (see note())
  analyticsDays: 7,
  configTab: "library",
  settingsKey: "",
  settingsGroup: "", // one-shot destination, for shortcuts into Settings
  approvalsScope: "global",
  hiveMode: "run",
  pendingRun: null as Run | null,
  brainNote: "", // a note the palette opens in the Brain
  // The Activity view's filters: kept here, so leaving the view keeps them.
  commands: { text: "", agent: "", status: "" as Shown, period: "today" as Period, dir: "", session: "" },
});

/** Opens a session; with at, on its Timeline at that moment. */
export function openSession(agent: string, id: string, moment = "") {
  nav.sessionsTab = "conversations";
  nav.sessionScope = project.dir;
  nav.session = { agent, id };
  if (moment) { nav.sessionTab = "timeline"; nav.sessionAt = moment; }
  nav.view = "sessions";
  nav.palette = false;
  // The keyboard goes with it: onto the session's row, so j and k work at
  // once, unless something in the view took focus itself.
  // The list may still be loading: look again for a moment.
  const at = Date.now();
  const place = () => {
    const a = document.activeElement;
    const free = !a || a === document.body || a === document.querySelector("main");
    if (!free || nav.view !== "sessions") return;
    const row = document.querySelector<HTMLElement>("main [data-item].sel");
    if (row) { row.focus(); return; }
    if (Date.now() - at < 1500) setTimeout(place, 100);
    else document.querySelector<HTMLElement>("main")?.focus();
  };
  setTimeout(place, 0);
}

let noteTimer: ReturnType<typeof setTimeout> | undefined;
/** Says something briefly in the status bar: "No agent needs you". */
export function note(text: string, ms = 2500) {
  nav.note = text;
  clearTimeout(noteTimer);
  noteTimer = setTimeout(() => { nav.note = ""; }, ms);
}

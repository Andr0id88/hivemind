import { service } from "./rpc";

const O = service("OverviewService");

export type State = "live" | "stale" | "reset" | "unknown";

export interface Forecast { enough: boolean; perHour: number; exhausts?: string; beforeReset: boolean }
export interface Window {
  name: string; label: string; state: State; usedPct: number; observedAt: string; resetsAt?: string;
  pace: number; unlimited: boolean; used: number; limit: number; forecast: Forecast;
}
export interface Agent {
  id: string; name: string; found: boolean; probed: boolean; binary: string; version: string; plan: string;
  quotaFrom: string; windows: Window[] | null;
  /** Why the agent shows no limits at all ("Gemini does not report limits locally"); absent when its limits are read. */
  quotaReason?: string;
  /** turns: prompts typed today. */
  today: { tokens: number; cacheReadPct: number; sessions: number; turns?: number };
  skipped: number; error?: string; formatWarning?: string;
}
export interface Day { Date: string; Tokens: Record<string, number> }
export interface Session { agent: string; id: string; project: string; model: string; last: string; calls: number; tokens: number }
export interface Status {
  generatedAt: string; agents: Agent[]; daily: Day[]; recent: Session[] | null;
  tapEnabled: boolean; lastScan?: string;
  /** A scan that has run for a while: files examined of those listed. */
  scanning?: { running: boolean; started: string; done: number; total: number };
  /** Something the status bar should say: notifications on but undeliverable. */
  notice?: string;
}

export const getStatus = (project = ""): Promise<Status> => project ? O("GetProject", project) : O("Get");

export interface Pane { session: string; window: string; id: string; socket?: string }
export interface Live { pid: number; pane?: Pane; discovery?: "codex-daemon"; stale?: boolean }
export interface LiveDiscoveryStatus {
  error: string; observedAt: string; stale: boolean; limited: boolean;
}
export interface Hit { agent: string; session: string; project: string; title: string; at: string; text: string; kind?: "prompt" | "answer"; prompt?: string; live?: Live }
export interface SessionRow { agent: string; id: string; project: string; title: string; first: string; last: string; prompts: number; live?: Live; fav?: boolean; short?: boolean }
export interface Detail extends SessionRow { promptList: { at: string; text: string }[]; answerList?: { at: string; text: string }[]; resume: string }

const S = service("SessionsService");
/** Codex daemon discovery can fail independently of directly observed CLIs. */
export const getLiveDiscovery = (): Promise<LiveDiscoveryStatus> => S("LiveDiscovery");
/** A favourite stays at the top of every session list. */
export const favouriteSession = (agent: string, id: string, on: boolean): Promise<void> => S("Favourite", agent, id, on);
export const searchPrompts = (q: string, agent = "", limit = 100, project = ""): Promise<Hit[] | null> => project ? S("SearchProject", q, agent, limit, project) : S("Search", q, agent, limit);
export type SearchContent = "prompts" | "answers" | "both";
export const searchContent = (q: string, agent = "", limit = 100, project = "", content: SearchContent = "both"): Promise<Hit[] | null> => S("SearchContent", q, agent, limit, project, content);
export const listSessions = (agent = "", limit = 200, project = ""): Promise<SessionRow[] | null> => project ? S("ListProject", agent, limit, project) : S("List", agent, limit);
export const getSession = (agent: string, id: string): Promise<Detail> => S("Get", agent, id);

/** A file a session wrote: path relative to its repository (or whole outside one). */
export interface ChangedFile { path: string; abs: string; tools: string[] | null; writes: number; last: string; exists: boolean }
export interface ChangedRepo { root: string; files: ChangedFile[] | null }
export interface FileDiff { kind: "working" | "commits" | "none"; text: string; truncated?: boolean; note?: string }
export interface Writer { agent: string; session: string; title: string; project: string; tools: string[] | null; writes: number; last: string }
export const sessionFiles = (agent: string, id: string): Promise<ChangedRepo[] | null> => S("Files", agent, id);
export const sessionFileDiff = (agent: string, id: string, abs: string): Promise<FileDiff> => S("FileDiff", agent, id, abs);
export const fileWriters = (abs: string): Promise<Writer[] | null> => S("Writers", abs);
export const jumpToPane = (agent: string, id: string): Promise<void> => S("Jump", agent, id);

// Directories recent sessions ran in that still exist, newest first: what
// every directory picker offers. Asked each time a picker is shown, so a
// project started meanwhile is in it.
export const recentDirs = (limit = 40): Promise<string[]> => S<string[] | null>("Directories", limit).then((d) => d ?? []);
export const projectFavourites = (): Promise<string[]> => S<string[] | null>("ProjectFavourites").then((d) => d ?? []);
export const toggleProjectFavourite = (dir: string): Promise<{ dir: string; on: boolean }> => S("ToggleProjectFavourite", dir);

/** One step of a session: a prompt, an assistant turn or a tool call. */
export interface Step {
  at: string; kind: "prompt" | "turn" | "tool"; text: string; tool?: string; files?: string[]; failed?: boolean;
  input?: number; output?: number; cacheRead?: number; cacheWrite?: number; cost?: number; hasCost?: boolean; detail?: string;
}
/** The newest steps, and how many older ones were left out. */
export interface Steps { rows: Step[] | null; dropped: number; noFile?: boolean; note?: string }
export const getTimeline = (agent: string, id: string): Promise<Steps> => S("Timeline", agent, id);

export interface SessionExportPreview { token: string; markdown: string; masked: number; filename: string }
export const previewSessionExport = (agent: string, id: string): Promise<SessionExportPreview> => S("PreviewExport", agent, id);
export const saveSessionExport = (token: string, path: string): Promise<string> => S("SaveExport", token, path);

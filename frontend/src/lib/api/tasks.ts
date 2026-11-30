import { service } from "./rpc";

export interface Task {
  workflow?:WorkflowEntry[];
  id: string; title: string; prompt: string; agent: string; model?:string; codexReasoning?:string;codexPermission?:string; permissionRevision?:string; repo: string; base: string; baseCommit: string;
  branch: string; worktree: string; created: string; archivedAt?:string; state: "open" | "merged" | "discarded" | "archived"; note?: string;
  checkReady?: boolean; checkReason?: string;
  finalTaskSha?:string; integrationSha?:string;
  live: "working" | "idle" | "permission" | "pending" | "ready" | "stopped"; why: string; activity: string; issueUrl?: string;
}
export interface TaskDiff { tip: string; commits: string[] | null; files: string[] | null; untracked: string[] | null; dirty: boolean; patch: string; truncated: boolean }
export interface Loss { commits: string[] | null; uncommitted: string[] | null; ignored: string[] | null; fingerprint: string }

const T = service("TaskService");
export const listTasks = (): Promise<Task[] | null> => T("List");
export const startTask = (dir: string, agent: string, prompt: string): Promise<Task> => T("Start", dir, agent, prompt);
export const taskDiff = (id: string): Promise<TaskDiff> => T("Diff", id);
export const taskLosses = (id: string): Promise<Loss> => T("Losses", id);
export const mergeTask = (id: string, seen: string): Promise<{ how: string; into: string }> => T("Merge", id, seen);
export const setTaskArchived=(id:string,archived:boolean):Promise<Task>=>T("SetArchived",id,archived);
export const discardTask = (id: string, fingerprint: string): Promise<void> => T("Discard", id, fingerprint);

export interface ReviewView {
  subject: string; runId: string; author: string; reviewer: string; started: string; handoff?: string;
  status: "running" | "done" | "failed" | "cancelled" | "unknown"; output: string; error?: string;
}
const R = service("ReviewService");
export const reviewerFor = (author: string): Promise<{ agent: string; why: string }> => R("ReviewerFor", author);
export const reviewTask = (id: string, reviewer: string): Promise<ReviewView> => R("ReviewTask", id, reviewer);
export const taskReviews = (id: string): Promise<ReviewView[] | null> => R("ForTask", id);

export interface CheckRun { id:string; command:string; directory:string; snapshot:{head:string;base:string;fingerprint:string}; started:string; ended?:string; status:string; exit:number; output:string; truncated:boolean; error?:string }
export interface CheckView { command:string; ready:boolean; reason:string; latest?:CheckRun; history:CheckRun[] }
export const taskChecks=(id:string):Promise<CheckView>=>T("Checks",id);
export const runTaskChecks=(id:string):Promise<void>=>T("RunChecks",id);
export const cancelTaskChecks=(id:string):Promise<void>=>T("CancelChecks",id);

export interface WorkflowEntry {kind:'guidance'|'cancellation-request'|'completion'|'launch-review'|'reassignment';text:string;created:string;agent:string;previousAgent?:string}
export const recordTaskWorkflow=(id:string,kind:string,text:string):Promise<Task>=>T('RecordWorkflow',id,kind,text);

export const getTask=(id:string):Promise<Omit<Task,"live"|"why"|"activity">>=>T("Get",id);

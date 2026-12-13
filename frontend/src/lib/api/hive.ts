import { service } from "./rpc";

export interface Run {
  id: string; agent: string; dir: string; prompt: string; argv: string[] | null; status: "running" | "done" | "failed" | "cancelled";
  started: string; ended?: string; exitCode: number; output: string; error?: string; session?: string; why?: string;
}
const H = service("HiveService");
export const bugHuntModels = (): Promise<string[] | null> => H("BugHuntModels");
export const startBugHunt = (dir: string, model: string, focus: string): Promise<Run> => H("StartBugHunt", dir, model, focus);
export const startRun = (agent: string, dir: string, prompt: string): Promise<Run> => H("Start", { agent, dir, prompt });
export const startAuto = (dir: string, prompt: string, expected: string): Promise<Run> => H("StartAuto", dir, prompt, expected);
export const listRuns = (n = 50): Promise<Run[] | null> => H("List", n);
export const cancelRun = (id: string): Promise<void> => H("Cancel", id);

export interface Candidate { agent: string; name: string; tier: number; tierName: string; left: number; unlimited: boolean; note: string }
export interface Decision { agent: string; why: string; candidates: Candidate[] | null }
export const routeNow = (): Promise<Decision> => H("Route");

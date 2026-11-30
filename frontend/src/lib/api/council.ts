import { service } from "./rpc";

export interface Seat { agent: string; runId?: string; status: string; output: string; error?: string }
export interface Council {
  id: string; question: string; dir: string; started: string; synthWhy?: string; note?: string;
  seats: Seat[]; synthesis: Seat; status: "answering" | "synthesizing" | "done" | "failed";
}
/** What asking would start: who answers, who writes the synthesis and why. */
export interface Plan { agents: string[] | null; synth: string; why: string; runs: number }

const C = service("CouncilService");
export const councilPlan = (): Promise<Plan> => C("Plan");
export const askCouncil = (question: string, dir: string, plan: Plan): Promise<Council> => C("Ask", question, dir, plan);
export const listCouncils = (n = 20): Promise<Council[] | null> => C("List", n);
export const cancelCouncil = (id: string): Promise<void> => C("Cancel", id);

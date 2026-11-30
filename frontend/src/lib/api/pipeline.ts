import { service } from "./rpc";

export type Kind = "second-opinion" | "review-diff" | "plan-implement-verify";
/** A step's handoff in the fixed form; absent when the agent answered in free text. */
export interface Report { body: string; goal: string; done: string; verified: string; open: string; files: string[] | null; commands: string[] | null }
export interface Step { name: string; agent: string; status: string; runId?: string; handoff?: string; output?: string; note?: string; report?: Report }
export interface Pipeline { id: string; kind: Kind; dir: string; goal: string; agents: Record<string, string>; steps: Step[]; status: string; note?: string; created: string }
export interface Handover { agent: string; dir: string; prompt: string }

const P = service("PipelineService");
export const startPipeline = (kind: Kind, dir: string, goal: string, agents: Record<string, string>): Promise<Pipeline> =>
  P("Start", { kind, dir, goal, agents });
export const listPipelines = (n = 30): Promise<Pipeline[] | null> => P("List", n);
export const handover = (id: string): Promise<Handover> => P("Handover", id);
export const continuePipeline = (id: string): Promise<void> => P("Continue", id);

export const kinds: { id: Kind; name: string; roles: { role: string; label: string }[]; goal: string }[] = [
  { id: "second-opinion", name: "Second opinion", goal: "The question",
    roles: [{ role: "answer", label: "Answers" }, { role: "review", label: "Reviews the answer" }] },
  { id: "review-diff", name: "Review the diff", goal: "What the change is for (optional)",
    roles: [{ role: "review", label: "Reviews git diff HEAD" }] },
  { id: "plan-implement-verify", name: "Plan → implement → verify", goal: "What to build",
    roles: [{ role: "plan", label: "Plans" }, { role: "implement", label: "Implements with you, in a terminal" }, { role: "verify", label: "Checks the diff against the plan" }] },
];

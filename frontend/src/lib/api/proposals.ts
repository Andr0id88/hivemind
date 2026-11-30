import { service } from "./rpc";
import type { Document } from "./knowledge";
import type { DiffResult } from "./config";

export interface ProposalRequest {
  scope: string; kind: "skill" | "instructions"; path: string; name: string;
  brief: string; agent: string; model: string; base?: Document; draft?: string;
}
export interface Proposal {
  id: string; status: "running" | "ready" | "failed" | "cancelled" | "applied";
  agent: string; model: string; scope: string; kind: string; base: Document;
  text: string; notes: string[] | null; context: string[] | null; affected: string[] | null;
  agents: string[] | null; error?: string; started: string;
}
export interface ProposalReview { token: string; text: string; diff: DiffResult; errors: string[]; warnings: string[] }
const K = service("KnowledgeService");
export const startProposal = (request: ProposalRequest): Promise<Proposal> => K("StartProposal", request);
export const getProposal = (id: string): Promise<Proposal> => K("Proposal", id);
export const cancelProposal = (id: string): Promise<void> => K("CancelProposal", id);
export const forgetProposal = (id: string): Promise<void> => K("ForgetProposal", id);
export const reviewProposal = (id: string, text: string): Promise<ProposalReview> => K("ReviewProposal", id, text);
export const applyProposal = (id: string, token: string): Promise<Document> => K("ApplyProposal", id, token);

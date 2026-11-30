import { service } from "./rpc";
import type { DiffResult, IFile } from "./config";

export interface Evidence { agent: string; session: string; project: string; at: string; excerpt: string }
/** A rule my repeated corrections suggest, and the prompts behind it. */
export interface Proposal { id: string; key: string; rule: string; sessions: number; count: number; agents: string[] | null; first: string; last: string; evidence: Evidence[] | null }
export interface RulePreview { text: string; diff: DiffResult }

const C = service("CorrectionsService");
export const proposals = (): Promise<Proposal[]> => C("Proposals");
export const dismiss = (id: string): Promise<void> => C("Dismiss", id);
export const ruleTargets = (): Promise<IFile[] | null> => C("RuleTargets");
export const previewRule = (path: string, rule: string): Promise<RulePreview> => C("PreviewRule", path, rule);
export const addRule = (path: string, rule: string, preview: string): Promise<void> => C("AddRule", path, rule, preview);

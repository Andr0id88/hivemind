import { service } from "./rpc";
import type { DiffResult } from "./config";

export type SourceState = "no-source" | "missing" | "in-sync" | "out-of-date" | "drifted" | "conflict" | "unmanaged" | "outside";
export interface SourceTarget { name: string; path: string; readBy: string[] | null; state: SourceState; managed?: boolean; note?: string; also?: string; resolved?: string }
export interface SourceStatus { name: string; source: string; sourceExists: boolean; targets: SourceTarget[] | null; error?: string }
/** A previewed write: the text, and what it was made from. */
export interface SourcePlan { target: string; text: string; before: string; sourceHash: string; diff: DiffResult; overwrites: boolean; resolved?: string }

const S = service("SourceService");
export const sourceStatus = (scope: string): Promise<SourceStatus> => S("Status", scope);
export const previewImport = (scope: string, from: string): Promise<SourcePlan> => S("PreviewImport", scope, from);
export const importSource = (scope: string, p: SourcePlan): Promise<void> => S("Import", scope, p);
export const previewRender = (scope: string, target: string): Promise<SourcePlan> => S("Preview", scope, target);
export const writeRender = (scope: string, p: SourcePlan): Promise<void> => S("Write", scope, p);
export const previewPull = (scope: string, target: string): Promise<SourcePlan> => S("PreviewPull", scope, target);
export const pullSource = (scope: string, p: SourcePlan): Promise<void> => S("Pull", scope, p);

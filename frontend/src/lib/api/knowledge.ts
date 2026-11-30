import { service } from "./rpc";
import type { DiffResult } from "./config";
import type { SourceStatus } from "./onesource";
import { SvelteMap } from "svelte/reactivity";

export interface Entry { path: string; name: string; kind: string; description: string; agents: string[] | null; readOnly: boolean; shared: boolean; exists: boolean; skillDir?: string }
export interface Document { path: string; resolved: string; text: string; revision: string }
export interface Inventory { entries: Entry[]; warnings: string[]; source: SourceStatus; vault: string; audit?: InstructionAudit[] }
export interface SyncState { scopes: string[] | null; checked: string; worker: string; updated: number; errors: string[] | null }
const K = service("KnowledgeService");
export const library = (scope: string): Promise<Inventory> => K("List", scope);
export const openDocument = (scope: string, path: string): Promise<Document> => K("Open", scope, path);
export const saveDocument = (scope: string, doc: Document, text: string): Promise<Document> => K("Save", scope, doc, text);
export const createDocument = (scope: string, kind: string, name: string, text: string): Promise<Document> => K("Create", scope, kind, name, text);
export const shareSkill = (scope: string, path: string): Promise<string[]> => K("ShareSkill", scope, path);
export const setSync = (scope: string, enabled: boolean): Promise<void> => K("SetSync", scope, enabled);
export const syncStatus = (): Promise<SyncState> => K("SyncStatus");
export const syncNow = (): Promise<SyncState> => K("SyncNow");
export const setupMemory = (): Promise<string> => K("SetupMemory");

// Drafts survive changing views in this window, without writing private text
// to browser storage. Each draft retains the revision originally opened.
export const drafts = new SvelteMap<string, { doc: Document; text: string }>();
if (typeof window !== "undefined") window.addEventListener("beforeunload", e => {
  if (drafts.size) { e.preventDefault(); e.returnValue = ""; }
});

export interface InstructionAudit { agent: string; mode: string; files: {path: string; state: string; reason: string}[]; notes: string[] }
export interface FileHistory { entries: {id: string; captured: string; bytes: number}[]; limit: number; note: string }
export interface EditReview { diff: DiffResult; targets: {path: string; state: string; managed?: boolean; diff: DiffResult}[] }
export const history = (scope: string, path: string): Promise<FileHistory> => K("History", scope, path);
export const historyVersion = (scope: string, path: string, id: string): Promise<Document> => K("HistoryVersion", scope, path, id);
export const reviewSave = (scope: string, doc: Document, text: string): Promise<EditReview> => K("ReviewSave", scope, doc, text);
export const instructionVersions = (): Promise<Record<string,string>> => K("InstructionVersions");

export interface RecoveryDraft { id: string; scope: string; doc: Document; text: string; updated: string; version: number }
export interface RecoveryList { drafts: RecoveryDraft[]; warnings: string[] }
export interface RecoveryView { draft: RecoveryDraft; current: Document | null; conflict: boolean; error: string }
export const recoveryDrafts = (): Promise<RecoveryList> => K("RecoveryDrafts");
export const rememberRecovery = (scope: string, doc: Document, text: string): Promise<void> => K("RememberDraft", scope, doc, text);
export const compareRecovery = (id: string): Promise<RecoveryView> => K("CompareDraft", id);
export const discardRecovery = (id: string): Promise<void> => K("DiscardDraft", id);
export const clearRecovery = (): Promise<void> => K("ClearRecovery");

import { service } from "./rpc";

export interface NoteView { path: string; name: string; title: string; description: string; type: string; modified: string }
export interface LinkView { name: string; path: string }
export interface Write { agent: string; session: string; tool: string; at: string; writes: number }
export interface NoteDetail extends NoteView { text: string; links: LinkView[] | null; backlinks: NoteView[] | null; lastWrite?: Write }
export interface Index { path: string; lines: number; bytes: number; tokens: number }
export interface Mapping { folder: string; link: string; project: string }
export interface BrainStatus { vault: string; notes: number; types: Record<string, number>; indexes: Index[] | null; mappings: Mapping[] | null }
export interface Problem { kind: string; path: string; text: string; fix: string }
export interface Gets { agent: string; index: string; notes: number; note: string }
/** A note another agent's session suggests, in the vault's own form. */
export interface Candidate { id: string; agent: string; session: string; project: string; excerpt: string; path: string; text: string; related: string[] | null }
export interface Plan { path: string; text: string; index: string; indexLine: string; indexBefore: string }

const B = service("BrainService");
export const brainStatus = (): Promise<BrainStatus> => B("Status");
export const searchNotes = (q: string, limit = 100): Promise<NoteView[] | null> => B("Search", q, limit);
export const getNote = (path: string): Promise<NoteDetail> => B("Note", path);
import type { Graph } from "../graph/model";
export const brainGraph = (): Promise<Graph> => B("Graph");
export const brainHealth = (): Promise<Problem[] | null> => B("Health");
export const brainFor = (dir: string): Promise<Gets[] | null> => B("For", dir);
export const candidates = (): Promise<Candidate[] | null> => B("Candidates");
export const dismissCandidate = (id: string): Promise<void> => B("Dismiss", id);
export const previewNote = (path: string, text: string): Promise<Plan> => B("Preview", path, text);
export const acceptNote = (id: string, p: Plan): Promise<Accepted> => B("Accept", id, p);

/** A note the brain sweep proposes from a finished session: a new note, or
 *  an update of target. text is the note as it would be written (new) or
 *  the new body (update). */
export interface SweepCandidate {
  id: string; agent: string; session: string; created: string; action: "new" | "update"; slug: string; target: string;
  type: string; topic: string; folder: string; description: string; body: string; why: string; how: string;
  confidence: "high" | "medium" | "low"; evidence: string; alsoFor: "" | "claudemd" | "k8sgotcha"; alsoLine: string;
  baseHash: string; converted: boolean; sessions: string[] | null; state: string; commit: string; text: string; title: string; project: string;
  /** Set once the sweep wrote it: why it waits, failed, or has no commit. */
  reason: string; path: string; appended: boolean; appliedAt: string;
}
/** What the sweep wrote on its own. added: applied and undone, newest
 *  first; waiting: not yet written; notWritten: failed. noGit: the vault
 *  has no git, so the sweep proposes (sweepCandidates) instead. */
export interface SweepLog { noGit: boolean; added: SweepCandidate[]; waiting: SweepCandidate[]; notWritten: SweepCandidate[] }
export interface UpdatePlan { path: string; text: string; before: string; stale: boolean; diff: string }
/** What accepting writes, as its preview showed it: sent back unchanged. */
export interface SweepPlan { body: string; new?: Plan; update?: UpdatePlan }
/** A written note: commit is "" when the vault has no git or the commit failed. */
export interface Accepted { path: string; commit: string; noGit: boolean; error?: string }
/** dropped: proposals the checks threw out; droppedSessions: sessions whose
 *  proposals were all thrown out (not "nothing": the model did propose);
 *  dropReasons: dropped by the check that threw each out. */
export interface SweepStatus {
  on: boolean; last: string; queued: number; failed: number; nothing: number; done: number; dropped: number; droppedSessions: number;
  dropReasons?: Record<string, number> | null;
  running: number; costUsd: number; atRisk: number;
  /** applied: written by the sweep; waiting: held back because the changes
   *  in a file they touch could not be committed first. */
  applied: number; waiting: number;
  /** The last look's error, "" once one goes through. */
  lastError: string;
  /** Another Hivemind on this machine holds the sweep's lock: this one does not sweep. */
  otherSweeper: boolean;
}
export interface SweptSession { agent: string; id: string; reason: string; sweptAt: string; attempts: number; nextTry: string }
export const sweepStatus = (): Promise<SweepStatus> => B("SweepStatus");
export const sweepCandidates = (): Promise<SweepCandidate[] | null> => B("SweepCandidates");
export const sweepLog = (): Promise<SweepLog> => B("SweepLog");
export const sweepFailures = (): Promise<SweptSession[] | null> => B("SweepFailures");
export const sweepPreview = (id: string, body: string): Promise<SweepPlan> => B("SweepPreview", id, body);
export const sweepAccept = (id: string, p: SweepPlan): Promise<Accepted> => B("SweepAccept", id, p);
export const sweepDismiss = (ids: string[]): Promise<void> => B("SweepDismiss", ids);
export const sweepRetry = (agent: string, id: string): Promise<void> => B("SweepRetry", agent, id);
export const undoAccept = (sha: string): Promise<void> => B("Undo", sha);

/** What an accept did, in a line. */
export function wrote(a: Accepted): string {
  if (a.error) {
    // The server's errors open with "the note is written, but"; said once here.
    const why = a.error.split("; ").map((e) => e.replace(/^the note is written, but /, "")).join("; ");
    return a.commit ? `Wrote ${a.path}. Committed ${a.commit.slice(0, 7)}, but ${why}` : `Wrote ${a.path}, but ${why}`;
  }
  if (a.noGit) return `Wrote ${a.path}. The vault is not a git repository, so this cannot be undone here.`;
  return a.commit ? `Wrote ${a.path}. Committed ${a.commit.slice(0, 7)}.` : `Wrote ${a.path}.`;
}

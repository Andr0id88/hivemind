import { service } from "./rpc";

export type BoardState = "queued" | "running" | "review" | "ready" | "checks" | "done" | "failed";
export interface BoardItem {
  id: string; prompt: string; repo: string; agent: string; pinned: boolean; state: BoardState;
  model?:string;codexReasoning?:string;codexPermission?:string;permissionRevision?:string;issueUrl?:string;title?:string;dependencies?:string[];held?:boolean;launchFailed?:boolean;
  taskId?: string; reviewRun?: string; reviewStarting?:boolean; note?: string; checkReason?:string; created: string; updated: string;
}
export interface Board { started: boolean; concurrency: number; stopped?: string; items: BoardItem[] | null }

const B = service("BoardService");
export const getBoard = (): Promise<Board> => B("Get");
export const addToBoard = (prompt: string, repo: string, agent: string): Promise<BoardItem> => B("Add", prompt, repo, agent);
export const removeFromBoard = (id: string): Promise<void> => B("Remove", id);
export const setBoardStarted = (on: boolean): Promise<void> => B("SetStarted", on);
export const setBoardConcurrency = (n: number): Promise<void> => B("SetConcurrency", n);

export const startQueued=(id:string):Promise<BoardItem>=>B('StartQueued',id);
export const releaseQueued=(id:string):Promise<void>=>B('Release',id);
export const setDependencies=(id:string,dependencies:string[]):Promise<void>=>B('SetDependencies',id,dependencies);
export const retryPreparation=(id:string):Promise<void>=>B('RetryPreparation',id);

export const relinkReview=(id:string,run:string):Promise<void>=>B("RelinkReview",id,run);

export const resolveUnstartedReview=(id:string):Promise<void>=>B('ResolveUnstartedReview',id);

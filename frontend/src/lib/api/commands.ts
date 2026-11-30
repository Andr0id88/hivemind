import { service } from "./rpc";

/** A shell command an agent ran (kind "c"), or a file it wrote (kind "w",
 *  the path in text), masked. agent, kind and key together name it. */
export interface CommandRow { kind: "c" | "w"; agent: string; key: string; session: string; dir: string; at: string; text: string; tool: string; exit?: number; failed?: boolean; blocked?: boolean; risky?: string }
/** total, failed, blocked and risky are commands; writes are files written. */
export interface Counts { total: number; failed: number; blocked: number; risky: number; writes: number }
export interface CommandResults { rows: CommandRow[] | null; counts: Counts; patterns: string[] | null; own: boolean }
export type Status = "" | "failed" | "blocked" | "risky" | "writes";
export interface Cursor { at: string; agent: string; kind: string; key: string }
export interface CommandQuery {
  text: string; terms: string[] | null; agent: string; risky: boolean; limit: number;
  since?: string; dir?: string; session?: string; status?: Status; writes?: boolean; before?: Cursor | null;
}

const C = service("CommandsService");
export const searchCommands = (q: CommandQuery): Promise<CommandResults> => C("Search", q);

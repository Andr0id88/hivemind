import { service } from "./rpc";

/** One agent's record for one kind of work and language. */
/** One agent's record for a kind of work, in a language or in any ("" lang): the counts the router quotes. */
export interface RecordRow { agent: string; kind: string; lang: string; merged: number; total: number; counted: boolean }
export interface TrackRecord { rows: RecordRow[] | null; since: string; min: number }

const R = service("RecordService");
export const trackRecord = (): Promise<TrackRecord> => R("Record");
export const resetRecord = (): Promise<void> => R("Reset");

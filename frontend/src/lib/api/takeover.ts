import { service } from "./rpc";

/** A handoff written to a file, to be read, edited and sent. */
export interface Draft { path: string; text: string; dir: string; from: string; to: string; session: string }

const T = service("TakeoverService");
export const prepare = (from: string, session: string, to: string): Promise<Draft> => T("Prepare", from, session, to);
export const prepareDir = (from: string, dir: string, to: string): Promise<Draft> => T("PrepareDir", from, dir, to);
export const saveDraft = (path: string, text: string): Promise<void> => T("Save", path, text);
export const loadDraft = (path: string): Promise<string> => T("Load", path);

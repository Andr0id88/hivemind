import { service } from "./rpc";
import type { Blank } from "../blanks";

export type Target = "paste" | "pane" | "task" | "board";
export interface Stamp { modTime: number; size: number }
export interface Prompt { id: string; name: string; target: Target; agent: string; text: string; blanks: Blank[] | null; broken: string; stamp: Stamp }
export interface PromptView extends Prompt { last: Record<string, string> | null; used: string; fav: boolean }
export interface PromptList { dir: string; exists: boolean; prompts: PromptView[] | null }

const P = service("PromptService");
const T = service("TerminalService");
export const listPrompts = (): Promise<PromptList> => P("List");
export const savePrompt = (p: Partial<Prompt>, seen: Stamp = { modTime: 0, size: 0 }): Promise<Prompt> => P("Save", { id: "", agent: "", blanks: [], broken: "", stamp: seen, ...p }, seen);
export const deletePrompt = (id: string, seen: Stamp): Promise<void> => P("Delete", id, seen);
export const createPromptFolder = (): Promise<void> => P("CreateFolder");
export const openPromptFolder = (): Promise<void> => P("OpenFolder");
export const promptUsed = (id: string, values: Record<string, string>): Promise<void> => P("Used", id, values);
export const pasteInto = (pane: string, tab: string, text: string): Promise<void> => T("Paste", pane, tab, text);
export const openInEditor = (id: string): Promise<string> => P("OpenInEditor", id);
export const editorName = (): Promise<string> => P("Editor");
export const favouritePrompt = (id: string, on: boolean): Promise<void> => P("Favourite", id, on);

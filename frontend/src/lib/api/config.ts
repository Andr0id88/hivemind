import { service } from "./rpc";

export interface IFile { name: string; path: string; exists: boolean; size: number; hash: string; readBy: string[] | null; hiddenFor: string[] | null }
export interface Matrix { scope: string; files: IFile[] | null; agents: { agent: string; reads: IFile[] | null }[] | null }
export interface DiffResult { lines: { op: string; text: string }[] | null; added: number; removed: number; same: boolean; tooLong: boolean }

const C = service("ConfigService");
export const instructions = (scope: string): Promise<Matrix> => C("Instructions", scope);
export const diffFiles = (a: string, b: string): Promise<DiffResult> => C("DiffFiles", a, b);
export const previewCreate = (src: string, dst: string): Promise<string> => C("PreviewCreate", src, dst);
export const create = (src: string, dst: string, preview: string): Promise<void> => C("Create", src, dst, preview);

export interface MCPServer {
  agent: string; name: string; scope: string; file: string; transport: string;
  command?: string; args?: string[]; env?: Record<string, string>; url?: string; headers?: Record<string, string>;
}
export interface MCPCopy { target: string; file?: string; preview?: string; command?: string; secrets: boolean; creates: boolean; token?: string }
export const mcpServers = (): Promise<{ servers: MCPServer[] | null; errors: string[] | null }> => C("MCPServers");
export const planMCPCopy = (agent: string, name: string, scope: string, target: string): Promise<MCPCopy> =>
  C("PlanMCPCopy", agent, name, scope, target);
export const applyMCPCopy = (token: string): Promise<void> => C("ApplyMCPCopy", token);

export interface Skill { agent: string; name: string; description: string; dir: string; files: number; bytes: number; system: boolean }
export const skillList = (): Promise<Skill[] | null> => C("Skills");
export const copySkill = (agent: string, name: string, dir: string, target: string): Promise<string> =>
  C("CopySkill", agent, name, dir, target);

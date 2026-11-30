import { service } from "./rpc";
export type PermissionMode = "" | "configured" | "automatic" | "ask";
export interface PermissionSummary {
  mode: PermissionMode; source: string; error: string;
  fields: {key: string; label: string; value: string; source: string; state: "requested" | "configured" | "unknown"}[];
  warnings: string[]; capability: {version: string; supported: boolean; problem: string};
}
const T = service("TerminalService");
export const permissionPreview = (dir: string, mode: PermissionMode): Promise<PermissionSummary> => T("PermissionPreview", dir, mode);

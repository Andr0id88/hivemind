import type { PreviewSet } from "../previews.svelte";
import { service } from "./rpc";
const T = service("TeamService");
export interface TeamRole { id: string; name: string; focus: string }
export interface TeamMember { role: string; agent: string; model: string; pane?: string }
export interface TeamRequest { dir: string; goal: string; members: TeamMember[] }
export interface Team extends TeamRequest { id: string; handoffs: string; created: string; server: string; warning?: string }
export const teamRoles = (): Promise<TeamRole[]> => T("Roles");
export const startTeam = (request: TeamRequest): Promise<Team> => T("Start", request);

export interface TeamReport { name: string; hash: string; size: number; reviewed: boolean; error?: string }
export interface TeamHistory extends Team { reports: TeamReport[] }
export interface TeamHistoryList { teams: TeamHistory[]; warnings: string[] }
export interface TeamPreset { id: string; name: string; members: TeamMember[] }
export const listTeams = (): Promise<TeamHistoryList> => T("History");
export const teamReport = (id:string,name:string): Promise<{text:string;hash:string}> => T("Report",id,name);
export const markReportRead = (id:string,name:string,hash:string): Promise<void> => T("MarkReviewed",id,name,hash);
export const openTeamPane = (id:string,role:string): Promise<string> => T("OpenPane",id,role);
export const teamServer = (): Promise<string> => T("Server");
export const teamPresets = (): Promise<TeamPreset[]> => T("Presets");
export const saveTeamPreset = (preset:TeamPreset): Promise<TeamPreset> => T("SavePreset",preset);
export const deleteTeamPreset = (id:string): Promise<void> => T("DeletePreset",id);

export const previewTeamReport = (id:string,name:string): Promise<PreviewSet & {hash:string}> => T("PreviewReport",id,name);

import { service } from './rpc';
const K=service('KnowledgeService');
export interface BundleSelection { instructions:boolean; skills:boolean; vault:boolean }
export interface Omission { path:string; reason:string }
export interface BundleManifest { version:number; scope:'global'|'project'; selections:string[]; created:string; syncRequested:boolean; entries:{path:string;size:number;sha256:string;link?:string;executable?:boolean}[]; omissions:Omission[]|null }
export interface BundleExport { token:string; filename:string; manifest:BundleManifest }
export interface RestoreChange {existed:boolean;path:string;destination:string;action:string;before:string;after:string;sha256:string;link?:string}
export interface BundleRestore {token:string;scope:string;changes:RestoreChange[];omissions:Omission[]|null;warnings:string[]}
export interface RestoreResult {journal:string;applied:number;complete:boolean;error?:string}
export const previewBundleExport=(scope:string,selection:BundleSelection):Promise<BundleExport>=>K('PreviewBundleExport',scope,selection);
export const saveBundleExport=(token:string,path:string):Promise<string>=>K('SaveBundleExport',token,path);
export const previewBundleRestore=(path:string,scope:string,vault:string):Promise<BundleRestore>=>K('PreviewBundleRestore',path,{scope,vault});
export const applyBundleRestore=(token:string):Promise<RestoreResult>=>K('ApplyBundleRestore',token);

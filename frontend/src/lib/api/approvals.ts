import { service } from "./rpc";

export interface ApprovalRule {
  pattern: string;
  decision: "allow" | "ask" | "deny";
  nativeDecision: string;
  explanation: string;
  locator: string;
  project?: string;
}
export interface ApprovalSource {
  agent: string;
  scope: string;
  path: string;
  resolved?: string;
  format: string;
  status: string;
  message: string;
  reload: string;
  text: string;
  revision: string;
  rules: ApprovalRule[];
  context: { key: string; value: string }[];
}
export interface ApprovalInventory {
  scope: string;
  checked: string;
  sources: ApprovalSource[];
  limitations: string[];
}
const S = service("ApprovalsService");
export const inspectApprovals = (scope: string) => S<ApprovalInventory>("Inspect", scope);

import type { DiffResult } from './config';
export interface ApprovalEditView { source:ApprovalSource; location:string; rules:ApprovalRule[]; editable:boolean; reason:string; global:boolean; stopCopilot:boolean }
export interface ApprovalEditOperation { kind:'add'|'edit'|'remove'; locator:string; pattern:string; decision:string }
export interface ApprovalEditReview { id:string; view:ApprovalEditView; before:string; after:string; removeFile:boolean; diff:DiffResult; created:string }
export interface ApprovalEditBackup { id:string; path:string; scope:string; agent:string; existed:boolean; created:string }
export interface ApprovalEvaluation { output:string; source:string; preview:boolean; limitations:string }
export const openApprovalEditor=(scope:string,who:string,path:string)=>S<ApprovalEditView>('OpenEditor',scope,who,path);
export const reviewApprovalEdit=(scope:string,who:string,path:string,revision:string,op:ApprovalEditOperation)=>S<ApprovalEditReview>('ReviewEdit',scope,who,path,revision,op);
export const applyApprovalEdit=(id:string,globalAck:boolean,stoppedAck:boolean)=>S<ApprovalEditView>('ApplyEdit',id,globalAck,stoppedAck);
export const approvalEditHistory=(scope:string,who:string,path:string)=>S<ApprovalEditBackup[]>('EditHistory',scope,who,path);
export const reviewApprovalRestore=(scope:string,who:string,path:string,revision:string,id:string)=>S<ApprovalEditReview>('ReviewRestore',scope,who,path,revision,id);
export const checkApprovalCommand=(scope:string,path:string,revision:string,reviewID:string,args:string[])=>S<ApprovalEvaluation>('CheckCommand',scope,path,revision,reviewID,args);

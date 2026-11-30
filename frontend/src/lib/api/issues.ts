import { service } from './rpc';
import type { Task } from './tasks';
const I = service('IssueService');
export interface Issue { number:number; revision?:string; title:string; body:string; url:string; state:'open'|'closed'; updatedAt:string; labels:{name:string}[]|null; assignees:{login:string}[]|null }
export interface IssueProject { dir:string; name:string; branch:string; issues:Issue[]; limited:boolean; error?:string }
export interface IssueBoard { projects:IssueProject[]; warnings:string[]; updated:string }
export const listIssues=(scope:string,state:string,query:string):Promise<IssueBoard>=>I('List',scope,state,query);
export const createIssue=(p:IssueProject,title:string,body:string):Promise<Issue>=>I('Create',p.dir,p.name,title,body);
export const assignIssue=(p:IssueProject,i:Issue,agent:string):Promise<Task>=>I('Assign',p.dir,p.name,i.number,agent,p.branch);
export const issueDetail=(p:IssueProject,i:Issue):Promise<Issue & {html:string}>=>I('Detail',p.dir,p.name,i.number);
export interface IssueDraft { id:string; repository:{dir:string;name:string;branch:string}; title:string; body:string; brief?:string; agent?:string; runId?:string; created:string; status:'ready'|'running'|'failed'|'cancelled'; error?:string; output?:string }
export const listIssueDrafts=(scope:string):Promise<IssueDraft[]>=>I('Drafts',scope);
export const startIssueDraft=(p:IssueProject,agent:string,brief:string):Promise<IssueDraft>=>I('StartDraft',p.dir,p.name,agent,brief);
export const cancelIssueDraft=(id:string):Promise<void>=>I('CancelDraft',id);
export const removeIssueDraft=(id:string):Promise<void>=>I('RemoveDraft',id);
export interface IssueSessionLink { id:string;issueUrl:string;project:string;agent:string;session:string;created:string }
export const issueSessionLinks=(scope:string):Promise<IssueSessionLink[]>=>I('SessionLinks',scope);
export const linkIssueSession=(p:IssueProject,i:Issue,agent:string,session:string):Promise<IssueSessionLink>=>I('LinkSession',p.dir,p.name,i.number,agent,session);
export const unlinkIssueSession=(id:string):Promise<void>=>I('UnlinkSession',id);

import type { BoardItem } from './board';
import type { PermissionMode, PermissionSummary } from './permissions';
export interface IssuePlan {dir:string;repository:string;branch:string;number:number;revision:string;agent:string;model:string;codexReasoning?:string;codexPermission?:PermissionMode;brief:{scope:string;acceptance:string;checks:string};dependencies:string[]}
export interface IssueStart {item:BoardItem;task?:Task;error?:string}
export interface IssuePlanReview {token:string;expires:string;plan:IssuePlan;prompt:string;issueUrl:string;baseCommit:string;worktreeCommit?:string;modelSource:string;permissions?:PermissionSummary}
export const reviewIssuePlan=(plan:IssuePlan):Promise<IssuePlanReview>=>I('ReviewPlan',plan);
export const cancelIssuePlanReview=(token:string):Promise<void>=>I('CancelPlanReview',token);
export const queueIssuePlan=(token:string):Promise<BoardItem>=>I('QueuePlan',token);
export const startIssuePlan=(token:string):Promise<IssueStart>=>I('StartPlan',token);
export const labelIssues=(p:IssueProject,label:string):Promise<IssueProject>=>I('LabelIssues',p.dir,p.name,label);

export interface IssueBatchResult {token:string;item?:BoardItem;error?:string}
export const queueIssuePlans=(tokens:string[]):Promise<IssueBatchResult[]>=>I('QueuePlans',tokens);
export interface IssueWorkCounts {total:number;queued:number;running:number;input:number;review:number;integrated:number;stopped:number}
export const issueWorkCounts=(scope:string):Promise<IssueWorkCounts>=>I('WorkCounts',scope);
export interface TaskLaunchChoice {id:string;agent:string;model:string;prompt:string;codexPermission:string;codexReasoning?:string}
export const reviewTaskLaunch=(choice:TaskLaunchChoice):Promise<IssuePlanReview>=>I('ReviewTaskLaunch',choice);
export const confirmTaskLaunch=(token:string):Promise<Task>=>I('ConfirmTaskLaunch',token);

export const resumeIssueTask=(id:string):Promise<Task>=>I("ResumeTask",id);

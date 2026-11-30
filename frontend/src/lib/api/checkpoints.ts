import { service } from './rpc';
const C=service('CheckpointService');
export interface Checkpoint { id:string;created:string;kind:string;head:string;files:number;bytes:number;excluded:string[] }
export interface CheckpointReview { checkpoint:Checkpoint;revision:string;changes:{path:string;action:string;before:string;after:string;patch:string;limited:boolean;beforeMode:string;afterMode:string}[];preserved:string[];indexChanged:boolean;indexPatch:string }
export const listCheckpoints=(id:string):Promise<Checkpoint[]>=>C('List',id);
export const saveCheckpoint=(id:string):Promise<Checkpoint>=>C('Save',id);
export const reviewCheckpoint=(id:string,checkpoint:string):Promise<CheckpointReview>=>C('Review',id,checkpoint);
export const restoreCheckpoint=(id:string,checkpoint:string,revision:string):Promise<{backup:string;journal:string;message:string}>=>C('Restore',id,checkpoint,revision);
export const deleteCheckpoint=(id:string,checkpoint:string):Promise<void>=>C('Delete',id,checkpoint);
export interface AutomaticCheckpointStatus {taskId:string;sessionId:string;phase:'off'|'waiting'|'captured'|'error'|'revoked';checkpointId?:string;capturedAt?:string;error?:string;created?:string}
export interface AutomaticCheckpointInfo {agent:string;supported:boolean;status:AutomaticCheckpointStatus}
export interface AutomaticCheckpointReview {token:string;taskId:string;expires:string;worktree:string;model:string;modelSource:string;prompt:string;head:string;claudeVersion:string}
export const automaticCheckpointStatus=(id:string):Promise<AutomaticCheckpointInfo>=>C('AutomaticStatus',id);
export const reviewAutomaticCheckpoints=(id:string):Promise<AutomaticCheckpointReview>=>C('ReviewAutomatic',id);
export const startAutomaticCheckpoints=(id:string,token:string):Promise<unknown>=>C('StartAutomatic',id,token);
export const cancelAutomaticCheckpointReview=(token:string):Promise<void>=>C('CancelAutomaticReview',token);
export const revokeAutomaticCheckpoints=(id:string):Promise<void>=>C('RevokeAutomatic',id);

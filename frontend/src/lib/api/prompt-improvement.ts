import {service} from './rpc';
import type {DiffResult} from './config';
const P=service('PromptImprovementService');
export interface WordingRequest{agent:string;model:string;text:string;instruction:string}
export interface WordingProposal{id:string;status:'running'|'ready'|'failed'|'cancelled';agent:string;model:string;original:string;text:string;error?:string;started:string}
export interface WordingReview{original:string;text:string;diff:DiffResult;errors:string[]}
export const improveWording=(request:WordingRequest):Promise<WordingProposal>=>P('Start',request);
export const getWording=(id:string):Promise<WordingProposal>=>P('Get',id);
export const cancelWording=(id:string):Promise<void>=>P('Cancel',id);
export const forgetWording=(id:string):Promise<void>=>P('Forget',id);
export const reviewWording=(id:string,original:string,text:string):Promise<WordingReview>=>P('Review',id,original,text);

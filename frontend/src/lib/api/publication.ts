import {service} from './rpc';
export type PublishAction='push'|'draft-pr'|'update-pr'|'comment'|'close-issue';
export interface PublicationRecord {taskId:string;repository:string;issue:number;branch:string;base:string;head:string;finalTaskSha:string;integrationSha:string;checkCommand:string;checkReady:boolean;checkReason:string}
export interface PublicationOperation {plan:{id:string;action:PublishAction;record:PublicationRecord;remote:{pushUrl:string;prUrl:string;prHeadSha:string;prNumber:number;prTitle:string;prBody:string;prUpdated:string;issueState:string;baseSha:string};title:string;body:string;created:string};state:string;receipt:{url:string;sha:string;detail:string};error?:string;updated:string}
const P=service('PublicationService');
export const publicationHistory=(id:string):Promise<PublicationOperation[]>=>P('History',id);
export const publicationPreview=(id:string,action:PublishAction,title:string,body:string):Promise<PublicationOperation>=>P('Preview',id,action,title,body);
export const publicationApply=(token:string):Promise<PublicationOperation>=>P('Apply',token);
export const publicationReconcile=(token:string):Promise<PublicationOperation>=>P('Reconcile',token);

import {SvelteMap} from 'svelte/reactivity';
import type {ApprovalEditView,ApprovalEditReview} from './api/approvals';

// Retained only in this window. Reload/restart must not silently lose an
// unapplied rule draft; opening it again still uses backend revision checks.
export interface ApprovalDraft {
 scope:string; agent:string; path:string; view:ApprovalEditView;
 kind:'add'|'edit'|'remove';locator:string;pattern:string;decision:string;
 baseline:string;review:ApprovalEditReview|null;
}
export const approvalDrafts=new SvelteMap<string,ApprovalDraft>();
export const approvalDraftKey=(scope:string,agent:string,path:string)=>`${scope}\0${agent}\0${path}`;
if(typeof window!=='undefined')window.addEventListener('beforeunload',e=>{
 if(approvalDrafts.size){e.preventDefault();e.returnValue='';}
});

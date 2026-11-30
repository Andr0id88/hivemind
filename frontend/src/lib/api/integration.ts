import {service} from './rpc';
import type {CheckRun} from './tasks';
export interface IntegrationRecord {phase:string;branch:string;beforeSha:string;taskSha:string;resultSha?:string;checkpoint:string;started:string;completed?:string;check?:CheckRun}
export interface IntegrationView {record?:IntegrationRecord;command:string;verified:boolean;canRecover:boolean;reason:string}
const T=service('TaskService');
export const taskIntegration=(id:string):Promise<IntegrationView>=>T('Integration',id);
export const recoverIntegration=(id:string):Promise<void>=>T('RecoverIntegration',id);
export const runIntegrationChecks=(id:string):Promise<void>=>T('RunIntegrationChecks',id);
export const cancelIntegrationChecks=(id:string):Promise<void>=>T('CancelIntegrationChecks',id);

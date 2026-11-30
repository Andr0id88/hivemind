import { service } from './rpc';

export interface DevelopmentSource {
  branch?:string; head?:string; dirty?:boolean; revisionProblem?:string;
  saved: string; detected: string; resolved: string; executable: string; problem: string;
}
export interface BuildRevisions {source:string;branch:string;head:string;dirty:boolean;choices:{name:string;commit:string;kind:string}[];worktrees:{path:string;branch:string;head:string;dirty:boolean;revisionProblem?:string}[]}
export interface BuildRevisionPlan {source:string;ref:string;commit:string;sourceHead:string;sourceBranch:string;dirty:boolean;requiresChoice:boolean;exclusions:string[]}
const D = service('DeveloperService');
export const development = {
  revisions:(source:string):Promise<BuildRevisions>=>D('Revisions',source),
  plan:(source:string,ref:string):Promise<BuildRevisionPlan>=>D('PlanRevision',source,ref),
  source: (): Promise<DevelopmentSource> => D('Source'),
  validate: (path: string): Promise<string> => D('ValidateSource', path),
  save: (path: string): Promise<DevelopmentSource> => D('SaveSource', path),
  reset: (): Promise<DevelopmentSource> => D('ResetSource'),
};

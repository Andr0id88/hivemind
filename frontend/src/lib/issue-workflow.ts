import type { Task } from './api/tasks';

export const issueStages = [
  {id:'input', label:'Needs input'}, {id:'working', label:'Working'},
  {id:'pending', label:'Starting'}, {id:'idle', label:'Idle'},
  {id:'ready', label:'Ready for a prompt'}, {id:'stopped', label:'Stopped'},
  {id:'unstarted', label:'Not started'}, {id:'integrated', label:'Integrated locally'},
  {id:'closed', label:'Closed on GitHub'}, {id:'archived',label:'Archived locally'},
] as const;
export type IssueStage = typeof issueStages[number]['id'];
export function taskStage(t?: Task): IssueStage {
  if (!t || t.state === 'discarded') return 'unstarted';
  if (t.state === 'merged') return 'integrated';
  if (t.state === 'archived') return 'archived';
  return t.live === 'permission' ? 'input' : t.live;
}
export function taskStatus(t: Task): string {
  if (t.state === 'discarded') return 'Previous task discarded';
  return issueStages.find(s => s.id === taskStage(t))!.label;
}
export function canInspect(t: Task): boolean {
  return t.state === 'merged' || t.state === 'open' && ['idle','ready','stopped'].includes(t.live);
}
export function linkedTasks(tasks: Task[], url: string): Task[] {
  const canonical = (s: string) => s.replace(/\/$/, '').toLowerCase();
  return tasks.filter(t => t.issueUrl && canonical(t.issueUrl) === canonical(url))
    .sort((a,b) => Number(b.state === 'open') - Number(a.state === 'open') || Date.parse(b.created) - Date.parse(a.created) || a.id.localeCompare(b.id));
}

export type IssueFilter = 'all' | 'input' | 'working' | 'inspect' | 'drafts' | 'integrated';
export interface IssueView {
  layout: 'list' | 'board'; filter: IssueFilter; state: 'open' | 'closed' | 'all';
  query: string; selected: string; width: number; scroll: number;
}
export function issueView(value: unknown): IssueView {
  const v = value && typeof value === 'object' ? value as Partial<IssueView> : {};
  return {
    layout: v.layout === 'board' ? 'board' : 'list',
    filter: ['input','working','inspect','drafts','integrated'].includes(v.filter ?? '') ? v.filter! : 'all',
    state: v.state === 'closed' || v.state === 'all' ? v.state : 'open',
    query: typeof v.query === 'string' ? v.query.slice(0,500) : '',
    selected: typeof v.selected === 'string' ? v.selected : '',
    width: typeof v.width === 'number' && Number.isFinite(v.width) ? Math.max(35, Math.min(65, v.width)) : 48,
    scroll: typeof v.scroll === 'number' && Number.isFinite(v.scroll) ? Math.max(0,v.scroll) : 0,
  };
}

import type { Task } from './api/tasks';
import type { BoardItem } from './api/board';

export interface WorkspaceRow { key: string; task?: Task; item?: BoardItem; state: string; attention: boolean; inspect: boolean; working: boolean; queued: boolean; at: string }
export const within = (path: string, root: string) => !root || path === root || path.startsWith(root.replace(/\/$/, '') + '/');

/** Recorded state only. An idle agent or an available review is not a checks pass. */
export function workspaceRows(tasks: Task[], items: BoardItem[], scope = ''): WorkspaceRow[] {
  const byTask = new Map(items.filter(i => i.taskId).map(i => [i.taskId!, i]));
  const known = new Set(tasks.map(t => t.id));
  const rows: WorkspaceRow[] = [];
  const add = (task?: Task, item?: BoardItem) => {
    let state = 'Starting', attention = false, inspect = false, working = false, queued = false;
    if (task?.state === 'archived') {state=task.live==='stopped'?'Archived':'Archived · session detected';attention=task.live!=='stopped';working=task.live==='working';}
    else if (task?.state === 'merged') state = 'Integrated locally';
    else if (task?.state === 'discarded') state = 'Discarded';
    else if (item?.state === 'failed') { state = 'Failed'; attention = true; }
    else if (task?.live === 'permission') { state = 'Needs input'; attention = true; }
    else if (item?.state === 'review') { state = 'Review running'; working = true; }
    else if (task?.checkReady && task.live !== 'working') { state = 'Checks passed'; inspect = true; }
    else if (item?.state === 'checks') { state = 'Checks required'; inspect = true; }
    else if (item?.state === 'ready') { state = 'Review available'; inspect = true; }
    else if (task?.live === 'idle') { state = 'Turn finished'; inspect = true; }
    else if (task?.live === 'stopped') { state = 'Agent stopped'; inspect = true; }
    else if (task?.live === 'ready') state = 'Waiting for prompt';
    else if (item?.state === 'done') { state = 'Board run finished'; inspect = !!task; }
    else if (!task && item?.state === 'queued') { state = 'Queued'; queued = true; }
    else { working = true; if (task?.live === 'working' || item?.state === 'running') state = 'Working'; }
    rows.push({ key: task ? `t:${task.id}` : `b:${item!.id}`, task, item, state, attention, inspect, working, queued, at: item?.updated ?? task!.created });
  };
  for (const task of tasks) if (within(task.repo, scope) || within(task.worktree, scope)) add(task, byTask.get(task.id));
  for (const item of items) if ((!item.taskId || !known.has(item.taskId)) && within(item.repo, scope)) add(undefined, item);
  return rows.sort((a,b) => Number(b.attention)-Number(a.attention) || Number(b.working)-Number(a.working) || Number(b.inspect)-Number(a.inspect) || Date.parse(b.at)-Date.parse(a.at) || a.key.localeCompare(b.key));
}

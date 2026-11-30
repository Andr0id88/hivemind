import type {BoardItem} from './api/board';
import type {InboxItem} from './inbox.svelte';

/** Only persisted workflow failures count. Transcript prose and an idle turn are not check results. */
export function failedWork(items: BoardItem[]): InboxItem[] {
  return items.filter(i=>i.state==='failed').map(i=>({
    agent:i.agent, session:`board:${i.id}`, source:'board', boardID:i.id, taskID:i.taskId,
    project:i.repo, title:i.prompt.split('\n')[0].slice(0,180), pid:0,
    state:'failed', exact:true, since:i.updated || i.created,
    why:`Work failed${i.note ? ': '+i.note.slice(0,500) : ' · inspect the work record'}`,
  }));
}

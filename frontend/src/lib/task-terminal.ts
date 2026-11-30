import type { Task } from './api/tasks';
import { inbox } from './inbox.svelte';
/** Opening an existing task pane must never silently launch another agent. */
export async function openTaskTerminal(t: Task) {
  if(inbox.error) throw new Error(`Could not verify running sessions: ${inbox.error}`);
  const matches=inbox.all.filter(i=>i.project===t.worktree && i.agent===t.agent && i.pane);
  if(matches.length!==1) throw new Error(matches.length?'More than one agent pane matches this task. Choose it in Terminals.':'No existing agent pane found. Open the task and explicitly resume it if needed.');
  await inbox.show(matches[0]);
}

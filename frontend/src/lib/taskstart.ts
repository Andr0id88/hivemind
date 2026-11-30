// A task is two steps: its worktree is made, then its agent is started.
// When only the second fails, the task exists; starting again from the form
// would make another branch, so the caller keeps this one for a retry.

/** Makes the task, then starts its agent. A failed make throws; a failed
 *  start comes back as launchError (as thrown, null when it started) with
 *  the task that was made. */
export async function startTask<T>(make: () => Promise<T>, launch: (t: T) => Promise<unknown>): Promise<{ task: T; launchError: unknown }> {
  const task = await make();
  try { await launch(task); return { task, launchError: null }; }
  catch (e) { return { task, launchError: e }; }
}
